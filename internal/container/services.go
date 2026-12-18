package container

import (
	"context"
	"fmt"
	"log/slog"

	"qurafy-services/internal/adapter"
	analyticsrepo "qurafy-services/internal/analytics/repository"
	analyticsusecase "qurafy-services/internal/analytics/usecase"
	authrepo "qurafy-services/internal/auth/repository"
	authusecase "qurafy-services/internal/auth/usecase"
	calendarrepo "qurafy-services/internal/calendar/repository"
	calendarusecase "qurafy-services/internal/calendar/usecase"
	appconfig "qurafy-services/internal/config"
	appfirebase "qurafy-services/internal/firebase"
	grouprepo "qurafy-services/internal/group/repository"
	groupusecase "qurafy-services/internal/group/usecase"
	habitrepo "qurafy-services/internal/habit/repository"
	habitusecase "qurafy-services/internal/habit/usecase"
	haidrepo "qurafy-services/internal/haid/repository"
	haidusecase "qurafy-services/internal/haid/usecase"
	inspirationcatalog "qurafy-services/internal/inspiration/catalog"
	inspirationusecase "qurafy-services/internal/inspiration/usecase"
	khatamrepo "qurafy-services/internal/khatam/repository"
	khatamusecase "qurafy-services/internal/khatam/usecase"
	milestonerepo "qurafy-services/internal/milestone/repository"
	milestoneusecase "qurafy-services/internal/milestone/usecase"
	notificationrepo "qurafy-services/internal/notification/repository"
	notificationusecase "qurafy-services/internal/notification/usecase"
	quranrepo "qurafy-services/internal/quran/repository"
	"qurafy-services/internal/quran/tafsirfetch"
	quranusecase "qurafy-services/internal/quran/usecase"
	recapusecase "qurafy-services/internal/recap/usecase"
	reminderrepo "qurafy-services/internal/reminder/repository"
	reminderusecase "qurafy-services/internal/reminder/usecase"
	savedverserepo "qurafy-services/internal/savedverse/repository"
	savedverseusecase "qurafy-services/internal/savedverse/usecase"
	settingsrepo "qurafy-services/internal/settings/repository"
	settingsusecase "qurafy-services/internal/settings/usecase"
	subscriptionrepo "qurafy-services/internal/subscription/repository"
	subscriptionusecase "qurafy-services/internal/subscription/usecase"
	userrepo "qurafy-services/internal/user/repository"
	userusecase "qurafy-services/internal/user/usecase"
	"qurafy-services/pkg/database"
	"qurafy-services/pkg/entitlement"
	"qurafy-services/pkg/push"
)

type services struct {
	auth         *authusecase.Service
	khatam       *khatamusecase.Service
	group        *groupusecase.Service
	haid         *haidusecase.Service
	quran        *quranusecase.Service
	settings     *settingsusecase.Service
	savedVerse   *savedverseusecase.Service
	habit        *habitusecase.Service
	analytics    *analyticsusecase.Service
	calendar     *calendarusecase.Service
	recap        *recapusecase.Service
	reminder     *reminderusecase.Service
	notification *notificationusecase.Service
	subscription *subscriptionusecase.Service
	user         *userusecase.Service
	milestone    *milestoneusecase.Service
	inspiration  *inspirationusecase.Service

	// Repositori grup dibawa di sini agar group job bisa membaca tabel grup
	// langsung tanpa harus lewat usecase (group-notifications.md §11.4).
	groupRepo          grouprepo.GroupRepository
	groupMemberRepo    grouprepo.MemberRepository
	groupRelaySlotRepo grouprepo.RelaySlotRepository
}

