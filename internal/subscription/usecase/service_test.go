package usecase_test

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"

	"qurafy-services/internal/subscription/entity"
	"qurafy-services/internal/subscription/usecase"
	"qurafy-services/pkg/entitlement"
)

type memorySubRepo struct {
	activeSubs   map[string]entity.Subscription
	latestSubs   map[string]entity.Subscription
	events       map[string]entity.SubscriptionEvent
	upsertCalled []entity.Subscription
}

func newMemorySubRepo() *memorySubRepo {
	return &memorySubRepo{
		activeSubs: make(map[string]entity.Subscription),
		latestSubs: make(map[string]entity.Subscription),
		events:     make(map[string]entity.SubscriptionEvent),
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
	m.upsertCalled = append(m.upsertCalled, s)
	m.latestSubs[s.UserID] = s
	if s.Status == entity.StatusActive || s.Status == entity.StatusGrace {
		m.activeSubs[s.UserID] = s
	} else {
		delete(m.activeSubs, s.UserID)
	}
	return s, nil
}

func (m *memorySubRepo) InsertEvent(_ context.Context, e entity.SubscriptionEvent) (bool, error) {
	if _, exists := m.events[e.EventID]; exists {
		return false, nil
	}
	m.events[e.EventID] = e
	return true, nil
}

type memoryCache struct {
	store   map[string]string
	deleted []string
}

func newMemoryCache() *memoryCache {
	return &memoryCache{store: make(map[string]string)}
}

func (m *memoryCache) Ping(context.Context) error { return nil }

func (m *memoryCache) Get(_ context.Context, key string) (string, bool, error) {
	v, ok := m.store[key]
	return v, ok, nil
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
		svc := usecase.New(newMemorySubRepo(), nil)
		tier, err := svc.ResolveTier(ctx, "")
		if err != nil || tier != entitlement.TierFree {
			t.Fatalf("expected Free, got %v, err %v", tier, err)
		}
	})

	t.Run("no record returns free tier and caches it", func(t *testing.T) {
		cache := newMemoryCache()
		svc := usecase.New(newMemorySubRepo(), cache).WithClock(func() time.Time { return now })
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
		svc := usecase.New(nil, cache) // nil repo proves it won't touch storage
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
		svc := usecase.New(repo, cache).WithClock(func() time.Time { return now })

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
		svc := usecase.New(repo, nil).WithClock(func() time.Time { return now })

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
		svc := usecase.New(repo, nil).WithClock(func() time.Time { return now })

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
		svc := usecase.New(repo, cache).WithClock(func() time.Time { return now })

		tier, err := svc.ResolveTier(ctx, "user-pro-blip")
		if err != nil || tier != entitlement.TierPro {
			t.Fatalf("expected Pro despite cache outage, got %v, err %v", tier, err)
		}
	})
}

func TestService_GetEntitlements(t *testing.T) {
	ctx := context.Background()
	now := time.Date(2026, 10, 2, 8, 0, 0, 0, time.UTC)
	future := now.Add(365 * 24 * time.Hour)

	t.Run("free user receives empty features list", func(t *testing.T) {
		svc := usecase.New(newMemorySubRepo(), nil).WithClock(func() time.Time { return now })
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
	})

	t.Run("pro user receives 14 standard feature keys", func(t *testing.T) {
		repo := newMemorySubRepo()
		repo.activeSubs["user-pro-snap"] = entity.Subscription{
			UserID:            "user-pro-snap",
			Tier:              entity.TierPro,
			Status:            entity.StatusActive,
			ExpiresAt:         &future,
			CancelAtPeriodEnd: false,
		}
		svc := usecase.New(repo, nil).WithClock(func() time.Time { return now })

		view, err := svc.GetEntitlements(ctx, "user-pro-snap")
		if err != nil {
			t.Fatalf("unexpected err: %v", err)
		}
		if view.Tier != entitlement.TierPro || view.Status != entity.StatusActive {
			t.Errorf("unexpected tier/status: %v/%v", view.Tier, view.Status)
		}
		if len(view.Features) != 14 {
			t.Fatalf("expected exactly 14 Pro features, got %d (%v)", len(view.Features), view.Features)
		}
		if view.ExpiresAt == nil || !view.ExpiresAt.Equal(future) {
			t.Errorf("ExpiresAt = %v, want %v", view.ExpiresAt, future)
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

		svc := usecase.New(repo, cache).WithClock(func() time.Time { return now })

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

	t.Run("duplicate event ID is safely ignored", func(t *testing.T) {
		repo := newMemorySubRepo()
		svc := usecase.New(repo, nil).WithClock(func() time.Time { return now })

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
		svc := usecase.New(repo, nil).WithClock(func() time.Time { return now })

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
}
