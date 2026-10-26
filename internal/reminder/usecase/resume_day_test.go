package usecase

import (
	"context"
	"testing"
	"time"

	"qurafy-services/internal/reminder/entity"
)

// A pause covers its end_date inclusively: the reader named the last day they
// are away. BR-PAUSE-11 promises one comeback message when the pause ends, so
// that message belongs to the first day back — the day after end_date — not to
// the reader's last day away.
//
// This is the whole point of the boundary. A pause running 1..5 has to stay
// silent through the 5th and speak on the 6th. Getting it a day early means the
// push lands while the reader is still away, and the day they actually come
// back is the one day with no message at all.
func TestProcessDue_ResumeWaitsForTheDayAfterThePauseEnds(t *testing.T) {
	loc := jakartaLocation(t)

	// A pause from the 1st to the 5th: the 5th is still a paused day.
	pauseEnded := time.Date(2026, 10, 5, 0, 0, 0, 0, loc)

	tests := []struct {
		name string
		day  int
		hour int
		want bool
		why  string
	}{
		{
			name: "last paused day at the resume hour stays silent",
			day:  5,
			hour: entity.ResumeSendHour,
			want: false,
			why:  "end_date is a paused day: the reader is still away",
		},
		{
			name: "last paused day in the evening stays silent",
			day:  5,
			hour: 20,
			want: false,
			why:  "nothing is sent on any part of a paused day",
		},
		{
			name: "first day back before the resume hour waits",
			day:  6,
			hour: entity.ResumeSendHour - 1,
			want: false,
			why:  "the message is held until ResumeSendHour so it reads as an invitation",
		},
		{
			name: "first day back at the resume hour sends",
			day:  6,
			hour: entity.ResumeSendHour,
			want: true,
			why:  "this is the day the reader is expected back",
		},
		{
			name: "first day back later in the day still sends",
			day:  6,
			hour: 20,
			want: true,
			why:  "a missed tick catches up inside the resume window",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			now := time.Date(2026, 10, tc.day, tc.hour, 0, 0, 0, loc)

			dispatches := resumeDispatches(t, now, now.Add(-5*time.Minute), pauseEnded, &fakeLogRepo{})

			got := len(dispatches) == 1 && dispatches[0].Kind == entity.ReminderKindResume

			if got != tc.want {
				t.Fatalf("resume sent = %v, want %v (%s); dispatches = %+v", got, tc.want, tc.why, dispatches)
			}
		})
	}
}

// The pause stays silent through end_date even when the plan is already running
// again. ResumeIfExpired resumes as soon as today is not before paused_until, so
// on end_date the plan is readable and IsPaused is false — but the reader is
// still on their last day away and must not be told to come back yet.
func TestProcessDue_ResumeWaitsForTheDayAfterEvenOnceThePlanResumed(t *testing.T) {
	loc := jakartaLocation(t)

	pauseEnded := time.Date(2026, 10, 5, 0, 0, 0, 0, loc)

	// The plan is running again, yet the pause still covers end_date.
	now := time.Date(2026, 10, 5, 20, 0, 0, 0, loc)
	row := dueRow("user-a", now.Add(-5*time.Minute))

	service := New(
		&fakeReminderRepo{due: []entity.ScheduledReminder{row}},
		&fakeDeviceRepo{byUser: map[string][]entity.UserDevice{
			"user-a": {{UserID: "user-a", Token: "tok-a"}},
		}},
		&fakeLogRepo{}, nil,
		&fakePlanReader{state: PlanState{PlanID: "plan-1", LastPauseEndedOn: &pauseEnded}, ok: true},
		&fakeReadingReader{hasSchedule: true},
	).WithClock(func() time.Time { return now })

	dispatches, _, err := service.ProcessDue(context.Background(), now, 100, 2*time.Hour)
	if err != nil {
		t.Fatalf("process due: %v", err)
	}

	for _, dispatch := range dispatches {
		if dispatch.Kind == entity.ReminderKindResume {
			t.Fatalf("resume sent on the last paused day; dispatches = %+v", dispatches)
		}
	}
}

// A pause is identified by its end_date, so waiting for the next day must not
// let the same pause speak twice: the message lands once, and the following day
// falls silent again.
func TestProcessDue_ResumeSpeaksOncePerPause(t *testing.T) {
	loc := jakartaLocation(t)

	pauseEnded := time.Date(2026, 10, 5, 0, 0, 0, 0, loc)

	logs := &claimedPauseLogs{seen: map[string]bool{}}

	var kinds []string

	for day := 5; day <= 8; day++ {
		now := time.Date(2026, 10, day, entity.ResumeSendHour, 0, 0, 0, loc)
		row := dueRow("user-a", now.Add(-5*time.Minute))

		service := New(
			&fakeReminderRepo{due: []entity.ScheduledReminder{row}},
			&fakeDeviceRepo{byUser: map[string][]entity.UserDevice{
				"user-a": {{UserID: "user-a", Token: "tok-a"}},
			}},
			logs, nil,
			&fakePlanReader{state: PlanState{PlanID: "plan-1", LastPauseEndedOn: &pauseEnded}, ok: true},
			&fakeReadingReader{hasSchedule: true},
		).WithClock(func() time.Time { return now })

		dispatches, _, err := service.ProcessDue(context.Background(), now, 100, 2*time.Hour)
		if err != nil {
			t.Fatalf("process due on day %d: %v", day, err)
		}

		kind := ""
		if len(dispatches) > 0 {
			kind = string(dispatches[0].Kind)
		}

		kinds = append(kinds, kind)
	}

	// Day 5 silent (still paused), day 6 the comeback, days 7 and 8 silent.
	want := []string{"", string(entity.ReminderKindResume), "", ""}

	for i, w := range want {
		if kinds[i] != w {
			t.Fatalf("day %d kind = %q, want %q; full run = %v", i+5, kinds[i], w, kinds)
		}
	}
}

// claimedPauseLogs models reminder_logs closely enough to prove the one-per-pause
// guarantee: the row is written whatever its status, and the lookup does not
// filter on status, exactly like HasResumeReminderLogForPause.
type claimedPauseLogs struct {
	seen map[string]bool
}

func (l *claimedPauseLogs) ClaimSlot(_ context.Context, log entity.ReminderLog) (entity.ReminderLog, bool, error) {
	key := log.LocalDate.Format("2006-01-02")

	if log.Kind == entity.ReminderKindResume && log.PauseEndedOn != nil {
		key = log.PauseEndedOn.Format("2006-01-02")
	}

	if l.seen[key] {
		return entity.ReminderLog{}, false, nil
	}

	l.seen[key] = true

	return log, true, nil
}

func (l *claimedPauseLogs) HasResumeLogForPause(_ context.Context, _ string, pauseEndedOn time.Time) (bool, error) {
	return l.seen[pauseEndedOn.Format("2006-01-02")], nil
}

func (l *claimedPauseLogs) CountSentOnDate(context.Context, string, time.Time) (int, error) {
	return 0, nil
}

func (l *claimedPauseLogs) MarkSent(context.Context, string, string, int, time.Time) error {
	return nil
}

func (l *claimedPauseLogs) MarkFailed(context.Context, string) error { return nil }

func (l *claimedPauseLogs) MarkTerminal(context.Context, string, entity.ReminderStatus, *entity.SkipReason) error {
	return nil
}

func (l *claimedPauseLogs) RecordOpen(context.Context, string, string, time.Time, entity.OpenSource, time.Duration) (bool, error) {
	return false, nil
}

func (l *claimedPauseLogs) ReclaimStalePending(context.Context, time.Time) (int, error) {
	return 0, nil
}
