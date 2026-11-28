package handlers

import (
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/xuri/excelize/v2"
)

// Must match db.MaxBulkRows. Formats and checks are applied down to this row.
const templateLastRow = 5001 // header + 5000 data rows

// Column kinds decide the cell format and the input check.
const (
	kText  = "text"  // stays text: keeps leading zeros in "00123"
	kInt   = "int"   // whole number, 0 or more
	kMoney = "money" // number, 0 or more
	kDate  = "date"  // shown as dd/mm/yyyy
)

// One entry per column, in the same order as the header row.
type columnHelp struct {
	Name, Required, Format, Example, Kind string
}

func col(name, required, format, example, kind string) columnHelp {
	return columnHelp{name, required, format, example, kind}
}

var salesHelp = []columnHelp{
	col("Supplier Name", "Yes*", "Text. *Not needed if you pick a supplier when uploading", "Acme Traders", kText),
	col("Region", "No", "Text", "South", kText),
	col("Branch", "No", "Text", "Bengaluru", kText),
	col("Order No", "Recommended", "Text. Purchases are linked to sales using this", "ORD-1001", kText),
	col("Order Date", "No", "DD/MM/YYYY", "15/09/2026", kDate),
	col("Invoice No", "No", "Text", "INV-501", kText),
	col("Invoice Date", "No", "DD/MM/YYYY", "16/09/2026", kDate),
	col("Dealer Name", "No", "Text", "Sri Ganesh Motors", kText),
	col("City", "No", "Text", "Mysuru", kText),
	col("Item Code", "No", "Text (SKU)", "SKU-42", kText),
	col("Qty", "No", "Whole number", "10", kInt),
	col("Selling Price", "No", "Number, 0 or more", "1500", kMoney),
	col("Total Amt", "No", "Number, 0 or more. This is the sales total used in profit and loss", "15000", kMoney),
	col("Discount", "No", "Number, 0 or more", "0", kMoney),
	col("Remarks", "No", "Text", "", kText),
}

var purchaseHelp = []columnHelp{
	col("Supplier Name", "Yes*", "Text. *Not needed if you pick a supplier when uploading", "Acme Traders", kText),
	col("Region", "No", "Text", "South", kText),
	col("Invoice No", "No", "Text", "PINV-77", kText),
	col("Invoice Date", "No", "DD/MM/YYYY", "12/09/2026", kDate),
	col("Vendor Code", "No", "Text", "V-009", kText),
	col("Qty", "No", "Whole number", "10", kInt),
	col("Cost Price", "No", "Number, 0 or more", "1200", kMoney),
	col("Total Cost", "No", "Number, 0 or more", "12000", kMoney),
	col("Other Charges", "No", "Number, 0 or more", "500", kMoney),
	col("Total Excl GST", "No", "Number, 0 or more", "12500", kMoney),
	col("Total Incl GST", "No", "Number, 0 or more", "14750", kMoney),
	col("Transporter Name", "No", "Text", "VRL Logistics", kText),
	col("Total Amount", "No", "Number, 0 or more. This is the cost used in profit and loss", "14750", kMoney),
	col("Remarks", "No", "Text", "", kText),
	col("Order No", "Recommended", "The sales order this purchase belongs to. It must already be uploaded in Sales, with the same supplier", "ORD-1001", kText),
	col("Item Code", "Only if needed", "Needed when that order has more than one SKU", "SKU-42", kText),
}

