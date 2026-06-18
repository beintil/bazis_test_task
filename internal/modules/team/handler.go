package team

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
	r := router.PathPrefix("/teams").Subrouter()
	r.Use(mid.WithAccess)
	r.Use(middleware.PerUserRateLimit(h.redisClient, h.rateLimitPerMin, time.Minute))

	r.HandleFunc("", h.handleCreate).Methods(http.MethodPost)
	r.HandleFunc("", h.handleList).Methods(http.MethodGet)
	r.HandleFunc("/stats", h.handleStats).Methods(http.MethodGet)
	r.HandleFunc("/top-creators", h.handleTopCreators).Methods(http.MethodGet)
	r.HandleFunc("/{id:[0-9]+}/invite", h.handleInvite).Methods(http.MethodPost)
}

func (h *handler) handleCreate(w http.ResponseWriter, r *http.Request) {
	acc, ok := h.requireAuth(w, r)
	if !ok {
		return
	}

	var req models.CreateTeamRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		h.fail(w, r, srverr.NewServerError(srverr.ErrBadRequest, "team.handleCreate").SetDetails("invalid json"))
		return
	}

	team, srvErr := h.service.Create(r.Context(), domain.CreateTeamInput{
		Name:      pointer.FromPtr(req.Name),
		CreatedBy: acc.ID,
	})
	if srvErr != nil {
		h.fail(w, r, srvErr)
		return
	}
	h.httpResponse.WriteResponse(w, r, http.StatusCreated, dto.ToTeamModel(team))
}

func (h *handler) handleList(w http.ResponseWriter, r *http.Request) {
	acc, ok := h.requireAuth(w, r)
	if !ok {
		return
	}

	teams, srvErr := h.service.List(r.Context(), acc.ID)
	if srvErr != nil {
		h.fail(w, r, srvErr)
		return
	}
	h.httpResponse.WriteResponse(w, r, http.StatusOK, dto.MapSlice(teams, dto.ToTeamModel))
}

func (h *handler) handleInvite(w http.ResponseWriter, r *http.Request) {
	acc, ok := h.requireAuth(w, r)
	if !ok {
		return
	}

	teamID, err := strconv.ParseInt(mux.Vars(r)["id"], 10, 64)
	if err != nil {
		h.fail(w, r, srverr.NewServerError(srverr.ErrBadRequest, "team.handleInvite/id").SetDetails("invalid team id"))
		return
	}

	var req models.InviteRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		h.fail(w, r, srverr.NewServerError(srverr.ErrBadRequest, "team.handleInvite").SetDetails("invalid json"))
		return
	}

	member, srvErr := h.service.Invite(r.Context(), domain.InviteInput{
		TeamID:  teamID,
		Email:   string(pointer.FromPtr(req.Email)),
		Role:    domain.Role(pointer.FromPtr(req.Role)),
		Inviter: acc.ID,
	})
	if srvErr != nil {
		h.fail(w, r, srvErr)
		return
	}
	h.httpResponse.WriteResponse(w, r, http.StatusOK, dto.ToTeamMemberModel(member))
}

func (h *handler) handleStats(w http.ResponseWriter, r *http.Request) {
	acc, ok := h.requireAuth(w, r)
	if !ok {
		return
	}

	stats, srvErr := h.service.Stats(r.Context(), acc.ID)
	if srvErr != nil {
		h.fail(w, r, srvErr)
		return
	}
	h.httpResponse.WriteResponse(w, r, http.StatusOK, dto.MapSlice(stats, dto.ToTeamStatsModel))
}

func (h *handler) handleTopCreators(w http.ResponseWriter, r *http.Request) {
	acc, ok := h.requireAuth(w, r)
	if !ok {
		return
	}

	top, srvErr := h.service.TopCreators(r.Context(), acc.ID)
	if srvErr != nil {
		h.fail(w, r, srvErr)
		return
	}
	h.httpResponse.WriteResponse(w, r, http.StatusOK, dto.MapSlice(top, dto.ToTopCreatorModel))
}

func (h *handler) fail(w http.ResponseWriter, r *http.Request, srvErr srverr.ServerError) {
	h.httpResponse.ErrorResponse(w, r, dto.TransportErrorToModel(h.converter.ToHTTP(srvErr)))
}

// requireAuth извлекает пользователя из контекста, при его отсутствии отвечает 401
func (h *handler) requireAuth(w http.ResponseWriter, r *http.Request) (*domain.UserFromAccess, bool) {
	acc, ok := middleware.GetAuthFromContext(r)
	if !ok || acc == nil {
		h.fail(w, r, srverr.NewServerError(srverr.ErrUnauthorized, "team.requireAuth"))
		return nil, false
	}
	return acc, true
}
