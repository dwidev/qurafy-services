package handler_test

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"

	appmiddleware "qurafy-services/internal/middleware"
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

func (m *memorySubRepo) FindByProviderSubID(_ context.Context, provider subscriptionEntity.Provider, providerSubID string) (subscriptionEntity.Subscription, bool, error) {
	for _, s := range m.active {
		if s.Provider == provider && s.ProviderSubID != nil && *s.ProviderSubID == providerSubID {
			return s, true, nil
		}
	}
	return subscriptionEntity.Subscription{}, false, nil
}

func (m *memorySubRepo) FindByOriginalTransactionID(_ context.Context, provider subscriptionEntity.Provider, originalTransactionID string) (subscriptionEntity.Subscription, bool, error) {
	for _, s := range m.active {
		if s.Provider == provider && s.OriginalTransactionID != nil && *s.OriginalTransactionID == originalTransactionID {
			return s, true, nil
		}
	}
	return subscriptionEntity.Subscription{}, false, nil
}

func (m *memorySubRepo) ListEventsByUserID(_ context.Context, userID string, limit int) ([]subscriptionEntity.SubscriptionEvent, error) {
	return nil, nil
}

func (m *memorySubRepo) HasUsedTrial(_ context.Context, userID string) (bool, error) {
	s, ok := m.active[userID]
	return ok && s.TrialStartedAt != nil, nil
}

func (m *memorySubRepo) HasPurchases(_ context.Context, userID string) (bool, error) {
	_, ok := m.active[userID]
	return ok, nil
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

func (w txWriter) SetEventState(context.Context, string, subscriptionEntity.Status, *time.Time, string) error {
	return nil
}

func (w txWriter) ClaimPurchaseEventUser(context.Context, string, string) error {
	return nil
}

func (w txWriter) UpsertByProviderSubID(ctx context.Context, s subscriptionEntity.Subscription) (subscriptionEntity.Subscription, error) {
	return w.repo.UpsertByProviderSubID(ctx, s)
}

func (w txWriter) Insert(ctx context.Context, s subscriptionEntity.Subscription) (subscriptionEntity.Subscription, error) {
	return w.repo.UpsertByProviderSubID(ctx, s)
}

func (w txWriter) InsertVerification(_ context.Context, v subscriptionEntity.IAPVerification) (bool, error) {
	key := string(v.Provider) + "|" + v.TransactionID + "|" + v.Environment
	if w.repo.events[key] {
		return false, nil
	}
	w.repo.events[key] = true
	return true, nil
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

func TestHandler_Plans_ReturnsCatalogue(t *testing.T) {
	h := newHandler(newMemorySubRepo())

	req := httptest.NewRequest(http.MethodGet, "/api/v1/subscriptions/plans", nil)
	rr := httptest.NewRecorder()

	h.Plans(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rr.Code, rr.Body.String())
	}

	body := rr.Body.String()
	for _, want := range []string{"free", "pro_monthly", "pro_yearly", "qurafy_pro_monthly", "qurafy.pro.monthly"} {
		if !strings.Contains(body, want) {
			t.Errorf("catalogue response is missing %q: %s", want, body)
		}
	}
	// The display copy must be present so the mobile paywall can render it
	// directly instead of keeping its own hardcoded list. "&" is escaped to
	// \u0026 by encoding/json, so the assertions avoid the ampersands.
	for _, want := range []string{"featureItems", "Seluruh akses paket Free", "Termasuk 30 Juz", "Jeda tanpa batas", "Ekspor riwayat ke CSV"} {
		if !strings.Contains(body, want) {
			t.Errorf("catalogue response is missing display copy %q: %s", want, body)
		}
	}
	// Prices must not be served: the client reads them from the store SDK.
	if strings.Contains(body, "price") {
		t.Errorf("catalogue must not carry prices: %s", body)
	}
}

func TestHandler_Verify_UnauthorizedWithoutPrincipal(t *testing.T) {
	h := newHandler(newMemorySubRepo())

	body := []byte(`{"provider":"play_store","productId":"qurafy_pro_monthly","purchaseToken":"t"}`)
	req := httptest.NewRequest(http.MethodPost, "/api/v1/subscriptions/verify", bytes.NewReader(body))
	rr := httptest.NewRecorder()

	h.Verify(rr, req)

	if rr.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 without a principal, got %d", rr.Code)
	}
}

