-- =====================================================================
-- OUTSIDE SUPPLIER 26-27 (sheet: Aakarshak Cards)  ->  PostgreSQL
-- Blue columns in the sheet  = sales_data
-- Orange columns in the sheet = purchase_data
-- Every sheet (tab) = one supplier -> supplier_name column
-- Run:  psql "$DATABASE_URL" -f aakarshak_sales_purchase.sql
-- =====================================================================

DROP TABLE IF EXISTS purchase_data;
DROP TABLE IF EXISTS sales_data;

-- ---------------------------------------------------------------------
-- SALES DATA (blue side): what we sold to the dealer
-- ---------------------------------------------------------------------
CREATE TABLE sales_data (
    id             INTEGER PRIMARY KEY,
    supplier_name  TEXT           NOT NULL,      -- sheet/tab name
    region         TEXT,                         -- block label in sheet (e.g. HYDERABAD, vizag)
    branch         TEXT,
    order_no       TEXT,                         -- TEXT: some cells hold '263946 & 264760'
    order_date     DATE,
    invoice_no     TEXT,
    invoice_date   DATE,
    dealer_name    TEXT,
    city           TEXT,
    item_code      TEXT,
    qty            INTEGER,
    selling_price  NUMERIC(14,4),                -- per unit
    total_amt      NUMERIC(14,2),
    discount       NUMERIC(6,4),                 -- fraction: 0.10 = 10%
    remarks        TEXT,                         -- odd cell values kept here
    source_sheet   TEXT           NOT NULL,      -- traceability back to the Excel file
    source_row     INTEGER        NOT NULL
);

-- ---------------------------------------------------------------------
-- PURCHASE DATA (orange side): what we bought from the supplier
-- ---------------------------------------------------------------------
CREATE TABLE purchase_data (
    id               INTEGER PRIMARY KEY,
    sales_id         INTEGER REFERENCES sales_data(id),   -- the sale this purchase serves
    supplier_name    TEXT           NOT NULL,
    region           TEXT,
    invoice_no       TEXT,                       -- supplier's invoice number
    invoice_date     DATE,
    vendor_code      TEXT,
    qty              INTEGER,
    cost_price       NUMERIC(14,4),              -- per unit
    total_cost       NUMERIC(14,2),
    other_charges    NUMERIC(14,2),              -- invoice-level (kept on first line only)
    total_excl_gst   NUMERIC(14,2),              -- invoice-level (kept on first line only)
    total_incl_gst   NUMERIC(14,2),              -- invoice-level (kept on first line only)
    transporter_name TEXT,
    total_amount     NUMERIC(14,2),
    remarks          TEXT,
    source_sheet     TEXT           NOT NULL,
    source_row       INTEGER        NOT NULL
);

CREATE INDEX idx_sales_supplier      ON sales_data(supplier_name);
CREATE INDEX idx_sales_order_no      ON sales_data(order_no);
CREATE INDEX idx_sales_order_date    ON sales_data(order_date);
CREATE INDEX idx_purchase_supplier   ON purchase_data(supplier_name);
CREATE INDEX idx_purchase_sales_id   ON purchase_data(sales_id);
CREATE INDEX idx_purchase_inv_date   ON purchase_data(invoice_date);

BEGIN;

-- 13 sales rows
INSERT INTO sales_data (id, supplier_name, region, branch, order_no, order_date, invoice_no, invoice_date, dealer_name, city, item_code, qty, selling_price, total_amt, discount, remarks, source_sheet, source_row) VALUES
  (1, 'Aakarshak Cards', NULL, 'Ch', '264899', '2026-04-05', NULL, NULL, 'Padmini vinay', 'BENGALURU', 'KAK01680', 100, 153.31, 15330.51, 0.1, NULL, 'Aakarshak Cards', 2),
  (2, 'Aakarshak Cards', NULL, 'HSR', '264925', '2026-04-05', NULL, NULL, 'THE ASSOCIATED MARKETING AGENCIES', 'NAGAPATTINAM', 'KAK01430', 600, 55.93, 33559.32, 0.35, NULL, 'Aakarshak Cards', 3),
  (3, 'Aakarshak Cards', NULL, 'HSR', '264925', '2026-04-05', NULL, NULL, 'THE ASSOCIATED MARKETING AGENCIES', 'NAGAPATTINAM', 'KAK01640', 1500, 111.02, 166525.42, 0.35, NULL, 'Aakarshak Cards', 4),
  (4, 'Aakarshak Cards', NULL, 'Wh', '265589', '2026-04-10', NULL, NULL, 'Jevetha Vijayadasan', 'BENGALURU', 'KAK01700', 100, 105.25, 10525.42, 0.1, NULL, 'Aakarshak Cards', 5),
  (5, 'Aakarshak Cards', NULL, 'JN', '268778', '2026-04-27', 'KABRJN/1067', '2026-05-11', 'BADARI RAMESH', 'BENGALURU', 'KAK01740', 350, 81.99, 28697.03, 0.25, NULL, 'Aakarshak Cards', 6),
  (6, 'Aakarshak Cards', NULL, 'JN', '270300', '2026-05-12', 'KABRJN/1093', '2026-05-27', 'ARAVINDA', 'BENGALURU', 'KAK01190', 100, 43.25, 4324.58, 0.19, NULL, 'Aakarshak Cards', 7),
  (7, 'Aakarshak Cards', NULL, 'CH', '272621', '2026-06-08', 'KABRCH/3698', '2026-07-04', 'Vikram shankar', 'BENGALURU', 'KAK01350', 300, 53.39, 16016.95, 0.4, NULL, 'Aakarshak Cards', 8),
  (8, 'Aakarshak Cards', NULL, 'HSR', '273643', '2026-06-21', 'KABRHR/922', '2026-07-06', 'Madhu', 'HASSAN', 'KAK01160', 500, 32.03, 16016.95, 0.4, NULL, 'Aakarshak Cards', 9),
  (9, 'Aakarshak Cards', NULL, 'CH', '275396', '2026-07-10', 'KABRCH/3750', '2026-07-17', 'NANI KRISHNA EMPORIUM', 'EAST GODAVARI', 'KAK01190', 100, 46.61, 4661, 0.13, NULL, 'Aakarshak Cards', 10),
  (10, 'Aakarshak Cards', NULL, 'CH', '275530', '2026-07-11', 'KABRCH/3845', '2026-08-03', 'Ayesha', 'BENGALURU', 'KAK01120', 500, 35.59, 17796.61, 0.33, NULL, 'Aakarshak Cards', 11),
  (11, 'Aakarshak Cards', NULL, 'CH', '275396', '2026-07-10', 'KABRCH/3750', '2026-07-17', 'NANI KRISHNA EMPORIUM', 'EAST GODAVARI', 'KAK01190', 50, 46.61, 2330.5, 0.13, NULL, 'Aakarshak Cards', 12),
  (12, 'Aakarshak Cards', NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, 'SAMPLES', 0, 0, 0, NULL, 'Sample entry: sheet has a merged "Samples" label instead of order details', 'Aakarshak Cards', 13),
  (13, 'Aakarshak Cards', NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, 'SAMPLES', 0, 0, 0, NULL, 'Sample entry: sheet has a merged "Samples" label instead of order details', 'Aakarshak Cards', 14);

