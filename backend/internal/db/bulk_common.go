package db

import (
	"context"
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"math"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/go-sql-driver/mysql"
	"github.com/xuri/excelize/v2"
)

const (
	MaxBulkRows  = 5000 // rows per upload
	maxRowErrors = 100  // errors listed in the response (the count is always exact)
)

type RowError struct {
	Row     int    `json:"row"` // row number in the file (header = 1). 0 = whole-file problem
	Message string `json:"message"`
}

type BulkResult struct {
	DryRun         bool       `json:"dry_run"`
	TotalRows      int        `json:"total_rows"`
	ValidRows      int        `json:"valid_rows"`
	Inserted       int        `json:"inserted"`
	IgnoredColumns []string   `json:"ignored_columns,omitempty"`
	ErrorCount     int        `json:"error_count"`
	Errors         []RowError `json:"errors,omitempty"`
}

func (r *BulkResult) addError(row int, format string, a ...any) {
	r.ErrorCount++
	if len(r.Errors) < maxRowErrors {
		r.Errors = append(r.Errors, RowError{Row: row, Message: fmt.Sprintf(format, a...)})
	}
}

/* ---------------- reading the file ---------------- */

// ReadTable returns every row of an .xlsx (first sheet) or .csv file as text.
func ReadTable(filename string, r io.Reader) ([][]string, error) {
	switch strings.ToLower(filepath.Ext(filename)) {
	case ".csv":
		cr := csv.NewReader(r)
		cr.FieldsPerRecord = -1 // rows may have different lengths
		cr.LazyQuotes = true
		rows, err := cr.ReadAll()
		if err != nil {
			return nil, fmt.Errorf("could not read the CSV file: %w", err)
		}
		return rows, nil

	case ".xlsx", ".xlsm":
		f, err := excelize.OpenReader(r)
		if err != nil {
			return nil, fmt.Errorf("could not read the Excel file: %w", err)
		}
		defer f.Close()
		sheets := f.GetSheetList()
		if len(sheets) == 0 {
			return nil, errors.New("the Excel file has no sheets")
		}
		// RawCellValue: numbers arrive as plain numbers and dates as Excel serials,
		// not as display text like "₹1,000.00" or "09-15-26".
		rows, err := f.GetRows(sheets[0], excelize.Options{RawCellValue: true})
		if err != nil {
			return nil, fmt.Errorf("could not read the first sheet: %w", err)
		}
		return rows, nil

	default:
		return nil, fmt.Errorf("unsupported file type %q: upload an .xlsx or .csv file", filepath.Ext(filename))
	}
}

func blankRow(cells []string) bool {
	for _, c := range cells {
		if strings.TrimSpace(c) != "" {
			return false
		}
	}
	return true
}

type dataRow struct {
	line  int // row number in the file (header = 1)
	cells []string
}

// splitTable treats the first non-empty row as the header and skips empty rows.
func splitTable(table [][]string) (header []string, data []dataRow) {
	start := -1
	for i, row := range table {
		if !blankRow(row) {
			start = i
			break
		}
	}
	if start == -1 {
		return nil, nil
	}
	for i := start + 1; i < len(table); i++ {
		if !blankRow(table[i]) {
			data = append(data, dataRow{line: i + 1, cells: table[i]})
		}
	}
	return table[start], data
}

/* ---------------- column headers ---------------- */

// "Order No.", "order_no" and "ORDER NO" all become "orderno".
func normHeader(s string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(s) {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			b.WriteRune(r)
		}
	}
	return b.String()
}

type headerMap struct {
	idx     map[string]int    // field -> column position
	label   map[string]string // field -> header text as the user wrote it
	ignored []string          // headers we did not recognise
}

func mapHeaders(header []string, aliases map[string]string) headerMap {
	h := headerMap{idx: map[string]int{}, label: map[string]string{}}
	for i, raw := range header {
		name := strings.TrimSpace(strings.TrimPrefix(raw, "\ufeff"))
		if name == "" {
			continue
		}
		field, ok := aliases[normHeader(name)]
		if !ok {
			h.ignored = append(h.ignored, name)
			continue
		}
		if _, dup := h.idx[field]; dup {
			h.ignored = append(h.ignored, name+" (duplicate column)")
			continue
		}
		h.idx[field] = i
		h.label[field] = name
	}
	return h
}

func (h headerMap) get(cells []string, field string) string {
	i, ok := h.idx[field]
	if !ok || i >= len(cells) {
		return ""
	}
	return strings.TrimSpace(cells[i])
}

func (h headerMap) name(field string) string {
	if l := h.label[field]; l != "" {
		return l
	}
	return field
}

