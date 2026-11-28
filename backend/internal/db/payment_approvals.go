package db

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"
)

var (
	ErrPaymentInvoiceNotFound = errors.New("invoice not found")
	ErrAlreadyApproved        = errors.New("nothing left to approve for this invoice")
	ErrNotAllVerified         = errors.New("tick every line that is new on this invoice before approving")
	ErrCannotApprove          = errors.New("invoice total is missing; fix the purchase data first")
	ErrNotApproved            = errors.New("invoice must be approved before it can be marked paid")
	ErrAlreadyPaid            = errors.New("invoice is already paid")
	ErrNothingToPay           = errors.New("no approved amount is waiting to be paid")
	ErrApprovalStale          = errors.New("approved amount is higher than the invoice total now; review the purchase data")
)

// ---------- types ----------

type PaymentInvoice struct {
	ID              int        `json:"id"` // header purchase_data id
	SupplierName    string     `json:"supplier_name"`
	InvoiceNo       string     `json:"invoice_no"`
	InvoiceDate     *time.Time `json:"invoice_date"`
	LineCount       int        `json:"line_count"`
	TotalQty        int        `json:"total_qty"`
	BaseCost        float64    `json:"base_cost"`
	OtherCharges    float64    `json:"other_charges"`
	TotalExclGST    *float64   `json:"total_excl_gst"`
	TotalPayable    *float64   `json:"total_payable"`
	GSTAmount       *float64   `json:"gst_amount"`
	UnreceivedExcl  *float64   `json:"unreceived_excl"` // invoiced ex-GST minus lines recorded so far (info only)
	SellingTotal    *float64   `json:"selling_total"`   // sale value for the qty bought on this invoice
	GrossProfit     *float64   `json:"gross_profit"`
	GrossMarginPct  *float64   `json:"gross_margin_pct"` // profit / cost * 100
	UnlinkedLines   int        `json:"unlinked_lines"`
	Status          string     `json:"status"`         // Pending Approval | Partially Approved | Approved | Paid | Changed After Approval
	PaymentStatus   string     `json:"payment_status"` // Unpaid | Part Paid | Paid
	ApprovalBatches int        `json:"approval_batches"`
	ApprovedTotal   float64    `json:"approved_total"`
	PaidTotal       float64    `json:"paid_total"`
	Outstanding     *float64   `json:"outstanding_approval"` // payable - approved so far
	ApprovedBy      *string    `json:"approved_by"`
	ApprovedAt      *time.Time `json:"approved_at"`
	DueDate         *time.Time `json:"due_date"`
	PaidAt          *time.Time `json:"paid_at"`
	CanApprove      bool       `json:"can_approve"`
	CanPay          bool       `json:"can_pay"`
}

type PaymentLine struct {
	LineItemID   int      `json:"line_item_id"`
	VendorCode   *string  `json:"vendor_code"`
	ItemCode     *string  `json:"item_code"`
	OrderNo      *string  `json:"order_no"`
	DealerName   *string  `json:"dealer_name"`
	SalesID      *int     `json:"sales_id"`
	SaleQty      *int     `json:"sale_qty"`
	Qty          *int     `json:"quantity"`
	CostPrice    *float64 `json:"cost_price"`
	TotalCost    *float64 `json:"total_cost"`
	OtherCharges *float64 `json:"other_charges"`
	SellingTotal *float64 `json:"selling_total"`
	Verified     bool     `json:"verified"` // already covered by an earlier approval batch
}

type Delivery struct {
	PurchaseID    int        `json:"purchase_id"`
	InvoiceID     int        `json:"invoice_id"`
	InvoiceNo     string     `json:"invoice_no"`
	InvoiceDate   *time.Time `json:"invoice_date"`
	Qty           *int       `json:"qty"`
	InvoiceStatus string     `json:"invoice_status"`
	ThisInvoice   bool       `json:"this_invoice"`
}

