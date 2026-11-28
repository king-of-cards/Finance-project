package db

import (
	"context"
	"database/sql"
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"math"
	"strings"
	"time"
)

// A "purchase order" is now one row of purchase_data (identified by its id).
// If purchase_data.sales_id is set, the matching sales_data row supplies the
// selling side (order no, dealer, selling total) used for margin.

type PurchaseOrder struct {
	ID                 int        `json:"id"`
	SalesID            *int       `json:"sales_id"`
	SupplierName       string     `json:"supplier_name"`
	Region             *string    `json:"region"`
	InvoiceNo          *string    `json:"invoice_no"`
	InvoiceDate        *time.Time `json:"invoice_date"`
	VendorCode         *string    `json:"vendor_code"`
	Qty                *int       `json:"qty"`
	CostPrice          *float64   `json:"cost_price"`
	TotalCost          *float64   `json:"total_cost"`
	OtherCharges       *float64   `json:"other_charges"`
	TotalExclGST       *float64   `json:"total_excl_gst"`
	TotalInclGST       *float64   `json:"total_incl_gst"`
	GSTAmount          *float64   `json:"gst_amount"` // incl - excl (derived)
	GSTPct             *float64   `json:"gst_pct"`    // derived from stored amounts
	TransporterName    *string    `json:"transporter_name"`
	TotalAmount        *float64   `json:"total_amount"`
	Remarks            *string    `json:"remarks"`
	LandingCostPerUnit *float64   `json:"landing_cost_per_unit"` // total_amount / qty
	Status             string     `json:"status"`                // "Linked" | "Unlinked" (to a sale)
	SellingTotal       *float64   `json:"selling_total"`
	GrossProfit        *float64   `json:"gross_profit"`
	GrossMarginPct     *float64   `json:"gross_margin_pct"`
	OrderNo            *string    `json:"order_no"`
	DealerName         *string    `json:"dealer_name"`
	ItemCode           *string    `json:"item_code"`
}

type PurchaseOrderFilters struct {
	Status   string // "Linked" or "Unlinked"
	VendorID string // matches supplier_name (kept name so reports.go still compiles)
	From     string // invoice_date >=
	To       string // invoice_date <=
	Search   string
}

type PaginatedPurchaseOrders struct {
	Orders     []PurchaseOrder `json:"orders"`
	Page       int             `json:"page"`
	Limit      int             `json:"limit"`
	Total      int             `json:"total"`
	TotalPages int             `json:"total_pages"`
}

var (
	ErrPurchaseOrderNotFound = errors.New("purchase order not found")
	ErrSalesRecordNotFound   = errors.New("linked sales record not found")
	ErrDuplicatePurchase     = errors.New("an identical purchase row already exists")
	ErrSupplierRequired      = errors.New("supplier_name is required")
)

const poFrom = `
	FROM purchase_data p
	LEFT JOIN sales_data s ON s.id = p.sales_id
`

// Cost used for margin: ex-GST cost when present, otherwise total_amount.
const poSelect = `SELECT p.id, p.sales_id, p.supplier_name, p.region, p.invoice_no, p.invoice_date,
	p.vendor_code, p.qty, p.cost_price, p.total_cost, p.other_charges,
	p.total_excl_gst, p.total_incl_gst,
	p.total_incl_gst - p.total_excl_gst,
	ROUND((p.total_incl_gst - p.total_excl_gst) / NULLIF(p.total_excl_gst,0) * 100, 2),
	p.transporter_name, p.total_amount, p.remarks,
	ROUND(p.total_amount / NULLIF(p.qty,0), 4),
	CASE WHEN p.sales_id IS NULL THEN 'Unlinked' ELSE 'Linked' END,
	s.total_amt,
	s.total_amt - COALESCE(p.total_excl_gst, p.total_amount),
	ROUND((s.total_amt - COALESCE(p.total_excl_gst, p.total_amount)) / NULLIF(s.total_amt,0) * 100, 2),
	s.order_no, s.dealer_name, s.item_code`

// type rowScanner interface {
// 	Scan(dest ...any) error
// }

func scanPO(r rowScanner, o *PurchaseOrder) error {
	return r.Scan(
		&o.ID, &o.SalesID, &o.SupplierName, &o.Region, &o.InvoiceNo, &o.InvoiceDate,
		&o.VendorCode, &o.Qty, &o.CostPrice, &o.TotalCost, &o.OtherCharges,
		&o.TotalExclGST, &o.TotalInclGST,
		&o.GSTAmount, &o.GSTPct,
		&o.TransporterName, &o.TotalAmount, &o.Remarks,
		&o.LandingCostPerUnit, &o.Status,
		&o.SellingTotal, &o.GrossProfit, &o.GrossMarginPct,
		&o.OrderNo, &o.DealerName, &o.ItemCode,
	)
}

