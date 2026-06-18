package task

import (
	"bazis_test_task/internal/domain"
	"bazis_test_task/internal/shared/database/mysql"
	srverr "bazis_test_task/internal/shared/server_error"
	"bazis_test_task/pkg/logger"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"time"

	"github.com/go-redis/redis/v8"
)

type service struct {
	repo       repository
	db         *sql.DB
	tx         mysql.TxManager
	membership membership
	redis      *redis.Client
	cacheTTL   time.Duration
	log        logger.Logger
}

func NewService(
	repo repository,
	db *sql.DB,
	tx mysql.TxManager,
	membership membership,
	redisClient *redis.Client,
	cacheTTL time.Duration,
	log logger.Logger,
) Service {
	if cacheTTL <= 0 {
		cacheTTL = 5 * time.Minute
	}
	return &service{
		repo:       repo,
		db:         db,
		tx:         tx,
		membership: membership,
		redis:      redisClient,
		cacheTTL:   cacheTTL,
		log:        log,
	}
}

func (s *service) ensureMember(ctx context.Context, teamID, userID int64) (domain.Role, srverr.ServerError) {
	role, ok, srvErr := s.membership.MemberRole(ctx, teamID, userID)
	if srvErr != nil {
		return "", srvErr
	}
	if !ok {
		return "", srverr.NewServerError(srverr.ErrForbidden, "task.ensureMember").SetDetails("you are not a member of this team")
	}
	return role, nil
}

func (s *service) Create(ctx context.Context, in domain.CreateTaskInput) (*domain.Task, srverr.ServerError) {
	if in.Title == "" {
		return nil, srverr.NewServerError(srverr.ErrBadRequest, "task.Create/title").SetDetails("title is required")
	}
	if in.Status != "" && !in.Status.Valid() {
		return nil, srverr.NewServerError(srverr.ErrBadRequest, "task.Create/status").SetDetails("invalid status")
	}
	if _, srvErr := s.ensureMember(ctx, in.TeamID, in.CreatedBy); srvErr != nil {
		return nil, srvErr
	}

	id, err := s.repo.createTask(ctx, s.db, in)
	if err != nil {
		return nil, srverr.NewServerError(srverr.ErrInternalServerError, "task.Create").SetError(err.Error())
	}

	s.invalidateTeamCache(ctx, in.TeamID)

	task, err := s.repo.getTaskByID(ctx, s.db, id)
	if err != nil {
		return nil, srverr.NewServerError(srverr.ErrInternalServerError, "task.Create/get").SetError(err.Error())
	}
	return task, nil
}

func (s *service) List(ctx context.Context, userID int64, f domain.TaskFilter) (*domain.TaskPage, srverr.ServerError) {
	if _, srvErr := s.ensureMember(ctx, f.TeamID, userID); srvErr != nil {
		return nil, srvErr
	}
	if f.Status != nil && !f.Status.Valid() {
		return nil, srverr.NewServerError(srverr.ErrBadRequest, "task.List/status").SetDetails("invalid status")
	}
	if f.Limit <= 0 || f.Limit > 100 {
		f.Limit = 20
	}
	if f.Offset < 0 {
		f.Offset = 0
	}

	// список задач команды (TTL 5 мин)
	if page, ok := s.cacheGet(ctx, f); ok {
		return page, nil
	}

	tasks, total, err := s.repo.listTasks(ctx, s.db, f)
	if err != nil {
		return nil, srverr.NewServerError(srverr.ErrInternalServerError, "task.List").SetError(err.Error())
	}
	page := &domain.TaskPage{Items: tasks, Limit: f.Limit, Offset: f.Offset, Total: total}

	s.cacheSet(ctx, f, page)
	return page, nil
}

func (s *service) Update(ctx context.Context, userID, taskID int64, in domain.UpdateTaskInput) (*domain.Task, srverr.ServerError) {
	if in.Status != nil && !in.Status.Valid() {
		return nil, srverr.NewServerError(srverr.ErrBadRequest, "task.Update/status").SetDetails("invalid status")
	}

	var updated *domain.Task
	var teamID int64
	err := s.tx.WithTx(ctx, func(q mysql.Querier) error {
		old, err := s.repo.getTaskByID(ctx, q, taskID)
		if err != nil {
			return err
		}
		teamID = old.TeamID

		if _, srvErr := s.ensureMember(ctx, old.TeamID, userID); srvErr != nil {
			return srvErr
		}

		if err := s.repo.updateTaskFields(ctx, q, taskID, in); err != nil {
			return err
		}

		// История изменений (аудит) по одной записи на изменённое поле
		// По хорошему это нужно инсертнуть разом, а не в цикле, но я понимаю это, для тестового надеюсь хватит
		for _, h := range diffHistory(taskID, userID, *old, in) {
			if err := s.repo.addHistory(ctx, q, h); err != nil {
				return err
			}
		}

		updated, err = s.repo.getTaskByID(ctx, q, taskID)
		return err
	})
	if err != nil {
		if srvErr, ok := err.(srverr.ServerError); ok {
			return nil, srvErr
		}
		if errors.Is(err, mysql.ErrNotFound) {
			return nil, srverr.NewServerError(srverr.ErrNotFound, "task.Update").SetDetails("task not found")
		}
		return nil, srverr.NewServerError(srverr.ErrInternalServerError, "task.Update").SetError(err.Error())
	}

	s.invalidateTeamCache(ctx, teamID)
	return updated, nil
}

