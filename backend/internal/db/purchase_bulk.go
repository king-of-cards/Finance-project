package db

import (
	"context"
	"fmt"
	"strings"
)

// Header text (letters and digits only, lowercase) -> purchase_data column.
// "order_no" and "item_code" are not stored on the purchase: they are used to
// find the sales row this purchase belongs to (sales_id).
var purchaseAliases = map[string]string{
	"suppliername": "supplier_name", "supplier": "supplier_name", "vendor": "supplier_name", "vendorname": "supplier_name",
	"region":    "region",
	"invoiceno": "invoice_no", "invoicenumber": "invoice_no", "invoice": "invoice_no",
	"invoicedate": "invoice_date",
	"vendorcode":  "vendor_code",
	"qty":         "qty", "quantity": "qty",
	"costprice": "cost_price", "price": "cost_price", "rate": "cost_price",
	"totalcost":    "total_cost",
	"othercharges": "other_charges", "charges": "other_charges",
	"totalexclgst": "total_excl_gst", "totalexcludinggst": "total_excl_gst", "totalexgst": "total_excl_gst",
	"exclgst": "total_excl_gst", "excludinggst": "total_excl_gst",
	"totalinclgst": "total_incl_gst", "totalincludinggst": "total_incl_gst", "totalincgst": "total_incl_gst",
	"inclgst": "total_incl_gst", "includinggst": "total_incl_gst",
	"transportername": "transporter_name", "transporter": "transporter_name",
	"totalamount": "total_amount", "totalamt": "total_amount", "total": "total_amount",
	"remarks": "remarks", "remark": "remarks", "notes": "remarks",
	// link to the sales order
	"orderno": "order_no", "ordernumber": "order_no", "order": "order_no",
	"salesorderno": "order_no", "linkedorderno": "order_no", "linkedorder": "order_no",
	"itemcode": "item_code", "sku": "item_code", "skucode": "item_code", "item": "item_code",
}

// PurchaseTemplateHeaders is the header row of the downloadable template.
var PurchaseTemplateHeaders = []string{
	"Supplier Name", "Region", "Invoice No", "Invoice Date", "Vendor Code", "Qty", "Cost Price",
	"Total Cost", "Other Charges", "Total Excl GST", "Total Incl GST", "Transporter Name",
	"Total Amount", "Remarks", "Order No", "Item Code",
}

const purchaseInsertSQL = `INSERT INTO purchase_data
	(sales_id, supplier_name, region, invoice_no, invoice_date, vendor_code, qty, cost_price,
	 total_cost, other_charges, total_excl_gst, total_incl_gst, transporter_name, total_amount,
	 remarks, source_sheet, source_row)
	VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)
	ON DUPLICATE KEY UPDATE id = id` // = Postgres ON CONFLICT DO NOTHING

type purchaseUploadRow struct {
	line    int
	in      PurchaseInput
	orderNo string // to find the sale
	sku     string // optional, when the order has several SKUs
}

func parsePurchaseTable(table [][]string, defaultSupplier string) ([]purchaseUploadRow, *BulkResult) {
	res := &BulkResult{}
	header, data := splitTable(table)
	if header == nil {
		res.addError(0, "the file is empty")
		return nil, res
	}
	h := mapHeaders(header, purchaseAliases)
	res.IgnoredColumns = h.ignored
	if len(h.idx) == 0 {
		res.addError(0, "no recognised column headers found in the first row; download the template to see the expected names")
		return nil, res
	}
	if _, ok := h.idx["supplier_name"]; !ok && defaultSupplier == "" {
		res.addError(0, "add a Supplier Name column, or pick a supplier when uploading")
		return nil, res
	}
	if len(data) > MaxBulkRows {
		res.addError(0, "too many rows (%d): the limit is %d per upload", len(data), MaxBulkRows)
		return nil, res
	}
	res.TotalRows = len(data)

	rows := make([]purchaseUploadRow, 0, len(data))
	for _, d := range data {
		p := &rowParser{res: res, line: d.line}
		g := func(field string) string { return h.get(d.cells, field) }

		in := PurchaseInput{
			SupplierName:    g("supplier_name"),
			Region:          p.text(g("region")),
			InvoiceNo:       p.text(g("invoice_no")),
			InvoiceDate:     p.date(h.name("invoice_date"), g("invoice_date")),
			VendorCode:      p.text(g("vendor_code")),
			Qty:             p.integer(h.name("qty"), g("qty")),
			CostPrice:       p.float(h.name("cost_price"), g("cost_price")),
			TotalCost:       p.float(h.name("total_cost"), g("total_cost")),
			OtherCharges:    p.float(h.name("other_charges"), g("other_charges")),
			TotalExclGST:    p.float(h.name("total_excl_gst"), g("total_excl_gst")),
			TotalInclGST:    p.float(h.name("total_incl_gst"), g("total_incl_gst")),
			TransporterName: p.text(g("transporter_name")),
			TotalAmount:     p.float(h.name("total_amount"), g("total_amount")),
			Remarks:         p.text(g("remarks")),
		}
		if in.SupplierName == "" {
			in.SupplierName = defaultSupplier
		}
		if in.SupplierName == "" {
			p.fail("Supplier Name is required")
		}
		if !p.failed {
			rows = append(rows, purchaseUploadRow{line: d.line, in: in, orderNo: g("order_no"), sku: g("item_code")})
		}
	}
	res.ValidRows = len(rows)
	return rows, res
}

type saleRef struct {
	id       int
	supplier string
	sku      string
	qty      *int
}

// intFrom reads a quantity whether PurchaseInput.Qty is int or *int.
func intFrom(v any) (int, bool) {
	switch n := v.(type) {
	case int:
		return n, true
	case *int:
		if n != nil {
			return *n, true
		}
	}
	return 0, false
}

