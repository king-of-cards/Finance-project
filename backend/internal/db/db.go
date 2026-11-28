package db

import (
	"context"
	"database/sql"
	"fmt"
	"net"
	"time"

	"github.com/go-sql-driver/mysql"

	"github.com/king-of-cards/finance-project/internal/config"
)

// Pool wraps *sql.DB so the rest of the code keeps the same call shape it had
// with pgxpool: pool.Query(ctx, ...), pool.QueryRow(ctx, ...), pool.Exec(ctx, ...),
// pool.Begin(ctx). All SQL in this package is MySQL syntax with ? placeholders.
type Pool struct {
	DB *sql.DB
}

// Result is what Exec returns. RowsAffected counts MATCHED rows because the DSN
// sets clientFoundRows=true (so an UPDATE that changes nothing is not "not found").
type Result struct {
	rows   int64
	lastID int64
}

func (r Result) RowsAffected() int64 { return r.rows }

// LastInsertID replaces Postgres "RETURNING id" for AUTO_INCREMENT columns.
func (r Result) LastInsertID() int64 { return r.lastID }

func toResult(res sql.Result) Result {
	n, _ := res.RowsAffected()
	id, _ := res.LastInsertId()
	return Result{rows: n, lastID: id}
}

func (p *Pool) Query(ctx context.Context, query string, args ...any) (*sql.Rows, error) {
	return p.DB.QueryContext(ctx, query, args...)
}

func (p *Pool) QueryRow(ctx context.Context, query string, args ...any) *sql.Row {
	return p.DB.QueryRowContext(ctx, query, args...)
}

func (p *Pool) Exec(ctx context.Context, query string, args ...any) (Result, error) {
	res, err := p.DB.ExecContext(ctx, query, args...)
	if err != nil {
		return Result{}, err
	}
	return toResult(res), nil
}

func (p *Pool) Begin(ctx context.Context) (*Tx, error) {
	tx, err := p.DB.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	return &Tx{tx: tx}, nil
}

func (p *Pool) Ping(ctx context.Context) error { return p.DB.PingContext(ctx) }

func (p *Pool) Close() { _ = p.DB.Close() }

// Tx mirrors Pool inside a transaction.
type Tx struct {
	tx *sql.Tx
}

func (t *Tx) Query(ctx context.Context, query string, args ...any) (*sql.Rows, error) {
	return t.tx.QueryContext(ctx, query, args...)
}

func (t *Tx) QueryRow(ctx context.Context, query string, args ...any) *sql.Row {
	return t.tx.QueryRowContext(ctx, query, args...)
}

func (t *Tx) Exec(ctx context.Context, query string, args ...any) (Result, error) {
	res, err := t.tx.ExecContext(ctx, query, args...)
	if err != nil {
		return Result{}, err
	}
	return toResult(res), nil
}

func (t *Tx) Prepare(ctx context.Context, query string) (*sql.Stmt, error) {
	return t.tx.PrepareContext(ctx, query)
}

func (t *Tx) Commit(ctx context.Context) error { return t.tx.Commit() }

// Rollback is safe to defer: after Commit it is a no-op.
func (t *Tx) Rollback(ctx context.Context) error {
	err := t.tx.Rollback()
	if err == sql.ErrTxDone {
		return nil
	}
	return err
}

// MySQLDSN builds the go-sql-driver/mysql connection string.
func MySQLDSN(cfg *config.Config) string {
	c := mysql.NewConfig()
	c.User = cfg.MySQLUser
	c.Passwd = cfg.MySQLPassword
	c.Net = "tcp"
	c.Addr = net.JoinHostPort(cfg.MySQLHost, cfg.MySQLPort)
	c.DBName = cfg.MySQLDB
	c.ParseTime = true         // DATE/DATETIME -> time.Time (like pgx did)
	c.Loc = time.UTC           // dates come back as UTC midnight, same as before
	c.ClientFoundRows = true   // RowsAffected = matched rows, needed for "not found" checks
	c.TLSConfig = cfg.MySQLTLS // "preferred" works with RDS without a CA bundle
	c.Timeout = 10 * time.Second
	c.ReadTimeout = 60 * time.Second
	c.WriteTimeout = 60 * time.Second
	c.Params = map[string]string{
		"charset":   "utf8mb4",
		"time_zone": "'+00:00'", // CURRENT_DATE / NOW() in UTC, as on the Postgres RDS
	}
	return c.FormatDSN()
}

func NewPool(ctx context.Context, cfg *config.Config) (*Pool, error) {
	sqlDB, err := sql.Open("mysql", MySQLDSN(cfg))
	if err != nil {
		return nil, fmt.Errorf("opening mysql: %w", err)
	}

	// Same limits the pgx pool used
	sqlDB.SetMaxOpenConns(5)
	sqlDB.SetMaxIdleConns(2)
	sqlDB.SetConnMaxLifetime(time.Hour)
	sqlDB.SetConnMaxIdleTime(30 * time.Minute)

	pool := &Pool{DB: sqlDB}

	pingCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	if err := pool.Ping(pingCtx); err != nil {
		pool.Close()
		return nil, fmt.Errorf("pinging database: %w", err)
	}

	return pool, nil
}
