package middleware_test

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	appmiddleware "qurafy-services/internal/middleware"
	"qurafy-services/pkg/timeutil"
)

func TestTimezoneMiddleware_WithHeader(t *testing.T) {
	var extractedLoc *time.Location
	handler := appmiddleware.Timezone(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		extractedLoc = timeutil.LocationFromContext(r.Context())
		w.WriteHeader(http.StatusOK)
	}))

	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.Header.Set("X-Timezone", "Asia/Jayapura")
	rec := httptest.NewRecorder()

	handler.ServeHTTP(rec, req)

	if extractedLoc == nil || extractedLoc.String() != "Asia/Jayapura" {
		t.Errorf("expected Asia/Jayapura, got %v", extractedLoc)
	}
}

func TestTimezoneMiddleware_DefaultFallback(t *testing.T) {
	var extractedLoc *time.Location
	handler := appmiddleware.Timezone(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		extractedLoc = timeutil.LocationFromContext(r.Context())
		w.WriteHeader(http.StatusOK)
	}))

	req := httptest.NewRequest(http.MethodGet, "/", nil)
	rec := httptest.NewRecorder()

	handler.ServeHTTP(rec, req)

	if extractedLoc == nil || extractedLoc.String() != "Asia/Jakarta" {
		t.Errorf("expected default Asia/Jakarta, got %v", extractedLoc)
	}
}

func TestTimezoneMiddleware_InvalidHeaderFallback(t *testing.T) {
	var extractedLoc *time.Location
	handler := appmiddleware.Timezone(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		extractedLoc = timeutil.LocationFromContext(r.Context())
		w.WriteHeader(http.StatusOK)
	}))

	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.Header.Set("X-Timezone", "Invalid/Timezone_Name")
	rec := httptest.NewRecorder()

	handler.ServeHTTP(rec, req)

	if extractedLoc == nil || extractedLoc.String() != "Asia/Jakarta" {
		t.Errorf("expected fallback Asia/Jakarta for invalid timezone, got %v", extractedLoc)
	}
}
