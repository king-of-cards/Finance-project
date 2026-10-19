package db

import (
	"context"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5/pgxpool"
)

type ReportRow []string

type ReportResult struct {
	Headers []string
	Rows    []ReportRow
}

// NOTE: PurchaseOrderFilters is assumed to already exist in your package with
// string fields VendorID, From, To. Now:
//   VendorID -> matches supplier_name (exact text, e.g. "Aakarshak Cards")
//   From/To  -> filter on order_date (sales-based reports)
//               or invoice_date (purchase-based reports: gst, procurement)

// purchase_data can have several rows per sales_id, so it is pre-aggregated
// to one row per sale before joining. This prevents double counting.
const purchaseAgg = `(SELECT sales_id,
		SUM(qty)          AS qty,
		SUM(total_cost)   AS cost,
		SUM(total_amount) AS total
	FROM purchase_data
	WHERE sales_id IS NOT NULL
	GROUP BY sales_id) p`

type reportSpec struct {
	Headers  []string
	SQL      string // %s = WHERE clause
	Alias    string // table alias used for filters ("s" = sales_data, "p" = purchase_data)
	DateCol  string // column used for From/To filter
	BaseCond string // always-applied condition (cleans junk rows)
}

var reportQueries = map[string]reportSpec{
	"daily": {
		Headers: []string{"Date", "Order Count", "Total Qty", "Sales Amount", "Purchase Cost"},
		Alias:   "s", DateCol: "order_date", BaseCond: "s.order_date IS NOT NULL",
		SQL: `SELECT s.order_date::text,
		             COUNT(DISTINCT s.order_no)::text,
		             COALESCE(SUM(s.qty),0)::text,
		             COALESCE(SUM(s.total_amt),0)::text,
		             COALESCE(SUM(p.total),0)::text
		      FROM sales_data s LEFT JOIN ` + purchaseAgg + ` ON p.sales_id = s.id
		      %s GROUP BY s.order_date ORDER BY s.order_date`,
	},
	"weekly": {
		Headers: []string{"Week Starting", "Order Count", "Total Qty", "Sales Amount", "Purchase Cost"},
		Alias:   "s", DateCol: "order_date", BaseCond: "s.order_date IS NOT NULL",
		SQL: `SELECT DATE_TRUNC('week', s.order_date)::date::text,
		             COUNT(DISTINCT s.order_no)::text,
		             COALESCE(SUM(s.qty),0)::text,
		             COALESCE(SUM(s.total_amt),0)::text,
		             COALESCE(SUM(p.total),0)::text
		      FROM sales_data s LEFT JOIN ` + purchaseAgg + ` ON p.sales_id = s.id
		      %s GROUP BY 1 ORDER BY 1`,
	},
	"monthly": {
		Headers: []string{"Month", "Order Count", "Total Qty", "Sales Amount", "Purchase Cost"},
		Alias:   "s", DateCol: "order_date", BaseCond: "s.order_date IS NOT NULL",
		SQL: `SELECT TO_CHAR(s.order_date,'YYYY-MM'),
		             COUNT(DISTINCT s.order_no)::text,
		             COALESCE(SUM(s.qty),0)::text,
		             COALESCE(SUM(s.total_amt),0)::text,
		             COALESCE(SUM(p.total),0)::text
		      FROM sales_data s LEFT JOIN ` + purchaseAgg + ` ON p.sales_id = s.id
		      %s GROUP BY 1 ORDER BY 1`,
	},
	// "vendor" key kept so your frontend doesn't break; it is now per supplier.
	"vendor": {
		Headers: []string{"Supplier", "Order Count", "Total Sales", "Total Purchase Cost", "Avg Discount %", "Margin %"},
		Alias:   "s", DateCol: "order_date", BaseCond: "s.order_date IS NOT NULL",
		SQL: `SELECT s.supplier_name,
		             COUNT(DISTINCT s.order_no)::text,
		             COALESCE(SUM(s.total_amt),0)::text,
		             COALESCE(SUM(p.total),0)::text,
		             COALESCE(ROUND(AVG(s.discount)*100,2),0)::text,
		             COALESCE(ROUND(
		                (SUM(s.total_amt) FILTER (WHERE p.sales_id IS NOT NULL) - SUM(p.total))
		                / NULLIF(SUM(s.total_amt) FILTER (WHERE p.sales_id IS NOT NULL),0) * 100, 2),0)::text
		      FROM sales_data s LEFT JOIN ` + purchaseAgg + ` ON p.sales_id = s.id
		      %s GROUP BY s.supplier_name ORDER BY s.supplier_name`,
	},
	// Only sales that are linked to a purchase row (sales_id) have a real margin.
	"margin": {
		Headers: []string{"Order No", "Supplier", "Item Code", "Qty", "Selling Total", "Purchase Cost", "Gross Profit", "Margin %"},
		Alias:   "s", DateCol: "order_date", BaseCond: "s.order_date IS NOT NULL",
		SQL: `SELECT COALESCE(s.order_no,''), s.supplier_name, COALESCE(s.item_code,''),
		             COALESCE(s.qty,0)::text,
		             COALESCE(s.total_amt,0)::text,
		             COALESCE(p.total,0)::text,
		             (COALESCE(s.total_amt,0) - COALESCE(p.total,0))::text,
		             COALESCE(ROUND((s.total_amt - p.total) / NULLIF(s.total_amt,0) * 100, 2),0)::text
		      FROM sales_data s JOIN ` + purchaseAgg + ` ON p.sales_id = s.id
		      %s ORDER BY s.order_date DESC, s.id DESC`,
	},
	// Pure purchase_data report: GST derived from total_incl_gst - total_excl_gst.
	"gst": {
		Headers: []string{"Invoice No", "Supplier", "Invoice Date", "Base Total", "GST %", "GST Amount", "Total incl. GST"},
		Alias:   "p", DateCol: "invoice_date", BaseCond: "p.total_excl_gst IS NOT NULL",
		SQL: `SELECT COALESCE(p.invoice_no,''), p.supplier_name, COALESCE(p.invoice_date::text,''),
		             p.total_excl_gst::text,
		             COALESCE(ROUND((p.total_incl_gst - p.total_excl_gst) / NULLIF(p.total_excl_gst,0) * 100, 2),0)::text,
		             COALESCE(p.total_incl_gst - p.total_excl_gst,0)::text,
		             COALESCE(p.total_incl_gst,0)::text
		      FROM purchase_data p
		      %s ORDER BY 5, p.invoice_date DESC`,
	},
	// No payment/due-date columns exist, so "payment" is now invoicing status of sales orders.
	"payment": {
		Headers: []string{"Order No", "Dealer", "Order Date", "Invoice No", "Invoice Date", "Amount", "Status"},
		Alias:   "s", DateCol: "order_date", BaseCond: "s.order_no IS NOT NULL AND s.order_date IS NOT NULL",
		SQL: `SELECT s.order_no, COALESCE(s.dealer_name,''), s.order_date::text,
		             COALESCE(s.invoice_no,''), COALESCE(s.invoice_date::text,''),
		             COALESCE(s.total_amt,0)::text,
		             CASE WHEN s.invoice_no IS NULL OR s.invoice_no = '' THEN 'Pending Invoice' ELSE 'Invoiced' END
		      FROM sales_data s
		      %s ORDER BY (s.invoice_no IS NULL OR s.invoice_no = '') DESC, s.order_date DESC`,
	},
	"procurement": {
		Headers: []string{"Invoice No", "Supplier", "Vendor Code", "Total Qty", "Total Cost", "Other Charges", "Total Amount", "Landing Cost/Unit"},
		Alias:   "p", DateCol: "invoice_date", BaseCond: "p.qty IS NOT NULL",
		SQL: `SELECT COALESCE(p.invoice_no,''), p.supplier_name, COALESCE(p.vendor_code,''),
		             p.qty::text,
		             COALESCE(p.total_cost,0)::text,
		             COALESCE(p.other_charges,0)::text,
		             COALESCE(p.total_amount,0)::text,
		             COALESCE(ROUND(p.total_amount / NULLIF(p.qty,0), 4),0)::text
		      FROM purchase_data p
		      %s ORDER BY p.invoice_date DESC NULLS LAST, p.id DESC`,
	},
	// Per item: what we sold vs. what it cost to buy (via sales_id link).
	"inventory-landing-cost": {
		Headers: []string{"Item Code", "Sold Qty", "Avg Rate/Unit", "Purchased Qty", "Landing Cost/Unit"},
		Alias:   "s", DateCol: "order_date",
		BaseCond: "s.item_code IS NOT NULL AND s.item_code <> '' AND s.qty > 0",
		SQL: `SELECT UPPER(TRIM(s.item_code)),
		             SUM(s.qty)::text,
		             COALESCE(ROUND(SUM(s.total_amt) / NULLIF(SUM(s.qty),0), 4),0)::text,
		             COALESCE(SUM(p.qty),0)::text,
		             COALESCE(ROUND(SUM(p.total) / NULLIF(SUM(p.qty),0), 4),0)::text
		      FROM sales_data s LEFT JOIN ` + purchaseAgg + ` ON p.sales_id = s.id
		      %s GROUP BY UPPER(TRIM(s.item_code)) ORDER BY 1`,
	},
}

