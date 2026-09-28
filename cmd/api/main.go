package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	analyticsentity "qurafy-services/internal/analytics/entity"
	analyticshandler "qurafy-services/internal/analytics/handler"
	analyticsrepo "qurafy-services/internal/analytics/repository"
	analyticsusecase "qurafy-services/internal/analytics/usecase"
	authhandler "qurafy-services/internal/auth/handler"
	authrepo "qurafy-services/internal/auth/repository"
	authusecase "qurafy-services/internal/auth/usecase"
	appconfig "qurafy-services/internal/config"
	appfirebase "qurafy-services/internal/firebase"
	"qurafy-services/internal/httpserver"
	khatamhandler "qurafy-services/internal/khatam/handler"
	khatamrepo "qurafy-services/internal/khatam/repository"
	khatamusecase "qurafy-services/internal/khatam/usecase"
	appmiddleware "qurafy-services/internal/middleware"
	quranhandler "qurafy-services/internal/quran/handler"
	quranrepo "qurafy-services/internal/quran/repository"
	quranusecase "qurafy-services/internal/quran/usecase"
	savedversehandler "qurafy-services/internal/savedverse/handler"
	savedverserepo "qurafy-services/internal/savedverse/repository"
	savedverseusecase "qurafy-services/internal/savedverse/usecase"
	settingshandler "qurafy-services/internal/settings/handler"
	settingsrepo "qurafy-services/internal/settings/repository"
	settingsusecase "qurafy-services/internal/settings/usecase"
	"qurafy-services/pkg/database"
	redispkg "qurafy-services/pkg/redis"
	"qurafy-services/pkg/timeutil"

	"github.com/joho/godotenv"
)

func main() {
	_ = godotenv.Load(".env.local", ".env.uat", ".env")

	appEnv := os.Getenv("APP_ENV")
	var logHandler slog.Handler
	if appEnv == "production" || appEnv == "prod" {
		logHandler = slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelInfo})
	} else {
		logHandler = slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{
			Level:     slog.LevelDebug,
			AddSource: true,
		})
	}

	logger := slog.New(logHandler)
	slog.SetDefault(logger)

	config, err := appconfig.Load()
	if err != nil {
		logger.Error("load configuration", "error", err)
		os.Exit(1)
	}
	startupCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	dbPool, err := database.NewPool(startupCtx, config.DatabaseURL)
	if err != nil {
		logger.Error("initialize database", "error", err)
		os.Exit(1)
	}
	defer dbPool.Close()

	if err := database.Ping(startupCtx, dbPool); err != nil {
		logger.Error("database is unavailable", "error", err)
		os.Exit(1)
	}

	redis, err := redispkg.NewClient(config.RedisURL)
	if err != nil {
		logger.Error("initialize redis", "error", err)
		os.Exit(1)
	}
	defer redis.Close()

	if err := redis.Ping(startupCtx); err != nil {
		logger.Error("redis is unavailable", "error", err)
		os.Exit(1)
	}

	firebaseVerifier, err := appfirebase.NewAuthVerifier(startupCtx, config.FirebaseProjectID)
	if err != nil {
		logger.Error("initialize Firebase Auth", "error", err)
		os.Exit(1)
	}

	txBeginner := database.NewTxBeginner(dbPool)

	khatamPlanRepository := khatamrepo.NewPlanRepository(dbPool)
	khatamScheduleRepository := khatamrepo.NewScheduleRepository(dbPool)
	khatamSessionRepository := khatamrepo.NewSessionRepository(dbPool)
	khatamService := khatamusecase.New(khatamPlanRepository, khatamScheduleRepository, khatamSessionRepository, txBeginner, redis).
		WithAnalyticsCache(&analyticsCacheAdapter{cache: redis})

	quranRepository := quranrepo.NewQuranRepository(dbPool)
	quranScheduleAdapter := &scheduleAdapter{schedules: khatamScheduleRepository}
	quranService := quranusecase.New(quranRepository, redis, quranScheduleAdapter)

	userRepository := authrepo.NewUserRepository(dbPool)
	refreshRepository := authrepo.NewAuthRepository(dbPool)
	authService := authusecase.New(
		userRepository,
		refreshRepository,
		firebaseVerifier,
		redis,
		config.JWTSecret,
		config.AccessTokenTTL,
		config.RefreshTokenTTL,
	)

	settingsRepository := settingsrepo.NewSettingsRepository(dbPool)
	settingsService := settingsusecase.New(settingsRepository)

	savedVerseRepository := savedverserepo.NewSavedVerseRepository(dbPool)
	savedVerseService := savedverseusecase.New(savedVerseRepository, redis)

	analyticsRepository := analyticsrepo.NewAnalyticsRepository(dbPool)
	analyticsService := analyticsusecase.New(analyticsRepository, redis).
		WithPauseRangeReader(&pauseRangeAdapter{plans: khatamPlanRepository})

	server := &http.Server{
		Addr: ":" + config.Port,
		Handler: httpserver.NewRouter(logger, httpserver.Dependencies{
			DB:             dbPool,
			Redis:          redis,
			Auth:           authhandler.New(authService),
			AuthMiddleware: appmiddleware.JWTAuth(authService),
			RateLimiter:    appmiddleware.RateLimit(redis, 60, time.Minute),
			BasicAuth:      appmiddleware.BasicAuth(config.BasicAuthUser, config.BasicAuthPassword),
			Khatam:         khatamhandler.New(khatamService),
			Quran:          quranhandler.New(quranService),
			Settings:       settingshandler.New(settingsService),
			SavedVerse:     savedversehandler.New(savedVerseService),
			Analytics:      analyticshandler.New(analyticsService),
		}),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	serverErr := make(chan error, 1)
	go func() {
		logger.Info("starting http server", "port", config.Port, "version", config.AppVersion)
		serverErr <- server.ListenAndServe()
	}()

	shutdownCtx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	select {
	case err := <-serverErr:
		if !errors.Is(err, http.ErrServerClosed) {
			logger.Error("http server stopped unexpectedly", "error", err)
			os.Exit(1)
		}
	case <-shutdownCtx.Done():
		ctx, cancel := context.WithTimeout(context.Background(), config.ShutdownTimeout)
		defer cancel()

		if err := server.Shutdown(ctx); err != nil {
			logger.Error("graceful shutdown failed", "error", err)
			os.Exit(1)
		}

		logger.Info("http server stopped")
	}
}

