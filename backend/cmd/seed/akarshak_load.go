// Loads "Aakarshak Cards" purchase order data into the finance_* schema.
//
// SETUP
//
//	Uses the same .env as the server (MYSQL_HOST, MYSQL_PORT, MYSQL_USER,
//	MYSQL_PASSWORD, MYSQL_DB, JWT_SECRET) and connects to MySQL through internal/db.
//
// TODO before running:
//   - FINANCE_CREATED_BY  -> a real finance_users.user_id (env var, or edit createdByDefault below)
//   - vendorID            -> confirm 'AAKARSHAKCARDS' isn't already used under another id
//
// USAGE
//
//	go run main.go            # dry run: inserts inside a transaction, then rolls back, prints what it would do
//	go run main.go --commit   # actually commits
package main

import (
	"context"
	"fmt"
	"log"
	"math"
	"os"

	"github.com/joho/godotenv"

	"github.com/king-of-cards/finance-project/internal/config"
	"github.com/king-of-cards/finance-project/internal/db"
)

// ---- TODO: set these -------------------------------------------------
const vendorID = "AAKARSHAKCARDS"
const vendorName = "Aakarshak Cards"
const createdByDefault = "admin" // <-- override via FINANCE_CREATED_BY in .env if you want a different user
// ------------------------------------------------------------------------

// rawRow mirrors one line from the "Aakarshak Cards" sheet (purchase side only).
type rawRow struct {
	orderNo     string
	orderDate   string
	item        string
	qty         int
	sellPrice   float64
	sellTotal   float64
	vendInv     string // "" if none
	vendInvDate string // "" if none
	cost        float64
	totalCost   float64
	otherChg    float64
	exclGst     float64 // 0 with hasGst=false if unknown
	inclGst     float64
	hasGst      bool
	remark      string // "" if none
}

var rawRows = []rawRow{
	{"264899", "2026-04-05", "KAK01680", 100, 153.31, 15330.51, "AC/20026-27/45", "2026-04-07", 75.00, 7500, 0, 7500, 8850, true, ""},
	{"264925", "2026-04-05", "KAK01430", 600, 55.93, 33559.32, "AC/2026-27/65", "2026-04-11", 34.83, 20900, 0, 20900, 24662, true, ""},
	{"264925", "2026-04-05", "KAK01640", 1500, 111.02, 166525.42, "AC/2026-27/76", "2026-04-15", 67.93, 101900, 0, 106500, 125670, true, ""},
	{"265589", "2026-04-10", "KAK01700", 100, 105.25, 10525.42, "", "", 46.00, 4600, 0, 0, 0, false, ""},
	{"268778", "2026-04-27", "KAK01740", 350, 81.99, 28697.03, "AC/2026-27/112", "2026-05-01", 45.29, 15850, 0, 15850, 18703, true, ""},
	{"270300", "2026-05-12", "KAK01190", 100, 43.25, 4324.58, "AC/2026-27/127", "2026-05-15", 29.00, 2900, 0, 2900, 3422, true, ""},
	{"272621", "2026-06-08", "KAK01350", 300, 53.39, 16016.95, "AC/2026-27/188", "2026-06-11", 35.00, 10500, 0, 10500, 12390, true, ""},
	{"273643", "2026-06-21", "KAK01160", 500, 32.03, 16016.95, "AC/2026-27/205", "2026-06-25", 22.60, 11300, 0, 11300, 13334, true, "Discount given Madhu sir"},
	{"275396", "2026-07-10", "KAK01190", 100, 46.61, 4661.00, "AC/2026-27/234", "2026-07-11", 29.00, 2900, 0, 2900, 3422, true, ""},
	{"275530", "2026-07-11", "KAK01120", 500, 35.59, 17796.61, "AC/2026-27/239", "2026-07-16", 22.60, 11300, 0, 11300, 13334, true, ""},
	{"275396", "2026-07-10", "KAK01190", 50, 46.61, 2330.50, "AC/2026-27/242", "2026-07-18", 21.00, 1050, 0, 3150, 3717, true, ""},
	// NOTE: 2 "Samples" rows excluded — no ORDER NO, so no usable po_number.
}

type lineItem struct {
	poNumber            string
	skuCode             string
	productName         string
	quantity            int
	ratePerUnit         float64
	packagingFlat       float64
	sellingPricePerUnit float64
}