func GetReport(ctx context.Context, pool *pgxpool.Pool, reportType string, filters PurchaseOrderFilters) (*ReportResult, error) {
	spec, ok := reportQueries[reportType]
	if !ok {
		return nil, fmt.Errorf("unknown report type: %s", reportType)
	}

	var args []interface{}
	var conditions []string
	argPos := 1

	if spec.BaseCond != "" {
		conditions = append(conditions, spec.BaseCond)
	}
	if filters.VendorID != "" { // now holds supplier_name
		conditions = append(conditions, fmt.Sprintf("%s.supplier_name = $%d", spec.Alias, argPos))
		args = append(args, filters.VendorID)
		argPos++
	}
	if filters.From != "" {
		conditions = append(conditions, fmt.Sprintf("%s.%s >= $%d::date", spec.Alias, spec.DateCol, argPos))
		args = append(args, filters.From)
		argPos++
	}
	if filters.To != "" {
		conditions = append(conditions, fmt.Sprintf("%s.%s <= $%d::date", spec.Alias, spec.DateCol, argPos))
		args = append(args, filters.To)
		argPos++
	}

	whereClause := ""
	if len(conditions) > 0 {
		whereClause = "WHERE " + strings.Join(conditions, " AND ")
	}

	query := fmt.Sprintf(spec.SQL, whereClause)

	rows, err := pool.Query(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("querying report %s: %w", reportType, err)
	}
	defer rows.Close()

	result := &ReportResult{Headers: spec.Headers}
	cols := len(spec.Headers)

	for rows.Next() {
		vals := make([]interface{}, cols)
		ptrs := make([]interface{}, cols)
		for i := range vals {
			ptrs[i] = &vals[i]
		}
		if err := rows.Scan(ptrs...); err != nil {
			return nil, fmt.Errorf("scanning report row: %w", err)
		}
		row := make(ReportRow, cols)
		for i, v := range vals {
			if v == nil {
				row[i] = ""
			} else if s, ok := v.(string); ok {
				row[i] = s
			} else {
				row[i] = fmt.Sprintf("%v", v)
			}
		}
		result.Rows = append(result.Rows, row)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterating report rows: %w", err)
	}

	return result, nil
}