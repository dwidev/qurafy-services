package usecase

import (
	"context"
	"strconv"
	"testing"
	"time"

	"qurafy-services/internal/notification/entity"
)

// TestReconcileAchievementsReadsOncePerBatch is the guard against the N+1 the
// refactor removed. With N candidates, the two per-reader reads (preferences +
// schedule) must each be resolved by a single batched call, never one call per
// candidate. The single-reader Find/Schedule paths are asserted to stay at zero,
// so the guard fails the moment someone re-introduces a per-reader read in the
// loop.
func TestReconcileAchievementsReadsOncePerBatch(t *testing.T) {
	items := &fakeItemRepo{}
	verses := newFakeDailyVerseRepo()
	preferences := newFakePreferencesRepo()
	pool := poolOf(5)
	schedule := &fakeSchedule{schedule: defaultScheduleFor()}
	activePlan := &fakeActivePlan{plans: map[string]entity.ActivePlanProgress{}}

	service := newTestService(
		items,
		verses,
		preferences,
		pool,
		&fakeDevices{tokens: map[string][]string{}},
		&fakeProgress{candidates: threeMilestoneCandidates()},
		schedule,
	).WithActivePlanReader(activePlan)

	ctx := context.Background()
	now := time.Date(2026, 9, 29, 12, 0, 0, 0, time.UTC)

	if _, err := service.ReconcileAchievements(ctx, now, 10); err != nil {
		t.Fatalf("reconcile: %v", err)
	}

	if got := preferences.findManyCalls; got != 1 {
		t.Errorf("expected preferences read once via FindMany, got %d calls", got)
	}

	if got := preferences.findCalls; got != 0 {
		t.Errorf("expected no per-reader Find calls, got %d", got)
	}

	if got := schedule.schedulesCalls; got != 1 {
		t.Errorf("expected schedule read once via Schedules, got %d calls", got)
	}

	if got := schedule.scheduleCalls; got != 0 {
		t.Errorf("expected no per-reader Schedule calls, got %d", got)
	}

	if got := activePlan.batchCalls; got != 1 {
		t.Errorf("expected active plans read once via ActivePlanLastPagesByUserIDs, got %d calls", got)
	}

	if got := activePlan.singleCalls; got != 0 {
		t.Errorf("expected no per-reader ActivePlanLastPageByUserID calls, got %d", got)
	}
}

// TestReconcileAchievementsBatchReadIsIndependentOfCandidateCount proves the read
// count stays flat as the candidate count grows: three readers and two hundred
// readers must each issue exactly one batched preferences read and one batched
// schedule read.
func TestReconcileAchievementsBatchReadIsIndependentOfCandidateCount(t *testing.T) {
	for _, count := range []int{1, 3, 200} {
		t.Run(strconv.Itoa(count), func(t *testing.T) {
			preferences := newFakePreferencesRepo()
			schedule := &fakeSchedule{schedule: defaultScheduleFor()}
			activePlan := &fakeActivePlan{plans: map[string]entity.ActivePlanProgress{}}

			service := newTestService(
				&fakeItemRepo{},
				newFakeDailyVerseRepo(),
				preferences,
				poolOf(5),
				&fakeDevices{tokens: map[string][]string{}},
				&fakeProgress{candidates: milestoneCandidatesOf(count)},
				schedule,
			).WithActivePlanReader(activePlan)

			ctx := context.Background()
			now := time.Date(2026, 9, 29, 12, 0, 0, 0, time.UTC)

			if _, err := service.ReconcileAchievements(ctx, now, count); err != nil {
				t.Fatalf("reconcile: %v", err)
			}

			if preferences.findManyCalls != 1 {
				t.Errorf("expected one FindMany for %d candidates, got %d", count, preferences.findManyCalls)
			}

			if preferences.findCalls != 0 {
				t.Errorf("expected zero Find for %d candidates, got %d", count, preferences.findCalls)
			}

			if schedule.schedulesCalls != 1 {
				t.Errorf("expected one Schedules for %d candidates, got %d", count, schedule.schedulesCalls)
			}

			if schedule.scheduleCalls != 0 {
				t.Errorf("expected zero Schedule for %d candidates, got %d", count, schedule.scheduleCalls)
			}

			if activePlan.batchCalls != 1 {
				t.Errorf("expected one batch read for %d candidates, got %d", count, activePlan.batchCalls)
			}

			if activePlan.singleCalls != 0 {
				t.Errorf("expected zero single read for %d candidates, got %d", count, activePlan.singleCalls)
			}
		})
	}
}

// TestReconcileAchievementsBatchStillHonoursTheSwitch proves the batched read
// preserved the per-reader switch semantics: a reader with the switch off earns
// nothing, while their neighbours do.
func TestReconcileAchievementsBatchStillHonoursTheSwitch(t *testing.T) {
	items := &fakeItemRepo{}
	preferences := newFakePreferencesRepo()
	preferences.byUser["user-off"] = entity.Preferences{
		UserID:            "user-off",
		PencapaianEnabled: false,
	}

	lastActive := time.Date(2026, 9, 29, 0, 0, 0, 0, time.UTC)

	service := newTestService(
		items,
		newFakeDailyVerseRepo(),
		preferences,
		poolOf(5),
		&fakeDevices{tokens: map[string][]string{}},
		&fakeProgress{candidates: []entity.Progress{
			{UserID: "user-on", CurrentStreak: 7, LastActiveDate: &lastActive},
			{UserID: "user-off", CurrentStreak: 7, LastActiveDate: &lastActive},
		}},
		&fakeSchedule{schedule: defaultScheduleFor()},
	)

	ctx := context.Background()
	now := time.Date(2026, 9, 29, 12, 0, 0, 0, time.UTC)

	recorded, err := service.ReconcileAchievements(ctx, now, 10)
	if err != nil {
		t.Fatalf("reconcile: %v", err)
	}

	if recorded != 1 {
		t.Errorf("expected one milestone recorded (the switch-off reader skipped), got %d", recorded)
	}

	for _, item := range items.all() {
		if item.UserID == "user-off" {
			t.Errorf("expected no milestone for the switch-off reader, got one")
		}
	}
}

// threeMilestoneCandidates returns three readers each on the edge of a streak
// milestone, so the batch path is exercised with more than one reader.
func threeMilestoneCandidates() []entity.Progress {
	lastActive := time.Date(2026, 9, 29, 0, 0, 0, 0, time.UTC)

	return []entity.Progress{
		{UserID: "user-1", CurrentStreak: 7, LastActiveDate: &lastActive},
		{UserID: "user-2", CurrentStreak: 7, LastActiveDate: &lastActive},
		{UserID: "user-3", CurrentStreak: 7, LastActiveDate: &lastActive},
	}
}

// milestoneCandidatesOf returns count readers each on the edge of a streak
// milestone.
func milestoneCandidatesOf(count int) []entity.Progress {
	lastActive := time.Date(2026, 9, 29, 0, 0, 0, 0, time.UTC)

	candidates := make([]entity.Progress, 0, count)

	for index := 0; index < count; index++ {
		candidates = append(candidates, entity.Progress{
			UserID:         "user-" + string(rune('a'+index%26)) + string(rune('a'+index/26)),
			CurrentStreak:  7,
			LastActiveDate: &lastActive,
		})
	}

	return candidates
}
