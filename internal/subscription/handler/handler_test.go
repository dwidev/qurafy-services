package handler_test

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"

	subscriptionEntity "qurafy-services/internal/subscription/entity"
	subscriptionHandler "qurafy-services/internal/subscription/handler"
	"qurafy-services/internal/subscription/iap"
	subscriptionRepo "qurafy-services/internal/subscription/repository"
	subscriptionUsecase "qurafy-services/internal/subscription/usecase"
	"qurafy-services/pkg/database"
)

type memorySubRepo struct {
	active map[string]subscriptionEntity.Subscription
	events map[string]bool
}

func newMemorySubRepo() *memorySubRepo {
	return &memorySubRepo{
		active: make(map[string]subscriptionEntity.Subscription),
		events: make(map[string]bool),
	}
}

func (m *memorySubRepo) FindActiveByUserID(_ context.Context, userID string) (subscriptionEntity.Subscription, bool, error) {
	s, ok := m.active[userID]
	return s, ok, nil
}

func (m *memorySubRepo) FindLatestByUserID(_ context.Context, userID string) (subscriptionEntity.Subscription, bool, error) {
	s, ok := m.active[userID]
	return s, ok, nil
}

func (m *memorySubRepo) UpsertByProviderSubID(_ context.Context, s subscriptionEntity.Subscription) (subscriptionEntity.Subscription, error) {
	m.active[s.UserID] = s
	return s, nil
}

func (m *memorySubRepo) InsertEvent(_ context.Context, e subscriptionEntity.SubscriptionEvent) (bool, error) {
	if m.events[e.EventID] {
		return false, nil
	}
	m.events[e.EventID] = true
	return true, nil
}

// fakeTxBeginner and txWriter give the handler test a working transaction seam
// without a database, so the webhook path can be exercised end to end.
type fakeTxBeginner struct{}

func (fakeTxBeginner) BeginTx(context.Context) (database.Tx, error) { return fakeTx{}, nil }

type fakeTx struct{}

func (fakeTx) PgxTx() pgx.Tx                  { return nil }
func (fakeTx) Commit(context.Context) error   { return nil }
func (fakeTx) Rollback(context.Context) error { return nil }

type txWriter struct{ repo *memorySubRepo }

func (w txWriter) InsertEvent(ctx context.Context, e subscriptionEntity.SubscriptionEvent) (bool, error) {
	return w.repo.InsertEvent(ctx, e)
}

func (w txWriter) UpsertByProviderSubID(ctx context.Context, s subscriptionEntity.Subscription) (subscriptionEntity.Subscription, error) {
	return w.repo.UpsertByProviderSubID(ctx, s)
}

func (w txWriter) Insert(ctx context.Context, s subscriptionEntity.Subscription) (subscriptionEntity.Subscription, error) {
	return w.repo.UpsertByProviderSubID(ctx, s)
}

func newService(repo *memorySubRepo) *subscriptionUsecase.Service {
	svc := subscriptionUsecase.New(repo, fakeTxBeginner{}, nil)
	svc.WithTxFactory(func(database.Tx) subscriptionRepo.SubscriptionTx {
		return txWriter{repo: repo}
	})
	return svc
}

const testSecret = "play-secret"

func newHandler(repo *memorySubRepo) *subscriptionHandler.Handler {
	verifier := iap.NewHMACVerifier(map[string]string{iap.ProviderPlayStore: testSecret})
	return subscriptionHandler.New(newService(repo), verifier, discardLogger())
}

// discardLogger keeps tests quiet: the handler logs webhook rejections, and the
// test run should not print them.
func discardLogger() *slog.Logger {
	return slog.New(slog.NewTextHandler(io.Discard, nil))
}

func sign(body []byte) string {
	mac := hmac.New(sha256.New, []byte(testSecret))
	mac.Write(body)

	return hex.EncodeToString(mac.Sum(nil))
}