func TestHandler_Verify_UnknownProduct(t *testing.T) {
	h := newHandler(newMemorySubRepo())

	body := []byte(`{"provider":"play_store","productId":"qurafy_pro_weekly","purchaseToken":"t"}`)
	req := httptest.NewRequest(http.MethodPost, "/api/v1/subscriptions/verify", bytes.NewReader(body))
	req = req.WithContext(appmiddleware.WithPrincipal(req.Context(), appmiddleware.Principal{UserID: "u-1"}))
	rr := httptest.NewRecorder()

	h.Verify(rr, req)

	if rr.Code != http.StatusUnprocessableEntity {
		t.Fatalf("expected 422 for an unknown product, got %d: %s", rr.Code, rr.Body.String())
	}
	if !strings.Contains(rr.Body.String(), "PURCHASE_PRODUCT_UNKNOWN") {
		t.Errorf("expected PURCHASE_PRODUCT_UNKNOWN, got %s", rr.Body.String())
	}
}

func TestHandler_Plans_PubliclyReadable(t *testing.T) {
	// The catalogue is public at the handler layer; auth is enforced by the
	// router middleware. This pins that the handler itself needs no principal.
	h := newHandler(newMemorySubRepo())

	req := httptest.NewRequest(http.MethodGet, "/api/v1/subscriptions/plans", nil)
	rr := httptest.NewRecorder()

	h.Plans(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("expected the handler to serve the catalogue, got %d", rr.Code)
	}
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

func TestHandler_AcknowledgeEntitlements_Unauthorized(t *testing.T) {
	h := newHandler(newMemorySubRepo())

	req := httptest.NewRequest(http.MethodPost, "/api/v1/me/entitlements/acknowledge", strings.NewReader(`{"codes":["first_pro_member"]}`))
	rr := httptest.NewRecorder()

	h.AcknowledgeEntitlements(rr, req)
	if rr.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401, got %d", rr.Code)
	}
}

func TestHandler_AcknowledgeEntitlements_InvalidBody(t *testing.T) {
	h := newHandler(newMemorySubRepo())

	req := httptest.NewRequest(http.MethodPost, "/api/v1/me/entitlements/acknowledge", strings.NewReader(`{`))
	req = req.WithContext(appmiddleware.WithPrincipal(req.Context(), appmiddleware.Principal{UserID: "u-1"}))
	rr := httptest.NewRecorder()

	h.AcknowledgeEntitlements(rr, req)
	if rr.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d: %s", rr.Code, rr.Body.String())
	}
}

// Unknown and already-acknowledged codes are ignored: the endpoint answers 200
// so the app cannot get stuck retrying.
func TestHandler_AcknowledgeEntitlements_Success(t *testing.T) {
	h := newHandler(newMemorySubRepo())

	req := httptest.NewRequest(http.MethodPost, "/api/v1/me/entitlements/acknowledge", strings.NewReader(`{"codes":["first_pro_member","unknown"]}`))
	req = req.WithContext(appmiddleware.WithPrincipal(req.Context(), appmiddleware.Principal{UserID: "u-1"}))
	rr := httptest.NewRecorder()

	h.AcknowledgeEntitlements(rr, req)
	if rr.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rr.Code, rr.Body.String())
	}
}

func TestHandler_SubscriptionHistory_Unauthorized(t *testing.T) {
	h := newHandler(newMemorySubRepo())

	req := httptest.NewRequest(http.MethodGet, "/api/v1/me/subscriptions/history", nil)
	rr := httptest.NewRecorder()

	h.SubscriptionHistory(rr, req)
	if rr.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401, got %d", rr.Code)
	}
}

func TestHandler_SubscriptionHistory_RejectsNonPositiveLimit(t *testing.T) {
	h := newHandler(newMemorySubRepo())

	req := httptest.NewRequest(http.MethodGet, "/api/v1/me/subscriptions/history?limit=0", nil)
	req = req.WithContext(appmiddleware.WithPrincipal(req.Context(), appmiddleware.Principal{UserID: "u-1"}))
	rr := httptest.NewRecorder()

	h.SubscriptionHistory(rr, req)
	if rr.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d: %s", rr.Code, rr.Body.String())
	}
}

func TestHandler_SubscriptionHistory_ServesCurrentEntry(t *testing.T) {
	repo := newMemorySubRepo()
	repo.active["u-1"] = subscriptionEntity.Subscription{
		UserID:      "u-1",
		Tier:        subscriptionEntity.TierPro,
		Status:      subscriptionEntity.StatusActive,
		StartedAt:   time.Now(),
		Environment: "production",
		ProductID:   subscriptionEntity.PlayProductMonthly,
	}
	h := newHandler(repo)

	req := httptest.NewRequest(http.MethodGet, "/api/v1/me/subscriptions/history?limit=5", nil)
	req = req.WithContext(appmiddleware.WithPrincipal(req.Context(), appmiddleware.Principal{UserID: "u-1"}))
	rr := httptest.NewRecorder()

	h.SubscriptionHistory(rr, req)
	if rr.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rr.Code, rr.Body.String())
	}

	body := rr.Body.String()
	if !strings.Contains(body, `"entries":[{"type":"current"`) {
		t.Errorf("expected a current entry first, got %s", body)
	}
	if strings.Contains(body, "payload") {
		t.Errorf("history must not expose the raw payload: %s", body)
	}
}

