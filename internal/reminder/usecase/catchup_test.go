package usecase

import (
	"context"
	"testing"
	"time"

	"qurafy-services/internal/reminder/entity"
)

// staleRow builds a row whose stored send time is older than the catch-up
// window, which is what a process restart leaves behind.
func staleRow(now time.Time, behind time.Duration) entity.ScheduledReminder {
	staleAt := now.Add(-behind)

	return entity.ScheduledReminder{
		Reminder: entity.UserReminder{
			ID:         "r1",
			UserID:     "u1",
			Kind:       entity.ReminderKindDaily,
			IsActive:   true,
			NextSendAt: &staleAt,
		},
	}
}

func sendingDecision(kind entity.ReminderKind) Decision {
	return Decision{
		Kind:   kind,
		Send:   true,
		Log:    true,
		Status: entity.ReminderStatusPending,
	}
}

// A stale daily row is still turned into a miss: the catch-up window keeps the
// nudge from landing at whatever hour the process came back.
func TestApplyCatchUp_StaleDailyIsMissed(t *testing.T) {
	now := time.Date(2026, 10, 13, 9, 0, 0, 0, time.UTC)
	row := staleRow(now, 24*time.Hour)

	got := applyCatchUp(sendingDecision(entity.ReminderKindDaily), row, now, 2*time.Hour)

	if got.Send {
		t.Error("stale daily must not be sent")
	}

	if got.SkipReason == nil || *got.SkipReason != entity.SkipMissedWindow {
		t.Errorf("skip reason = %v, want %q", got.SkipReason, entity.SkipMissedWindow)
	}
}

// The regression: a resume carried by a stale daily row must still go out.
// Its relevance is bounded by entity.ResumeWindow, not by the row's timestamp.
func TestApplyCatchUp_StaleRowDoesNotKillResume(t *testing.T) {
	now := time.Date(2026, 10, 13, 9, 0, 0, 0, time.UTC)
	row := staleRow(now, 24*time.Hour) // daily row, due 24h ago
	pauseEnded := time.Date(2026, 10, 12, 0, 0, 0, 0, time.UTC)

	decision := sendingDecision(entity.ReminderKindResume)
	decision.PauseEndedOn = &pauseEnded

	got := applyCatchUp(decision, row, now, 2*time.Hour)

	if !got.Send {
		t.Fatalf("resume must survive a stale carrier row, got skip reason %v", got.SkipReason)
	}

	if got.SkipReason != nil {
		t.Errorf("skip reason = %v, want nil", *got.SkipReason)
	}
}

// A daily row that is still inside the window keeps its send.
func TestApplyCatchUp_WithinWindowSends(t *testing.T) {
	now := time.Date(2026, 10, 13, 9, 0, 0, 0, time.UTC)
	row := staleRow(now, 90*time.Minute)

	got := applyCatchUp(sendingDecision(entity.ReminderKindDaily), row, now, 2*time.Hour)

	if !got.Send {
		t.Error("daily inside the catch-up window must be sent")
	}
}

// A row with no send time is left untouched.
func TestApplyCatchUp_NoSendTime(t *testing.T) {
	now := time.Date(2026, 10, 13, 9, 0, 0, 0, time.UTC)

	row := entity.ScheduledReminder{
		Reminder: entity.UserReminder{ID: "r1", Kind: entity.ReminderKindDaily},
	}

	got := applyCatchUp(sendingDecision(entity.ReminderKindDaily), row, now, 2*time.Hour)

	if !got.Send {
		t.Error("a row without a send time must not be turned into a miss")
	}
}

// A decision that already refuses to send is returned as-is.
func TestApplyCatchUp_AlreadyNotSending(t *testing.T) {
	now := time.Date(2026, 10, 13, 9, 0, 0, 0, time.UTC)
	row := staleRow(now, 24*time.Hour)

	got := applyCatchUp(Decision{Kind: entity.ReminderKindDaily}, row, now, 2*time.Hour)

	if got.SkipReason != nil {
		t.Errorf("skip reason = %v, want nil", *got.SkipReason)
	}
}

// Reproduces the production log: a pause ended the day before a process restart,
// so the daily row that carries the resume is already past the catch-up window.
// The comeback message must still be dispatched.
func TestProcessDue_ResumeSurvivesStaleDailyRow(t *testing.T) {
	loc := jakartaLocation(t)
	now := time.Date(2026, 10, 13, 9, 0, 0, 0, loc)
	staleSlot := time.Date(2026, 10, 12, 14, 0, 0, 0, loc) // 19h ago
	pauseEnded := time.Date(2026, 10, 12, 0, 0, 0, 0, loc)

	row := dueRow("user-a", staleSlot)
	row.Shared.SendHour = 9

	reminders := &fakeReminderRepo{due: []entity.ScheduledReminder{row}}
	logs := &fakeLogRepo{}
	devices := &fakeDeviceRepo{byUser: map[string][]entity.UserDevice{
		"user-a": {{UserID: "user-a", Token: "tok-a"}},
	}}

	plans := &fakePlanReader{
		ok: true,
		state: PlanState{
			PlanID:           "plan-1",
			LastPauseEndedOn: &pauseEnded,
		},
	}

	service := New(reminders, devices, logs, nil, plans, &fakeReadingReader{}).
		WithClock(func() time.Time { return now })

	dispatches, _, err := service.ProcessDue(context.Background(), now, 100, 2*time.Hour)
	if err != nil {
		t.Fatalf("ProcessDue() error = %v", err)
	}

	if len(dispatches) != 1 {
		t.Fatalf("expected 1 dispatch, got %d", len(dispatches))
	}

	if dispatches[0].Kind != entity.ReminderKindResume {
		t.Errorf("kind = %q, want %q", dispatches[0].Kind, entity.ReminderKindResume)
	}
}
