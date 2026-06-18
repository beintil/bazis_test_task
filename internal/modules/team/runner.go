package team

import (
	"bazis_test_task/internal/runner"
	"bazis_test_task/internal/shared/response"
	transperr "bazis_test_task/internal/shared/transport_error"
	"bazis_test_task/pkg/logger"

	"github.com/go-redis/redis/v8"
	"github.com/gorilla/mux"
)

type handlerV1 struct {
	router *mux.Router
	Handler
}

func NewRunnerHandlerV1(
	router *mux.Router,
	service Service,
	httpResp response.HttpResponse,
	converter transperr.ErrorConverter,
	log logger.Logger,
	redisClient *redis.Client,
	rateLimitPerMin int,
) runner.Handler {
	return &handlerV1{
		router:  router.PathPrefix("/v1").Subrouter(),
		Handler: NewHandler(service, httpResp, converter, log, redisClient, rateLimitPerMin),
	}
}

func (m *handlerV1) Init() []runner.Runner {
	return []runner.Runner{m.Handler}
}

func (m *handlerV1) RouterWithVersion() *mux.Router {
	return m.router
}
