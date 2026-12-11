package usecase_test

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"qurafy-services/internal/subscription/entity"
	"qurafy-services/internal/subscription/usecase"
)

func historyTime(hoursAgo int) time.Time {
	return time.Date(2026, 12, 10, 12, 0, 0, 0, time.UTC).Add(-time.Duration(hoursAgo) * time.Hour)
}

func TestSubscriptionHistory_NewestFirstAndOnlyTheReadersEvents(t *testing.T) {
	ctx := context.Background()
	now := historyTime(0)
	future := now.Add(30 * 24 * time.Hour)

	repo := newMemorySubRepo()
	repo.latestSubs["user-1"] = entity.Subscription{
		UserID:            "user-1",
		Tier:              entity.TierPro,
		Status:            entity.StatusActive,
		StartedAt:         historyTime(4),
		ExpiresAt:         &future,
		CancelAtPeriodEnd: true,
		Environment:       "sandbox",
		ProductID:         entity.PlayProductMonthly,
	}
	repo.events["purchase"] = entity.SubscriptionEvent{
		EventID:     "purchase",
		EventType:   "purchase",
		UserID:      "user-1",
		ProductID:   entity.PlayProductMonthly,
		Status:      entity.StatusActive,
		Environment: "production",
		ProcessedAt: historyTime(3),
	}
	repo.events["renewal"] = entity.SubscriptionEvent{
		EventID:     "renewal",
		EventType:   "renewal",
		UserID:      "user-1",
		ProductID:   entity.PlayProductMonthly,
		Status:      entity.StatusActive,
		Environment: "production",
		ProcessedAt: historyTime(2),
	}
	repo.events["grace"] = entity.SubscriptionEvent{
		EventID:     "grace",
		EventType:   "grace",
		UserID:      "user-1",
		ProductID:   entity.PlayProductYearly,
		Status:      entity.StatusGrace,
		Environment: "production",
		ProcessedAt: historyTime(1),
	}
	// Another reader's event and an orphan row written before events carried a
	// user must never appear in user-1's timeline.
	repo.events["foreign"] = entity.SubscriptionEvent{
		EventID:     "foreign",
		EventType:   "renewal",
		UserID:      "user-2",
		Status:      entity.StatusActive,
		ProcessedAt: historyTime(0),
	}
	repo.events["orphan"] = entity.SubscriptionEvent{
		EventID:     "orphan",
		EventType:   "purchase",
		Status:      entity.StatusActive,
		ProcessedAt: historyTime(0),
	}

	svc := usecase.New(repo, nil, nil)

	history, err := svc.SubscriptionHistory(ctx, "user-1", 0)
	if err != nil {
		t.Fatalf("SubscriptionHistory: %v", err)
	}

	got := make([]string, 0, len(history.Entries))
	for _, entry := range history.Entries {
		got = append(got, entry.Type)
	}

	want := []string{"current", "grace", "renewal", "purchase"}
	if len(got) != len(want) {
		t.Fatalf("types = %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("types = %v, want %v", got, want)
		}
	}

	current := history.Entries[0]
	if current.Environment != "sandbox" || !current.CancelAtPeriodEnd {
		t.Errorf("current entry = %+v, want sandbox and cancelAtPeriodEnd", current)
	}
	if current.ProductID != entity.PlayProductMonthly {
		t.Errorf("current product = %q", current.ProductID)
	}

	grace := history.Entries[1]
	if grace.Status != entity.StatusGrace || grace.Environment != "production" {
		t.Errorf("grace entry = %+v", grace)
	}
	if grace.ProductID != entity.PlayProductYearly {
		t.Errorf("grace product = %q", grace.ProductID)
	}
}

func TestSubscriptionHistory_LimitCountsEntries(t *testing.T) {
	ctx := context.Background()

	repo := newMemorySubRepo()
	repo.latestSubs["user-1"] = entity.Subscription{
		UserID:    "user-1",
		Tier:      entity.TierPro,
		Status:    entity.StatusActive,
		StartedAt: historyTime(3),
	}
	for _, id := range []string{"e1", "e2", "e3"} {
		repo.events[id] = entity.SubscriptionEvent{
			EventID:     id,
			EventType:   "renewal",
			UserID:      "user-1",
			Status:      entity.StatusActive,
			ProcessedAt: historyTime(2),
		}
	}

	svc := usecase.New(repo, nil, nil)

	history, err := svc.SubscriptionHistory(ctx, "user-1", 2)
	if err != nil {
		t.Fatalf("SubscriptionHistory: %v", err)
	}
	if len(history.Entries) != 2 {
		t.Fatalf("entries = %d, want 2", len(history.Entries))
	}
	if history.Entries[0].Type != "current" {
		t.Errorf("first entry = %q, want current", history.Entries[0].Type)
	}
}