-- 13 purchase rows
INSERT INTO purchase_data (id, sales_id, supplier_name, region, invoice_no, invoice_date, vendor_code, qty, cost_price, total_cost, other_charges, total_excl_gst, total_incl_gst, transporter_name, total_amount, remarks, source_sheet, source_row) VALUES
  (1, 1, 'Aakarshak Cards', NULL, 'AC/2026-27/45', '2026-04-07', NULL, 100, 75, 7500, NULL, 7500, 8850, NULL, NULL, NULL, 'Aakarshak Cards', 2),
  (2, 2, 'Aakarshak Cards', NULL, 'AC/2026-27/65', '2026-04-11', NULL, 600, 34.83, 20900, NULL, 20900, 24662, NULL, NULL, NULL, 'Aakarshak Cards', 3),
  (3, 3, 'Aakarshak Cards', NULL, 'AC/2026-27/76', '2026-04-15', NULL, 1500, 67.93, 101900, NULL, 106500, 125670, NULL, NULL, NULL, 'Aakarshak Cards', 4),
  (4, 4, 'Aakarshak Cards', NULL, 'AC/2026-27/76', '2026-04-15', NULL, 100, 46, 4600, NULL, NULL, NULL, NULL, NULL, NULL, 'Aakarshak Cards', 5),
  (5, 5, 'Aakarshak Cards', NULL, 'AC/2026-27/112', '2026-05-01', '174', 350, 45.29, 15850, 0, 15850, 18703, NULL, NULL, NULL, 'Aakarshak Cards', 6),
  (6, 6, 'Aakarshak Cards', NULL, 'AC/2026-27/127', '2026-05-15', '119', 100, 29, 2900, 0, 2900, 3422, NULL, NULL, NULL, 'Aakarshak Cards', 7),
  (7, 7, 'Aakarshak Cards', NULL, 'AC/2026-27/188', '2026-06-11', '135', 300, 35, 10500, 0, 10500, 12390, NULL, NULL, NULL, 'Aakarshak Cards', 8),
  (8, 8, 'Aakarshak Cards', NULL, 'AC/2026-27/205', '2026-06-25', '116', 500, 22.6, 11300, 0, 11300, 13334, NULL, NULL, NULL, 'Aakarshak Cards', 9),
  (9, 9, 'Aakarshak Cards', NULL, 'AC/2026-27/234', '2026-07-11', '119', 100, 29, 2900, 0, 2900, 3422, NULL, NULL, NULL, 'Aakarshak Cards', 10),
  (10, 10, 'Aakarshak Cards', NULL, 'AC/2026-27/239', '2026-07-16', '112', 500, 22.6, 11300, 0, 11300, 13334, NULL, NULL, NULL, 'Aakarshak Cards', 11),
  (11, 11, 'Aakarshak Cards', NULL, 'AC/2026-27/242', '2026-07-18', '119', 50, 21, 1050, 0, 3150, 3717, NULL, NULL, NULL, 'Aakarshak Cards', 12),
  (12, 12, 'Aakarshak Cards', NULL, 'AC/2026-27/242', '2026-07-18', 'SAMPLE SET', 145, 14.48, 2100, 0, NULL, NULL, NULL, NULL, NULL, 'Aakarshak Cards', 13),
  (13, 13, 'Aakarshak Cards', NULL, 'AC/2026-27/270', '2026-08-01', 'SAMPLE SET', 580, 14.48, 8400, 0, 8400, 9912, NULL, NULL, NULL, 'Aakarshak Cards', 14);

COMMIT;