// writeTemplate sends an .xlsx file.
//
//	Sheet 1 "Data": header row, then empty pre-formatted rows for people to fill in.
//	                This is the only sheet the upload reads.
//	Sheet 2 "How to fill": what to enter in each column, with an example. Ignored on upload.
func writeTemplate(c *gin.Context, filename string, headers []string, help []columnHelp) {
	fail := func() { c.String(http.StatusInternalServerError, "could not build the template") }

	f := excelize.NewFile()
	defer f.Close()

	data := f.GetSheetName(0)
	if err := f.SetSheetName(data, "Data"); err != nil {
		fail()
		return
	}
	data = "Data"
	guide := "How to fill"
	if _, err := f.NewSheet(guide); err != nil {
		fail()
		return
	}

	// ----- styles -----
	dateFmt := "dd/mm/yyyy"
	styleFor := map[string]int{}
	for kind, st := range map[string]*excelize.Style{
		kText:  {NumFmt: 49}, // "@" text
		kInt:   {NumFmt: 1},  // 0
		kMoney: {NumFmt: 2},  // 0.00
		kDate:  {CustomNumFmt: &dateFmt},
	} {
		id, err := f.NewStyle(st)
		if err != nil {
			fail()
			return
		}
		styleFor[kind] = id
	}
	head, _ := f.NewStyle(&excelize.Style{
		Font:   &excelize.Font{Bold: true},
		Fill:   excelize.Fill{Type: "pattern", Color: []string{"#E5E7EB"}, Pattern: 1},
		NumFmt: 49,
	})

	// ----- sheet 1: header + formatted, checked columns -----
	for i, h := range headers {
		letter, _ := excelize.ColumnNumberToName(i + 1)
		cell := letter + "1"
		if err := f.SetCellValue(data, cell, h); err != nil {
			fail()
			return
		}

		kind := kText
		if i < len(help) {
			kind = help[i].Kind
		}
		_ = f.SetColStyle(data, letter, styleFor[kind])
		_ = f.SetCellStyle(data, cell, cell, head) // header keeps its own look

		width := float64(len(h)) + 6
		if width < 16 {
			width = 16
		}
		_ = f.SetColWidth(data, letter, letter, width)

		// Stop wrong entries at the moment of typing.
		rng := letter + "2:" + letter + "5001"
		switch kind {
		case kInt, kMoney:
			dv := excelize.NewDataValidation(true)
			dv.Sqref = rng
			dv.SetError(excelize.DataValidationErrorStyleStop, "Not allowed", h+" must be a number, 0 or more.")
			vt := excelize.DataValidationTypeDecimal
			if kind == kInt {
				vt = excelize.DataValidationTypeWhole
			}
			if err := dv.SetRange(0, 1000000000000, vt, excelize.DataValidationOperatorBetween); err == nil {
				_ = f.AddDataValidation(data, dv)
			}
		}
	}
	_ = f.SetPanes(data, &excelize.Panes{Freeze: true, YSplit: 1, TopLeftCell: "A2", ActivePane: "bottomLeft"})

	// ----- sheet 2: guide -----
	for i, h := range []string{"Column", "Required", "What to enter", "Example"} {
		cell, _ := excelize.CoordinatesToCellName(i+1, 1)
		_ = f.SetCellValue(guide, cell, h)
	}
	_ = f.SetCellStyle(guide, "A1", "D1", head)
	for i, hc := range help {
		row := i + 2
		for j, v := range []string{hc.Name, hc.Required, hc.Format, hc.Example} {
			cell, _ := excelize.CoordinatesToCellName(j+1, row)
			_ = f.SetCellValue(guide, cell, v)
		}
	}
	note := len(help) + 3
	tips := []string{
		"Type your data on the 'Data' sheet, starting in row 2. Do not change or reorder the header row.",
		"Dates: type them as DD/MM/YYYY, for example 15/09/2026.",
		"Upload sales first, then purchases. Each purchase is linked to a sales order by Order No.",
		"If any row has a problem, nothing is saved. Fix the rows the app lists and upload again.",
		"Up to 5,000 rows per upload.",
	}
	for i, t := range tips {
		cell, _ := excelize.CoordinatesToCellName(1, note+i)
		_ = f.SetCellValue(guide, cell, t)
	}
	_ = f.SetColWidth(guide, "A", "A", 20)
	_ = f.SetColWidth(guide, "B", "B", 16)
	_ = f.SetColWidth(guide, "C", "C", 90)
	_ = f.SetColWidth(guide, "D", "D", 20)

	f.SetActiveSheet(0)

	buf, err := f.WriteToBuffer()
	if err != nil {
		fail()
		return
	}
	c.Header("Content-Disposition", `attachment; filename="`+filename+`"`)
	c.Data(http.StatusOK, "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet", buf.Bytes())
}
