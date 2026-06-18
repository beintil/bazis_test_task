package task

import (
	"bazis_test_task/internal/domain"
	"bazis_test_task/internal/runner"
	"bazis_test_task/internal/shared/database/mysql"
	srverr "bazis_test_task/internal/shared/server_error"
	"context"
	"net/http"
)

type Handler interface {
	handleCreate(w http.ResponseWriter, r *http.Request)
	handleList(w http.ResponseWriter, r *http.Request)
	handleUpdate(w http.ResponseWriter, r *http.Request)
	handleHistory(w http.ResponseWriter, r *http.Request)
	handleListComments(w http.ResponseWriter, r *http.Request)
	handleCreateComment(w http.ResponseWriter, r *http.Request)
	handleInvalidAssignees(w http.ResponseWriter, r *http.Request)

	runner.Runner
}

type Service interface {
	Create(ctx context.Context, in domain.CreateTaskInput) (*domain.Task, srverr.ServerError)
	List(ctx context.Context, userID int64, f domain.TaskFilter) (*domain.TaskPage, srverr.ServerError)
	Update(ctx context.Context, userID, taskID int64, in domain.UpdateTaskInput) (*domain.Task, srverr.ServerError)
	History(ctx context.Context, userID, taskID int64) ([]*domain.TaskHistoryEntry, srverr.ServerError)
	ListComments(ctx context.Context, userID, taskID int64) ([]*domain.Comment, srverr.ServerError)
	CreateComment(ctx context.Context, userID int64, in domain.CreateCommentInput) (*domain.Comment, srverr.ServerError)
	InvalidAssignees(ctx context.Context, userID int64) ([]*domain.Task, srverr.ServerError)
}

// membership проверяет роль пользователя в команде
type membership interface {
	MemberRole(ctx context.Context, teamID, userID int64) (domain.Role, bool, srverr.ServerError)
}

type repository interface {
	createTask(ctx context.Context, q mysql.Querier, in domain.CreateTaskInput) (int64, error)
	getTaskByID(ctx context.Context, q mysql.Querier, id int64) (*domain.Task, error)
	listTasks(ctx context.Context, q mysql.Querier, f domain.TaskFilter) ([]*domain.Task, int, error)
	updateTaskFields(ctx context.Context, q mysql.Querier, id int64, in domain.UpdateTaskInput) error
	addHistory(ctx context.Context, q mysql.Querier, e *domain.TaskHistoryEntry) error
	getHistory(ctx context.Context, q mysql.Querier, taskID int64) ([]*domain.TaskHistoryEntry, error)
	addComment(ctx context.Context, q mysql.Querier, in domain.CreateCommentInput) (int64, error)
	getComments(ctx context.Context, q mysql.Querier, taskID int64) ([]*domain.Comment, error)
	invalidAssignees(ctx context.Context, q mysql.Querier, userID int64) ([]*domain.Task, error)
}
