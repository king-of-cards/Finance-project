package main

// Seeds real vendor rows extracted from finance_data_entry_template_updated.xlsx
// (sheet: finance_vendors). The sheet's first data row (yellow) is the example
// row matching the vendor already seeded as V001 — it is intentionally excluded
// here.
//
// NOTE on vendor_id: the template marks it "(auto)". There's no evidence in the
// existing codebase of a DB-side sequence/default for it (the earlier seed
// script assigned V001/V002/V003 manually), so this script generates the next
// ids itself (V004, V005, ...) based on the current max vendor_id in the table.
// If your schema actually has a DB default/trigger for vendor_id, tell me and
// I'll switch this to `INSERT ... DEFAULT VALUES ... RETURNING vendor_id`
// instead.
//
// NOTE on data quality: SANSKRUTI, SHREE SWAMI CARDS, and SUVARNA INC. all carry
// the identical gst_number "29AAFCK4712K1ZB" in the source sheet — almost
// certainly a copy/paste error, not three vendors sharing one GSTIN. This script
// does NOT dedupe on gst_number (that would silently drop two real vendors); it
// dedupes on name instead, and prints a warning for the GST collision so you can
// go fix the source sheet.

import (
	"context"
	"fmt"
	"log"
	"strconv"
	"strings"
	"time"

	"github.com/king-of-cards/finance-project/internal/config"
	"github.com/king-of-cards/finance-project/internal/db"
)

type templateVendor struct {
	Name            string
	City            string
	ContactPerson   *string
	Phone           *string
	Email           *string
	Address         *string
	GSTNumber       *string
	PANNumber       *string
	PaymentTerms    *string
	AvgDeliveryDays *int
	Rating          *float64
	Status          string
}

func s(v string) *string {
	v = strings.TrimSpace(v)
	if v == "" {
		return nil
	}
	return &v
}

func i(v int) *int {
	return &v
}

func titleStatus(raw string) string {
	switch strings.ToUpper(strings.TrimSpace(raw)) {
	case "ACTIVE":
		return "Active"
	case "INACTIVE":
		return "Inactive"
	default:
		return strings.TrimSpace(raw)
	}
}

