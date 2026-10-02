package handler_test

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/go-chi/chi/v5"

	subscriptionEntity "qurafy-services/internal/subscription/entity"
	subscriptionHandler "qurafy-services/internal/subscription/handler"
	subscriptionUsecase "qurafy-services/internal/subscription/usecase"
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

func TestHandler_Entitlements_Unauthorized(t *testing.T) {
	svc := subscriptionUsecase.New(newMemorySubRepo(), nil)
	h := subscriptionHandler.New(svc)

	req := httptest.NewRequest(http.MethodGet, "/api/v1/me/entitlements", nil)
	rr := httptest.NewRecorder()

	h.Entitlements(rr, req)
	if rr.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401, got %d", rr.Code)
	}
}

func TestHandler_Webhook_Success(t *testing.T) {
	repo := newMemorySubRepo()
	svc := subscriptionUsecase.New(repo, nil)
	h := subscriptionHandler.New(svc)

	router := chi.NewRouter()
	router.Post("/api/v1/subscriptions/webhook/{provider}", h.Webhook)

	body := []byte(`{"eventId":"evt-1","eventType":"purchase","payload":{"userId":"u-1"}}`)
	req := httptest.NewRequest(http.MethodPost, "/api/v1/subscriptions/webhook/play_store", bytes.NewReader(body))
	rr := httptest.NewRecorder()

	router.ServeHTTP(rr, req)
	if rr.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rr.Code, rr.Body.String())
	}
	if !repo.events["evt-1"] {
		t.Errorf("expected event to be recorded")
	}
}

func TestHandler_Webhook_MissingEventID(t *testing.T) {
	repo := newMemorySubRepo()
	svc := subscriptionUsecase.New(repo, nil)
	h := subscriptionHandler.New(svc)

	router := chi.NewRouter()
	router.Post("/api/v1/subscriptions/webhook/{provider}", h.Webhook)

	body := []byte(`{"eventType":"purchase"}`)
	req := httptest.NewRequest(http.MethodPost, "/api/v1/subscriptions/webhook/play_store", bytes.NewReader(body))
	rr := httptest.NewRecorder()

	router.ServeHTTP(rr, req)
	if rr.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d", rr.Code)
	}
}