func TestHandler_Entitlements_Unauthorized(t *testing.T) {
	h := newHandler(newMemorySubRepo())

	req := httptest.NewRequest(http.MethodGet, "/api/v1/me/entitlements", nil)
	rr := httptest.NewRecorder()

	h.Entitlements(rr, req)
	if rr.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401, got %d", rr.Code)
	}
}

func TestHandler_Webhook_Success(t *testing.T) {
	repo := newMemorySubRepo()
	h := newHandler(repo)

	router := chi.NewRouter()
	router.Post("/api/v1/subscriptions/webhook/{provider}", h.Webhook)

	body := []byte(`{"eventId":"evt-1","eventType":"purchase","payload":{"userId":"u-1"}}`)
	req := httptest.NewRequest(http.MethodPost, "/api/v1/subscriptions/webhook/play_store", bytes.NewReader(body))
	req.Header.Set(iap.SignatureHeader, sign(body))
	rr := httptest.NewRecorder()

	router.ServeHTTP(rr, req)
	if rr.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rr.Code, rr.Body.String())
	}
	if !repo.events["evt-1"] {
		t.Errorf("expected event to be recorded")
	}
}

func TestHandler_Webhook_MissingSignature(t *testing.T) {
	repo := newMemorySubRepo()
	h := newHandler(repo)

	router := chi.NewRouter()
	router.Post("/api/v1/subscriptions/webhook/{provider}", h.Webhook)

	body := []byte(`{"eventId":"evt-unsigned","eventType":"purchase","payload":{"userId":"attacker"}}`)
	req := httptest.NewRequest(http.MethodPost, "/api/v1/subscriptions/webhook/play_store", bytes.NewReader(body))
	rr := httptest.NewRecorder()

	router.ServeHTTP(rr, req)
	if rr.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 for an unsigned webhook, got %d: %s", rr.Code, rr.Body.String())
	}
	if repo.events["evt-unsigned"] {
		t.Errorf("an unsigned webhook must not record an event")
	}
}

func TestHandler_Webhook_MissingEventID(t *testing.T) {
	repo := newMemorySubRepo()
	h := newHandler(repo)

	router := chi.NewRouter()
	router.Post("/api/v1/subscriptions/webhook/{provider}", h.Webhook)

	body := []byte(`{"eventType":"purchase"}`)
	req := httptest.NewRequest(http.MethodPost, "/api/v1/subscriptions/webhook/play_store", bytes.NewReader(body))
	req.Header.Set(iap.SignatureHeader, sign(body))
	rr := httptest.NewRecorder()

	router.ServeHTTP(rr, req)
	if rr.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d", rr.Code)
	}
}

func TestHandler_GrantPro(t *testing.T) {
	repo := newMemorySubRepo()
	h := newHandler(repo)

	body := []byte(`{"userId":"user-grant-1","durationDays":30,"reason":"beta tester"}`)
	req := httptest.NewRequest(http.MethodPost, "/api/v1/admin/subscriptions/grant", bytes.NewReader(body))
	rr := httptest.NewRecorder()

	h.GrantPro(rr, req)
	if rr.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rr.Code, rr.Body.String())
	}

	if _, ok := repo.active["user-grant-1"]; !ok {
		t.Errorf("expected the grant to make the reader active")
	}
}

func TestHandler_GrantPro_MissingUserID(t *testing.T) {
	h := newHandler(newMemorySubRepo())

	body := []byte(`{"durationDays":30}`)
	req := httptest.NewRequest(http.MethodPost, "/api/v1/admin/subscriptions/grant", bytes.NewReader(body))
	rr := httptest.NewRecorder()

	h.GrantPro(rr, req)
	if rr.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d", rr.Code)
	}
}

func TestHandler_GrantPro_InvalidDuration(t *testing.T) {
	h := newHandler(newMemorySubRepo())

	body := []byte(`{"userId":"user-x","durationDays":0}`)
	req := httptest.NewRequest(http.MethodPost, "/api/v1/admin/subscriptions/grant", bytes.NewReader(body))
	rr := httptest.NewRecorder()

	h.GrantPro(rr, req)
	if rr.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d", rr.Code)
	}
}
