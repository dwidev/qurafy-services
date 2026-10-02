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
	khatamentity "qurafy-services/internal/khatam/entity"
	khatamhandler "qurafy-services/internal/khatam/handler"
	khatamrepo "qurafy-services/internal/khatam/repository"
	khatamusecase "qurafy-services/internal/khatam/usecase"
	appmiddleware "qurafy-services/internal/middleware"
	notificationhandler "qurafy-services/internal/notification/handler"
	notificationjob "qurafy-services/internal/notification/job"
	notificationrepo "qurafy-services/internal/notification/repository"
	notificationusecase "qurafy-services/internal/notification/usecase"
	quranhandler "qurafy-services/internal/quran/handler"
	quranrepo "qurafy-services/internal/quran/repository"
	quranusecase "qurafy-services/internal/quran/usecase"
	recapentity "qurafy-services/internal/recap/entity"
	recaphandler "qurafy-services/internal/recap/handler"
	recapusecase "qurafy-services/internal/recap/usecase"
	reminderhandler "qurafy-services/internal/reminder/handler"
	reminderjob "qurafy-services/internal/reminder/job"
	reminderrepo "qurafy-services/internal/reminder/repository"
	reminderusecase "qurafy-services/internal/reminder/usecase"
	savedversehandler "qurafy-services/internal/savedverse/handler"
	savedverserepo "qurafy-services/internal/savedverse/repository"
	savedverseusecase "qurafy-services/internal/savedverse/usecase"
	settingshandler "qurafy-services/internal/settings/handler"
	settingsrepo "qurafy-services/internal/settings/repository"
	settingsusecase "qurafy-services/internal/settings/usecase"
	subscriptionhandler "qurafy-services/internal/subscription/handler"
	subscriptionrepo "qurafy-services/internal/subscription/repository"
	subscriptionusecase "qurafy-services/internal/subscription/usecase"
	"qurafy-services/pkg/database"
	"qurafy-services/pkg/entitlement"
	"qurafy-services/pkg/push"
	quranpkg "qurafy-services/pkg/quran"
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

	firebaseApp, err := appfirebase.NewApp(startupCtx, config.FirebaseProjectID)
	if err != nil {
		logger.Error("initialize Firebase app", "error", err)
		os.Exit(1)
	}

	firebaseVerifier, err := appfirebase.NewAuthVerifier(firebaseApp)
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

	subscriptionRepository := subscriptionrepo.New(dbPool)
	subscriptionService := subscriptionusecase.New(subscriptionRepository, redis)
	subscriptionHandler := subscriptionhandler.New(subscriptionService)
	subscriptionTierProvider := &subscriptionTierProvider{subscriptions: subscriptionService}
	khatamService.WithTierProvider(subscriptionTierProvider)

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
		WithPauseRangeReader(&pauseRangeAdapter{plans: khatamPlanRepository}).
		WithTierProvider(subscriptionTierProvider)

	recapService := recapusecase.New(&recapDailyStatsAdapter{analytics: analyticsRepository}).
		WithTierProvider(subscriptionTierProvider).
		WithPauseRangeReader(&recapPauseRangeAdapter{plans: khatamPlanRepository})

	reminderPlanAdapter := &reminderPlanAdapter{
		plans:     khatamPlanRepository,
		schedules: khatamScheduleRepository,
	}
	reminderRepository := reminderrepo.NewReminderRepository(dbPool)
	deviceRepository := reminderrepo.NewDeviceRepository(dbPool)
	reminderService := reminderusecase.New(
		reminderRepository,
		deviceRepository,
		reminderrepo.NewLogRepository(dbPool),
		redis,
		reminderPlanAdapter,
		reminderPlanAdapter,
	).WithTierProvider(subscriptionTierProvider).WithDefaultSendHour(config.ReminderDefaultSendHour)

	notificationDeviceAdapter := &notificationDeviceAdapter{devices: deviceRepository}
	notificationService := notificationusecase.New(
		notificationrepo.NewItemRepository(dbPool),
		notificationrepo.NewDailyVerseRepository(dbPool),
		notificationrepo.NewPreferencesRepository(dbPool),
		&notificationVersePoolAdapter{quran: quranRepository},
		notificationDeviceAdapter,
		&notificationProgressAdapter{analytics: analyticsRepository},
		&notificationScheduleAdapter{reminders: reminderRepository},
	)
	reminderAchievementAdapter := &achievementAdapter{notifications: notificationService}

	// Wired after both services exist rather than at construction, because the
	// khatam service is built first. The seam is optional: with no recorder, a
	// completion behaves exactly as it did before this feature.
	khatamService.WithAchievementRecorder(reminderAchievementAdapter)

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
			Recaps:         recaphandler.New(recapService),
			Reminders:      reminderhandler.New(reminderService),
			Notifications:  notificationhandler.New(notificationService),
			Subscriptions:  subscriptionHandler,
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

	// The reminder job must be launched after shutdownCtx exists: launched
	// alongside the other dependencies it would silently outlive the server and
	// ignore the shutdown signal.
	if config.ReminderEnabled {
		var reminderSender push.Sender

		if messagingClient, messagingErr := appfirebase.NewMessagingClient(startupCtx, firebaseApp); messagingErr != nil {
			logger.Error("initialize Firebase Messaging; reminders will not be delivered", "error", messagingErr)
		} else {
			reminderSender = push.NewFCMSender(messagingClient)
		}

		reminderJob := reminderjob.New(reminderService, reminderSender, redis, logger, reminderjob.Options{
			Interval:      config.ReminderTickInterval,
			CatchUpWindow: config.ReminderCatchUp,
			Concurrency:   config.ReminderConcurrency,
		}).WithProjector(&reminderProjectionAdapter{notifications: notificationService})

		go reminderJob.Run(shutdownCtx)
	}

	// The notification job is launched after shutdownCtx exists for the same
	// reason as the reminder job, and it runs beside it rather than inside it:
	// the reminder tick's deadline is its own interval, and a verse fan-out
	// sharing that budget could push reminder delivery past it.
	if config.NotificationEnabled {
		var notificationSender push.Sender

		if messagingClient, messagingErr := appfirebase.NewMessagingClient(startupCtx, firebaseApp); messagingErr != nil {
			logger.Error("initialize Firebase Messaging; notifications will not be delivered", "error", messagingErr)
		} else {
			notificationSender = push.NewFCMSender(messagingClient)
		}

		notificationJob := notificationjob.New(notificationService, notificationSender, redis, logger, notificationjob.Options{
			FlushInterval:     config.NotificationFlushInterval,
			ReconcileInterval: config.NotificationReconcileInterval,
			Concurrency:       config.NotificationConcurrency,
		})

		go notificationJob.Run(shutdownCtx)
	}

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

