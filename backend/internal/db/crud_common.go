package db

import (
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5/pgconn"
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

// isFKViolation reports whether err is a Postgres foreign-key violation (23503).
func isFKViolation(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "23503"
}