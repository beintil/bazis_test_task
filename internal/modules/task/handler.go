package task

import (
	"bazis_test_task/internal/domain"
	"bazis_test_task/internal/shared/dto"
	"bazis_test_task/internal/shared/middleware"
	"bazis_test_task/internal/shared/response"
	srverr "bazis_test_task/internal/shared/server_error"
	transperr "bazis_test_task/internal/shared/transport_error"
	"bazis_test_task/models"
	"bazis_test_task/pkg/logger"
	"bazis_test_task/pkg/pointer"
	"encoding/json"
	"net/http"
	"strconv"
	"time"

	"github.com/go-redis/redis/v8"
	"github.com/gorilla/mux"
)

type handler struct {
	service         Service
	httpResponse    response.HttpResponse
	converter       transperr.ErrorConverter
	log             logger.Logger
	redisClient     *redis.Client
	rateLimitPerMin int
}

func NewHandler(
	service Service,
	httpResp response.HttpResponse,
	converter transperr.ErrorConverter,
	log logger.Logger,
	redisClient *redis.Client,
	rateLimitPerMin int,
) Handler {
	return &handler{
		service:         service,
		httpResponse:    httpResp,
		converter:       converter,
		log:             log,
		redisClient:     redisClient,
		rateLimitPerMin: rateLimitPerMin,
	}
}

func (h *handler) Run(router *mux.Router, mid middleware.Middleware) {
	r := router.PathPrefix("/tasks").Subrouter()
	r.Use(mid.WithAccess)
	r.Use(middleware.PerUserRateLimit(h.redisClient, h.rateLimitPerMin, time.Minute))

	r.HandleFunc("", h.handleCreate).Methods(http.MethodPost)
	r.HandleFunc("", h.handleList).Methods(http.MethodGet)
	r.HandleFunc("/invalid-assignees", h.handleInvalidAssignees).Methods(http.MethodGet)
	r.HandleFunc("/{id:[0-9]+}", h.handleUpdate).Methods(http.MethodPut)
	r.HandleFunc("/{id:[0-9]+}/history", h.handleHistory).Methods(http.MethodGet)
	r.HandleFunc("/{id:[0-9]+}/comments", h.handleListComments).Methods(http.MethodGet)
	r.HandleFunc("/{id:[0-9]+}/comments", h.handleCreateComment).Methods(http.MethodPost)
}

func (h *handler) handleCreate(w http.ResponseWriter, r *http.Request) {
	acc, ok := h.requireAuth(w, r)
	if !ok {
		return
	}

	var req models.CreateTaskRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		h.fail(w, r, srverr.NewServerError(srverr.ErrBadRequest, "task.handleCreate").SetDetails("invalid json"))
		return
	}

	in := domain.CreateTaskInput{
		TeamID:      pointer.FromPtr(req.TeamID),
		Title:       pointer.FromPtr(req.Title),
		Description: req.Description,
		Status:      domain.TaskStatus(pointer.FromPtr(req.Status)),
		CreatedBy:   acc.ID,
	}
	if req.AssigneeID != 0 {
		v := req.AssigneeID
		in.AssigneeID = &v
	}

	task, srvErr := h.service.Create(r.Context(), in)
	if srvErr != nil {
		h.fail(w, r, srvErr)
		return
	}
	h.httpResponse.WriteResponse(w, r, http.StatusCreated, dto.ToTaskModel(task))
}

func (h *handler) handleList(w http.ResponseWriter, r *http.Request) {
	acc, ok := h.requireAuth(w, r)
	if !ok {
		return
	}

	q := r.URL.Query()
	teamID, err := strconv.ParseInt(q.Get("team_id"), 10, 64)
	if err != nil {
		h.fail(w, r, srverr.NewServerError(srverr.ErrBadRequest, "task.handleList/team_id").SetDetails("team_id is required"))
		return
	}

	f := domain.TaskFilter{
		TeamID: teamID,
		Limit:  atoiDefault(q.Get("limit"), 20),
		Offset: atoiDefault(q.Get("offset"), 0),
	}
	if st := q.Get("status"); st != "" {
		s := domain.TaskStatus(st)
		f.Status = &s
	}
	if a := q.Get("assignee_id"); a != "" {
		if v, err := strconv.ParseInt(a, 10, 64); err == nil {
			f.AssigneeID = &v
		}
	}

	page, srvErr := h.service.List(r.Context(), acc.ID, f)
	if srvErr != nil {
		h.fail(w, r, srvErr)
		return
	}
	h.httpResponse.WriteResponse(w, r, http.StatusOK, dto.ToTaskListModel(*page))
}

