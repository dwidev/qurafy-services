package usecase

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"qurafy-services/internal/notification/entity"
	"qurafy-services/pkg/entitlement"
	"qurafy-services/pkg/i18n"
	"qurafy-services/pkg/quiethours"
)

// mondayMorning is the pinned instant for the recap tests: Monday 06:00 in
// Jakarta, which is exactly when the weekly recap is due.
func mondayMorning(t *testing.T) time.Time {
	t.Helper()

	loc := jakarta(t)

	return time.Date(2026, 9, 28, 6, 0, 0, 0, loc)
}

func jakarta(t *testing.T) *time.Location {
	t.Helper()

	loc, err := time.LoadLocation("Asia/Jakarta")
	if err != nil {
		t.Fatalf("load Jakarta: %v", err)
	}

	return loc
}

// recapService wires a service with the recap reader and a Pro gate, which is
// the only configuration the weekly pass runs in.
func recapService(t *testing.T, tier entitlement.Tier, reader *fakeRecapReader) (*Service, *fakeItemRepo, *fakePreferencesRepo) {
	t.Helper()

	items := &fakeItemRepo{}
	preferences := newFakePreferencesRepo()

	service := New(items, newFakeDailyVerseRepo(), preferences, &fakeVersePool{}, &fakeDevices{}, &fakeProgress{}, &fakeSchedule{schedule: defaultScheduleFor()}).
		WithRecapReader(reader).
		WithTierProvider(fakeTierProvider{tier: tier})

	return service, items, preferences
}

// pendingRecap builds one due preference for a reader.
func pendingRecap(userID string, dueAt time.Time) entity.ScheduledPreference {
	return entity.ScheduledPreference{
		Preferences: entity.Preferences{UserID: userID, PencapaianEnabled: true, RecapNextSendAt: &dueAt},
		Schedule:    defaultScheduleFor(),
	}
}

// TestFanOutWeeklyRecap_SendsToProReader is the happy path: a Pro reader whose
// Monday send time has arrived receives a recap row naming last week's numbers.
func TestFanOutWeeklyRecap_SendsToProReader(t *testing.T) {
	now := mondayMorning(t)

	// The covered week is the seven days before this Monday.
	weekStart := time.Date(2026, 9, 21, 0, 0, 0, 0, time.UTC)

	reader := &fakeRecapReader{byWeekStart: map[string]entity.WeeklyRecapSummary{
		"2026-09-21": {
			WeekStart:            weekStart,
			WeekLabel:            "21 - 27 Sep 2026",
			ActiveDays:           5,
			TotalPagesRead:       32,
			TotalDurationMinutes: 90,
		},
	}}

	service, items, preferences := recapService(t, entitlement.TierPro, reader)
	preferences.recapDue = []entity.ScheduledPreference{pendingRecap("pro-1", now.Add(-time.Minute))}

	summary, err := service.FanOutWeeklyRecap(context.Background(), now, 100)
	if err != nil {
		t.Fatalf("fan out: %v", err)
	}

	if summary.Sent != 1 {
		t.Fatalf("expected 1 recap sent, got %d", summary.Sent)
	}

	created := items.all()
	if len(created) != 1 {
		t.Fatalf("expected 1 row, got %d", len(created))
	}

	row := created[0]
	if row.Category != entity.CategoryRecap || row.Kind != entity.KindWeeklyRecap {
		t.Errorf("unexpected category/kind: %s/%s", row.Category, row.Kind)
	}

	if !row.LocalDate.Equal(time.Date(2026, 9, 28, 0, 0, 0, 0, time.UTC)) {
		t.Errorf("expected the row dated on the send Monday, got %s", row.LocalDate)
	}

	if row.DedupKey != entity.WeeklyRecapDedupKey(weekStart) {
		t.Errorf("unexpected dedup key: %s", row.DedupKey)
	}

	if row.PushStatus != entity.PushPending {
		t.Errorf("expected a pending push, got %s", row.PushStatus)
	}

	// The reader must have been asked about last week, not this one.
	if len(reader.askedFor) != 1 || reader.askedFor[0] != "2026-09-21" {
		t.Errorf("expected the recap to be read for 2026-09-21, got %v", reader.askedFor)
	}

	// The cursor must move to next Monday.
	next := preferences.recapNextSends["pro-1"]
	if next == nil || next.Weekday() != time.Monday {
		t.Errorf("expected the cursor to advance to a Monday, got %v", next)
	}
}

