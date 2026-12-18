package middleware

import (
	"bytes"
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	chimiddleware "github.com/go-chi/chi/v5/middleware"
	"github.com/golang-jwt/jwt/v5"

	authusecase "qurafy-services/internal/auth/usecase"
	"qurafy-services/pkg/httpresponse"
	redispkg "qurafy-services/pkg/redis"
)

// emptyStore is a blacklist that never reports a revoked token.
type emptyStore struct{}

func (emptyStore) Ping(context.Context) error { return nil }

func (emptyStore) Get(context.Context, string) (string, bool, error) { return "", false, nil }

func (emptyStore) Set(context.Context, string, any, time.Duration) error { return nil }

func (emptyStore) Exists(context.Context, string) (bool, error) { return false, nil }

func (emptyStore) Incr(context.Context, string, time.Duration) (int64, error) { return 0, nil }

func (emptyStore) Del(context.Context, ...string) error { return nil }

func (emptyStore) DelPattern(context.Context, string) error { return nil }

var _ redispkg.Store = emptyStore{}

// The access log must carry the user id that AuthMiddleware put on the request.
// The middleware reads it after the handler returns, so the value has to reach
// the outer request context.
func TestRequestLogger_IncludesUserIDAfterAuth(t *testing.T) {
	const secret = "test-secret"
	auth := authusecase.New(nil, nil, nil, emptyStore{}, secret, time.Minute, time.Hour)

	token, err := jwt.NewWithClaims(jwt.SigningMethodHS256, authusecase.Claims{
		UserID: "user-42",
		Email:  "u@example.com",
		RegisteredClaims: jwt.RegisteredClaims{
			Issuer:    "qurafy",
			Subject:   "user-42",
			Audience:  jwt.ClaimStrings{"qurafy-api"},
			ID:        "token-1",
			IssuedAt:  jwt.NewNumericDate(time.Now()),
			ExpiresAt: jwt.NewNumericDate(time.Now().Add(time.Minute)),
		},
	}).SignedString([]byte(secret))
	if err != nil {
		t.Fatalf("sign token: %v", err)
	}

	var buffer bytes.Buffer
	previous := slog.Default()
	slog.SetDefault(slog.New(slog.NewJSONHandler(&buffer, nil)))
	t.Cleanup(func() { slog.SetDefault(previous) })

	router := chi.NewRouter()
	router.Use(chimiddleware.RequestID)
	router.Use(RequestIDHeader)
	router.Use(RequestLogger(slog.Default()))
	router.With(JWTAuth(auth)).Get("/ok", func(w http.ResponseWriter, r *http.Request) {
		httpresponse.Success(w, http.StatusOK, map[string]string{"status": "ok"})
	})

	request := httptest.NewRequest(http.MethodGet, "/ok", nil)
	request.Header.Set("Authorization", "Bearer "+token)
	router.ServeHTTP(httptest.NewRecorder(), request)

	var line map[string]any
	if err := json.Unmarshal(buffer.Bytes(), &line); err != nil {
		t.Fatalf("decode log: %v (raw %q)", err, buffer.String())
	}

	if line["request_id"] == "" || line["request_id"] == nil {
		t.Errorf("access log has no request_id: %v", line)
	}

	if line["user_id"] != "user-42" {
		t.Errorf("access log user_id = %v, want user-42", line["user_id"])
	}
}