type OrderItemQty struct {
	Item            string     `json:"item"`
	SoldQty         int        `json:"sold_qty"`
	BoughtQty       int        `json:"bought_qty"`
	BoughtOnInvoice int        `json:"bought_on_invoice"`
	PendingQty      int        `json:"pending_qty"`
	State           string     `json:"state"` // Complete | Partly received | Not received | Excess
	Deliveries      []Delivery `json:"deliveries"`
}

type OrderContext struct {
	OrderNo      string         `json:"order_no"`
	DealerName   *string        `json:"dealer_name"`
	OrderDate    *time.Time     `json:"order_date"`
	SalesTotal   float64        `json:"sales_total"`
	Cost         float64        `json:"cost"`
	Profit       *float64       `json:"profit"`
	MarginPct    *float64       `json:"margin_pct"`
	MarginStatus string         `json:"margin_status"`
	InvoiceCount int            `json:"invoice_count"`
	InvoicesPaid int            `json:"invoices_paid"`
	Items        []OrderItemQty `json:"items"`
}

type PaymentInvoiceDetail struct {
	PaymentInvoice
	Lines        []PaymentLine  `json:"line_items"`
	OrderContext []OrderContext `json:"order_context"`
}

type PaymentFilters struct {
	Status   string
	Supplier string
	From     string
	To       string
	Search   string
}

type PaginatedPaymentInvoices struct {
	Orders     []PaymentInvoice `json:"orders"`
	Page       int              `json:"page"`
	Limit      int              `json:"limit"`
	Total      int              `json:"total"`
	TotalPages int              `json:"total_pages"`
}

// ---------- invoice list / status ----------

// Status is derived from money, never from quantity:
//
//	no batch                       -> Pending Approval
//	payable > approved             -> Partially Approved (new amount waiting for approval)
//	approved > payable             -> Changed After Approval (blocked)
//	everything approved is paid    -> Paid, otherwise Approved
//
// Selling total is scaled to the qty bought on this invoice, so a sale delivered in
// parts is split across its invoices instead of being counted fully on each one.
const paymentCTE = `
WITH sale AS (
	SELECT x.header_id,
	       -- Postgres LEAST() skips NULLs; MySQL returns NULL, hence the COALESCE(..., 1)
	       SUM(s.total_amt * LEAST(1, COALESCE(x.qty_here / NULLIF(s.qty, 0), 1))) AS selling_total
	FROM (SELECT header_id, sales_id, SUM(qty) AS qty_here
	      FROM purchase_lines_v
	      WHERE header_id IS NOT NULL AND sales_id IS NOT NULL
	      GROUP BY header_id, sales_id) x
	JOIN sales_data s ON s.id = x.sales_id
	GROUP BY x.header_id
),
inv AS (
	SELECT v.id, v.supplier_name, v.invoice_ref, v.invoice_date, v.line_count, v.total_qty,
	       v.base_cost, v.other_charges, v.excl_gst, v.incl_gst,
	       v.incl_gst - v.excl_gst AS gst,
	       v.excl_gst - (v.base_cost + v.other_charges) AS unreceived_excl,
	       sale.selling_total,
	       CASE WHEN v.unlinked_lines = 0
	            THEN sale.selling_total - (v.base_cost + v.other_charges) END AS gross_profit,
	       CASE WHEN v.unlinked_lines = 0
	            THEN ROUND((sale.selling_total - (v.base_cost + v.other_charges))
	                 / NULLIF(v.base_cost + v.other_charges, 0) * 100, 2) END AS margin_pct,
	       v.unlinked_lines,
	       CASE WHEN v.batches = 0 THEN 'Pending Approval'
	            WHEN v.incl_gst IS NULL THEN 'Changed After Approval'
	            WHEN v.incl_gst - v.approved_total > 1.00 THEN 'Partially Approved'
	            WHEN v.approved_total - v.incl_gst > 1.00 THEN 'Changed After Approval'
	            WHEN v.paid_total >= v.approved_total THEN 'Paid'
	            ELSE 'Approved' END AS status,
	       CASE WHEN v.paid_total = 0 THEN 'Unpaid'
	            WHEN v.paid_total >= COALESCE(v.incl_gst, v.approved_total) - 1.00 THEN 'Paid'
	            ELSE 'Part Paid' END AS payment_status,
	       v.batches, v.approved_total, v.paid_total,
	       v.incl_gst - v.approved_total AS outstanding,
	       v.approved_by, v.approved_at, v.due_date, v.paid_at
	FROM payment_invoices_v v
	LEFT JOIN sale ON sale.header_id = v.id
)`

