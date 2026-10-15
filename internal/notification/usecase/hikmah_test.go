package usecase

import (
	"context"
	"errors"
	"testing"
	"time"

	"qurafy-services/internal/notification/entity"
)

func poolOf(size int) *fakeVersePool {
	verses := make([]entity.HikmahVerse, 0, size)

	for index := 0; index < size; index++ {
		verses = append(verses, entity.HikmahVerse{
			ID:            index + 1,
			VerseKey:      "1:" + string(rune('1'+index)),
			VerseNumber:   index + 1,
			TranslationID: "Terjemahan ayat.",
			SurahName:     "Al-Fatihah",
		})
	}

	return &fakeVersePool{verses: verses}
}

func testService(t *testing.T) (*Service, *fakeItemRepo, *fakeDailyVerseRepo, *fakePreferencesRepo, *fakeVersePool) {
	t.Helper()

	items := &fakeItemRepo{}
	verses := newFakeDailyVerseRepo()
	preferences := newFakePreferencesRepo()
	pool := poolOf(5)

	return newTestService(
		items,
		verses,
		preferences,
		pool,
		&fakeDevices{tokens: map[string][]string{"user-1": {"token-a"}}},
		&fakeProgress{},
		&fakeSchedule{schedule: defaultScheduleFor()},
	), items, verses, preferences, pool
}

// TestResolveDailyVersePublishesOnceAndFreezes is BR-NOTIF-5's core property: the
// algorithm runs exactly once per date, and every later caller reads the stored
// row. Without the freeze, changing the pool would retroactively change today's
// verse for every reader.
func TestResolveDailyVersePublishesOnceAndFreezes(t *testing.T) {
	service, _, verses, _, pool := testService(t)
	ctx := context.Background()
	localDate := time.Date(2026, 9, 29, 0, 0, 0, 0, time.UTC)

	first, err := service.ResolveDailyVerse(ctx, localDate)
	if err != nil {
		t.Fatalf("resolve: %v", err)
	}

	if first.VerseID == 0 {
		t.Fatal("expected a published verse")
	}

	if first.SelectionAlgo != entity.SelectionAlgoRotationV1 {
		t.Errorf("expected the algorithm recorded, got %q", first.SelectionAlgo)
	}

	// Swap the corpus out from under the second call. A frozen pick must not
	// care.
	pool.verses = []entity.HikmahVerse{{
		ID:            999,
		VerseNumber:   9,
		TranslationID: "Ayat yang sama sekali berbeda.",
		SurahName:     "An-Nas",
	}}

	second, err := service.ResolveDailyVerse(ctx, localDate)
	if err != nil {
		t.Fatalf("resolve again: %v", err)
	}

	if second.VerseID != first.VerseID {
		t.Errorf("expected the published verse to stay %d, got %d", first.VerseID, second.VerseID)
	}

	if verses.claimed != 1 {
		t.Errorf("expected exactly one publish, got %d", verses.claimed)
	}
}

// TestResolveDailyVerseIsTheSameForEveryReader is BR-NOTIF-5's other half: the
// date, not the reader, decides the verse.
func TestResolveDailyVerseIsTheSameForEveryReader(t *testing.T) {
	service, _, _, _, _ := testService(t)
	ctx := context.Background()
	localDate := time.Date(2026, 9, 29, 0, 0, 0, 0, time.UTC)

	first, err := service.ResolveDailyVerse(ctx, localDate)
	if err != nil {
		t.Fatalf("resolve: %v", err)
	}

	second, err := service.ResolveDailyVerse(ctx, localDate)
	if err != nil {
		t.Fatalf("resolve again: %v", err)
	}

	if first.VerseID != second.VerseID {
		t.Errorf("expected one verse per date, got %d and %d", first.VerseID, second.VerseID)
	}
}