/* ---------------- cell parsing ---------------- */

// rowParser reads the cells of one row and records every bad cell.
type rowParser struct {
	res    *BulkResult
	line   int
	failed bool
}

func (p *rowParser) fail(format string, a ...any) {
	p.failed = true
	p.res.addError(p.line, format, a...)
}

func (p *rowParser) text(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

var moneyCleaner = strings.NewReplacer(",", "", "₹", "", "Rs.", "", "Rs", "", "INR", "", " ", "")

func (p *rowParser) number(label, s string) (float64, bool) {
	v, err := strconv.ParseFloat(moneyCleaner.Replace(s), 64)
	if err != nil || math.IsNaN(v) || math.IsInf(v, 0) {
		p.fail("%s: %q is not a number", label, s)
		return 0, false
	}
	if v < 0 {
		p.fail("%s: must be 0 or more", label)
		return 0, false
	}
	return v, true
}

func (p *rowParser) float(label, s string) *float64 {
	if s == "" {
		return nil
	}
	v, ok := p.number(label, s)
	if !ok {
		return nil
	}
	return &v
}

func (p *rowParser) integer(label, s string) *int {
	if s == "" {
		return nil
	}
	v, ok := p.number(label, s)
	if !ok {
		return nil
	}
	if v != math.Trunc(v) {
		p.fail("%s: %q must be a whole number", label, s)
		return nil
	}
	n := int(v)
	return &n
}

// Day comes before month (Indian format). ISO dates are always accepted.
var dateLayouts = []string{
	"2006-1-2", "2/1/2006", "2-1-2006", "2.1.2006", "2006/1/2",
	"2-Jan-2006", "2 Jan 2006", "Jan 2, 2006", "2-Jan-06", "2/1/06",
	"2006-1-2 15:04:05", time.RFC3339,
}

// date returns "YYYY-MM-DD", the format the CRUD code already uses.
func (p *rowParser) date(label, s string) *string {
	if s == "" {
		return nil
	}
	var t time.Time
	ok := false
	for _, layout := range dateLayouts {
		if parsed, err := time.Parse(layout, s); err == nil {
			t, ok = parsed, true
			break
		}
	}
	if !ok {
		// A real Excel date cell arrives as a serial number such as 45914
		if serial, err := strconv.ParseFloat(s, 64); err == nil && serial > 20000 && serial < 80000 {
			if parsed, err := excelize.ExcelDateToTime(serial, false); err == nil {
				t, ok = parsed, true
			}
		}
	}
	if !ok {
		p.fail("%s: %q is not a date (use YYYY-MM-DD or DD/MM/YYYY)", label, s)
		return nil
	}
	if y := t.Year(); y < 1990 || y > 2100 {
		p.fail("%s: %q has an unlikely year", label, s)
		return nil
	}
	out := t.Format(DateLayout)
	return &out
}

/* ---------------- saving ---------------- */

// runBatch inserts every row in ONE transaction: all rows are saved or none are.
// A rejected row comes back as *RowError; anything else is a real error.
// MySQL has no pgx.Batch: the statement is prepared once inside the transaction
// and executed per row, which gives the same all-or-nothing result.
func runBatch(ctx context.Context, pool *Pool, query string, args [][]any, lines []int) (*RowError, error) {
	tx, err := pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)

	stmt, err := tx.Prepare(ctx, query)
	if err != nil {
		return nil, err
	}
	defer stmt.Close()

	for i, a := range args {
		if _, err := stmt.ExecContext(ctx, a...); err != nil {
			if re := dbRowError(lines[i], err); re != nil {
				return re, nil
			}
			return nil, err
		}
	}
	return nil, tx.Commit(ctx)
}

func dbRowError(line int, err error) *RowError {
	var me *mysql.MySQLError
	if !errors.As(err, &me) {
		return nil
	}
	switch me.Number {
	case mysqlErrDupEntry:
		return &RowError{Row: line, Message: "already exists: this file's row was uploaded before"}
	case mysqlErrBadNull, mysqlErrNoDefault:
		return &RowError{Row: line, Message: "a required value is missing (" + me.Message + ")"}
	case mysqlErrDataTooLong:
		return &RowError{Row: line, Message: "a text value is too long for its column"}
	case mysqlErrOutOfRange:
		return &RowError{Row: line, Message: "a number is too large for its column"}
	case mysqlErrNoReferencedRow:
		return &RowError{Row: line, Message: "the linked sales record does not exist"}
	}
	return &RowError{Row: line, Message: "the database rejected this row: " + me.Message}
}