const paymentCols = `id, supplier_name, invoice_ref, invoice_date, line_count, total_qty,
	base_cost, other_charges, excl_gst, incl_gst, gst, unreceived_excl,
	selling_total, gross_profit, margin_pct, unlinked_lines, status, payment_status,
	batches, approved_total, paid_total, outstanding,
	approved_by, approved_at, due_date, paid_at`

type payScanner interface{ Scan(dest ...any) error }

func scanPaymentInvoice(r payScanner, o *PaymentInvoice) error {
	err := r.Scan(&o.ID, &o.SupplierName, &o.InvoiceNo, &o.InvoiceDate, &o.LineCount, &o.TotalQty,
		&o.BaseCost, &o.OtherCharges, &o.TotalExclGST, &o.TotalPayable, &o.GSTAmount, &o.UnreceivedExcl,
		&o.SellingTotal, &o.GrossProfit, &o.GrossMarginPct, &o.UnlinkedLines, &o.Status, &o.PaymentStatus,
		&o.ApprovalBatches, &o.ApprovedTotal, &o.PaidTotal, &o.Outstanding,
		&o.ApprovedBy, &o.ApprovedAt, &o.DueDate, &o.PaidAt)
	if err != nil {
		return err
	}
	o.CanApprove = (o.Status == "Pending Approval" || o.Status == "Partially Approved") &&
		o.TotalPayable != nil && o.TotalExclGST != nil
	o.CanPay = (o.Status == "Approved" || o.Status == "Partially Approved") &&
		o.PaidTotal < o.ApprovedTotal-0.005
	return nil
}

func buildPaymentWhere(f PaymentFilters) (string, []interface{}) {
	var conds []string
	var args []interface{}
	add := func(cond string, v interface{}) {
		args = append(args, v)
		conds = append(conds, cond)
	}
	if f.Status != "" {
		add("status = ?", f.Status)
	}
	if f.Supplier != "" {
		add("supplier_name = ?", f.Supplier)
	}
	if f.From != "" {
		add("invoice_date >= CAST(? AS DATE)", f.From)
	}
	if f.To != "" {
		add("invoice_date <= CAST(? AS DATE)", f.To)
	}
	if f.Search != "" {
		conds = append(conds, likeAny([]string{"invoice_ref", "supplier_name"}))
		args = append(args, "%"+f.Search+"%", "%"+f.Search+"%")
	}
	if len(conds) == 0 {
		return "", args
	}
	return " WHERE " + strings.Join(conds, " AND "), args
}

func GetPaymentInvoices(ctx context.Context, pool *Pool, f PaymentFilters, page, limit int) (*PaginatedPaymentInvoices, error) {
	where, args := buildPaymentWhere(f)

	var total int
	if err := pool.QueryRow(ctx, paymentCTE+" SELECT COUNT(*) FROM inv"+where, args...).Scan(&total); err != nil {
		return nil, fmt.Errorf("counting payment invoices: %w", err)
	}

	q := paymentCTE + " SELECT " + paymentCols + " FROM inv" + where +
		" ORDER BY invoice_date IS NULL, invoice_date DESC, id DESC LIMIT ? OFFSET ?"
	args = append(args, limit, (page-1)*limit)

	rows, err := pool.Query(ctx, q, args...)
	if err != nil {
		return nil, fmt.Errorf("querying payment invoices: %w", err)
	}
	defer rows.Close()

	orders := []PaymentInvoice{}
	for rows.Next() {
		var o PaymentInvoice
		if err := scanPaymentInvoice(rows, &o); err != nil {
			return nil, fmt.Errorf("scanning payment invoice: %w", err)
		}
		orders = append(orders, o)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterating payment invoices: %w", err)
	}

	totalPages := (total + limit - 1) / limit
	if totalPages == 0 {
		totalPages = 1
	}
	return &PaginatedPaymentInvoices{Orders: orders, Page: page, Limit: limit, Total: total, TotalPages: totalPages}, nil
}

