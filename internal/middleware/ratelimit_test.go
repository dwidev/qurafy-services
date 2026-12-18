package middleware_test

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"qurafy-services/internal/middleware"
	redispkg "qurafy-services/pkg/redis"
)

type brokenStore struct{}

func (brokenStore) Ping(_ context.Context) error { return errors.New("redis down") }
func (brokenStore) Get(_ context.Context, _ string) (string, bool, error) {
	return "", false, errors.New("redis down")
}
func (brokenStore) Set(_ context.Context, _ string, _ any, _ time.Duration) error {
	return errors.New("redis down")
}
func (brokenStore) Exists(_ context.Context, _ string) (bool, error) {
	return false, errors.New("redis down")
}
func (brokenStore) Incr(_ context.Context, _ string, _ time.Duration) (int64, error) {
	return 0, errors.New("redis down")
}
func (brokenStore) Del(_ context.Context, _ ...string) error     { return errors.New("redis down") }
func (brokenStore) DelPattern(_ context.Context, _ string) error { return errors.New("redis down") }

var _ redispkg.Store = brokenStore{}

func TestRateLimit_RedisError_FallsBackToMemory(t *testing.T) {
	// limit 2 per window, so request 3 and 4 must be rejected.
	handler := middleware.RateLimit(brokenStore{}, 2, time.Minute)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))

	makeReq := func() *httptest.ResponseRecorder {
		rr := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, "/test", nil)
		req.RemoteAddr = "1.2.3.4:1234"
		handler.ServeHTTP(rr, req)
		_ = rr.Result().Body.Close()
		return rr
	}

	if makeReq().Code != http.StatusOK {
		t.Fatal("request 1 should pass")
	}
	if makeReq().Code != http.StatusOK {
		t.Fatal("request 2 should pass")
	}
	if makeReq().Code != http.StatusTooManyRequests {
		t.Fatalf("request 3 should be rate limited, got %d", makeReq().Code)
	}
}

func TestRateLimit_AllowsRequestsUnderLimit(t *testing.T) {
	store := &countingStore{counter: make(map[string]int64)}
	handler := middleware.RateLimit(store, 2, time.Minute)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))

	rr := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/test", nil)
	req.RemoteAddr = "1.2.3.4:1234"
	handler.ServeHTTP(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rr.Code)
	}
}

type countingStore struct {
	counter map[string]int64
}

func (c *countingStore) Ping(_ context.Context) error                                  { return nil }
func (c *countingStore) Get(_ context.Context, _ string) (string, bool, error)         { return "", false, nil }
func (c *countingStore) Set(_ context.Context, _ string, _ any, _ time.Duration) error { return nil }
func (c *countingStore) Exists(_ context.Context, _ string) (bool, error)              { return false, nil }
func (c *countingStore) Incr(_ context.Context, key string, _ time.Duration) (int64, error) {
	c.counter[key]++
	return c.counter[key], nil
}
func (c *countingStore) Del(_ context.Context, _ ...string) error     { return nil }
func (c *countingStore) DelPattern(_ context.Context, _ string) error { return nil }

func TestRateLimit_NilStore_AllowsRequest(t *testing.T) {
	handler := middleware.RateLimit(nil, 1, time.Minute)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))

	rr := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/test", nil)
	handler.ServeHTTP(rr, req)
	io.Copy(io.Discard, rr.Result().Body)
	_ = rr.Result().Body.Close()

	if rr.Code != http.StatusOK {
		t.Fatalf("expected 200 when store is nil, got %d", rr.Code)
	}
}

func TestRateLimit_RemotePortDoesNotChangeBucket(t *testing.T) {
	store := &countingStore{counter: make(map[string]int64)}
	handler := middleware.RateLimit(store, 2, time.Minute)(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))

	for i, remote := range []string{"1.2.3.4:1111", "1.2.3.4:2222", "1.2.3.4:3333"} {
		rr := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, "/port-test", nil)
		req.RemoteAddr = remote
		handler.ServeHTTP(rr, req)
		_ = rr.Result().Body.Close()
		if i < 2 && rr.Code != http.StatusOK {
			t.Fatalf("request %d from %s: got %d, want 200", i+1, remote, rr.Code)
		}
		if i == 2 && rr.Code != http.StatusTooManyRequests {
			t.Fatalf("ephemeral port opened a new bucket: request 3 got %d, want 429", rr.Code)
		}
	}
	if len(store.counter) != 1 {
		t.Errorf("distinct keys = %d, want 1 (%v)", len(store.counter), store.counter)
	}
}

func TestRateLimit_TrustedProxyHeadersOnlyFromTrustedPeer(t *testing.T) {
	store := &countingStore{counter: make(map[string]int64)}
	handler := middleware.RateLimitWithTrustedProxies(
		store, 1, time.Minute, []string{"10.0.0.0/8"},
	)(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))

	// Public peer: spoofed X-Real-IP must be ignored, so both requests share
	// the peer's own bucket and the second is throttled.
	for i, forwarded := range []string{"203.0.113.1", "203.0.113.2"} {
		rr := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, "/proxy-test", nil)
		req.RemoteAddr = "198.51.100.9:4444"
		req.Header.Set("X-Real-IP", forwarded)
		handler.ServeHTTP(rr, req)
		_ = rr.Result().Body.Close()
		if i == 0 && rr.Code != http.StatusOK {
			t.Fatalf("first request got %d", rr.Code)
		}
		if i == 1 && rr.Code != http.StatusTooManyRequests {
			t.Fatalf("public peer spoofed X-Real-IP: got %d, want 429", rr.Code)
		}
	}

	// Trusted peer: the header picks the real client bucket.
	trusted := middleware.RateLimitWithTrustedProxies(
		&countingStore{counter: make(map[string]int64)}, 1, time.Minute, []string{"10.0.0.0/8"},
	)(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	for i, tc := range []struct {
		header string
		want   int
	}{
		{"X-Real-IP", http.StatusOK},
		{"X-Real-IP", http.StatusTooManyRequests},
	} {
		rr := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, "/proxy-trusted", nil)
		req.RemoteAddr = "10.1.2.3:5555"
		req.Header.Set("X-Real-IP", "203.0.113.7")
		trusted.ServeHTTP(rr, req)
		_ = rr.Result().Body.Close()
		if rr.Code != tc.want {
			t.Fatalf("trusted request %d got %d, want %d", i+1, rr.Code, tc.want)
		}
	}

	// CF-Connecting-IP takes priority over X-Forwarded-For, and XFF uses the
	// left-most valid address.
	cf := middleware.RateLimitWithTrustedProxies(
		store, 10, time.Minute, []string{"10.0.0.0/8"},
	)(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	rr := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/proxy-cf", nil)
	req.RemoteAddr = "10.1.2.3:5555"
	req.Header.Set("CF-Connecting-IP", "198.51.100.20")
	req.Header.Set("X-Forwarded-For", "198.51.100.21, 10.0.0.1")
	cf.ServeHTTP(rr, req)
	_ = rr.Result().Body.Close()
	foundCF := false
	for key := range store.counter {
		if strings.Contains(key, "proxy-cf:198.51.100.20") {
			foundCF = true
		}
	}
	if !foundCF {
		t.Errorf("CF-Connecting-IP did not win bucket key: %v", store.counter)
	}
}
