package middleware

import (
	"bazis_test_task/internal/config"
	"bazis_test_task/internal/domain"
	"bazis_test_task/internal/shared/dto"
	"bazis_test_task/internal/shared/response"
	srverr "bazis_test_task/internal/shared/server_error"
	transperr "bazis_test_task/internal/shared/transport_error"
	"bazis_test_task/pkg/jwt"
	"bazis_test_task/pkg/logger"
	"context"
	"net/http"
	"runtime/debug"
	"strings"

	"github.com/gorilla/mux"
)

type Middleware interface {
	WithAccess(next http.Handler) http.Handler
	PanicRecovery(next http.Handler) http.Handler
	CORS(next http.Handler) http.Handler
}

type middleware struct {
	log                logger.Logger
	cfg                *config.Config
	httpResponse       response.HttpResponse
	converter          transperr.ErrorConverter
	allowedCORSOrigins string
}

func NewMiddleware(
	log logger.Logger,
	cfg *config.Config,
	httpResponse response.HttpResponse,
	converter transperr.ErrorConverter,
) Middleware {
	return &middleware{
		log:                log,
		cfg:                cfg,
		httpResponse:       httpResponse,
		converter:          converter,
		allowedCORSOrigins: cfg.Handler.AllowedCORSOrigins,
	}
}

type contextKey string

const contextKeyAuth contextKey = "AuthCtxKey"

// WithAccess проверяет Bearer access-токен и кладёт пользователя в контекст
func (m *middleware) WithAccess(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw := r.Header.Get("Authorization")
		const prefix = "Bearer "
		if raw == "" || !strings.HasPrefix(raw, prefix) {
			m.unauthorized(w, r)
			return
		}
		tokenString := strings.TrimPrefix(raw, prefix)

		userCtx, err := jwt.ParseAccessToken(tokenString, []byte(m.cfg.Auth.JWTSecret))
		if err != nil {
			m.unauthorized(w, r)
			return
		}

		ctx := context.WithValue(r.Context(), contextKeyAuth, userCtx)
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

func (m *middleware) unauthorized(w http.ResponseWriter, r *http.Request) {
	m.httpResponse.ErrorResponse(w, r,
		dto.TransportErrorToModel(
			m.converter.ToHTTP(srverr.NewServerError(srverr.ErrUnauthorized, "middleware.WithAccess")),
		),
	)
}

// GetAuthFromContext возвращает аутентифицированного пользователя из контекста
func GetAuthFromContext(r *http.Request) (*domain.UserFromAccess, bool) {
	acc, ok := r.Context().Value(contextKeyAuth).(*domain.UserFromAccess)
	return acc, ok
}

func (m *middleware) PanicRecovery(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			if rec := recover(); rec != nil {
				m.log.Errorf("panic recovered: %v\nstack trace:\n%s", rec, debug.Stack())
				m.httpResponse.ErrorResponse(w, r, dto.TransportErrorToModel(m.converter.ToHTTP(srverr.NewServerError(srverr.ErrInternalServerError, "middleware.PanicRecovery"))))
			}
		}()
		next.ServeHTTP(w, r)
	})
}

func (m *middleware) CORS(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		origin := r.Header.Get("Origin")
		if m.allowedCORSOrigins != "" && (m.allowedCORSOrigins == "*" || originAllowed(m.allowedCORSOrigins, origin)) {
			allowOrigin := m.allowedCORSOrigins
			if allowOrigin != "*" {
				allowOrigin = origin
			}
			w.Header().Set("Access-Control-Allow-Origin", allowOrigin)
			w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, PATCH, DELETE, OPTIONS")
			w.Header().Set("Access-Control-Allow-Headers", "Content-Type, Authorization")
			w.Header().Set("Access-Control-Max-Age", "86400")
			if allowOrigin != "*" {
				w.Header().Set("Access-Control-Allow-Credentials", "true")
			}
		}
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func originAllowed(allowed, origin string) bool {
	if origin == "" {
		return false
	}
	for _, o := range strings.Split(strings.TrimSpace(allowed), ",") {
		if strings.TrimSpace(o) == origin {
			return true
		}
	}
	return false
}

// SetupCORS применяет CORS middleware и регистрирует OPTIONS preflight handler
func SetupCORS(router *mux.Router, allowedCORSOrigins string, mid Middleware) {
	if m, ok := mid.(*middleware); ok {
		m.allowedCORSOrigins = allowedCORSOrigins
	}
	router.Use(mid.CORS)
	router.Methods(http.MethodOptions).PathPrefix("/").HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		corsPreflight(w, r, allowedCORSOrigins)
	})
}

func corsPreflight(w http.ResponseWriter, r *http.Request, allowedCORSOrigins string) {
	if allowedCORSOrigins == "" {
		return
	}
	allowOrigin := allowedCORSOrigins
	if allowOrigin != "*" {
		origin := r.Header.Get("Origin")
		if originAllowed(allowedCORSOrigins, origin) {
			allowOrigin = origin
		} else {
			return
		}
	}
	w.Header().Set("Access-Control-Allow-Origin", allowOrigin)
	w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, PATCH, DELETE, OPTIONS")
	w.Header().Set("Access-Control-Allow-Headers", "Content-Type, Authorization")
	w.Header().Set("Access-Control-Max-Age", "86400")
	w.WriteHeader(http.StatusNoContent)
}
