package usecase

import (
	"context"
	"errors"
	"testing"
	"time"

	"qurafy-services/internal/notification/entity"
	"qurafy-services/pkg/quiethours"
)

// quietSchedule covers 18:00 to 20:00 Jakarta. The test clock reads 12:00 UTC,
// which is 19:00 there.
func quietSchedule() entity.Schedule {
	return entity.Schedule{
		Timezone: "Asia/Jakarta",
		QuietHours: quiethours.QuietHours{
			Enabled:      true,
			StartMinutes: 18 * 60,
			EndMinutes:   20 * 60,
		},
	}
}

func seedPending(items *fakeItemRepo, item entity.Item) {
	_, _, _ = items.Create(context.Background(), item)
}

func TestPreparePushBatchDispatchesToEveryDevice(t *testing.T) {
	items := &fakeItemRepo{}
	service := newTestService(
		items, newFakeDailyVerseRepo(), newFakePreferencesRepo(), poolOf(3),
		&fakeDevices{tokens: map[string][]string{"user-1": {"token-a", "token-b"}}},
		&fakeProgress{},
		&fakeSchedule{schedule: defaultScheduleFor()},
	)

	seedPending(items, entity.Item{
		UserID: "user-1", Category: entity.CategoryPencapaian, Kind: entity.KindKhatamCompleted,
		LocalDate: time.Date(2026, 9, 29, 0, 0, 0, 0, time.UTC),
		Title:     "Khatam!", Body: "Selesai.",
		DedupKey: "achievement:khatam_completed:plan-a", PushStatus: entity.PushPending,
	})

	dispatches, summary, err := service.PreparePushBatch(
		context.Background(),
		time.Date(2026, 9, 29, 12, 0, 0, 0, time.UTC),
		10,
	)
	if err != nil {
		t.Fatalf("prepare: %v", err)
	}

	if len(dispatches) != 1 {
		t.Fatalf("expected one dispatch, got %d", len(dispatches))
	}

	if len(dispatches[0].Tokens) != 2 {
		t.Errorf("expected both devices, got %d", len(dispatches[0].Tokens))
	}

	if summary.Pending != 1 {
		t.Errorf("expected one pending row, got %d", summary.Pending)
	}

	if summary.Dispatched != 1 {
		t.Errorf("expected one dispatch reported, got %d", summary.Dispatched)
	}
}

// TestReaderWithoutADeviceKeepsTheRow is the deliberate divergence from the
// reminder path: the list is the product, so only the push is skipped.
func TestReaderWithoutADeviceKeepsTheRow(t *testing.T) {
	items := &fakeItemRepo{}
	service := newTestService(
		items, newFakeDailyVerseRepo(), newFakePreferencesRepo(), poolOf(3),
		&fakeDevices{tokens: map[string][]string{}},
		&fakeProgress{},
		&fakeSchedule{schedule: defaultScheduleFor()},
	)

	seedPending(items, entity.Item{
		UserID: "user-1", Category: entity.CategoryPencapaian, Kind: entity.KindFirstPlan,
		LocalDate: time.Date(2026, 9, 29, 0, 0, 0, 0, time.UTC),
		DedupKey:  "achievement:first_plan", PushStatus: entity.PushPending,
	})

	dispatches, summary, err := service.PreparePushBatch(
		context.Background(),
		time.Date(2026, 9, 29, 12, 0, 0, 0, time.UTC),
		10,
	)
	if err != nil {
		t.Fatalf("prepare: %v", err)
	}

	if len(dispatches) != 0 {
		t.Errorf("expected no dispatch without a device, got %d", len(dispatches))
	}

	if summary.Skipped != 1 {
		t.Errorf("expected one skipped, got %d", summary.Skipped)
	}

	if got := items.statusOf("achievement:first_plan"); got != entity.PushSkipped {
		t.Errorf("expected the row to survive as skipped, got %s", got)
	}

	if got := len(items.all()); got != 1 {
		t.Errorf("expected the list row to survive, got %d rows", got)
	}
}

