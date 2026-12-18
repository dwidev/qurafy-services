package httpserver

import (
	"log/slog"
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"

	analyticshandler "qurafy-services/internal/analytics/handler"
	authhandler "qurafy-services/internal/auth/handler"
	calendarhandler "qurafy-services/internal/calendar/handler"
	grouphandler "qurafy-services/internal/group/handler"
	habithandler "qurafy-services/internal/habit/handler"
	haidhandler "qurafy-services/internal/haid/handler"
	inspirationhandler "qurafy-services/internal/inspiration/handler"
	khatamhandler "qurafy-services/internal/khatam/handler"
	appmiddleware "qurafy-services/internal/middleware"
	milestonehandler "qurafy-services/internal/milestone/handler"
	notificationhandler "qurafy-services/internal/notification/handler"
	quranhandler "qurafy-services/internal/quran/handler"
	quranhealthhandler "qurafy-services/internal/quran/health/handler"
	recaphandler "qurafy-services/internal/recap/handler"
	reminderhandler "qurafy-services/internal/reminder/handler"
	savedversehandler "qurafy-services/internal/savedverse/handler"
	settingshandler "qurafy-services/internal/settings/handler"
	subscriptionhandler "qurafy-services/internal/subscription/handler"
	userhandler "qurafy-services/internal/user/handler"
	"qurafy-services/pkg/apperror"
	"qurafy-services/pkg/database"
	"qurafy-services/pkg/httpresponse"
	"qurafy-services/pkg/redis"
)

type Dependencies struct {
	DB database.Pinger
	// AuthReady reports whether the Firebase Auth client was built at startup.
	// Firebase has no cheap liveness call, so readiness reflects the fact that
	// token verification can run, not a per-request network round trip.
	AuthReady      func() error
	Redis          redis.Pinger
	Auth           *authhandler.Handler
	AuthMiddleware func(http.Handler) http.Handler
	Khatam         *khatamhandler.Handler
	Group          *grouphandler.Handler
	Quran          *quranhandler.Handler
	Inspiration    *inspirationhandler.Handler
	Haid           *haidhandler.Handler
	// OptionalAuthMiddleware parses a Bearer token when present but never
	// rejects a request; public content uses it for the language fallback.
	OptionalAuthMiddleware func(http.Handler) http.Handler
	// QuranHealth melaporkan kesegaran data Content Sync. Boleh nil kalau
	// sync tidak dijalankan di lingkungan ini; route-nya lalu tidak didaftarkan.
	QuranHealth   *quranhealthhandler.Handler
	Settings      *settingshandler.Handler
	SavedVerse    *savedversehandler.Handler
	Habit         *habithandler.Handler
	Analytics     *analyticshandler.Handler
	Calendar      *calendarhandler.Handler
	Recaps        *recaphandler.Handler
	Reminders     *reminderhandler.Handler
	Notifications *notificationhandler.Handler
	Subscriptions *subscriptionhandler.Handler
	User          *userhandler.Handler
	Milestone     *milestonehandler.Handler
	RateLimiter   func(http.Handler) http.Handler
	// JoinRateLimiter is a stricter limiter on POST /khatam/groups/join. The
	// display code is short (6 chars, 30 bits), so brute-forcing it must be
	// throttled far below the general limit.
	JoinRateLimiter func(http.Handler) http.Handler
	// BasicAuthLimiter runs before BasicAuth on every /api/v1 request so bad
	// app credentials cannot be brute-forced without a ceiling.
	BasicAuthLimiter func(http.Handler) http.Handler
	BasicAuth        func(http.Handler) http.Handler
}

