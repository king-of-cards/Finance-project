package db

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

type SalesRecord struct {
	ID           int        `json:"id"`
	SupplierName string     `json:"supplier_name"`
	Region       *string    `json:"region"`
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
	Remarks      *string    `json:"remarks"`
	SourceSheet  string     `json:"source_sheet"`
	SourceRow    int        `json:"source_row"`
}

type SalesDataFilters struct {
	Supplier string
	From     string
	To       string
	Search   string
}

type PaginatedSalesData struct {
	Records    []SalesRecord `json:"records"`
	Page       int           `json:"page"`
	Limit      int           `json:"limit"`
	Total      int           `json:"total"`
	TotalPages int           `json:"total_pages"`
}

func buildSalesDataWhere(f SalesDataFilters) (string, []interface{}) {
	var conds []string
	var args []interface{}
	pos := 1

	if f.Supplier != "" {
		conds = append(conds, fmt.Sprintf("supplier_name = $%d", pos))
		args = append(args, f.Supplier)
		pos++
	}

	if f.From != "" {
		conds = append(conds, fmt.Sprintf("order_date >= $%d", pos))
		args = append(args, f.From)
		pos++
	}

	if f.To != "" {
		conds = append(conds, fmt.Sprintf("order_date <= $%d", pos))
		args = append(args, f.To)
		pos++
	}

	if f.Search != "" {
		// one placeholder reused across all searched columns
		conds = append(conds, fmt.Sprintf(`(order_no ILIKE $%[1]d OR invoice_no ILIKE $%[1]d
			OR dealer_name ILIKE $%[1]d OR city ILIKE $%[1]d OR item_code ILIKE $%[1]d)`, pos))
		args = append(args, "%"+f.Search+"%")
		pos++
	}

	if len(conds) == 0 {
		return "", args
	}
	return " WHERE " + strings.Join(conds, " AND "), args
}

func GetSalesData(ctx context.Context, pool *pgxpool.Pool, f SalesDataFilters, page, limit int) (*PaginatedSalesData, error) {
	where, args := buildSalesDataWhere(f)
	var total int
	if err := pool.QueryRow(ctx, "SELECT COUNT(*) FROM sales_data"+where, args...).Scan(&total); err != nil {
		return nil, fmt.Errorf("counting sales data: %w", err)
	}

	query := `SELECT id, supplier_name, region, branch, order_no, order_date, invoice_no, invoice_date,
		dealer_name, city, item_code, qty, selling_price, total_amt, discount, remarks,
		source_sheet, source_row
		FROM sales_data` + where +
		fmt.Sprintf(" ORDER BY order_date DESC NULLS LAST, id LIMIT $%d OFFSET $%d", len(args)+1, len(args)+2)
	args = append(args, limit, (page-1)*limit)

	rows, err := pool.Query(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("querying sales data: %w", err)
	}
	defer rows.Close()

	records := []SalesRecord{}

	for rows.Next() {
		var r SalesRecord
		if err := rows.Scan(&r.ID, &r.SupplierName, &r.Region, &r.Branch, &r.OrderNo, &r.OrderDate,
			&r.InvoiceNo, &r.InvoiceDate, &r.DealerName, &r.City, &r.ItemCode, &r.Qty,
			&r.SellingPrice, &r.TotalAmt, &r.Discount, &r.Remarks, &r.SourceSheet, &r.SourceRow); err != nil {
			return nil, fmt.Errorf("scanning sales row: %w", err)
		}
		records = append(records, r)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterating sales rows: %w", err)
	}

	totalPages := (total + limit - 1) / limit
	if totalPages == 0 {
		totalPages = 1
	}

	return &PaginatedSalesData{Records: records, Page: page, Limit: limit, Total: total, TotalPages: totalPages}, nil

}
