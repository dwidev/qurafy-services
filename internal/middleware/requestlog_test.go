package middleware_test

import (
	"bytes"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"qurafy-services/internal/middleware"
)

// requestLogRecord runs one request through the logger and returns the decoded
// JSON record, so assertions read the structured fields rather than the text.
func requestLogRecord(t *testing.T, handler http.Handler, method string, status int) map[string]any {
	t.Helper()

	return requestLogRecordForURL(t, handler, method, "/api/v1/plans/active", status)
}

func requestLogRecordForURL(t *testing.T, handler http.Handler, method, target string, status int) map[string]any {
	t.Helper()

	var buf bytes.Buffer
	logger := slog.New(slog.NewJSONHandler(&buf, &slog.HandlerOptions{Level: slog.LevelDebug}))

	next := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(status)
	})

	req := httptest.NewRequest(method, target, nil)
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

// The query keys are logged but never their values: a future ?token= must not
// land in the access log. This guards that the values are dropped.
func TestRequestLoggerLogsQueryKeysWithoutValues(t *testing.T) {
	target := "/api/v1/search?token=super-secret-value&year=2026&surah=2"
	record := requestLogRecordForURL(t, nil, http.MethodGet, target, http.StatusOK)

	if _, ok := record["query"]; ok {
		t.Error("the raw query must not be logged; only query_keys may appear")
	}

	keys, ok := record["query_keys"].([]any)
	if !ok {
		t.Fatalf("expected query_keys as a list, got %T", record["query_keys"])
	}

	got := make([]string, 0, len(keys))
	for _, key := range keys {
		got = append(got, key.(string))
	}

	want := []string{"surah", "token", "year"}
	if len(got) != len(want) {
		t.Fatalf("expected keys %v, got %v", want, got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("expected sorted keys %v, got %v", want, got)
			break
		}
	}

	if strings.Contains(strings.Join(got, ","), "super-secret-value") {
		t.Error("a query value leaked into the log")
	}
}

func TestRequestLoggerOmitsQueryKeysWhenAbsent(t *testing.T) {
	record := requestLogRecord(t, nil, http.MethodGet, http.StatusOK)

	if _, ok := record["query_keys"]; ok {
		t.Error("expected no query_keys field for a request without a query")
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

func TestRequestLoggerSkipsBodyAndQueryForHaidRoutes(t *testing.T) {
	var buf bytes.Buffer
	logger := slog.New(slog.NewJSONHandler(&buf, &slog.HandlerOptions{Level: slog.LevelDebug}))

	var received string
	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		received = string(raw)
		w.WriteHeader(http.StatusCreated)
	})

	body := `{"startedOn":"2020-01-02","note":"catatan pribadi"}`
	req := httptest.NewRequest(http.MethodPost, "/api/v1/me/haid/periods?startedOn=2020-01-02", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	recorder := httptest.NewRecorder()

	middleware.RequestLogger(logger)(next).ServeHTTP(recorder, req)

	if received != body {
		t.Fatalf("handler must still receive the body, got %q", received)
	}

	logged := buf.String()
	for _, leak := range []string{"2020-01-02", "catatan pribadi", "startedOn", "query", `"body"`} {
		if strings.Contains(logged, leak) {
			t.Errorf("haid request leaked %q into the log: %s", leak, logged)
		}
	}
}

func TestRequestLoggerSkipsBodyForExcludedDaysRoute(t *testing.T) {
	var buf bytes.Buffer
	logger := slog.New(slog.NewJSONHandler(&buf, &slog.HandlerOptions{Level: slog.LevelDebug}))

	var received string
	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		received = string(raw)
		w.WriteHeader(http.StatusOK)
	})

	body := `{"startDate":"2020-02-03","endDate":"2020-02-05"}`
	req := httptest.NewRequest(http.MethodPost, "/api/v1/tracker/khatam/plans/plan-1/excluded-days?startDate=2020-02-03", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	recorder := httptest.NewRecorder()

	middleware.RequestLogger(logger)(next).ServeHTTP(recorder, req)

	if received != body {
		t.Fatalf("handler must still receive the body, got %q", received)
	}

	logged := buf.String()
	for _, leak := range []string{"2020-02-03", "2020-02-05", "startDate", "endDate", `"body"`, "query"} {
		if strings.Contains(logged, leak) {
			t.Errorf("excluded-days request leaked %q into the log: %s", leak, logged)
		}
	}
}
