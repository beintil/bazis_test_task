package team

import (
	"bazis_test_task/internal/domain"
	"bazis_test_task/internal/shared/database/mysql"
	"bazis_test_task/pkg/logger"
	"context"
	"testing"
)

type fakeTx struct{}

func (fakeTx) WithTx(_ context.Context, fn func(q mysql.Querier) error) error { return fn(nil) }

type fakeEmail struct{ err error }

func (f fakeEmail) SendInvite(_ context.Context, _ string, _ string) error { return f.err }

type mockRepo struct {
	roles      map[int64]domain.Role // userID - role in team
	userByMail *domain.User
	addedRole  domain.Role
	addCalled  bool
}

func (m *mockRepo) createTeam(_ context.Context, _ mysql.Querier, _ string, _ int64) (int64, error) {
	return 1, nil
}
func (m *mockRepo) addMember(_ context.Context, _ mysql.Querier, _, _ int64, role domain.Role) error {
	m.addCalled = true
	m.addedRole = role
	return nil
}
func (m *mockRepo) listTeamsForUser(_ context.Context, _ mysql.Querier, _ int64) ([]*domain.Team, error) {
	return nil, nil
}
func (m *mockRepo) getMemberRole(_ context.Context, _ mysql.Querier, _, userID int64) (domain.Role, bool, error) {
	role, ok := m.roles[userID]
	return role, ok, nil
}
func (m *mockRepo) getUserByEmail(_ context.Context, _ mysql.Querier, _ string) (*domain.User, error) {
	if m.userByMail == nil {
		return nil, mysql.ErrNotFound
	}
	return m.userByMail, nil
}
func (m *mockRepo) teamExists(_ context.Context, _ mysql.Querier, _ int64) (bool, error) {
	return true, nil
}
func (m *mockRepo) teamStats(_ context.Context, _ mysql.Querier, _ int64) ([]*domain.TeamStats, error) {
	return nil, nil
}
func (m *mockRepo) topCreators(_ context.Context, _ mysql.Querier, _ int64) ([]*domain.TopCreator, error) {
	return nil, nil
}

func newSvc(t *testing.T, r repository, e fakeEmail) Service {
	t.Helper()
	log, _ := logger.NewLogger()
	return NewService(r, nil, fakeTx{}, e, log)
}

func TestCreate_AddsOwner(t *testing.T) {
	m := &mockRepo{}
	svc := newSvc(t, m, fakeEmail{})

	team, err := svc.Create(context.Background(), domain.CreateTeamInput{Name: "Team A", CreatedBy: 10})
	if err != nil {
		t.Fatalf("unexpected error: %v", err.Error())
	}
	if team.Role != domain.RoleOwner {
		t.Fatalf("creator must be owner, got %s", team.Role)
	}
	if !m.addCalled || m.addedRole != domain.RoleOwner {
		t.Fatal("expected owner membership to be created")
	}
}

func TestInvite_ByMemberForbidden(t *testing.T) {
	m := &mockRepo{
		roles:      map[int64]domain.Role{10: domain.RoleMember},
		userByMail: &domain.User{ID: 20, Email: "x@y.com"},
	}
	svc := newSvc(t, m, fakeEmail{})

	_, err := svc.Invite(context.Background(), domain.InviteInput{TeamID: 1, Email: "x@y.com", Role: domain.RoleMember, Inviter: 10})
	if err == nil {
		t.Fatal("member must not be allowed to invite")
	}
}

func TestInvite_ByAdminSucceeds(t *testing.T) {
	m := &mockRepo{
		roles:      map[int64]domain.Role{10: domain.RoleAdmin}, // inviter admin. invitee (20) not present - not a member
		userByMail: &domain.User{ID: 20, Email: "x@y.com"},
	}
	svc := newSvc(t, m, fakeEmail{})

	member, err := svc.Invite(context.Background(), domain.InviteInput{TeamID: 1, Email: "x@y.com", Role: domain.RoleMember, Inviter: 10})
	if err != nil {
		t.Fatalf("unexpected error: %v", err.Error())
	}
	if member.UserID != 20 || member.Role != domain.RoleMember {
		t.Fatalf("unexpected member: %+v", member)
	}
}

func TestInvite_UserNotFound(t *testing.T) {
	m := &mockRepo{roles: map[int64]domain.Role{10: domain.RoleOwner}, userByMail: nil}
	svc := newSvc(t, m, fakeEmail{})

	_, err := svc.Invite(context.Background(), domain.InviteInput{TeamID: 1, Email: "missing@y.com", Role: domain.RoleMember, Inviter: 10})
	if err == nil {
		t.Fatal("expected not found error")
	}
}

func TestInvite_EmailFailureStillSucceeds(t *testing.T) {
	m := &mockRepo{
		roles:      map[int64]domain.Role{10: domain.RoleOwner},
		userByMail: &domain.User{ID: 20, Email: "x@y.com"},
	}
	// Сбой внешнего email сервиса (circuit breaker) не должен ломать приглашение
	svc := newSvc(t, m, fakeEmail{err: context.DeadlineExceeded})

	_, err := svc.Invite(context.Background(), domain.InviteInput{TeamID: 1, Email: "x@y.com", Role: domain.RoleMember, Inviter: 10})
	if err != nil {
		t.Fatalf("invite must succeed despite email failure, got %v", err.Error())
	}
	if !m.addCalled {
		t.Fatal("membership must be created")
	}
}