func buildPurchaseOrderQuery(filters PurchaseOrderFilters, selectClause string) (string, []interface{}) {
	query := selectClause + poFrom

	var conditions []string
	var args []interface{}

	switch filters.Status {
	case "Linked":
		conditions = append(conditions, "p.sales_id IS NOT NULL")
	case "Unlinked":
		conditions = append(conditions, "p.sales_id IS NULL")
	}

	if filters.VendorID != "" {
		conditions = append(conditions, "p.supplier_name = ?")
		args = append(args, filters.VendorID)
	}
	if filters.From != "" {
		conditions = append(conditions, "p.invoice_date >= CAST(? AS DATE)")
		args = append(args, filters.From)
	}
	if filters.To != "" {
		conditions = append(conditions, "p.invoice_date <= CAST(? AS DATE)")
		args = append(args, filters.To)
	}
	if filters.Search != "" {
		// Postgres reused one $n for every column; MySQL needs one ? (and one arg) per column.
		cols := []string{"p.invoice_no", "p.supplier_name", "p.vendor_code", "p.transporter_name",
			"s.order_no", "s.dealer_name", "s.item_code"}
		conditions = append(conditions, likeAny(cols))
		for range cols {
			args = append(args, "%"+filters.Search+"%")
		}
	}

	if len(conditions) > 0 {
		query += " WHERE " + strings.Join(conditions, " AND ")
	}
	return query, args
}

func GetPurchaseOrders(ctx context.Context, pool *Pool, filters PurchaseOrderFilters, page, limit int) (*PaginatedPurchaseOrders, error) {
	countQuery, countArgs := buildPurchaseOrderQuery(filters, "SELECT COUNT(*)")

	var total int
	if err := pool.QueryRow(ctx, countQuery, countArgs...).Scan(&total); err != nil {
		return nil, fmt.Errorf("counting purchase orders: %w", err)
	}

	query, args := buildPurchaseOrderQuery(filters, poSelect)
	offset := (page - 1) * limit
	query += " ORDER BY p.invoice_date IS NULL, p.invoice_date DESC, p.id DESC LIMIT ? OFFSET ?"
	args = append(args, limit, offset)

	rows, err := pool.Query(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("querying purchase orders: %w", err)
	}
	defer rows.Close()

	orders := []PurchaseOrder{}
	for rows.Next() {
		var o PurchaseOrder
		if err := scanPO(rows, &o); err != nil {
			return nil, fmt.Errorf("scanning purchase order row: %w", err)
		}
		orders = append(orders, o)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterating purchase order rows: %w", err)
	}

	totalPages := (total + limit - 1) / limit
	if totalPages == 0 {
		totalPages = 1
	}

	return &PaginatedPurchaseOrders{
		Orders: orders, Page: page, Limit: limit, Total: total, TotalPages: totalPages,
	}, nil
}

// --- Detail ---

type LinkedSale struct {
	SalesID      int        `json:"sales_id"`
	Branch       *string    `json:"branch"`
	OrderNo      *string    `json:"order_no"`
	OrderDate    *time.Time `json:"order_date"`
	InvoiceNo    *string    `json:"invoice_no"`
	InvoiceDate  *time.Time `json:"invoice_date"`
	DealerName   *string    `json:"dealer_name"`
	City         *string    `json:"city"`
	ItemCode     *string    `json:"item_code"`
	Qty          *int       `json:"qty"`
	SellingPrice *float64   `json:"selling_price"`
	TotalAmt     *float64   `json:"total_amt"`
	Discount     *float64   `json:"discount"`
}

type PurchaseOrderDetail struct {
	PurchaseOrder
	LinkedSale *LinkedSale `json:"linked_sale"`
	// Cross-check: qty * cost_price (+ other_charges) vs stored total_excl_gst.
	ComputedTotalExclGST *float64 `json:"computed_total_excl_gst"`
	Discrepancy          *float64 `json:"discrepancy"`
}

