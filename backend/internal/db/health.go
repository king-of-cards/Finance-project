package db

import (
	"context"
	"fmt"
)

type SmokeTestResult struct {
	ServerVersion string
	SalesRows     int
	PurchaseRows  int
}

// SmokeTest checks the MySQL connection and that the two main tables are there.
func SmokeTest(ctx context.Context, pool *Pool) (*SmokeTestResult, error) {
	res := &SmokeTestResult{}

	if err := pool.QueryRow(ctx, "SELECT VERSION()").Scan(&res.ServerVersion); err != nil {
		return nil, fmt.Errorf("SELECT VERSION() failed: %w", err)
	}
	if err := pool.QueryRow(ctx, "SELECT COUNT(*) FROM sales_data").Scan(&res.SalesRows); err != nil {
		return nil, fmt.Errorf("COUNT(*) FROM sales_data failed: %w", err)
	}
	if err := pool.QueryRow(ctx, "SELECT COUNT(*) FROM purchase_data").Scan(&res.PurchaseRows); err != nil {
		return nil, fmt.Errorf("COUNT(*) FROM purchase_data failed: %w", err)
	}
	return res, nil
}
