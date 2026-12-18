package usecase_test

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"sort"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"qurafy-services/internal/subscription/entity"
	"qurafy-services/internal/subscription/iap"
	subscriptionrepo "qurafy-services/internal/subscription/repository"
	"qurafy-services/internal/subscription/usecase"
	"qurafy-services/pkg/database"
	"qurafy-services/pkg/entitlement"
)

type memorySubRepo struct {
	activeSubs    map[string]entity.Subscription
	latestSubs    map[string]entity.Subscription
	events        map[string]entity.SubscriptionEvent
	upsertCalled  []entity.Subscription
	verifications map[string]entity.IAPVerification
	support       map[string]entity.SupportContribution
	// hasPurchasesErr lets a test prove the snapshot survives a failed lookup.
	hasPurchasesErr error
}

func newMemorySubRepo() *memorySubRepo {
	return &memorySubRepo{
		activeSubs:    make(map[string]entity.Subscription),
		latestSubs:    make(map[string]entity.Subscription),
		events:        make(map[string]entity.SubscriptionEvent),
		verifications: make(map[string]entity.IAPVerification),
		support:       make(map[string]entity.SupportContribution),
	}
}

func (m *memorySubRepo) FindActiveByUserID(_ context.Context, userID string) (entity.Subscription, bool, error) {
	sub, ok := m.activeSubs[userID]
	return sub, ok, nil
}

func (m *memorySubRepo) FindLatestByUserID(_ context.Context, userID string) (entity.Subscription, bool, error) {
	sub, ok := m.latestSubs[userID]
	return sub, ok, nil
}

func (m *memorySubRepo) UpsertByProviderSubID(_ context.Context, s entity.Subscription) (entity.Subscription, error) {
	// Mirror the SQL COALESCE: a paid renewal must not clear the trial marker.
	if existing, ok := m.latestSubs[s.UserID]; ok && s.TrialStartedAt == nil {
		s.TrialStartedAt = existing.TrialStartedAt
	}

	m.upsertCalled = append(m.upsertCalled, s)
	m.latestSubs[s.UserID] = s
	if s.Status == entity.StatusActive || s.Status == entity.StatusGrace {
		m.activeSubs[s.UserID] = s
	} else {
		delete(m.activeSubs, s.UserID)
	}
	return s, nil
}

func (m *memorySubRepo) FindByProviderSubID(_ context.Context, provider entity.Provider, providerSubID string) (entity.Subscription, bool, error) {
	for _, sub := range m.latestSubs {
		if sub.Provider == provider && sub.ProviderSubID != nil && *sub.ProviderSubID == providerSubID {
			return sub, true, nil
		}
	}
	return entity.Subscription{}, false, nil
}

func (m *memorySubRepo) FindByOriginalTransactionID(_ context.Context, provider entity.Provider, originalTransactionID string) (entity.Subscription, bool, error) {
	for _, sub := range m.latestSubs {
		if sub.Provider == provider && sub.OriginalTransactionID != nil && *sub.OriginalTransactionID == originalTransactionID {
			return sub, true, nil
		}
	}
	return entity.Subscription{}, false, nil
}

func (m *memorySubRepo) HasUsedTrial(_ context.Context, userID string) (bool, error) {
	for _, sub := range m.latestSubs {
		if sub.UserID == userID && sub.TrialStartedAt != nil {
			return true, nil
		}
	}
	return false, nil
}

func (m *memorySubRepo) HasPurchases(_ context.Context, userID string) (bool, error) {
	if m.hasPurchasesErr != nil {
		return false, m.hasPurchasesErr
	}

	if _, ok := m.latestSubs[userID]; ok {
		return true, nil
	}
	for _, verification := range m.verifications {
		if verification.UserID == userID {
			return true, nil
		}
	}

	return false, nil
}

// Upserted returns the subscriptions written so far, so a test can prove a
// replayed verify wrote nothing new.
func (m *memorySubRepo) Upserted() []entity.Subscription {
	return m.upsertCalled
}

func (m *memorySubRepo) InsertEvent(_ context.Context, e entity.SubscriptionEvent) (bool, error) {
	if _, exists := m.events[e.EventID]; exists {
		return false, nil
	}
	m.events[e.EventID] = e
	return true, nil
}

func (m *memorySubRepo) ListEventsByUserID(_ context.Context, userID string, limit int) ([]entity.SubscriptionEvent, error) {
	events := make([]entity.SubscriptionEvent, 0, len(m.events))
	for _, e := range m.events {
		if e.UserID != userID {
			continue
		}
		events = append(events, e)
	}

	sort.Slice(events, func(i, j int) bool {
		return events[i].ProcessedAt.After(events[j].ProcessedAt)
	})

	if len(events) > limit {
		events = events[:limit]
	}

	return events, nil
}

// txSubscriptionWriter models a single database connection. Writes land in the
// same in-memory repo the service reads from, but only when the tx commits: on
// rollback the staged event is discarded, exactly like a real ROLLBACK. It is
// how the rollback test proves the event row does not outlive a failed
// subscription write.
type txSubscriptionWriter struct {
	tx         *fakeTx
	repo       *memorySubRepo
	failUpsert bool
}

func (w *txSubscriptionWriter) InsertEvent(_ context.Context, e entity.SubscriptionEvent) (bool, error) {
	if _, exists := w.repo.events[e.EventID]; exists {
		return false, nil
	}
	w.tx.stagedEvent = &e
	return true, nil
}

func (w *txSubscriptionWriter) SetEventState(_ context.Context, eventID string, status entity.Status, expiresAt *time.Time, environment string) error {
	if w.tx.stagedEvent == nil || w.tx.stagedEvent.EventID != eventID {
		return nil
	}

	w.tx.stagedEvent.Status = status
	w.tx.stagedEvent.ExpiresAt = expiresAt
	w.tx.stagedEvent.Environment = environment

	return nil
}

// ClaimPurchaseEventUser mirrors the SQL: only a canonical purchase row that
// still has no reader is updated.
func (w *txSubscriptionWriter) ClaimPurchaseEventUser(_ context.Context, eventID, userID string) error {
	event, ok := w.repo.events[eventID]
	if !ok || event.UserID != "" {
		return nil
	}

	event.UserID = userID
	w.repo.events[eventID] = event

	return nil
}

func (w *txSubscriptionWriter) UpsertByProviderSubID(_ context.Context, s entity.Subscription) (entity.Subscription, error) {
	if w.failUpsert {
		return entity.Subscription{}, errors.New("upsert exploded")
	}
	w.tx.stagedSub = &s
	return s, nil
}

func (w *txSubscriptionWriter) Insert(_ context.Context, s entity.Subscription) (entity.Subscription, error) {
	w.tx.stagedSub = &s
	return s, nil
}

func (w *txSubscriptionWriter) InsertVerification(_ context.Context, v entity.IAPVerification) (bool, error) {
	key := string(v.Provider) + "|" + v.TransactionID + "|" + v.Environment
	if _, exists := w.repo.verifications[key]; exists {
		return false, nil
	}
	w.tx.stagedVerification = &v
	return true, nil
}

// fakeTx stages writes so a rollback can drop them, mirroring a real
// transaction rather than writing straight through.
type fakeTx struct {
	repo               *memorySubRepo
	stagedEvent        *entity.SubscriptionEvent
	stagedSub          *entity.Subscription
	stagedVerification *entity.IAPVerification
}

func (t *fakeTx) PgxTx() pgx.Tx { return nil }

func (t *fakeTx) Commit(context.Context) error {
	if t.stagedEvent != nil {
		_, _ = t.repo.InsertEvent(context.Background(), *t.stagedEvent)
	}
	if t.stagedSub != nil {
		_, _ = t.repo.UpsertByProviderSubID(context.Background(), *t.stagedSub)
	}
	if t.stagedVerification != nil {
		key := string(t.stagedVerification.Provider) + "|" + t.stagedVerification.TransactionID + "|" + t.stagedVerification.Environment
		t.repo.verifications[key] = *t.stagedVerification
	}

	return nil
}

func (t *fakeTx) Rollback(context.Context) error {
	t.stagedEvent = nil
	t.stagedSub = nil
	t.stagedVerification = nil

	return nil
}

// fakeTxBeginner hands out fakeTx values bound to the given repo.
type fakeTxBeginner struct {
	repo *memorySubRepo
}

func (b *fakeTxBeginner) BeginTx(context.Context) (database.Tx, error) {
	return &fakeTx{repo: b.repo}, nil
}

