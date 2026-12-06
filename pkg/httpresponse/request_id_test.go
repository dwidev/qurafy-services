package httpresponse

import (
	"bytes"
	"context"
	"encoding/json"
	"log/slog"
	"net/http/httptest"
	"testing"

	chimiddleware "github.com/go-chi/chi/v5/middleware"

	"qurafy-services/pkg/apperror"
	"qurafy-services/pkg/requestctx"
)

func TestAppError_IncludesRequestIDInTheBody(t *testing.T) {
	ctx := context.WithValue(context.Background(), chimiddleware.RequestIDKey, "req-body-1")
	recorder := httptest.NewRecorder()

	AppError(recorder, apperror.ErrInvalidRequest, ctx)

	var body struct {
		Code      string `json:"code"`
		RequestID string `json:"requestId"`
	}
	if err := json.Unmarshal(recorder.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode: %v", err)
	}

	if body.RequestID != "req-body-1" {
		t.Errorf("requestId = %q, want req-body-1", body.RequestID)
	}

	if body.Code != apperror.ErrInvalidRequest.Code {
		t.Errorf("code = %q", body.Code)
	}
}

// The error log line must be joinable to the access log line: same request_id
// and the authenticated user_id, without changing the message.
func TestAppError_LogsRequestAndUserID(t *testing.T) {
	var buffer bytes.Buffer
	previous := slog.Default()
	slog.SetDefault(slog.New(slog.NewJSONHandler(&buffer, nil)))
	t.Cleanup(func() { slog.SetDefault(previous) })

	ctx := context.WithValue(context.Background(), chimiddleware.RequestIDKey, "req-log-1")
	ctx = requestctx.WithUserID(ctx, "user-42")
	recorder := httptest.NewRecorder()

	AppError(recorder, apperror.ErrInternal, ctx)

	var line map[string]any
	if err := json.Unmarshal(buffer.Bytes(), &line); err != nil {
		t.Fatalf("decode log: %v (raw %q)", err, buffer.String())
	}

	if line["msg"] != "http request error" {
		t.Errorf("msg = %v, want the unchanged message", line["msg"])
	}

	if line["request_id"] != "req-log-1" {
		t.Errorf("request_id = %v", line["request_id"])
	}

	if line["user_id"] != "user-42" {
		t.Errorf("user_id = %v", line["user_id"])
	}
}
