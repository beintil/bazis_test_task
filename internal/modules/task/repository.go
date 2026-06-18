package task

import (
	"bazis_test_task/internal/domain"
	"bazis_test_task/internal/shared/database/mysql"
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
)

type repo struct{}

func NewRepository() repository {
	return &repo{}
}

func (r *repo) createTask(ctx context.Context, q mysql.Querier, in domain.CreateTaskInput) (int64, error) {
	status := in.Status
	if status == "" {
		status = domain.StatusTodo
	}
	res, err := q.ExecContext(ctx, `
		INSERT INTO tasks (team_id, title, description, status, assignee_id, created_by)
		VALUES (?, ?, ?, ?, ?, ?)`,
		in.TeamID, in.Title, in.Description, string(status), in.AssigneeID, in.CreatedBy,
	)
	if err != nil {
		return 0, fmt.Errorf("task.CreateTask: %w", err)
	}
	id, err := res.LastInsertId()
	if err != nil {
		return 0, fmt.Errorf("task.CreateTask/LastInsertId: %w", err)
	}
	return id, nil
}

func scanTask(s interface{ Scan(...any) error }) (*domain.Task, error) {
	var (
		t        domain.Task
		assignee sql.NullInt64
		desc     sql.NullString
		status   string
	)
	if err := s.Scan(&t.ID, &t.TeamID, &t.Title, &desc, &status, &assignee, &t.CreatedBy, &t.CreatedAt, &t.UpdatedAt); err != nil {
		return nil, err
	}
	t.Description = desc.String
	t.Status = domain.TaskStatus(status)
	if assignee.Valid {
		v := assignee.Int64
		t.AssigneeID = &v
	}
	return &t, nil
}

func (r *repo) getTaskByID(ctx context.Context, q mysql.Querier, id int64) (*domain.Task, error) {
	row := q.QueryRowContext(ctx,
		`SELECT id, team_id, title, description, status, assignee_id, created_by, created_at, updated_at
		 FROM tasks WHERE id = ?`, id)
	t, err := scanTask(row)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, mysql.ErrNotFound
		}
		return nil, fmt.Errorf("task.getTaskByID: %w", err)
	}
	return t, nil
}

func (r *repo) listTasks(ctx context.Context, q mysql.Querier, f domain.TaskFilter) ([]*domain.Task, int, error) {
	where := []string{"team_id = ?"}
	args := []any{f.TeamID}
	if f.Status != nil {
		where = append(where, "status = ?")
		args = append(args, string(*f.Status))
	}
	if f.AssigneeID != nil {
		where = append(where, "assignee_id = ?")
		args = append(args, *f.AssigneeID)
	}
	whereClause := strings.Join(where, " AND ")

	var total int
	if err := q.QueryRowContext(ctx, `SELECT COUNT(*) FROM tasks WHERE `+whereClause, args...).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("task.ListTasks/count: %w", err)
	}

	pageArgs := append(append([]any{}, args...), f.Limit, f.Offset)
	rows, err := q.QueryContext(ctx,
		`SELECT id, team_id, title, description, status, assignee_id, created_by, created_at, updated_at
		 FROM tasks WHERE `+whereClause+` ORDER BY id DESC LIMIT ? OFFSET ?`,
		pageArgs...,
	)
	if err != nil {
		return nil, 0, fmt.Errorf("task.ListTasks/query: %w", err)
	}
	defer rows.Close()

	var tasks []*domain.Task
	for rows.Next() {
		t, err := scanTask(rows)
		if err != nil {
			return nil, 0, fmt.Errorf("task.ListTasks/scan: %w", err)
		}
		tasks = append(tasks, t)
	}
	return tasks, total, rows.Err()
}

func (r *repo) updateTaskFields(ctx context.Context, q mysql.Querier, id int64, in domain.UpdateTaskInput) error {
	set := []string{}
	args := []any{}
	if in.Title != nil {
		set = append(set, "title = ?")
		args = append(args, *in.Title)
	}
	if in.Description != nil {
		set = append(set, "description = ?")
		args = append(args, *in.Description)
	}
	if in.Status != nil {
		set = append(set, "status = ?")
		args = append(args, string(*in.Status))
	}
	if in.AssigneeID != nil {
		set = append(set, "assignee_id = ?")
		args = append(args, *in.AssigneeID)
	}
	if len(set) == 0 {
		return nil
	}
	args = append(args, id)
	_, err := q.ExecContext(ctx, `UPDATE tasks SET `+strings.Join(set, ", ")+` WHERE id = ?`, args...)
	if err != nil {
		return fmt.Errorf("task.UpdateTaskFields: %w", err)
	}
	return nil
}