type purchaseOrder struct {
	poNumber           string
	customerOrderNo    string
	vendorID           string
	createdBy          string
	status             string
	paymentStatus      string
	gstPct             float64
	orderedDate        string
	invoiceNo          *string
	invoiceDate        *string
	baseTotal          float64
	packagingTotal     float64
	transportTotal     float64
	handlingTotal      float64
	otherChargesTotal  float64
	grossAmount        float64
	gstAmount          float64
	landingCost        float64
	totalQty           int
	landingCostPerUnit float64
	sellingTotal       float64
	grossProfit        float64
	grossMarginPct     float64
	landingPct         float64
	remarks            *string
	lineItems          []lineItem
}

func round2(f float64) float64 {
	return math.Round(f*100) / 100
}

func strPtr(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

func buildPurchaseOrders(rows []rawRow, createdBy string) []purchaseOrder {
	order := []string{}
	grouped := map[string][]rawRow{}
	for _, r := range rows {
		if _, ok := grouped[r.orderNo]; !ok {
			order = append(order, r.orderNo)
		}
		grouped[r.orderNo] = append(grouped[r.orderNo], r)
	}

	var pos []purchaseOrder
	for _, orderNo := range order {
		items := grouped[orderNo]

		var withInvoice []rawRow
		for _, i := range items {
			if i.vendInv != "" {
				withInvoice = append(withInvoice, i)
			}
		}
		hasInvoice := len(withInvoice) > 0

		var baseTotal, otherChargesTotal, sellingTotal float64
		var totalQty int
		hasGst := false
		var grossAmount, landingCost float64

		for _, i := range items {
			baseTotal += i.totalCost
			otherChargesTotal += i.otherChg
			totalQty += i.qty
			sellingTotal += i.sellTotal
			if i.hasGst {
				hasGst = true
				grossAmount += i.exclGst
				landingCost += i.inclGst
			}
		}
		if !hasGst {
			grossAmount = baseTotal
			landingCost = baseTotal
		}
		sellingTotal = round2(sellingTotal)
		gstAmount := landingCost - grossAmount

		landingCostPerUnit := 0.0
		if totalQty != 0 {
			landingCostPerUnit = round2(landingCost / float64(totalQty))
		}
		grossProfit := round2(sellingTotal - landingCost)
		grossMarginPct := 0.0
		landingPct := 0.0
		if sellingTotal != 0 {
			grossMarginPct = round2((grossProfit / sellingTotal) * 100)
			landingPct = round2((landingCost / sellingTotal) * 100)
		}
		gstPct := 18.0
		if grossAmount != 0 {
			gstPct = round2((gstAmount / grossAmount) * 100)
		}

		status := "PO Raised"
		var invoiceNo, invoiceDate *string
		if hasInvoice {
			status = "Received"
			invoiceNo = strPtr(withInvoice[0].vendInv)
			invoiceDate = strPtr(withInvoice[0].vendInvDate)
		}

		remarks := ""
		for _, i := range items {
			if i.remark != "" {
				if remarks != "" {
					remarks += " | "
				}
				remarks += i.remark
			}
		}
		for _, extra := range withInvoice[minInt(1, len(withInvoice)):] {
			note := fmt.Sprintf("Additional vendor invoice %s dated %s for item %s qty %d",
				extra.vendInv, extra.vendInvDate, extra.item, extra.qty)
			if remarks != "" {
				remarks += " | "
			}
			remarks += note
		}

		var lineItems []lineItem
		for _, i := range items {
			lineItems = append(lineItems, lineItem{
				poNumber:            orderNo,
				skuCode:             i.item,
				productName:         i.item, // sheet has no separate description — using code as name
				quantity:            i.qty,
				ratePerUnit:         i.cost,
				packagingFlat:       0,
				sellingPricePerUnit: i.sellPrice,
			})
		}

		pos = append(pos, purchaseOrder{
			poNumber:           orderNo,
			customerOrderNo:    orderNo,
			vendorID:           vendorID,
			createdBy:          createdBy,
			status:             status,
			paymentStatus:      "Unpaid",
			gstPct:             gstPct,
			orderedDate:        items[0].orderDate,
			invoiceNo:          invoiceNo,
			invoiceDate:        invoiceDate,
			baseTotal:          baseTotal,
			packagingTotal:     0,
			transportTotal:     0,
			handlingTotal:      0,
			otherChargesTotal:  otherChargesTotal,
			grossAmount:        grossAmount,
			gstAmount:          gstAmount,
			landingCost:        landingCost,
			totalQty:           totalQty,
			landingCostPerUnit: landingCostPerUnit,
			sellingTotal:       sellingTotal,
			grossProfit:        grossProfit,
			grossMarginPct:     grossMarginPct,
			landingPct:         landingPct,
			remarks:            strPtr(remarks),
			lineItems:          lineItems,
		})
	}
	return pos
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}

// loadEnv tries .env in the current directory, then a few parent directories,
// since this binary is often run from a nested folder like backend/cmd/seed
// while the .env file lives at the backend/ or project root.
func loadEnv() {
	candidates := []string{".env", "../.env", "../../.env", "../../../.env"}
	for _, c := range candidates {
		if err := godotenv.Load(c); err == nil {
			fmt.Printf("Loaded env from %s\n", c)
			return
		}
	}
	fmt.Println("WARNING: no .env file found in ., .., ../.., or ../../.. — relying on already-exported environment variables.")
}

func main() {
	commit := false
	for _, a := range os.Args[1:] {
		if a == "--commit" {
			commit = true
		}
	}

	loadEnv()

	createdBy := os.Getenv("FINANCE_CREATED_BY")
	if createdBy == "" {
		createdBy = createdByDefault
	}

	cfg, err := config.Load()
	if err != nil {
		log.Fatalf("config: %v", err)
	}

	ctx := context.Background()
	pool, err := db.NewPool(ctx, cfg)
	if err != nil {
		log.Fatalf("connect: %v", err)
	}
	defer pool.Close()

	tx, err := pool.Begin(ctx)
	if err != nil {
		log.Fatalf("begin: %v", err)
	}

	purchaseOrders := buildPurchaseOrders(rawRows, createdBy)

	rollbackAndExit := func(err error) {
		_ = tx.Rollback(ctx)
		log.Fatalf("error — rolled back, nothing saved: %v", err)
	}

	_, err = tx.Exec(ctx,
		`INSERT INTO finance_vendors (vendor_id, name, city, status)
		 VALUES (?, ?, ?, 'Active')
		 ON DUPLICATE KEY UPDATE vendor_id = vendor_id`,
		vendorID, vendorName, "BENGALURU")
	if err != nil {
		rollbackAndExit(err)
	}

	lineItemCount := 0
	for _, po := range purchaseOrders {
		_, err = tx.Exec(ctx,
			`INSERT INTO finance_purchase_orders (
			   po_number, customer_order_no, vendor_id, created_by, status, payment_status,
			   gst_pct, ordered_date, invoice_no, invoice_date,
			   base_total, packaging_total, transport_total, handling_total, other_charges_total,
			   gross_amount, gst_amount, landing_cost, total_qty, landing_cost_per_unit,
			   selling_total, gross_profit, gross_margin_pct, landing_pct, remarks
			 ) VALUES (
			   ?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?
			 )`,
			po.poNumber, po.customerOrderNo, po.vendorID, po.createdBy, po.status, po.paymentStatus,
			po.gstPct, po.orderedDate, po.invoiceNo, po.invoiceDate,
			po.baseTotal, po.packagingTotal, po.transportTotal, po.handlingTotal, po.otherChargesTotal,
			po.grossAmount, po.gstAmount, po.landingCost, po.totalQty, po.landingCostPerUnit,
			po.sellingTotal, po.grossProfit, po.grossMarginPct, po.landingPct, po.remarks,
		)
		if err != nil {
			rollbackAndExit(err)
		}

		for _, li := range po.lineItems {
			_, err = tx.Exec(ctx,
				`INSERT INTO finance_order_line_items (
				   po_number, sku_code, product_name, quantity, rate_per_unit, packaging_flat, selling_price_per_unit
				 ) VALUES (?,?,?,?,?,?,?)`,
				li.poNumber, li.skuCode, li.productName, li.quantity, li.ratePerUnit, li.packagingFlat, li.sellingPricePerUnit,
			)
			if err != nil {
				rollbackAndExit(err)
			}
			lineItemCount++
		}
	}

	fmt.Printf("Prepared %d purchase orders / %d line items.\n", len(purchaseOrders), lineItemCount)

	if commit {
		if err := tx.Commit(ctx); err != nil {
			log.Fatalf("commit failed: %v", err)
		}
		fmt.Println("COMMITTED — data is now in the database.")
	} else {
		_ = tx.Rollback(ctx)
		fmt.Println("DRY RUN — rolled back, nothing was saved. Re-run with --commit to actually load it.")
	}
}
