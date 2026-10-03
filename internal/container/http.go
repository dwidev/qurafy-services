package container

import (
	"log/slog"
	"net/http"
	"time"

	analyticshandler "qurafy-services/internal/analytics/handler"
	authhandler "qurafy-services/internal/auth/handler"
	appconfig "qurafy-services/internal/config"
	"qurafy-services/internal/httpserver"
	khatamhandler "qurafy-services/internal/khatam/handler"
	appmiddleware "qurafy-services/internal/middleware"
	notificationhandler "qurafy-services/internal/notification/handler"
	quranhandler "qurafy-services/internal/quran/handler"
	recaphandler "qurafy-services/internal/recap/handler"
	reminderhandler "qurafy-services/internal/reminder/handler"
	savedversehandler "qurafy-services/internal/savedverse/handler"
	settingshandler "qurafy-services/internal/settings/handler"
	subscriptionhandler "qurafy-services/internal/subscription/handler"
	"qurafy-services/internal/subscription/iap"
)

type handlers struct {
	auth         *authhandler.Handler
	khatam       *khatamhandler.Handler
	quran        *quranhandler.Handler
	settings     *settingshandler.Handler
	savedVerse   *savedversehandler.Handler
	analytics    *analyticshandler.Handler
	recap        *recaphandler.Handler
	reminder     *reminderhandler.Handler
	notification *notificationhandler.Handler
	subscription *subscriptionhandler.Handler
}

func buildHandlers(svc *services, verifier iap.Verifier, logger *slog.Logger) *handlers {
	return &handlers{
		auth:         authhandler.New(svc.auth),
		khatam:       khatamhandler.New(svc.khatam),
		quran:        quranhandler.New(svc.quran),
		settings:     settingshandler.New(svc.settings),
		savedVerse:   savedversehandler.New(svc.savedVerse),
		analytics:    analyticshandler.New(svc.analytics),
		recap:        recaphandler.New(svc.recap),
		reminder:     reminderhandler.New(svc.reminder),
		notification: notificationhandler.New(svc.notification),
		subscription: subscriptionhandler.New(svc.subscription, verifier, logger),
	}
}

// buildIAPVerifier assembles the purchase-notification verifier from config.
//
// It is the interim shared-secret guard: a provider with no secret stays
// unconfigured and its webhook is rejected. When the real store integrations
// land, only this constructor changes — the handler and service do not.
func buildIAPVerifier(cfg appconfig.Config) iap.Verifier {
	return iap.NewHMACVerifier(map[string]string{
		iap.ProviderPlayStore: cfg.PlayStoreWebhookSecret,
		iap.ProviderAppStore:  cfg.AppStoreWebhookSecret,
	})
}

func (c *Container) Router(logger *slog.Logger) http.Handler {
	return httpserver.NewRouter(logger, httpserver.Dependencies{
		DB:             c.DB,
		AuthReady:      c.authReady,
		Redis:          c.Redis,
		Auth:           c.handlers.auth,
		AuthMiddleware: appmiddleware.JWTAuth(c.svc.auth),
		RateLimiter:    appmiddleware.RateLimit(c.Redis, 60, time.Minute),
		BasicAuth:      appmiddleware.BasicAuth(c.cfg.BasicAuthUser, c.cfg.BasicAuthPassword),
		Khatam:         c.handlers.khatam,
		Quran:          c.handlers.quran,
		Settings:       c.handlers.settings,
		SavedVerse:     c.handlers.savedVerse,
		Analytics:      c.handlers.analytics,
		Recaps:         c.handlers.recap,
		Reminders:      c.handlers.reminder,
		Notifications:  c.handlers.notification,
		Subscriptions:  c.handlers.subscription,
	})
}
