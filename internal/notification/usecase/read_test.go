package usecase

import (
	"context"
	"testing"

	"qurafy-services/internal/notification/entity"
)

// TestMarkReadIgnoresAMalformedId pins the endpoint's unconditional promise. A
// rejection here would break the 204 the app relies on and would let malformed
// input produce a server error.
func TestMarkReadIgnoresAMalformedId(t *testing.T) {
	service, _ := seedList(t)

	changed, err := service.MarkRead(context.Background(), "not-a-uuid", "user-1", true)
	if err != nil {
		t.Fatalf("expected a silent no-op, got %v", err)
	}

	if changed {
		t.Error("expected nothing to change")
	}
}

// TestMarkReadIsIdempotent covers the double tap and the second device.
func TestMarkReadIsIdempotent(t *testing.T) {
	service, _ := seedList(t)

	first, err := service.MarkRead(context.Background(), itemA, "user-1", true)
	if err != nil {
		t.Fatalf("mark read: %v", err)
	}

	if !first {
		t.Fatal("expected the first call to change the row")
	}

	second, err := service.MarkRead(context.Background(), itemA, "user-1", true)
	if err != nil {
		t.Fatalf("mark read again: %v", err)
	}

	if second {
		t.Error("expected the second call to change nothing")
	}
}

// TestMarkReadCannotTouchAnotherReadersRow is BR-NOTIF-12: read state is per
// reader, and an id belonging to someone else is simply not found.
func TestMarkReadCannotTouchAnotherReadersRow(t *testing.T) {
	service, items := seedList(t)

	changed, err := service.MarkRead(context.Background(), "a", "user-2", true)
	if err != nil {
		t.Fatalf("mark read: %v", err)
	}

	if changed {
		t.Error("expected another reader's row to be untouched")
	}

	if items.all()[0].IsRead() {
		t.Error("expected the row to remain unread")
	}
}

func TestMarkUnreadReversesIt(t *testing.T) {
	service, _ := seedList(t)
	ctx := context.Background()

	if _, err := service.MarkRead(ctx, itemA, "user-1", true); err != nil {
		t.Fatalf("mark read: %v", err)
	}

	changed, err := service.MarkRead(ctx, itemA, "user-1", false)
	if err != nil {
		t.Fatalf("mark unread: %v", err)
	}

	if !changed {
		t.Error("expected marking unread to change the row")
	}
}

func TestMarkAllReadReportsWhatChanged(t *testing.T) {
	service, _ := seedList(t)

	result, err := service.MarkAllRead(context.Background(), "user-1", nil)
	if err != nil {
		t.Fatalf("mark all read: %v", err)
	}

	if result.UpdatedCount != 3 {
		t.Errorf("expected three rows changed, got %d", result.UpdatedCount)
	}

	if result.UnreadCount != 0 {
		t.Errorf("expected nothing left unread, got %d", result.UnreadCount)
	}

	// A second call is honestly a no-op rather than an error.
	again, err := service.MarkAllRead(context.Background(), "user-1", nil)
	if err != nil {
		t.Fatalf("mark all read again: %v", err)
	}

	if again.UpdatedCount != 0 {
		t.Errorf("expected an idempotent second call, got %d", again.UpdatedCount)
	}
}

// TestMarkAllReadCanBeScopedToOneCategory keeps the per-tab action honest.
func TestMarkAllReadCanBeScopedToOneCategory(t *testing.T) {
	service, _ := seedList(t)
	category := string(entity.CategoryHikmah)

	result, err := service.MarkAllRead(context.Background(), "user-1", &category)
	if err != nil {
		t.Fatalf("mark all read: %v", err)
	}

	if result.UpdatedCount != 2 {
		t.Errorf("expected two hikmah rows changed, got %d", result.UpdatedCount)
	}

	if result.UnreadCount != 1 {
		t.Errorf("expected the achievement to stay unread, got %d", result.UnreadCount)
	}
}

func TestMarkAllReadRejectsAnUnknownCategory(t *testing.T) {
	service, _ := seedList(t)
	unknown := "prayer"

	if _, err := service.MarkAllRead(context.Background(), "user-1", &unknown); err == nil {
		t.Fatal("expected an unknown category to be refused")
	}
}

func TestMarkAllReadTreatsAnEmptyCategoryAsNoFilter(t *testing.T) {
	service, _ := seedList(t)
	empty := ""

	result, err := service.MarkAllRead(context.Background(), "user-1", &empty)
	if err != nil {
		t.Fatalf("mark all read: %v", err)
	}

	if result.UpdatedCount != 3 {
		t.Errorf("expected every row changed, got %d", result.UpdatedCount)
	}
}