// newWebhookService wires a service whose transaction factory writes to repo on
// commit, mimicking the single-connection commit the real repository performs.
func newWebhookService(repo *memorySubRepo, cache *memoryCache, failUpsert bool) *usecase.Service {
	if cache == nil {
		cache = newMemoryCache()
	}

	svc := usecase.New(repo, &fakeTxBeginner{repo: repo}, cache).WithLogger(discardLogger())
	svc.WithLegacyWebhookPayloadUserID(true)
	svc.WithTxFactory(func(txn database.Tx) subscriptionrepo.SubscriptionTx {
		fake, _ := txn.(*fakeTx)

		return &txSubscriptionWriter{tx: fake, repo: repo, failUpsert: failUpsert}
	})

	return svc
}

// discardLogger keeps the webhook tests quiet while still exercising the log
// lines the service emits.
func discardLogger() *slog.Logger {
	return slog.New(slog.NewTextHandler(io.Discard, nil))
}

type memoryCache struct {
	store   map[string]string
	deleted []string
	// getCalls and mgetCalls count the single vs batched reads, so a test can
	// prove ResolveTiers used the batched path rather than one Get per reader.
	getCalls  int
	mgetCalls int
}

func newMemoryCache() *memoryCache {
	return &memoryCache{store: make(map[string]string)}
}

func (m *memoryCache) Ping(context.Context) error { return nil }

func (m *memoryCache) Get(_ context.Context, key string) (string, bool, error) {
	m.getCalls++

	v, ok := m.store[key]
	return v, ok, nil
}

func (m *memoryCache) MGet(_ context.Context, keys ...string) ([]string, error) {
	m.mgetCalls++

	values := make([]string, len(keys))

	for index, key := range keys {
		values[index] = m.store[key]
	}

	return values, nil
}

func (m *memoryCache) Set(_ context.Context, key string, val any, _ time.Duration) error {
	m.store[key] = val.(string)
	return nil
}

func (m *memoryCache) Exists(_ context.Context, key string) (bool, error) {
	_, ok := m.store[key]
	return ok, nil
}

func (m *memoryCache) Incr(context.Context, string, time.Duration) (int64, error) {
	return 1, nil
}

func (m *memoryCache) Del(_ context.Context, keys ...string) error {
	for _, k := range keys {
		m.deleted = append(m.deleted, k)
		delete(m.store, k)
	}
	return nil
}

func (m *memoryCache) DelPattern(_ context.Context, _ string) error { return nil }

// faultyCache wraps memoryCache and forces Get to fail, emulating a Redis blip.
type faultyCache struct {
	*memoryCache
	err func(key string) error
}

func (f *faultyCache) Get(ctx context.Context, key string) (string, bool, error) {
	if f.err != nil {
		if err := f.err(key); err != nil {
			return "", false, err
		}
	}
	return f.memoryCache.Get(ctx, key)
}

func TestService_ResolveTier(t *testing.T) {
	ctx := context.Background()
	now := time.Date(2026, 10, 2, 8, 0, 0, 0, time.UTC)
	future := now.Add(30 * 24 * time.Hour)
	past := now.Add(-1 * time.Hour)

	t.Run("empty user id returns free tier", func(t *testing.T) {
		svc := usecase.New(newMemorySubRepo(), nil, nil)
		tier, err := svc.ResolveTier(ctx, "")
		if err != nil || tier != entitlement.TierFree {
			t.Fatalf("expected Free, got %v, err %v", tier, err)
		}
	})

	t.Run("no record returns free tier and caches it", func(t *testing.T) {
		cache := newMemoryCache()
		svc := usecase.New(newMemorySubRepo(), nil, cache).WithClock(func() time.Time { return now })
		tier, err := svc.ResolveTier(ctx, "user-free-1")
		if err != nil || tier != entitlement.TierFree {
			t.Fatalf("expected Free, got %v, err %v", tier, err)
		}
		if cached, ok := cache.store["entitlement:user:user-free-1"]; !ok || cached != "free" {
			t.Errorf("expected cached free, got %q", cached)
		}
	})

	t.Run("cache hit avoids repo lookup", func(t *testing.T) {
		cache := newMemoryCache()
		cache.store["entitlement:user:user-cached"] = "pro"
		svc := usecase.New(nil, nil, cache) // nil repo proves it won't touch storage
		tier, err := svc.ResolveTier(ctx, "user-cached")
		if err != nil || tier != entitlement.TierPro {
			t.Fatalf("expected Pro, got %v, err %v", tier, err)
		}
	})

	t.Run("active subscription returns Pro and caches", func(t *testing.T) {
		repo := newMemorySubRepo()
		repo.activeSubs["user-pro-1"] = entity.Subscription{
			UserID:    "user-pro-1",
			Tier:      entity.TierPro,
			Status:    entity.StatusActive,
			ExpiresAt: &future,
		}
		cache := newMemoryCache()
		svc := usecase.New(repo, nil, cache).WithClock(func() time.Time { return now })

		tier, err := svc.ResolveTier(ctx, "user-pro-1")
		if err != nil || tier != entitlement.TierPro {
			t.Fatalf("expected Pro, got %v, err %v", tier, err)
		}
		if cached := cache.store["entitlement:user:user-pro-1"]; cached != "pro" {
			t.Errorf("expected cached pro, got %q", cached)
		}
	})

	t.Run("grace period returns Pro under MR-15", func(t *testing.T) {
		repo := newMemorySubRepo()
		repo.activeSubs["user-grace-1"] = entity.Subscription{
			UserID:    "user-grace-1",
			Tier:      entity.TierPro,
			Status:    entity.StatusGrace,
			ExpiresAt: &future,
		}
		svc := usecase.New(repo, nil, nil).WithClock(func() time.Time { return now })

		tier, err := svc.ResolveTier(ctx, "user-grace-1")
		if err != nil || tier != entitlement.TierPro {
			t.Fatalf("expected Pro during grace, got %v, err %v", tier, err)
		}
	})

	t.Run("expired subscription returns Free", func(t *testing.T) {
		repo := newMemorySubRepo()
		repo.activeSubs["user-exp-1"] = entity.Subscription{
			UserID:    "user-exp-1",
			Tier:      entity.TierPro,
			Status:    entity.StatusActive,
			ExpiresAt: &past,
		}
		svc := usecase.New(repo, nil, nil).WithClock(func() time.Time { return now })

		tier, err := svc.ResolveTier(ctx, "user-exp-1")
		if err != nil || tier != entitlement.TierFree {
			t.Fatalf("expected Free for expired, got %v, err %v", tier, err)
		}
	})

	t.Run("redis error falls through to database so Pro survives a cache blip", func(t *testing.T) {
		repo := newMemorySubRepo()
		repo.activeSubs["user-pro-blip"] = entity.Subscription{
			UserID:    "user-pro-blip",
			Tier:      entity.TierPro,
			Status:    entity.StatusActive,
			ExpiresAt: &future,
		}
		cache := &faultyCache{
			memoryCache: newMemoryCache(),
			err:         func(string) error { return errors.New("redis unavailable") },
		}
		svc := usecase.New(repo, nil, cache).WithClock(func() time.Time { return now })

		tier, err := svc.ResolveTier(ctx, "user-pro-blip")
		if err != nil || tier != entitlement.TierPro {
			t.Fatalf("expected Pro despite cache outage, got %v, err %v", tier, err)
		}
	})
}

func TestService_ResolveTiers(t *testing.T) {
	ctx := context.Background()

	t.Run("batched read uses one MGet, not one Get per reader", func(t *testing.T) {
		cache := newMemoryCache()
		cache.store["entitlement:user:pro-1"] = "pro"
		cache.store["entitlement:user:free-1"] = "free"
		cache.store["entitlement:user:pro-2"] = "pro"

		svc := usecase.New(nil, nil, cache)

		tiers, err := svc.ResolveTiers(ctx, []string{"pro-1", "free-1", "pro-2"})
		if err != nil {
			t.Fatalf("resolve tiers: %v", err)
		}

		if tiers["pro-1"] != entitlement.TierPro || tiers["free-1"] != entitlement.TierFree || tiers["pro-2"] != entitlement.TierPro {
			t.Errorf("unexpected tiers: %v", tiers)
		}

		if cache.mgetCalls != 1 {
			t.Errorf("expected one MGet, got %d", cache.mgetCalls)
		}

		if cache.getCalls != 0 {
			t.Errorf("expected no per-reader Get calls, got %d", cache.getCalls)
		}
	})

	t.Run("cache miss falls through to the database and warms the cache", func(t *testing.T) {
		now := time.Date(2026, 10, 2, 8, 0, 0, 0, time.UTC)
		future := now.Add(30 * 24 * time.Hour)

		repo := newMemorySubRepo()
		repo.activeSubs["user-miss"] = entity.Subscription{
			UserID:    "user-miss",
			Tier:      entity.TierPro,
			Status:    entity.StatusActive,
			ExpiresAt: &future,
		}

		cache := newMemoryCache()
		svc := usecase.New(repo, nil, cache).WithClock(func() time.Time { return now })

		tiers, err := svc.ResolveTiers(ctx, []string{"user-miss"})
		if err != nil {
			t.Fatalf("resolve tiers: %v", err)
		}

		if tiers["user-miss"] != entitlement.TierPro {
			t.Errorf("expected Pro from DB, got %v", tiers["user-miss"])
		}

		if cached := cache.store["entitlement:user:user-miss"]; cached != "pro" {
			t.Errorf("expected the miss to warm the cache, got %q", cached)
		}
	})
}

