package auth

import (
	"bazis_test_task/internal/domain"
	"bazis_test_task/internal/shared/database/mysql"
	"context"
	"database/sql"
	"errors"
	"fmt"
)

type repo struct{}

func NewRepository() repository {
	return &repo{}
}

func (r *repo) createUser(ctx context.Context, q mysql.Querier, email, passwordHash, name string) (int64, error) {
	res, err := q.ExecContext(ctx,
		`INSERT INTO users (email, password_hash, name) VALUES (?, ?, ?)`,
		email, passwordHash, name,
	)
	if err != nil {
		return 0, fmt.Errorf("auth.CreateUser: %w", err)
	}
	id, err := res.LastInsertId()
	if err != nil {
		return 0, fmt.Errorf("auth.CreateUser/LastInsertId: %w", err)
	}
	return id, nil
}

func (r *repo) getUserByEmail(ctx context.Context, q mysql.Querier, email string) (*domain.User, error) {
	var u domain.User
	err := q.QueryRowContext(ctx,
		`SELECT id, email, password_hash, name, created_at, updated_at FROM users WHERE email = ?`,
		email,
	).Scan(&u.ID, &u.Email, &u.PasswordHash, &u.Name, &u.CreatedAt, &u.UpdatedAt)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, mysql.ErrNotFound
		}
		return nil, fmt.Errorf("auth.getUserByEmail: %w", err)
	}
	return &u, nil
}

func (r *repo) emailExists(ctx context.Context, q mysql.Querier, email string) (bool, error) {
	var exists int
	err := q.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM users WHERE email = ?)`, email).Scan(&exists)
	if err != nil {
		return false, fmt.Errorf("auth.EmailExists: %w", err)
	}
	return exists == 1, nil
}
