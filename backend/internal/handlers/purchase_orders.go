package handlers

import (
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/king-of-cards/finance-project/internal/db"
)

type PurchaseOrderHandler struct {
	Pool *pgxpool.Pool
}

func NewPurchaseOrderHandler(pool *pgxpool.Pool) *PurchaseOrderHandler {
	return &PurchaseOrderHandler{Pool: pool}
}

// A "purchase order" is now one purchase_data row. Status is derived:
// "Linked" (has a sales_id) or "Unlinked".
var validPOStatuses = map[string]bool{
	"Linked": true, "Unlinked": true,
}

const poDateLayout = "2006-01-02"

// ---------- helpers ----------

func parsePOID(c *gin.Context) (int, bool) {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil || id < 1 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "id must be a positive number"})
		return 0, false
	}
	return id, true
}

// poNormalizeDate turns "" into nil and validates YYYY-MM-DD.
func poNormalizeDate(s *string) (*string, error) {
	if s == nil || *s == "" {
		return nil, nil
	}
	if _, err := time.Parse(poDateLayout, *s); err != nil {
		return nil, fmt.Errorf("invalid date %q, expected YYYY-MM-DD", *s)
	}
	return s, nil
}

func poBuildFilters(c *gin.Context) (db.PurchaseOrderFilters, bool) {
	status := c.Query("status")
	if status != "" && !validPOStatuses[status] {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid status value (use Linked or Unlinked)"})
		return db.PurchaseOrderFilters{}, false
	}

	from, to := c.Query("from"), c.Query("to")
	for _, d := range []string{from, to} {
		if d == "" {
			continue
		}
		if _, err := time.Parse(poDateLayout, d); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "from/to must be YYYY-MM-DD"})
			return db.PurchaseOrderFilters{}, false
		}
	}

	// "vendorId" is the supplier name (vendor_id == name in this app).
	return db.PurchaseOrderFilters{
		Status:   status,
		VendorID: c.Query("vendorId"),
		From:     from,
		To:       to,
		Search:   c.Query("search"),
	}, true
}

func writePOError(c *gin.Context, err error, fallback string) {
	switch {
	case errors.Is(err, db.ErrPurchaseOrderNotFound):
		c.JSON(http.StatusNotFound, gin.H{"error": "purchase order not found"})
	case errors.Is(err, db.ErrSupplierRequired):
		c.JSON(http.StatusBadRequest, gin.H{"error": "supplier_name is required"})
	case errors.Is(err, db.ErrSalesRecordNotFound):
		c.JSON(http.StatusBadRequest, gin.H{"error": "linked sales record (sales_id) does not exist"})
	case errors.Is(err, db.ErrDuplicatePurchase):
		c.JSON(http.StatusConflict, gin.H{"error": "an identical purchase row already exists"})
	default:
		c.JSON(http.StatusInternalServerError, gin.H{"error": fallback})
	}
}

// ---------- list / export / detail ----------

func (h *PurchaseOrderHandler) GetPurchaseOrders(c *gin.Context) {
	filters, ok := poBuildFilters(c)
	if !ok {
		return
	}

	page := 1
	if p := c.Query("page"); p != "" {
		if parsed, err := strconv.Atoi(p); err == nil && parsed >= 1 {
			page = parsed
		}
	}
	limit := 10
	if l := c.Query("limit"); l != "" {
		if parsed, err := strconv.Atoi(l); err == nil && parsed >= 1 && parsed <= 100 {
			limit = parsed
		}
	}

	result, err := db.GetPurchaseOrders(c.Request.Context(), h.Pool, filters, page, limit)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to fetch purchase orders"})
		return
	}
	c.JSON(http.StatusOK, result)
}

func (h *PurchaseOrderHandler) ExportPurchaseOrders(c *gin.Context) {
	filters, ok := poBuildFilters(c)
	if !ok {
		return
	}

	filename := fmt.Sprintf("purchase_orders_%s.csv", time.Now().Format("20060102_150405"))
	c.Header("Content-Type", "text/csv")
	c.Header("Content-Disposition", fmt.Sprintf("attachment; filename=%q", filename))

	if err := db.ExportPurchaseOrders(c.Request.Context(), h.Pool, filters, c.Writer); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to export purchase orders"})
		return
	}
}