func TestService_GetEntitlements(t *testing.T) {
	ctx := context.Background()
	now := time.Date(2026, 10, 2, 8, 0, 0, 0, time.UTC)
	future := now.Add(365 * 24 * time.Hour)

	t.Run("free user receives empty features list", func(t *testing.T) {
		svc := usecase.New(newMemorySubRepo(), nil, nil).WithClock(func() time.Time { return now })
		view, err := svc.GetEntitlements(ctx, "user-free-snap")
		if err != nil {
			t.Fatalf("unexpected err: %v", err)
		}
		if view.Tier != entitlement.TierFree {
			t.Errorf("Tier = %v, want free", view.Tier)
		}
		if len(view.Features) != 0 {
			t.Errorf("expected 0 features for free, got %d", len(view.Features))
		}
		wantLimits := entity.PauseLimits{
			MaxDaysPerPause:    5,
			MaxPausesPerPlan:   2,
			MaxTotalShiftDays:  10,
			MaxRemindersPerDay: 1,
		}
		if view.Limits != wantLimits {
			t.Errorf("free limits = %+v, want %+v", view.Limits, wantLimits)
		}
	})

	t.Run("pro user receives 13 standard feature keys", func(t *testing.T) {
		repo := newMemorySubRepo()
		repo.activeSubs["user-pro-snap"] = entity.Subscription{
			UserID:            "user-pro-snap",
			Tier:              entity.TierPro,
			Status:            entity.StatusActive,
			ExpiresAt:         &future,
			CancelAtPeriodEnd: false,
		}
		svc := usecase.New(repo, nil, nil).WithClock(func() time.Time { return now })

		view, err := svc.GetEntitlements(ctx, "user-pro-snap")
		if err != nil {
			t.Fatalf("unexpected err: %v", err)
		}
		if view.Tier != entitlement.TierPro || view.Status != entity.StatusActive {
			t.Errorf("unexpected tier/status: %v/%v", view.Tier, view.Status)
		}
		if len(view.Features) != 13 {
			t.Fatalf("expected exactly 13 Pro features, got %d (%v)", len(view.Features), view.Features)
		}
		if view.ExpiresAt == nil || !view.ExpiresAt.Equal(future) {
			t.Errorf("ExpiresAt = %v, want %v", view.ExpiresAt, future)
		}
		// Pro is unmetered on pauses, so every pause ceiling is zero. The
		// reminder ceiling is 3, not zero, because Pro is still reminded at most
		// three times a day.
		wantLimits := entity.PauseLimits{MaxRemindersPerDay: 3}
		if view.Limits != wantLimits {
			t.Errorf("pro limits = %+v, want %+v", view.Limits, wantLimits)
		}
	})
}

func TestService_ProcessWebhookEvent(t *testing.T) {
	ctx := context.Background()
	now := time.Date(2026, 10, 2, 8, 0, 0, 0, time.UTC)
	future := now.Add(30 * 24 * time.Hour)

	makePayload := func(userID string, expiresAt *time.Time) json.RawMessage {
		subID := "sub-12345"
		p := usecase.WebhookPayload{
			ProviderSubID: &subID,
			UserID:        &userID,
			ExpiresAt:     expiresAt,
		}
		bytes, _ := json.Marshal(p)
		return bytes
	}

	t.Run("processes purchase, upserts row, invalidates cache", func(t *testing.T) {
		repo := newMemorySubRepo()
		cache := newMemoryCache()
		cache.store["entitlement:user:user-wh-1"] = "free"

		svc := newWebhookService(repo, cache, false).WithClock(func() time.Time { return now })

		raw := makePayload("user-wh-1", &future)
		err := svc.ProcessWebhookEvent(ctx, "play_store", "evt-001", "subscription_purchased", raw)
		if err != nil {
			t.Fatalf("unexpected err: %v", err)
		}

		if len(repo.upsertCalled) != 1 {
			t.Fatalf("expected 1 upsert, got %d", len(repo.upsertCalled))
		}
		upserted := repo.upsertCalled[0]
		if upserted.Tier != entity.TierPro || upserted.Status != entity.StatusActive {
			t.Errorf("unexpected state: tier=%v status=%v", upserted.Tier, upserted.Status)
		}
		if _, cached := cache.store["entitlement:user:user-wh-1"]; cached {
			t.Errorf("expected cache to be invalidated on webhook")
		}
	})

	t.Run("a failing subscription write rolls back the event row", func(t *testing.T) {
		repo := newMemorySubRepo()
		svc := newWebhookService(repo, nil, true).WithClock(func() time.Time { return now })

		raw := makePayload("user-wh-rollback", &future)
		err := svc.ProcessWebhookEvent(ctx, "play_store", "evt-rollback", "purchase", raw)
		if err == nil {
			t.Fatal("expected the failing upsert to surface as an error")
		}

		// The whole point of the fix: the event must NOT be recorded, so the
		// store's retry is not swallowed as a duplicate while the reader is
		// still on the free tier.
		if _, exists := repo.events["evt-rollback"]; exists {
			t.Errorf("event row must not survive a failed subscription write")
		}
		if len(repo.upsertCalled) != 0 {
			t.Errorf("expected no successful upsert, got %d", len(repo.upsertCalled))
		}
	})

	t.Run("duplicate event ID is safely ignored", func(t *testing.T) {
		repo := newMemorySubRepo()
		svc := newWebhookService(repo, nil, false).WithClock(func() time.Time { return now })

		raw := makePayload("user-wh-dup", &future)
		if err := svc.ProcessWebhookEvent(ctx, "play_store", "evt-dup-1", "purchase", raw); err != nil {
			t.Fatalf("first call failed: %v", err)
		}
		if len(repo.upsertCalled) != 1 {
			t.Fatalf("expected 1 upsert, got %d", len(repo.upsertCalled))
		}

		// Replay same event id
		if err := svc.ProcessWebhookEvent(ctx, "play_store", "evt-dup-1", "purchase", raw); err != nil {
			t.Fatalf("replay failed: %v", err)
		}
		if len(repo.upsertCalled) != 1 {
			t.Fatalf("duplicate event must not trigger second upsert: got %d", len(repo.upsertCalled))
		}
	})

	t.Run("refund marks status refunded and removes from active", func(t *testing.T) {
		repo := newMemorySubRepo()
		svc := newWebhookService(repo, nil, false).WithClock(func() time.Time { return now })

		rawPurchase := makePayload("user-ref-1", &future)
		_ = svc.ProcessWebhookEvent(ctx, "play_store", "evt-buy", "purchase", rawPurchase)

		rawRefund := makePayload("user-ref-1", &future)
		if err := svc.ProcessWebhookEvent(ctx, "play_store", "evt-ref", "subscription_refunded", rawRefund); err != nil {
			t.Fatalf("refund err: %v", err)
		}

		sub, active, err := repo.FindActiveByUserID(ctx, "user-ref-1")
		if err != nil {
			t.Fatalf("find active err: %v", err)
		}
		if active {
			t.Errorf("expected no active sub after refund, found: %+v", sub)
		}
	})

	t.Run("webhook without a transaction runner fails loudly", func(t *testing.T) {
		repo := newMemorySubRepo()
		svc := usecase.New(repo, nil, nil).WithClock(func() time.Time { return now })

		raw := makePayload("user-no-tx", &future)
		if err := svc.ProcessWebhookEvent(ctx, "play_store", "evt-no-tx", "purchase", raw); err == nil {
			t.Fatal("expected an error when no transaction runner is wired")
		}
		if _, exists := repo.events["evt-no-tx"]; exists {
			t.Errorf("nothing must be written when the runner is missing")
		}
	})

	t.Run("an unmapped event type is logged, not silently dropped", func(t *testing.T) {
		repo := newMemorySubRepo()

		var buf bytes.Buffer
		captureLogger := slog.New(slog.NewTextHandler(&buf, nil))

		svc := newWebhookService(repo, nil, false).WithLogger(captureLogger).WithClock(func() time.Time { return now })

		raw := makePayload("user-unmapped", &future)
		err := svc.ProcessWebhookEvent(ctx, "play_store", "evt-unmapped", "some_future_event", raw)
		if err == nil {
			t.Fatal("expected an unmapped event type to surface as an error")
		}

		// The point of this test: the failure leaves a trace naming the type, so
		// a store adding an event we do not map is visible instead of vanishing.
		logged := buf.String()
		if !strings.Contains(logged, "not mapped") || !strings.Contains(logged, "some_future_event") {
			t.Errorf("expected the unmapped event type to be logged, got %q", logged)
		}

		// And the event row must roll back so the store's retry is not lost.
		if _, exists := repo.events["evt-unmapped"]; exists {
			t.Errorf("an unmapped event must not be recorded")
		}
	})
}

