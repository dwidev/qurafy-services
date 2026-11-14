package usecase

import (
	"context"
	"testing"
	"time"

	"qurafy-services/internal/reminder/entity"
	"qurafy-services/pkg/quiethours"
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

// BR-PAUSE-11 fixes the comeback message to entity.ResumeSendHour, not to the
// local midnight a pause ends on. The row comes due at 00:00 and must be held.
func TestResumeWaitsForResumeSendHour(t *testing.T) {
	loc := jakartaLocation(t)
	pausedUntil := time.Date(2026, 10, 22, 0, 0, 0, 0, loc) // ends at 23 Oct 00:00

	run := func(now time.Time) ([]Dispatch, *fakeReminderRepo) {
		row := dueRow("u", now.Add(-5*time.Minute))
		row.Shared.SendHour = 18
		row.Shared.QuietHours = quiethours.QuietHours{
			Enabled: true, StartMinutes: 22 * 60, EndMinutes: 4*60 + 30,
		}

		repo := &fakeReminderRepo{due: []entity.ScheduledReminder{row}}
		svc := New(repo,
			&fakeDeviceRepo{byUser: map[string][]entity.UserDevice{"u": {{UserID: "u", Token: "t"}}}},
			&fakeLogRepo{}, nil,
			&fakePlanReader{ok: true, state: PlanState{PlanID: "p", IsPaused: true, PausedUntil: &pausedUntil}},
			&fakeReadingReader{}).WithClock(func() time.Time { return now })

		dispatches, _, err := svc.ProcessDue(context.Background(), now, 100, 2*time.Hour)
		if err != nil {
			t.Fatalf("ProcessDue() error = %v", err)
		}

		return dispatches, repo
	}

	// The whole night is held: a push about starting again must not wake anyone.
	for _, at := range []time.Time{
		time.Date(2026, 10, 23, 0, 5, 0, 0, loc),
		time.Date(2026, 10, 23, entity.ResumeSendHour-1, 0, 0, 0, loc),
		time.Date(2026, 10, 23, entity.ResumeSendHour-1, 59, 0, 0, loc),
	} {
		dispatches, repo := run(at)

		if len(dispatches) != 0 {
			t.Errorf("%s: sent before the resume hour", at.Format("15:04"))
		}

		if len(repo.nextSendAtCalls) == 0 || repo.nextSendAtCalls[0].value == nil {
			t.Fatalf("%s: row was not rescheduled", at.Format("15:04"))
		}

		want := time.Date(2026, 10, 23, entity.ResumeSendHour, 0, 0, 0, loc)
		if got := *repo.nextSendAtCalls[0].value; !got.Equal(want) {
			t.Errorf("%s: next send = %s, want %s", at.Format("15:04"), got.Format(time.RFC3339), want.Format(time.RFC3339))
		}
	}

	// From the resume hour onwards it goes out.
	for _, at := range []time.Time{
		time.Date(2026, 10, 23, entity.ResumeSendHour, 0, 0, 0, loc),
		time.Date(2026, 10, 23, entity.ResumeSendHour, 5, 0, 0, loc),
		time.Date(2026, 10, 23, 18, 0, 0, 0, loc),
	} {
		dispatches, _ := run(at)

		if len(dispatches) != 1 {
			t.Fatalf("%s: expected 1 dispatch, got %d", at.Format("15:04"), len(dispatches))
		}

		if dispatches[0].Kind != entity.ReminderKindResume {
			t.Errorf("%s: kind = %q, want resume", at.Format("15:04"), dispatches[0].Kind)
		}
	}
}

// The held row is not lost: it is due again once the hour passes.
func TestResumeHeldThenDelivered(t *testing.T) {
	loc := jakartaLocation(t)
	pausedUntil := time.Date(2026, 10, 22, 0, 0, 0, 0, loc)

	night := time.Date(2026, 10, 23, 1, 0, 0, 0, loc)
	row := dueRow("u", night)
	row.Shared.SendHour = 18

	repo := &fakeReminderRepo{due: []entity.ScheduledReminder{row}}
	plans := &fakePlanReader{
		ok:    true,
		state: PlanState{PlanID: "p", IsPaused: true, PausedUntil: &pausedUntil},
	}

	svc := New(repo,
		&fakeDeviceRepo{byUser: map[string][]entity.UserDevice{"u": {{UserID: "u", Token: "t"}}}},
		&fakeLogRepo{}, nil, plans, &fakeReadingReader{}).WithClock(func() time.Time { return night })

	if dispatches, _, err := svc.ProcessDue(context.Background(), night, 100, 2*time.Hour); err != nil || len(dispatches) != 0 {
		t.Fatalf("night pass: dispatches=%d err=%v, want 0", len(dispatches), err)
	}

	// The pause has run out by the time the resume hour arrives.
	pausedUntil = time.Date(2026, 10, 22, 0, 0, 0, 0, loc)
	morning := time.Date(2026, 10, 23, 5, 0, 0, 0, loc)
	row2 := dueRow("u", morning.Add(-5*time.Minute))
	row2.Shared.SendHour = 18
	repo.due = []entity.ScheduledReminder{row2}
	svc.WithClock(func() time.Time { return morning })

	dispatches, _, err := svc.ProcessDue(context.Background(), morning, 100, 2*time.Hour)
	if err != nil {
		t.Fatalf("morning pass error = %v", err)
	}

	if len(dispatches) != 1 || dispatches[0].Kind != entity.ReminderKindResume {
		t.Fatalf("morning pass: expected the resume, got %+v", dispatches)
	}
}

// A resume is sent once per pause. The key is pause_ended_on, which the log row
// must carry: without it the held row would produce a fresh comeback message on
// every following day of the window.
func TestResumeLogCarriesPauseDate(t *testing.T) {
	loc := jakartaLocation(t)
	pausedUntil := time.Date(2026, 10, 22, 0, 0, 0, 0, loc)

	now := time.Date(2026, 10, 24, 5, 0, 0, 0, loc)
	row := dueRow("u", now.Add(-5*time.Minute))

	logs := &fakeLogRepo{}
	svc := New(&fakeReminderRepo{due: []entity.ScheduledReminder{row}},
		&fakeDeviceRepo{byUser: map[string][]entity.UserDevice{"u": {{UserID: "u", Token: "t"}}}},
		logs, nil,
		&fakePlanReader{ok: true, state: PlanState{PlanID: "p", IsPaused: true, PausedUntil: &pausedUntil}},
		&fakeReadingReader{}).WithClock(func() time.Time { return now })

	if _, _, err := svc.ProcessDue(context.Background(), now, 100, 2*time.Hour); err != nil {
		t.Fatalf("ProcessDue() error = %v", err)
	}

	if len(logs.claimed) != 1 {
		t.Fatalf("claimed %d slots, want 1", len(logs.claimed))
	}

	claimed := logs.claimed[0]

	if claimed.Kind != entity.ReminderKindResume {
		t.Errorf("kind = %q, want resume", claimed.Kind)
	}

	if claimed.PauseEndedOn == nil {
		t.Fatal("resume log must carry pause_ended_on: it is the once-per-pause key")
	}

	if got, want := claimed.PauseEndedOn.Format("2006-01-02"), "2026-10-22"; got != want {
		t.Errorf("pause_ended_on = %s, want %s", got, want)
	}
}
