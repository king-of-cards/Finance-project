package db

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5/pgxpool"
)

// Header text (letters and digits only, lowercase) -> sales_data column.
// Add more spellings here if the finance team uses other names.
var salesAliases = map[string]string{
	"suppliername": "supplier_name", "supplier": "supplier_name", "vendor": "supplier_name", "vendorname": "supplier_name",
	"region":  "region",
	"branch":  "branch",
	"orderno": "order_no", "ordernumber": "order_no", "ordernum": "order_no", "order": "order_no",
	"orderdate": "order_date",
	"invoiceno": "invoice_no", "invoicenumber": "invoice_no", "invoice": "invoice_no",
	"invoicedate": "invoice_date",
	"dealername":  "dealer_name", "dealer": "dealer_name",
	"city":     "city",
	"itemcode": "item_code", "sku": "item_code", "skucode": "item_code", "item": "item_code",
	"qty": "qty", "quantity": "qty",
	"sellingprice": "selling_price", "price": "selling_price", "rate": "selling_price",
	"totalamt": "total_amt", "totalamount": "total_amt", "total": "total_amt",
	"discount": "discount",
	"remarks":  "remarks", "remark": "remarks", "notes": "remarks",
}

// SalesTemplateHeaders is the header row of the downloadable template.
var SalesTemplateHeaders = []string{
	"Supplier Name", "Region", "Branch", "Order No", "Order Date", "Invoice No", "Invoice Date",
	"Dealer Name", "City", "Item Code", "Qty", "Selling Price", "Total Amt", "Discount", "Remarks",
}

const salesInsertSQL = `INSERT INTO sales_data
	(supplier_name, region, branch, order_no, order_date, invoice_no, invoice_date,
	 dealer_name, city, item_code, qty, selling_price, total_amt, discount, remarks,
	 source_sheet, source_row)
	VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17)
	ON CONFLICT DO NOTHING`

type salesUploadRow struct {
	line int
	in   SalesInput
}

func parseSalesTable(table [][]string, defaultSupplier string) ([]salesUploadRow, *BulkResult) {
	res := &BulkResult{}
	header, data := splitTable(table)
	if header == nil {
		res.addError(0, "the file is empty")
		return nil, res
	}
	h := mapHeaders(header, salesAliases)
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

	rows := make([]salesUploadRow, 0, len(data))
	for _, d := range data {
		p := &rowParser{res: res, line: d.line}
		g := func(field string) string { return h.get(d.cells, field) }

		in := SalesInput{
			SupplierName: g("supplier_name"),
			Region:       p.text(g("region")),
			Branch:       p.text(g("branch")),
			OrderNo:      p.text(g("order_no")),
			OrderDate:    p.date(h.name("order_date"), g("order_date")),
			InvoiceNo:    p.text(g("invoice_no")),
			InvoiceDate:  p.date(h.name("invoice_date"), g("invoice_date")),
			DealerName:   p.text(g("dealer_name")),
			City:         p.text(g("city")),
			ItemCode:     p.text(g("item_code")),
			Qty:          p.integer(h.name("qty"), g("qty")),
			SellingPrice: p.float(h.name("selling_price"), g("selling_price")),
			TotalAmt:     p.float(h.name("total_amt"), g("total_amt")),
			Discount:     p.float(h.name("discount"), g("discount")),
			Remarks:      p.text(g("remarks")),
		}
		if in.SupplierName == "" {
			in.SupplierName = defaultSupplier
		}
		if in.SupplierName == "" {
			p.fail("Supplier Name is required")
		}
		if !p.failed {
			rows = append(rows, salesUploadRow{line: d.line, in: in})
		}
	}
	res.ValidRows = len(rows)
	return rows, res
}

// BulkInsertSales validates the whole file, then saves it all in one transaction.
// If any row is invalid, nothing is saved. dryRun = validate only.
func BulkInsertSales(ctx context.Context, pool *pgxpool.Pool, filename string, table [][]string, defaultSupplier string, dryRun bool) (*BulkResult, error) {
	rows, res := parseSalesTable(table, defaultSupplier)
	res.DryRun = dryRun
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
		orderDate, _ := ParseDate(r.in.OrderDate) // already validated
		invoiceDate, _ := ParseDate(r.in.InvoiceDate)
		args = append(args, []any{
			r.in.SupplierName, r.in.Region, r.in.Branch, r.in.OrderNo, orderDate, r.in.InvoiceNo, invoiceDate,
			r.in.DealerName, r.in.City, r.in.ItemCode, r.in.Qty, r.in.SellingPrice, r.in.TotalAmt, r.in.Discount,
			r.in.Remarks, source, r.line,
		})
		lines = append(lines, r.line)
	}

	rowErr, err := runBatch(ctx, pool, salesInsertSQL, args, lines)
	if err != nil {
		return nil, fmt.Errorf("bulk inserting sales data: %w", err)
	}
	if rowErr != nil {
		res.addError(rowErr.Row, "%s", rowErr.Message)
		return res, nil
	}
	res.Inserted = len(rows)
	return res, nil
}