func TestService_GrantPro(t *testing.T) {
	ctx := context.Background()
	now := time.Date(2026, 10, 2, 8, 0, 0, 0, time.UTC)

	t.Run("grants an active Pro with a manual provider and no expiry", func(t *testing.T) {
		repo := newMemorySubRepo()
		svc := newWebhookService(repo, nil, false).WithClock(func() time.Time { return now })

		granted, err := svc.GrantPro(ctx, usecase.GrantRequest{UserID: "user-grant-1"})
		if err != nil {
			t.Fatalf("unexpected err: %v", err)
		}
		if granted.Tier != entity.TierPro || granted.Status != entity.StatusActive {
			t.Errorf("unexpected state: tier=%v status=%v", granted.Tier, granted.Status)
		}
		if string(granted.Provider) != usecase.ManualGrantProvider {
			t.Errorf("provider = %q, want %q", granted.Provider, usecase.ManualGrantProvider)
		}
		if granted.ExpiresAt != nil {
			t.Errorf("expected no expiry for an open-ended grant, got %v", granted.ExpiresAt)
		}

		// The entitlement engine must see the grant with no special case.
		tier, err := svc.ResolveTier(ctx, "user-grant-1")
		if err != nil || tier != entitlement.TierPro {
			t.Fatalf("expected Pro after grant, got %v, err %v", tier, err)
		}
	})

	t.Run("a dated grant expires", func(t *testing.T) {
		repo := newMemorySubRepo()
		svc := newWebhookService(repo, nil, false).WithClock(func() time.Time { return now })

		duration := 30 * 24 * time.Hour
		granted, err := svc.GrantPro(ctx, usecase.GrantRequest{UserID: "user-grant-2", Duration: &duration})
		if err != nil {
			t.Fatalf("unexpected err: %v", err)
		}
		if granted.ExpiresAt == nil || !granted.ExpiresAt.Equal(now.Add(duration)) {
			t.Fatalf("expected expiry %v, got %v", now.Add(duration), granted.ExpiresAt)
		}
	})

	t.Run("a blank user id is rejected", func(t *testing.T) {
		svc := newWebhookService(newMemorySubRepo(), nil, false)
		if _, err := svc.GrantPro(ctx, usecase.GrantRequest{UserID: "  "}); err == nil {
			t.Fatal("expected an error for a blank user id")
		}
	})

	t.Run("grant without a transaction runner fails", func(t *testing.T) {
		svc := usecase.New(newMemorySubRepo(), nil, nil)
		if _, err := svc.GrantPro(ctx, usecase.GrantRequest{UserID: "user-x"}); err == nil {
			t.Fatal("expected an error when no transaction runner is wired")
		}
	})
}

// Play RTDN must use the subscription state Play returns now, not the event
// type alone. The stored expiry must come from the store and stay put when the
// state does not grant access.
func TestService_PlayWebhookUsesPlayState(t *testing.T) {
	ctx := context.Background()
	now := time.Date(2026, 10, 2, 8, 0, 0, 0, time.UTC)
	future := now.Add(20 * 24 * time.Hour)
	past := now.Add(-time.Hour)

	cases := []struct {
		name       string
		state      iap.State
		expiry     *time.Time
		wantStatus entity.Status
		wantActive bool
	}{
		{"active future stays active", iap.StateActive, &future, entity.StatusActive, true},
		{"active past is expired", iap.StateActive, &past, entity.StatusExpired, false},
		{"canceled future keeps access", iap.StateCanceled, &future, entity.StatusActive, true},
		{"canceled past is expired", iap.StateCanceled, &past, entity.StatusExpired, false},
		{"grace future is grace", iap.StateGrace, &future, entity.StatusGrace, true},
		{"grace past is expired", iap.StateGrace, &past, entity.StatusExpired, false},
		{"on hold is not entitled", iap.StateOnHold, &future, entity.StatusExpired, false},
		{"paused is not entitled", iap.StatePaused, &future, entity.StatusExpired, false},
		{"expired is expired", iap.StateExpired, &past, entity.StatusExpired, false},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			repo := newMemorySubRepo()
			token := "token-state"
			subID := token
			productID := entity.PlayProductMonthly
			repo.latestSubs["user-state"] = entity.Subscription{
				UserID:        "user-state",
				Tier:          entity.TierPro,
				Status:        entity.StatusActive,
				Provider:      entity.ProviderPlayStore,
				ProviderSubID: &subID,
			}

			client := &fakeStoreClient{receipt: iap.Receipt{
				Provider:              iap.ProviderPlayStore,
				ProductID:             productID,
				PurchaseToken:         token,
				TransactionID:         token,
				OriginalTransactionID: token,
				ExpiresAt:             tc.expiry,
				State:                 tc.state,
				AutoRenewing:          tc.state == iap.StateActive,
				Environment:           "production",
			}}

			svc := newWebhookService(repo, nil, false).
				WithClock(func() time.Time { return now }).
				WithStoreClients(map[string]iap.StoreClient{"play_store": client})

			raw, _ := json.Marshal(usecase.WebhookPayload{
				ProviderSubID: &token,
				ProductID:     &productID,
			})

			if err := svc.ProcessWebhookEvent(ctx, "play_store", "evt-"+tc.name, "subscription_"+tc.name, raw); err != nil {
				t.Fatalf("ProcessWebhookEvent: %v", err)
			}

			sub := repo.latestSubs["user-state"]
			if sub.Status != tc.wantStatus {
				t.Errorf("status = %q, want %q", sub.Status, tc.wantStatus)
			}

			_, active := repo.activeSubs["user-state"]
			if active != tc.wantActive {
				t.Errorf("active = %v, want %v", active, tc.wantActive)
			}

			if tc.expiry != nil && (sub.ExpiresAt == nil || !sub.ExpiresAt.Equal(*tc.expiry)) {
				t.Errorf("expiry = %v, want %v", sub.ExpiresAt, tc.expiry)
			}
		})
	}
}

func TestService_PlayWebhookKeepsExpiryWhenFetchFails(t *testing.T) {
	ctx := context.Background()
	now := time.Date(2026, 10, 2, 8, 0, 0, 0, time.UTC)
	future := now.Add(20 * 24 * time.Hour)
	token := "token-outage"
	subID := token

	repo := newMemorySubRepo()
	repo.latestSubs["user-outage"] = entity.Subscription{
		UserID:        "user-outage",
		Tier:          entity.TierPro,
		Status:        entity.StatusActive,
		Provider:      entity.ProviderPlayStore,
		ProviderSubID: &subID,
		ExpiresAt:     &future,
	}

	svc := newWebhookService(repo, nil, false).
		WithClock(func() time.Time { return now }).
		WithStoreClients(map[string]iap.StoreClient{
			"play_store": &fakeStoreClient{err: iap.ErrStoreUnavailable},
		})

	raw, _ := json.Marshal(usecase.WebhookPayload{ProviderSubID: &token})
	err := svc.ProcessWebhookEvent(ctx, "play_store", "evt-outage", "subscription_renewed", raw)
	if err == nil {
		t.Fatal("expected a store outage to surface so Pub/Sub retries")
	}

	if len(repo.upsertCalled) != 0 {
		t.Errorf("store outage must not write a subscription, got %d", len(repo.upsertCalled))
	}

	if _, exists := repo.events["evt-outage"]; exists {
		t.Error("the event must roll back so the retry is not absorbed as a duplicate")
	}
}