func GetPurchaseOrderDetail(ctx context.Context, pool *Pool, id int) (*PurchaseOrderDetail, error) {
	var d PurchaseOrderDetail

	err := scanPO(pool.QueryRow(ctx, poSelect+poFrom+" WHERE p.id = ?", id), &d.PurchaseOrder)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrPurchaseOrderNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("querying purchase order: %w", err)
	}

	if d.Qty != nil && d.CostPrice != nil {
		c := float64(*d.Qty) * *d.CostPrice
		if d.OtherCharges != nil {
			c += *d.OtherCharges
		}
		c = round2(c)
		d.ComputedTotalExclGST = &c
		if d.TotalExclGST != nil {
			diff := round2(c - *d.TotalExclGST)
			d.Discrepancy = &diff
		}
	}

	if d.SalesID != nil {
		var ls LinkedSale
		err := pool.QueryRow(ctx, `
			SELECT id, branch, order_no, order_date, invoice_no, invoice_date, dealer_name,
			       city, item_code, qty, selling_price, total_amt, discount
			FROM sales_data WHERE id = ?
		`, *d.SalesID).Scan(&ls.SalesID, &ls.Branch, &ls.OrderNo, &ls.OrderDate, &ls.InvoiceNo,
			&ls.InvoiceDate, &ls.DealerName, &ls.City, &ls.ItemCode, &ls.Qty,
			&ls.SellingPrice, &ls.TotalAmt, &ls.Discount)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return nil, fmt.Errorf("querying linked sale: %w", err)
		}
		if err == nil {
			d.LinkedSale = &ls
		}
	}

	return &d, nil
}

// --- Create ---

type CreatePurchaseOrderInput struct {
	SalesID         *int
	SupplierName    string
	Region          *string
	InvoiceNo       *string
	InvoiceDate     *string // YYYY-MM-DD
	VendorCode      *string
	Qty             *int
	CostPrice       *float64
	OtherCharges    *float64
	GSTPct          *float64
	TransporterName *string
	Remarks         *string
	// Optional explicit overrides; when nil they are computed.
	TotalCost    *float64
	TotalExclGST *float64
	TotalInclGST *float64
	TotalAmount  *float64
}

func round2(x float64) float64 { return math.Round(x*100) / 100 }

type poValues struct {
	Qty          *int
	CostPrice    *float64
	TotalCost    *float64
	OtherCharges *float64
	ExclGST      *float64
	InclGST      *float64
	TotalAmount  *float64
}

// recompute fills derived money fields. With force=true it overwrites them.
func (v *poValues) recompute(gstPct *float64, force bool) {
	if (force || v.TotalCost == nil) && v.Qty != nil && v.CostPrice != nil {
		tc := round2(float64(*v.Qty) * *v.CostPrice)
		v.TotalCost = &tc
	}
	if (force || v.ExclGST == nil) && v.TotalCost != nil {
		e := *v.TotalCost
		if v.OtherCharges != nil {
			e += *v.OtherCharges
		}
		e = round2(e)
		v.ExclGST = &e
	}
	if (force || v.InclGST == nil) && v.ExclGST != nil && gstPct != nil {
		i := round2(*v.ExclGST * (1 + *gstPct/100))
		v.InclGST = &i
	}
	if force || v.TotalAmount == nil {
		if v.InclGST != nil {
			t := *v.InclGST
			v.TotalAmount = &t
		} else if v.ExclGST != nil {
			t := *v.ExclGST
			v.TotalAmount = &t
		}
	}
}

func mapPgError(err error) error {
	switch {
	case isDuplicate(err):
		return ErrDuplicatePurchase
	case isFKViolation(err):
		return ErrSalesRecordNotFound
	}
	return err
}

func CreatePurchaseOrder(ctx context.Context, pool *Pool, input CreatePurchaseOrderInput) (*PurchaseOrderDetail, error) {
	if strings.TrimSpace(input.SupplierName) == "" {
		return nil, ErrSupplierRequired
	}

	v := poValues{
		Qty: input.Qty, CostPrice: input.CostPrice, TotalCost: input.TotalCost,
		OtherCharges: input.OtherCharges, ExclGST: input.TotalExclGST,
		InclGST: input.TotalInclGST, TotalAmount: input.TotalAmount,
	}
	v.recompute(input.GSTPct, false)

	// MySQL cannot read the target table in a VALUES sub-query (error 1093),
	// so this is INSERT ... SELECT; the id comes from LAST_INSERT_ID() instead of RETURNING.
	res, err := pool.Exec(ctx, `
		INSERT INTO purchase_data
			(sales_id, supplier_name, region, invoice_no, invoice_date, vendor_code, qty,
			 cost_price, total_cost, other_charges, total_excl_gst, total_incl_gst,
			 transporter_name, total_amount, remarks, source_sheet, source_row)
		SELECT ?, ?, ?, ?, CAST(? AS DATE), ?, ?, ?, ?, ?, ?, ?, ?, ?, ?,
			'manual:api',
			COALESCE(MAX(source_row), 0) + 1
		FROM purchase_data WHERE source_sheet = 'manual:api'
	`, input.SalesID, input.SupplierName, input.Region, input.InvoiceNo, input.InvoiceDate,
		input.VendorCode, v.Qty, v.CostPrice, v.TotalCost, v.OtherCharges, v.ExclGST,
		v.InclGST, input.TransporterName, v.TotalAmount, input.Remarks)
	if err != nil {
		return nil, fmt.Errorf("inserting purchase order: %w", mapPgError(err))
	}

	return GetPurchaseOrderDetail(ctx, pool, int(res.LastInsertID()))
}

