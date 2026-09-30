package db

import (
	"context"
	"fmt"
	"github.com/jackc/pgx/v5/pgxpool"
	"strings"
	"time"
)

type PurchaseRecord struct {
	ID              int        `json:"id"`
	SalesID         *int       `json:"sales_id"`
	SupplierName    string     `json:"supplier_name"`
	Region          *string    `json:"region"`
	InvoiceNo       *string    `json:"invoice_no"`
	InvoiceDate     *time.Time `json:"invoice_date"`
	VendorCode      *string    `json:"vendor_code"`
	Qty             *int       `json:"qty"`
	CostPrice       *float64   `json:"cost_price"`
	TotalCost       *float64   `json:"total_cost"`
	OtherCharges    *float64   `json:"other_charges"`
	TotalExclGST    *float64   `json:"total_excl_gst"`
	TotalInclGST    *float64   `json:"total_incl_gst"`
	TransporterName *string    `json:"transporter_name"`
	TotalAmount     *float64   `json:"total_amount"`
	Remarks         *string    `json:"remarks"`
	SourceSheet     string     `json:"source_sheet"`
	SourceRow       int        `json:"source_row"`
	LinkedOrderNo   *string    `json:"linked_order_no"`
	LinkedDealer    *string    `json:"linked_dealer_name"`
}

type PurchaseDataFilters struct {
	Supplier string
	From     string // filters invoice_date
	To       string
	Search   string
	SalesID  *int
}

type PaginatedPurchaseData struct {
	Records    []PurchaseRecord `json:"records"`
	Page       int              `json:"page"`
	Limit      int              `json:"limit"`
	Total      int              `json:"total"`
	TotalPages int              `json:"total_pages"`
}

const purchaseFrom = ` FROM purchase_data p LEFT JOIN sales_data s ON s.id = p.sales_id`

func buildPurchaseDataWhere(f PurchaseDataFilters) (string, []interface{}) {
	var conds []string
	var args []interface{}
	pos := 1

	if f.Supplier != "" {
		conds = append(conds, fmt.Sprintf("p.supplier_name = $%d", pos))
		args = append(args, f.Supplier)
		pos++
	}
	if f.From != "" {
		conds = append(conds, fmt.Sprintf("p.invoice_date >= $%d", pos))
		args = append(args, f.From)
		pos++
	}
	if f.To != "" {
		conds = append(conds, fmt.Sprintf("p.invoice_date <= $%d", pos))
		args = append(args, f.To)
		pos++
	}
	if f.SalesID != nil {
		conds = append(conds, fmt.Sprintf("p.sales_id = $%d", pos))
		args = append(args, *f.SalesID)
		pos++
	}
	if f.Search != "" {
		conds = append(conds, fmt.Sprintf(`(p.invoice_no ILIKE $%[1]d OR p.vendor_code ILIKE $%[1]d
			OR p.transporter_name ILIKE $%[1]d OR s.order_no ILIKE $%[1]d OR s.dealer_name ILIKE $%[1]d)`, pos))
		args = append(args, "%"+f.Search+"%")
		pos++
	}
	if len(conds) == 0 {
		return "", args
	}
	return " WHERE " + strings.Join(conds, " AND "), args

}

func GetPurchaseData(ctx context.Context, pool *pgxpool.Pool, f PurchaseDataFilters, page, limit int) (*PaginatedPurchaseData, error) {
	where, args := buildPurchaseDataWhere(f)

	var total int
	if err := pool.QueryRow(ctx, "SELECT COUNT(*)"+purchaseFrom+where, args...).Scan(&total); err != nil {
		return nil, fmt.Errorf("counting purchase data: %w", err)
	}

	query := `SELECT p.id, p.sales_id, p.supplier_name, p.region, p.invoice_no, p.invoice_date,
		p.vendor_code, p.qty, p.cost_price, p.total_cost, p.other_charges, p.total_excl_gst,
		p.total_incl_gst, p.transporter_name, p.total_amount, p.remarks, p.source_sheet, p.source_row,
		s.order_no, s.dealer_name` + purchaseFrom + where +
		fmt.Sprintf(" ORDER BY p.invoice_date DESC NULLS LAST, p.id LIMIT $%d OFFSET $%d", len(args)+1, len(args)+2)
	args = append(args, limit, (page-1)*limit)

	rows, err := pool.Query(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("querying purchase data: %w", err)
	}
	defer rows.Close()

	records := []PurchaseRecord{}
	for rows.Next() {
		var r PurchaseRecord
		if err := rows.Scan(&r.ID, &r.SalesID, &r.SupplierName, &r.Region, &r.InvoiceNo, &r.InvoiceDate,
			&r.VendorCode, &r.Qty, &r.CostPrice, &r.TotalCost, &r.OtherCharges, &r.TotalExclGST,
			&r.TotalInclGST, &r.TransporterName, &r.TotalAmount, &r.Remarks, &r.SourceSheet, &r.SourceRow,
			&r.LinkedOrderNo, &r.LinkedDealer); err != nil {
			return nil, fmt.Errorf("scanning purchase row: %w", err)
		}
		records = append(records, r)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterating purchase rows: %w", err)
	}

	totalPages := (total + limit - 1) / limit
	if totalPages == 0 {
		totalPages = 1
	}

	return &PaginatedPurchaseData{Records: records, Page: page, Limit: limit, Total: total, TotalPages: totalPages}, nil
}
