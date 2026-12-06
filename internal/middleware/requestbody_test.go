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

type capturedRequest struct {
	body []byte
	err  error
}

func runLoggedRequest(
	t *testing.T,
	method, target, contentType string,
	body io.Reader,
	handler http.Handler,
) (map[string]any, capturedRequest) {
	t.Helper()

	var buf bytes.Buffer
	logger := slog.New(slog.NewJSONHandler(&buf, &slog.HandlerOptions{Level: slog.LevelDebug}))

	captured := capturedRequest{}
	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if handler != nil {
			handler.ServeHTTP(w, r)
			return
		}

		captured.body, captured.err = io.ReadAll(r.Body)
		w.WriteHeader(http.StatusOK)
	})

	request := httptest.NewRequest(method, target, body)
	if contentType != "" {
		request.Header.Set("Content-Type", contentType)
	}

	middleware.RequestLogger(logger)(next).ServeHTTP(httptest.NewRecorder(), request)

	var record map[string]any
	if err := json.Unmarshal(bytes.TrimSpace(buf.Bytes()), &record); err != nil {
		t.Fatalf("decode log %q: %v", buf.String(), err)
	}

	return record, captured
}

func bodyMap(t *testing.T, record map[string]any) map[string]any {
	t.Helper()

	body, ok := record["body"].(map[string]any)
	if !ok {
		t.Fatalf("body = %T, want an object: %v", record["body"], record)
	}

	return body
}

func TestRequestLogger_RedactsBodyAndKeepsItForTheHandler(t *testing.T) {
	payload := `{"email":"a@b.c","password":"pw","token":"tok","nested":{"apiKey":"k"},"users":[{"name":"A","otp":"123"}]}`
	record, captured := runLoggedRequest(t, http.MethodPost, "/api/v1/x", "application/json", strings.NewReader(payload), nil)

	if captured.err != nil {
		t.Fatalf("handler read: %v", captured.err)
	}

	if string(captured.body) != payload {
		t.Errorf("handler body = %q, want the original payload", captured.body)
	}

	body := bodyMap(t, record)
	if body["email"] != "a@b.c" {
		t.Errorf("email = %v", body["email"])
	}

	if body["password"] != "[REDACTED]" || body["token"] != "[REDACTED]" {
		t.Errorf("top-level secrets were not redacted: %v", body)
	}

	nested, _ := body["nested"].(map[string]any)
	if nested["apiKey"] != "[REDACTED]" {
		t.Errorf("nested apiKey = %v", nested["apiKey"])
	}

	users, _ := body["users"].([]any)
	first, _ := users[0].(map[string]any)
	if first["otp"] != "[REDACTED]" || first["name"] != "A" {
		t.Errorf("array secret = %v", first)
	}
}

func TestRequestLogger_MarksTruncatedBody(t *testing.T) {
	payload := `{"data":"` + strings.Repeat("x", 9000) + `"}`
	record, captured := runLoggedRequest(t, http.MethodPost, "/api/v1/x", "application/json", strings.NewReader(payload), nil)

	if captured.err != nil || string(captured.body) != payload {
		t.Errorf("handler did not receive the full body (err=%v, len=%d)", captured.err, len(captured.body))
	}

	if record["bodyTruncated"] != true {
		t.Errorf("bodyTruncated = %v", record["bodyTruncated"])
	}

	if record["invalidJson"] != true {
		t.Errorf("invalidJson = %v", record["invalidJson"])
	}

	if _, ok := record["body"]; ok {
		t.Error("a truncated body must not be logged as content")
	}
}

func TestRequestLogger_NonJSONBodyLogsTypeOnly(t *testing.T) {
	record, _ := runLoggedRequest(t, http.MethodPost, "/api/v1/x", "text/plain", strings.NewReader("hello"), nil)

	if record["bodyType"] != "text/plain" {
		t.Errorf("bodyType = %v", record["bodyType"])
	}

	if _, ok := record["body"]; ok {
		t.Error("a non-JSON body must not be logged")
	}
}

func TestRequestLogger_GetHasNoBodyFields(t *testing.T) {
	record, _ := runLoggedRequest(t, http.MethodGet, "/api/v1/x", "", nil, nil)

	if _, ok := record["body"]; ok {
		t.Error("GET must not log a body")
	}

	if _, ok := record["bodyType"]; ok {
		t.Error("GET must not log a bodyType")
	}
}

func TestRequestLogger_NonGetQueryKeepsValuesAndRedaction(t *testing.T) {
	record, _ := runLoggedRequest(t, http.MethodPost, "/api/v1/x?planId=p1&api_key=secret&refresh_token=t", "", nil, nil)

	query, ok := record["query"].(map[string]any)
	if !ok {
		t.Fatalf("query = %T", record["query"])
	}

	if query["planId"] != "p1" {
		t.Errorf("planId = %v", query["planId"])
	}

	if query["api_key"] != "[REDACTED]" || query["refresh_token"] != "[REDACTED]" {
		t.Errorf("query secrets were not redacted: %v", query)
	}
}

func TestRequestLogger_LongFieldIsCapped(t *testing.T) {
	payload := `{"note":"` + strings.Repeat("a", 600) + `"}`
	record, _ := runLoggedRequest(t, http.MethodPost, "/api/v1/x", "application/json", strings.NewReader(payload), nil)

	body := bodyMap(t, record)
	note, _ := body["note"].(string)
	if len([]rune(note)) != 513 {
		t.Errorf("note length = %d runes, want 512 + ellipsis", len([]rune(note)))
	}
}