// TestAchievementWaitsOutQuietHours is BR-NOTIF-9 for the deferred half: the push
// is held, not dropped, and the list row is already there.
func TestAchievementWaitsOutQuietHours(t *testing.T) {
	items := &fakeItemRepo{}
	service := newTestService(
		items, newFakeDailyVerseRepo(), newFakePreferencesRepo(), poolOf(3),
		&fakeDevices{tokens: map[string][]string{"user-1": {"token-a"}}},
		&fakeProgress{},
		&fakeSchedule{schedule: quietSchedule()},
	)

	seedPending(items, entity.Item{
		UserID: "user-1", Category: entity.CategoryPencapaian, Kind: entity.KindKhatamCompleted,
		LocalDate: time.Date(2026, 9, 29, 0, 0, 0, 0, time.UTC),
		DedupKey:  "achievement:khatam_completed:plan-a", PushStatus: entity.PushPending,
	})

	dispatches, summary, err := service.PreparePushBatch(
		context.Background(),
		time.Date(2026, 9, 29, 12, 0, 0, 0, time.UTC),
		10,
	)
	if err != nil {
		t.Fatalf("prepare: %v", err)
	}

	if len(dispatches) != 0 {
		t.Errorf("expected nothing to go out during quiet hours, got %d", len(dispatches))
	}

	if summary.Suppressed != 0 {
		t.Errorf("expected the achievement to be held rather than suppressed, got %d", summary.Suppressed)
	}

	if got := items.statusOf("achievement:khatam_completed:plan-a"); got != entity.PushPending {
		t.Errorf("expected the row to stay queued, got %s", got)
	}
}

// TestVerseThatLostItsDayIsSuppressed is the other half: a verse cannot be
// deferred, because delivering it tomorrow would show yesterday's verse as
// today's.
func TestVerseThatLostItsDayIsSuppressed(t *testing.T) {
	items := &fakeItemRepo{}
	service := newTestService(
		items, newFakeDailyVerseRepo(), newFakePreferencesRepo(), poolOf(3),
		&fakeDevices{tokens: map[string][]string{"user-1": {"token-a"}}},
		&fakeProgress{},
		&fakeSchedule{schedule: quietSchedule()},
	)

	key := entity.HikmahDedupKey(time.Date(2026, 9, 28, 0, 0, 0, 0, time.UTC))

	seedPending(items, entity.Item{
		UserID: "user-1", Category: entity.CategoryHikmah, Kind: entity.KindDailyVerse,
		LocalDate: time.Date(2026, 9, 28, 0, 0, 0, 0, time.UTC),
		DedupKey:  key, PushStatus: entity.PushPending,
	})

	_, summary, err := service.PreparePushBatch(
		context.Background(),
		time.Date(2026, 9, 29, 12, 0, 0, 0, time.UTC),
		10,
	)
	if err != nil {
		t.Fatalf("prepare: %v", err)
	}

	if summary.Suppressed != 1 {
		t.Errorf("expected one suppressed, got %d", summary.Suppressed)
	}

	if got := items.statusOf(key); got != entity.PushSuppressed {
		t.Errorf("expected the stale verse to be suppressed, got %s", got)
	}
}

// TestVersesOwnDayIsNotSuppressed is the guard against over-eager suppression:
// a verse published this morning and still waiting tonight is simply late.
func TestVersesOwnDayIsNotSuppressed(t *testing.T) {
	items := &fakeItemRepo{}
	service := newTestService(
		items, newFakeDailyVerseRepo(), newFakePreferencesRepo(), poolOf(3),
		&fakeDevices{tokens: map[string][]string{"user-1": {"token-a"}}},
		&fakeProgress{},
		&fakeSchedule{schedule: quietSchedule()},
	)

	key := entity.HikmahDedupKey(time.Date(2026, 9, 29, 0, 0, 0, 0, time.UTC))

	seedPending(items, entity.Item{
		UserID: "user-1", Category: entity.CategoryHikmah, Kind: entity.KindDailyVerse,
		LocalDate: time.Date(2026, 9, 29, 0, 0, 0, 0, time.UTC),
		DedupKey:  key, PushStatus: entity.PushPending,
	})

	_, summary, err := service.PreparePushBatch(
		context.Background(),
		time.Date(2026, 9, 29, 12, 0, 0, 0, time.UTC),
		10,
	)
	if err != nil {
		t.Fatalf("prepare: %v", err)
	}

	if summary.Suppressed != 0 {
		t.Errorf("expected today's verse to wait rather than be suppressed, got %d", summary.Suppressed)
	}

	if got := items.statusOf(key); got != entity.PushPending {
		t.Errorf("expected the row to stay queued, got %s", got)
	}
}