// ---------- order context (quantities are recorded, never enforced) ----------

// querier is satisfied by both *Pool and *Tx.
type querier interface {
	Query(ctx context.Context, query string, args ...any) (*sql.Rows, error)
}

// my    = orders touched by invoice ? (first argument)
// srows = every sales row of those orders (not only the rows on this invoice)
const orderRowsCTE = `
WITH my AS (
	SELECT DISTINCT s.supplier_name, s.order_no
	FROM purchase_lines_v l
	JOIN sales_data s ON s.id = l.sales_id
	WHERE l.header_id = ? AND TRIM(COALESCE(s.order_no, '')) <> ''
),
srows AS (
	SELECT s.id, s.supplier_name, s.order_no, s.dealer_name, s.order_date,
	       UPPER(TRIM(COALESCE(s.item_code, ''))) AS item, s.qty, s.total_amt
	FROM sales_data s
	JOIN my ON my.supplier_name = s.supplier_name AND my.order_no = s.order_no
)`

func qtyState(sold, bought int) string {
	switch {
	case bought == sold:
		return "Complete"
	case bought == 0:
		return "Not received"
	case bought < sold:
		return "Partly received"
	default:
		return "Excess"
	}
}

func loadOrderContext(ctx context.Context, q querier, id int) ([]OrderContext, error) {
	type okey struct{ sup, order string }
	byKey := map[okey]*OrderContext{}
	list := []*OrderContext{}

	// 1) sold vs received per order + SKU
	rows, err := q.Query(ctx, orderRowsCTE+`,
	sold AS (
		SELECT supplier_name, order_no, item, MIN(dealer_name) AS dealer, MIN(order_date) AS odate,
		       COALESCE(SUM(qty), 0) AS sold_qty, COALESCE(SUM(total_amt), 0) AS sales
		FROM srows GROUP BY supplier_name, order_no, item
	),
	bought AS (
		SELECT sr.supplier_name, sr.order_no, sr.item,
		       COALESCE(SUM(p.qty), 0) AS bought_qty,
		       COALESCE(SUM(CASE WHEN p.id IN (SELECT id FROM purchase_lines_v WHERE header_id = ?)
		                         THEN p.qty END), 0) AS bought_here
		FROM srows sr
		JOIN purchase_data p ON p.sales_id = sr.id
		GROUP BY sr.supplier_name, sr.order_no, sr.item
	)
	SELECT so.supplier_name, so.order_no, so.dealer, so.odate, so.item, so.sold_qty, so.sales,
	       COALESCE(b.bought_qty, 0), COALESCE(b.bought_here, 0)
	FROM sold so
	LEFT JOIN bought b ON b.supplier_name = so.supplier_name AND b.order_no = so.order_no AND b.item = so.item
	ORDER BY so.odate IS NULL, so.odate, so.order_no, so.item`, id, id) // ? in orderRowsCTE + ? in bought_here
	if err != nil {
		return nil, fmt.Errorf("querying order items: %w", err)
	}
	for rows.Next() {
		var sup, ord, item string
		var dealer *string
		var odate *time.Time
		var sold, bought, here int
		var sales float64
		if err := rows.Scan(&sup, &ord, &dealer, &odate, &item, &sold, &sales, &bought, &here); err != nil {
			rows.Close()
			return nil, fmt.Errorf("scanning order item: %w", err)
		}
		k := okey{sup, ord}
		o, ok := byKey[k]
		if !ok {
			o = &OrderContext{OrderNo: ord, DealerName: dealer, OrderDate: odate, Items: []OrderItemQty{}}
			byKey[k] = o
			list = append(list, o)
		}
		o.SalesTotal += sales
		pending := sold - bought
		if pending < 0 {
			pending = 0
		}
		o.Items = append(o.Items, OrderItemQty{
			Item: item, SoldQty: sold, BoughtQty: bought, BoughtOnInvoice: here,
			PendingQty: pending, State: qtyState(sold, bought), Deliveries: []Delivery{},
		})
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterating order items: %w", err)
	}
	if len(list) == 0 {
		return []OrderContext{}, nil
	}

	// Safe to take pointers now: no more appends to any Items slice.
	itemPtr := map[string]*OrderItemQty{}
	for k, o := range byKey {
		for i := range o.Items {
			itemPtr[k.sup+"|"+k.order+"|"+o.Items[i].Item] = &o.Items[i]
		}
	}

	// 2) delivery history: every purchase row of those orders, oldest first
	rows, err = q.Query(ctx, orderRowsCTE+`
	SELECT sr.supplier_name, sr.order_no, sr.item, p.id, l.header_id, l.invoice_ref, l.invoice_date, p.qty
	FROM srows sr
	JOIN purchase_data p ON p.sales_id = sr.id
	JOIN purchase_lines_v l ON l.id = p.id
	ORDER BY sr.order_no, sr.item, l.invoice_date IS NULL, l.invoice_date, p.id`, id)
	if err != nil {
		return nil, fmt.Errorf("querying deliveries: %w", err)
	}
	invoiceIDs := map[int32]bool{}
	type dref struct {
		o   *OrderContext
		key string
		d   Delivery
	}
	var all []dref
	for rows.Next() {
		var sup, ord, item string
		var pid int
		var hid *int
		var ref *string
		var idate *time.Time
		var qty *int
		if err := rows.Scan(&sup, &ord, &item, &pid, &hid, &ref, &idate, &qty); err != nil {
			rows.Close()
			return nil, fmt.Errorf("scanning delivery: %w", err)
		}
		o, ok := byKey[okey{sup, ord}]
		if !ok {
			continue
		}
		d := Delivery{PurchaseID: pid, InvoiceDate: idate, Qty: qty}
		if hid != nil {
			d.InvoiceID = *hid
			d.ThisInvoice = *hid == id
			invoiceIDs[int32(*hid)] = true
		}
		if ref != nil {
			d.InvoiceNo = *ref
		}
		all = append(all, dref{o: o, key: sup + "|" + ord + "|" + item, d: d})
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterating deliveries: %w", err)
	}

	// 3) status of each invoice that appears in the history
	status := map[int]string{}
	if len(invoiceIDs) > 0 {
		ids := make([]any, 0, len(invoiceIDs))
		for i := range invoiceIDs {
			ids = append(ids, i)
		}
		rows, err = q.Query(ctx, paymentCTE+" SELECT id, status FROM inv WHERE id IN ("+placeholders(len(ids))+")", ids...)
		if err != nil {
			return nil, fmt.Errorf("querying invoice statuses: %w", err)
		}
		for rows.Next() {
			var iid int
			var st string
			if err := rows.Scan(&iid, &st); err != nil {
				rows.Close()
				return nil, fmt.Errorf("scanning invoice status: %w", err)
			}
			status[iid] = st
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return nil, fmt.Errorf("iterating invoice statuses: %w", err)
		}
	}
	seen := map[*OrderContext]map[int]bool{}
	paid := map[*OrderContext]map[int]bool{}
	for _, x := range all {
		x.d.InvoiceStatus = status[x.d.InvoiceID]
		if it := itemPtr[x.key]; it != nil {
			it.Deliveries = append(it.Deliveries, x.d)
		}
		if x.d.InvoiceID != 0 {
			if seen[x.o] == nil {
				seen[x.o], paid[x.o] = map[int]bool{}, map[int]bool{}
			}
			seen[x.o][x.d.InvoiceID] = true
			if x.d.InvoiceStatus == "Paid" {
				paid[x.o][x.d.InvoiceID] = true
			}
		}
	}
	for _, o := range list {
		o.InvoiceCount = len(seen[o])
		o.InvoicesPaid = len(paid[o])
	}

	// 4) order-level margin, same rules as the dashboard (profit / cost * 100)
	orderNos := make([]any, 0, len(list))
	for _, o := range list {
		orderNos = append(orderNos, o.OrderNo)
	}
	rows, err = q.Query(ctx, orderMarginCTE+`
		SELECT supplier_name, order_no, sales, cost, status FROM om
		WHERE order_no IN (`+placeholders(len(orderNos))+`)`, orderNos...)
	if err != nil {
		return nil, fmt.Errorf("querying order margins: %w", err)
	}
	for rows.Next() {
		var sup, ord, st string
		var sales, cost float64
		if err := rows.Scan(&sup, &ord, &sales, &cost, &st); err != nil {
			rows.Close()
			return nil, fmt.Errorf("scanning order margin: %w", err)
		}
		if o, ok := byKey[okey{sup, ord}]; ok {
			o.Cost = cost
			o.MarginStatus = st
			if st == "OK" {
				p := sales - cost
				m := marginPct(p, cost)
				o.Profit, o.MarginPct = &p, &m
			}
		}
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterating order margins: %w", err)
	}

	out := make([]OrderContext, 0, len(list))
	for _, o := range list {
		out = append(out, *o)
	}
	return out, nil
}

