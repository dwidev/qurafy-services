package httpserver

import (
	"log/slog"
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"

	authhandler "qurafy-services/internal/auth/handler"
	appmiddleware "qurafy-services/internal/middleware"
	quranhandler "qurafy-services/internal/quran/handler"
	"qurafy-services/pkg/apperror"
	"qurafy-services/pkg/database"
	"qurafy-services/pkg/httpresponse"
	"qurafy-services/pkg/redis"
)

type Dependencies struct {
	DB             database.Pinger
	Redis          redis.Pinger
	Auth           *authhandler.Handler
	AuthMiddleware func(http.Handler) http.Handler
	Quran          *quranhandler.Handler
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
			httpresponse.AppError(w, apperror.ErrDatabaseUnavailable)
			return
		}
		if err := dependencies.Redis.Ping(request.Context()); err != nil {
			httpresponse.AppError(w, apperror.ErrRedisUnavailable)
			return
		}
		httpresponse.JSON(w, http.StatusOK, map[string]string{"status": "ready"})
	})

	if dependencies.Auth != nil {
		router.Route("/api/v1/auth", func(auth chi.Router) {
			auth.Post("/google", dependencies.Auth.Google)
			auth.Post("/refresh", dependencies.Auth.Refresh)
			auth.With(dependencies.AuthMiddleware).Post("/logout", dependencies.Auth.Logout)
		})
	}

	if dependencies.Quran != nil {
		router.Route("/api/v1/quran", func(quran chi.Router) {
			quran.Get("/chapters", dependencies.Quran.Chapters)
			quran.Get("/chapters/{chapter}/verses", dependencies.Quran.VersesByChapter)
			quran.Get("/juz/{juz}/verses", dependencies.Quran.VersesByJuz)
			quran.Get("/pages/{page}", dependencies.Quran.VersesByPage)
		})
	}

	return router
}