// TestSystemCeilingHoldsAtOnePushPerDay is BR-NOTIF-8. Any category is counted,
// including the verse, so the ceiling is a ceiling on the whole class.
func TestSystemCeilingHoldsAtOnePushPerDay(t *testing.T) {
	items := &fakeItemRepo{}
	service := newTestService(
		items, newFakeDailyVerseRepo(), newFakePreferencesRepo(), poolOf(3),
		&fakeDevices{tokens: map[string][]string{"user-1": {"token-a"}}},
		&fakeProgress{},
		&fakeSchedule{schedule: defaultScheduleFor()},
	)

	today := time.Date(2026, 9, 29, 0, 0, 0, 0, time.UTC)

	// One system push already went out today.
	items.items = append(items.items, entity.Item{
		ID: "sent-1", UserID: "user-1", Category: entity.CategoryHikmah,
		Kind: entity.KindDailyVerse, LocalDate: today,
		DedupKey: "hikmah:2026-09-29", PushStatus: entity.PushSent,
	})

	seedPending(items, entity.Item{
		ID: "pending-1", UserID: "user-1", Category: entity.CategoryPencapaian,
		Kind: entity.KindKhatamCompleted, LocalDate: today,
		DedupKey: "achievement:khatam_completed:plan-a", PushStatus: entity.PushPending,
	})

	_, summary, err := service.PreparePushBatch(
		context.Background(),
		time.Date(2026, 9, 29, 12, 0, 0, 0, time.UTC),
		10,
	)
	if err != nil {
		t.Fatalf("prepare: %v", err)
	}

	if summary.Suppressed != 1 {
		t.Errorf("expected the second push of the day to be held back, got %d", summary.Suppressed)
	}

	// The row is still there for the reader to find.
	if got := len(items.all()); got != 2 {
		t.Errorf("expected both rows to remain in the list, got %d", got)
	}
}

// TestGroupPushDoesNotConsumeSystemCeiling proves the kelompok category has its
// own allowance: a group push is still dispatched even when the system class has
// already spent its single slot for the day (BR-NOTIF-14).
func TestGroupPushDoesNotConsumeSystemCeiling(t *testing.T) {
	items := &fakeItemRepo{}
	service := newTestService(
		items, newFakeDailyVerseRepo(), newFakePreferencesRepo(), poolOf(3),
		&fakeDevices{tokens: map[string][]string{"user-1": {"token-a"}}},
		&fakeProgress{},
		&fakeSchedule{schedule: defaultScheduleFor()},
	)

	today := time.Date(2026, 9, 29, 0, 0, 0, 0, time.UTC)

	// The system class already sent its one push today.
	items.items = append(items.items, entity.Item{
		ID: "sent-system", UserID: "user-1", Category: entity.CategoryHikmah,
		Kind: entity.KindDailyVerse, LocalDate: today,
		DedupKey: "hikmah:2026-09-29", PushStatus: entity.PushSent,
	})

	seedPending(items, entity.Item{
		ID: "group-1", UserID: "user-1", Category: entity.CategoryKelompok,
		Kind: entity.KindGroupTurnToday, LocalDate: today,
		DedupKey: "group_turn:g1:user-1:2026-09-29", PushStatus: entity.PushPending,
	})

	dispatches, summary, err := service.PreparePushBatch(
		context.Background(),
		time.Date(2026, 9, 29, 12, 0, 0, 0, time.UTC),
		10,
	)
	if err != nil {
		t.Fatalf("prepare: %v", err)
	}

	if summary.Dispatched != 1 {
		t.Errorf("expected the group push to dispatch despite the spent system slot, got dispatched=%d suppressed=%d", summary.Dispatched, summary.Suppressed)
	}

	if len(dispatches) != 1 || dispatches[0].Category != entity.CategoryKelompok {
		t.Fatalf("expected one kelompok dispatch, got %+v", dispatches)
	}
}