func (r *repo) addHistory(ctx context.Context, q mysql.Querier, e *domain.TaskHistoryEntry) error {
	_, err := q.ExecContext(ctx,
		`INSERT INTO task_history (task_id, changed_by, field, old_value, new_value) VALUES (?, ?, ?, ?, ?)`,
		e.TaskID, e.ChangedBy, e.Field, e.OldValue, e.NewValue,
	)
	if err != nil {
		return fmt.Errorf("task.AddHistory: %w", err)
	}
	return nil
}

func (r *repo) getHistory(ctx context.Context, q mysql.Querier, taskID int64) ([]*domain.TaskHistoryEntry, error) {
	rows, err := q.QueryContext(ctx,
		`SELECT id, task_id, changed_by, field, old_value, new_value, changed_at
		 FROM task_history WHERE task_id = ? ORDER BY changed_at, id`, taskID)
	if err != nil {
		return nil, fmt.Errorf("task.GetHistory: %w", err)
	}
	defer rows.Close()

	var out []*domain.TaskHistoryEntry
	for rows.Next() {
		var e domain.TaskHistoryEntry
		var oldV, newV sql.NullString
		if err := rows.Scan(&e.ID, &e.TaskID, &e.ChangedBy, &e.Field, &oldV, &newV, &e.ChangedAt); err != nil {
			return nil, fmt.Errorf("task.GetHistory/scan: %w", err)
		}
		e.OldValue = oldV.String
		e.NewValue = newV.String
		out = append(out, &e)
	}
	return out, rows.Err()
}

func (r *repo) addComment(ctx context.Context, q mysql.Querier, in domain.CreateCommentInput) (int64, error) {
	res, err := q.ExecContext(ctx,
		`INSERT INTO task_comments (task_id, user_id, body) VALUES (?, ?, ?)`,
		in.TaskID, in.UserID, in.Body,
	)
	if err != nil {
		return 0, fmt.Errorf("task.AddComment: %w", err)
	}
	id, err := res.LastInsertId()
	if err != nil {
		return 0, fmt.Errorf("task.AddComment/LastInsertId: %w", err)
	}
	return id, nil
}

func (r *repo) getComments(ctx context.Context, q mysql.Querier, taskID int64) ([]*domain.Comment, error) {
	rows, err := q.QueryContext(ctx,
		`SELECT id, task_id, user_id, body, created_at FROM task_comments WHERE task_id = ? ORDER BY created_at, id`, taskID)
	if err != nil {
		return nil, fmt.Errorf("task.GetComments: %w", err)
	}
	defer rows.Close()

	var out []*domain.Comment
	for rows.Next() {
		var c domain.Comment
		if err := rows.Scan(&c.ID, &c.TaskID, &c.UserID, &c.Body, &c.CreatedAt); err != nil {
			return nil, fmt.Errorf("task.GetComments/scan: %w", err)
		}
		out = append(out, &c)
	}
	return out, rows.Err()
}

func (r *repo) invalidAssignees(ctx context.Context, q mysql.Querier, userID int64) ([]*domain.Task, error) {
	rows, err := q.QueryContext(ctx, `
		SELECT t.id, t.team_id, t.title, t.description, t.status, t.assignee_id, t.created_by, t.created_at, t.updated_at
		FROM tasks t
		WHERE t.assignee_id IS NOT NULL
		  AND NOT EXISTS (
		      SELECT 1 FROM team_members tm
		      WHERE tm.team_id = t.team_id AND tm.user_id = t.assignee_id
		  )
		  AND EXISTS (
		      SELECT 1 FROM team_members me
		      WHERE me.team_id = t.team_id AND me.user_id = ?
		  )
		ORDER BY t.id`, userID)
	if err != nil {
		return nil, fmt.Errorf("task.InvalidAssignees: %w", err)
	}
	defer rows.Close()

	var out []*domain.Task
	for rows.Next() {
		t, err := scanTask(rows)
		if err != nil {
			return nil, fmt.Errorf("task.InvalidAssignees/scan: %w", err)
		}
		out = append(out, t)
	}
	return out, rows.Err()
}
