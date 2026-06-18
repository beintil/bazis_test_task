package auth

import (
	"bazis_test_task/internal/config"
	"bazis_test_task/internal/domain"
	"bazis_test_task/internal/shared/database/mysql"
	"bazis_test_task/pkg/logger"
	"bazis_test_task/pkg/password"
	"context"
	"testing"
)

type mockRepo struct {
	exists      bool
	createdID   int64
	createErr   error
	userByEmail *domain.User
}

func (m *mockRepo) createUser(_ context.Context, _ mysql.Querier, _, _, _ string) (int64, error) {
	return m.createdID, m.createErr
}
func (m *mockRepo) getUserByEmail(_ context.Context, _ mysql.Querier, _ string) (*domain.User, error) {
	return m.userByEmail, nil
}
func (m *mockRepo) emailExists(_ context.Context, _ mysql.Querier, _ string) (bool, error) {
	return m.exists, nil
}

func newSvc(t *testing.T, r repository) Service {
	t.Helper()
	log, err := logger.NewLogger()
	if err != nil {
		t.Fatal(err)
	}
	return NewService(r, nil, config.NewTestConfig("secret", 3600), log)
}

func TestRegister_Success(t *testing.T) {
	svc := newSvc(t, &mockRepo{exists: false, createdID: 42})

	tokens, err := svc.Register(context.Background(), domain.RegisterInput{
		Email:    "User@Example.com",
		Password: "Password1!",
		Name:     "John",
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err.Error())
	}
	if tokens.AccessToken == "" {
		t.Fatal("expected access token")
	}
	if tokens.User.ID != 42 {
		t.Fatalf("expected user id 42, got %d", tokens.User.ID)
	}
}

func TestRegister_DuplicateEmail(t *testing.T) {
	svc := newSvc(t, &mockRepo{exists: true})

	_, err := svc.Register(context.Background(), domain.RegisterInput{
		Email:    "dup@example.com",
		Password: "Password1!",
		Name:     "John",
	})
	if err == nil {
		t.Fatal("expected conflict error")
	}
}

func TestRegister_WeakPassword(t *testing.T) {
	svc := newSvc(t, &mockRepo{})
	_, err := svc.Register(context.Background(), domain.RegisterInput{
		Email:    "a@b.com",
		Password: "short",
		Name:     "John",
	})
	if err == nil {
		t.Fatal("expected validation error for weak password")
	}
}

func TestLogin_Success(t *testing.T) {
	hash, _ := password.HashPassword("Password1!")
	svc := newSvc(t, &mockRepo{userByEmail: &domain.User{ID: 7, Email: "a@b.com", PasswordHash: hash}})

	tokens, err := svc.Login(context.Background(), domain.LoginInput{Email: "a@b.com", Password: "Password1!"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err.Error())
	}
	if tokens.User.ID != 7 {
		t.Fatalf("expected user 7, got %d", tokens.User.ID)
	}
}

func TestLogin_WrongPassword(t *testing.T) {
	hash, _ := password.HashPassword("Password1!")
	svc := newSvc(t, &mockRepo{userByEmail: &domain.User{ID: 7, Email: "a@b.com", PasswordHash: hash}})

	_, err := svc.Login(context.Background(), domain.LoginInput{Email: "a@b.com", Password: "WrongPass1!"})
	if err == nil {
		t.Fatal("expected unauthorized error")
	}
}