func TestService_PlayRenewalAwardsProBadge(t *testing.T) {
	ctx := context.Background()
	now := time.Date(2026, 12, 10, 8, 0, 0, 0, time.UTC)
	future := now.Add(30 * 24 * time.Hour)
	token := "token-paid"
	productID := entity.PlayProductMonthly

	repo := newMemorySubRepo()
	repo.latestSubs["user-paid"] = entity.Subscription{
		UserID:        "user-paid",
		Tier:          entity.TierPro,
		Status:        entity.StatusActive,
		Provider:      entity.ProviderPlayStore,
		ProviderSubID: &token,
	}

	client := &fakeStoreClient{receipt: iap.Receipt{
		Provider:              iap.ProviderPlayStore,
		ProductID:             productID,
		PurchaseToken:         token,
		TransactionID:         token,
		OriginalTransactionID: token,
		ExpiresAt:             &future,
		State:                 iap.StateActive,
		AutoRenewing:          true,
		Environment:           "production",
		// No trial: the current period was paid.
	}}
	awarder := &fakeAwarder{inserted: true}

	svc := newWebhookService(repo, nil, false).
		WithClock(func() time.Time { return now }).
		WithStoreClients(map[string]iap.StoreClient{"play_store": client}).
		WithTrophyAwarder(awarder)

	raw, _ := json.Marshal(usecase.WebhookPayload{
		ProviderSubID: &token,
		ProductID:     &productID,
	})

	if err := svc.ProcessWebhookEvent(ctx, "play_store", "evt-paid", "subscription_renewed", raw); err != nil {
		t.Fatalf("ProcessWebhookEvent: %v", err)
	}

	if awarder.calls != 1 || awarder.code != "first_pro_member" {
		t.Errorf("award calls = %d code = %q, want 1 first_pro_member", awarder.calls, awarder.code)
	}
}

// fakeNotifier records the entitlement pushes the webhook emits. The webhook
// must never depend on the push succeeding, so an err here still has to leave
// the ledger committed.
type fakeNotifier struct {
	calls []notifyCall
	err   error
}

type notifyCall struct {
	userID  string
	reason  string
	eventID string
}

func (f *fakeNotifier) NotifyEntitlement(_ context.Context, userID, reason, eventID string) error {
	f.calls = append(f.calls, notifyCall{userID: userID, reason: reason, eventID: eventID})

	return f.err
}

// The push reason is the store event, not the resulting tier: a cancelled
// subscription is still active until its expiry, but the app is told "cancelled".
func TestService_PlayWebhookNotifiesEntitlement(t *testing.T) {
	ctx := context.Background()
	now := time.Date(2026, 10, 2, 8, 0, 0, 0, time.UTC)
	future := now.Add(20 * 24 * time.Hour)
	past := now.Add(-time.Hour)

	cases := []struct {
		name      string
		eventType string
		state     iap.State
		expiry    *time.Time
		want      string
	}{
		{"grace is visible", "grace", iap.StateGrace, &future, "grace"},
		{"on hold is a silent expiry", "grace", iap.StateOnHold, &future, "expired"},
		{"purchase", "purchase", iap.StateActive, &future, "purchase"},
		{"renewal", "renewal", iap.StateActive, &future, "renewal"},
		{"cancelled keeps access but notifies", "cancelled", iap.StateCanceled, &future, "cancelled"},
		{"expired", "expired", iap.StateExpired, &past, "expired"},
		{"refunded", "refunded", iap.StateActive, &future, "refunded"},
		{"revoked", "revoked", iap.StateActive, &future, "revoked"},
		{"paused", "paused", iap.StatePaused, &future, "paused"},
		{"unknown event is ignored", "test", iap.StateActive, &future, ""},
		{"price change is ignored", "price_change", iap.StateActive, &future, ""},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			token := "token-notify"
			productID := entity.PlayProductMonthly
			repo := newMemorySubRepo()
			repo.latestSubs["user-notify"] = entity.Subscription{
				UserID:        "user-notify",
				Tier:          entity.TierPro,
				Status:        entity.StatusActive,
				Provider:      entity.ProviderPlayStore,
				ProviderSubID: &token,
			}

			notifier := &fakeNotifier{}
			svc := newWebhookService(repo, nil, false).
				WithClock(func() time.Time { return now }).
				WithStoreClients(map[string]iap.StoreClient{
					"play_store": &fakeStoreClient{receipt: iap.Receipt{
						Provider:              iap.ProviderPlayStore,
						ProductID:             productID,
						PurchaseToken:         token,
						TransactionID:         token,
						OriginalTransactionID: token,
						ExpiresAt:             tc.expiry,
						State:                 tc.state,
					}},
				}).
				WithEntitlementNotifier(notifier)

			raw, _ := json.Marshal(usecase.WebhookPayload{ProviderSubID: &token, ProductID: &productID})
			if err := svc.ProcessWebhookEvent(ctx, "play_store", "evt-"+tc.name, tc.eventType, raw); err != nil {
				t.Fatalf("ProcessWebhookEvent: %v", err)
			}

			if tc.want == "" {
				if len(notifier.calls) != 0 {
					t.Fatalf("expected no push, got %+v", notifier.calls)
				}
				return
			}

			if len(notifier.calls) != 1 {
				t.Fatalf("expected 1 push, got %+v", notifier.calls)
			}

			call := notifier.calls[0]
			if call.reason != tc.want {
				t.Errorf("reason = %q, want %q", call.reason, tc.want)
			}
			if call.userID != "user-notify" || call.eventID == "" {
				t.Errorf("unexpected push target: %+v", call)
			}
		})
	}
}

func TestService_PlayWebhookSkipsSandboxUnlessEnabled(t *testing.T) {
	ctx := context.Background()
	now := time.Date(2026, 10, 2, 8, 0, 0, 0, time.UTC)
	future := now.Add(20 * 24 * time.Hour)

	run := func(t *testing.T, sandboxNotifications bool) *fakeNotifier {
		token := "token-sandbox"
		productID := entity.PlayProductMonthly
		repo := newMemorySubRepo()
		repo.latestSubs["user-sandbox"] = entity.Subscription{
			UserID:        "user-sandbox",
			Tier:          entity.TierPro,
			Status:        entity.StatusActive,
			Provider:      entity.ProviderPlayStore,
			ProviderSubID: &token,
		}

		notifier := &fakeNotifier{}
		svc := newWebhookService(repo, nil, false).
			WithClock(func() time.Time { return now }).
			WithStoreClients(map[string]iap.StoreClient{
				"play_store": &fakeStoreClient{receipt: iap.Receipt{
					Provider:              iap.ProviderPlayStore,
					ProductID:             productID,
					PurchaseToken:         token,
					TransactionID:         token,
					OriginalTransactionID: token,
					ExpiresAt:             &future,
					State:                 iap.StateActive,
					Environment:           "sandbox",
				}},
			}).
			WithEntitlementNotifier(notifier).
			WithSandboxNotifications(sandboxNotifications)

		raw, _ := json.Marshal(usecase.WebhookPayload{ProviderSubID: &token, ProductID: &productID})
		if err := svc.ProcessWebhookEvent(ctx, "play_store", "evt-sandbox", "purchase", raw); err != nil {
			t.Fatalf("ProcessWebhookEvent: %v", err)
		}

		return notifier
	}

	if notifier := run(t, false); len(notifier.calls) != 0 {
		t.Errorf("sandbox purchase must not push by default, got %+v", notifier.calls)
	}

	if notifier := run(t, true); len(notifier.calls) != 1 {
		t.Errorf("sandbox purchase must push when enabled, got %+v", notifier.calls)
	}
}

func TestService_PlayWebhookSurvivesPushFailure(t *testing.T) {
	ctx := context.Background()
	now := time.Date(2026, 10, 2, 8, 0, 0, 0, time.UTC)
	future := now.Add(20 * 24 * time.Hour)

	token := "token-push-fail"
	productID := entity.PlayProductMonthly
	repo := newMemorySubRepo()
	repo.latestSubs["user-push-fail"] = entity.Subscription{
		UserID:        "user-push-fail",
		Tier:          entity.TierPro,
		Status:        entity.StatusActive,
		Provider:      entity.ProviderPlayStore,
		ProviderSubID: &token,
	}

	notifier := &fakeNotifier{err: errors.New("fcm down")}
	svc := newWebhookService(repo, nil, false).
		WithClock(func() time.Time { return now }).
		WithStoreClients(map[string]iap.StoreClient{
			"play_store": &fakeStoreClient{receipt: iap.Receipt{
				Provider:              iap.ProviderPlayStore,
				ProductID:             productID,
				PurchaseToken:         token,
				TransactionID:         token,
				OriginalTransactionID: token,
				ExpiresAt:             &future,
				State:                 iap.StateActive,
			}},
		}).
		WithEntitlementNotifier(notifier)

	raw, _ := json.Marshal(usecase.WebhookPayload{ProviderSubID: &token, ProductID: &productID})
	if err := svc.ProcessWebhookEvent(ctx, "play_store", "evt-push-fail", "renewal", raw); err != nil {
		t.Fatalf("a push failure must not fail the webhook: %v", err)
	}

	if len(repo.upsertCalled) != 1 {
		t.Errorf("expected the subscription to be written, got %d", len(repo.upsertCalled))
	}
}