func (h *PurchaseOrderHandler) GetPurchaseOrderDetail(c *gin.Context) {
	id, ok := parsePOID(c)
	if !ok {
		return
	}

	detail, err := db.GetPurchaseOrderDetail(c.Request.Context(), h.Pool, id)
	if err != nil {
		writePOError(c, err, "failed to fetch purchase order detail")
		return
	}
	c.JSON(http.StatusOK, detail)
}

// ---------- create ----------

type createPurchaseOrderRequest struct {
	SalesID         *int     `json:"sales_id"`
	SupplierName    string   `json:"supplier_name" binding:"required"`
	Region          *string  `json:"region"`
	InvoiceNo       *string  `json:"invoice_no"`
	InvoiceDate     *string  `json:"invoice_date"`
	VendorCode      *string  `json:"vendor_code"`
	Qty             *int     `json:"qty" binding:"omitempty,gte=0"`
	CostPrice       *float64 `json:"cost_price" binding:"omitempty,gte=0"`
	OtherCharges    *float64 `json:"other_charges"`
	GSTPct          *float64 `json:"gst_pct" binding:"omitempty,gte=0"`
	TransporterName *string  `json:"transporter_name"`
	Remarks         *string  `json:"remarks"`
	// Optional overrides; when omitted they are computed from qty/cost/GST.
	TotalCost    *float64 `json:"total_cost"`
	TotalExclGST *float64 `json:"total_excl_gst"`
	TotalInclGST *float64 `json:"total_incl_gst"`
	TotalAmount  *float64 `json:"total_amount"`
}

func (h *PurchaseOrderHandler) CreatePurchaseOrder(c *gin.Context) {
	var req createPurchaseOrderRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	invoiceDate, err := poNormalizeDate(req.InvoiceDate)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	result, err := db.CreatePurchaseOrder(c.Request.Context(), h.Pool, db.CreatePurchaseOrderInput{
		SalesID:         req.SalesID,
		SupplierName:    req.SupplierName,
		Region:          req.Region,
		InvoiceNo:       req.InvoiceNo,
		InvoiceDate:     invoiceDate,
		VendorCode:      req.VendorCode,
		Qty:             req.Qty,
		CostPrice:       req.CostPrice,
		OtherCharges:    req.OtherCharges,
		GSTPct:          req.GSTPct,
		TransporterName: req.TransporterName,
		Remarks:         req.Remarks,
		TotalCost:       req.TotalCost,
		TotalExclGST:    req.TotalExclGST,
		TotalInclGST:    req.TotalInclGST,
		TotalAmount:     req.TotalAmount,
	})
	if err != nil {
		writePOError(c, err, "failed to create purchase order")
		return
	}
	c.JSON(http.StatusCreated, result)
}

// ---------- update ----------

type updatePurchaseOrderRequest struct {
	SalesID         *int     `json:"sales_id"`
	UnlinkSales     bool     `json:"unlink_sales"`
	SupplierName    *string  `json:"supplier_name"`
	Region          *string  `json:"region"`
	InvoiceNo       *string  `json:"invoice_no"`
	InvoiceDate     *string  `json:"invoice_date"`
	VendorCode      *string  `json:"vendor_code"`
	Qty             *int     `json:"qty" binding:"omitempty,gte=0"`
	CostPrice       *float64 `json:"cost_price" binding:"omitempty,gte=0"`
	OtherCharges    *float64 `json:"other_charges"`
	GSTPct          *float64 `json:"gst_pct" binding:"omitempty,gte=0"`
	TransporterName *string  `json:"transporter_name"`
	Remarks         *string  `json:"remarks"`
	TotalCost       *float64 `json:"total_cost"`
	TotalExclGST    *float64 `json:"total_excl_gst"`
	TotalInclGST    *float64 `json:"total_incl_gst"`
	TotalAmount     *float64 `json:"total_amount"`
}

