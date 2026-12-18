package container

import (
	"context"
	"log/slog"
	"net/http"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	analyticshandler "qurafy-services/internal/analytics/handler"
	authhandler "qurafy-services/internal/auth/handler"
	calendarhandler "qurafy-services/internal/calendar/handler"
	appconfig "qurafy-services/internal/config"
	grouphandler "qurafy-services/internal/group/handler"
	habithandler "qurafy-services/internal/habit/handler"
	haidhandler "qurafy-services/internal/haid/handler"
	"qurafy-services/internal/httpserver"
	inspirationhandler "qurafy-services/internal/inspiration/handler"
	khatamhandler "qurafy-services/internal/khatam/handler"
	appmiddleware "qurafy-services/internal/middleware"
	milestonehandler "qurafy-services/internal/milestone/handler"
	notificationhandler "qurafy-services/internal/notification/handler"
	quranhandler "qurafy-services/internal/quran/handler"
	quranhealth "qurafy-services/internal/quran/health"
	quranhealthhandler "qurafy-services/internal/quran/health/handler"
	recaphandler "qurafy-services/internal/recap/handler"
	reminderhandler "qurafy-services/internal/reminder/handler"
	savedversehandler "qurafy-services/internal/savedverse/handler"
	settingshandler "qurafy-services/internal/settings/handler"
	subscriptionhandler "qurafy-services/internal/subscription/handler"
	"qurafy-services/internal/subscription/iap"
	userhandler "qurafy-services/internal/user/handler"
)

type handlers struct {
	auth         *authhandler.Handler
	khatam       *khatamhandler.Handler
	group        *grouphandler.Handler
	quran        *quranhandler.Handler
	settings     *settingshandler.Handler
	savedVerse   *savedversehandler.Handler
	habit        *habithandler.Handler
	analytics    *analyticshandler.Handler
	calendar     *calendarhandler.Handler
	recap        *recaphandler.Handler
	reminder     *reminderhandler.Handler
	notification *notificationhandler.Handler
	subscription *subscriptionhandler.Handler
	user         *userhandler.Handler
	milestone    *milestonehandler.Handler
	inspiration  *inspirationhandler.Handler
	haid         *haidhandler.Handler
}

func buildHandlers(svc *services, verifier iap.Verifier, logger *slog.Logger) *handlers {
	return &handlers{
		auth:         authhandler.New(svc.auth),
		khatam:       khatamhandler.New(svc.khatam),
		group:        grouphandler.New(svc.group).WithLogger(logger),
		quran:        quranhandler.New(svc.quran),
		settings:     settingshandler.New(svc.settings),
		savedVerse:   savedversehandler.New(svc.savedVerse),
		habit:        habithandler.New(svc.habit),
		analytics:    analyticshandler.New(svc.analytics),
		calendar:     calendarhandler.New(svc.calendar),
		recap:        recaphandler.New(svc.recap),
		reminder:     reminderhandler.New(svc.reminder),
		notification: notificationhandler.New(svc.notification).WithLogger(logger),
		subscription: subscriptionhandler.New(svc.subscription, verifier, logger),
		user:         userhandler.New(svc.user),
		milestone:    milestonehandler.New(svc.milestone),
		inspiration:  inspirationhandler.New(svc.inspiration),
		haid:         haidhandler.New(svc.haid),
	}
}

// buildStoreClients assembles the per-provider receipt verifiers from config.
// A provider whose credentials are absent is left out of the map, so a verify
// for it is refused with PURCHASE_PROVIDER_UNAVAILABLE rather than trusted.
func buildStoreClients(cfg appconfig.Config) map[string]iap.StoreClient {
	clients := make(map[string]iap.StoreClient)

	if cfg.PlayPackageName != "" && cfg.PlayServiceAccountJSON != "" {
		client, err := iap.NewPlayClient(context.Background(), iap.PlayConfig{
			PackageName:        cfg.PlayPackageName,
			ServiceAccountJSON: []byte(cfg.PlayServiceAccountJSON),
		})
		if err == nil {
			clients[iap.ProviderPlayStore] = client
		}
	}

	if cfg.AppleBundleID != "" && cfg.AppleIssuerID != "" && cfg.AppleKeyID != "" && cfg.ApplePrivateKey != "" {
		client, err := iap.NewAppleClient(iap.AppleConfig{
			BundleID:      cfg.AppleBundleID,
			IssuerID:      cfg.AppleIssuerID,
			KeyID:         cfg.AppleKeyID,
			PrivateKeyPEM: []byte(cfg.ApplePrivateKey),
			Environment:   cfg.AppleEnvironment,
		})
		if err == nil {
			clients[iap.ProviderAppStore] = client
		}
	}

	return clients
}

