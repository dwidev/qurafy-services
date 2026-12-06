package middleware

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/go-chi/chi/v5"
	chimiddleware "github.com/go-chi/chi/v5/middleware"

	"qurafy-services/pkg/apperror"
	"qurafy-services/pkg/httpresponse"
)

// The header must be present on both a success and an error, and the error body
// must quote the same id the client sees in the header.
func TestRequestIDHeaderIsSetOnEveryResponse(t *testing.T) {
	router := chi.NewRouter()
	router.Use(chimiddleware.RequestID)
	router.Use(RequestIDHeader)
	router.Get("/ok", func(w http.ResponseWriter, r *http.Request) {
		httpresponse.Success(w, http.StatusOK, map[string]string{"status": "ok"})
	})
	router.Get("/err", func(w http.ResponseWriter, r *http.Request) {
		httpresponse.AppError(w, apperror.ErrInvalidRequest, r.Context())
	})

	okRecorder := httptest.NewRecorder()
	router.ServeHTTP(okRecorder, httptest.NewRequest(http.MethodGet, "/ok", nil))
	okID := okRecorder.Header().Get("X-Request-Id")
	if okID == "" {
		t.Fatal("success response has no X-Request-Id")
	}

	errRecorder := httptest.NewRecorder()
	router.ServeHTTP(errRecorder, httptest.NewRequest(http.MethodGet, "/err", nil))
	errID := errRecorder.Header().Get("X-Request-Id")
	if errID == "" {
		t.Fatal("error response has no X-Request-Id")
	}

	var body struct {
		RequestID string `json:"requestId"`
	}
	if err := json.Unmarshal(errRecorder.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode body: %v", err)
	}

	if body.RequestID != errID {
		t.Errorf("body requestId = %q, header = %q", body.RequestID, errID)
	}
}
