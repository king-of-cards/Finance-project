package db

import (
	"context"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5/pgxpool"
)

// AnalyticsFilters are optional filters. Empty string = no filter.
// From/To are "YYYY-MM-DD". Dates apply to sales_data.order_date and
// purchase_data.invoice_date respectively.
type AnalyticsFilters struct {
	From     string
	To       string
	Supplier string
	Region   string
}

// build returns a WHERE clause (or "") and its args.
// extra conditions are appended as-is (no user input in them).
func (f AnalyticsFilters) build(dateCol, supplierCol, regionCol string, extra ...string) (string, []interface{}) {
	var conds []string
	var args []interface{}

	add := func(cond string, v interface{}) {
		args = append(args, v)
		conds = append(conds, fmt.Sprintf(cond, len(args)))
	}

	if f.From != "" {
		add(dateCol+" >= $%d::date", f.From)
	}
	if f.To != "" {
		add(dateCol+" <= $%d::date", f.To)
	}
	if f.Supplier != "" {
		add(supplierCol+" = $%d", f.Supplier)
	}
	if f.Region != "" {
		add(regionCol+" = $%d", f.Region)
	}
	conds = append(conds, extra...)

	if len(conds) == 0 {
		return "", args
	}
	return "WHERE " + strings.Join(conds, " AND "), args
}

type AnalyticsKPIs struct {
	// Sales side
	TotalOrders      int     `json:"total_orders"`
	TotalInvoices    int     `json:"total_invoices"`
	TotalSalesAmount float64 `json:"total_sales_amount"`
	TotalQtySold     int     `json:"total_qty_sold"`
	AvgSellingPrice  float64 `json:"avg_selling_price"`
	AvgDiscount      float64 `json:"avg_discount"`
	UniqueDealers    int     `json:"unique_dealers"`
	UniqueCities     int     `json:"unique_cities"`
	UniqueSuppliers  int     `json:"unique_suppliers"`

	// Purchase side
	TotalPurchaseRows   int     `json:"total_purchase_rows"`
	TotalCost           float64 `json:"total_cost"`
	TotalOtherCharges   float64 `json:"total_other_charges"`
	TotalExclGST        float64 `json:"total_excl_gst"`
	TotalInclGST        float64 `json:"total_incl_gst"`
	TotalGST            float64 `json:"total_gst"` // incl - excl
	TotalPurchaseAmount float64 `json:"total_purchase_amount"`
	TotalQtyPurchased   int     `json:"total_qty_purchased"`
	AvgCostPrice        float64 `json:"avg_cost_price"`
	UniqueTransporters  int     `json:"unique_transporters"`

	// Margin (only sales rows that have a linked purchase row via sales_id)
	LinkedSalesAmount    float64 `json:"linked_sales_amount"`
	LinkedLandedCost     float64 `json:"linked_landed_cost"` // total_cost + other_charges
	GrossMargin          float64 `json:"gross_margin"`
	GrossMarginPct       float64 `json:"gross_margin_pct"`       // profit / cost * 100, OK orders only
	MarginOrdersCounted  int     `json:"margin_orders_counted"`  // orders with status OK
	MarginOrdersExcluded int     `json:"margin_orders_excluded"` // orders skipped (missing cost/link etc.)
	UnlinkedSalesRows    int     `json:"unlinked_sales_rows"`
}

type AnalyticsOverview struct {
	KPIs AnalyticsKPIs `json:"kpis"`

	// Sales charts
	SalesBySupplier []ChartPoint `json:"sales_by_supplier"`
	SalesByRegion   []ChartPoint `json:"sales_by_region"`
	SalesByMonth    []ChartPoint `json:"sales_by_month"`
	QtySoldByMonth  []ChartPoint `json:"qty_sold_by_month"`
	TopDealers      []ChartPoint `json:"top_dealers"`
	TopCities       []ChartPoint `json:"top_cities"`
	TopItems        []ChartPoint `json:"top_items"`

	// Purchase charts
	PurchaseBySupplier    []ChartPoint `json:"purchase_by_supplier"`
	PurchaseByMonth       []ChartPoint `json:"purchase_by_month"`
	GSTByMonth            []ChartPoint `json:"gst_by_month"`
	PurchaseByTransporter []ChartPoint `json:"purchase_by_transporter"`
	CostBreakdown         []ChartPoint `json:"cost_breakdown"`

	// Margin
	MarginBySupplier []ChartPoint `json:"margin_by_supplier"` // margin %
}

