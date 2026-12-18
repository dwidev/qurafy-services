package httpserver

import (
	"context"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	grouphandler "qurafy-services/internal/group/handler"
	khatamhandler "qurafy-services/internal/khatam/handler"
	milestonehandler "qurafy-services/internal/milestone/handler"
	recaphandler "qurafy-services/internal/recap/handler"
	reminderhandler "qurafy-services/internal/reminder/handler"
	savedversehandler "qurafy-services/internal/savedverse/handler"
	settingshandler "qurafy-services/internal/settings/handler"
	"qurafy-services/pkg/database"
	"qurafy-services/pkg/redis"
)

type okPinger struct{}

func (okPinger) Ping(context.Context) error { return nil }

// TestGroupRoutesAreRegistered memastikan 19 endpoint Khatam Bareng terdaftar
// dengan path yang benar. Sebuah route yang ada menjawab lewat middleware auth
// (401); route yang tidak ada menjawab 404, sehingga keduanya bisa dibedakan
// tanpa menyalakan service.
func TestGroupRoutesAreRegistered(t *testing.T) {
	router := NewRouter(slog.Default(), Dependencies{
		DB:              okPinger{},
		Redis:           okPinger{},
		Group:           grouphandler.New(nil),
		AuthMiddleware:  rejectAuth,
		RateLimiter:     passthrough,
		JoinRateLimiter: passthrough,
		BasicAuth:       passthrough,
	})

	// Path literal harus dipetakan ke handler-nya sendiri, bukan tertukar
	// sebagai {groupId}. Semuanya harus lolos routing (bukan 404).
	literal := []struct {
		method string
		path   string
	}{
		{http.MethodGet, "/api/v1/khatam/groups/me"},
		{http.MethodGet, "/api/v1/khatam/groups/history"},
		{http.MethodGet, "/api/v1/khatam/groups/history/grp-1"},
		{http.MethodGet, "/api/v1/khatam/groups/user-search"},
		{http.MethodGet, "/api/v1/khatam/groups/invitations"},
		{http.MethodPost, "/api/v1/khatam/groups/join"},
	}

	for _, route := range literal {
		request := httptest.NewRequest(route.method, route.path, nil)
		response := httptest.NewRecorder()
		router.ServeHTTP(response, request)

		if response.Code == http.StatusNotFound {
			t.Errorf("%s %s: 404, route tidak terdaftar", route.method, route.path)
		}
	}

	// Path ber-id harus terdaftar juga (bukan 404).
	withParams := []struct {
		method string
		path   string
	}{
		{http.MethodPost, "/api/v1/khatam/groups"},
		{http.MethodGet, "/api/v1/khatam/groups/grp-1"},
		{http.MethodGet, "/api/v1/khatam/groups/grp-1/relay-slots"},
		{http.MethodPost, "/api/v1/khatam/groups/grp-1/start"},
		{http.MethodPost, "/api/v1/khatam/groups/grp-1/relay-slots/slot-1/take"},
		{http.MethodGet, "/api/v1/khatam/groups/grp-1/relay-slots/slot-1/sessions"},
		{http.MethodGet, "/api/v1/khatam/groups/grp-1/relay-slots/slot-1/share"},
		{http.MethodPost, "/api/v1/khatam/groups/grp-1/relay-slots/regenerate"},
		{http.MethodGet, "/api/v1/khatam/groups/grp-1/invite"},
		{http.MethodPost, "/api/v1/khatam/groups/grp-1/invite/close"},
		{http.MethodPost, "/api/v1/khatam/groups/grp-1/invite/reopen"},
		{http.MethodPost, "/api/v1/khatam/groups/grp-1/invitations/accept"},
		{http.MethodPost, "/api/v1/khatam/groups/grp-1/invitations/reject"},
		{http.MethodPatch, "/api/v1/khatam/groups/grp-1"},
		{http.MethodPut, "/api/v1/khatam/groups/grp-1/privacy"},
		{http.MethodDelete, "/api/v1/khatam/groups/grp-1/membership"},
		{http.MethodDelete, "/api/v1/khatam/groups/grp-1"},
		{http.MethodPost, "/api/v1/khatam/groups/grp-1/restore"},
		{http.MethodGet, "/api/v1/khatam/groups/grp-1/analytics"},
	}

	for _, route := range withParams {
		target := route.path
		if route.method == http.MethodPost && strings.HasSuffix(target, "/groups") {
			target += "/"
		}
		request := httptest.NewRequest(route.method, target, nil)
		response := httptest.NewRecorder()
		router.ServeHTTP(response, request)

		if response.Code == http.StatusNotFound {
			t.Errorf("%s %s: 404, route tidak terdaftar", route.method, target)
		}
	}
}

