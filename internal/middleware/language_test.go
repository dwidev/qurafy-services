package middleware

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"qurafy-services/pkg/i18n"
)

func TestLanguageResolvesTheHeader(t *testing.T) {
	var got i18n.Locale

	handler := Language(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = i18n.FromContext(r.Context())
	}))

	request := httptest.NewRequest(http.MethodGet, "/", nil)
	request.Header.Set("Accept-Language", "en-US,en;q=0.9")
	recorder := httptest.NewRecorder()

	handler.ServeHTTP(recorder, request)

	if got != i18n.LocaleEN {
		t.Errorf("context locale = %q, want en", got)
	}

	if header := recorder.Header().Get("Content-Language"); header != "en" {
		t.Errorf("Content-Language = %q, want en", header)
	}
}

func TestLanguageDefaultsWithoutAHeader(t *testing.T) {
	var got i18n.Locale

	handler := Language(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = i18n.FromContext(r.Context())
	}))

	handler.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/", nil))

	if got != i18n.Default {
		t.Errorf("context locale = %q, want %q", got, i18n.Default)
	}
}
