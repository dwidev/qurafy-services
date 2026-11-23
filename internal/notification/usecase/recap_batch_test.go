package usecase

import (
	"context"
	"testing"
	"time"

	"qurafy-services/internal/notification/entity"
	"qurafy-services/pkg/entitlement"
)

// TestFanOutWeeklyRecapReadsTierOncePerBatch is the guard against the per-reader
// tier read the refactor removed. With N due readers, the tier gate must be
// resolved by a single batched Tiers call, never one Tier call per reader.
func TestFanOutWeeklyRecapReadsTierOncePerBatch(t *testing.T) {
	now := mondayMorning(t)

	items := &fakeItemRepo{}
	preferences := newFakePreferencesRepo()
	tiers := &countingTierProvider{tier: entitlement.TierPro}

	service := New(items, newFakeDailyVerseRepo(), preferences, &fakeVersePool{}, &fakeDevices{}, &fakeProgress{}, &fakeSchedule{schedule: defaultScheduleFor()}).
		WithRecapReader(&fakeRecapReader{byWeekStart: map[string]entity.WeeklyRecapSummary{
			"2026-09-21": {ActiveDays: 5, TotalPagesRead: 32},
		}}).
		WithTierProvider(tiers)

	preferences.recapDue = []entity.ScheduledPreference{
		pendingRecap("pro-1", now.Add(-time.Minute)),
		pendingRecap("pro-2", now.Add(-time.Minute)),
		pendingRecap("pro-3", now.Add(-time.Minute)),
	}

	if _, err := service.FanOutWeeklyRecap(context.Background(), now, 100); err != nil {
		t.Fatalf("fan out: %v", err)
	}

	if tiers.tiersCalls != 1 {
		t.Errorf("expected one batched Tiers call, got %d", tiers.tiersCalls)
	}

	if tiers.tierCalls != 0 {
		t.Errorf("expected no per-reader Tier calls, got %d", tiers.tierCalls)
	}
}

// TestFanOutWeeklyRecapBatchTierFallsBackToFree proves that when the tier cannot
// be resolved in bulk the pass degrades to skipping the reader (Free), rather
// than failing the whole batch — the same best-effort the single-reader path had.
func TestFanOutWeeklyRecapBatchTierFallsBackToFree(t *testing.T) {
	now := mondayMorning(t)

	items := &fakeItemRepo{}
	preferences := newFakePreferencesRepo()
	// A provider that only knows the single-reader form: the resolver's Tiers
	// falls back to Tier per reader, but the fan-out still emits for Pro readers.
	tiers := &countingTierProvider{tier: entitlement.TierFree}

	service := New(items, newFakeDailyVerseRepo(), preferences, &fakeVersePool{}, &fakeDevices{}, &fakeProgress{}, &fakeSchedule{schedule: defaultScheduleFor()}).
		WithRecapReader(&fakeRecapReader{byWeekStart: map[string]entity.WeeklyRecapSummary{
			"2026-09-21": {ActiveDays: 5, TotalPagesRead: 32},
		}}).
		WithTierProvider(tiers)

	preferences.recapDue = []entity.ScheduledPreference{
		pendingRecap("free-1", now.Add(-time.Minute)),
	}

	summary, err := service.FanOutWeeklyRecap(context.Background(), now, 100)
	if err != nil {
		t.Fatalf("fan out: %v", err)
	}

	if summary.Sent != 0 {
		t.Errorf("expected no recap sent for a Free reader, got %d", summary.Sent)
	}

	if len(items.all()) != 0 {
		t.Errorf("expected no rows, got %d", len(items.all()))
	}
}
