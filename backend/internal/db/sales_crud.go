package db

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// SalesInput is the editable set of fields (used for both create and update).
// Dates are "YYYY-MM-DD" strings; omitted/null pointer fields are stored as NULL.
type SalesInput struct {
	SupplierName string   `json:"supplier_name"`
	Region       *string  `json:"region"`
	Branch       *string  `json:"branch"`
	OrderNo      *string  `json:"order_no"`
	OrderDate    *string  `json:"order_date"`
	InvoiceNo    *string  `json:"invoice_no"`
	InvoiceDate  *string  `json:"invoice_date"`
	DealerName   *string  `json:"dealer_name"`
	City         *string  `json:"city"`
	ItemCode     *string  `json:"item_code"`
	Qty          *int     `json:"qty"`
	SellingPrice *float64 `json:"selling_price"`
	TotalAmt     *float64 `json:"total_amt"`
	Discount     *float64 `json:"discount"`
	Remarks      *string  `json:"remarks"`
}

const salesSelect = `SELECT id, supplier_name, region, branch, order_no, order_date, invoice_no, invoice_date,
	dealer_name, city, item_code, qty, selling_price, total_amt, discount, remarks,
	source_sheet, source_row FROM sales_data`

func GetSalesByID(ctx context.Context, pool *pgxpool.Pool, id int) (*SalesRecord, error) {
	var r SalesRecord
	err := pool.QueryRow(ctx, salesSelect+" WHERE id = $1", id).Scan(
		&r.ID, &r.SupplierName, &r.Region, &r.Branch, &r.OrderNo, &r.OrderDate,
		&r.InvoiceNo, &r.InvoiceDate, &r.DealerName, &r.City, &r.ItemCode, &r.Qty,
		&r.SellingPrice, &r.TotalAmt, &r.Discount, &r.Remarks, &r.SourceSheet, &r.SourceRow)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("getting sales record: %w", err)
	}
	return &r, nil
}

func CreateSalesRecord(ctx context.Context, pool *pgxpool.Pool, in SalesInput) (*SalesRecord, error) {
	orderDate, err := ParseDate(in.OrderDate)
	if err != nil {
		return nil, err
	}
	invoiceDate, err := ParseDate(in.InvoiceDate)
	if err != nil {
		return nil, err
	}

	var id int
	err = pool.QueryRow(ctx, `INSERT INTO sales_data
		(supplier_name, region, branch, order_no, order_date, invoice_no, invoice_date,
		 dealer_name, city, item_code, qty, selling_price, total_amt, discount, remarks,
		 source_sheet, source_row)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,'manual',0)
		RETURNING id`,
		in.SupplierName, in.Region, in.Branch, in.OrderNo, orderDate, in.InvoiceNo, invoiceDate,
		in.DealerName, in.City, in.ItemCode, in.Qty, in.SellingPrice, in.TotalAmt, in.Discount, in.Remarks,
	).Scan(&id)
	if err != nil {
		return nil, fmt.Errorf("creating sales record: %w", err)
	}
	return GetSalesByID(ctx, pool, id)
}

// UpdateSalesRecord replaces all editable fields of the record.
func UpdateSalesRecord(ctx context.Context, pool *pgxpool.Pool, id int, in SalesInput) (*SalesRecord, error) {
	orderDate, err := ParseDate(in.OrderDate)
	if err != nil {
		return nil, err
	}
	invoiceDate, err := ParseDate(in.InvoiceDate)
	if err != nil {
		return nil, err
	}

	tag, err := pool.Exec(ctx, `UPDATE sales_data SET
		supplier_name=$1, region=$2, branch=$3, order_no=$4, order_date=$5, invoice_no=$6,
		invoice_date=$7, dealer_name=$8, city=$9, item_code=$10, qty=$11, selling_price=$12,
		total_amt=$13, discount=$14, remarks=$15
		WHERE id=$16`,
		in.SupplierName, in.Region, in.Branch, in.OrderNo, orderDate, in.InvoiceNo,
		invoiceDate, in.DealerName, in.City, in.ItemCode, in.Qty, in.SellingPrice,
		in.TotalAmt, in.Discount, in.Remarks, id)
	if err != nil {
		return nil, fmt.Errorf("updating sales record: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return nil, ErrNotFound
	}
	return GetSalesByID(ctx, pool, id)
}

func DeleteSalesRecord(ctx context.Context, pool *pgxpool.Pool, id int) error {
	tag, err := pool.Exec(ctx, "DELETE FROM sales_data WHERE id = $1", id)
	if err != nil {
		if isFKViolation(err) {
			return ErrInUse // purchase rows still point at this sale
		}
		return fmt.Errorf("deleting sales record: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}