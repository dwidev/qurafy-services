package httpserver

import (
	"log/slog"
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"

	appmiddleware "qurafy-services/internal/middleware"
	"qurafy-services/pkg/database"
	"qurafy-services/pkg/httpresponse"
	"qurafy-services/pkg/redis"
)

type Dependencies struct {
	DB    database.Pinger
	Redis redis.Pinger
}

func NewRouter(logger *slog.Logger, dependencies Dependencies) http.Handler {
	router := chi.NewRouter()
	router.Use(middleware.RequestID)
	router.Use(appmiddleware.RequestLogger(logger))
	router.Use(appmiddleware.Recoverer(logger))
	router.Get("/healthz", func(w http.ResponseWriter, _ *http.Request) {
		httpresponse.JSON(w, http.StatusOK, map[string]string{"status": "ok"})
	})
	router.Get("/readyz", func(w http.ResponseWriter, request *http.Request) {
		if err := dependencies.DB.Ping(request.Context()); err != nil {
			httpresponse.ErrorJSON(w, http.StatusServiceUnavailable, "DATABASE_UNAVAILABLE", "database is unavailable")
			return
		}
		if err := dependencies.Redis.Ping(request.Context()); err != nil {
			httpresponse.ErrorJSON(w, http.StatusServiceUnavailable, "REDIS_UNAVAILABLE", "redis is unavailable")
			return
		}
		httpresponse.JSON(w, http.StatusOK, map[string]string{"status": "ready"})
	})
	return router
}