// TestGroupCeilingHoldsAtFivePerDay is BR-NOTIF-14: the kelompok class has a
// five-push ceiling independent of the system class.
func TestGroupCeilingHoldsAtFivePerDay(t *testing.T) {
	items := &fakeItemRepo{}
	service := newTestService(
		items, newFakeDailyVerseRepo(), newFakePreferencesRepo(), poolOf(3),
		&fakeDevices{tokens: map[string][]string{"user-1": {"token-a"}}},
		&fakeProgress{},
		&fakeSchedule{schedule: defaultScheduleFor()},
	)

	today := time.Date(2026, 9, 29, 0, 0, 0, 0, time.UTC)

	// Five group pushes already went out today.
	for i := 1; i <= 5; i++ {
		items.items = append(items.items, entity.Item{
			ID: "sent-group-" + string(rune('0'+i)), UserID: "user-1",
			Category: entity.CategoryKelompok, Kind: entity.KindGroupTurnToday,
			LocalDate:  today,
			DedupKey:   "group_turn:g" + string(rune('0'+i)) + ":user-1:2026-09-29",
			PushStatus: entity.PushSent,
		})
	}

	seedPending(items, entity.Item{
		ID: "group-6", UserID: "user-1", Category: entity.CategoryKelompok,
		Kind: entity.KindGroupRelayOpened, LocalDate: today,
		DedupKey: "group_relay:g1:slot-1:user-1:2026-09-29", PushStatus: entity.PushPending,
	})

	_, summary, err := service.PreparePushBatch(
		context.Background(),
		time.Date(2026, 9, 29, 12, 0, 0, 0, time.UTC),
		10,
	)
	if err != nil {
		t.Fatalf("prepare: %v", err)
	}

	if summary.Suppressed != 1 {
		t.Errorf("expected the sixth group push to be suppressed, got suppressed=%d dispatched=%d", summary.Suppressed, summary.Dispatched)
	}
}

// TestReminderRowsAreNotCountedAgainstTheCeiling pins the structural separation:
// reminder projections carry no push status of their own, so they never consume
// the system allowance.
func TestReminderRowsAreNotCountedAgainstTheCeiling(t *testing.T) {
	items := &fakeItemRepo{}

	reminderLogID := "3f7c1e9a-1234-5678-90ab-cdef12345678"
	if err := (&Service{items: items}).ProjectReminder(context.Background(), ReminderProjection{
		UserID:        "user-1",
		ReminderLogID: reminderLogID,
		Kind:          string(entity.KindDaily),
		Title:         "Waktunya membaca",
		Body:          "Hari ini 4 halaman.",
		LocalDate:     time.Date(2026, 9, 29, 0, 0, 0, 0, time.UTC),
	}); err != nil {
		t.Fatalf("project: %v", err)
	}

	counts, err := items.CountSystemPushesByUserAndDate(
		context.Background(),
		[]string{"user-1"},
		time.Date(2026, 9, 29, 0, 0, 0, 0, time.UTC),
	)
	if err != nil {
		t.Fatalf("count: %v", err)
	}

	if counts["user-1"]["2026-09-29"] != 0 {
		t.Errorf("expected a reminder row not to count against the system ceiling, got %d", counts["user-1"]["2026-09-29"])
	}
}

// TestProjectedReminderCarriesTheSentText freezes the wording, so a later change
// to the copy catalogue cannot rewrite what the reader was told.
func TestProjectedReminderCarriesTheSentText(t *testing.T) {
	items := &fakeItemRepo{}
	service := &Service{items: items}

	projection := ReminderProjection{
		UserID:        "user-1",
		ReminderLogID: "3f7c1e9a-1234-5678-90ab-cdef12345678",
		Kind:          string(entity.KindDaily),
		Title:         "Waktunya membaca",
		Body:          "Hari ini 4 halaman, mulai dari Al-Baqarah:255.",
		LocalDate:     time.Date(2026, 9, 29, 0, 0, 0, 0, time.UTC),
	}

	if err := service.ProjectReminder(context.Background(), projection); err != nil {
		t.Fatalf("project: %v", err)
	}

	all := items.all()
	if len(all) != 1 {
		t.Fatalf("expected one row, got %d", len(all))
	}

	if all[0].Body != projection.Body {
		t.Errorf("expected the sent body to be stored verbatim, got %q", all[0].Body)
	}

	if all[0].Category != entity.CategoryReminder {
		t.Errorf("expected the reminder category, got %s", all[0].Category)
	}

	if all[0].SourceID == nil || *all[0].SourceID != projection.ReminderLogID {
		t.Error("expected the reminder log to be referenced")
	}
}

