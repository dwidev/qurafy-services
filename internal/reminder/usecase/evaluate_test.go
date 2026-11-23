package usecase

import (
	"context"
	"testing"
	"time"

	"qurafy-services/internal/reminder/entity"
)

// TestProcessDue_PausedPlanIsSilent pins the choice that removed
// remindDuringPause: while a plan is paused, no reminder goes out at all.
func TestProcessDue_PausedPlanIsSilent(t *testing.T) {
	loc := jakartaLocation(t)
	now := time.Date(2026, 9, 30, 15, 5, 0, 0, loc)
	slot := now.Add(-5 * time.Minute)
	pausedUntil := time.Date(2026, 9, 30, 0, 0, 0, 0, loc)

	row := dueRow("user-a", slot)
	row.Shared.SendHour = 15

	reminders := &fakeReminderRepo{due: []entity.ScheduledReminder{row}}
	devices := &fakeDeviceRepo{byUser: map[string][]entity.UserDevice{
		"user-a": {{UserID: "user-a", Token: "tok-a"}},
	}}
	logs := &fakeLogRepo{}

	service := New(
		reminders, devices, logs, nil,
		&fakePlanReader{state: PlanState{PlanID: "plan-1", IsPaused: true, PausedUntil: &pausedUntil}, ok: true},
		&fakeReadingReader{},
	).WithClock(func() time.Time { return now })

	dispatches, _, err := service.ProcessDue(context.Background(), now, 100, 2*time.Hour)
	if err != nil {
		t.Fatalf("process due: %v", err)
	}

	if len(dispatches) != 0 {
		t.Fatalf("expected a paused plan to send nothing, got %d dispatches", len(dispatches))
	}

	if len(logs.claimed) != 0 {
		t.Errorf("expected no slot claimed during a pause, got %d", len(logs.claimed))
	}

	if len(reminders.nextSendAtCalls) != 1 {
		t.Fatalf("expected the row to be rescheduled, got %d writes", len(reminders.nextSendAtCalls))
	}

	// The next slot is the comeback slot, not the daily hour: otherwise the row
	// would not fall due until 20:00 and the resume would ride along with the
	// daily reminder.
	want := time.Date(2026, 10, 1, entity.ResumeSendHour, 0, 0, 0, loc)
	if got := reminders.nextSendAtCalls[0].value; got == nil || !got.Equal(want) {
		t.Errorf("next send = %v, want %s", got, want.Format(time.RFC3339))
	}
}

// TestProcessDue_ResumeFiresWhenThePauseEnds is the other half of BR-PAUSE-11:
// the comeback message still replaces the daily reminder once the pause is over.
// end_date itself is the reader's last day away, so the message waits for the
// next day: here the pause ends 30 Sep and the message lands on 1 Oct.
func TestProcessDue_ResumeFiresWhenThePauseEnds(t *testing.T) {
	loc := jakartaLocation(t)
	now := time.Date(2026, 10, 1, 20, 5, 0, 0, loc)
	slot := now.Add(-5 * time.Minute)
	pauseEnded := time.Date(2026, 9, 30, 0, 0, 0, 0, time.UTC)

	dispatches := resumeDispatches(t, now, slot, pauseEnded, &fakeLogRepo{})

	if len(dispatches) != 1 || dispatches[0].Kind != entity.ReminderKindResume {
		t.Fatalf("expected one resume dispatch, got %+v", dispatches)
	}
}

// TestProcessDue_ResumeIgnoresTheDailyCeiling keeps the comeback message from
// being swallowed by the package ceiling when a reminder already went out that
// day: the resume is a state-change message, not a quota reminder.
func TestProcessDue_ResumeIgnoresTheDailyCeiling(t *testing.T) {
	loc := jakartaLocation(t)
	now := time.Date(2026, 10, 1, 20, 5, 0, 0, loc)
	slot := now.Add(-5 * time.Minute)
	pauseEnded := time.Date(2026, 9, 30, 0, 0, 0, 0, time.UTC)

	logs := &fakeLogRepo{sentOnDate: func(string) (int, error) { return 1, nil }}

	dispatches := resumeDispatches(t, now, slot, pauseEnded, logs)

	if len(dispatches) != 1 || dispatches[0].Kind != entity.ReminderKindResume {
		t.Fatalf("expected the resume to survive the ceiling, got %+v", dispatches)
	}
}

func resumeDispatches(t *testing.T, now time.Time, slot time.Time, pauseEnded time.Time, logs *fakeLogRepo) []Dispatch {
	t.Helper()

	reminders := &fakeReminderRepo{due: []entity.ScheduledReminder{dueRow("user-a", slot)}}
	devices := &fakeDeviceRepo{byUser: map[string][]entity.UserDevice{
		"user-a": {{UserID: "user-a", Token: "tok-a"}},
	}}

	service := New(
		reminders, devices, logs, nil,
		&fakePlanReader{state: PlanState{PlanID: "plan-1", LastPauseEndedOn: &pauseEnded}, ok: true},
		&fakeReadingReader{},
	).WithClock(func() time.Time { return now })

	dispatches, _, err := service.ProcessDue(context.Background(), now, 100, 2*time.Hour)
	if err != nil {
		t.Fatalf("process due: %v", err)
	}

	return dispatches
}