func buildServices(ctx context.Context, cfg appconfig.Config, infra *infrastructure, logger *slog.Logger, sender push.Sender) (*services, error) {
	dbPool := infra.dbPool
	redis := infra.redis

	txBeginner := database.NewTxBeginner(dbPool)
	milestoneService := milestoneusecase.New(milestonerepo.New(), txBeginner)

	firebaseVerifier, err := appfirebase.NewAuthVerifier(infra.firebaseApp)
	if err != nil {
		return nil, fmt.Errorf("firebase auth verifier: %w", err)
	}
	firebaseVerifier.WithLogger(logger)

	// Khatam
	khatamPlanRepo := khatamrepo.NewPlanRepository(dbPool)
	khatamScheduleRepo := khatamrepo.NewScheduleRepository(dbPool)
	khatamSessionRepo := khatamrepo.NewSessionRepository(dbPool)
	khatamService := khatamusecase.New(khatamPlanRepo, khatamScheduleRepo, khatamSessionRepo, txBeginner, redis).
		WithAnalyticsCache(adapter.NewAnalyticsCacheInvalidator(redis)).
		WithMilestoneRecorder(adapter.NewMilestoneRecorder(milestoneService)).
		WithLogger(logger)

	// Subscription (tier provider wired into khatam, analytics, recap, reminder)
	subscriptionRepo := subscriptionrepo.New(dbPool)
	subscriptionService := subscriptionusecase.New(subscriptionRepo, txBeginner, redis).WithLogger(logger)
	subscriptionService.WithStoreClients(buildStoreClients(cfg))
	subscriptionService.WithLegacyWebhookPayloadUserID(cfg.AllowWebhookPayloadUserID)
	subscriptionService.WithTrophyAwarder(milestoneService)
	tierProvider := adapter.NewSubscriptionTier(subscriptionService)
	khatamService.WithTierProvider(tierProvider)

	// Quran
	quranRepo := quranrepo.NewQuranRepository(dbPool)

	inspirationCategories, err := inspirationcatalog.Load()
	if err != nil {
		return nil, err
	}

	inspirationService := inspirationusecase.New(inspirationCategories, adapter.NewInspirationVerseReader(quranRepo))
	if err := inspirationService.ValidateCatalog(ctx); err != nil {
		return nil, err
	}
	// Repo grup dibangun di sini karena dipakai juga oleh jalur ayat grup di
	// bawah; variabelnya dipakai ulang saat merakit groupService dan group job.
	groupRepo := grouprepo.NewGroupRepository(dbPool)
	groupMemberRepo := grouprepo.NewMemberRepository(dbPool)
	groupRelaySlotRepo := grouprepo.NewRelaySlotRepository(dbPool)
	quranService := quranusecase.New(quranRepo, redis, adapter.NewQuranSchedule(khatamScheduleRepo)).
		WithRelaySlotReader(adapter.NewQuranRelaySlot(groupRelaySlotRepo, groupMemberRepo)).
		WithTafsirFetcher(tafsirfetch.New())

	// Auth
	userRepo := authrepo.NewUserRepository(dbPool)
	refreshRepo := authrepo.NewAuthRepository(dbPool)
	authService := authusecase.New(
		userRepo,
		refreshRepo,
		firebaseVerifier,
		redis,
		cfg.JWTSecret,
		cfg.AccessTokenTTL,
		cfg.RefreshTokenTTL,
	).WithLogger(logger)

	// Settings
	settingsService := settingsusecase.New(settingsrepo.NewSettingsRepository(dbPool)).
		WithTierProvider(tierProvider).
		WithAnalyticsCache(adapter.NewAnalyticsCacheInvalidator(redis))

	// Haid tracker and its H-day push. The plan seam is wired through adapters so
	// neither domain imports the other; the reminder push shares the FCM sender.
	deviceRepo := reminderrepo.NewDeviceRepository(dbPool)
	haidService := haidusecase.New(haidrepo.New(dbPool)).
		WithPlanFinisher(adapter.NewHaidPlanFinisher(khatamService)).
		WithPeriodLengthReader(settingsService).
		WithDeviceTokens(adapter.NewNotificationDevice(deviceRepo)).
		WithLanguageReader(settingsService).
		WithSender(sender).
		WithLogger(logger)
	khatamService.WithHaidState(adapter.NewKhatamHaidState(haidService))

	// User (timezone endpoint dedicated; kolom timezone ada di tabel users).
	// The same repository feeds habit date resolution so it honours users.timezone.
	timezoneRepo := userrepo.NewTimezoneRepository(dbPool)
	userService := userusecase.New(timezoneRepo)

	// Saved verses
	savedVerseService := savedverseusecase.New(savedverserepo.NewSavedVerseRepository(dbPool), redis)

	// Habit tracker (user habits + fixed 5-prayer checklist)
	habitService := habitusecase.New(habitrepo.NewRepository(dbPool), timezoneRepo)

	// Analytics
	analyticsRepo := analyticsrepo.NewAnalyticsRepository(dbPool)
	analyticsService := analyticsusecase.New(analyticsRepo, redis).
		WithPauseRangeReader(adapter.NewAnalyticsPauseRange(khatamPlanRepo)).
		WithTierProvider(tierProvider)

	// Calendar
	calendarRepo := calendarrepo.New(dbPool)
	calendarService := calendarusecase.New(calendarRepo)

	// Khatam Bareng (grup estafet)
	groupService := groupusecase.New(
		groupRepo,
		groupMemberRepo,
		groupRelaySlotRepo,
		grouprepo.NewSessionRepository(dbPool),
		grouprepo.NewInviteRepository(dbPool),
		grouprepo.NewUserSearchRepository(dbPool),
		grouprepo.NewHistoryRepository(dbPool),
		grouprepo.NewTxManager(txBeginner),
	).
		WithTierProvider(tierProvider).
		WithPersonalPlanManager(adapter.NewGroupPersonalPlan(khatamPlanRepo, khatamService, entitlement.NewResolver(tierProvider))).
		WithSessionRollup(analyticsRepo).
		WithAnalyticsCache(adapter.NewAnalyticsCacheInvalidator(redis)).
		WithLogger(logger)

	// Recap
	recapService := recapusecase.New(adapter.NewRecapDailyStats(analyticsRepo)).
		WithTierProvider(tierProvider).
		WithPauseRangeReader(adapter.NewRecapPauseRange(khatamPlanRepo)).
		WithScheduleReader(adapter.NewRecapScheduleSource(khatamScheduleRepo))

	// Reminder
	reminderPlanAdapter := adapter.NewReminderPlan(khatamPlanRepo, khatamScheduleRepo)
	reminderRepo := reminderrepo.NewReminderRepository(dbPool)
	reminderService := reminderusecase.New(
		reminderRepo,
		deviceRepo,
		reminderrepo.NewLogRepository(dbPool),
		redis,
		reminderPlanAdapter,
		reminderPlanAdapter,
	).WithTierProvider(tierProvider).WithDefaultSendHour(cfg.ReminderDefaultSendHour)

	// Notification
	notificationService := notificationusecase.New(
		notificationrepo.NewItemRepository(dbPool),
		notificationrepo.NewDailyVerseRepository(dbPool),
		notificationrepo.NewPreferencesRepository(dbPool),
		adapter.NewNotificationVersePool(quranRepo),
		adapter.NewNotificationDevice(deviceRepo),
		adapter.NewNotificationProgress(analyticsRepo),
		adapter.NewNotificationSchedule(reminderRepo),
	).
		WithActivePlanReader(adapter.NewNotificationPlan(khatamPlanRepo)).
		WithRecapReader(adapter.NewNotificationRecap(recapService)).
		WithTierProvider(tierProvider).
		WithLanguageReader(settingsService).
		WithSender(sender)

	// Cross-domain seam: khatam completions → notification achievements.
	khatamService.WithAchievementRecorder(adapter.NewNotificationAchievement(notificationService))

	// Cross-domain seam: billing state changes → entitlement push. The push is
	// sent after the webhook commits, so the app's follow-up read is never stale.
	subscriptionService.
		WithEntitlementNotifier(notificationService).
		WithSandboxNotifications(cfg.IAPNotifySandbox)

	// Cross-domain seam: group events → notification kelompok. Trigger inline
	// (join/completion) dan group job memakai seam yang sama (group-notifications.md
	// §12).
	groupService.WithGroupNotifier(adapter.NewNotificationGroup(notificationService))

	return &services{
		auth:         authService,
		khatam:       khatamService,
		group:        groupService,
		quran:        quranService,
		settings:     settingsService,
		savedVerse:   savedVerseService,
		habit:        habitService,
		analytics:    analyticsService,
		calendar:     calendarService,
		recap:        recapService,
		reminder:     reminderService,
		notification: notificationService,
		subscription: subscriptionService,
		user:         userService,
		milestone:    milestoneService,
		inspiration:  inspirationService,
		haid:         haidService,

		groupRepo:          groupRepo,
		groupMemberRepo:    groupMemberRepo,
		groupRelaySlotRepo: groupRelaySlotRepo,
	}, nil
}
