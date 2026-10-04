package handler

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/go-chi/chi/v5"

	"qurafy-services/internal/khatam/usecase"
	appmiddleware "qurafy-services/internal/middleware"
)

func TestRegenerateHandlerValidation(t *testing.T) {
	handler := New(usecase.New(nil, nil, nil, nil, nil))

	tests := []struct {
		name       string
		planID     string
		body       string
		wantStatus int
	}{
		{
			name:       "missing targetDate",
			planID:     "plan-1",
			body:       `{"operation": "smart_recovery"}`,
			wantStatus: http.StatusBadRequest,
		},
		{
			name:       "invalid date format",
			planID:     "plan-1",
			body:       `{"targetDate": "invalid-date", "operation": "smart_recovery"}`,
			wantStatus: http.StatusBadRequest,
		},
		{
			name:       "missing operation",
			planID:     "plan-1",
			body:       `{"targetDate": "2026-12-31"}`,
			wantStatus: http.StatusBadRequest,
		},
		{
			name:       "invalid operation value",
			planID:     "plan-1",
			body:       `{"targetDate": "2026-12-31", "operation": "not_an_op"}`,
			wantStatus: http.StatusBadRequest,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := chi.NewRouter()
			r.Post("/plans/{id}/regenerate", handler.Regenerate)

			req := httptest.NewRequest(http.MethodPost, "/plans/"+tt.planID+"/regenerate", bytes.NewBufferString(tt.body))
			req.Header.Set("Content-Type", "application/json")
			req = req.WithContext(appmiddleware.WithPrincipal(req.Context(), appmiddleware.Principal{UserID: "user-1"}))
			rec := httptest.NewRecorder()

			r.ServeHTTP(rec, req)

			if rec.Code != tt.wantStatus {
				t.Fatalf("expected status %d, got %d with body %s", tt.wantStatus, rec.Code, rec.Body.String())
			}
		})
	}
}
