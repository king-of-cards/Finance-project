package handlers

import (
	"errors"
	"log"
	"net/http"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"

	"github.com/king-of-cards/finance-project/internal/db"
)

func parseIDParam(c *gin.Context) (int, bool) {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil || id < 1 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "id must be a positive number"})
		return 0, false
	}
	return id, true
}

// respondDBError maps db-layer errors to HTTP responses.
func respondDBError(c *gin.Context, err error, action string) {
	switch {
	case errors.Is(err, db.ErrNotFound):
		c.JSON(http.StatusNotFound, gin.H{"error": "record not found"})
	case errors.Is(err, db.ErrInvalidReference):
		c.JSON(http.StatusBadRequest, gin.H{"error": "sales_id does not match any sales record"})
	case errors.Is(err, db.ErrInUse):
		c.JSON(http.StatusConflict, gin.H{"error": "record is linked to other records; remove those first"})
	case strings.Contains(err.Error(), "invalid date"):
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
	default:
		log.Printf("%s: %v", action, err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to " + action})
	}
}

func validDateField(s *string) bool {
	if s == nil || *s == "" {
		return true
	}
	return validDateParam(*s)
}

// ---------- Sales ----------

func bindSalesInput(c *gin.Context) (db.SalesInput, bool) {
	var in db.SalesInput
	if err := c.ShouldBindJSON(&in); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid JSON body"})
		return in, false
	}
	in.SupplierName = strings.TrimSpace(in.SupplierName)
	if in.SupplierName == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "supplier_name is required"})
		return in, false
	}
	if !validDateField(in.OrderDate) || !validDateField(in.InvoiceDate) {
		c.JSON(http.StatusBadRequest, gin.H{"error": "dates must be YYYY-MM-DD"})
		return in, false
	}
	return in, true
}

func (h *SalesPurchaseHandler) GetSalesByID(c *gin.Context) {
	id, ok := parseIDParam(c)
	if !ok {
		return
	}
	rec, err := db.GetSalesByID(c.Request.Context(), h.Pool, id)
	if err != nil {
		respondDBError(c, err, "fetch sales record")
		return
	}
	c.JSON(http.StatusOK, rec)
}

func (h *SalesPurchaseHandler) CreateSales(c *gin.Context) {
	in, ok := bindSalesInput(c)
	if !ok {
		return
	}
	rec, err := db.CreateSalesRecord(c.Request.Context(), h.Pool, in)
	if err != nil {
		respondDBError(c, err, "create sales record")
		return
	}
	c.JSON(http.StatusCreated, rec)
}

func (h *SalesPurchaseHandler) UpdateSales(c *gin.Context) {
	id, ok := parseIDParam(c)
	if !ok {
		return
	}
	in, ok := bindSalesInput(c)
	if !ok {
		return
	}
	rec, err := db.UpdateSalesRecord(c.Request.Context(), h.Pool, id, in)
	if err != nil {
		respondDBError(c, err, "update sales record")
		return
	}
	c.JSON(http.StatusOK, rec)
}

func (h *SalesPurchaseHandler) DeleteSales(c *gin.Context) {
	id, ok := parseIDParam(c)
	if !ok {
		return
	}
	if err := db.DeleteSalesRecord(c.Request.Context(), h.Pool, id); err != nil {
		respondDBError(c, err, "delete sales record")
		return
	}
	c.Status(http.StatusNoContent)
}

// ---------- Purchase ----------

func bindPurchaseInput(c *gin.Context) (db.PurchaseInput, bool) {
	var in db.PurchaseInput
	if err := c.ShouldBindJSON(&in); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid JSON body"})
		return in, false
	}
	in.SupplierName = strings.TrimSpace(in.SupplierName)
	if in.SupplierName == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "supplier_name is required"})
		return in, false
	}
	if !validDateField(in.InvoiceDate) {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invoice_date must be YYYY-MM-DD"})
		return in, false
	}
	return in, true
}

func (h *SalesPurchaseHandler) GetPurchaseByID(c *gin.Context) {
	id, ok := parseIDParam(c)
	if !ok {
		return
	}
	rec, err := db.GetPurchaseByID(c.Request.Context(), h.Pool, id)
	if err != nil {
		respondDBError(c, err, "fetch purchase record")
		return
	}
	c.JSON(http.StatusOK, rec)
}

func (h *SalesPurchaseHandler) CreatePurchase(c *gin.Context) {
	in, ok := bindPurchaseInput(c)
	if !ok {
		return
	}
	rec, err := db.CreatePurchaseRecord(c.Request.Context(), h.Pool, in)
	if err != nil {
		respondDBError(c, err, "create purchase record")
		return
	}
	c.JSON(http.StatusCreated, rec)
}

func (h *SalesPurchaseHandler) UpdatePurchase(c *gin.Context) {
	id, ok := parseIDParam(c)
	if !ok {
		return
	}
	in, ok := bindPurchaseInput(c)
	if !ok {
		return
	}
	rec, err := db.UpdatePurchaseRecord(c.Request.Context(), h.Pool, id, in)
	if err != nil {
		respondDBError(c, err, "update purchase record")
		return
	}
	c.JSON(http.StatusOK, rec)
}

func (h *SalesPurchaseHandler) DeletePurchase(c *gin.Context) {
	id, ok := parseIDParam(c)
	if !ok {
		return
	}
	if err := db.DeletePurchaseRecord(c.Request.Context(), h.Pool, id); err != nil {
		respondDBError(c, err, "delete purchase record")
		return
	}
	c.Status(http.StatusNoContent)
}