// ---------- detail ----------

func GetPaymentInvoiceDetail(ctx context.Context, pool *Pool, id int) (*PaymentInvoiceDetail, error) {
	var d PaymentInvoiceDetail
	err := scanPaymentInvoice(
		pool.QueryRow(ctx, paymentCTE+" SELECT "+paymentCols+" FROM inv WHERE id = ?", id), &d.PaymentInvoice)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrPaymentInvoiceNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("querying payment invoice: %w", err)
	}

	rows, err := pool.Query(ctx, `
		SELECT l.id, l.vendor_code, s.item_code, s.order_no, s.dealer_name, l.sales_id, s.qty,
		       l.qty, l.cost_price, l.total_cost, l.other_charges, s.total_amt,
		       EXISTS (SELECT 1 FROM payment_approval_lines pal WHERE pal.purchase_id = l.id)
		FROM purchase_lines_v l
		LEFT JOIN sales_data s ON s.id = l.sales_id
		WHERE l.header_id = ?
		ORDER BY s.order_no IS NULL, s.order_no, l.source_row, l.id`, id)
	if err != nil {
		return nil, fmt.Errorf("querying invoice lines: %w", err)
	}
	d.Lines = []PaymentLine{}
	for rows.Next() {
		var l PaymentLine
		if err := rows.Scan(&l.LineItemID, &l.VendorCode, &l.ItemCode, &l.OrderNo, &l.DealerName,
			&l.SalesID, &l.SaleQty, &l.Qty, &l.CostPrice, &l.TotalCost, &l.OtherCharges,
			&l.SellingTotal, &l.Verified); err != nil {
			rows.Close()
			return nil, fmt.Errorf("scanning invoice line: %w", err)
		}
		d.Lines = append(d.Lines, l)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterating invoice lines: %w", err)
	}

	if d.OrderContext, err = loadOrderContext(ctx, pool, id); err != nil {
		return nil, err
	}
	return &d, nil
}