func TestService_PlayWebhookDuplicateDoesNotPushAgain(t *testing.T) {
	ctx := context.Background()
	now := time.Date(2026, 10, 2, 8, 0, 0, 0, time.UTC)
	future := now.Add(20 * 24 * time.Hour)

	token := "token-dup-push"
	productID := entity.PlayProductMonthly
	repo := newMemorySubRepo()
	repo.latestSubs["user-dup-push"] = entity.Subscription{
		UserID:        "user-dup-push",
		Tier:          entity.TierPro,
		Status:        entity.StatusActive,
		Provider:      entity.ProviderPlayStore,
		ProviderSubID: &token,
	}

	notifier := &fakeNotifier{}
	svc := newWebhookService(repo, nil, false).
		WithClock(func() time.Time { return now }).
		WithStoreClients(map[string]iap.StoreClient{
			"play_store": &fakeStoreClient{receipt: iap.Receipt{
				Provider:              iap.ProviderPlayStore,
				ProductID:             productID,
				PurchaseToken:         token,
				TransactionID:         token,
				OriginalTransactionID: token,
				ExpiresAt:             &future,
				State:                 iap.StateGrace,
			}},
		}).
		WithEntitlementNotifier(notifier)

	raw, _ := json.Marshal(usecase.WebhookPayload{ProviderSubID: &token, ProductID: &productID})
	for i := 0; i < 2; i++ {
		if err := svc.ProcessWebhookEvent(ctx, "play_store", "evt-dup-push", "grace", raw); err != nil {
			t.Fatalf("ProcessWebhookEvent: %v", err)
		}
	}

	if len(notifier.calls) != 1 {
		t.Errorf("duplicate RTDN must push once, got %d", len(notifier.calls))
	}
}

// A one-time product refund revokes the entitlement by token. Play has no
// subscription state for it, so subscriptionsv2 must not be called.
func TestProcessWebhookEvent_LifetimeRefundRevokesWithoutSubscriptionFetch(t *testing.T) {
	ctx := context.Background()
	repo := newMemorySubRepo()
	lifetime := entity.Subscription{
		UserID:        "user-1",
		Tier:          entity.TierPro,
		Status:        entity.StatusActive,
		Provider:      entity.ProviderPlayStore,
		ProviderSubID: stringPtr("token-lifetime"),
		StartedAt:     time.Now().Add(-time.Hour),
		ProductID:     entity.PlayProductLifetime,
		Environment:   "production",
	}
	repo.latestSubs["user-1"] = lifetime
	repo.activeSubs["user-1"] = lifetime

	client := &fakeStoreClient{err: errors.New("subscriptionsv2 must not be called for a one-time product")}
	svc := newWebhookService(repo, nil, false).WithStoreClients(map[string]iap.StoreClient{
		iap.ProviderPlayStore: client,
	})

	raw := json.RawMessage(`{"providerSubId":"token-lifetime","productType":2}`)
	if err := svc.ProcessWebhookEvent(ctx, "play_store", "evt-lifetime-refund", "refunded", raw); err != nil {
		t.Fatalf("ProcessWebhookEvent: %v", err)
	}

	if client.calls != 0 {
		t.Errorf("subscriptionsv2 was queried %d times for a one-time product", client.calls)
	}

	stored := repo.latestSubs["user-1"]
	if stored.Status != entity.StatusRefunded {
		t.Errorf("status = %q, want refunded", stored.Status)
	}
	if stored.ProductID != entity.PlayProductLifetime {
		t.Errorf("product = %q, want the lifetime SKU preserved", stored.ProductID)
	}
	if _, stillActive := repo.activeSubs["user-1"]; stillActive {
		t.Error("a refunded lifetime purchase must not keep Pro")
	}

	event := repo.events["evt-lifetime-refund"]
	if event.Status != entity.StatusRefunded || event.UserID != "user-1" {
		t.Errorf("event = %+v, want a refunded event owned by user-1", event)
	}
}

// A refund under review and a notification shape we do not map are recorded and
// answered without touching the entitlement or asking the store.
func TestProcessWebhookEvent_UnactionableEventsLeaveEntitlementAlone(t *testing.T) {
	cases := []struct {
		name      string
		eventType string
		payload   string
	}{
		{"refund review pending", "refund_review_pending", `{"orderId":"GPA.3328-2841-1138-40122","providerSubId":"token-1"}`},
		{"unknown shape", "unknown", `{"providerSubId":"token-1","productId":"qurafy_pro_monthly"}`},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			ctx := context.Background()
			repo := newMemorySubRepo()
			repo.latestSubs["user-1"] = entity.Subscription{
				UserID:        "user-1",
				Tier:          entity.TierPro,
				Status:        entity.StatusExpired,
				Provider:      entity.ProviderPlayStore,
				ProviderSubID: stringPtr("token-1"),
				StartedAt:     time.Now().Add(-48 * time.Hour),
				ProductID:     entity.PlayProductMonthly,
				Environment:   "production",
			}

			client := &fakeStoreClient{err: errors.New("store must not be queried for a no-op event")}
			svc := newWebhookService(repo, nil, false).WithStoreClients(map[string]iap.StoreClient{
				iap.ProviderPlayStore: client,
			})

			raw := json.RawMessage(tc.payload)
			if err := svc.ProcessWebhookEvent(ctx, "play_store", "evt-noop", tc.eventType, raw); err != nil {
				t.Fatalf("ProcessWebhookEvent: %v", err)
			}
			// A duplicate is still absorbed, not retried.
			if err := svc.ProcessWebhookEvent(ctx, "play_store", "evt-noop", tc.eventType, raw); err != nil {
				t.Fatalf("duplicate ProcessWebhookEvent: %v", err)
			}

			if client.calls != 0 {
				t.Errorf("store was queried %d times for a no-op event", client.calls)
			}

			if stored := repo.latestSubs["user-1"]; stored.Status != entity.StatusExpired {
				t.Errorf("status = %q, want expired untouched", stored.Status)
			}

			if len(repo.events) != 1 {
				t.Errorf("events = %d, want the duplicate absorbed into one", len(repo.events))
			}
			event, ok := repo.events["evt-noop"]
			if !ok || event.UserID != "user-1" {
				t.Errorf("event = %+v, want it recorded for user-1", event)
			}
		})
	}
}

// The refund path is exercised through the real normaliser, so a payload type
// mismatch between iap and WebhookPayload cannot slip through again.
func TestWebhookFromNormalizedPlayNotification_Refunds(t *testing.T) {
	const tokenVoid = "token-void"
	const tokenLife = "token-life"

	voidedBody := func(token string, productType int) []byte {
		developer := `{"packageName":"com.qurafy.app","eventTimeMillis":"1700000000000","voidedPurchaseNotification":{"purchaseToken":"` +
			token + `","orderId":"GPA.3387-7888-7191-54631","productType":` + strconv.Itoa(productType) + `,"refundType":1}}`
		return []byte(`{"message":{"messageId":"msg-void","data":"` + base64.StdEncoding.EncodeToString([]byte(developer)) + `"}}`)
	}

	t.Run("subscription", func(t *testing.T) {
		ctx := context.Background()
		repo := newMemorySubRepo()
		active := entity.Subscription{
			UserID:        "user-1",
			Tier:          entity.TierPro,
			Status:        entity.StatusActive,
			Provider:      entity.ProviderPlayStore,
			ProviderSubID: stringPtr(tokenVoid),
			StartedAt:     time.Now().Add(-time.Hour),
			ProductID:     entity.PlayProductMonthly,
			Environment:   "production",
		}
		repo.latestSubs["user-1"] = active
		repo.activeSubs["user-1"] = active

		receipt := activeReceipt()
		receipt.PurchaseToken = tokenVoid
		receipt.TransactionID = "txn-void"
		receipt.OriginalTransactionID = "orig-void"
		client := &fakeStoreClient{receipt: receipt}
		svc := newWebhookService(repo, nil, false).WithStoreClients(map[string]iap.StoreClient{
			iap.ProviderPlayStore: client,
		})

		notification, err := iap.NormalizePlayRTDN(voidedBody(tokenVoid, 1))
		if err != nil {
			t.Fatalf("NormalizePlayRTDN: %v", err)
		}
		if err := svc.ProcessWebhookEvent(ctx, "play_store", notification.EventID, notification.EventType, notification.Payload); err != nil {
			t.Fatalf("ProcessWebhookEvent: %v", err)
		}

		if stored := repo.latestSubs["user-1"]; stored.Status != entity.StatusRefunded {
			t.Errorf("status = %q, want refunded", stored.Status)
		}
		if _, activeFound := repo.activeSubs["user-1"]; activeFound {
			t.Error("a refunded subscription must not keep Pro")
		}
	})

	t.Run("lifetime", func(t *testing.T) {
		ctx := context.Background()
		repo := newMemorySubRepo()
		lifetime := entity.Subscription{
			UserID:        "user-1",
			Tier:          entity.TierPro,
			Status:        entity.StatusActive,
			Provider:      entity.ProviderPlayStore,
			ProviderSubID: stringPtr(tokenLife),
			StartedAt:     time.Now().Add(-time.Hour),
			ProductID:     entity.PlayProductLifetime,
			Environment:   "production",
		}
		repo.latestSubs["user-1"] = lifetime
		repo.activeSubs["user-1"] = lifetime

		client := &fakeStoreClient{err: errors.New("subscriptionsv2 must not be called for a one-time product")}
		svc := newWebhookService(repo, nil, false).WithStoreClients(map[string]iap.StoreClient{
			iap.ProviderPlayStore: client,
		})

		notification, err := iap.NormalizePlayRTDN(voidedBody(tokenLife, 2))
		if err != nil {
			t.Fatalf("NormalizePlayRTDN: %v", err)
		}
		if err := svc.ProcessWebhookEvent(ctx, "play_store", notification.EventID, notification.EventType, notification.Payload); err != nil {
			t.Fatalf("ProcessWebhookEvent: %v", err)
		}

		if client.calls != 0 {
			t.Errorf("subscriptionsv2 was queried %d times for a one-time product", client.calls)
		}
		if stored := repo.latestSubs["user-1"]; stored.Status != entity.StatusRefunded {
			t.Errorf("status = %q, want refunded", stored.Status)
		}
		if _, activeFound := repo.activeSubs["user-1"]; activeFound {
			t.Error("a refunded lifetime purchase must not keep Pro")
		}
	})
}

