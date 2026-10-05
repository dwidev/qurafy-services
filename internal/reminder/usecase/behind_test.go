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

// behindService wires a Pro reminder service whose reading reader answers
// "currently behind" with the supplied value.
func behindService(t *testing.T, now time.Time, behind bool) (*Service, *fakeLogRepo) {
	t.Helper()

	slot := now.Add(-5 * time.Minute)

	reminders := &fakeReminderRepo{due: []entity.ScheduledReminder{behindRow("user-a", slot)}}
	devices := &fakeDeviceRepo{byUser: map[string][]entity.UserDevice{
		"user-a": {{UserID: "user-a", Token: "tok-a"}},
	}}
	logs := &fakeLogRepo{}

	reader := &fakeReadingReader{behindFn: func() (bool, error) { return behind, nil }}

	service := New(
		reminders, devices, logs, nil,
		&fakePlanReader{state: PlanState{PlanID: "plan-1"}, ok: true},
		reader,
	).WithClock(func() time.Time { return now }).
		WithTierProvider(testTierProvider{tier: entitlement.TierPro})

	return service, logs
}

// TestProcessDue_BehindFiresWhenCurrentlyBehind is the positive case: a Pro
// reader whose latest past day is unread gets the contextual reminder.
func TestProcessDue_BehindFiresWhenCurrentlyBehind(t *testing.T) {
	loc := jakartaLocation(t)
	now := time.Date(2026, 9, 30, 20, 5, 0, 0, loc)

	service, _ := behindService(t, now, true)

	dispatches, _, err := service.ProcessDue(context.Background(), now, 100, 2*time.Hour)
	if err != nil {
		t.Fatalf("process due: %v", err)
	}

	if len(dispatches) != 1 || dispatches[0].Kind != entity.ReminderKindBehind {
		t.Fatalf("expected one behind dispatch, got %+v", dispatches)
	}
}

// TestProcessDue_BehindSilentWhenNoLongerBehind pins the fix: once the reader
// has caught up on the latest past day, historical missed days no longer make
// the behind reminder due, so nothing is sent.
func TestProcessDue_BehindSilentWhenNoLongerBehind(t *testing.T) {
	loc := jakartaLocation(t)
	now := time.Date(2026, 9, 30, 20, 5, 0, 0, loc)

	service, logs := behindService(t, now, false)

	dispatches, _, err := service.ProcessDue(context.Background(), now, 100, 2*time.Hour)
	if err != nil {
		t.Fatalf("process due: %v", err)
	}

	if len(dispatches) != 0 {
		t.Fatalf("expected no dispatch for a caught-up reader, got %+v", dispatches)
	}

	if len(logs.claimed) != 0 {
		t.Errorf("expected no slot claimed, got %d", len(logs.claimed))
	}
}
