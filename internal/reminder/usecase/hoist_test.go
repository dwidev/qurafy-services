package usecase

import (
	"context"
	"testing"
	"time"

	"qurafy-services/internal/reminder/entity"
	"qurafy-services/pkg/entitlement"
)

// TestProcessDue_ReadsPerReaderStateOncePerUser guards the Prioritas 3 hoist:
// a reader with several due kinds (daily + weekend + behind) must have tier,
// plan and reading resolved once for the group, never once per kind. Before the
// hoist a three-kind reader cost up to four tier reads (one limits + three
// per-kind), three plan reads and three reading reads.
func TestProcessDue_ReadsPerReaderStateOncePerUser(t *testing.T) {
	loc := jakartaLocation(t)
	now := time.Date(2026, 10, 1, 20, 5, 0, 0, loc) // Thursday 20:05, past send hour
	slot := now.Add(-5 * time.Minute)

	// Three due kinds for the same reader in one group.
	reminders := &fakeReminderRepo{due: []entity.ScheduledReminder{
		dueRow("user-a", slot),     // daily
		weekendRow("user-a", slot), // weekend (Pro)
		behindRow("user-a", slot),  // behind (Pro)
	}}

	devices := &fakeDeviceRepo{byUser: map[string][]entity.UserDevice{
		"user-a": {{UserID: "user-a", Token: "tok-a"}},
	}}
	logs := &fakeLogRepo{}

	plans := &fakePlanReader{state: PlanState{PlanID: "plan-1"}, ok: true}
	readings := &fakeReadingReader{hasSchedule: true, hasRead: false}
	tiers := &countingTierProvider{tier: entitlement.TierPro}

	service := New(reminders, devices, logs, nil, plans, readings).
		WithClock(func() time.Time { return now }).
		WithTierProvider(tiers)

	if _, _, err := service.ProcessDue(context.Background(), now, 100, 2*time.Hour); err != nil {
		t.Fatalf("process due: %v", err)
	}

	if plans.calls != 1 {
		t.Errorf("expected ActivePlanState read once, got %d", plans.calls)
	}

	if readings.calls != 1 {
		t.Errorf("expected DayReading read once (lazily), got %d", readings.calls)
	}

	if tiers.tierCalls != 1 {
		t.Errorf("expected Tier read once, got %d", tiers.tierCalls)
	}
}

// TestProcessDue_ReadingIsResolvedLazily proves the lazy half of the hoist: a
// group that never reaches the reading step (a paused plan) must not read the
// day's reading at all, even though the reader has due kinds.
func TestProcessDue_ReadingIsResolvedLazily(t *testing.T) {
	loc := jakartaLocation(t)
	now := time.Date(2026, 10, 1, 20, 5, 0, 0, loc)
	slot := now.Add(-5 * time.Minute)

	reminders := &fakeReminderRepo{due: []entity.ScheduledReminder{
		dueRow("user-a", slot),
	}}

	devices := &fakeDeviceRepo{byUser: map[string][]entity.UserDevice{
		"user-a": {{UserID: "user-a", Token: "tok-a"}},
	}}
	logs := &fakeLogRepo{}

	// A paused plan silences everything before the reading step.
	pausedUntil := time.Date(2026, 10, 3, 0, 0, 0, 0, time.UTC)
	plans := &fakePlanReader{state: PlanState{PlanID: "plan-1", IsPaused: true, PausedUntil: &pausedUntil}, ok: true}
	readings := &fakeReadingReader{hasSchedule: true, hasRead: false}

	service := New(reminders, devices, logs, nil, plans, readings).
		WithClock(func() time.Time { return now }).
		WithTierProvider(testTierProvider{tier: entitlement.TierPro})

	if _, _, err := service.ProcessDue(context.Background(), now, 100, 2*time.Hour); err != nil {
		t.Fatalf("process due: %v", err)
	}

	if readings.calls != 0 {
		t.Errorf("expected no DayReading read for a paused plan, got %d", readings.calls)
	}
}
