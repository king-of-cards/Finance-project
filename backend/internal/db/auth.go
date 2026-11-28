package db

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
)

type UserCredentials struct {
	UserID       string
	Name         string
	Role         string
	PasswordHash string
}

var ErrUserNotFound = errors.New("user not found ")

func GetUserByID(ctx context.Context, pool *Pool, userID string) (*UserCredentials, error) {
	var u UserCredentials
	err := pool.QueryRow(ctx, `
		SELECT user_id, name, role, password_hash
		FROM finance_users
		WHERE user_id = ?
	`, userID).Scan(&u.UserID, &u.Name, &u.Role, &u.PasswordHash)

	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrUserNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("querying user: %w", err)
	}

	return &u, nil

}