// ---------- approve ----------

type qtySnap struct {
	OrderNo string `json:"order_no"`
	Item    string `json:"item"`
	Sold    int    `json:"sold"`
	Bought  int    `json:"bought"`
	Here    int    `json:"bought_on_invoice"`
}

// ApprovePayment approves the lines that are new since the last batch, for the amount
// not yet approved. Quantities are snapshotted but never block.
func ApprovePayment(ctx context.Context, pool *Pool, id int, verifiedIDs []int,
	actor string, comment, dueDate *string) (*PaymentInvoiceDetail, error) {

	tx, err := pool.Begin(ctx)
	if err != nil {
		return nil, fmt.Errorf("beginning transaction: %w", err)
	}
	defer tx.Rollback(ctx)

	// Serialise approvers on the same invoice, and stop edits to its rows meanwhile.
	var one int
	err = tx.QueryRow(ctx, `SELECT 1 FROM purchase_data WHERE id = ? FOR UPDATE`, id).Scan(&one)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrPaymentInvoiceNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("locking invoice header: %w", err)
	}
	lockRows, err := tx.Query(ctx, `
		SELECT id FROM purchase_data
		WHERE id IN (SELECT id FROM purchase_lines_v WHERE header_id = ?)
		ORDER BY id FOR UPDATE`, id)
	if err != nil {
		return nil, fmt.Errorf("locking invoice rows: %w", err)
	}
	lockRows.Close()
	if err := lockRows.Err(); err != nil {
		return nil, fmt.Errorf("locking invoice rows: %w", err)
	}

	var inv PaymentInvoice
	err = scanPaymentInvoice(
		tx.QueryRow(ctx, paymentCTE+" SELECT "+paymentCols+" FROM inv WHERE id = ?", id), &inv)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrPaymentInvoiceNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("loading invoice: %w", err)
	}
	if inv.Status != "Pending Approval" && inv.Status != "Partially Approved" {
		return nil, ErrAlreadyApproved
	}
	if !inv.CanApprove || inv.Outstanding == nil {
		return nil, ErrCannotApprove
	}

	// Lines not yet covered by any approval batch.
	pRows, err := tx.Query(ctx, `
		SELECT l.id FROM purchase_lines_v l
		WHERE l.header_id = ?
		  AND NOT EXISTS (SELECT 1 FROM payment_approval_lines pal WHERE pal.purchase_id = l.id)
		ORDER BY l.id`, id)
	if err != nil {
		return nil, fmt.Errorf("loading pending lines: %w", err)
	}
	pending := []int{}
	for pRows.Next() {
		var lid int
		if err := pRows.Scan(&lid); err != nil {
			pRows.Close()
			return nil, fmt.Errorf("scanning pending line: %w", err)
		}
		pending = append(pending, lid)
	}
	pRows.Close()
	if err := pRows.Err(); err != nil {
		return nil, fmt.Errorf("loading pending lines: %w", err)
	}

	got := map[int]bool{}
	for _, v := range verifiedIDs {
		got[v] = true
	}
	if len(got) != len(pending) {
		return nil, ErrNotAllVerified
	}
	for _, lid := range pending {
		if !got[lid] {
			return nil, ErrNotAllVerified
		}
	}

	// Record what was known about quantities at this moment.
	snap := []qtySnap{}
	if orders, err := loadOrderContext(ctx, tx, id); err == nil {
		for _, o := range orders {
			for _, it := range o.Items {
				snap = append(snap, qtySnap{o.OrderNo, it.Item, it.SoldQty, it.BoughtQty, it.BoughtOnInvoice})
			}
		}
	} else {
		return nil, err
	}
	snapJSON, err := json.Marshal(snap)
	if err != nil {
		return nil, fmt.Errorf("encoding qty snapshot: %w", err)
	}

	res, err := tx.Exec(ctx, `
		INSERT INTO payment_approvals
			(invoice_id, supplier_name, invoice_key, approved_amount, approved_by, approval_comment,
			 due_date, qty_snapshot, invoiced_excl, lines_excl)
		VALUES (?, ?, ?, ?, ?, ?, CAST(? AS DATE), ?, ?, ?)`,
		id, inv.SupplierName, inv.InvoiceNo, round2(*inv.Outstanding), actor, comment, dueDate,
		string(snapJSON), inv.TotalExclGST, round2(inv.BaseCost+inv.OtherCharges))
	if err != nil {
		return nil, fmt.Errorf("inserting approval: %w", err)
	}
	approvalID := res.LastInsertID() // replaces RETURNING id

	if len(pending) > 0 {
		// unnest($2::int[]) -> one (?, ?) row per line
		vals := make([]string, 0, len(pending))
		lineArgs := make([]any, 0, 2*len(pending))
		for _, lid := range pending {
			vals = append(vals, "(?, ?)")
			lineArgs = append(lineArgs, approvalID, lid)
		}
		if _, err = tx.Exec(ctx, `
			INSERT INTO payment_approval_lines (approval_id, purchase_id)
			VALUES `+strings.Join(vals, ", "), lineArgs...); err != nil {
			return nil, fmt.Errorf("inserting approval lines: %w", err)
		}
	}
	if _, err = tx.Exec(ctx, `
		INSERT INTO payment_approval_events (approval_id, action, actor, comment)
		VALUES (?, 'approved', ?, ?)`, approvalID, actor, comment); err != nil {
		return nil, fmt.Errorf("inserting approval event: %w", err)
	}

	if err := tx.Commit(ctx); err != nil {
		return nil, fmt.Errorf("committing approval: %w", err)
	}
	return GetPaymentInvoiceDetail(ctx, pool, id)
}