// TestProjectingTheSameReminderTwiceWritesOneRow covers a retried delivery.
func TestProjectingTheSameReminderTwiceWritesOneRow(t *testing.T) {
	items := &fakeItemRepo{}
	service := &Service{items: items}

	projection := ReminderProjection{
		UserID:        "user-1",
		ReminderLogID: "3f7c1e9a-1234-5678-90ab-cdef12345678",
		Kind:          string(entity.KindDaily),
		Title:         "Waktunya membaca",
		Body:          "Hari ini 4 halaman.",
		LocalDate:     time.Date(2026, 9, 29, 0, 0, 0, 0, time.UTC),
	}

	_ = service.ProjectReminder(context.Background(), projection)
	_ = service.ProjectReminder(context.Background(), projection)

	if got := len(items.all()); got != 1 {
		t.Errorf("expected one row, got %d", got)
	}
}

// TestUnknownReminderKindIsNotProjected keeps the check constraint from being
// hit by a kind the app could not render anyway.
func TestUnknownReminderKindIsNotProjected(t *testing.T) {
	items := &fakeItemRepo{}
	service := &Service{items: items}

	err := service.ProjectReminder(context.Background(), ReminderProjection{
		UserID:        "user-1",
		ReminderLogID: "3f7c1e9a-1234-5678-90ab-cdef12345678",
		Kind:          "not_a_kind",
		LocalDate:     time.Date(2026, 9, 29, 0, 0, 0, 0, time.UTC),
	})
	if err != nil {
		t.Fatalf("expected a silent skip, got %v", err)
	}

	if got := len(items.all()); got != 0 {
		t.Errorf("expected no row, got %d", got)
	}
}

// TestPruneDropsOnlyOldRowsAndNeverReminderLogs pins the retention boundary.
func TestPruneDropsOnlyOldRowsAndNeverReminderLogs(t *testing.T) {
	items := &fakeItemRepo{}
	service := &Service{items: items}

	now := time.Date(2026, 9, 29, 12, 0, 0, 0, time.UTC)

	seedPending(items, entity.Item{
		ID: "old", UserID: "user-1", DedupKey: "old",
		CreatedAt: now.AddDate(0, 0, -entity.RetentionDays-1),
	})
	seedPending(items, entity.Item{
		ID: "recent", UserID: "user-1", DedupKey: "recent",
		CreatedAt: now.AddDate(0, 0, -10),
	})

	pruned, err := service.Prune(context.Background(), now, 100)
	if err != nil {
		t.Fatalf("prune: %v", err)
	}

	if pruned != 1 {
		t.Errorf("expected one row pruned, got %d", pruned)
	}

	remaining := items.all()
	if len(remaining) != 1 || remaining[0].ID != "recent" {
		t.Errorf("expected only the recent row to survive, got %v", remaining)
	}
}

// TestSystemCeilingHoldsWithinOneBatch guards the case where two of a reader's
// system items are queued at once: they are both still pending during the pass,
// so the stored count alone would let both through.
func TestSystemCeilingHoldsWithinOneBatch(t *testing.T) {
	items := &fakeItemRepo{}
	service := newTestService(
		items, newFakeDailyVerseRepo(), newFakePreferencesRepo(), poolOf(3),
		&fakeDevices{tokens: map[string][]string{"user-1": {"token-a"}}},
		&fakeProgress{},
		&fakeSchedule{schedule: defaultScheduleFor()},
	)

	today := time.Date(2026, 9, 29, 0, 0, 0, 0, time.UTC)

	seedPending(items, entity.Item{
		ID: "pending-1", UserID: "user-1", Category: entity.CategoryHikmah,
		Kind: entity.KindDailyVerse, LocalDate: today,
		DedupKey: "hikmah:2026-09-29", PushStatus: entity.PushPending,
	})
	seedPending(items, entity.Item{
		ID: "pending-2", UserID: "user-1", Category: entity.CategoryPencapaian,
		Kind: entity.KindKhatamCompleted, LocalDate: today,
		DedupKey: "achievement:khatam_completed:plan-a", PushStatus: entity.PushPending,
	})

	dispatches, summary, err := service.PreparePushBatch(
		context.Background(),
		time.Date(2026, 9, 29, 12, 0, 0, 0, time.UTC),
		10,
	)
	if err != nil {
		t.Fatalf("prepare: %v", err)
	}

	if len(dispatches) != 1 {
		t.Errorf("expected only one push to be approved, got %d", len(dispatches))
	}

	if summary.Suppressed != 1 {
		t.Errorf("expected the second item to be suppressed, got %d", summary.Suppressed)
	}
}