// TestFanOutHikmahIsIdempotent covers the duplicated-pass case: the dedup key is
// what makes a repeated fan-out harmless.
func TestFanOutHikmahIsIdempotent(t *testing.T) {
	service, items, _, preferences, _ := testService(t)
	ctx := context.Background()
	now := time.Date(2026, 9, 29, 12, 0, 0, 0, time.UTC)

	preferences.due = []entity.ScheduledPreference{{
		Preferences: entity.Preferences{UserID: "user-1", HikmahEnabled: true},
		Schedule:    defaultScheduleFor(),
	}}

	first, err := service.FanOutHikmah(ctx, now, 10)
	if err != nil {
		t.Fatalf("first fan-out: %v", err)
	}

	if first.Delivered != 1 {
		t.Fatalf("expected one delivery, got %d", first.Delivered)
	}

	second, err := service.FanOutHikmah(ctx, now, 10)
	if err != nil {
		t.Fatalf("second fan-out: %v", err)
	}

	if second.Delivered != 0 {
		t.Errorf("expected the second fan-out to deliver nothing, got %d", second.Delivered)
	}

	if got := len(items.all()); got != 1 {
		t.Errorf("expected exactly one row, got %d", got)
	}
}

// TestFanOutHikmahSchedulesTheNextOne checks the row does not stay due forever.
func TestFanOutHikmahSchedulesTheNextOne(t *testing.T) {
	service, _, _, preferences, _ := testService(t)
	ctx := context.Background()
	now := time.Date(2026, 9, 29, 12, 0, 0, 0, time.UTC)

	preferences.due = []entity.ScheduledPreference{{
		Preferences: entity.Preferences{UserID: "user-1", HikmahEnabled: true},
		Schedule:    defaultScheduleFor(),
	}}

	if _, err := service.FanOutHikmah(ctx, now, 10); err != nil {
		t.Fatalf("fan-out: %v", err)
	}

	next, ok := preferences.nextSends["user-1"]
	if !ok || next == nil {
		t.Fatal("expected the next send time to be set")
	}

	if !next.After(now) {
		t.Errorf("expected a future send time, got %s", next)
	}

	// The verse goes out at the one global hour, in the reader's local zone, not
	// at any per-reader hour. The test clock is 19:00 Jakarta, so the next slot
	// is tomorrow 05:00 there.
	jakarta, err := time.LoadLocation("Asia/Jakarta")
	if err != nil {
		t.Fatalf("load Asia/Jakarta: %v", err)
	}

	local := next.In(jakarta)
	if local.Hour() != entity.HikmahSendHour || local.Minute() != 0 {
		t.Errorf("expected the next send at %02d:00 local, got %s", entity.HikmahSendHour, local)
	}
}

// TestBackfillTodayHikmahGivesTheRowToAReaderTheFanOutMissed is the lazy half:
// a reader with no device, or one no pass has reached, still finds the verse.
func TestBackfillTodayHikmahGivesTheRowToAReaderTheFanOutMissed(t *testing.T) {
	service, items, _, _, _ := testService(t)

	if err := service.BackfillTodayHikmah(context.Background(), "user-1"); err != nil {
		t.Fatalf("backfill: %v", err)
	}

	all := items.all()
	if len(all) != 1 {
		t.Fatalf("expected one row, got %d", len(all))
	}

	if all[0].Category != entity.CategoryHikmah {
		t.Errorf("expected a hikmah row, got %s", all[0].Category)
	}

	if all[0].Kind != entity.KindDailyVerse {
		t.Errorf("expected the daily verse kind, got %s", all[0].Kind)
	}

	if all[0].PushStatus != entity.PushPending {
		t.Errorf("expected the push to be queued, got %s", all[0].PushStatus)
	}
}

// TestBackfillTodayHikmahRespectsTheSwitch keeps a reader who turned the verse
// off from finding it in their list anyway.
func TestBackfillTodayHikmahRespectsTheSwitch(t *testing.T) {
	service, items, _, preferences, _ := testService(t)

	preferences.byUser["user-1"] = entity.Preferences{
		UserID:        "user-1",
		HikmahEnabled: false,
	}

	if err := service.BackfillTodayHikmah(context.Background(), "user-1"); err != nil {
		t.Fatalf("backfill: %v", err)
	}

	if got := len(items.all()); got != 0 {
		t.Errorf("expected no row for a reader who switched it off, got %d", got)
	}
}