// buildIAPVerifier assembles the webhook verifier from config.
//
// With the real stores wired, each provider gets the check its store uses:
// Google-signed OIDC for Play RTDN via Pub/Sub, and an Apple-authored JWS chain
// for App Store notifications. The interim HMAC guard is kept only when
// IAP_ALLOW_HMAC is set (development), so a deploy without store credentials can
// still exercise the endpoint locally without opening the door in production.
func buildIAPVerifier(cfg appconfig.Config) iap.Verifier {
	verifiers := make(map[string]iap.Verifier)

	if cfg.PlayPubSubAudience != "" && cfg.PlayPubSubServiceAccount != "" && cfg.PlayPackageName != "" {
		verifiers[iap.ProviderPlayStore] = iap.NewPlayOIDCVerifier(
			cfg.PlayPubSubAudience,
			cfg.PlayPackageName,
			cfg.PlayPubSubServiceAccount,
		)
	}

	if cfg.AppleRootCAsPEM != "" {
		if appleVerifier, err := iap.NewAppleNotificationVerifier([]byte(cfg.AppleRootCAsPEM), cfg.AppleBundleID); err == nil {
			verifiers[iap.ProviderAppStore] = appleVerifier
		}
	}

	if cfg.IAPAllowHMAC {
		hmac := iap.NewHMACVerifier(map[string]string{
			iap.ProviderPlayStore: cfg.PlayStoreWebhookSecret,
			iap.ProviderAppStore:  cfg.AppStoreWebhookSecret,
		})
		if _, ok := verifiers[iap.ProviderPlayStore]; !ok {
			verifiers[iap.ProviderPlayStore] = hmac
		}
		if _, ok := verifiers[iap.ProviderAppStore]; !ok {
			verifiers[iap.ProviderAppStore] = hmac
		}
	}

	return iap.NewMultiVerifier(verifiers)
}

// quranHealthHandler menyiapkan endpoint /healthz/quran bila sync quran
// diaktifkan di lingkungan ini. Kalau QURAN_DATA_ENABLED false, nil
// dikembalikan dan route-nya tidak didaftarkan sama sekali — lebih jelas
// daripada endpoint yang selalu menjawab "belum pernah sync" padahal sync
// memang tidak dijalankan di sini.
func quranHealthHandler(cfg appconfig.Config, pool *pgxpool.Pool) *quranhealthhandler.Handler {
	if !cfg.QuranDataEnabled {
		return nil
	}

	return quranhealthhandler.New(quranhealth.NewReader(pool, nil))
}

func (c *Container) Router(logger *slog.Logger) http.Handler {
	// Tag everything the HTTP surface logs with its component, mirroring the job
	// loggers. One field then separates request traffic from background work in
	// the shared stream.
	if logger != nil {
		logger = logger.With("component", "http")
	}

	return httpserver.NewRouter(logger, httpserver.Dependencies{
		DB:        c.DB,
		AuthReady: c.authReady,
		Redis:     c.Redis,
		Auth:      c.handlers.auth,
		OptionalAuthMiddleware: func(next http.Handler) http.Handler {
			return appmiddleware.OptionalAuth(c.svc.auth)(appmiddleware.LanguageForUser(c.svc.settings, next))
		},
		AuthMiddleware: func(next http.Handler) http.Handler {
			// Authentication first, then the stored-language fallback: the
			// fallback needs a principal to look up.
			return appmiddleware.JWTAuth(c.svc.auth)(appmiddleware.LanguageForUser(c.svc.settings, next))
		},
		RateLimiter: appmiddleware.RateLimitWithTrustedProxies(c.Redis, 60, time.Minute, c.cfg.TrustedProxies),
		// Limiter khusus /join: kode undangan 6 karakter (30 bit) harus dijaga
		// ketat dari brute-force, jauh di bawah batas umum 60/menit.
		JoinRateLimiter: appmiddleware.RateLimitWithTrustedProxies(c.Redis, 10, time.Minute, c.cfg.TrustedProxies),
		// Limiter fail-closed sebelum BasicAuth agar percobaan kredensial
		// aplikasi yang salah/brute-force tidak menjadi tebakan tanpa batas.
		BasicAuthLimiter: appmiddleware.RateLimitWithTrustedProxies(c.Redis, 120, time.Minute, c.cfg.TrustedProxies),
		BasicAuth:        appmiddleware.BasicAuth(c.cfg.BasicAuthUser, c.cfg.BasicAuthPassword),
		Khatam:           c.handlers.khatam,
		Group:            c.handlers.group,
		Quran:            c.handlers.quran,
		QuranHealth:      quranHealthHandler(c.cfg, c.DB),
		Settings:         c.handlers.settings,
		Inspiration:      c.handlers.inspiration,
		SavedVerse:       c.handlers.savedVerse,
		Habit:            c.handlers.habit,
		Analytics:        c.handlers.analytics,
		Calendar:         c.handlers.calendar,
		Recaps:           c.handlers.recap,
		Reminders:        c.handlers.reminder,
		Notifications:    c.handlers.notification,
		Subscriptions:    c.handlers.subscription,
		User:             c.handlers.user,
		Milestone:        c.handlers.milestone,
		Haid:             c.handlers.haid,
	})
}
