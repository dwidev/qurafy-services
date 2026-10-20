package usecase

import (
	"context"
	"testing"
	"time"

	"qurafy-services/internal/reminder/entity"
	"qurafy-services/pkg/entitlement"
)

// behindRow builds a due "behind" reminder for one reader. It is Pro-only, so
// tests wire a Pro tier provider alongside it.
func behindRow(userID string, slot time.Time) entity.ScheduledReminder {
	row := dueRow(userID, slot)
	row.Reminder.Kind = entity.ReminderKindBehind

	return row
}

// weekendRow builds a due "weekend" reminder for one reader. It is Pro-only.
func weekendRow(userID string, slot time.Time) entity.ScheduledReminder {
	row := dueRow(userID, slot)
	row.Reminder.Kind = entity.ReminderKindWeekend

	return row
}

// behindService wires a Pro reminder service whose reading reader reports the
// supplied day schedule (hasSchedule) and whether it is already read (hasRead).
// The behind trigger fires only when today has a schedule and it is still unread.
func behindService(t *testing.T, now time.Time, hasSchedule, hasRead bool) (*Service, *fakeLogRepo) {
	t.Helper()

	slot := now.Add(-5 * time.Minute)

	reminders := &fakeReminderRepo{due: []entity.ScheduledReminder{behindRow("user-a", slot)}}
	devices := &fakeDeviceRepo{byUser: map[string][]entity.UserDevice{
		"user-a": {{UserID: "user-a", Token: "tok-a"}},
	}}
	logs := &fakeLogRepo{}

	reader := &fakeReadingReader{hasSchedule: hasSchedule, hasRead: hasRead}

	service := New(
		reminders, devices, logs, nil,
		&fakePlanReader{state: PlanState{PlanID: "plan-1"}, ok: true},
		reader,
	).WithClock(func() time.Time { return now }).
		WithTierProvider(testTierProvider{tier: entitlement.TierPro})

	return service, logs
}

// TestProcessDue_BehindFiresWhenTodayUnread is the positive case: a Pro reader
// whose day has a schedule and has not been read gets the safety-net reminder
// once the send hour has passed.
func TestProcessDue_BehindFiresWhenTodayUnread(t *testing.T) {
	loc := jakartaLocation(t)
	now := time.Date(2026, 9, 30, 20, 5, 0, 0, loc)

	service, _ := behindService(t, now, true, false)

	dispatches, _, err := service.ProcessDue(context.Background(), now, 100, 2*time.Hour)
	if err != nil {
		t.Fatalf("process due: %v", err)
	}

	if len(dispatches) != 1 || dispatches[0].Kind != entity.ReminderKindBehind {
		t.Fatalf("expected one behind dispatch, got %+v", dispatches)
	}
}

// TestProcessDue_BehindSilentWhenTodayRead pins the new meaning: once the reader
// has completed today's schedule, the behind reminder does not fire, even if
// earlier days were missed.
func TestProcessDue_BehindSilentWhenTodayRead(t *testing.T) {
	loc := jakartaLocation(t)
	now := time.Date(2026, 9, 30, 20, 5, 0, 0, loc)

	service, logs := behindService(t, now, true, true)

	dispatches, _, err := service.ProcessDue(context.Background(), now, 100, 2*time.Hour)
	if err != nil {
		t.Fatalf("process due: %v", err)
	}

	if len(dispatches) != 0 {
		t.Fatalf("expected no dispatch for a read-up reader, got %+v", dispatches)
	}

	if len(logs.claimed) != 0 {
		t.Errorf("expected no slot claimed, got %d", len(logs.claimed))
	}
}

// TestProcessDue_BehindSilentWithoutTodaySchedule pins that a day with no
// schedule is not "behind": there was nothing to read, so no safety-net reminder.
func TestProcessDue_BehindSilentWithoutTodaySchedule(t *testing.T) {
	loc := jakartaLocation(t)
	now := time.Date(2026, 9, 30, 20, 5, 0, 0, loc)

	service, logs := behindService(t, now, false, false)

	dispatches, _, err := service.ProcessDue(context.Background(), now, 100, 2*time.Hour)
	if err != nil {
		t.Fatalf("process due: %v", err)
	}

	if len(dispatches) != 0 {
		t.Fatalf("expected no dispatch without a today schedule, got %+v", dispatches)
	}

	if len(logs.claimed) != 0 {
		t.Errorf("expected no slot claimed, got %d", len(logs.claimed))
	}
}

