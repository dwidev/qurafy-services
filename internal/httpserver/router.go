package httpserver

import (
	"log/slog"
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"

	authhandler "qurafy-services/internal/auth/handler"
	khatamhandler "qurafy-services/internal/khatam/handler"
	appmiddleware "qurafy-services/internal/middleware"
	quranhandler "qurafy-services/internal/quran/handler"
	settingshandler "qurafy-services/internal/settings/handler"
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
	Khatam         *khatamhandler.Handler
	Quran          *quranhandler.Handler
	Settings       *settingshandler.Handler
	RateLimiter    func(http.Handler) http.Handler
	BasicAuth      func(http.Handler) http.Handler
}

func NewRouter(logger *slog.Logger, dependencies Dependencies) http.Handler {
	router := chi.NewRouter()
	router.Use(middleware.RequestID)
	router.Use(appmiddleware.RequestLogger(logger))
	router.Use(appmiddleware.Recoverer(logger))
	// router.Use(dependencies.BasicAuth)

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
			auth.Use(dependencies.RateLimiter)

			auth.Post("/google", dependencies.Auth.Google)
			auth.Post("/refresh", dependencies.Auth.Refresh)
			auth.With(dependencies.AuthMiddleware).Post("/logout", dependencies.Auth.Logout)
		})
	}

	if dependencies.Khatam != nil {
		router.Route("/api/v1/tracker/khatam", func(khatam chi.Router) {
			khatam.With(dependencies.AuthMiddleware).Post("/plans", dependencies.Khatam.CreatePlan)
			khatam.With(dependencies.AuthMiddleware).Get("/plans/active", dependencies.Khatam.ActivePlan)
			khatam.With(dependencies.AuthMiddleware).Get("/plans/{id}", dependencies.Khatam.Detail)
			khatam.With(dependencies.AuthMiddleware).Get("/plans/{id}/schedules", dependencies.Khatam.Schedules)
			khatam.With(dependencies.AuthMiddleware).Get("/plans/{id}/overview", dependencies.Khatam.Overview)
			khatam.With(dependencies.AuthMiddleware).Get("/today", dependencies.Khatam.Today)
			khatam.With(dependencies.AuthMiddleware).Post("/schedules/{id}/sessions", dependencies.Khatam.CreateSession)
			if dependencies.RateLimiter != nil {
				khatam.With(dependencies.AuthMiddleware, dependencies.RateLimiter).Post("/schedules/{id}/complete", dependencies.Khatam.Complete)
			} else {
				khatam.With(dependencies.AuthMiddleware).Post("/schedules/{id}/complete", dependencies.Khatam.Complete)
			}
			khatam.With(dependencies.AuthMiddleware).Post("/plans/{id}/regenerate", dependencies.Khatam.Regenerate)
			khatam.With(dependencies.AuthMiddleware).Patch("/plans/{id}", dependencies.Khatam.UpdatePlan)
			khatam.With(dependencies.AuthMiddleware).Post("/plans/{id}/cancel", dependencies.Khatam.Cancel)
		})
	}

	if dependencies.Quran != nil {
		router.Route("/api/v1/quran", func(quran chi.Router) {
			quran.Get("/chapters", dependencies.Quran.Chapters)
			quran.Get("/chapters/{chapter}/verses", dependencies.Quran.VersesByChapter)
			quran.Get("/juz/{juz}/verses", dependencies.Quran.VersesByJuz)
			if dependencies.AuthMiddleware != nil {
				quran.With(dependencies.AuthMiddleware).Get("/schedules/{id}/verses", dependencies.Quran.VersesBySchedule)
			} else {
				quran.Get("/schedules/{id}/verses", dependencies.Quran.VersesBySchedule)
			}
		})
	}

	if dependencies.Settings != nil {
		router.Route("/api/v1/settings", func(settings chi.Router) {
			settings.With(dependencies.AuthMiddleware).Get("/", dependencies.Settings.Get)
			settings.With(dependencies.AuthMiddleware).Patch("/", dependencies.Settings.Update)
		})
	}

	return router
}
