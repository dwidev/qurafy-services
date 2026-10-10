package middleware_test

import (
	"bytes"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"

	"qurafy-services/internal/middleware"
)

// requestLogRecord runs one request through the logger and returns the decoded
// JSON record, so assertions read the structured fields rather than the text.
func requestLogRecord(t *testing.T, handler http.Handler, method string, status int) map[string]any {
	t.Helper()

	var buf bytes.Buffer
	logger := slog.New(slog.NewJSONHandler(&buf, &slog.HandlerOptions{Level: slog.LevelDebug}))

	next := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(status)
	})

	req := httptest.NewRequest(method, "/api/v1/plans/active", nil)
	recorder := httptest.NewRecorder()

	middleware.RequestLogger(logger)(next).ServeHTTP(recorder, req)

	var record map[string]any
	if err := json.Unmarshal(bytes.TrimSpace(buf.Bytes()), &record); err != nil {
		t.Fatalf("expected one JSON log line, got %q: %v", buf.String(), err)
	}

	return record
}

func TestRequestLoggerRecordsStructuredFields(t *testing.T) {
	record := requestLogRecord(t, nil, http.MethodGet, http.StatusOK)

	if got := record["msg"]; got != "http request completed" {
		t.Errorf("expected the message to be lowercase and non-redundant, got %v", got)
	}

	if got := record["method"]; got != http.MethodGet {
		t.Errorf("expected method %s, got %v", http.MethodGet, got)
	}

	if got := record["path"]; got != "/api/v1/plans/active" {
		t.Errorf("unexpected path %v", got)
	}

	if _, ok := record["duration_ms"]; !ok {
		t.Error("expected a duration_ms field")
	}
}

// The level must track the status class, so a failing request stands out without
// reading the status field.
func TestRequestLoggerLevelFollowsStatus(t *testing.T) {
	cases := []struct {
		name   string
		status int
		level  string
	}{
		{"success is info", http.StatusOK, "INFO"},
		{"client error is warn", http.StatusBadRequest, "WARN"},
		{"server error is error", http.StatusInternalServerError, "ERROR"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			record := requestLogRecord(t, nil, http.MethodPost, tc.status)
			if got := record["level"]; got != tc.level {
				t.Errorf("expected level %s for status %d, got %v", tc.level, tc.status, got)
			}
		})
	}
}