type scheduleAdapter struct {
	schedules khatamrepo.ScheduleRepository
}

func (a *scheduleAdapter) FindSchedule(ctx context.Context, scheduleID string) (quranusecase.ScheduleInfo, bool, error) {
	schedule, ok, err := a.schedules.FindByID(ctx, scheduleID)
	if err != nil || !ok {
		return quranusecase.ScheduleInfo{}, ok, err
	}
	return quranusecase.ScheduleInfo{
		ID:         schedule.ID,
		StartPage:  schedule.StartPosition.Page,
		EndPage:    schedule.EndPosition.Page,
		StartSurah: schedule.StartPosition.Surah,
		StartVerse: schedule.StartPosition.Verse,
		EndSurah:   schedule.EndPosition.Surah,
		EndVerse:   schedule.EndPosition.Verse,
	}, true, nil
}

// pauseRangeAdapter exposes khatam pause windows to the analytics domain without
// letting analytics touch khatam tables.
type pauseRangeAdapter struct {
	plans khatamrepo.PlanRepository
}

func (a *pauseRangeAdapter) FindPauseRanges(ctx context.Context, userID string) (analyticsentity.PauseRanges, error) {
	ranges, err := a.plans.FindPauseRangesByUserID(ctx, userID)
	if err != nil {
		return nil, err
	}

	if len(ranges) == 0 {
		return nil, nil
	}

	converted := make(analyticsentity.PauseRanges, 0, len(ranges))
	for _, window := range ranges {
		converted = append(converted, analyticsentity.PauseRange{
			StartDate: timeutil.DateOnly(window.StartDate),
			EndDate:   timeutil.DateOnly(window.EndDate),
		})
	}

	return converted, nil
}

// analyticsCacheAdapter drops the analytics read model after a pause or resume, so
// a cached response cannot hide the new streak or calendar.
type analyticsCacheAdapter struct {
	cache redispkg.Store
}

func (a *analyticsCacheAdapter) InvalidateAnalytics(ctx context.Context, userID string) error {
	if a.cache == nil {
		return nil
	}

	return a.cache.DelPattern(ctx, analyticsusecase.GlobalCachePattern(userID))
}
