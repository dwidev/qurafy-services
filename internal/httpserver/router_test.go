package httpserver

import (
	"context"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	grouphandler "qurafy-services/internal/group/handler"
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