func TestMilestoneRouteIsRegistered(t *testing.T) {
	router := NewRouter(slog.Default(), Dependencies{
		DB:              okPinger{},
		Redis:           okPinger{},
		Milestone:       milestonehandler.New(nil),
		AuthMiddleware:  rejectAuth,
		RateLimiter:     passthrough,
		JoinRateLimiter: passthrough,
		BasicAuth:       passthrough,
	})

	request := httptest.NewRequest(http.MethodGet, "/api/v1/milestones", nil)
	response := httptest.NewRecorder()
	router.ServeHTTP(response, request)

	if response.Code == http.StatusNotFound {
		t.Fatal("GET /api/v1/milestones: 404, route tidak terdaftar")
	}
}

// rejectAuth meniru JWTAuth tanpa sesi: menolak 401.
func rejectAuth(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
	})
}

// countingLimiter records how many times it was applied, then short-circuits
// with 200 so the handler is never reached. The route under test may need a
// fully wired service, which this test does not build; the limiter hit is what
// the test asserts on.
type countingLimiter struct{ applied int }

func (c *countingLimiter) middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		c.applied++
		w.WriteHeader(http.StatusOK)
	})
}

// TestStoreWebhookBypassesAppCredentials guards the RTDN path: a Pub/Sub push
// carries only its OIDC bearer, so a webhook behind the app-credential gate
// would answer 401 before the verifier ever saw the token.
func TestStoreWebhookBypassesAppCredentials(t *testing.T) {
	limiter := &countingLimiter{}

	router := NewRouter(slog.Default(), Dependencies{
		DB:              okPinger{},
		Redis:           okPinger{},
		AuthMiddleware:  rejectAuth,
		RateLimiter:     limiter.middleware,
		JoinRateLimiter: passthrough,
		BasicAuth:       rejectAuth,
	})

	webhook := httptest.NewRequest(http.MethodPost, "/api/v1/subscriptions/webhook/play_store", nil)
	webhookResponse := httptest.NewRecorder()
	router.ServeHTTP(webhookResponse, webhook)

	if webhookResponse.Code != http.StatusOK {
		t.Fatalf("POST webhook responded %d, want %d; the store callback must not require app credentials",
			webhookResponse.Code, http.StatusOK)
	}

	appRoute := httptest.NewRequest(http.MethodGet, "/api/v1/subscriptions/plans", nil)
	appResponse := httptest.NewRecorder()
	router.ServeHTTP(appResponse, appRoute)

	if appResponse.Code != http.StatusUnauthorized {
		t.Fatalf("GET /subscriptions/plans responded %d, want %d; app routes must still require credentials",
			appResponse.Code, http.StatusUnauthorized)
	}
}

// TestPublicRoutesAreRateLimited guards that the unauthenticated, potentially
// expensive routes carry the general limiter. The webhook runs a certificate
// chain and an ECDSA check per request; the Quran content routes are open. Both
// must be throttled so neither is a free denial-of-service surface.
func TestPublicRoutesAreRateLimited(t *testing.T) {
	cases := []struct {
		name   string
		method string
		path   string
	}{
		{"webhook", http.MethodPost, "/api/v1/subscriptions/webhook/app_store"},
		{"quran metadata", http.MethodGet, "/api/v1/quran/metadata"},
		{"quran chapters", http.MethodGet, "/api/v1/quran/chapters"},
		{"quran reciter chapters", http.MethodGet, "/api/v1/quran/recitations/7/chapters"},
		{"quran tafsirs", http.MethodGet, "/api/v1/quran/tafsirs/1:1"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			limiter := &countingLimiter{}
			joinLimiter := &countingLimiter{}

			router := NewRouter(slog.Default(), Dependencies{
				DB:              okPinger{},
				Redis:           okPinger{},
				Group:           grouphandler.New(nil),
				AuthMiddleware:  rejectAuth,
				RateLimiter:     limiter.middleware,
				JoinRateLimiter: joinLimiter.middleware,
				BasicAuth:       passthrough,
			})

			request := httptest.NewRequest(tc.method, tc.path, nil)
			router.ServeHTTP(httptest.NewRecorder(), request)

			if limiter.applied == 0 {
				t.Errorf("%s %s did not pass through the rate limiter", tc.method, tc.path)
			}
		})
	}
}