// linkedCTE aggregates purchase rows per sales row so one-to-many links
// don't double count sales amounts.
const linkedCTE = `
	WITH pc AS (
		SELECT sales_id,
		       SUM(COALESCE(total_cost, 0) + COALESCE(other_charges, 0)) AS landed_cost
		FROM purchase_data
		WHERE sales_id IS NOT NULL
		GROUP BY sales_id
	)
`

func GetAnalyticsOverview(ctx context.Context, pool *pgxpool.Pool, filters AnalyticsFilters) (*AnalyticsOverview, error) {
	var a AnalyticsOverview
	var err error

	// ---------- Sales KPIs ----------
	where, args := filters.build("order_date", "supplier_name", "region")
	err = pool.QueryRow(ctx, fmt.Sprintf(`
		SELECT
			COUNT(DISTINCT order_no),
			COUNT(DISTINCT invoice_no),
			COALESCE(SUM(total_amt), 0),
			COALESCE(SUM(qty), 0),
			COALESCE(AVG(selling_price), 0),
			COALESCE(AVG(discount), 0),
			COUNT(DISTINCT dealer_name),
			COUNT(DISTINCT city),
			COUNT(DISTINCT supplier_name)
		FROM sales_data
		%s
	`, where), args...).Scan(
		&a.KPIs.TotalOrders, &a.KPIs.TotalInvoices, &a.KPIs.TotalSalesAmount,
		&a.KPIs.TotalQtySold, &a.KPIs.AvgSellingPrice, &a.KPIs.AvgDiscount,
		&a.KPIs.UniqueDealers, &a.KPIs.UniqueCities, &a.KPIs.UniqueSuppliers,
	)
	if err != nil {
		return nil, fmt.Errorf("fetching sales KPIs: %w", err)
	}

	// ---------- Purchase KPIs ----------
	where, args = filters.build("invoice_date", "supplier_name", "region")
	err = pool.QueryRow(ctx, fmt.Sprintf(`
		SELECT
			COUNT(*),
			COALESCE(SUM(total_cost), 0),
			COALESCE(SUM(other_charges), 0),
			COALESCE(SUM(total_excl_gst), 0),
			COALESCE(SUM(total_incl_gst), 0),
			COALESCE(SUM(total_cost), 0),
			COALESCE(SUM(qty), 0),
			COALESCE(AVG(cost_price), 0),
			COUNT(DISTINCT transporter_name)
		FROM purchase_data
		%s
	`, where), args...).Scan(
		&a.KPIs.TotalPurchaseRows, &a.KPIs.TotalCost, &a.KPIs.TotalOtherCharges,
		&a.KPIs.TotalExclGST, &a.KPIs.TotalInclGST, &a.KPIs.TotalPurchaseAmount,
		&a.KPIs.TotalQtyPurchased, &a.KPIs.AvgCostPrice, &a.KPIs.UniqueTransporters,
	)
	if err != nil {
		return nil, fmt.Errorf("fetching purchase KPIs: %w", err)
	}
	a.KPIs.TotalGST = a.KPIs.TotalInclGST - a.KPIs.TotalExclGST

	// ---------- Margin KPIs (order-level, profit / cost * 100, see margin.go) ----------
	ms, err := GetMarginSummary(ctx, pool, filters)
	if err != nil {
		return nil, fmt.Errorf("fetching margin KPIs: %w", err)
	}
	a.KPIs.LinkedSalesAmount = ms.Sales
	a.KPIs.LinkedLandedCost = ms.Cost
	a.KPIs.GrossMargin = ms.Profit
	a.KPIs.GrossMarginPct = ms.MarginPct
	a.KPIs.MarginOrdersCounted = ms.OKOrders
	a.KPIs.MarginOrdersExcluded = ms.ExcludedOrders

	where, args = filters.build("s.order_date", "s.supplier_name", "s.region",
		"NOT EXISTS (SELECT 1 FROM purchase_data p WHERE p.sales_id = s.id)")
	err = pool.QueryRow(ctx, fmt.Sprintf(`
		SELECT COUNT(*) FROM sales_data s %s
	`, where), args...).Scan(&a.KPIs.UnlinkedSalesRows)
	if err != nil {
		return nil, fmt.Errorf("fetching unlinked sales count: %w", err)
	}

	// ---------- Sales charts ----------
	sw, sargs := filters.build("order_date", "supplier_name", "region")
	swNN, sargsNN := filters.build("order_date", "supplier_name", "region", "order_date IS NOT NULL")

	if a.SalesBySupplier, err = fetchChart(ctx, pool, fmt.Sprintf(`
		SELECT supplier_name, COALESCE(SUM(total_amt), 0)
		FROM sales_data %s GROUP BY supplier_name ORDER BY 2 DESC
	`, sw), sargs...); err != nil {
		return nil, fmt.Errorf("sales_by_supplier: %w", err)
	}

	if a.SalesByRegion, err = fetchChart(ctx, pool, fmt.Sprintf(`
		SELECT COALESCE(region, 'Unknown'), COALESCE(SUM(total_amt), 0)
		FROM sales_data %s GROUP BY 1 ORDER BY 2 DESC
	`, sw), sargs...); err != nil {
		return nil, fmt.Errorf("sales_by_region: %w", err)
	}

	if a.SalesByMonth, err = fetchChart(ctx, pool, fmt.Sprintf(`
		SELECT to_char(date_trunc('month', order_date), 'YYYY-MM'), COALESCE(SUM(total_amt), 0)
		FROM sales_data %s GROUP BY 1 ORDER BY 1
	`, swNN), sargsNN...); err != nil {
		return nil, fmt.Errorf("sales_by_month: %w", err)
	}

	if a.QtySoldByMonth, err = fetchChart(ctx, pool, fmt.Sprintf(`
		SELECT to_char(date_trunc('month', order_date), 'YYYY-MM'), COALESCE(SUM(qty), 0)
		FROM sales_data %s GROUP BY 1 ORDER BY 1
	`, swNN), sargsNN...); err != nil {
		return nil, fmt.Errorf("qty_sold_by_month: %w", err)
	}

	if a.TopDealers, err = fetchChart(ctx, pool, fmt.Sprintf(`
		SELECT COALESCE(dealer_name, 'Unknown'), COALESCE(SUM(total_amt), 0)
		FROM sales_data %s GROUP BY 1 ORDER BY 2 DESC LIMIT 10
	`, sw), sargs...); err != nil {
		return nil, fmt.Errorf("top_dealers: %w", err)
	}

	if a.TopCities, err = fetchChart(ctx, pool, fmt.Sprintf(`
		SELECT COALESCE(city, 'Unknown'), COALESCE(SUM(total_amt), 0)
		FROM sales_data %s GROUP BY 1 ORDER BY 2 DESC LIMIT 10
	`, sw), sargs...); err != nil {
		return nil, fmt.Errorf("top_cities: %w", err)
	}

	if a.TopItems, err = fetchChart(ctx, pool, fmt.Sprintf(`
		SELECT COALESCE(item_code, 'Unknown'), COALESCE(SUM(qty), 0)
		FROM sales_data %s GROUP BY 1 ORDER BY 2 DESC LIMIT 10
	`, sw), sargs...); err != nil {
		return nil, fmt.Errorf("top_items: %w", err)
	}

	// ---------- Purchase charts ----------
	pw, pargs := filters.build("invoice_date", "supplier_name", "region")
	pwNN, pargsNN := filters.build("invoice_date", "supplier_name", "region", "invoice_date IS NOT NULL")

	if a.PurchaseBySupplier, err = fetchChart(ctx, pool, fmt.Sprintf(`
		SELECT supplier_name, COALESCE(SUM(total_cost), 0)
		FROM purchase_data %s GROUP BY supplier_name ORDER BY 2 DESC
	`, pw), pargs...); err != nil {
		return nil, fmt.Errorf("purchase_by_supplier: %w", err)
	}

	if a.PurchaseByMonth, err = fetchChart(ctx, pool, fmt.Sprintf(`
		SELECT to_char(date_trunc('month', invoice_date), 'YYYY-MM'), COALESCE(SUM(total_cost), 0)
		FROM purchase_data %s GROUP BY 1 ORDER BY 1
	`, pwNN), pargsNN...); err != nil {
		return nil, fmt.Errorf("purchase_by_month: %w", err)
	}

	if a.GSTByMonth, err = fetchChart(ctx, pool, fmt.Sprintf(`
		SELECT to_char(date_trunc('month', invoice_date), 'YYYY-MM'),
		       COALESCE(SUM(COALESCE(total_incl_gst, 0) - COALESCE(total_excl_gst, 0)), 0)
		FROM purchase_data %s GROUP BY 1 ORDER BY 1
	`, pwNN), pargsNN...); err != nil {
		return nil, fmt.Errorf("gst_by_month: %w", err)
	}

	if a.PurchaseByTransporter, err = fetchChart(ctx, pool, fmt.Sprintf(`
		SELECT COALESCE(transporter_name, 'Unknown'), COALESCE(SUM(total_cost), 0)
		FROM purchase_data %s GROUP BY 1 ORDER BY 2 DESC
	`, pw), pargs...); err != nil {
		return nil, fmt.Errorf("purchase_by_transporter: %w", err)
	}

	// Replaces the old charge_type_breakdown: built from the KPIs we already have.
	a.CostBreakdown = []ChartPoint{
		{Label: "Base Cost", Value: a.KPIs.TotalCost},
		{Label: "Other Charges", Value: a.KPIs.TotalOtherCharges},
		{Label: "GST", Value: a.KPIs.TotalGST},
	}

	// ---------- Margin % by supplier (profit / cost * 100, OK orders only) ----------
	if a.MarginBySupplier, err = getMarginChart(ctx, pool, filters, "supplier_name"); err != nil {
		return nil, fmt.Errorf("margin_by_supplier: %w", err)
	}

	return &a, nil
}