// recapDailyStatsAdapter exposes the analytics read model to the recap domain as
// the narrower recap entity, dropping fields the recap must not read.
type recapDailyStatsAdapter struct {
	analytics analyticsrepo.AnalyticsRepository
}

func (a *recapDailyStatsAdapter) FindDailyStatsRange(ctx context.Context, userID string, startDate, endDate time.Time) ([]recapentity.DailyStat, error) {
	stats, _, err := a.analytics.FindDailyStatsRange(ctx, userID, startDate, endDate)
	if err != nil {
		return nil, err
	}

	converted := make([]recapentity.DailyStat, 0, len(stats))
	for _, stat := range stats {
		parsedDate, pErr := timeutil.ParseDate(stat.Date)
		if pErr != nil {
			continue
		}

		converted = append(converted, recapentity.DailyStat{
			Date:            parsedDate,
			DurationSeconds: stat.DurationSeconds,
			PagesRead:       stat.PagesRead,
			VersesRead:      stat.VersesRead,
			SessionCount:    stat.SessionCount,
			IsTargetMet:     stat.IsTargetMet,
		})
	}

	return converted, nil
}

// recapPauseRangeAdapter exposes khatam pause windows to the recap domain without
// letting recap touch khatam tables.
type recapPauseRangeAdapter struct {
	plans khatamrepo.PlanRepository
}

func (a *recapPauseRangeAdapter) FindPauseRanges(ctx context.Context, userID string) (recapentity.PauseRanges, error) {
	ranges, err := a.plans.FindPauseRangesByUserID(ctx, userID)
	if err != nil {
		return nil, err
	}

	if len(ranges) == 0 {
		return nil, nil
	}

	converted := make(recapentity.PauseRanges, 0, len(ranges))
	for _, window := range ranges {
		converted = append(converted, recapentity.PauseRange{
			StartDate: timeutil.DateOnly(window.StartDate),
			EndDate:   timeutil.DateOnly(window.EndDate),
		})
	}

	return converted, nil
}