// resolveSaleLinks fills in sales_id from Order No (+ Supplier, + Item Code when
// the order has several SKUs). Rows with no Order No stay unlinked.
// Rows that cannot be linked are reported and dropped from the returned list.
func resolveSaleLinks(ctx context.Context, pool *Pool, rows []purchaseUploadRow, res *BulkResult) ([]purchaseUploadRow, error) {
	wanted := map[string]bool{}
	for _, r := range rows {
		if r.orderNo != "" {
			wanted[strings.ToLower(r.orderNo)] = true
		}
	}

	refs := map[string][]saleRef{}
	if len(wanted) > 0 {
		keys := make([]any, 0, len(wanted))
		for k := range wanted {
			keys = append(keys, k)
		}
		// = ANY($1) with an array -> IN (?, ?, ...) with one arg per key
		q, err := pool.Query(ctx,
			`SELECT id, LOWER(TRIM(order_no)), supplier_name, COALESCE(item_code, ''), qty
			 FROM sales_data WHERE LOWER(TRIM(order_no)) IN (`+placeholders(len(keys))+`)`, keys...)
		if err != nil {
			return nil, fmt.Errorf("looking up sales orders: %w", err)
		}
		defer q.Close()
		for q.Next() {
			var id int
			var key, supplier, sku string
			var qty *int
			if err := q.Scan(&id, &key, &supplier, &sku, &qty); err != nil {
				return nil, fmt.Errorf("reading sales orders: %w", err)
			}
			refs[key] = append(refs[key], saleRef{id: id, supplier: supplier, sku: sku, qty: qty})
		}
		if err := q.Err(); err != nil {
			return nil, fmt.Errorf("reading sales orders: %w", err)
		}
	}

	valid := make([]purchaseUploadRow, 0, len(rows))
	for _, r := range rows {
		if r.orderNo == "" {
			valid = append(valid, r) // saved without a link
			continue
		}

		var same []saleRef // same order no and same supplier
		for _, s := range refs[strings.ToLower(r.orderNo)] {
			if strings.EqualFold(strings.TrimSpace(s.supplier), r.in.SupplierName) {
				same = append(same, s)
			}
		}
		cands := same
		if r.sku != "" {
			cands = nil
			for _, s := range same {
				if strings.EqualFold(strings.TrimSpace(s.sku), r.sku) {
					cands = append(cands, s)
				}
			}
		}

		// several sales rows share order + SKU: use the purchase qty to pick one
		if len(cands) > 1 && r.sku != "" {
			if pq, ok := intFrom(r.in.Qty); ok {
				var byQty []saleRef
				for _, s := range cands {
					if s.qty != nil && *s.qty == pq {
						byQty = append(byQty, s)
					}
				}
				if len(byQty) > 0 {
					cands = byQty
				}
			}
		}

		switch {
		case len(same) == 0:
			res.addError(r.line, "no sales record found for order %q and supplier %q (upload the sales data first)", r.orderNo, r.in.SupplierName)
		case len(cands) == 0:
			res.addError(r.line, "order %q has no SKU %q", r.orderNo, r.sku)
		case len(cands) > 1 && r.sku == "":
			skus := make([]string, 0, len(cands))
			for _, s := range cands {
				skus = append(skus, s.sku)
			}
			res.addError(r.line, "order %q has %d SKUs (%s): add an Item Code to say which one this purchase belongs to",
				r.orderNo, len(cands), strings.Join(skus, ", "))
		case len(cands) > 1:
			res.addError(r.line, "order %q with SKU %q still matches %d sales rows after checking qty, so the link is ambiguous", r.orderNo, r.sku, len(cands))
		default:
			id := cands[0].id
			r.in.SalesID = &id
			valid = append(valid, r)
		}
	}
	return valid, nil
}

// BulkInsertPurchases validates the whole file, then saves it all in one transaction.
// If any row is invalid, nothing is saved. dryRun = validate only.
func BulkInsertPurchases(ctx context.Context, pool *Pool, filename string, table [][]string, defaultSupplier string, dryRun bool) (*BulkResult, error) {
	rows, res := parsePurchaseTable(table, defaultSupplier)
	res.DryRun = dryRun

	if len(rows) > 0 {
		valid, err := resolveSaleLinks(ctx, pool, rows, res)
		if err != nil {
			return nil, err
		}
		rows = valid
		res.ValidRows = len(rows)
	}
	if len(rows) == 0 && res.ErrorCount == 0 {
		res.addError(0, "no data rows found below the header row")
	}
	if res.ErrorCount > 0 || dryRun {
		return res, nil
	}

	source := "upload:" + filename
	args := make([][]any, 0, len(rows))
	lines := make([]int, 0, len(rows))
	for _, r := range rows {
		invoiceDate, _ := ParseDate(r.in.InvoiceDate) // already validated
		args = append(args, []any{
			r.in.SalesID, r.in.SupplierName, r.in.Region, r.in.InvoiceNo, invoiceDate, r.in.VendorCode, r.in.Qty,
			r.in.CostPrice, r.in.TotalCost, r.in.OtherCharges, r.in.TotalExclGST, r.in.TotalInclGST,
			r.in.TransporterName, r.in.TotalAmount, r.in.Remarks, source, r.line,
		})
		lines = append(lines, r.line)
	}

	rowErr, err := runBatch(ctx, pool, purchaseInsertSQL, args, lines)
	if err != nil {
		return nil, fmt.Errorf("bulk inserting purchase data: %w", err)
	}
	if rowErr != nil {
		res.addError(rowErr.Row, "%s", rowErr.Message)
		return res, nil
	}
	res.Inserted = len(rows)
	return res, nil
}