// TestPreparePushBatchOneBadWriteDoesNotHoldBackTheBatch keeps the per-item write
// isolation that survives the batched reads: a terminal write that fails for one
// row must not stop the rest.
func TestPreparePushBatchOneBadWriteDoesNotHoldBackTheBatch(t *testing.T) {
	items := &fakeItemRepo{
		terminalErrFor: map[string]error{"a": errors.New("transient")},
	}
	service := newTestService(
		items, newFakeDailyVerseRepo(), newFakePreferencesRepo(), poolOf(3),
		&fakeDevices{tokens: map[string][]string{}}, // no devices: both take the skipped write
		&fakeProgress{},
		&fakeSchedule{schedule: defaultScheduleFor()},
	)

	today := time.Date(2026, 9, 29, 0, 0, 0, 0, time.UTC)

	seedPending(items, entity.Item{
		ID: "a", UserID: "user-a", Category: entity.CategoryPencapaian,
		Kind: entity.KindFirstPlan, LocalDate: today,
		DedupKey: "achievement:first_plan", PushStatus: entity.PushPending,
	})
	seedPending(items, entity.Item{
		ID: "b", UserID: "user-b", Category: entity.CategoryPencapaian,
		Kind: entity.KindKhatamCompleted, LocalDate: today,
		DedupKey: "achievement:khatam_completed:plan-b", PushStatus: entity.PushPending,
	})

	dispatches, summary, err := service.PreparePushBatch(
		context.Background(),
		time.Date(2026, 9, 29, 12, 0, 0, 0, time.UTC),
		10,
	)
	if err != nil {
		t.Fatalf("expected the failed write to be skipped, got error %v", err)
	}

	if summary.Failed != 1 {
		t.Errorf("expected 1 failed write, got %d", summary.Failed)
	}

	if summary.Skipped != 1 {
		t.Errorf("expected the healthy row to be skipped, got %d", summary.Skipped)
	}

	if len(dispatches) != 0 {
		t.Errorf("expected no dispatches without devices, got %d", len(dispatches))
	}
}

// TestPreparePushBatchBatchesItsSupportReads guards the N+1 fix: however many
// items are pending, the schedules, ceiling counts, and tokens are each read
// once for the whole batch.
func TestPreparePushBatchBatchesItsSupportReads(t *testing.T) {
	items := &fakeItemRepo{}
	devices := &fakeDevices{tokens: map[string][]string{
		"user-a": {"token-a"},
		"user-b": {"token-b"},
	}}
	schedule := &fakeSchedule{schedule: defaultScheduleFor()}

	service := newTestService(
		items, newFakeDailyVerseRepo(), newFakePreferencesRepo(), poolOf(3),
		devices, &fakeProgress{}, schedule,
	)

	today := time.Date(2026, 9, 29, 0, 0, 0, 0, time.UTC)

	seedPending(items, entity.Item{
		ID: "a1", UserID: "user-a", Category: entity.CategoryPencapaian,
		Kind: entity.KindFirstPlan, LocalDate: today,
		DedupKey: "achievement:first_plan", PushStatus: entity.PushPending,
	})
	seedPending(items, entity.Item{
		ID: "b1", UserID: "user-b", Category: entity.CategoryPencapaian,
		Kind: entity.KindKhatamCompleted, LocalDate: today,
		DedupKey: "achievement:khatam_completed:plan-b", PushStatus: entity.PushPending,
	})
	// A second row for a reader already seen must not trigger another read.
	seedPending(items, entity.Item{
		ID: "b2", UserID: "user-b", Category: entity.CategoryPencapaian,
		Kind: entity.KindJuz5, LocalDate: today,
		DedupKey: "achievement:juz_5", PushStatus: entity.PushPending,
	})

	if _, _, err := service.PreparePushBatch(
		context.Background(),
		time.Date(2026, 9, 29, 12, 0, 0, 0, time.UTC),
		10,
	); err != nil {
		t.Fatalf("prepare: %v", err)
	}

	if schedule.schedulesCalls != 1 {
		t.Errorf("expected one batched schedule read, got %d", schedule.schedulesCalls)
	}

	if devices.tokensCalls != 1 {
		t.Errorf("expected one batched token read, got %d", devices.tokensCalls)
	}

	if items.countCalls != 2 {
		t.Errorf("expected two batched ceiling reads (system + group), got %d", items.countCalls)
	}
}