// The badge must follow the running offer phase, not offerDetails, which Play
// keeps attached after the trial ends.
func TestProcessWebhookEvent_BadgeFollowsOfferPhase(t *testing.T) {
	cases := []struct {
		name      string
		phase     string
		wantAward int
	}{
		{"free trial", `"offerPhase": {"freeTrial": {}}`, 0},
		{"paid period with trial offer still attached", `"offerPhase": {"basePrice": {}}`, 1},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			ctx := context.Background()
			now := time.Date(2026, 12, 11, 7, 0, 0, 0, time.UTC)
			token := "token-after-trial"
			productID := entity.PlayProductMonthly
			expiry := now.Add(30 * 24 * time.Hour)

			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				_, _ = fmt.Fprintf(w, `{
					"subscriptionState": "SUBSCRIPTION_STATE_ACTIVE",
					"acknowledgementState": "ACKNOWLEDGEMENT_STATE_ACKNOWLEDGED",
					"lineItems": [{
						"productId": "qurafy_pro_monthly",
						"expiryTime": "%s",
						"autoRenewingPlan": {"autoRenewEnabled": true},
						"offerDetails": {"basePlanId": "monthly-base", "offerId": "monthly-trial-7d"},
						%s
					}]
				}`, expiry.Format(time.RFC3339), tc.phase)
			}))
			defer server.Close()

			client, err := iap.NewPlayClient(ctx, iap.PlayConfig{
				PackageName: "app.qurafy.quran",
				HTTPClient:  server.Client(),
				BaseURL:     server.URL,
			})
			if err != nil {
				t.Fatalf("NewPlayClient: %v", err)
			}

			repo := newMemorySubRepo()
			repo.latestSubs["user-1"] = entity.Subscription{
				UserID:        "user-1",
				Tier:          entity.TierPro,
				Status:        entity.StatusActive,
				Provider:      entity.ProviderPlayStore,
				ProviderSubID: &token,
			}
			awarder := &fakeAwarder{inserted: true}

			svc := newWebhookService(repo, nil, false).
				WithStoreClients(map[string]iap.StoreClient{iap.ProviderPlayStore: client}).
				WithTrophyAwarder(awarder)

			raw, _ := json.Marshal(usecase.WebhookPayload{
				ProviderSubID: &token,
				ProductID:     &productID,
			})
			if err := svc.ProcessWebhookEvent(ctx, "play_store", "evt-phase", "renewal", raw); err != nil {
				t.Fatalf("ProcessWebhookEvent: %v", err)
			}

			if awarder.calls != tc.wantAward {
				t.Fatalf("badge award calls = %d, want %d", awarder.calls, tc.wantAward)
			}

			stored := repo.latestSubs["user-1"]
			if tc.wantAward == 0 && stored.TrialStartedAt == nil {
				t.Error("a free-trial phase must still record trial_started_at")
			}
			if tc.wantAward == 1 {
				if stored.TrialStartedAt != nil {
					t.Errorf("a paid phase must not write trial_started_at: %v", stored.TrialStartedAt)
				}
				if len(awarder.pending["user-1"]) != 1 || awarder.pending["user-1"][0] != "first_pro_member" {
					t.Errorf("stored badges = %v, want first_pro_member", awarder.pending["user-1"])
				}
			}
		})
	}
}

// A purchase has one canonical event id in both paths, so the purchase is
// stored once whichever of webhook and verify runs first.
func TestWebhookPurchaseAndVerifyShareCanonicalEvent(t *testing.T) {
	const canonicalID = "purchase:txn-001"

	t.Run("webhook first", func(t *testing.T) {
		ctx := context.Background()
		repo := newMemorySubRepo()

		webhookSvc := newWebhookService(repo, nil, false)
		raw := json.RawMessage(`{"providerSubId":"txn-001","productId":"qurafy_pro_monthly"}`)
		if err := webhookSvc.ProcessWebhookEvent(ctx, "play_store", "evt-purchase", "purchase", raw); err != nil {
			t.Fatalf("webhook: %v", err)
		}

		// The early notification has no subscription to resolve, so it is stored
		// without a reader.
		if event := repo.events[canonicalID]; event.UserID != "" {
			t.Fatalf("orphan event user = %q, want empty", event.UserID)
		}

		verifySvc := newVerifyService(repo, &fakeStoreClient{receipt: activeReceipt()}, "play_store")
		if _, err := verifySvc.VerifyPurchase(ctx, verifyUserID, usecase.VerifyPurchaseInput{
			Provider:      "play_store",
			ProductID:     entity.PlayProductMonthly,
			PurchaseToken: "token-001",
		}); err != nil {
			t.Fatalf("verify: %v", err)
		}

		if got := countPurchaseEvents(repo); got != 1 {
			t.Fatalf("purchase events = %d, want 1", got)
		}
		event := repo.events[canonicalID]
		if event.UserID != verifyUserID {
			t.Errorf("event user = %q, want %q", event.UserID, verifyUserID)
		}

		history, err := verifySvc.SubscriptionHistory(ctx, verifyUserID, 0)
		if err != nil {
			t.Fatalf("SubscriptionHistory: %v", err)
		}
		if len(history.Entries) != 2 || history.Entries[1].Type != "purchase" {
			t.Errorf("entries = %+v, want current + purchase", history.Entries)
		}
	})

	t.Run("verify first", func(t *testing.T) {
		ctx := context.Background()
		repo := newMemorySubRepo()

		verifySvc := newVerifyService(repo, &fakeStoreClient{receipt: activeReceipt()}, "play_store")
		if _, err := verifySvc.VerifyPurchase(ctx, verifyUserID, usecase.VerifyPurchaseInput{
			Provider:      "play_store",
			ProductID:     entity.PlayProductMonthly,
			PurchaseToken: "token-001",
		}); err != nil {
			t.Fatalf("verify: %v", err)
		}

		webhookSvc := newWebhookService(repo, nil, false)
		raw := json.RawMessage(`{"providerSubId":"txn-001","productId":"qurafy_pro_monthly"}`)
		if err := webhookSvc.ProcessWebhookEvent(ctx, "play_store", "evt-late-purchase", "purchase", raw); err != nil {
			t.Fatalf("webhook: %v", err)
		}

		if got := countPurchaseEvents(repo); got != 1 {
			t.Errorf("purchase events = %d, want 1", got)
		}
		if event := repo.events[canonicalID]; event.UserID != verifyUserID || event.Status != entity.StatusActive {
			t.Errorf("event = %+v, want the verify row untouched", event)
		}
	})
}

