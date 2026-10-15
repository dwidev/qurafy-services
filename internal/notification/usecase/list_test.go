package usecase

import (
	"context"
	"testing"
	"time"

	"qurafy-services/internal/notification/entity"
	"qurafy-services/pkg/apperror"
	"qurafy-services/pkg/pagination"
)

// The seeded ids are real UUIDs: the read path refuses anything else, which is
// the behaviour TestMarkReadIgnoresAMalformedId pins.
const (
	itemA = "11111111-1111-1111-1111-111111111111"
	itemB = "22222222-2222-2222-2222-222222222222"
	itemC = "33333333-3333-3333-3333-333333333333"
)

func seedList(t *testing.T) (*Service, *fakeItemRepo) {
	t.Helper()

	items := &fakeItemRepo{}
	service := newTestService(
		items, newFakeDailyVerseRepo(), newFakePreferencesRepo(), poolOf(3),
		&fakeDevices{}, &fakeProgress{}, &fakeSchedule{schedule: defaultScheduleFor()},
	)

	base := time.Date(2026, 9, 29, 0, 0, 0, 0, time.UTC)

	seedPending(items, entity.Item{
		ID: itemA, UserID: "user-1", Category: entity.CategoryPencapaian,
		Kind: entity.KindKhatamCompleted, LocalDate: base, DedupKey: itemA,
		CreatedAt: base.Add(3 * time.Hour),
	})
	seedPending(items, entity.Item{
		ID: itemB, UserID: "user-1", Category: entity.CategoryHikmah,
		Kind: entity.KindDailyVerse, LocalDate: base, DedupKey: itemB,
		CreatedAt: base.Add(2 * time.Hour),
	})

	seedPending(items, entity.Item{
		ID: itemC, UserID: "user-1", Category: entity.CategoryHikmah,
		Kind: entity.KindDailyVerse, LocalDate: base, DedupKey: itemC,
		CreatedAt: base.Add(time.Hour),
	})

	return service, items
}

func TestListRejectsAnUnknownCategory(t *testing.T) {
	service, _ := seedList(t)
	unknown := "prayer"

	_, err := service.List(context.Background(), ListQuery{UserID: "user-1", Category: &unknown})
	if err == nil {
		t.Fatal("expected an unknown category to be refused")
	}

	if got := apperror.As(err); got.Code != apperror.ErrNotificationCategoryInvalid.Code {
		t.Errorf("expected %s, got %s", apperror.ErrNotificationCategoryInvalid.Code, got.Code)
	}
}

// TestListTreatsAnEmptyCategoryAsNoFilter covers what the app sends when the
// reader has not narrowed anything.
func TestListTreatsAnEmptyCategoryAsNoFilter(t *testing.T) {
	service, _ := seedList(t)
	empty := "  "

	result, err := service.List(context.Background(), ListQuery{UserID: "user-1", Category: &empty})
	if err != nil {
		t.Fatalf("list: %v", err)
	}

	if result.Meta.TotalItems != 3 {
		t.Errorf("expected every category, got %d items", result.Meta.TotalItems)
	}
}

func TestListFiltersByCategory(t *testing.T) {
	service, _ := seedList(t)
	hikmah := string(entity.CategoryHikmah)

	result, err := service.List(context.Background(), ListQuery{UserID: "user-1", Category: &hikmah})
	if err != nil {
		t.Fatalf("list: %v", err)
	}

	if result.Meta.TotalItems != 2 {
		t.Errorf("expected two hikmah rows, got %d", result.Meta.TotalItems)
	}
}

func TestListFiltersUnreadOnly(t *testing.T) {
	service, items := seedList(t)

	if _, err := items.MarkRead(context.Background(), itemA, "user-1", time.Now()); err != nil {
		t.Fatalf("mark read: %v", err)
	}

	result, err := service.List(context.Background(), ListQuery{UserID: "user-1", UnreadOnly: true})
	if err != nil {
		t.Fatalf("list: %v", err)
	}

	if result.Meta.TotalItems != 2 {
		t.Errorf("expected two unread rows, got %d", result.Meta.TotalItems)
	}
}

// TestListClampsThePageSize keeps a caller from asking for the whole table.
func TestListClampsThePageSize(t *testing.T) {
	service, _ := seedList(t)

	result, err := service.List(context.Background(), ListQuery{UserID: "user-1", Limit: 5000})
	if err != nil {
		t.Fatalf("list: %v", err)
	}

	if result.Meta.Limit != pagination.MaxLimit {
		t.Errorf("expected the limit clamped to %d, got %d", pagination.MaxLimit, result.Meta.Limit)
	}
}

func TestListBuildsPaginationMeta(t *testing.T) {
	service, _ := seedList(t)

	result, err := service.List(context.Background(), ListQuery{UserID: "user-1", Page: 1, Limit: 2})
	if err != nil {
		t.Fatalf("list: %v", err)
	}

	if result.Meta.TotalItems != 3 || result.Meta.TotalPages != 2 || !result.Meta.HasNextPage {
		t.Errorf("unexpected meta: %+v", result.Meta)
	}
}

func TestListRefusesAMissingUser(t *testing.T) {
	service, _ := seedList(t)

	if _, err := service.List(context.Background(), ListQuery{}); err == nil {
		t.Fatal("expected a missing user to be refused")
	}
}

func TestUnreadCountReportsPerCategory(t *testing.T) {
	service, items := seedList(t)

	if _, err := items.MarkRead(context.Background(), itemA, "user-1", time.Now()); err != nil {
		t.Fatalf("mark read: %v", err)
	}

	summary, err := service.UnreadCount(context.Background(), "user-1")
	if err != nil {
		t.Fatalf("unread count: %v", err)
	}

	if summary.Total != 2 {
		t.Errorf("expected two unread, got %d", summary.Total)
	}

	if summary.ByCategory[entity.CategoryHikmah] != 2 {
		t.Errorf("expected two unread hikmah rows, got %d", summary.ByCategory[entity.CategoryHikmah])
	}

	if summary.ByCategory[entity.CategoryPencapaian] != 0 {
		t.Errorf("expected no unread achievements, got %d", summary.ByCategory[entity.CategoryPencapaian])
	}
}

// TestUnreadCountAlwaysCarriesEveryCategory keeps the app's three tabs from
// having to handle a missing key.
func TestUnreadCountAlwaysCarriesEveryCategory(t *testing.T) {
	service, _ := seedList(t)

	summary, err := service.UnreadCount(context.Background(), "user-with-nothing")
	if err != nil {
		t.Fatalf("unread count: %v", err)
	}

	for _, category := range entity.FilterableCategories() {
		if _, ok := summary.ByCategory[category]; !ok {
			t.Errorf("expected category %s to be present", category)
		}
	}
}