// ---------- mark paid ----------

// MarkPaymentPaid pays every approved batch that is still unpaid.
func MarkPaymentPaid(ctx context.Context, pool *Pool, id int, actor string, comment *string) (*PaymentInvoiceDetail, error) {
	tx, err := pool.Begin(ctx)
	if err != nil {
		return nil, fmt.Errorf("beginning transaction: %w", err)
	}
	defer tx.Rollback(ctx)

	lock, err := tx.Query(ctx, `SELECT id FROM payment_approvals WHERE invoice_id = ? ORDER BY id FOR UPDATE`, id)
	if err != nil {
		return nil, fmt.Errorf("locking approvals: %w", err)
	}
	lock.Close()
	if err := lock.Err(); err != nil {
		return nil, fmt.Errorf("locking approvals: %w", err)
	}

	var inv PaymentInvoice
	err = scanPaymentInvoice(
		tx.QueryRow(ctx, paymentCTE+" SELECT "+paymentCols+" FROM inv WHERE id = ?", id), &inv)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrPaymentInvoiceNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("loading invoice: %w", err)
	}

	switch inv.Status {
	case "Paid":
		return nil, ErrAlreadyPaid
	case "Changed After Approval":
		return nil, ErrApprovalStale
	case "Pending Approval":
		return nil, ErrNotApproved
	}

	// MySQL has no UPDATE ... RETURNING inside a CTE, so: find the unpaid batches
	// (already locked above), update them, then write one event per batch.
	unpaidRows, err := tx.Query(ctx,
		`SELECT id FROM payment_approvals WHERE invoice_id = ? AND paid_at IS NULL ORDER BY id`, id)
	if err != nil {
		return nil, fmt.Errorf("finding unpaid approvals: %w", err)
	}
	unpaid := []any{}
	for unpaidRows.Next() {
		var aid int64
		if err := unpaidRows.Scan(&aid); err != nil {
			unpaidRows.Close()
			return nil, fmt.Errorf("scanning unpaid approval: %w", err)
		}
		unpaid = append(unpaid, aid)
	}
	unpaidRows.Close()
	if err := unpaidRows.Err(); err != nil {
		return nil, fmt.Errorf("finding unpaid approvals: %w", err)
	}
	if len(unpaid) == 0 {
		return nil, ErrNothingToPay
	}

	in := placeholders(len(unpaid))
	updArgs := append([]any{actor, comment}, unpaid...)
	if _, err := tx.Exec(ctx, `
		UPDATE payment_approvals
		SET paid_amount = approved_amount, paid_by = ?, paid_at = NOW(), payment_comment = ?
		WHERE id IN (`+in+`)`, updArgs...); err != nil {
		return nil, fmt.Errorf("marking paid: %w", err)
	}
	evArgs := append([]any{actor, comment}, unpaid...)
	if _, err := tx.Exec(ctx, `
		INSERT INTO payment_approval_events (approval_id, action, actor, comment)
		SELECT id, 'marked_paid', ?, ? FROM payment_approvals
		WHERE id IN (`+in+`)`, evArgs...); err != nil {
		return nil, fmt.Errorf("recording payment events: %w", err)
	}

	if err := tx.Commit(ctx); err != nil {
		return nil, fmt.Errorf("committing payment: %w", err)
	}
	return GetPaymentInvoiceDetail(ctx, pool, id)
}
