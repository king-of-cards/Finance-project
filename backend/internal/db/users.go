package db

import (
	"context"
	"database/sql"
	"fmt"
	"time"
)

type FinanceUser struct {
	UserID    string    `json:"user_id"`
	Name      string    `json:"name"`
	Role      string    `json:"role"`
	Email     *string   `json:"email"`
	CreatedAt time.Time `json:"created_at"`
}

func GetAllUsers(ctx context.Context, pool *Pool) ([]FinanceUser, error) {
	rows, err := pool.Query(ctx, `
		SELECT user_id, name, role, email, created_at
		FROM finance_users
		ORDER BY name
	`)

	if err != nil {
		return nil, fmt.Errorf("quering finance_users: %w", err)
	}
	defer rows.Close()

	var users []FinanceUser
	for rows.Next() {
		var u FinanceUser
		if err := rows.Scan(&u.UserID, &u.Name, &u.Role, &u.Email, &u.CreatedAt); err != nil {
			return nil, fmt.Errorf("scanning finance_user row: %w", err)
		}
		users = append(users, u)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterating finance_user rows:%w", err)
	}
	return users, nil
}

func GetUsersByRole(ctx context.Context, pool *Pool, role string) ([]FinanceUser, error) {
	var rows *sql.Rows
	var err error

	if role == "" {
		rows, err = pool.Query(ctx, `SELECT user_id, name, role, email, created_at FROM finance_users ORDER BY name `)

	} else {
		rows, err = pool.Query(ctx, `SELECT user_id, name, role, email,created_at FROM finance_users WHERE role = ? ORDER BY name`, role)
	}
	if err != nil {
		return nil, fmt.Errorf("querying finance_users:%w", err)
	}
	defer rows.Close()

	var users []FinanceUser
	for rows.Next() {
		var u FinanceUser
		if err := rows.Scan(&u.UserID, &u.Name, &u.Role, &u.Email, &u.CreatedAt); err != nil {
			return nil, fmt.Errorf("scanning finance_user row: %w", err)
		}
		users = append(users, u)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterating finance_user rows: %w", err)
	}
	return users, nil

}
