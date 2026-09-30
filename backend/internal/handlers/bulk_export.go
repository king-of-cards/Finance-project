package handlers

import (
	"errors"
	"log"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/xuri/excelize/v2"

	"github.com/king-of-cards/finance-project/internal/db"
)

// GET /sales-data/export     (?supplier=&from=&to=&search=)
func (h *SalesPurchaseHandler) ExportSales(c *gin.Context) { h.export(c, true) }

// GET /purchase-data/export  (?supplier=&from=&to=&search=)
func (h *SalesPurchaseHandler) ExportPurchase(c *gin.Context) { h.export(c, false) }

func (h *SalesPurchaseHandler) export(c *gin.Context, sales bool) {
	f := db.ExportFilter{
		Supplier: strings.TrimSpace(c.Query("supplier")),
		From:     strings.TrimSpace(c.Query("from")),
		To:       strings.TrimSpace(c.Query("to")),
		Search:   strings.TrimSpace(c.Query("search")),
	}

	var (
		rows    [][]any
		err     error
		name    = "sales-data"
		headers = db.SalesTemplateHeaders
		help    = salesHelp
	)
	if sales {
		rows, err = db.ExportSales(c.Request.Context(), h.Pool, f)
	} else {
		name, headers, help = "purchase-data", db.PurchaseTemplateHeaders, purchaseHelp
		rows, err = db.ExportPurchases(c.Request.Context(), h.Pool, f)
	}

	switch {
	case errors.Is(err, db.ErrBadFilter):
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	case errors.Is(err, db.ErrTooManyRows):
		c.JSON(http.StatusRequestEntityTooLarge, gin.H{
			"error": "too many rows to export (limit 50,000): narrow the vendor or date filters and try again",
		})
		return
	case err != nil:
		log.Printf("export %s: %v", name, err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to export the data"})
		return
	}

	writeExport(c, name+"-"+time.Now().Format("2006-01-02")+".xlsx", headers, help, rows)
}

// writeExport streams rows into an .xlsx: one header row, then the data.
// Column formats come from the same kinds the upload template uses.
func writeExport(c *gin.Context, filename string, headers []string, help []columnHelp, rows [][]any) {
	fail := func(err error) {
		log.Printf("export %s: %v", filename, err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to build the Excel file"})
	}

	f := excelize.NewFile()
	defer f.Close()

	const sheet = "Data"
	if err := f.SetSheetName(f.GetSheetName(0), sheet); err != nil {
		fail(err)
		return
	}

	dateFmt := "dd/mm/yyyy"
	styleFor := map[string]int{}
	for kind, st := range map[string]*excelize.Style{
		kText:  {NumFmt: 49},
		kInt:   {NumFmt: 1},
		kMoney: {NumFmt: 2},
		kDate:  {CustomNumFmt: &dateFmt},
	} {
		id, err := f.NewStyle(st)
		if err != nil {
			fail(err)
			return
		}
		styleFor[kind] = id
	}
	head, _ := f.NewStyle(&excelize.Style{
		Font:   &excelize.Font{Bold: true},
		Fill:   excelize.Fill{Type: "pattern", Color: []string{"#E5E7EB"}, Pattern: 1},
		NumFmt: 49,
	})

	kindOf := func(i int) string {
		if i < len(help) {
			return help[i].Kind
		}
		return kText
	}

	sw, err := f.NewStreamWriter(sheet)
	if err != nil {
		fail(err)
		return
	}
	for i, h := range headers {
		width := float64(len(h)) + 6
		if width < 16 {
			width = 16
		}
		if err := sw.SetColWidth(i+1, i+1, width); err != nil {
			fail(err)
			return
		}
	}

	hdr := make([]any, len(headers))
	for i, h := range headers {
		hdr[i] = excelize.Cell{StyleID: head, Value: h}
	}
	if err := sw.SetRow("A1", hdr); err != nil {
		fail(err)
		return
	}

	for r, row := range rows {
		cells := make([]any, len(row))
		for i, v := range row {
			cells[i] = excelize.Cell{StyleID: styleFor[kindOf(i)], Value: v}
		}
		cell, _ := excelize.CoordinatesToCellName(1, r+2)
		if err := sw.SetRow(cell, cells); err != nil {
			fail(err)
			return
		}
	}
	if err := sw.Flush(); err != nil {
		fail(err)
		return
	}

	buf, err := f.WriteToBuffer()
	if err != nil {
		fail(err)
		return
	}
	c.Header("Content-Disposition", `attachment; filename="`+filename+`"`)
	c.Data(http.StatusOK, "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet", buf.Bytes())
}


