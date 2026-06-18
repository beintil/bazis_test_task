package main

import (
	"bazis_test_task/internal/config"
	"bazis_test_task/internal/modules/auth"
	"bazis_test_task/internal/modules/task"
	"bazis_test_task/internal/modules/team"
	"bazis_test_task/internal/runner"
	http2 "bazis_test_task/internal/server/http"
	"bazis_test_task/internal/shared/database/mysql"
	redis2 "bazis_test_task/internal/shared/database/redis"
	"bazis_test_task/internal/shared/metrics"
	"bazis_test_task/internal/shared/middleware"
	"bazis_test_task/internal/shared/response"
	transperr "bazis_test_task/internal/shared/transport_error"
	"bazis_test_task/pkg/client/email"
	"bazis_test_task/pkg/logger"
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/http"
	"os"
	"os/signal"
	"syscall"

	"github.com/go-redis/redis/v8"
	"github.com/gorilla/mux"
)

func main() {
	ctx := context.Background()

	log, err := logger.NewLogger()
	if err != nil {
		panic(err)
	}
	defer log.Sync()

	cfg := config.MustConfig(log)

	db, err := mysql.New(ctx, cfg.MySQL, log)
	if err != nil {
		log.Panic(err)
	}
	defer db.Close()

	// Миграция при инициализации приложения
	if cfg.RunMigrations {
		if err := mysql.Migrate(db, log); err != nil {
			log.Panic("failed to run migrations: ", err)
		}
	}

	txManager := mysql.NewTxManager(db)

	redisClient, err := redis2.NewRedis(ctx, cfg.Redis, log)
	if err != nil {
		log.Panic("failed to connect redis: ", err)
	}
	defer func() {
		if err := redisClient.Close(); err != nil {
			log.Error("failed to close redis client: ", err)
		}
	}()

	var (
		httpResp = response.NewHTTPResponse(log, cfg.Env != config.Prod)
		convert  = transperr.NewErrorConverter()
		mid      = middleware.NewMiddleware(log, cfg, httpResp, convert)
		router   = mux.NewRouter()
	)

	// Миддлевары для CORS, восстановление после паник, логирования и метрики
	middleware.SetupCORS(router, cfg.Handler.AllowedCORSOrigins, mid)
	router.Use(mid.PanicRecovery)
	router.Use(middleware.AccessLog(log))
	router.Use(metrics.Middleware)

	setupBaseRoutes(router)

	initBusinessLogic(router, mid, httpResp, convert, db, txManager, redisClient, log, *cfg)

	httpServer := http2.NewServer(&cfg.Server, router)
	logRegisteredEndpoints(log, cfg.Server.Port, router)

	go func() {
		if err := httpServer.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Panic("HTTP server failed: %v", err)
		}
	}()
	log.Infof("server listening on port [%d] | Env %s", cfg.Server.Port, cfg.Env)

	// Graceful shutdown
	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGTERM, syscall.SIGINT)
	<-quit

	log.Info("shutting down server...")
	shutdownCtx, cancel := context.WithTimeout(context.Background(), cfg.Server.ShutdownTimeout)
	defer cancel()

	if err := httpServer.Shutdown(shutdownCtx); err != nil {
		log.Errorf("error shutdown: %s", err)
	}
	log.Info("server shutdown complete")
}

func initBusinessLogic(
	router *mux.Router,
	mid middleware.Middleware,
	httpResp response.HttpResponse,
	convert transperr.ErrorConverter,
	db *sql.DB,
	txManager mysql.TxManager,
	redisClient *redis.Client,
	log logger.Logger,
	cfg config.Config,
) {
	apiRouter := router.PathPrefix("/api").Subrouter()

	// Мок внешнего email-сервиса с circuit breaker
	emailSender := email.NewSender(email.Config{
		FailureRatio:    cfg.Email.FailureRatio,
		MinRequests:     cfg.Email.MinRequests,
		OpenTimeout:     cfg.Email.OpenTimeout,
		SimulateFailure: cfg.Email.SimulateFailure,
	}, log)

	// Repositories
	authRepo := auth.NewRepository()
	teamRepo := team.NewRepository()
	taskRepo := task.NewRepository()

	// Services
	authService := auth.NewService(authRepo, db, cfg, log)
	teamService := team.NewService(teamRepo, db, txManager, emailSender, log)
	taskService := task.NewService(taskRepo, db, txManager, teamService, redisClient, cfg.Cache.TeamTasksTTL, log)

	rl := cfg.Handler.RateLimitPerMin

	runner.InitHandlers(apiRouter, mid,
		auth.NewRunnerHandlerV1(apiRouter, authService, httpResp, convert, log),
		team.NewRunnerHandlerV1(apiRouter, teamService, httpResp, convert, log, redisClient, rl),
		task.NewRunnerHandlerV1(apiRouter, taskService, httpResp, convert, log, redisClient, rl),
	)
}

func setupBaseRoutes(router *mux.Router) {
	router.HandleFunc("/health", http2.HealthHandler).Methods(http.MethodGet)
	router.Handle("/metrics", metrics.Handler()).Methods(http.MethodGet)
	router.HandleFunc("/swagger", http2.SwaggerUIHandler).Methods(http.MethodGet)
	router.HandleFunc("/swagger.yaml", http2.SwaggerYamlHandler).Methods(http.MethodGet)
}

func logRegisteredEndpoints(log logger.Logger, port int, router *mux.Router) {
	endpoints := http2.RegisteredEndpoints(router)
	if len(endpoints) == 0 {
		return
	}
	const methodWidth = 8
	baseURL := fmt.Sprintf("http://localhost:%d", port)
	log.Infof("HTTP endpoints (base: %s):", baseURL)
	for _, ep := range endpoints {
		log.Infof("  %-*s %s", methodWidth, ep.Method, ep.Path)
	}
}