// TestHikmahPayloadCarriesOnlyIdentifiers is BR-NOTIF-4 at the payload level.
func TestHikmahPayloadCarriesOnlyIdentifiers(t *testing.T) {
	service, items, _, preferences, _ := testService(t)
	ctx := context.Background()
	now := time.Date(2026, 9, 29, 12, 0, 0, 0, time.UTC)

	preferences.due = []entity.ScheduledPreference{{
		Preferences: entity.Preferences{UserID: "user-1", HikmahEnabled: true},
		Schedule:    defaultScheduleFor(),
	}}

	if _, err := service.FanOutHikmah(ctx, now, 10); err != nil {
		t.Fatalf("fan-out: %v", err)
	}

	all := items.all()
	if len(all) != 1 {
		t.Fatalf("expected one row, got %d", len(all))
	}

	for _, key := range []string{"category", "kind", "verseDate"} {
		if _, ok := all[0].Payload[key]; !ok {
			t.Errorf("expected payload key %q", key)
		}
	}

	if len(all[0].Payload) != 3 {
		t.Errorf("expected exactly three payload keys, got %d: %v", len(all[0].Payload), all[0].Payload)
	}
}

// TestReconcileHikmahPreferencesBackfillsMissingRows guards the fix for readers
// created after the backfill migration: without a preferences row the scheduler
// can never see them, so their daily verse would never be scheduled
// (BR-NOTIF-10).
func TestReconcileHikmahPreferencesBackfillsMissingRows(t *testing.T) {
	service, _, _, preferences, _ := testService(t)
	preferences.backfilled = 2

	got, err := service.ReconcileHikmahPreferences(context.Background(), 200)
	if err != nil {
		t.Fatalf("reconcile preferences: %v", err)
	}

	if got != 2 {
		t.Errorf("expected 2 backfilled rows, got %d", got)
	}
}

// TestFanOutHikmahSurfacesAWriteFailure: the fan-out writes are set-based now, so
// a write failure fails the pass (the tick is retried next minute) rather than
// skipping a single reader.
func TestFanOutHikmahSurfacesAWriteFailure(t *testing.T) {
	service, items, _, preferences, _ := testService(t)
	items.err = errors.New("transient")

	now := time.Date(2026, 9, 29, 12, 0, 0, 0, time.UTC)
	preferences.due = []entity.ScheduledPreference{
		{Preferences: entity.Preferences{UserID: "user-a", HikmahEnabled: true}, Schedule: defaultScheduleFor()},
	}

	if _, err := service.FanOutHikmah(context.Background(), now, 10); err == nil {
		t.Fatal("expected the write failure to surface")
	}
}

// TestFanOutHikmahBatchesItsWrites guards the bulk fan-out: several readers on one
// date cost one insert and one schedule update, not one each.
func TestFanOutHikmahBatchesItsWrites(t *testing.T) {
	service, items, _, preferences, _ := testService(t)

	now := time.Date(2026, 9, 29, 12, 0, 0, 0, time.UTC)
	preferences.due = []entity.ScheduledPreference{
		{Preferences: entity.Preferences{UserID: "user-a", HikmahEnabled: true}, Schedule: defaultScheduleFor()},
		{Preferences: entity.Preferences{UserID: "user-b", HikmahEnabled: true}, Schedule: defaultScheduleFor()},
		{Preferences: entity.Preferences{UserID: "user-c", HikmahEnabled: true}, Schedule: defaultScheduleFor()},
	}

	summary, err := service.FanOutHikmah(context.Background(), now, 10)
	if err != nil {
		t.Fatalf("fan-out: %v", err)
	}

	if summary.Delivered != 3 {
		t.Errorf("expected 3 delivered, got %d", summary.Delivered)
	}

	if items.verseRowCalls != 1 {
		t.Errorf("expected one bulk insert, got %d", items.verseRowCalls)
	}

	if preferences.batchCalls != 1 {
		t.Errorf("expected one batched schedule update, got %d", preferences.batchCalls)
	}
}
