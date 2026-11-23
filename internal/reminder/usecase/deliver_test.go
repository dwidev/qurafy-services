package usecase

import (
	"context"
	"errors"
	"testing"
	"time"

	"qurafy-services/internal/reminder/entity"
	"qurafy-services/pkg/entitlement"
)

// fakeDeviceRepo hands out a fixed token set per reader.
type fakeDeviceRepo struct {
	byUser    map[string][]entity.UserDevice
	invalid   []string
	markCalls int
}

func (f *fakeDeviceRepo) Upsert(_ context.Context, device entity.UserDevice) (entity.UserDevice, error) {
	return device, nil
}

func (f *fakeDeviceRepo) Deactivate(context.Context, string, string) error {
	return nil
}

func (f *fakeDeviceRepo) FindActiveByUserID(_ context.Context, userID string) ([]entity.UserDevice, error) {
	return f.byUser[userID], nil
}

func (f *fakeDeviceRepo) FindActiveByUserIDs(_ context.Context, userIDs []string) (map[string][]entity.UserDevice, error) {
	devices := make(map[string][]entity.UserDevice, len(userIDs))

	for _, userID := range userIDs {
		if userDevices, ok := f.byUser[userID]; ok {
			devices[userID] = userDevices
		}
	}

	return devices, nil
}

func (f *fakeDeviceRepo) MarkInvalid(_ context.Context, tokens []string) (int, error) {
	f.invalid = append(f.invalid, tokens...)

	return len(tokens), nil
}

// fakeLogRepo is an in-memory slot ledger. sentOnDate lets a test make one
// reader's group fail without touching the others.
type fakeLogRepo struct {
	sentOnDate func(userID string) (int, error)
	claimed    []entity.ReminderLog
}

func (f *fakeLogRepo) ClaimSlot(_ context.Context, log entity.ReminderLog) (entity.ReminderLog, bool, error) {
	if log.ID == "" {
		log.ID = "log-" + log.UserID
	}

	f.claimed = append(f.claimed, log)

	return log, true, nil
}

func (f *fakeLogRepo) MarkSent(context.Context, string, string, int, time.Time) error {
	return nil
}

func (f *fakeLogRepo) MarkFailed(context.Context, string) error {
	return nil
}

func (f *fakeLogRepo) MarkTerminal(context.Context, string, entity.ReminderStatus, *entity.SkipReason) error {
	return nil
}

func (f *fakeLogRepo) RecordOpen(context.Context, string, string, time.Time, entity.OpenSource, time.Duration) (bool, error) {
	return false, nil
}

func (f *fakeLogRepo) CountSentOnDate(_ context.Context, userID string, _ time.Time) (int, error) {
	if f.sentOnDate != nil {
		return f.sentOnDate(userID)
	}

	return 0, nil
}

func (f *fakeLogRepo) HasResumeLogForPause(context.Context, string, time.Time) (bool, error) {
	return false, nil
}

func (f *fakeLogRepo) ReclaimStalePending(context.Context, time.Time) (int, error) {
	return 0, nil
}

// fakePlanReader reports one fixed plan state for every reader.
type fakePlanReader struct {
	state PlanState
	ok    bool

	// calls counts ActivePlanState invocations, so a test can prove the plan is
	// read once per reader even when several kinds are due at once.
	calls int
}

func (f *fakePlanReader) ActivePlanState(context.Context, string) (PlanState, bool, error) {
	f.calls++

	return f.state, f.ok, nil
}

func (f *fakePlanReader) HasAnyPlan(context.Context, string) (bool, error) {
	return true, nil
}

func (f *fakePlanReader) HasActivePlans(_ context.Context, userIDs []string) (map[string]bool, error) {
	f.calls++

	active := make(map[string]bool, len(userIDs))

	if f.ok {
		for _, userID := range userIDs {
			active[userID] = true
		}
	}

	return active, nil
}

// fakeReadingReader reports a configurable day reading. By default it reports no
// schedule (hasSchedule=false), so a daily reminder is a candidate (nothing has
// been read). Tests pin hasSchedule and hasRead to exercise the behind trigger,
// which now keys on "today has a schedule and is unread".
type fakeReadingReader struct {
	hasSchedule bool
	hasRead     bool

	// calls counts DayReading invocations, so a test can prove the reading is
	// read at most once per reader even when several kinds are due at once.
	calls int
}

func (f *fakeReadingReader) DayReading(context.Context, string, time.Time) (DayReading, bool, error) {
	f.calls++

	return DayReading{HasRead: f.hasRead}, f.hasSchedule, nil
}

// countingTierProvider reports a fixed tier and counts both the single-reader and
// batched reads, so a test can prove a fan-out used Tiers once rather than Tier
// per reader.
type countingTierProvider struct {
	tier       entitlement.Tier
	tierCalls  int
	tiersCalls int
}

func (p *countingTierProvider) Tier(context.Context, string) (entitlement.Tier, error) {
	p.tierCalls++

	return p.tier, nil
}

