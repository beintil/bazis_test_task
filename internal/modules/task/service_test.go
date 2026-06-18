package task

import (
	"bazis_test_task/internal/domain"
	"bazis_test_task/internal/shared/database/mysql"
	srverr "bazis_test_task/internal/shared/server_error"
	"bazis_test_task/pkg/logger"
	"context"
	"testing"
)

type fakeTx struct{}

func (fakeTx) WithTx(_ context.Context, fn func(q mysql.Querier) error) error { return fn(nil) }

type fakeMembership struct {
	role domain.Role
	ok   bool
}

func (f fakeMembership) MemberRole(_ context.Context, _, _ int64) (domain.Role, bool, srverr.ServerError) {
	return f.role, f.ok, nil
}

type mockRepo struct {
	createID int64
	task     *domain.Task
}

func (m *mockRepo) createTask(_ context.Context, _ mysql.Querier, _ domain.CreateTaskInput) (int64, error) {
	return m.createID, nil
}
func (m *mockRepo) getTaskByID(_ context.Context, _ mysql.Querier, id int64) (*domain.Task, error) {
	return m.task, nil
}
func (m *mockRepo) listTasks(_ context.Context, _ mysql.Querier, _ domain.TaskFilter) ([]*domain.Task, int, error) {
	return nil, 0, nil
}
func (m *mockRepo) updateTaskFields(_ context.Context, _ mysql.Querier, _ int64, _ domain.UpdateTaskInput) error {
	return nil
}
func (m *mockRepo) addHistory(_ context.Context, _ mysql.Querier, _ *domain.TaskHistoryEntry) error {
	return nil
}
func (m *mockRepo) getHistory(_ context.Context, _ mysql.Querier, _ int64) ([]*domain.TaskHistoryEntry, error) {
	return nil, nil
}
func (m *mockRepo) addComment(_ context.Context, _ mysql.Querier, _ domain.CreateCommentInput) (int64, error) {
	return 1, nil
}
func (m *mockRepo) getComments(_ context.Context, _ mysql.Querier, _ int64) ([]*domain.Comment, error) {
	return nil, nil
}
func (m *mockRepo) invalidAssignees(_ context.Context, _ mysql.Querier, _ int64) ([]*domain.Task, error) {
	return nil, nil
}

func newSvc(t *testing.T, r repository, mem membership) Service {
	t.Helper()
	log, _ := logger.NewLogger()
	return NewService(r, nil, fakeTx{}, mem, nil, 0, log)
}

func TestCreate_NotMemberForbidden(t *testing.T) {
	svc := newSvc(t, &mockRepo{}, fakeMembership{ok: false})
	_, err := svc.Create(context.Background(), domain.CreateTaskInput{TeamID: 1, Title: "x", CreatedBy: 5})
	if err == nil {
		t.Fatal("non-member must be forbidden")
	}
}

func TestCreate_MemberSucceeds(t *testing.T) {
	repo := &mockRepo{createID: 99, task: &domain.Task{ID: 99, TeamID: 1, Title: "x", Status: domain.StatusTodo}}
	svc := newSvc(t, repo, fakeMembership{role: domain.RoleMember, ok: true})

	task, err := svc.Create(context.Background(), domain.CreateTaskInput{TeamID: 1, Title: "x", CreatedBy: 5})
	if err != nil {
		t.Fatalf("unexpected error: %v", err.Error())
	}
	if task.ID != 99 {
		t.Fatalf("expected task 99, got %d", task.ID)
	}
}

func TestCreate_EmptyTitle(t *testing.T) {
	svc := newSvc(t, &mockRepo{}, fakeMembership{role: domain.RoleMember, ok: true})
	_, err := svc.Create(context.Background(), domain.CreateTaskInput{TeamID: 1, Title: "", CreatedBy: 5})
	if err == nil {
		t.Fatal("empty title must be rejected")
	}
}

func TestUpdate_NotMemberForbidden(t *testing.T) {
	repo := &mockRepo{task: &domain.Task{ID: 1, TeamID: 1, Status: domain.StatusTodo}}
	svc := newSvc(t, repo, fakeMembership{ok: false})

	newStatus := domain.StatusDone
	_, err := svc.Update(context.Background(), 5, 1, domain.UpdateTaskInput{Status: &newStatus})
	if err == nil {
		t.Fatal("non-member must not update task")
	}
}

func TestDiffHistory(t *testing.T) {
	old := domain.Task{Title: "old", Status: domain.StatusTodo}
	newTitle := "new"
	newStatus := domain.StatusDone
	entries := diffHistory(1, 7, old, domain.UpdateTaskInput{Title: &newTitle, Status: &newStatus})
	if len(entries) != 2 {
		t.Fatalf("expected 2 history entries, got %d", len(entries))
	}
	for _, e := range entries {
		if e.ChangedBy != 7 || e.TaskID != 1 {
			t.Fatalf("unexpected history entry: %+v", e)
		}
	}
}

func TestDiffHistory_NoChange(t *testing.T) {
	old := domain.Task{Title: "same"}
	sameTitle := "same"
	entries := diffHistory(1, 7, old, domain.UpdateTaskInput{Title: &sameTitle})
	if len(entries) != 0 {
		t.Fatalf("expected no history for unchanged field, got %d", len(entries))
	}
}