// --- Update ---

type UpdatePurchaseOrderInput struct {
	SalesID         *int
	UnlinkSales     bool
	SupplierName    *string
	Region          *string
	InvoiceNo       *string
	InvoiceDate     *string
	VendorCode      *string
	Qty             *int
	CostPrice       *float64
	OtherCharges    *float64
	GSTPct          *float64
	TransporterName *string
	Remarks         *string
	// Explicit overrides (disable auto-recompute when any is set)
	TotalCost    *float64
	TotalExclGST *float64
	TotalInclGST *float64
	TotalAmount  *float64
}

func UpdatePurchaseOrder(ctx context.Context, pool *Pool, id int, input UpdatePurchaseOrderInput) (*PurchaseOrderDetail, error) {
	tx, err := pool.Begin(ctx)
	if err != nil {
		return nil, fmt.Errorf("beginning transaction: %w", err)
	}
	defer tx.Rollback(ctx)

	var v poValues
	err = tx.QueryRow(ctx, `
		SELECT qty, cost_price, total_cost, other_charges, total_excl_gst, total_incl_gst, total_amount
		FROM purchase_data WHERE id = ? FOR UPDATE
	`, id).Scan(&v.Qty, &v.CostPrice, &v.TotalCost, &v.OtherCharges, &v.ExclGST, &v.InclGST, &v.TotalAmount)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrPurchaseOrderNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("loading purchase order: %w", err)
	}

	// GST % to use if we recompute: given, else derived from stored amounts.
	gstPct := input.GSTPct
	if gstPct == nil && v.ExclGST != nil && v.InclGST != nil && *v.ExclGST > 0 {
		g := round2((*v.InclGST / *v.ExclGST - 1) * 100)
		gstPct = &g
	}

	explicitTotals := input.TotalCost != nil || input.TotalExclGST != nil ||
		input.TotalInclGST != nil || input.TotalAmount != nil
	inputsChanged := input.Qty != nil || input.CostPrice != nil ||
		input.OtherCharges != nil || input.GSTPct != nil

	if input.Qty != nil {
		v.Qty = input.Qty
	}
	if input.CostPrice != nil {
		v.CostPrice = input.CostPrice
	}
	if input.OtherCharges != nil {
		v.OtherCharges = input.OtherCharges
	}
	if input.TotalCost != nil {
		v.TotalCost = input.TotalCost
	}
	if input.TotalExclGST != nil {
		v.ExclGST = input.TotalExclGST
	}
	if input.TotalInclGST != nil {
		v.InclGST = input.TotalInclGST
	}
	if input.TotalAmount != nil {
		v.TotalAmount = input.TotalAmount
	}
	if inputsChanged && !explicitTotals {
		v.recompute(gstPct, true)
	}

	_, err = tx.Exec(ctx, `
		UPDATE purchase_data SET
			supplier_name    = COALESCE(?, supplier_name),
			region           = COALESCE(?, region),
			invoice_no       = COALESCE(?, invoice_no),
			invoice_date     = COALESCE(CAST(? AS DATE), invoice_date),
			vendor_code      = COALESCE(?, vendor_code),
			transporter_name = COALESCE(?, transporter_name),
			remarks          = COALESCE(?, remarks),
			sales_id         = CASE WHEN ? THEN NULL ELSE COALESCE(?, sales_id) END,
			qty              = ?,
			cost_price       = ?,
			total_cost       = ?,
			other_charges    = ?,
			total_excl_gst   = ?,
			total_incl_gst   = ?,
			total_amount     = ?
		WHERE id = ?
	`, input.SupplierName, input.Region, input.InvoiceNo, input.InvoiceDate, input.VendorCode,
		input.TransporterName, input.Remarks, input.UnlinkSales, input.SalesID,
		v.Qty, v.CostPrice, v.TotalCost, v.OtherCharges, v.ExclGST, v.InclGST, v.TotalAmount, id)
	if err != nil {
		return nil, fmt.Errorf("updating purchase order: %w", mapPgError(err))
	}

	if err := tx.Commit(ctx); err != nil {
		return nil, fmt.Errorf("committing transaction: %w", err)
	}

	return GetPurchaseOrderDetail(ctx, pool, id)
}