func (p *countingTierProvider) Tiers(_ context.Context, userIDs []string) (map[string]entitlement.Tier, error) {
	p.tiersCalls++

	tiers := make(map[string]entitlement.Tier, len(userIDs))

	for _, userID := range userIDs {
		tiers[userID] = p.tier
	}

	return tiers, nil
}

func dueRow(userID string, slot time.Time) entity.ScheduledReminder {
	value := slot

	return entity.ScheduledReminder{
		Reminder: entity.UserReminder{
			ID:         "rem-" + userID,
			UserID:     userID,
			Kind:       entity.ReminderKindDaily,
			IsActive:   true,
			NextSendAt: &value,
		},
		Shared: entity.ReminderSharedSettings{
			UserID:   userID,
			Timezone: "Asia/Jakarta",
			SendHour: 20,
		},
	}
}

// TestProcessDue_OneReaderFailureDoesNotDropTheBatch guards high-priority fix 1:
// a reader whose group fails must not take the dispatches already collected for
// other readers with it.
func TestProcessDue_OneReaderFailureDoesNotDropTheBatch(t *testing.T) {
	loc := jakartaLocation(t)
	now := time.Date(2026, 9, 30, 20, 5, 0, 0, loc)
	slot := now.Add(-5 * time.Minute)

	reminders := &fakeReminderRepo{
		due: []entity.ScheduledReminder{
			dueRow("user-a", slot),
			dueRow("user-b", slot),
		},
	}

	logs := &fakeLogRepo{
		sentOnDate: func(userID string) (int, error) {
			if userID == "user-b" {
				return 0, errors.New("transient failure")
			}

			return 0, nil
		},
	}

	devices := &fakeDeviceRepo{byUser: map[string][]entity.UserDevice{
		"user-a": {{UserID: "user-a", Token: "tok-a"}},
		"user-b": {{UserID: "user-b", Token: "tok-b"}},
	}}

	service := New(reminders, devices, logs, nil, &fakePlanReader{state: PlanState{PlanID: "plan-1"}, ok: true}, &fakeReadingReader{}).
		WithClock(func() time.Time { return now })

	dispatches, summary, err := service.ProcessDue(context.Background(), now, 100, 2*time.Hour)
	if err != nil {
		t.Fatalf("expected the failing reader to be skipped, got error %v", err)
	}

	if summary.Failed != 1 {
		t.Errorf("expected 1 failed reader, got %d", summary.Failed)
	}

	if len(dispatches) != 1 {
		t.Fatalf("expected the healthy reader's dispatch to survive, got %d dispatches", len(dispatches))
	}

	if dispatches[0].UserID != "user-a" {
		t.Errorf("expected user-a's dispatch, got %s", dispatches[0].UserID)
	}
}

// TestProcessDue_WinnerWithoutDeviceKeepsItsSendTime guards high-priority fix 2:
// a chosen winner with no active device must not have its send time advanced, so
// a device registered later the same day can still receive the reminder.
func TestProcessDue_WinnerWithoutDeviceKeepsItsSendTime(t *testing.T) {
	loc := jakartaLocation(t)
	now := time.Date(2026, 9, 30, 20, 5, 0, 0, loc)
	slot := now.Add(-5 * time.Minute)

	reminders := &fakeReminderRepo{
		due: []entity.ScheduledReminder{dueRow("user-a", slot)},
	}

	devices := &fakeDeviceRepo{byUser: map[string][]entity.UserDevice{}}
	logs := &fakeLogRepo{}

	service := New(reminders, devices, logs, nil, &fakePlanReader{state: PlanState{PlanID: "plan-1"}, ok: true}, &fakeReadingReader{}).
		WithClock(func() time.Time { return now })

	dispatches, summary, err := service.ProcessDue(context.Background(), now, 100, 2*time.Hour)
	if err != nil {
		t.Fatalf("process due: %v", err)
	}

	if len(dispatches) != 0 {
		t.Fatalf("expected no dispatch without a device, got %d", len(dispatches))
	}

	if summary.Undeliverable != 1 {
		t.Errorf("expected 1 undeliverable winner, got %d", summary.Undeliverable)
	}

	if len(reminders.nextSendAtCalls) != 0 {
		t.Errorf("expected the send time to be left untouched, got %d writes", len(reminders.nextSendAtCalls))
	}

	if len(logs.claimed) != 0 {
		t.Errorf("expected no slot claimed without a device, got %d", len(logs.claimed))
	}
}