// TestFanOutWeeklyRecap_SkipsFreeReader guards the Pro gate: a free reader on the
// same schedule gets no row, but the cursor still moves so the row is not
// revisited every tick.
func TestFanOutWeeklyRecap_SkipsFreeReader(t *testing.T) {
	now := mondayMorning(t)

	reader := &fakeRecapReader{byWeekStart: map[string]entity.WeeklyRecapSummary{
		"2026-09-21": {ActiveDays: 5, TotalPagesRead: 32},
	}}

	service, items, preferences := recapService(t, entitlement.TierFree, reader)
	preferences.recapDue = []entity.ScheduledPreference{pendingRecap("free-1", now.Add(-time.Minute))}

	summary, err := service.FanOutWeeklyRecap(context.Background(), now, 100)
	if err != nil {
		t.Fatalf("fan out: %v", err)
	}

	if summary.Sent != 0 || len(items.all()) != 0 {
		t.Fatalf("expected no recap for a free reader, got sent=%d rows=%d", summary.Sent, len(items.all()))
	}

	if len(reader.askedFor) != 0 {
		t.Errorf("expected the free reader's recap never to be read, got %v", reader.askedFor)
	}

	if preferences.recapNextSends["free-1"] == nil {
		t.Errorf("expected the cursor to still advance for a free reader")
	}
}

// TestFanOutWeeklyRecap_SkipsEmptyWeek guards the empty-week rule: a Pro reader
// whose week held no reading gets no row and no push.
func TestFanOutWeeklyRecap_SkipsEmptyWeek(t *testing.T) {
	now := mondayMorning(t)

	// The reader returns no summary at all for the week.
	reader := &fakeRecapReader{byWeekStart: map[string]entity.WeeklyRecapSummary{}}

	service, items, preferences := recapService(t, entitlement.TierPro, reader)
	preferences.recapDue = []entity.ScheduledPreference{pendingRecap("pro-1", now.Add(-time.Minute))}

	summary, err := service.FanOutWeeklyRecap(context.Background(), now, 100)
	if err != nil {
		t.Fatalf("fan out: %v", err)
	}

	if summary.Sent != 0 || len(items.all()) != 0 {
		t.Fatalf("expected an empty week to send nothing, got sent=%d rows=%d", summary.Sent, len(items.all()))
	}
}

// TestFanOutWeeklyRecap_IsIdempotent proves the dedup key holds: running the pass
// twice for the same week writes one row.
func TestFanOutWeeklyRecap_IsIdempotent(t *testing.T) {
	now := mondayMorning(t)

	reader := &fakeRecapReader{byWeekStart: map[string]entity.WeeklyRecapSummary{
		"2026-09-21": {ActiveDays: 5, TotalPagesRead: 32},
	}}

	service, items, preferences := recapService(t, entitlement.TierPro, reader)

	for range 2 {
		preferences.recapDue = []entity.ScheduledPreference{pendingRecap("pro-1", now.Add(-time.Minute))}

		if _, err := service.FanOutWeeklyRecap(context.Background(), now, 100); err != nil {
			t.Fatalf("fan out: %v", err)
		}
	}

	if len(items.all()) != 1 {
		t.Fatalf("expected one row after two passes, got %d", len(items.all()))
	}
}

