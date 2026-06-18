package auth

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

	"github.com/gorilla/mux"
)

type handler struct {
	service      Service
	httpResponse response.HttpResponse
	converter    transperr.ErrorConverter
	log          logger.Logger
}

func NewHandler(service Service, httpResp response.HttpResponse, converter transperr.ErrorConverter, log logger.Logger) Handler {
	return &handler{service: service, httpResponse: httpResp, converter: converter, log: log}
}

func (h *handler) Run(router *mux.Router, _ middleware.Middleware) {
	router.HandleFunc("/register", h.handleRegister).Methods(http.MethodPost)
	router.HandleFunc("/login", h.handleLogin).Methods(http.MethodPost)
}

func (h *handler) handleRegister(w http.ResponseWriter, r *http.Request) {
	var req models.RegisterRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		h.badRequest(w, r, "invalid json")
		return
	}

	tokens, srvErr := h.service.Register(r.Context(), domain.RegisterInput{
		Email:    string(pointer.FromPtr(req.Email)),
		Password: pointer.FromPtr(req.Password),
		Name:     pointer.FromPtr(req.Name),
	})
	if srvErr != nil {
		h.httpResponse.ErrorResponse(w, r, dto.TransportErrorToModel(h.converter.ToHTTP(srvErr)))
		return
	}
	h.httpResponse.WriteResponse(w, r, http.StatusCreated, dto.ToAuthResponse(tokens))
}

func (h *handler) handleLogin(w http.ResponseWriter, r *http.Request) {
	var req models.LoginRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		h.badRequest(w, r, "invalid json")
		return
	}

	tokens, srvErr := h.service.Login(r.Context(), domain.LoginInput{
		Email:    string(pointer.FromPtr(req.Email)),
		Password: pointer.FromPtr(req.Password),
	})
	if srvErr != nil {
		h.httpResponse.ErrorResponse(w, r, dto.TransportErrorToModel(h.converter.ToHTTP(srvErr)))
		return
	}
	h.httpResponse.WriteResponse(w, r, http.StatusOK, dto.ToAuthResponse(tokens))
}

func (h *handler) badRequest(w http.ResponseWriter, r *http.Request, details string) {
	h.httpResponse.ErrorResponse(w, r,
		dto.TransportErrorToModel(h.converter.ToHTTP(
			srverr.NewServerError(srverr.ErrBadRequest, "auth.handler").SetDetails(details),
		)),
	)
}