// TestVerseBeforeItsHourIsHeld is the app-open guard: a verse row written early
// (opening the app before the verse hour) must wait for its hour instead of being
// pushed at once.
func TestVerseBeforeItsHourIsHeld(t *testing.T) {
	items := &fakeItemRepo{}
	service := newTestService(
		items, newFakeDailyVerseRepo(), newFakePreferencesRepo(), poolOf(3),
		&fakeDevices{tokens: map[string][]string{"user-1": {"token-a"}}},
		&fakeProgress{},
		&fakeSchedule{schedule: defaultScheduleFor()},
	)

	// 03:00 Jakarta, two hours before the 05:00 verse hour.
	now := time.Date(2026, 9, 29, 20, 0, 0, 0, time.UTC)
	verseDate := time.Date(2026, 9, 30, 0, 0, 0, 0, time.UTC)

	seedPending(items, entity.Item{
		ID: "verse-1", UserID: "user-1", Category: entity.CategoryHikmah,
		Kind: entity.KindDailyVerse, LocalDate: verseDate,
		DedupKey: entity.HikmahDedupKey(verseDate), PushStatus: entity.PushPending,
	})

	dispatches, summary, err := service.PreparePushBatch(context.Background(), now, 10)
	if err != nil {
		t.Fatalf("prepare: %v", err)
	}

	if len(dispatches) != 0 {
		t.Fatalf("expected the verse to wait for its hour, got %d dispatches", len(dispatches))
	}

	if summary.Suppressed != 0 {
		t.Errorf("expected the verse to be held, not suppressed, got %d", summary.Suppressed)
	}

	if got := items.statusOf(entity.HikmahDedupKey(verseDate)); got != entity.PushPending {
		t.Errorf("expected the verse to stay pending, got %s", got)
	}
}

// TestVerseDispatchesAtItsHour is the other side: once the hour has arrived the
// verse goes out normally.
func TestVerseDispatchesAtItsHour(t *testing.T) {
	items := &fakeItemRepo{}
	service := newTestService(
		items, newFakeDailyVerseRepo(), newFakePreferencesRepo(), poolOf(3),
		&fakeDevices{tokens: map[string][]string{"user-1": {"token-a"}}},
		&fakeProgress{},
		&fakeSchedule{schedule: defaultScheduleFor()},
	)

	// 06:00 Jakarta, after the 05:00 verse hour.
	now := time.Date(2026, 9, 29, 23, 0, 0, 0, time.UTC)
	verseDate := time.Date(2026, 9, 30, 0, 0, 0, 0, time.UTC)

	seedPending(items, entity.Item{
		ID: "verse-1", UserID: "user-1", Category: entity.CategoryHikmah,
		Kind: entity.KindDailyVerse, LocalDate: verseDate,
		DedupKey: entity.HikmahDedupKey(verseDate), PushStatus: entity.PushPending,
	})

	dispatches, _, err := service.PreparePushBatch(context.Background(), now, 10)
	if err != nil {
		t.Fatalf("prepare: %v", err)
	}

	if len(dispatches) != 1 {
		t.Fatalf("expected the verse to go out at its hour, got %d dispatches", len(dispatches))
	}
}

// TestGroupTurnBeforeItsHourIsHeld proves the daily "giliran hari ini" waits for
// the 07:00 group-turn hour instead of being pushed the moment the group job
// records it (which can be as early as midnight).
func TestGroupTurnBeforeItsHourIsHeld(t *testing.T) {
	items := &fakeItemRepo{}
	service := newTestService(
		items, newFakeDailyVerseRepo(), newFakePreferencesRepo(), poolOf(3),
		&fakeDevices{tokens: map[string][]string{"user-1": {"token-a"}}},
		&fakeProgress{},
		&fakeSchedule{schedule: defaultScheduleFor()},
	)

	// 23:00 UTC = 06:00 Jakarta, one hour before the 07:00 group-turn hour.
	now := time.Date(2026, 9, 29, 23, 0, 0, 0, time.UTC)
	turnDate := time.Date(2026, 9, 30, 0, 0, 0, 0, time.UTC)

	seedPending(items, entity.Item{
		ID: "turn-1", UserID: "user-1", Category: entity.CategoryKelompok,
		Kind: entity.KindGroupTurnToday, LocalDate: turnDate,
		DedupKey: "group_turn:g1:user-1:2026-09-30", PushStatus: entity.PushPending,
	})

	dispatches, summary, err := service.PreparePushBatch(context.Background(), now, 10)
	if err != nil {
		t.Fatalf("prepare: %v", err)
	}

	if len(dispatches) != 0 {
		t.Fatalf("expected the group turn to wait for its hour, got %d dispatches", len(dispatches))
	}

	if summary.Suppressed != 0 {
		t.Errorf("expected the group turn to be held, not suppressed, got %d", summary.Suppressed)
	}

	if got := items.statusOf("group_turn:g1:user-1:2026-09-30"); got != entity.PushPending {
		t.Errorf("expected the group turn to stay pending, got %s", got)
	}
}