// reminderPlanAdapter answers the plan and reading questions the reminder domain
// needs without letting it reach into khatam tables. It satisfies both
// reminderusecase.PlanStateReader and reminderusecase.ReadingStateReader, in the
// same spirit as scheduleAdapter.
type reminderPlanAdapter struct {
	plans     khatamrepo.PlanRepository
	schedules khatamrepo.ScheduleRepository
}

// ActivePlanState reports the running plan. A plan whose pause has run out but
// not yet been resumed still counts as paused; the reminder domain reads
// PausedUntil to tell that case apart. LastPauseEndedOn is filled in only once
// the plan is running again, which is what carries the comeback message after
// an explicit resume.
func (a *reminderPlanAdapter) ActivePlanState(ctx context.Context, userID string) (reminderusecase.PlanState, bool, error) {
	plan, found, err := a.plans.FindActiveByUserID(ctx, userID)
	if err != nil || !found {
		return reminderusecase.PlanState{}, false, err
	}

	state := reminderusecase.PlanState{
		PlanID:      plan.ID,
		IsPaused:    plan.IsPaused,
		PausedUntil: plan.PausedUntil,
	}

	if !plan.IsPaused {
		pause, hasPause, pauseErr := a.plans.FindLatestPauseByPlanID(ctx, plan.ID)
		if pauseErr != nil {
			return reminderusecase.PlanState{}, false, pauseErr
		}

		if hasPause {
			ended := timeutil.DateOnly(pause.EndDate)
			state.LastPauseEndedOn = &ended
		}
	}

	return state, true, nil
}

// HasAnyPlan reports whether the reader has ever created a plan. BR-REM-1 holds
// the reminder offer back until they have.
func (a *reminderPlanAdapter) HasAnyPlan(ctx context.Context, userID string) (bool, error) {
	return a.plans.HasAnyPlan(ctx, userID)
}

// DayReading describes the plan's schedule for one local date. Pages and the
// surah name are the only facts a message may use (BR-REM-7).
func (a *reminderPlanAdapter) DayReading(ctx context.Context, userID string, localDate time.Time) (reminderusecase.DayReading, bool, error) {
	plan, found, err := a.plans.FindActiveByUserID(ctx, userID)
	if err != nil || !found {
		return reminderusecase.DayReading{}, false, err
	}

	schedule, found, err := a.schedules.FindTodayByPlanID(ctx, plan.ID, localDate)
	if err != nil || !found {
		return reminderusecase.DayReading{}, false, err
	}

	surahName := schedule.StartPosition.SurahName
	if surahName == "" {
		surahName = quranpkg.SurahByNumber(schedule.StartPosition.Surah).NameEn
	}

	pages := max(schedule.EndPosition.Page-schedule.StartPosition.Page+1, 1)

	return reminderusecase.DayReading{
		HasRead:   schedule.Status != nil && *schedule.Status == khatamentity.ScheduleStatusCompleted,
		Pages:     pages,
		SurahName: surahName,
	}, true, nil
}

// CountUnreadPastDays counts schedule days before the given date that were never
// completed. It counts rows rather than reading the stored status, because
// missed days are only marked when the app reads them.
func (a *reminderPlanAdapter) CountUnreadPastDays(ctx context.Context, userID string, beforeDate time.Time) (int, error) {
	plan, found, err := a.plans.FindActiveByUserID(ctx, userID)
	if err != nil || !found {
		return 0, err
	}

	return a.schedules.CountUnreadPastDays(ctx, plan.ID, beforeDate)
}

// subscriptionTierProvider adapts the subscription domain's authoritative tier
// calculation to the TierProvider interface consumed by khatam and reminder.
type subscriptionTierProvider struct {
	subscriptions *subscriptionusecase.Service
}

func (p *subscriptionTierProvider) Tier(ctx context.Context, userID string) (entitlement.Tier, error) {
	if p.subscriptions == nil {
		return entitlement.TierFree, nil
	}

	return p.subscriptions.ResolveTier(ctx, userID)
}
