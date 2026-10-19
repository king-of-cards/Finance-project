package db

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

// DashboardFilters keeps the same shape the handler already uses.
// VendorID now holds the supplier_name (vendor_id == name, see vendors.go).

// Kept only so the dashboard JSON shape stays the same. Always empty now.
type StatusHistoryEntry struct {
	HistoryID  int64     `json:"history_id"`
	FromStatus *string   `json:"from_status"`
	ToStatus   string    `json:"to_status"`
	ChangedAt  time.Time `json:"changed_at"`
}

type DashboardFilters struct {
	VendorID string
	From     string
	To       string
}

type KPIs struct {
	// Kept so the existing frontend keeps working
	TotalOrders   int     `json:"total_orders"`   // distinct sales order_no
	TotalSpend    float64 `json:"total_spend"`    // SUM(purchase_data.total_cost)
	ActiveVendors int     `json:"active_vendors"` // suppliers with activity in the last 90 days
	AvgMarginPct  float64 `json:"avg_margin_pct"` // profit / cost * 100 over OK orders

	// No equivalent in sales_data/purchase_data: always 0.
	// Replace these cards in the frontend with the new fields below.
	PendingApprovals int     `json:"pending_approvals"`
	OverdueOrders    int     `json:"overdue_orders"`
	TotalPaid        float64 `json:"total_paid"`
	AvgDeliveryDays  float64 `json:"avg_delivery_days"`

	// New
	TotalSales           float64 `json:"total_sales"`
	TotalQtySold         int     `json:"total_qty_sold"`
	TotalQtyPurchased    int     `json:"total_qty_purchased"`
	TotalOtherCharges    float64 `json:"total_other_charges"`
	TotalGST             float64 `json:"total_gst"`
	GrossMargin          float64 `json:"gross_margin"`
	MarginOrdersCounted  int     `json:"margin_orders_counted"`
	MarginOrdersExcluded int     `json:"margin_orders_excluded"`
	UnlinkedSalesRows    int     `json:"unlinked_sales_rows"`
}

type ChartPoint struct {
	Label string  `json:"label"`
	Value float64 `json:"value"`
}

type RecentSale struct {
	ID           int        `json:"id"`
	SupplierName string     `json:"supplier_name"`
	OrderNo      *string    `json:"order_no"`
	OrderDate    *time.Time `json:"order_date"`
	InvoiceNo    *string    `json:"invoice_no"`
	DealerName   *string    `json:"dealer_name"`
	City         *string    `json:"city"`
	Qty          *int       `json:"qty"`
	TotalAmt     *float64   `json:"total_amt"`
}

type RecentPurchase struct {
	ID              int        `json:"id"`
	SupplierName    string     `json:"supplier_name"`
	InvoiceNo       *string    `json:"invoice_no"`
	InvoiceDate     *time.Time `json:"invoice_date"`
	VendorCode      *string    `json:"vendor_code"`
	Qty             *int       `json:"qty"`
	TransporterName *string    `json:"transporter_name"`
	TotalCost       *float64   `json:"total_cost"`
}

type DashboardOverview struct {
	KPIs KPIs `json:"kpis"`

	// Existing keys (frontend compatible)
	MonthlyValue         []ChartPoint `json:"monthly_value"`          // purchases by month
	VendorWiseSpend      []ChartPoint `json:"vendor_wise_spend"`      // purchases by supplier (top 10)
	LandingCostTrend     []ChartPoint `json:"landing_cost_trend"`     // total_cost + other_charges by month
	MarginTrend          []ChartPoint `json:"margin_trend"`           // margin % by month
	TransportTrend       []ChartPoint `json:"transport_trend"`        // other_charges by month
	PendingApprovalTrend []ChartPoint `json:"pending_approval_trend"` // not available: empty
	VendorPerformance    []ChartPoint `json:"vendor_performance"`     // not available: empty

	RecentOrders        []PurchaseOrder      `json:"recent_orders"`         // not available: empty
	RecentStatusChanges []StatusHistoryEntry `json:"recent_status_changes"` // not available: empty
	RecentComments      []Comment            `json:"recent_comments"`       // not available: empty

	// New
	SalesByMonth    []ChartPoint     `json:"sales_by_month"`
	MarginByVendor  []ChartPoint     `json:"margin_by_vendor"`
	RecentSales     []RecentSale     `json:"recent_sales"`
	RecentPurchases []RecentPurchase `json:"recent_purchases"`
}