// TestProcessDue_ContextualKindsDoNotCancelEachOther pins Task 1: the weekend
// and behind reminders are delivered alongside the daily reminder instead of one
// cancelling the others through priority. On a Friday where the reader is also
// behind (today unread), all three fit inside the Pro ceiling (3/day) and must
// all go out.
func TestProcessDue_ContextualKindsDoNotCancelEachOther(t *testing.T) {
	loc := jakartaLocation(t)
	now := time.Date(2026, 10, 2, 20, 5, 0, 0, loc) // Friday, 20:05
	slot := now.Add(-5 * time.Minute)

	reminders := &fakeReminderRepo{due: []entity.ScheduledReminder{
		dueRow("user-a", slot),
		weekendRow("user-a", slot),
		behindRow("user-a", slot),
	}}

	devices := &fakeDeviceRepo{byUser: map[string][]entity.UserDevice{
		"user-a": {{UserID: "user-a", Token: "tok-a"}},
	}}
	logs := &fakeLogRepo{}

	reader := &fakeReadingReader{hasSchedule: true, hasRead: false}

	service := New(
		reminders, devices, logs, nil,
		&fakePlanReader{state: PlanState{PlanID: "plan-1"}, ok: true},
		reader,
	).WithClock(func() time.Time { return now }).
		WithTierProvider(testTierProvider{tier: entitlement.TierPro})

	dispatches, summary, err := service.ProcessDue(context.Background(), now, 100, 2*time.Hour)
	if err != nil {
		t.Fatalf("process due: %v", err)
	}

	if summary.Dispatched != 3 || len(dispatches) != 3 {
		t.Fatalf("expected all three kinds to dispatch, got dispatched=%d dispatches=%d", summary.Dispatched, len(dispatches))
	}

	kinds := map[entity.ReminderKind]bool{}
	for _, d := range dispatches {
		kinds[d.Kind] = true
	}

	for _, want := range []entity.ReminderKind{entity.ReminderKindDaily, entity.ReminderKindWeekend, entity.ReminderKindBehind} {
		if !kinds[want] {
			t.Errorf("expected a %s dispatch, got kinds %v", want, kinds)
		}
	}
}

// TestProcessDue_ContextualKindsRespectTheCeiling pins the ceiling still holds
// once contextual kinds are no longer cancelled: with the Pro ceiling already
// partly spent, only the remaining allowance is dispatched and the rest are
// recorded as skipped by the tier limit rather than sent.
func TestProcessDue_ContextualKindsRespectTheCeiling(t *testing.T) {
	loc := jakartaLocation(t)
	now := time.Date(2026, 10, 2, 20, 5, 0, 0, loc) // Friday, 20:05
	slot := now.Add(-5 * time.Minute)

	reminders := &fakeReminderRepo{due: []entity.ScheduledReminder{
		dueRow("user-a", slot),
		weekendRow("user-a", slot),
		behindRow("user-a", slot),
	}}

	devices := &fakeDeviceRepo{byUser: map[string][]entity.UserDevice{
		"user-a": {{UserID: "user-a", Token: "tok-a"}},
	}}

	// Two reminders already sent today leaves room for exactly one more.
	logs := &fakeLogRepo{sentOnDate: func(string) (int, error) { return 2, nil }}

	reader := &fakeReadingReader{hasSchedule: true, hasRead: false}

	service := New(
		reminders, devices, logs, nil,
		&fakePlanReader{state: PlanState{PlanID: "plan-1"}, ok: true},
		reader,
	).WithClock(func() time.Time { return now }).
		WithTierProvider(testTierProvider{tier: entitlement.TierPro})

	dispatches, summary, err := service.ProcessDue(context.Background(), now, 100, 2*time.Hour)
	if err != nil {
		t.Fatalf("process due: %v", err)
	}

	if summary.Dispatched != 1 || len(dispatches) != 1 {
		t.Fatalf("expected exactly one dispatch within the ceiling, got dispatched=%d dispatches=%d", summary.Dispatched, len(dispatches))
	}

	if summary.Skipped != 2 {
		t.Errorf("expected two skipped (ceiling), got skipped=%d", summary.Skipped)
	}
}