func (h *PurchaseOrderHandler) UpdatePurchaseOrder(c *gin.Context) {
	id, ok := parsePOID(c)
	if !ok {
		return
	}

	var req updatePurchaseOrderRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	invoiceDate, err := poNormalizeDate(req.InvoiceDate)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	result, err := db.UpdatePurchaseOrder(c.Request.Context(), h.Pool, id, db.UpdatePurchaseOrderInput{
		SalesID:         req.SalesID,
		UnlinkSales:     req.UnlinkSales,
		SupplierName:    req.SupplierName,
		Region:          req.Region,
		InvoiceNo:       req.InvoiceNo,
		InvoiceDate:     invoiceDate,
		VendorCode:      req.VendorCode,
		Qty:             req.Qty,
		CostPrice:       req.CostPrice,
		OtherCharges:    req.OtherCharges,
		GSTPct:          req.GSTPct,
		TransporterName: req.TransporterName,
		Remarks:         req.Remarks,
		TotalCost:       req.TotalCost,
		TotalExclGST:    req.TotalExclGST,
		TotalInclGST:    req.TotalInclGST,
		TotalAmount:     req.TotalAmount,
	})
	if err != nil {
		writePOError(c, err, "failed to update purchase order")
		return
	}
	c.JSON(http.StatusOK, result)
}

// CancelPurchaseOrder keeps its old name so the router doesn't change.
// There is no status column any more, so this permanently deletes the row.
func (h *PurchaseOrderHandler) CancelPurchaseOrder(c *gin.Context) {
	id, ok := parsePOID(c)
	if !ok {
		return
	}

	if err := db.DeletePurchaseOrder(c.Request.Context(), h.Pool, id); err != nil {
		writePOError(c, err, "failed to delete purchase order")
		return
	}
	c.JSON(http.StatusOK, gin.H{"deleted": true, "id": id})
}

// ---------- workflow endpoints: not supported by the new tables ----------
// Kept as stubs so the existing routes still compile. They return 501.
// Delete these methods AND their route lines whenever you like.

func poNotSupported(c *gin.Context) {
	c.JSON(http.StatusNotImplemented, gin.H{
		"error": "not supported: purchase_data has no approval/status/payment workflow",
	})
}

func (h *PurchaseOrderHandler) GetPurchaseOrderStatusHistory(c *gin.Context) {
	// Frontend-friendly: empty history instead of an error.
	c.JSON(http.StatusOK, gin.H{"history": []any{}})
}
func (h *PurchaseOrderHandler) ApprovePurchaseOrder(c *gin.Context)        { poNotSupported(c) }
func (h *PurchaseOrderHandler) RejectPurchaseOrder(c *gin.Context)         { poNotSupported(c) }
func (h *PurchaseOrderHandler) HoldPurchaseOrder(c *gin.Context)           { poNotSupported(c) }
func (h *PurchaseOrderHandler) RequestChangesPurchaseOrder(c *gin.Context) { poNotSupported(c) }
func (h *PurchaseOrderHandler) MarkPaidPurchaseOrder(c *gin.Context)       { poNotSupported(c) }

// ---------- kept in case other handlers still use them ----------

func requireApproverRole(c *gin.Context) (string, bool) {
	userIDVal, exists := c.Get("user_id")
	if !exists {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "not authenticated"})
		return "", false
	}
	roleVal, _ := c.Get("role")
	role, _ := roleVal.(string)
	if role != "approver" && role != "admin" {
		c.JSON(http.StatusForbidden, gin.H{"error": "only approvers can perform this action"})
		return "", false
	}
	userID, _ := userIDVal.(string)
	return userID, true
}

type approveRequest struct {
	VerifiedLineItemIds []int64 `json:"verifiedLineItemIds"`
	Comment             *string `json:"comment"`
}

type reasonRequest struct {
	Reason string `json:"reason" binding:"required"`
}

type commentRequest struct {
	Comment *string `json:"comment"`
}