func playWebhookEnvelope(developer string) []byte {
	return []byte(`{"message":{"messageId":"msg-1","data":"` + base64.StdEncoding.EncodeToString([]byte(developer)) + `"}}`)
}

func TestHandler_Webhook_PendingRefundReviewIsAccepted(t *testing.T) {
	repo := newMemorySubRepo()
	h := newHandler(repo)

	router := chi.NewRouter()
	router.Post("/api/v1/subscriptions/webhook/{provider}", h.Webhook)

	body := playWebhookEnvelope(`{
		"version": "1.0",
		"packageName": "com.qurafy.app",
		"eventTimeMillis": "1700000000000",
		"pendingRefundReviewNotification": {
			"orderId": "GPA.3328-2841-1138-40122",
			"pendingRefundToken": "prt-1",
			"refundReason": 1
		}
	}`)
	req := httptest.NewRequest(http.MethodPost, "/api/v1/subscriptions/webhook/play_store", bytes.NewReader(body))
	req.Header.Set(iap.SignatureHeader, sign(body))
	rr := httptest.NewRecorder()

	router.ServeHTTP(rr, req)
	if rr.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rr.Code, rr.Body.String())
	}
	if !repo.events["msg-1"] {
		t.Error("the review notification must be recorded")
	}
}

func TestHandler_Webhook_UnknownShapeIsAccepted(t *testing.T) {
	repo := newMemorySubRepo()
	h := newHandler(repo)

	router := chi.NewRouter()
	router.Post("/api/v1/subscriptions/webhook/{provider}", h.Webhook)

	body := playWebhookEnvelope(`{
		"version": "1.0",
		"packageName": "com.qurafy.app",
		"eventTimeMillis": "1700000000000",
		"somethingNewNotification": {"orderId": "GPA.1"}
	}`)
	req := httptest.NewRequest(http.MethodPost, "/api/v1/subscriptions/webhook/play_store", bytes.NewReader(body))
	req.Header.Set(iap.SignatureHeader, sign(body))
	rr := httptest.NewRecorder()

	router.ServeHTTP(rr, req)
	if rr.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rr.Code, rr.Body.String())
	}
	if !repo.events["msg-1"] {
		t.Error("the unknown notification must be recorded")
	}
}

func TestHandler_Webhook_BrokenBodyIsRejected(t *testing.T) {
	repo := newMemorySubRepo()
	h := newHandler(repo)

	router := chi.NewRouter()
	router.Post("/api/v1/subscriptions/webhook/{provider}", h.Webhook)

	body := []byte(`{"message":{"messageId":"msg-broken","data":"%%%not-base64%%%"}}`)
	req := httptest.NewRequest(http.MethodPost, "/api/v1/subscriptions/webhook/play_store", bytes.NewReader(body))
	req.Header.Set(iap.SignatureHeader, sign(body))
	rr := httptest.NewRecorder()

	router.ServeHTTP(rr, req)
	if rr.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for a broken body, got %d: %s", rr.Code, rr.Body.String())
	}
	if len(repo.events) != 0 {
		t.Errorf("a broken body must not record an event: %v", repo.events)
	}
}

func (m *memorySubRepo) UpsertSupportContribution(_ context.Context, contribution subscriptionEntity.SupportContribution) (subscriptionEntity.SupportContribution, error) {
	return contribution, nil
}

func (m *memorySubRepo) FindSupportContribution(context.Context, subscriptionEntity.Provider, string) (subscriptionEntity.SupportContribution, bool, error) {
	return subscriptionEntity.SupportContribution{}, false, nil
}

func (m *memorySubRepo) MarkSupportContributionConsumed(context.Context, subscriptionEntity.Provider, string) error {
	return nil
}

func (m *memorySubRepo) RecordSupportConsumeAttempt(context.Context, subscriptionEntity.Provider, string) (int, error) {
	return 0, nil
}

func (m *memorySubRepo) MarkSupportContributionRefunded(context.Context, subscriptionEntity.Provider, string) error {
	return nil
}

func (m *memorySubRepo) CountActiveSupportContributions(context.Context, string) (int, error) {
	return 0, nil
}
