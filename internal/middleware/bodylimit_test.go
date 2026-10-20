package middleware_test

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"qurafy-services/internal/middleware"
)

// TestLimitBodyCapsOversizedBody guards that the global cap rejects a body past
// the ceiling. Without the middleware a handler that decodes into a struct would
// buffer an unbounded amount; here the wrapped reader must fail and say so.
func TestLimitBodyCapsOversizedBody(t *testing.T) {
	var readErr error

	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, readErr = io.ReadAll(r.Body)
		w.WriteHeader(http.StatusOK)
	})

	oversized := strings.NewReader(`{"reflection":"` + strings.Repeat("a", int(middleware.MaxBodyBytes)+1) + `"}`)
	req := httptest.NewRequest(http.MethodPost, "/api/v1/tracker/khatam/schedules/x/complete", oversized)

	middleware.LimitBody(next).ServeHTTP(httptest.NewRecorder(), req)

	if readErr == nil {
		t.Fatal("expected a read error for a body past the cap, got nil")
	}
}

// A body within the cap must pass through untouched, so the limit does not
// break the normal request path.
func TestLimitBodyAllowsBodyWithinCap(t *testing.T) {
	var (
		readErr error
		got     string
	)

	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, err := io.ReadAll(r.Body)
		readErr = err
		got = string(body)
		w.WriteHeader(http.StatusOK)
	})

	const payload = `{"reflection":"small enough"}`
	req := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(payload))

	middleware.LimitBody(next).ServeHTTP(httptest.NewRecorder(), req)

	if readErr != nil {
		t.Fatalf("expected the body to be readable, got %v", readErr)
	}
	if got != payload {
		t.Errorf("expected the body to pass through unchanged, got %q", got)
	}
}

// A handler decoding JSON through the capped reader must surface the oversize as
// a decode error, which is what a handler already turns into a 400.
func TestLimitBodySurfacesOversizeAsDecodeError(t *testing.T) {
	var decodeErr error

	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var target struct {
			Reflection string `json:"reflection"`
		}
		decodeErr = json.NewDecoder(r.Body).Decode(&target)
		w.WriteHeader(http.StatusOK)
	})

	oversized := strings.NewReader(`{"reflection":"` + strings.Repeat("a", int(middleware.MaxBodyBytes)+1) + `"}`)
	req := httptest.NewRequest(http.MethodPost, "/", oversized)

	middleware.LimitBody(next).ServeHTTP(httptest.NewRecorder(), req)

	if decodeErr == nil {
		t.Fatal("expected a decode error for an oversized body, got nil")
	}
}