// Extracted verbatim from the finance_vendors sheet, excluding the yellow
// example row (V001 / Steel Traders Pvt Ltd, already in the DB).
var templateVendors = []templateVendor{
	{Name: "AAKARSHAK CARDS", City: "JAIPUR", ContactPerson: s("ratneshwar murthy"), Phone: s("9414065049"), Email: nil, Address: s("f-109A ,kartarpura ind .area jaipur"), GSTNumber: s("08AAUFA5437F127"), PANNumber: s("AAUFA5437F"), PaymentTerms: nil, AvgDeliveryDays: i(7), Rating: nil, Status: titleStatus("ACTIVE")},
	{Name: "CREATIVE CRAFT", City: "Mumbai", ContactPerson: nil, Phone: s("9323018094"), Email: nil, Address: s("68 ,HKADILKAR ROAD"), GSTNumber: s("27AAAPD6302N1ZW"), PANNumber: s("AAAPD6302N"), PaymentTerms: nil, AvgDeliveryDays: i(7), Rating: nil, Status: titleStatus("ACTIVE")},
	{Name: "FARRY ARTS", City: "MUMBAI", ContactPerson: s("farhan"), Phone: s("9892696605"), Email: s("farryarts@gmail.com"), Address: s("18 bit chawal ,shree ganeshmancha zuber road"), GSTNumber: s("27DDQPS5663K1ZK"), PANNumber: s("DDQPS5663K"), PaymentTerms: nil, AvgDeliveryDays: i(7), Rating: nil, Status: titleStatus("ACTIVE")},
	{Name: "JIMIT CARD", City: "DADAR", ContactPerson: s("sumit shah"), Phone: s("9870957195"), Email: s("JIMITCARD@GMAIL.COM"), Address: s("SENEPATI BAPAT MARG OPP RAILWAY STATION"), GSTNumber: s("27AIIPS5681F1ZT"), PANNumber: s("AIIPS5681F"), PaymentTerms: nil, AvgDeliveryDays: i(7), Rating: nil, Status: titleStatus("ACTIVE")},
	{Name: "LUXURY WEDDING INVITE AND PACKAGING", City: "DELHI", ContactPerson: s("suraj"), Phone: s("8178400580"), Email: s("luxaryweddinginvite@gmai.com"), Address: s("b-201,pocketb,okhlaphase 1 okhlaindustrial estate"), GSTNumber: s("07IJDPK4977E1ZV"), PANNumber: s("IJDPK4977E"), PaymentTerms: nil, AvgDeliveryDays: i(7), Rating: nil, Status: titleStatus("ACTIVE")},
	{Name: "MACKMARKCARDS", City: "Mumbai", ContactPerson: s("ramanik bhai"), Phone: s("9820098811"), Email: s("MACKMARKCARDS@GMAIL.COM"), Address: s("KHADILKAR ROAD,P.B C.P.PTANK"), GSTNumber: s("27ABKPD4911A1Z8"), PANNumber: s("ABKPD4911A"), PaymentTerms: nil, AvgDeliveryDays: i(7), Rating: nil, Status: titleStatus("ACTIVE")},
	{Name: "MANI CREATION", City: "Mumbai", ContactPerson: s("gajendra kothari"), Phone: s("9820979423"), Email: s("manicreation27@gmail.com"), Address: s("milan industrial estate abhudaya nagar kalachoki"), GSTNumber: s("27AJVPK4846L1ZC"), PANNumber: s("AJVPK4846L"), PaymentTerms: nil, AvgDeliveryDays: i(7), Rating: nil, Status: titleStatus("ACTIVE")},
	{Name: "MANGLIK MARKETING", City: "bangalore", ContactPerson: s("rikabji"), Phone: s("9036132768"), Email: s("MANGLIKPM1917@GMAIL.COM"), Address: s("11th cross 1st main ,sampangiramanagar bng"), GSTNumber: s("29AASPR6786J1ZG"), PANNumber: s("AASPR6786J"), PaymentTerms: nil, AvgDeliveryDays: i(0), Rating: nil, Status: titleStatus("ACTIVE")},
	{Name: "PATRIKA PALACE", City: "Mumbai", ContactPerson: s("maneesha"), Phone: s("9821302347"), Email: s("patrikhapalace@hotmail.com"), Address: s("8/88,NARAYAN WADI KHADIKAR ROAD"), GSTNumber: s("27AAAPF1049E1ZB"), PANNumber: s("AAAPF1049E"), PaymentTerms: nil, AvgDeliveryDays: i(7), Rating: nil, Status: titleStatus("ACTIVE")},
	{Name: "RASIKLAL & BROS", City: "Mumbai", ContactPerson: s("rohan desai"), Phone: s("9833433993"), Email: s("RASIKSON@GMAIL.COM"), Address: s("82,EKADASHI APARTMENT,DR PARKESH STREET"), GSTNumber: s("27ATHPD2599M1Z5"), PANNumber: s("ATHPD2599M"), PaymentTerms: nil, AvgDeliveryDays: i(7), Rating: nil, Status: titleStatus("ACTIVE")},
	{Name: "REAL CARDS", City: "Mumbai", ContactPerson: nil, Phone: s("9869121961"), Email: s("REALCARDS@GMAIL.COM"), Address: s("210,dadiseth agairy lane ,chira bazar ,side corner"), GSTNumber: s("27AKWPR7883A1ZE"), PANNumber: s("AKWPR7883A"), PaymentTerms: nil, AvgDeliveryDays: i(7), Rating: nil, Status: titleStatus("ACTIVE")},
	{Name: "REMCO CARD MFG.CO.", City: "Mumbai", ContactPerson: s("rejesh"), Phone: s("9820686108"), Email: s("REMCOCARD@GMAIL.COM"), Address: s("171 ,DADISETH AGAIRY LANE"), GSTNumber: s("27AAAPV4157H1ZI"), PANNumber: s("AAAPV4157H"), PaymentTerms: nil, AvgDeliveryDays: i(7), Rating: nil, Status: titleStatus("ACTIVE")},
	{Name: "RISHABH MARKETING", City: "bangalore", ContactPerson: s("mahendra gandhi"), Phone: s("9448492415"), Email: s("rishabhmarketing2003@gmail.com"), Address: s("no487avenue road opp raj market bng"), GSTNumber: s("29AFZPG2227B1ZF"), PANNumber: s("AFZPG2227B"), PaymentTerms: nil, AvgDeliveryDays: i(1), Rating: nil, Status: titleStatus("ACTIVE")},
	{Name: "SANSKRUTI", City: "Mumbai", ContactPerson: nil, Phone: s("8073526747"), Email: s("sanskruticards@gmail.com"), Address: s("1&2floor,shiverny apartment,mughbhatlane"), GSTNumber: s("29AAFCK4712K1ZB"), PANNumber: s("AAFCK4712K"), PaymentTerms: nil, AvgDeliveryDays: i(7), Rating: nil, Status: titleStatus("ACTIVE")},
	{Name: "SHREE SWAMI CARDS", City: "Mumbai", ContactPerson: s("sagar"), Phone: s("9930827995"), Email: s("shreeswamicards@gmail.com"), Address: s("17,1aplot bhagwandastapidas bldg ,shankarbari lane"), GSTNumber: s("29AAFCK4712K1ZB"), PANNumber: s("AAFCK4712K"), PaymentTerms: nil, AvgDeliveryDays: i(7), Rating: nil, Status: titleStatus("ACTIVE")},
	{Name: "SUBHAM CARDS", City: "Mumbai", ContactPerson: nil, Phone: s("8767756107"), Email: s("SUBHAMCARDS@GMAIL.COM"), Address: s("199JSSROAD OPP GAIWADI GIRGUM CHARNI ROAD"), GSTNumber: s("27ABGPC1466P1ZE"), PANNumber: s("ABGPC1466P"), PaymentTerms: nil, AvgDeliveryDays: i(7), Rating: nil, Status: titleStatus("ACTIVE")},
	{Name: "SUVARNA INC.", City: "bangalore", ContactPerson: s("rahul khariwal"), Phone: s("8431993155"), Email: s("SUVARNA.INCBLR@GMAIL.COM"), Address: s("NO16 GROUNDFLOOR,TDLANE,COTTONPET CROSS"), GSTNumber: s("29AAFCK4712K1ZB"), PANNumber: s("AAFCK4712K"), PaymentTerms: nil, AvgDeliveryDays: i(1), Rating: nil, Status: titleStatus("ACTIVE")},
	{Name: "VENIS CARDS", City: "Mumbai", ContactPerson: nil, Phone: s("9972035012"), Email: s("veniscards@gmail.com"), Address: s("groundfloor keshvaji naik chawl off khadilkar road"), GSTNumber: s("27AIMPJ2554Q1ZL"), PANNumber: s("AIMPJ2554Q"), PaymentTerms: nil, AvgDeliveryDays: i(7), Rating: nil, Status: titleStatus("ACTIVE")},
}