// --- Delete ---
// purchase_data has no status column, so there is no soft "cancel".
// Nothing references purchase_data, so a hard delete is safe for integrity.

func DeletePurchaseOrder(ctx context.Context, pool *Pool, id int) error {
	tag, err := pool.Exec(ctx, `DELETE FROM purchase_data WHERE id = ?`, id)
	if err != nil {
		return fmt.Errorf("deleting purchase order: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return ErrPurchaseOrderNotFound
	}
	return nil
}

// --- CSV export ---

func ExportPurchaseOrders(ctx context.Context, pool *Pool, filters PurchaseOrderFilters, w io.Writer) error {
	query, args := buildPurchaseOrderQuery(filters, poSelect)
	query += " ORDER BY p.invoice_date IS NULL, p.invoice_date DESC, p.id DESC"

	rows, err := pool.Query(ctx, query, args...)
	if err != nil {
		return fmt.Errorf("querying purchase orders for export: %w", err)
	}
	defer rows.Close()

	csvWriter := csv.NewWriter(w)
	defer csvWriter.Flush()

	header := []string{
		"ID", "Supplier", "Region", "Invoice No", "Invoice Date", "Vendor Code", "Qty",
		"Cost Price", "Total Cost", "Other Charges", "Total excl. GST", "GST Amount",
		"Total incl. GST", "Transporter", "Total Amount", "Landing Cost/Unit",
		"Linked Order No", "Dealer", "Selling Total", "Gross Profit", "Margin %", "Remarks",
	}
	if err := csvWriter.Write(header); err != nil {
		return fmt.Errorf("writing CSV header: %w", err)
	}

	for rows.Next() {
		var o PurchaseOrder
		if err := scanPO(rows, &o); err != nil {
			return fmt.Errorf("scanning purchase order row for export: %w", err)
		}
		record := []string{
			fmt.Sprintf("%d", o.ID),
			o.SupplierName,
			stringPtrOrEmpty(o.Region),
			stringPtrOrEmpty(o.InvoiceNo),
			formatDatePtr(o.InvoiceDate),
			stringPtrOrEmpty(o.VendorCode),
			intPtrOrEmpty(o.Qty),
			floatPtrOrEmpty(o.CostPrice, 4),
			floatPtrOrEmpty(o.TotalCost, 2),
			floatPtrOrEmpty(o.OtherCharges, 2),
			floatPtrOrEmpty(o.TotalExclGST, 2),
			floatPtrOrEmpty(o.GSTAmount, 2),
			floatPtrOrEmpty(o.TotalInclGST, 2),
			stringPtrOrEmpty(o.TransporterName),
			floatPtrOrEmpty(o.TotalAmount, 2),
			floatPtrOrEmpty(o.LandingCostPerUnit, 4),
			stringPtrOrEmpty(o.OrderNo),
			stringPtrOrEmpty(o.DealerName),
			floatPtrOrEmpty(o.SellingTotal, 2),
			floatPtrOrEmpty(o.GrossProfit, 2),
			floatPtrOrEmpty(o.GrossMarginPct, 2),
			stringPtrOrEmpty(o.Remarks),
		}
		if err := csvWriter.Write(record); err != nil {
			return fmt.Errorf("writing CSV row: %w", err)
		}
	}
	if err := rows.Err(); err != nil {
		return fmt.Errorf("iterating purchase order rows for export: %w", err)
	}
	return nil
}

// likeAny builds "(LOWER(c1) LIKE LOWER(?) OR LOWER(c2) LIKE LOWER(?) ...)" – the MySQL
// replacement for "c1 ILIKE $n OR c2 ILIKE $n". The caller adds one arg per column.
func likeAny(cols []string) string {
	parts := make([]string, len(cols))
	for i, c := range cols {
		parts[i] = "LOWER(" + c + ") LIKE LOWER(?)"
	}
	return "(" + strings.Join(parts, " OR ") + ")"
}

func formatDatePtr(t *time.Time) string {
	if t == nil {
		return ""
	}
	return t.Format("2006-01-02")
}

func stringPtrOrEmpty(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

func intPtrOrEmpty(i *int) string {
	if i == nil {
		return ""
	}
	return fmt.Sprintf("%d", *i)
}

func floatPtrOrEmpty(f *float64, decimals int) string {
	if f == nil {
		return ""
	}
	return fmt.Sprintf("%.*f", decimals, *f)
}