func NewRouter(logger *slog.Logger, dependencies Dependencies) http.Handler {
	router := chi.NewRouter()
	router.Use(middleware.RequestID)
	router.Use(appmiddleware.RequestIDHeader)
	router.Use(appmiddleware.Timezone)
	router.Use(appmiddleware.Language)
	router.Use(appmiddleware.RequestLogger(logger))
	router.Use(appmiddleware.Recoverer(logger))
	// Inside the recoverer: http.TimeoutHandler re-panics an abandoned handler's
	// panic in the request goroutine, so the recoverer must sit outside it.
	router.Use(appmiddleware.Timeout(appmiddleware.RequestTimeout))
	// Cap every request body once, globally, rather than at each decode site: a
	// new handler cannot then forget the limit. The one handler that already had
	// a limit keeps its own, which is tighter and does not depend on this.
	router.Use(appmiddleware.LimitBody)

	router.Get("/healthz", func(w http.ResponseWriter, _ *http.Request) {
		httpresponse.JSON(w, http.StatusOK, map[string]string{"status": "ok"})
	})

	// Kesegaran data quran dipisah dari /healthz: /healthz dipakai load
	// balancer dan harus tetap cepat serta sederhana, sedangkan endpoint ini
	// menyentuh database dan kode statusnya dipakai untuk memicu alarm.
	if dependencies.QuranHealth != nil {
		router.Get("/healthz/quran", dependencies.QuranHealth.Status)
	}

	router.Get("/readyz", func(w http.ResponseWriter, request *http.Request) {
		if err := dependencies.DB.Ping(request.Context()); err != nil {
			httpresponse.AppError(w, apperror.ErrDatabaseUnavailable, request.Context())
			return
		}
		if err := dependencies.Redis.Ping(request.Context()); err != nil {
			httpresponse.AppError(w, apperror.ErrRedisUnavailable, request.Context())
			return
		}
		if dependencies.AuthReady != nil {
			if err := dependencies.AuthReady(); err != nil {
				httpresponse.AppError(w, apperror.ErrGoogleTokenInvalid, request.Context())
				return
			}
		}
		httpresponse.JSON(w, http.StatusOK, map[string]string{"status": "ready"})
	})

	// Store webhooks are called by the store, not by the app, so they must sit
	// outside the app-credential gate below: Pub/Sub push only carries the OIDC
	// bearer, and putting the route inside the BasicAuth group rejected every
	// notification with 401 before the verifier could check it. The verifier is
	// the authentication here. It is still rate limited: verification runs a
	// certificate chain and an ECDSA check per request, so an unauthenticated
	// flood is a CPU cost even though no request can be trusted.
	router.With(dependencies.RateLimiter).
		Post("/api/v1/subscriptions/webhook/{provider}", dependencies.Subscriptions.Webhook)

	router.Route("/api/v1", func(api chi.Router) {
		if dependencies.BasicAuthLimiter != nil {
			api.Use(dependencies.BasicAuthLimiter)
		}
		api.Use(dependencies.BasicAuth)

		api.Route("/auth", func(auth chi.Router) {
			auth.Use(dependencies.RateLimiter)

			auth.Post("/google", dependencies.Auth.Google)
			auth.Post("/refresh", dependencies.Auth.Refresh)
			auth.With(dependencies.AuthMiddleware).Post("/logout", dependencies.Auth.Logout)
		})

		api.Route("/me", func(me chi.Router) {
			me.Use(dependencies.AuthMiddleware)
			me.Get("/entitlements", dependencies.Subscriptions.Entitlements)
			me.Get("/subscriptions/history", dependencies.Subscriptions.SubscriptionHistory)
			me.With(dependencies.RateLimiter).Post("/entitlements/acknowledge", dependencies.Subscriptions.AcknowledgeEntitlements)
			me.Get("/timezone", dependencies.User.GetTimezone)
			me.Get("/haid/periods", dependencies.Haid.List)
			me.Get("/haid/summary", dependencies.Haid.Summary)
			me.With(dependencies.RateLimiter).Post("/haid/periods", dependencies.Haid.Create)
			me.With(dependencies.RateLimiter).Patch("/haid/periods/{id}", dependencies.Haid.Update)
			me.With(dependencies.RateLimiter).Delete("/haid/periods/{id}", dependencies.Haid.Delete)
			me.With(dependencies.RateLimiter).Put("/timezone", dependencies.User.UpdateTimezone)
			me.With(dependencies.RateLimiter).Delete("/", dependencies.Auth.DeleteAccount)
		})

		api.Route("/subscriptions", func(subs chi.Router) {
			// The catalogue is safe to read once signed in; prices come from the
			// store SDK on the client.
			subs.With(dependencies.AuthMiddleware).Get("/plans", dependencies.Subscriptions.Plans)

			// Verifying a purchase writes an entitlement, so it needs a session
			// and a rate limit: a weak limit keeps someone from hammering the
			// store through us with guessed tokens.
			subs.With(dependencies.AuthMiddleware, dependencies.RateLimiter).
				Post("/verify", dependencies.Subscriptions.Verify)
		})

		api.Route("/tracker/khatam", func(khatam chi.Router) {
			khatam.Use(dependencies.AuthMiddleware)

			// Rute tulis dan rute mahal diberi limiter: membuat plan men-generate
			// seluruh jadwal, regenerate membangunnya ulang, dan mencatat sesi
			// menulis rollup analytics. Limiter mengenali pemanggil lewat sesi,
			// jadi batasnya per pengguna, bukan per alamat.
			khatam.With(dependencies.RateLimiter).Post("/plans", dependencies.Khatam.CreatePlan)
			khatam.Get("/plans/active", dependencies.Khatam.ActivePlan)
			khatam.Get("/plans/archive/export", dependencies.Khatam.ExportArchives)
			khatam.Get("/plans", dependencies.Khatam.ListArchives)
			khatam.Get("/plans/{id}/archive/share", dependencies.Khatam.ArchiveShareSummary)
			khatam.Get("/plans/{id}/archive", dependencies.Khatam.Archive)
			khatam.Get("/plans/{id}", dependencies.Khatam.Detail)
			khatam.Get("/plans/{id}/schedules", dependencies.Khatam.Schedules)
			khatam.Get("/plans/{id}/overview", dependencies.Khatam.Overview)
			khatam.Get("/today", dependencies.Khatam.Today)
			khatam.Get("/schedules/{id}/sessions", dependencies.Khatam.Sessions)
			khatam.Get("/schedules/{id}/share", dependencies.Khatam.ScheduleShareSummary)
			khatam.With(dependencies.RateLimiter).Post("/schedules/{id}/sessions", dependencies.Khatam.CreateSession)
			khatam.With(dependencies.RateLimiter).Post("/schedules/{id}/complete", dependencies.Khatam.Complete)
			khatam.With(dependencies.RateLimiter).Post("/plans/{id}/regenerate", dependencies.Khatam.Regenerate)
			khatam.With(dependencies.RateLimiter).Post("/plans/{id}/cancel", dependencies.Khatam.Cancel)
			khatam.With(dependencies.RateLimiter).Post("/plans/{id}/pause", dependencies.Khatam.Pause)
			khatam.With(dependencies.RateLimiter).Post("/plans/{id}/resume", dependencies.Khatam.Resume)
		})

		// Khatam Bareng — kelompok khatam estafet. Prefix dari
		// docs/features/khatam-group.md §6. Literal "me", "history", "join",
		// "user-search", "invitations" didaftarkan sebelum "/{groupId}" agar chi
		// tidak salah mencocokkannya sebagai id grup.
		api.Route("/khatam/groups", func(groups chi.Router) {
			groups.Use(dependencies.AuthMiddleware)
			groups.Use(dependencies.RateLimiter)

			groups.Get("/me", dependencies.Group.Me)
			groups.Get("/history", dependencies.Group.History)
			groups.Get("/history/{groupId}", dependencies.Group.HistoryDetail)
			groups.Get("/user-search", dependencies.Group.UserSearch)
			groups.Get("/invitations", dependencies.Group.Invitations)
			// /join menerima kode 6 karakter (30 bit): diberi limiter lebih
			// ketat agar tidak bisa disapu brute-force.
			groups.With(dependencies.JoinRateLimiter).Post("/join", dependencies.Group.Join)

			groups.Post("/", dependencies.Group.Create)
			groups.Get("/{groupId}", dependencies.Group.Detail)
			groups.Get("/{groupId}/relay-slots", dependencies.Group.RelaySlots)
			groups.Post("/{groupId}/start", dependencies.Group.Start)
			groups.Post("/{groupId}/relay-slots/{slotId}/take", dependencies.Group.TakeSlot)
			groups.Get("/{groupId}/relay-slots/{slotId}/sessions", dependencies.Group.SlotSessionHistory)
			groups.Get("/{groupId}/relay-slots/{slotId}/share", dependencies.Group.SlotShareSummary)
			groups.Post("/{groupId}/relay-slots/regenerate", dependencies.Group.RegenerateRelay)
			groups.Get("/{groupId}/invite", dependencies.Group.InviteInfo)
			groups.Post("/{groupId}/invite/close", dependencies.Group.CloseInvite)
			groups.Post("/{groupId}/invite/reopen", dependencies.Group.ReopenInvite)
			groups.Post("/{groupId}/invitations/accept", dependencies.Group.AcceptInvitation)
			groups.Post("/{groupId}/invitations/reject", dependencies.Group.RejectInvitation)
			groups.Patch("/{groupId}", dependencies.Group.UpdateSettings)
			groups.Put("/{groupId}/privacy", dependencies.Group.UpdatePrivacy)
			groups.Delete("/{groupId}/membership", dependencies.Group.Leave)
			groups.Delete("/{groupId}", dependencies.Group.Delete)
			groups.Post("/{groupId}/restore", dependencies.Group.Restore)
			groups.Get("/{groupId}/analytics", dependencies.Group.Analytics)
			groups.Get("/{groupId}/analytics/relay/{userId}", dependencies.Group.MemberRelayAnalytics)
			groups.Post("/{groupId}/sessions", dependencies.Group.CreateSession)
		})

		api.Route("/quran", func(quran chi.Router) {
			// The content routes are public and read-only, so they carry no
			// session check; the general limiter still applies so a public read
			// path cannot be used to hammer the database for free.
			quran.Use(dependencies.RateLimiter)

			quran.Get("/metadata", dependencies.Quran.Metadata)
			quran.Get("/chapters", dependencies.Quran.Chapters)
			quran.Get("/chapters/{chapter}/verses", dependencies.Quran.VersesByChapter)
			quran.Get("/juz/{juz}/verses", dependencies.Quran.VersesByJuz)
			quran.With(dependencies.AuthMiddleware).Get("/schedules/{id}/verses", dependencies.Quran.VersesBySchedule)
			quran.With(dependencies.AuthMiddleware).Get("/groups/{groupId}/relay-slots/{slotId}/verses", dependencies.Quran.VersesByRelaySlot)
			quran.Get("/recitations", dependencies.Quran.Recitations)
			quran.Get("/recitations/{recitationId}/chapters", dependencies.Quran.ReciterChapters)
			quran.Get("/recitations/{recitationId}/chapters/{chapter}", dependencies.Quran.ChapterRecitation)
			quran.Get("/recitations/{recitationId}/verses/{verseKey}", dependencies.Quran.AyahRecitation)
			quran.Get("/pages/{page}", dependencies.Quran.MushafPage)
			quran.Get("/tafsirs/{verseKey}", dependencies.Quran.Tafsir)
		})

		api.Route("/inspiration", func(inspiration chi.Router) {
			// Public read-only content, same posture as the Quran routes. The
			// optional session is only used to pick the stored language.
			inspiration.Use(dependencies.RateLimiter)
			if dependencies.OptionalAuthMiddleware != nil {
				inspiration.Use(dependencies.OptionalAuthMiddleware)
			}

			inspiration.Get("/categories", dependencies.Inspiration.Categories)
			inspiration.Get("/categories/{slug}", dependencies.Inspiration.Category)
		})

		api.Route("/settings", func(settings chi.Router) {
			settings.Use(dependencies.AuthMiddleware)

			settings.Get("/", dependencies.Settings.Get)
			settings.With(dependencies.RateLimiter).Patch("/", dependencies.Settings.Update)
		})

		api.Route("/saved-verses", func(savedVerses chi.Router) {
			savedVerses.Use(dependencies.AuthMiddleware)

			// Baca tidak dibatasi; yang menulis diberi limiter supaya jalur tulis
			// tidak bisa dibanjiri.
			savedVerses.Get("/", dependencies.SavedVerse.List)
			savedVerses.With(dependencies.RateLimiter).Delete("/", dependencies.SavedVerse.Delete)
			savedVerses.With(dependencies.RateLimiter).Post("/favorite", dependencies.SavedVerse.ToggleFavorite)
			savedVerses.With(dependencies.RateLimiter).Post("/bookmark", dependencies.SavedVerse.CreateBookmark)
			savedVerses.With(dependencies.RateLimiter).Patch("/bookmark/{id}", dependencies.SavedVerse.UpdateBookmarkNote)
			savedVerses.With(dependencies.RateLimiter).Delete("/{id}", dependencies.SavedVerse.Delete)
			savedVerses.Get("/status", dependencies.SavedVerse.Status)
		})

		api.Route("/habits", func(habits chi.Router) {
			habits.Use(dependencies.AuthMiddleware)

			// Literal "prayers" routes are registered before "/{id}" so chi does
			// not read "prayers" as a habit id.
			habits.Get("/", dependencies.Habit.Dashboard)
			habits.With(dependencies.RateLimiter).Post("/", dependencies.Habit.Create)
			habits.Get("/prayers", dependencies.Habit.ListPrayers)
			habits.With(dependencies.RateLimiter).Put("/prayers/{prayerKey}/entries/{date}", dependencies.Habit.SetPrayerDone)
			habits.With(dependencies.RateLimiter).Patch("/{id}", dependencies.Habit.Update)
			habits.With(dependencies.RateLimiter).Delete("/{id}", dependencies.Habit.Delete)
			habits.With(dependencies.RateLimiter).Put("/{id}/entries/{date}", dependencies.Habit.SetEntry)
			habits.Get("/{id}/entries", dependencies.Habit.ListEntries)
		})

		// Milestone selalu Free: jangan pasang tier gate di sini.
		if dependencies.Milestone != nil {
			api.Route("/milestones", func(milestones chi.Router) {
				milestones.Use(dependencies.AuthMiddleware)

				milestones.Get("/", dependencies.Milestone.Get)
			})
		}

		api.Route("/analytics", func(analytics chi.Router) {
			analytics.Use(dependencies.AuthMiddleware)

			analytics.Get("/", dependencies.Analytics.GetAnalytics)
		})

		api.Route("/calendar", func(calendar chi.Router) {
			calendar.Use(dependencies.AuthMiddleware)

			calendar.Get("/", dependencies.Calendar.GetCalendar)
			calendar.Get("/day", dependencies.Calendar.GetDay)
			calendar.Get("/week", dependencies.Calendar.GetWeek)
		})

		api.Route("/recaps", func(recaps chi.Router) {
			recaps.Use(dependencies.AuthMiddleware)

			// Recap mingguan mengagregasi data; limiter menjaga perhitungan ini
			// tidak dipanggil berulang dalam waktu singkat.
			recaps.With(dependencies.RateLimiter).Get("/weekly", dependencies.Recaps.GetWeeklyRecap)
		})

		api.Route("/reminders", func(reminders chi.Router) {
			reminders.Use(dependencies.AuthMiddleware)

			reminders.Get("/", dependencies.Reminders.Get)
			reminders.With(dependencies.RateLimiter).Patch("/", dependencies.Reminders.Update)
			reminders.With(dependencies.RateLimiter).Post("/disable", dependencies.Reminders.Disable)
			reminders.With(dependencies.RateLimiter).Post("/devices", dependencies.Reminders.RegisterDevice)
			reminders.With(dependencies.RateLimiter).Delete("/devices", dependencies.Reminders.UnregisterDevice)
			// "opened" ditulis setiap kali pengguna membuka notifikasi, jadi ia
			// paling mudah terpanggil beruntun; limiter menahannya.
			reminders.With(dependencies.RateLimiter).Post("/{id}/opened", dependencies.Reminders.RecordOpen)
		})

		api.Route("/notifications", func(notifications chi.Router) {
			notifications.Use(dependencies.AuthMiddleware)

			// The literal paths are registered before "/{id}" so chi does not
			// match "preferences" and "unread-count" as ids. The same hazard is
			// already handled for "/saved-verses/status".
			notifications.Get("/", dependencies.Notifications.Get)
			notifications.Get("/unread-count", dependencies.Notifications.UnreadCount)
			notifications.Get("/preferences", dependencies.Notifications.GetPreferences)
			notifications.Patch("/preferences", dependencies.Notifications.UpdatePreferences)
			notifications.Post("/read-all", dependencies.Notifications.ReadAll)
			notifications.Patch("/{id}", dependencies.Notifications.Update)
		})
	})

	return router
}
