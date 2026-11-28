# Postgres -> MySQL migration notes

The backend now talks only to MySQL (`migrated_data` on RDS). Postgres (pgx) and BigQuery are removed.

## After copying these files into your backend folder
1. Delete: `internal/db/bigquery.go`, `cmd/test-bigquery/`, `internal/router/router.go.bak`,
   `koc-card-game-user-key.json` (BigQuery service-account key; also revoke it in Google Cloud).
2. Update `.env` to match `.env.example` (remove the `DB_*` and `BQ_*` / `GOOGLE_*` lines).
3. Run `go mod tidy`, then `.\run.ps1`.

## Check in MySQL before going live
- `id` of `sales_data`, `purchase_data`, `finance_order_comments`, `payment_approvals`
  must be AUTO_INCREMENT (`SHOW CREATE TABLE ...`).
- Payment approvals need `payment_approvals`, `payment_approval_lines`,
  `payment_approval_events` and the views `purchase_lines_v`, `payment_invoices_v`.
  They are not in `migrated_data` yet.

## How the code changed
- `internal/db/db.go`: `db.Pool` wraps `database/sql` + go-sql-driver/mysql and keeps the
  old `pool.Query/QueryRow/Exec/Begin(ctx, ...)` shape, so handlers only changed type.
- SQL: `$1` -> `?`, `ILIKE` -> `LOWER(x) LIKE LOWER(?)`, `NULLS LAST` -> `x IS NULL, x`,
  `::date` -> `CAST(? AS DATE)`, `::text` -> `CAST(x AS CHAR)`, `to_char/date_trunc` -> `DATE_FORMAT`,
  `FILTER (WHERE ...)` -> `SUM(CASE ...)`, `RETURNING id` -> `LastInsertID()`,
  `ON CONFLICT DO NOTHING` -> `ON DUPLICATE KEY UPDATE id = id`, `= ANY($1)` -> `IN (?, ?, ...)`.
- Server port now comes from `PORT` in `.env` (was hard-coded 8000).
