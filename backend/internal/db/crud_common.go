package db

import (
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/go-sql-driver/mysql"
)

var (
	ErrNotFound         = errors.New("record not found")
	ErrInvalidReference = errors.New("referenced record does not exist")
	ErrInUse            = errors.New("record is referenced by other records")
)

// DateLayout is the accepted format for all date fields in the API.
const DateLayout = "2006-01-02"

// ParseDate converts an optional "YYYY-MM-DD" string into *time.Time.
// nil or "" -> nil (stored as NULL).
func ParseDate(s *string) (*time.Time, error) {
	if s == nil || *s == "" {
		return nil, nil
	}
	t, err := time.Parse(DateLayout, *s)
	if err != nil {
		return nil, fmt.Errorf("invalid date %q, expected YYYY-MM-DD", *s)
	}
	return &t, nil
}

// MySQL error numbers used in this package (Postgres SQLSTATE in brackets).
const (
	mysqlErrDupEntry        = 1062 // duplicate key            (23505)
	mysqlErrBadNull         = 1048 // column cannot be null    (23502)
	mysqlErrNoDefault       = 1364 // NOT NULL column omitted  (23502)
	mysqlErrDataTooLong     = 1406 // text too long            (22001)
	mysqlErrOutOfRange      = 1264 // number out of range      (22003)
	mysqlErrRowIsReferenced = 1451 // delete/update parent row (23503)
	mysqlErrNoReferencedRow = 1452 // insert child, no parent  (23503)
)

func mysqlErrNo(err error) uint16 {
	var me *mysql.MySQLError
	if errors.As(err, &me) {
		return me.Number
	}
	return 0
}

// isFKViolation reports whether err is a MySQL foreign-key violation.
func isFKViolation(err error) bool {
	n := mysqlErrNo(err)
	return n == mysqlErrRowIsReferenced || n == mysqlErrNoReferencedRow
}

func isDuplicate(err error) bool { return mysqlErrNo(err) == mysqlErrDupEntry }

// placeholders returns "?, ?, ?" (n times) for an IN (...) list.
// Postgres used "= ANY($1)" with one array argument instead.
func placeholders(n int) string {
	if n <= 0 {
		return "NULL" // IN (NULL) matches nothing, like ANY of an empty array
	}
	return strings.TrimSuffix(strings.Repeat("?, ", n), ", ")
}