func (s *service) History(ctx context.Context, userID, taskID int64) ([]*domain.TaskHistoryEntry, srverr.ServerError) {
	task, srvErr := s.loadTaskAsMember(ctx, userID, taskID)
	if srvErr != nil {
		return nil, srvErr
	}
	hist, err := s.repo.getHistory(ctx, s.db, task.ID)
	if err != nil {
		return nil, srverr.NewServerError(srverr.ErrInternalServerError, "task.History").SetError(err.Error())
	}
	return hist, nil
}

func (s *service) ListComments(ctx context.Context, userID, taskID int64) ([]*domain.Comment, srverr.ServerError) {
	task, srvErr := s.loadTaskAsMember(ctx, userID, taskID)
	if srvErr != nil {
		return nil, srvErr
	}
	comments, err := s.repo.getComments(ctx, s.db, task.ID)
	if err != nil {
		return nil, srverr.NewServerError(srverr.ErrInternalServerError, "task.ListComments").SetError(err.Error())
	}
	return comments, nil
}

func (s *service) CreateComment(ctx context.Context, userID int64, in domain.CreateCommentInput) (*domain.Comment, srverr.ServerError) {
	if in.Body == "" {
		return nil, srverr.NewServerError(srverr.ErrBadRequest, "task.CreateComment/body").SetDetails("body is required")
	}
	if _, srvErr := s.loadTaskAsMember(ctx, userID, in.TaskID); srvErr != nil {
		return nil, srvErr
	}
	in.UserID = userID
	id, err := s.repo.addComment(ctx, s.db, in)
	if err != nil {
		return nil, srverr.NewServerError(srverr.ErrInternalServerError, "task.CreateComment").SetError(err.Error())
	}
	return &domain.Comment{ID: id, TaskID: in.TaskID, UserID: userID, Body: in.Body, CreatedAt: time.Now()}, nil
}

func (s *service) InvalidAssignees(ctx context.Context, userID int64) ([]*domain.Task, srverr.ServerError) {
	tasks, err := s.repo.invalidAssignees(ctx, s.db, userID)
	if err != nil {
		return nil, srverr.NewServerError(srverr.ErrInternalServerError, "task.InvalidAssignees").SetError(err.Error())
	}
	return tasks, nil
}

func (s *service) loadTaskAsMember(ctx context.Context, userID, taskID int64) (*domain.Task, srverr.ServerError) {
	task, err := s.repo.getTaskByID(ctx, s.db, taskID)
	if err != nil {
		if errors.Is(err, mysql.ErrNotFound) {
			return nil, srverr.NewServerError(srverr.ErrNotFound, "task.loadTask").SetDetails("task not found")
		}
		return nil, srverr.NewServerError(srverr.ErrInternalServerError, "task.loadTask").SetError(err.Error())
	}
	if _, srvErr := s.ensureMember(ctx, task.TeamID, userID); srvErr != nil {
		return nil, srvErr
	}
	return task, nil
}

// ---- Redis cache (Есть вариант закинуть это в репо, либо в отдельный кеш модуль, но и в сервисе думаю нормально, это уже от желания команды) ----

func (s *service) versionKey(teamID int64) string {
	return fmt.Sprintf("tasks:team:%d:ver", teamID)
}

func (s *service) getVersion(ctx context.Context, teamID int64) int64 {
	if s.redis == nil {
		return 0
	}
	v, err := s.redis.Get(ctx, s.versionKey(teamID)).Int64()
	if err != nil {
		return 0
	}
	return v
}

func (s *service) invalidateTeamCache(ctx context.Context, teamID int64) {
	if s.redis == nil {
		return
	}
	if err := s.redis.Incr(ctx, s.versionKey(teamID)).Err(); err != nil {
		s.log.Warningf("task cache invalidate failed for team %d: %v", teamID, err)
	}
}

func (s *service) cacheKey(ctx context.Context, f domain.TaskFilter) string {
	status := "all"
	if f.Status != nil {
		status = string(*f.Status)
	}
	assignee := "all"
	if f.AssigneeID != nil {
		assignee = strconv.FormatInt(*f.AssigneeID, 10)
	}
	return fmt.Sprintf("tasks:team:%d:v%d:s=%s:a=%s:l=%d:o=%d",
		f.TeamID, s.getVersion(ctx, f.TeamID), status, assignee, f.Limit, f.Offset)
}

func (s *service) cacheGet(ctx context.Context, f domain.TaskFilter) (*domain.TaskPage, bool) {
	if s.redis == nil {
		return nil, false
	}
	raw, err := s.redis.Get(ctx, s.cacheKey(ctx, f)).Bytes()
	if err != nil {
		return nil, false
	}
	var page domain.TaskPage
	if err := json.Unmarshal(raw, &page); err != nil {
		return nil, false
	}
	return &page, true
}

func (s *service) cacheSet(ctx context.Context, f domain.TaskFilter, page *domain.TaskPage) {
	if s.redis == nil {
		return
	}
	raw, err := json.Marshal(page)
	if err != nil {
		return
	}
	if err := s.redis.Set(ctx, s.cacheKey(ctx, f), raw, s.cacheTTL).Err(); err != nil {
		s.log.Warningf("task cache set failed for team %d: %v", f.TeamID, err)
	}
}