// TestGroupTurnDispatchesAtItsHour is the other side: once 07:00 local has
// arrived the group turn goes out normally.
func TestGroupTurnDispatchesAtItsHour(t *testing.T) {
	items := &fakeItemRepo{}
	service := newTestService(
		items, newFakeDailyVerseRepo(), newFakePreferencesRepo(), poolOf(3),
		&fakeDevices{tokens: map[string][]string{"user-1": {"token-a"}}},
		&fakeProgress{},
		&fakeSchedule{schedule: defaultScheduleFor()},
	)

	// 00:00 UTC = 07:00 Jakarta, at the group-turn hour.
	now := time.Date(2026, 9, 30, 0, 0, 0, 0, time.UTC)
	turnDate := time.Date(2026, 9, 30, 0, 0, 0, 0, time.UTC)

	seedPending(items, entity.Item{
		ID: "turn-1", UserID: "user-1", Category: entity.CategoryKelompok,
		Kind: entity.KindGroupTurnToday, LocalDate: turnDate,
		DedupKey: "group_turn:g1:user-1:2026-09-30", PushStatus: entity.PushPending,
	})

	dispatches, _, err := service.PreparePushBatch(context.Background(), now, 10)
	if err != nil {
		t.Fatalf("prepare: %v", err)
	}

	if len(dispatches) != 1 {
		t.Fatalf("expected the group turn to go out at its hour, got %d dispatches", len(dispatches))
	}
}

// TestGroupEventKindsRemainEventDriven proves only the daily turn is scheduled to
// 07:00: the relay-opened, member-joined, invite-accepted, and completed events
// are still dispatched immediately, even before the group-turn hour.
func TestGroupEventKindsRemainEventDriven(t *testing.T) {
	for _, tc := range []struct {
		name string
		kind entity.Kind
		key  string
	}{
		{name: "relay opened", kind: entity.KindGroupRelayOpened, key: "group_relay:g1:s1:user-1:2026-09-30"},
		{name: "member joined", kind: entity.KindGroupMemberJoined, key: "group_join:g1:u2:user-1"},
		{name: "invite accepted", kind: entity.KindGroupInviteAccepted, key: "group_invite_accepted:g1:u2:user-1"},
		{name: "completed", kind: entity.KindGroupCompleted, key: "group_completed:g1:user-1"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			items := &fakeItemRepo{}
			service := newTestService(
				items, newFakeDailyVerseRepo(), newFakePreferencesRepo(), poolOf(3),
				&fakeDevices{tokens: map[string][]string{"user-1": {"token-a"}}},
				&fakeProgress{},
				&fakeSchedule{schedule: defaultScheduleFor()},
			)

			// 23:00 UTC = 06:00 Jakarta, before the 07:00 group-turn hour.
			now := time.Date(2026, 9, 29, 23, 0, 0, 0, time.UTC)

			seedPending(items, entity.Item{
				ID: "evt-1", UserID: "user-1", Category: entity.CategoryKelompok,
				Kind: tc.kind, LocalDate: time.Date(2026, 9, 30, 0, 0, 0, 0, time.UTC),
				DedupKey: tc.key, PushStatus: entity.PushPending,
			})

			dispatches, _, err := service.PreparePushBatch(context.Background(), now, 10)
			if err != nil {
				t.Fatalf("prepare: %v", err)
			}

			if len(dispatches) != 1 {
				t.Fatalf("expected the event-driven group kind to dispatch immediately, got %d dispatches", len(dispatches))
			}
		})
	}
}