func main() {
	cfg, err := config.Load()
	if err != nil {
		log.Fatalf("config error: %v", err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	pool, err := db.NewPool(ctx, cfg)
	if err != nil {
		log.Fatalf("could not connect to database: %v", err)
	}
	defer pool.Close()

	// --- flag the GST duplication issue up front, don't silently swallow it ---
	gstSeen := map[string][]string{}
	for _, v := range templateVendors {
		if v.GSTNumber != nil {
			gstSeen[*v.GSTNumber] = append(gstSeen[*v.GSTNumber], v.Name)
		}
	}
	for gst, names := range gstSeen {
		if len(names) > 1 {
			fmt.Printf("⚠️  gst_number %s is repeated across vendors in the source sheet: %s — inserting all of them anyway, please fix the sheet\n", gst, strings.Join(names, ", "))
		}
	}

	// --- figure out the next vendor_id, e.g. V003 -> V004 ---
	var maxID *string
	err = pool.QueryRow(ctx, `SELECT MAX(vendor_id) FROM finance_vendors WHERE vendor_id REGEXP '^V[0-9]+$'`).Scan(&maxID)
	if err != nil {
		log.Fatalf("reading max vendor_id: %v", err)
	}
	nextNum := 1
	if maxID != nil {
		if n, convErr := strconv.Atoi(strings.TrimPrefix(*maxID, "V")); convErr == nil {
			nextNum = n + 1
		}
	}

	inserted, skipped := 0, 0

	for _, v := range templateVendors {
		var exists bool
		if err := pool.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM finance_vendors WHERE name = ?)`, v.Name).Scan(&exists); err != nil {
			log.Fatalf("checking existing vendor %q: %v", v.Name, err)
		}
		if exists {
			fmt.Printf("skip (already exists): %s\n", v.Name)
			skipped++
			continue
		}

		vendorID := fmt.Sprintf("V%03d", nextNum)
		nextNum++

		// payment_terms is NOT NULL in the real schema (discovered from the
		// first run's SQLSTATE 23502). Most rows in the sheet left it blank,
		// so default to "Net 30" when the sheet didn't specify one.
		paymentTerms := "Net 30"
		if v.PaymentTerms != nil {
			paymentTerms = *v.PaymentTerms
		}

		_, err := pool.Exec(ctx, `
			INSERT INTO finance_vendors
				(vendor_id, name, city, contact_person, phone, email, address,
				 gst_number, pan_number, payment_terms, avg_delivery_days, rating, status)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		`, vendorID, v.Name, v.City, v.ContactPerson, v.Phone, v.Email, v.Address,
			v.GSTNumber, v.PANNumber, paymentTerms, v.AvgDeliveryDays, v.Rating, v.Status)
		if err != nil {
			log.Fatalf("inserting vendor %q: %v", v.Name, err)
		}

		fmt.Printf("✅ seeded vendor: %s (%s)\n", vendorID, v.Name)
		inserted++
	}

	fmt.Printf("done. inserted=%d skipped=%d\n", inserted, skipped)

	// --- no real PO / line item rows to seed yet ---
	// finance_purchase_orders and finance_order_line_items sheets in the
	// uploaded template only contain their yellow example row (PO-1001 /
	// SKU-STEEL-01), which is already in the DB from the earlier seed script.
	// Once those sheets are filled in with real rows, this script (or a
	// follow-up one) can seed finance_purchase_orders, finance_order_line_items,
	// and finance_line_item_charges the same way.
}