// TestProcessDue_DowngradedUserIsNotSentAtTheOldProHour guards the scheduler half
// of the reported bug: a row whose stored time is a Pro custom hour stays due at
// that hour after a downgrade, and the job used to fire it there. On Free the
// effective hour is the default, so a row due before that hour must be moved to
// the default slot and not delivered.
func TestProcessDue_DowngradedUserIsNotSentAtTheOldProHour(t *testing.T) {
	loc := jakartaLocation(t)

	// The stale Pro hour (09:00) has arrived, but the default hour (20:00) has
	// not. A correct pass sends nothing and reschedules to 20:00.
	now := time.Date(2026, 9, 30, 9, 5, 0, 0, loc)

	row := dueRow("user-a", time.Date(2026, 9, 30, 9, 0, 0, 0, loc))
	row.Shared.SendHour = 9 // as stored while Pro

	reminders := &fakeReminderRepo{due: []entity.ScheduledReminder{row}}

	devices := &fakeDeviceRepo{byUser: map[string][]entity.UserDevice{
		"user-a": {{UserID: "user-a", Token: "tok-a"}},
	}}
	logs := &fakeLogRepo{}

	service := New(reminders, devices, logs, nil, &fakePlanReader{state: PlanState{PlanID: "plan-1"}, ok: true}, &fakeReadingReader{}).
		WithClock(func() time.Time { return now }).
		WithTierProvider(testTierProvider{tier: entitlement.TierFree})

	dispatches, summary, err := service.ProcessDue(context.Background(), now, 100, 2*time.Hour)
	if err != nil {
		t.Fatalf("process due: %v", err)
	}

	if len(dispatches) != 0 {
		t.Fatalf("expected no delivery at the old Pro hour, got %d dispatches", len(dispatches))
	}

	if summary.Dispatched != 0 {
		t.Errorf("expected 0 dispatched, got %d", summary.Dispatched)
	}

	// The row's schedule must be moved to the default hour.
	if len(reminders.nextSendAtCalls) != 1 {
		t.Fatalf("expected the row to be rescheduled once, got %d writes", len(reminders.nextSendAtCalls))
	}

	want := time.Date(2026, 9, 30, entity.DefaultSendHour, 0, 0, 0, loc)
	got := reminders.nextSendAtCalls[0].value
	if got == nil || !got.Equal(want) {
		t.Errorf("expected reschedule to the default hour %s, got %v", want, got)
	}
}

// TestProcessDue_ProUserStillSentAtCustomHour is the counterweight: a Pro user's
// custom hour must keep working, so the downgrade guard does not flatten every
// custom hour for everyone.
func TestProcessDue_ProUserStillSentAtCustomHour(t *testing.T) {
	loc := jakartaLocation(t)
	now := time.Date(2026, 9, 30, 9, 5, 0, 0, loc)

	row := dueRow("user-a", time.Date(2026, 9, 30, 9, 0, 0, 0, loc))
	row.Shared.SendHour = 9

	reminders := &fakeReminderRepo{due: []entity.ScheduledReminder{row}}

	devices := &fakeDeviceRepo{byUser: map[string][]entity.UserDevice{
		"user-a": {{UserID: "user-a", Token: "tok-a"}},
	}}
	logs := &fakeLogRepo{}

	service := New(reminders, devices, logs, nil, &fakePlanReader{state: PlanState{PlanID: "plan-1"}, ok: true}, &fakeReadingReader{}).
		WithClock(func() time.Time { return now }).
		WithTierProvider(testTierProvider{tier: entitlement.TierPro})

	dispatches, summary, err := service.ProcessDue(context.Background(), now, 100, 2*time.Hour)
	if err != nil {
		t.Fatalf("process due: %v", err)
	}

	if summary.Dispatched != 1 || len(dispatches) != 1 {
		t.Fatalf("expected the Pro custom hour to deliver, got dispatched=%d dispatches=%d", summary.Dispatched, len(dispatches))
	}

	if dispatches[0].UserID != "user-a" {
		t.Errorf("expected user-a's dispatch, got %s", dispatches[0].UserID)
	}
}

// TestReconcileDormant_WeekendRevivesToFriday pins Task 2 on the revive path: a
// dormant weekend row woken by a new plan must be scheduled to the coming Friday,
// not to the ordinary next slot.
func TestReconcileDormant_WeekendRevivesToFriday(t *testing.T) {
	loc := jakartaLocation(t)
	now := time.Date(2026, 9, 30, 15, 0, 0, 0, loc) // Wednesday

	dormant := weekendRow("user-a", time.Time{})
	dormant.Reminder.NextSendAt = nil

	reminders := &fakeReminderRepo{dormant: []entity.ScheduledReminder{dormant}}
	devices := &fakeDeviceRepo{}
	logs := &fakeLogRepo{}

	service := New(reminders, devices, logs, nil, &fakePlanReader{state: PlanState{PlanID: "plan-1"}, ok: true}, &fakeReadingReader{}).
		WithClock(func() time.Time { return now }).
		WithTierProvider(testTierProvider{tier: entitlement.TierPro})

	revived, err := service.ReconcileDormant(context.Background(), now, 100)
	if err != nil {
		t.Fatalf("reconcile dormant: %v", err)
	}

	if revived != 1 {
		t.Fatalf("expected 1 revived row, got %d", revived)
	}

	if len(reminders.nextSendAtCalls) != 1 {
		t.Fatalf("expected 1 next-send-at write, got %d", len(reminders.nextSendAtCalls))
	}

	want := time.Date(2026, 10, 2, 20, 0, 0, 0, loc) // Friday
	got := reminders.nextSendAtCalls[0].value
	if got == nil || !got.Equal(want) {
		t.Errorf("expected revived weekend slot %s, got %v", want, got)
	}
}