func TestWebhookNonPurchaseEventsKeepMessageID(t *testing.T) {
	ctx := context.Background()
	repo := newMemorySubRepo()
	repo.latestSubs["user-1"] = entity.Subscription{
		UserID:        "user-1",
		Tier:          entity.TierPro,
		Status:        entity.StatusActive,
		Provider:      entity.ProviderPlayStore,
		ProviderSubID: stringPtr("token-1"),
		StartedAt:     time.Now().Add(-time.Hour),
	}
	svc := newWebhookService(repo, nil, false)
	raw := json.RawMessage(`{"providerSubId":"token-1"}`)

	for _, eventType := range []string{"renewal", "refunded", "revoked", "expired", "grace"} {
		eventID := "evt-" + eventType
		if err := svc.ProcessWebhookEvent(ctx, "play_store", eventID, eventType, raw); err != nil {
			t.Fatalf("%s: %v", eventType, err)
		}
		if _, ok := repo.events[eventID]; !ok {
			t.Errorf("%s event not stored under its message id", eventType)
		}
	}
}

// A refund is final: the revoked/expired/renewal noise Play sends right after a
// void must not rewrite the row, though each event is still recorded.
func TestProcessWebhookEvent_KeepsRefundedAfterLaterStoreEvents(t *testing.T) {
	cases := []string{"revoked", "expired", "renewal"}

	for _, eventType := range cases {
		t.Run(eventType, func(t *testing.T) {
			ctx := context.Background()
			repo := newMemorySubRepo()
			repo.latestSubs["user-1"] = entity.Subscription{
				UserID:        "user-1",
				Tier:          entity.TierPro,
				Status:        entity.StatusRefunded,
				Provider:      entity.ProviderPlayStore,
				ProviderSubID: stringPtr("token-1"),
				StartedAt:     time.Now().Add(-time.Hour),
			}

			svc := newWebhookService(repo, nil, false)
			raw := json.RawMessage(`{"providerSubId":"token-1"}`)
			eventID := "evt-after-refund"
			if err := svc.ProcessWebhookEvent(ctx, "play_store", eventID, eventType, raw); err != nil {
				t.Fatalf("ProcessWebhookEvent: %v", err)
			}

			if stored := repo.latestSubs["user-1"]; stored.Status != entity.StatusRefunded {
				t.Errorf("status = %q, want refunded kept", stored.Status)
			}
			if _, ok := repo.events[eventID]; !ok {
				t.Error("the later event must still be recorded")
			}
		})
	}
}

// A new store identity is a new purchase even when another token of the same
// reader was refunded. The webhook can only name the reader once verify has
// written the row, so this delivery carries the reader in the (signed) payload.
func TestProcessWebhookEvent_NewTokenAfterRefundStillActivates(t *testing.T) {
	ctx := context.Background()
	repo := newMemorySubRepo()
	repo.latestSubs["user-1"] = entity.Subscription{
		UserID:        "user-1",
		Tier:          entity.TierPro,
		Status:        entity.StatusRefunded,
		Provider:      entity.ProviderPlayStore,
		ProviderSubID: stringPtr("token-old"),
		StartedAt:     time.Now().Add(-48 * time.Hour),
	}

	svc := newWebhookService(repo, nil, false)
	raw := json.RawMessage(`{"providerSubId":"token-new","productId":"qurafy_pro_monthly","userId":"user-1"}`)
	if err := svc.ProcessWebhookEvent(ctx, "play_store", "evt-new-token", "purchase", raw); err != nil {
		t.Fatalf("ProcessWebhookEvent: %v", err)
	}

	stored := repo.latestSubs["user-1"]
	if stored.Status != entity.StatusActive {
		t.Errorf("status = %q, want active for a new purchase", stored.Status)
	}
	if stored.ProviderSubID == nil || *stored.ProviderSubID != "token-new" {
		t.Errorf("token = %v, want token-new", stored.ProviderSubID)
	}
}

func TestProcessWebhookEvent_NormalRenewalStillApplies(t *testing.T) {
	ctx := context.Background()
	repo := newMemorySubRepo()
	repo.latestSubs["user-1"] = entity.Subscription{
		UserID:        "user-1",
		Tier:          entity.TierPro,
		Status:        entity.StatusActive,
		Provider:      entity.ProviderPlayStore,
		ProviderSubID: stringPtr("token-1"),
		StartedAt:     time.Now().Add(-time.Hour),
	}

	svc := newWebhookService(repo, nil, false)
	raw := json.RawMessage(`{"providerSubId":"token-1"}`)
	if err := svc.ProcessWebhookEvent(ctx, "play_store", "evt-renewal-ok", "renewal", raw); err != nil {
		t.Fatalf("ProcessWebhookEvent: %v", err)
	}

	if stored := repo.latestSubs["user-1"]; stored.Status != entity.StatusActive {
		t.Errorf("status = %q, want active", stored.Status)
	}
}

func supportKey(provider entity.Provider, providerSubID string) string {
	return string(provider) + "|" + providerSubID
}

func (m *memorySubRepo) UpsertSupportContribution(_ context.Context, contribution entity.SupportContribution) (entity.SupportContribution, error) {
	key := supportKey(contribution.Provider, contribution.ProviderSubID)
	if existing, ok := m.support[key]; ok {
		if existing.UserID != contribution.UserID {
			return entity.SupportContribution{}, entity.ErrSupportOwnedByOther
		}
		return existing, nil
	}

	contribution.ID = "support-" + contribution.ProviderSubID
	contribution.State = entity.SupportVerified
	m.support[key] = contribution

	return contribution, nil
}

func (m *memorySubRepo) FindSupportContribution(_ context.Context, provider entity.Provider, providerSubID string) (entity.SupportContribution, bool, error) {
	contribution, ok := m.support[supportKey(provider, providerSubID)]
	return contribution, ok, nil
}

func (m *memorySubRepo) MarkSupportContributionConsumed(_ context.Context, provider entity.Provider, providerSubID string) error {
	key := supportKey(provider, providerSubID)
	contribution, ok := m.support[key]
	if !ok || contribution.State != entity.SupportVerified {
		return nil
	}
	contribution.State = entity.SupportConsumed
	contribution.ConsumeAttempts++
	m.support[key] = contribution
	return nil
}

func (m *memorySubRepo) RecordSupportConsumeAttempt(_ context.Context, provider entity.Provider, providerSubID string) (int, error) {
	key := supportKey(provider, providerSubID)
	contribution, ok := m.support[key]
	if !ok || contribution.State != entity.SupportVerified {
		return 0, nil
	}
	contribution.ConsumeAttempts++
	m.support[key] = contribution
	return contribution.ConsumeAttempts, nil
}

func (m *memorySubRepo) MarkSupportContributionRefunded(_ context.Context, provider entity.Provider, providerSubID string) error {
	key := supportKey(provider, providerSubID)
	contribution, ok := m.support[key]
	if !ok {
		return nil
	}
	contribution.State = entity.SupportRefunded
	m.support[key] = contribution
	return nil
}

func (m *memorySubRepo) CountActiveSupportContributions(_ context.Context, userID string) (int, error) {
	count := 0
	for _, contribution := range m.support {
		if contribution.UserID == userID && contribution.State != entity.SupportRefunded {
			count++
		}
	}
	return count, nil
}

func TestProcessWebhookEvent_IgnoresPayloadUserIDByDefault(t *testing.T) {
	ctx := context.Background()
	now := time.Date(2026, 10, 2, 8, 0, 0, 0, time.UTC)
	future := now.Add(30 * 24 * time.Hour)
	repo := newMemorySubRepo()
	cache := newMemoryCache()
	svc := usecase.New(repo, &fakeTxBeginner{repo: repo}, cache).WithLogger(discardLogger())
	svc.WithTxFactory(func(txn database.Tx) subscriptionrepo.SubscriptionTx {
		fake, _ := txn.(*fakeTx)
		return &txSubscriptionWriter{tx: fake, repo: repo}
	})

	claimedUser := "attacker-controlled-user"
	subID := "sub-not-in-ledger"
	payload, _ := json.Marshal(usecase.WebhookPayload{
		ProviderSubID: &subID,
		UserID:        &claimedUser,
		ExpiresAt:     &future,
	})
	if err := svc.ProcessWebhookEvent(ctx, "play_store", "evt-no-fallback", "purchase", payload); err != nil {
		t.Fatalf("ProcessWebhookEvent: %v", err)
	}
	if len(repo.upsertCalled) != 0 {
		t.Fatalf("payload userId created entitlement for %q: %+v", claimedUser, repo.Upserted())
	}
	if event, ok := repo.events["evt-no-fallback"]; ok && event.UserID != "" {
		t.Errorf("event userId = %q, want empty without ledger match", event.UserID)
	}
}
