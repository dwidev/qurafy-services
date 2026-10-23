package usecase

import (
	"context"
	"testing"
	"time"

	"qurafy-services/internal/reminder/entity"
	"qurafy-services/pkg/entitlement"
)

// dormantRow builds one dormant reminder (no send time) for a reader.
func dormantRow(userID string) entity.ScheduledReminder {
	row := dueRow(userID, time.Time{})
	row.Reminder.NextSendAt = nil

	return row
}

// TestReconcileDormant_ReadsOncePerBatch guards the Prioritas 4 hoist: a pass
// over N dormant readers must resolve tier and plan once for the whole batch,
// not once per reader. Before the change each row cost one tier read and one
// plan read.
func TestReconcileDormant_ReadsOncePerBatch(t *testing.T) {
	loc := jakartaLocation(t)
	now := time.Date(2026, 10, 1, 15, 0, 0, 0, loc)

	reminders := &fakeReminderRepo{dormant: []entity.ScheduledReminder{
		dormantRow("user-a"),
		dormantRow("user-b"),
		dormantRow("user-c"),
	}}

	devices := &fakeDeviceRepo{}
	logs := &fakeLogRepo{}

	plans := &fakePlanReader{state: PlanState{PlanID: "plan-1"}, ok: true}
	tiers := &countingTierProvider{tier: entitlement.TierPro}

	service := New(reminders, devices, logs, nil, plans, &fakeReadingReader{}).
		WithClock(func() time.Time { return now }).
		WithTierProvider(tiers)

	if _, err := service.ReconcileDormant(context.Background(), now, 100); err != nil {
		t.Fatalf("reconcile dormant: %v", err)
	}

	if plans.calls != 1 {
		t.Errorf("expected HasActivePlans read once, got %d", plans.calls)
	}

	if tiers.tiersCalls != 1 {
		t.Errorf("expected Tiers read once, got %d", tiers.tiersCalls)
	}

	if tiers.tierCalls != 0 {
		t.Errorf("expected no per-reader Tier calls, got %d", tiers.tierCalls)
	}
}

// TestReconcileDormant_NoPlanKeepsRowDormant proves the batch path preserves the
// single-reader behaviour: a reader with no active plan has their row touched
// (cursor advanced) but not revived.
func TestReconcileDormant_NoPlanKeepsRowDormant(t *testing.T) {
	loc := jakartaLocation(t)
	now := time.Date(2026, 10, 1, 15, 0, 0, 0, loc)

	reminders := &fakeReminderRepo{dormant: []entity.ScheduledReminder{dormantRow("user-a")}}

	devices := &fakeDeviceRepo{}
	logs := &fakeLogRepo{}

	plans := &fakePlanReader{state: PlanState{}, ok: false}
	tiers := &countingTierProvider{tier: entitlement.TierFree}

	service := New(reminders, devices, logs, nil, plans, &fakeReadingReader{}).
		WithClock(func() time.Time { return now }).
		WithTierProvider(tiers)

	revived, err := service.ReconcileDormant(context.Background(), now, 100)
	if err != nil {
		t.Fatalf("reconcile dormant: %v", err)
	}

	if revived != 0 {
		t.Errorf("expected 0 revived, got %d", revived)
	}

	if len(reminders.nextSendAtCalls) != 0 {
		t.Errorf("expected no next-send-at write, got %d", len(reminders.nextSendAtCalls))
	}
}