// fetchChart runs a query returning (label, value) rows.
func fetchChart(ctx context.Context, pool *pgxpool.Pool, query string, args ...interface{}) ([]ChartPoint, error) {
	rows, err := pool.Query(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	points := []ChartPoint{}
	for rows.Next() {
		var cp ChartPoint
		if err := rows.Scan(&cp.Label, &cp.Value); err != nil {
			return nil, err
		}
		points = append(points, cp)
	}
	return points, rows.Err()
}

// =====================================================================
// Order-level margin (shared by analytics, dashboard and vendor detail)
// =====================================================================

// Margin logic (mirrors the frontend rules, plus a per-item quantity check):
//
//	order  = all sales rows sharing supplier_name + order_no
//	item   = sales rows of one order sharing item_code. Rows of the same item
//	         are added together (sales, qty, linked purchases) before checking.
//	cost   = sum of every purchase linked (sales_id) to the order's rows;
//	         cost of a purchase = total_cost + other_charges; NULL total_cost = cost missing
//	status = first match of:
//	           no order_no                               -> "Sample / no-order cost"
//	           no purchases at all                       -> "No purchase linked"
//	           an item with no purchase                  -> "Some cards have no purchase"
//	           a purchase with no total_cost             -> "Some purchases have no cost"
//	           a sales row with no total_amt             -> "Sales total missing"
//	           an item whose sold qty != purchased qty   -> "Quantity mismatch"
//	           otherwise                                 -> "OK"
//	profit = sales - cost            (only when status == OK)
//	margin = profit / cost * 100     (only when status == OK and cost != 0)
//
// orderMarginCTE defines a CTE named `om`, one row per order, to be followed
// by a SELECT ... FROM om.
const orderMarginCTE = `
	WITH line_cost AS (
		SELECT sales_id,
		       COUNT(*)          AS n_purch,
		       COUNT(total_cost) AS n_with_cost,
		       SUM(qty)          AS bought_qty,
		       SUM(COALESCE(total_cost, 0) + COALESCE(other_charges, 0)) AS cost
		FROM purchase_data
		WHERE sales_id IS NOT NULL
		GROUP BY sales_id
	),
	lines AS (
		SELECT s.id, s.supplier_name, s.region, s.order_no, s.order_date, s.item_code,
		       s.total_amt, s.qty AS sold_qty,
		       COALESCE(lc.n_purch, 0)      AS n_purch,
		       COALESCE(lc.n_with_cost, 0)  AS n_with_cost,
		       lc.bought_qty                AS bought_qty,
		       COALESCE(lc.cost, 0)         AS cost
		FROM sales_data s
		LEFT JOIN line_cost lc ON lc.sales_id = s.id
	),
	items AS (
		SELECT supplier_name, order_no, item_code,
		       MIN(region)                                AS region,
		       MIN(order_date)                            AS order_date,
		       COUNT(*)                                   AS card_rows,
		       COALESCE(SUM(total_amt), 0)                AS sales,
		       COALESCE(SUM(cost), 0)                     AS cost,
		       SUM(n_purch)                               AS n_purch,
		       SUM(n_with_cost)                           AS n_with_cost,
		       SUM(sold_qty)                              AS sold_qty,
		       SUM(bought_qty)                            AS bought_qty,
		       COUNT(*) FILTER (WHERE total_amt IS NULL)  AS sales_missing
		FROM lines
		GROUP BY supplier_name, order_no, item_code
	),
	orders AS (
		SELECT supplier_name,
		       order_no,
		       MIN(region)                                 AS region,
		       MIN(order_date)                             AS order_date,
		       COUNT(*)                                    AS items,
		       COALESCE(SUM(sales), 0)                     AS sales,
		       COALESCE(SUM(cost), 0)                      AS cost,
		       SUM(n_purch)                                AS purchases,
		       COUNT(*) FILTER (WHERE n_purch = 0)         AS items_without_purchase,
		       SUM(n_purch - n_with_cost)                  AS purchases_without_cost,
		       SUM(sales_missing)                          AS sales_missing,
		       COUNT(*) FILTER (
		           WHERE n_purch > 0
		             AND sold_qty IS NOT NULL
		             AND bought_qty IS NOT NULL
		             AND sold_qty <> bought_qty
		       )                                           AS qty_mismatch_items
		FROM items
		GROUP BY supplier_name, order_no
	),
	om AS (
		SELECT orders.*,
		       CASE
		         WHEN order_no IS NULL OR btrim(order_no) = '' THEN 'Sample / no-order cost'
		         WHEN purchases = 0                            THEN 'No purchase linked'
		         WHEN items_without_purchase > 0               THEN 'Some cards have no purchase'
		         WHEN purchases_without_cost > 0               THEN 'Some purchases have no cost'
		         WHEN sales_missing > 0                        THEN 'Sales total missing'
		         WHEN qty_mismatch_items > 0                   THEN 'Quantity mismatch'
		         ELSE 'OK'
		       END AS status
		FROM orders
	)
`

type MarginSummary struct {
	Sales          float64 // sales of OK orders
	Cost           float64 // cost of OK orders
	Profit         float64
	MarginPct      float64 // profit / cost * 100
	OKOrders       int
	ExcludedOrders int
}

func marginPct(profit, cost float64) float64 {
	if cost == 0 {
		return 0
	}
	return profit / cost * 100
}

// GetMarginSummary applies f (date on order_date, supplier, region) to orders.
func GetMarginSummary(ctx context.Context, pool *pgxpool.Pool, f AnalyticsFilters) (MarginSummary, error) {
	var m MarginSummary
	where, args := f.build("order_date", "supplier_name", "region")

	err := pool.QueryRow(ctx, orderMarginCTE+fmt.Sprintf(`
		SELECT COALESCE(SUM(sales) FILTER (WHERE status = 'OK'), 0),
		       COALESCE(SUM(cost)  FILTER (WHERE status = 'OK'), 0),
		       COUNT(*) FILTER (WHERE status = 'OK'),
		       COUNT(*) FILTER (WHERE status <> 'OK')
		FROM om %s
	`, where), args...).Scan(&m.Sales, &m.Cost, &m.OKOrders, &m.ExcludedOrders)
	if err != nil {
		return m, fmt.Errorf("margin summary: %w", err)
	}
	m.Profit = m.Sales - m.Cost
	m.MarginPct = marginPct(m.Profit, m.Cost)
	return m, nil
}

// getMarginChart returns margin % (profit / cost * 100) of OK orders grouped by labelExpr,
// which must be an expression over om columns, e.g. "supplier_name".
func getMarginChart(ctx context.Context, pool *pgxpool.Pool, f AnalyticsFilters, labelExpr string, extraConds ...string) ([]ChartPoint, error) {
	conds := append([]string{"status = 'OK'"}, extraConds...)
	where, args := f.build("order_date", "supplier_name", "region", conds...)

	return fetchChart(ctx, pool, orderMarginCTE+fmt.Sprintf(`
		SELECT %s,
		       COALESCE((SUM(sales) - SUM(cost)) / NULLIF(SUM(cost), 0) * 100, 0)
		FROM om %s
		GROUP BY 1 ORDER BY 1
	`, labelExpr, where), args...)
}

const monthLabelExpr = "to_char(date_trunc('month', order_date), 'YYYY-MM')"
