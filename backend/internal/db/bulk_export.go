package db

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

// Most rows one export may return. Larger results ask the user to narrow the filters.
const MaxExportRows = 50000

var (
	ErrTooManyRows = errors.New("too many rows to export")
	ErrBadFilter   = errors.New("invalid filter")
)

// The same filters as the Vendor Entries page.
type ExportFilter struct {
	Supplier string
	From, To string // YYYY-MM-DD
	Search   string
}

// where builds the WHERE clause and its arguments.
func (f ExportFilter) where(supplierCol, dateCol string, searchCols []string) (string, []any, error) {
	var conds []string
	var args []any
	add := func(cond string, v any) {
		args = append(args, v)
		conds = append(conds, strings.ReplaceAll(cond, "?", fmt.Sprintf("$%d", len(args))))
	}

	if f.Supplier != "" {
		add(supplierCol+" = ?", f.Supplier)
	}
	if f.From != "" {
		t, err := time.Parse("2006-01-02", f.From)
		if err != nil {
			return "", nil, fmt.Errorf("%w: from must be YYYY-MM-DD", ErrBadFilter)
		}
		add(dateCol+" >= ?", t)
	}
	if f.To != "" {
		t, err := time.Parse("2006-01-02", f.To)
		if err != nil {
			return "", nil, fmt.Errorf("%w: to must be YYYY-MM-DD", ErrBadFilter)
		}
		add(dateCol+" <= ?", t)
	}
	if f.Search != "" {
		args = append(args, "%"+f.Search+"%")
		n := len(args)
		parts := make([]string, len(searchCols))
		for i, c := range searchCols {
			parts[i] = fmt.Sprintf("%s ILIKE $%d", c, n)
		}
		conds = append(conds, "("+strings.Join(parts, " OR ")+")")
	}

	if len(conds) == 0 {
		return "", args, nil
	}
	return "WHERE " + strings.Join(conds, " AND "), args, nil
}

// val turns a nullable column into a cell value (nil = empty cell).
func val[T any](p *T) any {
	if p == nil {
		return nil
	}
	return *p
}

// ExportSales returns one []any per row, in the same column order as SalesTemplateHeaders.
func ExportSales(ctx context.Context, pool *pgxpool.Pool, f ExportFilter) ([][]any, error) {
	where, args, err := f.where("supplier_name", "order_date",
		[]string{"order_no", "invoice_no", "dealer_name", "item_code"})
	if err != nil {
		return nil, err
	}

	q, err := pool.Query(ctx, fmt.Sprintf(`
		SELECT supplier_name, region, branch, order_no, order_date, invoice_no, invoice_date,
		       dealer_name, city, item_code, qty, selling_price, total_amt, discount, remarks
		FROM sales_data %s
		ORDER BY order_date DESC NULLS LAST, id DESC
		LIMIT %d`, where, MaxExportRows+1), args...)
	if err != nil {
		return nil, fmt.Errorf("exporting sales data: %w", err)
	}
	defer q.Close()

	var out [][]any
	for q.Next() {
		var supplier, region, branch, orderNo, invoiceNo, dealer, city, sku, remarks *string
		var orderDate, invoiceDate *time.Time
		var qty *int
		var price, total, discount *float64
		if err := q.Scan(&supplier, &region, &branch, &orderNo, &orderDate, &invoiceNo, &invoiceDate,
			&dealer, &city, &sku, &qty, &price, &total, &discount, &remarks); err != nil {
			return nil, fmt.Errorf("reading sales data: %w", err)
		}
		out = append(out, []any{
			val(supplier), val(region), val(branch), val(orderNo), val(orderDate), val(invoiceNo), val(invoiceDate),
			val(dealer), val(city), val(sku), val(qty), val(price), val(total), val(discount), val(remarks),
		})
		if len(out) > MaxExportRows {
			return nil, ErrTooManyRows
		}
	}
	if err := q.Err(); err != nil {
		return nil, fmt.Errorf("reading sales data: %w", err)
	}
	return out, nil
}

// ExportPurchases returns one []any per row, in the same column order as PurchaseTemplateHeaders.
// Order No and Item Code come from the linked sales row.
func ExportPurchases(ctx context.Context, pool *pgxpool.Pool, f ExportFilter) ([][]any, error) {
	where, args, err := f.where("p.supplier_name", "p.invoice_date",
		[]string{"p.invoice_no", "p.vendor_code", "s.order_no", "s.dealer_name", "s.item_code"})
	if err != nil {
		return nil, err
	}

	q, err := pool.Query(ctx, fmt.Sprintf(`
		SELECT p.supplier_name, p.region, p.invoice_no, p.invoice_date, p.vendor_code, p.qty, p.cost_price,
		       p.total_cost, p.other_charges, p.total_excl_gst, p.total_incl_gst, p.transporter_name,
		       p.total_amount, p.remarks, s.order_no, s.item_code
		FROM purchase_data p
		LEFT JOIN sales_data s ON s.id = p.sales_id
		%s
		ORDER BY p.invoice_date DESC NULLS LAST, p.id DESC
		LIMIT %d`, where, MaxExportRows+1), args...)
	if err != nil {
		return nil, fmt.Errorf("exporting purchase data: %w", err)
	}
	defer q.Close()

	var out [][]any
	for q.Next() {
		var supplier, region, invoiceNo, vendorCode, transporter, remarks, orderNo, sku *string
		var invoiceDate *time.Time
		var qty *int
		var costPrice, totalCost, other, excl, incl, amount *float64
		if err := q.Scan(&supplier, &region, &invoiceNo, &invoiceDate, &vendorCode, &qty, &costPrice,
			&totalCost, &other, &excl, &incl, &transporter, &amount, &remarks, &orderNo, &sku); err != nil {
			return nil, fmt.Errorf("reading purchase data: %w", err)
		}
		out = append(out, []any{
			val(supplier), val(region), val(invoiceNo), val(invoiceDate), val(vendorCode), val(qty), val(costPrice),
			val(totalCost), val(other), val(excl), val(incl), val(transporter), val(amount), val(remarks),
			val(orderNo), val(sku),
		})
		if len(out) > MaxExportRows {
			return nil, ErrTooManyRows
		}
	}
	if err := q.Err(); err != nil {
		return nil, fmt.Errorf("reading purchase data: %w", err)
	}
	return out, nil
}