// TestWriteRoutesAreRateLimited guards that the authenticated routes that write
// or compute are throttled, not just the public ones. A write path that is only
// behind auth is still reachable by any signed-in account, so it must not be a
// free way to hammer the database. Auth is passed through here so the limiter
// itself is what the request reaches.
func TestWriteRoutesAreRateLimited(t *testing.T) {
	cases := []struct {
		name   string
		method string
		path   string
	}{
		{"create plan", http.MethodPost, "/api/v1/tracker/khatam/plans"},
		{"regenerate plan", http.MethodPost, "/api/v1/tracker/khatam/plans/plan-1/regenerate"},
		{"cancel plan", http.MethodPost, "/api/v1/tracker/khatam/plans/plan-1/cancel"},
		{"record session", http.MethodPost, "/api/v1/tracker/khatam/schedules/sch-1/sessions"},
		{"weekly recap", http.MethodGet, "/api/v1/recaps/weekly"},
		{"toggle favorite", http.MethodPost, "/api/v1/saved-verses/favorite"},
		{"create bookmark", http.MethodPost, "/api/v1/saved-verses/bookmark"},
		{"update bookmark note", http.MethodPatch, "/api/v1/saved-verses/bookmark/bm-1"},
		{"update reminders", http.MethodPatch, "/api/v1/reminders"},
		{"record reminder open", http.MethodPost, "/api/v1/reminders/rem-1/opened"},
		{"unregister device", http.MethodDelete, "/api/v1/reminders/devices"},
		{"delete account", http.MethodDelete, "/api/v1/me?confirm=true"},
		{"update settings", http.MethodPatch, "/api/v1/settings"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			limiter := &countingLimiter{}

			router := NewRouter(slog.Default(), Dependencies{
				DB:              okPinger{},
				Redis:           okPinger{},
				Khatam:          khatamhandler.New(nil),
				SavedVerse:      savedversehandler.New(nil),
				Recaps:          recaphandler.New(nil),
				Reminders:       reminderhandler.New(nil),
				Settings:        settingshandler.New(nil),
				AuthMiddleware:  passthrough,
				RateLimiter:     limiter.middleware,
				JoinRateLimiter: passthrough,
				BasicAuth:       passthrough,
			})

			request := httptest.NewRequest(tc.method, tc.path, nil)
			router.ServeHTTP(httptest.NewRecorder(), request)

			if limiter.applied == 0 {
				t.Errorf("%s %s did not pass through the rate limiter", tc.method, tc.path)
			}
		})
	}
}

// passthrough meniru BasicAuth yang lolos.
func passthrough(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		next.ServeHTTP(w, r)
	})
}

var (
	_ database.Pinger = okPinger{}
	_ redis.Pinger    = okPinger{}
)

type recordingPassthrough struct{ applied int }

func (r *recordingPassthrough) middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		r.applied++
		next.ServeHTTP(w, req)
	})
}

func TestAPIRoutesRateLimitBeforeBasicAuth(t *testing.T) {
	limiter := &recordingPassthrough{}
	router := NewRouter(slog.Default(), Dependencies{
		DB:               okPinger{},
		Redis:            okPinger{},
		AuthMiddleware:   rejectAuth,
		RateLimiter:      passthrough,
		JoinRateLimiter:  passthrough,
		BasicAuthLimiter: limiter.middleware,
		BasicAuth:        rejectAuth,
	})

	request := httptest.NewRequest(http.MethodGet, "/api/v1/settings", nil)
	response := httptest.NewRecorder()
	router.ServeHTTP(response, request)

	if limiter.applied != 1 {
		t.Fatalf("BasicAuthLimiter applied = %d, want 1", limiter.applied)
	}
	if response.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d, want 401 from BasicAuth after limiter", response.Code)
	}
}
