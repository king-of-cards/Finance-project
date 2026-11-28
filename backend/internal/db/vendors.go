package db

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"
)

// A "vendor" is a distinct supplier_name found in sales_data and/or
// purchase_data. There is no vendor master table, so vendor_id == name.

// activeWindowDays: a supplier with no order/invoice in this many days is "Inactive".
const activeWindowDays = 90

type Vendor struct {
	VendorID          string     `json:"vendor_id"` // same as name
	Name              string     `json:"name"`
	Status            string     `json:"status"` // derived: Active / Inactive
	SalesRows         int        `json:"sales_rows"`
	PurchaseRows      int        `json:"purchase_rows"`
	TotalSales        float64    `json:"total_sales"`
	TotalPurchase     float64    `json:"total_purchase"`
	TotalQtySold      int        `json:"total_qty_sold"`
	TotalQtyPurchased int        `json:"total_qty_purchased"`
	LastOrderDate     *time.Time `json:"last_order_date"`
	LastInvoiceDate   *time.Time `json:"last_invoice_date"`
}

type VendorDetail struct {
	Vendor
	TotalProcurement  float64 `json:"total_procurement"` // = total_purchase (kept for frontend compatibility)
	AvgMargin         float64 `json:"avg_margin"`        // profit / cost * 100 over OK orders
	UniqueOrders      int     `json:"unique_orders"`
	UniqueInvoices    int     `json:"unique_invoices"`
	UniqueDealers     int     `json:"unique_dealers"`
	UniqueCities      int     `json:"unique_cities"`
	TotalOtherCharges float64 `json:"total_other_charges"`
	TotalGST          float64 `json:"total_gst"`
	UnlinkedSalesRows int     `json:"unlinked_sales_rows"`
}

type VendorFilters struct {
	Status string // "Active" / "Inactive"
	Search string // matches supplier name
}

// VendorOrder is one sales row for the supplier, with its linked purchase cost.
type VendorOrder struct {
	ID           int        `json:"id"`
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
	LandedCost   *float64   `json:"landed_cost"` // nil when no purchase is linked
	MarginPct    *float64   `json:"margin_pct"`
}

type PaginatedVendorOrders struct {
	Orders     []VendorOrder `json:"orders"`
	Page       int           `json:"page"`
	Limit      int           `json:"limit"`
	Total      int           `json:"total"`
	TotalPages int           `json:"total_pages"`
}

var (
	ErrVendorNotFound   = errors.New("vendor not found")
	ErrNoFieldsToUpdate = errors.New("no fields provided to update")
	ErrVendorReadOnly   = errors.New("vendors are derived from sales/purchase data and cannot be created or edited")
)

const vendorSummarySQL = `
	WITH s AS (
		SELECT supplier_name,
		       COUNT(*)                     AS sales_rows,
		       COALESCE(SUM(total_amt), 0)  AS total_sales,
		       COALESCE(SUM(qty), 0)        AS qty_sold,
		       MAX(order_date)              AS last_order_date
		FROM sales_data
		GROUP BY supplier_name
	),
	p AS (
		SELECT supplier_name,
		       COUNT(*)                        AS purchase_rows,
		       COALESCE(SUM(total_cost), 0)  AS total_purchase,
		       COALESCE(SUM(qty), 0)           AS qty_purchased,
		       MAX(invoice_date)               AS last_invoice_date
		FROM purchase_data
		GROUP BY supplier_name
	),
	names AS (
		SELECT supplier_name FROM s
		UNION
		SELECT supplier_name FROM p
	)
	SELECT n.supplier_name                      AS name,
	       COALESCE(s.sales_rows, 0)            AS sales_rows,
	       COALESCE(p.purchase_rows, 0)         AS purchase_rows,
	       COALESCE(s.total_sales, 0)           AS total_sales,
	       COALESCE(p.total_purchase, 0)        AS total_purchase,
	       COALESCE(s.qty_sold, 0)              AS qty_sold,
	       COALESCE(p.qty_purchased, 0)         AS qty_purchased,
	       s.last_order_date                    AS last_order_date,
	       p.last_invoice_date                  AS last_invoice_date,
	       -- MySQL GREATEST() returns NULL if any argument is NULL (Postgres ignores NULLs),
	       -- so each side falls back to the other one.
	       CASE
	         WHEN GREATEST(COALESCE(s.last_order_date, p.last_invoice_date),
	                       COALESCE(p.last_invoice_date, s.last_order_date))
	              >= CURRENT_DATE - INTERVAL ` + "%d" + ` DAY
	         THEN 'Active' ELSE 'Inactive'
	       END                                  AS status
	FROM names n
	LEFT JOIN s ON s.supplier_name = n.supplier_name
	LEFT JOIN p ON p.supplier_name = n.supplier_name
`

