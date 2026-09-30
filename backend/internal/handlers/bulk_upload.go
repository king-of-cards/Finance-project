package handlers

import (
	
	"log"
	"net/http"
	"path/filepath"
	"strings"

	"github.com/gin-gonic/gin"

	"github.com/king-of-cards/finance-project/internal/db"
)

const maxUploadBytes = 10 << 20 // 10 MB

// POST /sales-data/bulk     (multipart: file, optional supplier; ?dry_run=true)
func (h *SalesPurchaseHandler) BulkUploadSales(c *gin.Context) { h.bulkUpload(c, true) }

// POST /purchase-data/bulk  (multipart: file, optional supplier; ?dry_run=true)
func (h *SalesPurchaseHandler) BulkUploadPurchase(c *gin.Context) { h.bulkUpload(c, false) }

func (h *SalesPurchaseHandler) bulkUpload(c *gin.Context, sales bool) {
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, maxUploadBytes)

	fh, err := c.FormFile("file")
	if err != nil {
		if strings.Contains(err.Error(), "too large") {
			c.JSON(http.StatusRequestEntityTooLarge, gin.H{"error": "file is too large (max 10 MB)"})
			return
		}
		c.JSON(http.StatusBadRequest, gin.H{"error": "attach a file in the 'file' field (.xlsx or .csv)"})
		return
	}
	f, err := fh.Open()
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "could not open the uploaded file"})
		return
	}
	defer f.Close()

	filename := filepath.Base(fh.Filename)
	table, err := db.ReadTable(filename, f)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	dryRun := c.Query("dry_run") == "true"
	supplier := strings.TrimSpace(c.PostForm("supplier")) // used for rows with no supplier cell

	var res *db.BulkResult
	if sales {
		res, err = db.BulkInsertSales(c.Request.Context(), h.Pool, filename, table, supplier, dryRun)
	} else {
		res, err = db.BulkInsertPurchases(c.Request.Context(), h.Pool, filename, table, supplier, dryRun)
	}
	if err != nil {
		log.Printf("bulk upload (%s): %v", filename, err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to process the upload"})
		return
	}

	if res.ErrorCount > 0 {
		c.JSON(http.StatusUnprocessableEntity, res) // nothing was saved
		return
	}
	c.JSON(http.StatusOK, res)
}

// GET /sales-data/template
func (h *SalesPurchaseHandler) SalesTemplate(c *gin.Context) {
	writeTemplate(c, "sales-upload-template.xlsx", db.SalesTemplateHeaders, salesHelp)
}

// GET /purchase-data/template
func (h *SalesPurchaseHandler) PurchaseTemplate(c *gin.Context) {
	writeTemplate(c, "purchase-upload-template.xlsx", db.PurchaseTemplateHeaders, purchaseHelp)
}