func TestSubscriptionHistory_UserWithoutEventsStillSeesCurrent(t *testing.T) {
	ctx := context.Background()
	future := historyTime(0).Add(24 * time.Hour)

	repo := newMemorySubRepo()
	repo.latestSubs["user-1"] = entity.Subscription{
		UserID:      "user-1",
		Tier:        entity.TierPro,
		Status:      entity.StatusActive,
		StartedAt:   historyTime(1),
		ExpiresAt:   &future,
		Environment: "production",
		ProductID:   entity.PlayProductMonthly,
	}

	history, err := usecase.New(repo, nil, nil).SubscriptionHistory(ctx, "user-1", 0)
	if err != nil {
		t.Fatalf("SubscriptionHistory: %v", err)
	}
	if len(history.Entries) != 1 || history.Entries[0].Type != "current" {
		t.Fatalf("entries = %+v, want one current entry", history.Entries)
	}
}

// A webhook must record the reader and the SKU on the event, which is what makes
// the timeline filterable and free of raw payloads.
func TestProcessWebhookEvent_RecordsHistoryFields(t *testing.T) {
	ctx := context.Background()

	repo := newMemorySubRepo()
	repo.latestSubs["user-1"] = entity.Subscription{
		UserID:        "user-1",
		Tier:          entity.TierPro,
		Status:        entity.StatusActive,
		Provider:      entity.ProviderPlayStore,
		ProviderSubID: stringPtr("token-1"),
		StartedAt:     historyTime(2),
	}

	svc := newWebhookService(repo, nil, false)
	raw := json.RawMessage(`{"providerSubId":"token-1","productId":"qurafy_pro_monthly"}`)

	if err := svc.ProcessWebhookEvent(ctx, "play_store", "evt-history", "purchase", raw); err != nil {
		t.Fatalf("ProcessWebhookEvent: %v", err)
	}

	// A purchase uses the canonical id shared with verify, not the delivery id.
	event, ok := repo.events["purchase:token-1"]
	if !ok {
		t.Fatalf("canonical purchase event was not recorded; events = %v", repo.events)
	}
	if event.UserID != "user-1" {
		t.Errorf("event user = %q, want user-1", event.UserID)
	}
	if event.ProductID != entity.PlayProductMonthly {
		t.Errorf("event product = %q, want the payload SKU", event.ProductID)
	}
	if event.Status != entity.StatusActive || event.Environment != "production" {
		t.Errorf("event state = %q/%q, want active/production", event.Status, event.Environment)
	}

	history, err := svc.SubscriptionHistory(ctx, "user-1", 0)
	if err != nil {
		t.Fatalf("SubscriptionHistory: %v", err)
	}
	if len(history.Entries) != 2 {
		t.Fatalf("entries = %+v, want current + purchase", history.Entries)
	}
	if history.Entries[1].Type != "purchase" || history.Entries[1].ProductID != entity.PlayProductMonthly {
		t.Errorf("purchase entry = %+v", history.Entries[1])
	}
}

func stringPtr(value string) *string {
	return &value
}

// A lifetime purchase keeps Pro alive with no end date, and the timeline names
// its SKU like any other purchase.
func TestSubscriptionHistory_LifetimePurchaseShowsProduct(t *testing.T) {
	ctx := context.Background()

	repo := newMemorySubRepo()
	repo.latestSubs["user-1"] = entity.Subscription{
		UserID:      "user-1",
		Tier:        entity.TierPro,
		Status:      entity.StatusActive,
		StartedAt:   historyTime(2),
		ProductID:   entity.PlayProductLifetime,
		Environment: "production",
	}
	repo.events["lifetime-purchase"] = entity.SubscriptionEvent{
		EventID:     "lifetime-purchase",
		EventType:   "purchase",
		UserID:      "user-1",
		ProductID:   entity.PlayProductLifetime,
		Status:      entity.StatusActive,
		Environment: "production",
		ProcessedAt: historyTime(2),
	}

	history, err := usecase.New(repo, nil, nil).SubscriptionHistory(ctx, "user-1", 0)
	if err != nil {
		t.Fatalf("SubscriptionHistory: %v", err)
	}
	if len(history.Entries) != 2 {
		t.Fatalf("entries = %+v, want current + purchase", history.Entries)
	}
	if history.Entries[0].ProductID != entity.PlayProductLifetime || history.Entries[0].ExpiresAt != nil {
		t.Errorf("current = %+v, want lifetime with no expiry", history.Entries[0])
	}
	if history.Entries[1].Type != "purchase" || history.Entries[1].ProductID != entity.PlayProductLifetime {
		t.Errorf("purchase = %+v, want the lifetime SKU", history.Entries[1])
	}
}
