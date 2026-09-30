package db

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// PurchaseInput is the editable set of fields (used for both create and update).
// SalesID links the purchase to a sales_data row (nil = unlinked).
type PurchaseInput struct {
	SalesID         *int     `json:"sales_id"`
	SupplierName    string   `json:"supplier_name"`
	Region          *string  `json:"region"`
	InvoiceNo       *string  `json:"invoice_no"`
	InvoiceDate     *string  `json:"invoice_date"`
	VendorCode      *string  `json:"vendor_code"`
	Qty             *int     `json:"qty"`
	CostPrice       *float64 `json:"cost_price"`
	TotalCost       *float64 `json:"total_cost"`
	OtherCharges    *float64 `json:"other_charges"`
	TotalExclGST    *float64 `json:"total_excl_gst"`
	TotalInclGST    *float64 `json:"total_incl_gst"`
	TransporterName *string  `json:"transporter_name"`
	TotalAmount     *float64 `json:"total_amount"`
	Remarks         *string  `json:"remarks"`
}

func GetPurchaseByID(ctx context.Context, pool *pgxpool.Pool, id int) (*PurchaseRecord, error) {
	var r PurchaseRecord
	err := pool.QueryRow(ctx, `SELECT p.id, p.sales_id, p.supplier_name, p.region, p.invoice_no, p.invoice_date,
		p.vendor_code, p.qty, p.cost_price, p.total_cost, p.other_charges, p.total_excl_gst,
		p.total_incl_gst, p.transporter_name, p.total_amount, p.remarks, p.source_sheet, p.source_row,
		s.order_no, s.dealer_name`+purchaseFrom+" WHERE p.id = $1", id).Scan(
		&r.ID, &r.SalesID, &r.SupplierName, &r.Region, &r.InvoiceNo, &r.InvoiceDate,
		&r.VendorCode, &r.Qty, &r.CostPrice, &r.TotalCost, &r.OtherCharges, &r.TotalExclGST,
		&r.TotalInclGST, &r.TransporterName, &r.TotalAmount, &r.Remarks, &r.SourceSheet, &r.SourceRow,
		&r.LinkedOrderNo, &r.LinkedDealer)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("getting purchase record: %w", err)
	}
	return &r, nil
}

func CreatePurchaseRecord(ctx context.Context, pool *pgxpool.Pool, in PurchaseInput) (*PurchaseRecord, error) {
	invoiceDate, err := ParseDate(in.InvoiceDate)
	if err != nil {
		return nil, err
	}

	var id int
	err = pool.QueryRow(ctx, `INSERT INTO purchase_data
		(sales_id, supplier_name, region, invoice_no, invoice_date, vendor_code, qty, cost_price,
		 total_cost, other_charges, total_excl_gst, total_incl_gst, transporter_name, total_amount,
		 remarks, source_sheet, source_row)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,'manual',0)
		RETURNING id`,
		in.SalesID, in.SupplierName, in.Region, in.InvoiceNo, invoiceDate, in.VendorCode, in.Qty, in.CostPrice,
		in.TotalCost, in.OtherCharges, in.TotalExclGST, in.TotalInclGST, in.TransporterName, in.TotalAmount,
		in.Remarks,
	).Scan(&id)
	if err != nil {
		if isFKViolation(err) {
			return nil, ErrInvalidReference
		}
		return nil, fmt.Errorf("creating purchase record: %w", err)
	}
	return GetPurchaseByID(ctx, pool, id)
}

// UpdatePurchaseRecord replaces all editable fields of the record.
func UpdatePurchaseRecord(ctx context.Context, pool *pgxpool.Pool, id int, in PurchaseInput) (*PurchaseRecord, error) {
	invoiceDate, err := ParseDate(in.InvoiceDate)
	if err != nil {
		return nil, err
	}

	tag, err := pool.Exec(ctx, `UPDATE purchase_data SET
		sales_id=$1, supplier_name=$2, region=$3, invoice_no=$4, invoice_date=$5, vendor_code=$6,
		qty=$7, cost_price=$8, total_cost=$9, other_charges=$10, total_excl_gst=$11,
		total_incl_gst=$12, transporter_name=$13, total_amount=$14, remarks=$15
		WHERE id=$16`,
		in.SalesID, in.SupplierName, in.Region, in.InvoiceNo, invoiceDate, in.VendorCode,
		in.Qty, in.CostPrice, in.TotalCost, in.OtherCharges, in.TotalExclGST,
		in.TotalInclGST, in.TransporterName, in.TotalAmount, in.Remarks, id)
	if err != nil {
		if isFKViolation(err) {
			return nil, ErrInvalidReference
		}
		return nil, fmt.Errorf("updating purchase record: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return nil, ErrNotFound
	}
	return GetPurchaseByID(ctx, pool, id)
}

func DeletePurchaseRecord(ctx context.Context, pool *pgxpool.Pool, id int) error {
	tag, err := pool.Exec(ctx, "DELETE FROM purchase_data WHERE id = $1", id)
	if err != nil {
		return fmt.Errorf("deleting purchase record: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}