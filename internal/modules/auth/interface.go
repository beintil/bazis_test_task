package auth

import (
	"bazis_test_task/internal/domain"
	"bazis_test_task/internal/runner"
	"bazis_test_task/internal/shared/database/mysql"
	srverr "bazis_test_task/internal/shared/server_error"
	"context"
	"net/http"
)

type Handler interface {
	handleRegister(w http.ResponseWriter, r *http.Request)
	handleLogin(w http.ResponseWriter, r *http.Request)

	runner.Runner
}

type Service interface {
	Register(ctx context.Context, in domain.RegisterInput) (*domain.AuthTokens, srverr.ServerError)
	Login(ctx context.Context, in domain.LoginInput) (*domain.AuthTokens, srverr.ServerError)
}

type repository interface {
	createUser(ctx context.Context, q mysql.Querier, email, passwordHash, name string) (int64, error)
	getUserByEmail(ctx context.Context, q mysql.Querier, email string) (*domain.User, error)
	emailExists(ctx context.Context, q mysql.Querier, email string) (bool, error)
}