func vendorSelect() string {
	return fmt.Sprintf(`
		SELECT name, status, sales_rows, purchase_rows, total_sales, total_purchase,
		       qty_sold, qty_purchased, last_order_date, last_invoice_date
		FROM (`+vendorSummarySQL+`) t
	`, activeWindowDays)
}

type rowScanner interface {
	Scan(dest ...any) error
}

func scanVendor(r rowScanner) (Vendor, error) {
	var v Vendor
	err := r.Scan(
		&v.Name, &v.Status, &v.SalesRows, &v.PurchaseRows, &v.TotalSales, &v.TotalPurchase,
		&v.TotalQtySold, &v.TotalQtyPurchased, &v.LastOrderDate, &v.LastInvoiceDate,
	)
	v.VendorID = v.Name
	return v, err
}

// buildVendorQuery is pure (no DB access) so it stays unit-testable.
func buildVendorQuery(filters VendorFilters) (string, []interface{}) {
	query := vendorSelect()

	var conditions []string
	var args []interface{}

	if filters.Status != "" {
		conditions = append(conditions, "status = ?")
		args = append(args, filters.Status)
	}
	if filters.Search != "" {
		// ILIKE -> LOWER(..) LIKE LOWER(..): case-insensitive whatever the column collation is
		conditions = append(conditions, "LOWER(name) LIKE LOWER(?)")
		args = append(args, "%"+filters.Search+"%")
	}

	if len(conditions) > 0 {
		query += " WHERE " + strings.Join(conditions, " AND ")
	}
	query += " ORDER BY name"

	return query, args
}

func GetVendors(ctx context.Context, pool *Pool, filters VendorFilters) ([]Vendor, error) {
	query, args := buildVendorQuery(filters)

	rows, err := pool.Query(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("querying vendors: %w", err)
	}
	defer rows.Close()

	vendors := []Vendor{}
	for rows.Next() {
		v, err := scanVendor(rows)
		if err != nil {
			return nil, fmt.Errorf("scanning vendor row: %w", err)
		}
		vendors = append(vendors, v)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterating vendor rows: %w", err)
	}
	return vendors, nil
}

// GetVendorDetail: vendorID is the supplier_name.
func GetVendorDetail(ctx context.Context, pool *Pool, vendorID string) (*VendorDetail, error) {
	var d VendorDetail

	v, err := scanVendor(pool.QueryRow(ctx, vendorSelect()+" WHERE name = ?", vendorID))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrVendorNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("querying vendor: %w", err)
	}
	d.Vendor = v
	d.TotalProcurement = v.TotalPurchase

	err = pool.QueryRow(ctx, `
		SELECT COUNT(DISTINCT order_no),
		       COUNT(DISTINCT invoice_no),
		       COUNT(DISTINCT dealer_name),
		       COUNT(DISTINCT city)
		FROM sales_data
		WHERE supplier_name = ?
	`, vendorID).Scan(&d.UniqueOrders, &d.UniqueInvoices, &d.UniqueDealers, &d.UniqueCities)
	if err != nil {
		return nil, fmt.Errorf("querying vendor sales rollups: %w", err)
	}

	err = pool.QueryRow(ctx, `
		SELECT COALESCE(SUM(other_charges), 0),
		       COALESCE(SUM(COALESCE(total_incl_gst, 0) - COALESCE(total_excl_gst, 0)), 0)
		FROM purchase_data
		WHERE supplier_name = ?
	`, vendorID).Scan(&d.TotalOtherCharges, &d.TotalGST)
	if err != nil {
		return nil, fmt.Errorf("querying vendor purchase rollups: %w", err)
	}

	ms, err := GetMarginSummary(ctx, pool, AnalyticsFilters{Supplier: vendorID})
	if err != nil {
		return nil, fmt.Errorf("querying vendor margin: %w", err)
	}
	d.AvgMargin = ms.MarginPct

	err = pool.QueryRow(ctx, `
		SELECT COUNT(*) FROM sales_data s
		WHERE s.supplier_name = ?
		  AND NOT EXISTS (SELECT 1 FROM purchase_data p WHERE p.sales_id = s.id)
	`, vendorID).Scan(&d.UnlinkedSalesRows)
	if err != nil {
		return nil, fmt.Errorf("querying vendor unlinked sales: %w", err)
	}

	return &d, nil
}