// TestFanOutWeeklyRecap_ReaderErrorDoesNotFailThePass keeps one reader's read
// failure from dropping every other recap.
func TestFanOutWeeklyRecap_ReaderErrorDoesNotFailThePass(t *testing.T) {
	now := mondayMorning(t)

	reader := &fakeRecapReader{err: errors.New("recap read failed")}

	service, items, preferences := recapService(t, entitlement.TierPro, reader)
	preferences.recapDue = []entity.ScheduledPreference{
		pendingRecap("pro-a", now.Add(-time.Minute)),
		pendingRecap("pro-b", now.Add(-time.Minute)),
	}

	summary, err := service.FanOutWeeklyRecap(context.Background(), now, 100)
	if err != nil {
		t.Fatalf("expected the pass to survive a reader error, got %v", err)
	}

	if summary.Sent != 0 || len(items.all()) != 0 {
		t.Fatalf("expected no rows when every read fails, got sent=%d", summary.Sent)
	}

	// Both cursors must still move, so neither reader is retried in a hot loop.
	for _, userID := range []string{"pro-a", "pro-b"} {
		if preferences.recapNextSends[userID] == nil {
			t.Errorf("expected the cursor for %s to advance despite the error", userID)
		}
	}
}

// TestNextWeeklySlot_IsNextMondaySix proves the schedule math: from a Monday
// after the hour, the next slot is a week away; from mid-week, it is the coming
// Monday.
func TestNextWeeklySlot_IsNextMondaySix(t *testing.T) {
	loc := jakarta(t)

	// Monday 07:00: today's 06:00 has passed, so the next slot is next Monday.
	after := time.Date(2026, 9, 28, 7, 0, 0, 0, loc)

	slot, ok := nextWeeklySlot(after, quiethours.QuietHours{}, loc)
	if !ok {
		t.Fatal("expected a slot")
	}

	want := time.Date(2026, 10, 5, 6, 0, 0, 0, loc)
	if !slot.Equal(want) {
		t.Errorf("expected %s, got %s", want, slot)
	}

	// Wednesday: the coming Monday.
	midweek := time.Date(2026, 9, 30, 12, 0, 0, 0, loc)

	slot, ok = nextWeeklySlot(midweek, quiethours.QuietHours{}, loc)
	if !ok {
		t.Fatal("expected a slot from mid-week")
	}

	want = time.Date(2026, 10, 5, 6, 0, 0, 0, loc)
	if !slot.Equal(want) {
		t.Errorf("expected %s, got %s", want, slot)
	}
}

// TestRenderWeeklyRecap_NamesTheWeek is the wording check: the body states the
// week's days, pages, and minutes without naming a missed day.
func TestRenderWeeklyRecap_NamesTheWeek(t *testing.T) {
	message := RenderWeeklyRecap(i18n.LocaleID, entity.WeeklyRecapSummary{
		WeekLabel:            "21 - 27 Sep 2026",
		ActiveDays:           5,
		TotalPagesRead:       32,
		TotalDurationMinutes: 90,
	})

	if message.Title == "" || message.Body == "" {
		t.Fatal("expected a non-empty recap message")
	}

	if !strings.Contains(message.Body, "21 - 27 Sep 2026") {
		t.Errorf("expected the week label in the body, got %q", message.Body)
	}

	for _, want := range []string{"5 hari membaca", "32 halaman", "90 menit"} {
		if !strings.Contains(message.Body, want) {
			t.Errorf("expected %q in the body, got %q", want, message.Body)
		}
	}
}

// TestRenderWeeklyRecap_DropsUnmeasuredMinutes keeps a reader who reads without
// the timer from being told the week held zero minutes.
func TestRenderWeeklyRecap_DropsUnmeasuredMinutes(t *testing.T) {
	message := RenderWeeklyRecap(i18n.LocaleID, entity.WeeklyRecapSummary{
		WeekLabel:      "21 - 27 Sep 2026",
		ActiveDays:     5,
		TotalPagesRead: 32,
	})

	if strings.Contains(message.Body, "0 menit") {
		t.Errorf("expected zero minutes to be omitted, got %q", message.Body)
	}
}
