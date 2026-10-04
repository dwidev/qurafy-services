package middleware_test

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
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