func GetDashboardOverview(ctx context.Context, pool *pgxpool.Pool, filters DashboardFilters) (*DashboardOverview, error) {
	f := AnalyticsFilters{From: filters.From, To: filters.To, Supplier: filters.VendorID}

	d := DashboardOverview{
		PendingApprovalTrend: []ChartPoint{},
		VendorPerformance:    []ChartPoint{},
		RecentOrders:         []PurchaseOrder{},
		RecentStatusChanges:  []StatusHistoryEntry{},
		RecentComments:       []Comment{},
		RecentSales:          []RecentSale{},
		RecentPurchases:      []RecentPurchase{},
	}
	var err error

	// ---------- Sales KPIs ----------
	where, args := f.build("order_date", "supplier_name", "region")
	err = pool.QueryRow(ctx, fmt.Sprintf(`
		SELECT COUNT(DISTINCT order_no),
		       COALESCE(SUM(total_amt), 0),
		       COALESCE(SUM(qty), 0)
		FROM sales_data %s
	`, where), args...).Scan(&d.KPIs.TotalOrders, &d.KPIs.TotalSales, &d.KPIs.TotalQtySold)
	if err != nil {
		return nil, fmt.Errorf("sales KPIs: %w", err)
	}

	// ---------- Purchase KPIs ----------
	where, args = f.build("invoice_date", "supplier_name", "region")
	err = pool.QueryRow(ctx, fmt.Sprintf(`
		SELECT COALESCE(SUM(total_cost), 0),
		       COALESCE(SUM(other_charges), 0),
		       COALESCE(SUM(COALESCE(total_incl_gst, 0) - COALESCE(total_excl_gst, 0)), 0),
		       COALESCE(SUM(qty), 0)
		FROM purchase_data %s
	`, where), args...).Scan(&d.KPIs.TotalSpend, &d.KPIs.TotalOtherCharges, &d.KPIs.TotalGST, &d.KPIs.TotalQtyPurchased)
	if err != nil {
		return nil, fmt.Errorf("purchase KPIs: %w", err)
	}

	// ---------- Margin KPIs (order-level, profit / cost * 100, see margin.go) ----------
	ms, err := GetMarginSummary(ctx, pool, f)
	if err != nil {
		return nil, fmt.Errorf("margin KPIs: %w", err)
	}
	d.KPIs.GrossMargin = ms.Profit
	d.KPIs.AvgMarginPct = ms.MarginPct
	d.KPIs.MarginOrdersCounted = ms.OKOrders
	d.KPIs.MarginOrdersExcluded = ms.ExcludedOrders

	where, args = f.build("s.order_date", "s.supplier_name", "s.region",
		"NOT EXISTS (SELECT 1 FROM purchase_data p WHERE p.sales_id = s.id)")
	err = pool.QueryRow(ctx, fmt.Sprintf(`SELECT COUNT(*) FROM sales_data s %s`, where), args...).
		Scan(&d.KPIs.UnlinkedSalesRows)
	if err != nil {
		return nil, fmt.Errorf("unlinked sales: %w", err)
	}

	// ---------- Active vendors (not affected by filters) ----------
	err = pool.QueryRow(ctx,
		`SELECT COUNT(*) FROM (`+vendorSelect()+`) v WHERE v.status = 'Active'`,
	).Scan(&d.KPIs.ActiveVendors)
	if err != nil {
		return nil, fmt.Errorf("active vendors: %w", err)
	}

	// ---------- Charts ----------
	byMonth := func(table, dateCol, agg string) ([]ChartPoint, error) {
		w, a := f.build(dateCol, "supplier_name", "region", dateCol+" IS NOT NULL")
		return fetchChart(ctx, pool, fmt.Sprintf(`
			SELECT to_char(date_trunc('month', %s), 'YYYY-MM'), COALESCE(%s, 0)
			FROM %s %s
			GROUP BY 1 ORDER BY 1
		`, dateCol, agg, table, w), a...)
	}

	if d.MonthlyValue, err = byMonth("purchase_data", "invoice_date", "SUM(total_cost)"); err != nil {
		return nil, fmt.Errorf("monthly_value: %w", err)
	}
	if d.LandingCostTrend, err = byMonth("purchase_data", "invoice_date",
		"SUM(COALESCE(total_cost, 0) + COALESCE(other_charges, 0))"); err != nil {
		return nil, fmt.Errorf("landing_cost_trend: %w", err)
	}
	if d.TransportTrend, err = byMonth("purchase_data", "invoice_date", "SUM(other_charges)"); err != nil {
		return nil, fmt.Errorf("transport_trend: %w", err)
	}
	if d.SalesByMonth, err = byMonth("sales_data", "order_date", "SUM(total_amt)"); err != nil {
		return nil, fmt.Errorf("sales_by_month: %w", err)
	}

	where, args = f.build("invoice_date", "supplier_name", "region")
	if d.VendorWiseSpend, err = fetchChart(ctx, pool, fmt.Sprintf(`
		SELECT supplier_name, COALESCE(SUM(total_cost), 0)
		FROM purchase_data %s
		GROUP BY supplier_name ORDER BY 2 DESC LIMIT 10
	`, where), args...); err != nil {
		return nil, fmt.Errorf("vendor_wise_spend: %w", err)
	}

	if d.MarginTrend, err = getMarginChart(ctx, pool, f, monthLabelExpr, "order_date IS NOT NULL"); err != nil {
		return nil, fmt.Errorf("margin_trend: %w", err)
	}
	if d.MarginByVendor, err = getMarginChart(ctx, pool, f, "supplier_name"); err != nil {
		return nil, fmt.Errorf("margin_by_vendor: %w", err)
	}

	// ---------- Recent activity ----------
	where, args = f.build("order_date", "supplier_name", "region")
	saleRows, err := pool.Query(ctx, fmt.Sprintf(`
		SELECT id, supplier_name, order_no, order_date, invoice_no, dealer_name, city, qty, total_amt
		FROM sales_data %s
		ORDER BY order_date DESC NULLS LAST, id DESC
		LIMIT 5
	`, where), args...)
	if err != nil {
		return nil, fmt.Errorf("recent_sales: %w", err)
	}
	for saleRows.Next() {
		var s RecentSale
		if err := saleRows.Scan(&s.ID, &s.SupplierName, &s.OrderNo, &s.OrderDate, &s.InvoiceNo,
			&s.DealerName, &s.City, &s.Qty, &s.TotalAmt); err != nil {
			saleRows.Close()
			return nil, fmt.Errorf("scanning recent sale: %w", err)
		}
		d.RecentSales = append(d.RecentSales, s)
	}
	saleRows.Close()

	where, args = f.build("invoice_date", "supplier_name", "region")
	purRows, err := pool.Query(ctx, fmt.Sprintf(`
		SELECT id, supplier_name, invoice_no, invoice_date, vendor_code, qty, transporter_name, total_cost
		FROM purchase_data %s
		ORDER BY invoice_date DESC NULLS LAST, id DESC
		LIMIT 5
	`, where), args...)
	if err != nil {
		return nil, fmt.Errorf("recent_purchases: %w", err)
	}
	for purRows.Next() {
		var p RecentPurchase
		if err := purRows.Scan(&p.ID, &p.SupplierName, &p.InvoiceNo, &p.InvoiceDate, &p.VendorCode,
			&p.Qty, &p.TransporterName, &p.TotalCost); err != nil {
			purRows.Close()
			return nil, fmt.Errorf("scanning recent purchase: %w", err)
		}
		d.RecentPurchases = append(d.RecentPurchases, p)
	}
	purRows.Close()

	return &d, nil
}