func GetVendorOrders(ctx context.Context, pool *Pool, vendorID string, page, limit int) (*PaginatedVendorOrders, error) {
	var total int
	err := pool.QueryRow(ctx, `
		SELECT COUNT(*) FROM sales_data WHERE supplier_name = ?
	`, vendorID).Scan(&total)
	if err != nil {
		return nil, fmt.Errorf("counting vendor orders: %w", err)
	}

	offset := (page - 1) * limit

	rows, err := pool.Query(ctx, linkedCTE+`
		SELECT s.id, s.order_no, s.order_date, s.invoice_no, s.invoice_date,
		       s.dealer_name, s.city, s.item_code, s.qty, s.selling_price,
		       s.total_amt, s.discount, pc.landed_cost,
		       CASE WHEN pc.landed_cost IS NOT NULL AND pc.landed_cost <> 0 AND s.total_amt IS NOT NULL
		            THEN (s.total_amt - pc.landed_cost) / pc.landed_cost * 100
		       END AS margin_pct
		FROM sales_data s
		LEFT JOIN pc ON pc.sales_id = s.id
		WHERE s.supplier_name = ?
		ORDER BY s.order_date IS NULL, s.order_date DESC, s.id DESC
		LIMIT ? OFFSET ?
	`, vendorID, limit, offset)
	if err != nil {
		return nil, fmt.Errorf("querying vendor orders: %w", err)
	}
	defer rows.Close()

	orders := []VendorOrder{}
	for rows.Next() {
		var o VendorOrder
		if err := rows.Scan(
			&o.ID, &o.OrderNo, &o.OrderDate, &o.InvoiceNo, &o.InvoiceDate,
			&o.DealerName, &o.City, &o.ItemCode, &o.Qty, &o.SellingPrice,
			&o.TotalAmt, &o.Discount, &o.LandedCost, &o.MarginPct,
		); err != nil {
			return nil, fmt.Errorf("scanning vendor order row: %w", err)
		}
		orders = append(orders, o)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterating vendor order rows: %w", err)
	}

	totalPages := (total + limit - 1) / limit
	if totalPages == 0 {
		totalPages = 1
	}

	return &PaginatedVendorOrders{
		Orders:     orders,
		Page:       page,
		Limit:      limit,
		Total:      total,
		TotalPages: totalPages,
	}, nil
}

// ---- Write operations -------------------------------------------------
// There is no vendor table any more, so these are no-ops that return
// ErrVendorReadOnly. They exist only so the existing handler still compiles.

type CreateVendorInput struct {
	Name          string
	City          *string
	ContactPerson *string
	Phone         *string
	Email         *string
	Address       *string
	GSTNumber     *string
	PANNumber     *string
	PaymentTerms  string
}

type UpdateVendorInput struct {
	Name          *string
	City          *string
	ContactPerson *string
	Phone         *string
	Email         *string
	Address       *string
	GSTNumber     *string
	PANNumber     *string
	PaymentTerms  *string
	Status        *string
	Rating        *int16
}

func CreateVendor(ctx context.Context, pool *Pool, input CreateVendorInput) (*Vendor, error) {
	return nil, ErrVendorReadOnly
}

func UpdateVendor(ctx context.Context, pool *Pool, vendorID string, input UpdateVendorInput) (*Vendor, error) {
	return nil, ErrVendorReadOnly
}

func DeactivateVendor(ctx context.Context, pool *Pool, vendorID string) (*Vendor, error) {
	return nil, ErrVendorReadOnly
}