func (h *handler) handleUpdate(w http.ResponseWriter, r *http.Request) {
	acc, ok := h.requireAuth(w, r)
	if !ok {
		return
	}

	taskID, err := strconv.ParseInt(mux.Vars(r)["id"], 10, 64)
	if err != nil {
		h.fail(w, r, srverr.NewServerError(srverr.ErrBadRequest, "task.handleUpdate/id").SetDetails("invalid task id"))
		return
	}

	var req models.UpdateTaskRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		h.fail(w, r, srverr.NewServerError(srverr.ErrBadRequest, "task.handleUpdate").SetDetails("invalid json"))
		return
	}

	in := domain.UpdateTaskInput{ActorID: acc.ID}
	if req.Title != "" {
		in.Title = &req.Title
	}
	if req.Description != "" {
		in.Description = &req.Description
	}
	if req.Status != "" {
		s := domain.TaskStatus(req.Status)
		in.Status = &s
	}
	if req.AssigneeID != 0 {
		v := req.AssigneeID
		in.AssigneeID = &v
	}

	task, srvErr := h.service.Update(r.Context(), acc.ID, taskID, in)
	if srvErr != nil {
		h.fail(w, r, srvErr)
		return
	}
	h.httpResponse.WriteResponse(w, r, http.StatusOK, dto.ToTaskModel(task))
}

func (h *handler) handleHistory(w http.ResponseWriter, r *http.Request) {
	acc, ok := h.requireAuth(w, r)
	if !ok {
		return
	}
	taskID, err := strconv.ParseInt(mux.Vars(r)["id"], 10, 64)
	if err != nil {
		h.fail(w, r, srverr.NewServerError(srverr.ErrBadRequest, "task.handleHistory/id").SetDetails("invalid task id"))
		return
	}

	hist, srvErr := h.service.History(r.Context(), acc.ID, taskID)
	if srvErr != nil {
		h.fail(w, r, srvErr)
		return
	}
	h.httpResponse.WriteResponse(w, r, http.StatusOK, dto.MapSlice(hist, dto.ToHistoryModel))
}

func (h *handler) handleListComments(w http.ResponseWriter, r *http.Request) {
	acc, ok := h.requireAuth(w, r)
	if !ok {
		return
	}
	taskID, err := strconv.ParseInt(mux.Vars(r)["id"], 10, 64)
	if err != nil {
		h.fail(w, r, srverr.NewServerError(srverr.ErrBadRequest, "task.handleListComments/id").SetDetails("invalid task id"))
		return
	}

	comments, srvErr := h.service.ListComments(r.Context(), acc.ID, taskID)
	if srvErr != nil {
		h.fail(w, r, srvErr)
		return
	}
	h.httpResponse.WriteResponse(w, r, http.StatusOK, dto.MapSlice(comments, dto.ToCommentModel))
}

func (h *handler) handleCreateComment(w http.ResponseWriter, r *http.Request) {
	acc, ok := h.requireAuth(w, r)
	if !ok {
		return
	}
	taskID, err := strconv.ParseInt(mux.Vars(r)["id"], 10, 64)
	if err != nil {
		h.fail(w, r, srverr.NewServerError(srverr.ErrBadRequest, "task.handleCreateComment/id").SetDetails("invalid task id"))
		return
	}

	var req models.CreateCommentRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		h.fail(w, r, srverr.NewServerError(srverr.ErrBadRequest, "task.handleCreateComment").SetDetails("invalid json"))
		return
	}

	comment, srvErr := h.service.CreateComment(r.Context(), acc.ID, domain.CreateCommentInput{
		TaskID: taskID,
		Body:   pointer.FromPtr(req.Body),
	})
	if srvErr != nil {
		h.fail(w, r, srvErr)
		return
	}
	h.httpResponse.WriteResponse(w, r, http.StatusCreated, dto.ToCommentModel(comment))
}

func (h *handler) handleInvalidAssignees(w http.ResponseWriter, r *http.Request) {
	acc, ok := h.requireAuth(w, r)
	if !ok {
		return
	}
	tasks, srvErr := h.service.InvalidAssignees(r.Context(), acc.ID)
	if srvErr != nil {
		h.fail(w, r, srvErr)
		return
	}
	h.httpResponse.WriteResponse(w, r, http.StatusOK, dto.MapSlice(tasks, dto.ToTaskModel))
}

func (h *handler) fail(w http.ResponseWriter, r *http.Request, srvErr srverr.ServerError) {
	h.httpResponse.ErrorResponse(w, r, dto.TransportErrorToModel(h.converter.ToHTTP(srvErr)))
}

// requireAuth извлекает пользователя из контекста; при его отсутствии отвечает 401.
func (h *handler) requireAuth(w http.ResponseWriter, r *http.Request) (*domain.UserFromAccess, bool) {
	acc, ok := middleware.GetAuthFromContext(r)
	if !ok || acc == nil {
		h.fail(w, r, srverr.NewServerError(srverr.ErrUnauthorized, "task.requireAuth"))
		return nil, false
	}
	return acc, true
}

func atoiDefault(s string, def int) int {
	if s == "" {
		return def
	}
	v, err := strconv.Atoi(s)
	if err != nil {
		return def
	}
	return v
}
