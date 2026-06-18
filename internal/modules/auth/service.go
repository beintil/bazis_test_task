package auth

import (
	"bazis_test_task/internal/config"
	"bazis_test_task/internal/domain"
	"bazis_test_task/internal/shared/database/mysql"
	srverr "bazis_test_task/internal/shared/server_error"
	"bazis_test_task/pkg/jwt"
	"bazis_test_task/pkg/logger"
	"bazis_test_task/pkg/password"
	"bazis_test_task/pkg/validator"
	"context"
	"database/sql"
	"errors"
)

type service struct {
	repo repository
	db   *sql.DB
	cfg  config.Config
	log  logger.Logger
}

func NewService(repo repository, db *sql.DB, cfg config.Config, log logger.Logger) Service {
	return &service{repo: repo, db: db, cfg: cfg, log: log}
}

func (s *service) Register(ctx context.Context, in domain.RegisterInput) (*domain.AuthTokens, srverr.ServerError) {
	email, err := validator.ValidateEmail(in.Email)
	if err != nil {
		return nil, srverr.NewServerError(srverr.ErrBadRequest, "auth.Register/email").SetDetails("invalid email")
	}
	if err := validator.ValidatePassword(in.Password); err != nil {
		return nil, srverr.NewServerError(srverr.ErrBadRequest, "auth.Register/password").SetDetails(err.Error())
	}
	if in.Name == "" {
		return nil, srverr.NewServerError(srverr.ErrBadRequest, "auth.Register/name").SetDetails("name is required")
	}

	exists, err := s.repo.emailExists(ctx, s.db, email)
	if err != nil {
		return nil, srverr.NewServerError(srverr.ErrInternalServerError, "auth.Register/EmailExists").SetError(err.Error())
	}
	if exists {
		return nil, srverr.NewServerError(srverr.ErrConflict, "auth.Register/exists").SetDetails("user already exists")
	}

	hash, err := password.HashPassword(in.Password)
	if err != nil {
		return nil, srverr.NewServerError(srverr.ErrInternalServerError, "auth.Register/hash").SetError(err.Error())
	}

	id, err := s.repo.createUser(ctx, s.db, email, hash, in.Name)
	if err != nil {
		return nil, srverr.NewServerError(srverr.ErrInternalServerError, "auth.Register/CreateUser").SetError(err.Error())
	}

	return s.issueTokens(domain.User{ID: id, Email: email, Name: in.Name})
}

func (s *service) Login(ctx context.Context, in domain.LoginInput) (*domain.AuthTokens, srverr.ServerError) {
	email, err := validator.ValidateEmail(in.Email)
	if err != nil {
		return nil, srverr.NewServerError(srverr.ErrUnauthorized, "auth.Login/email")
	}

	user, err := s.repo.getUserByEmail(ctx, s.db, email)
	if err != nil {
		if errors.Is(err, mysql.ErrNotFound) {
			return nil, srverr.NewServerError(srverr.ErrUnauthorized, "auth.Login/credentials").SetDetails("invalid credentials")
		}
		return nil, srverr.NewServerError(srverr.ErrInternalServerError, "auth.Login/getUserByEmail").SetError(err.Error())
	}
	if !password.ComparePassword(user.PasswordHash, in.Password) {
		return nil, srverr.NewServerError(srverr.ErrUnauthorized, "auth.Login/credentials").SetDetails("invalid credentials")
	}

	return s.issueTokens(*user)
}

func (s *service) issueTokens(user domain.User) (*domain.AuthTokens, srverr.ServerError) {
	ttl := s.cfg.Auth.AccessTokenTTL()
	token, err := jwt.BuildAccessToken(user.ID, []byte(s.cfg.Auth.JWTSecret), ttl)
	if err != nil {
		return nil, srverr.NewServerError(srverr.ErrInternalServerError, "auth.issueTokens").SetError(err.Error())
	}
	return &domain.AuthTokens{
		AccessToken: token,
		TokenType:   "Bearer",
		ExpiresIn:   int(ttl.Seconds()),
		User:        user,
	}, nil
}
