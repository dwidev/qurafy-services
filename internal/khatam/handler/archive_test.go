package handler

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"qurafy-services/internal/khatam/usecase"
)

func TestArchiveHandlersRequireAuthenticatedUser(t *testing.T) {
	handler := New(usecase.New(nil, nil, nil, nil, nil))
	tests := []struct {
		name string
		h    http.HandlerFunc
	}{
		{name: "list", h: handler.ListArchives},
		{name: "detail", h: handler.Archive},
		{name: "export", h: handler.ExportArchives},
		{name: "share", h: handler.ArchiveShareSummary},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			request := httptest.NewRequest(http.MethodGet, "/", nil)
			response := httptest.NewRecorder()
			test.h(response, request)
			if response.Code != http.StatusUnauthorized {
				t.Fatalf("expected 401, got %d", response.Code)
			}
		})
	}
}
