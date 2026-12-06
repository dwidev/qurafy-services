package usecase_test

import (
	"context"
	"testing"
	"time"

	"qurafy-services/internal/analytics/entity"
	"qurafy-services/internal/analytics/usecase"
	"qurafy-services/pkg/entitlement"
	"qurafy-services/pkg/timeutil"
)

type staticPauseRanges struct {
	ranges entity.PauseRanges
	// active overrides the streak scope; nil means "same ranges", so older
	// tests keep describing one running pause.
	active entity.PauseRanges
}

func (s staticPauseRanges) FindPauseRanges(context.Context, string) (entity.PauseRanges, error) {
	return s.ranges, nil
}

func (s staticPauseRanges) FindActivePauseRanges(context.Context, string) (entity.PauseRanges, error) {
	if s.active != nil {
		return s.active, nil
	}

	return s.ranges, nil
}

func dateOnly(t time.Time) time.Time {
	return timeutil.DateOnly(t)
}

func TestPauseRanges_FreezesGapOnlyWhenFullyCovered(t *testing.T) {
	today := dateOnly(timeutil.Today())

	covered := entity.PauseRanges{
		{StartDate: today.AddDate(0, 0, -4), EndDate: today.AddDate(0, 0, -1)},
	}

	if !covered.FreezesGap(today.AddDate(0, 0, -5), today) {
		t.Error("expected a gap made only of paused days to be frozen")
	}

	partial := entity.PauseRanges{
		{StartDate: today.AddDate(0, 0, -3), EndDate: today.AddDate(0, 0, -1)},
	}

	if partial.FreezesGap(today.AddDate(0, 0, -5), today) {
		t.Error("expected a gap with an unpaused day to break the streak")
	}

	if covered.FreezesGap(today.AddDate(0, 0, -1), today) {
		t.Error("expected consecutive days not to count as a gap")
	}
}

// BR-PAUSE-7: the dashboard must not show a reset streak while a pause is running.
func TestGetAnalytics_KeepsStreakDuringPause(t *testing.T) {
	today := dateOnly(timeutil.Today())
	lastActive := timeutil.FormatDate(today.AddDate(0, 0, -4))

	repo := &mockAnalyticsRepo{
		summary: entity.Summary{
			CurrentStreak:  6,
			LongestStreak:  6,
			LastActiveDate: &lastActive,
		},
	}

	svc := usecase.New(repo, nil).WithTierProvider(mockTierProvider{tier: entitlement.TierPro}).WithPauseRangeReader(staticPauseRanges{
		ranges: entity.PauseRanges{
			{StartDate: today.AddDate(0, 0, -3), EndDate: today.AddDate(0, 0, -1)},
		},
	})

	data, err := svc.GetAnalytics(context.Background(), "user-1", usecase.AnalyticsParams{})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if data.Summary.CurrentStreak != 6 {
		t.Errorf("expected the streak to survive the pause, got %d", data.Summary.CurrentStreak)
	}
}

func TestGetAnalytics_ResetsStreakWhenGapWasNotPaused(t *testing.T) {
	today := dateOnly(timeutil.Today())
	lastActive := timeutil.FormatDate(today.AddDate(0, 0, -4))

	repo := &mockAnalyticsRepo{
		summary: entity.Summary{
			CurrentStreak:  6,
			LongestStreak:  6,
			LastActiveDate: &lastActive,
		},
	}

	svc := usecase.New(repo, nil).WithTierProvider(mockTierProvider{tier: entitlement.TierPro}).WithPauseRangeReader(staticPauseRanges{
		ranges: entity.PauseRanges{
			{StartDate: today.AddDate(0, 0, -10), EndDate: today.AddDate(0, 0, -9)},
		},
	})

	data, err := svc.GetAnalytics(context.Background(), "user-1", usecase.AnalyticsParams{})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if data.Summary.CurrentStreak != 0 {
		t.Errorf("expected a lapsed streak to reset, got %d", data.Summary.CurrentStreak)
	}
}

// BR-PAUSE-7 scope: only the running plan freezes the streak. A pause recorded
// on a plan that was cancelled and restarted must not keep the next journey's
// streak alive — otherwise a reader who starts over still sees the old streak.
func TestGetAnalytics_IgnoresPauseFromFinishedPlan(t *testing.T) {
	today := dateOnly(timeutil.Today())
	lastActive := timeutil.FormatDate(today.AddDate(0, 0, -4))
	oldPlanPause := entity.PauseRanges{
		{StartDate: today.AddDate(0, 0, -4), EndDate: today.AddDate(0, 0, -1)},
	}

	repo := &mockAnalyticsRepo{
		summary: entity.Summary{
			CurrentStreak:  6,
			LongestStreak:  6,
			LastActiveDate: &lastActive,
		},
	}

	svc := usecase.New(repo, nil).WithTierProvider(mockTierProvider{tier: entitlement.TierPro}).WithPauseRangeReader(staticPauseRanges{
		ranges: oldPlanPause,
		active: entity.PauseRanges{},
	})

	data, err := svc.GetAnalytics(context.Background(), "user-1", usecase.AnalyticsParams{})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if data.Summary.CurrentStreak != 0 {
		t.Errorf("expected a finished plan's pause not to freeze the streak, got %d", data.Summary.CurrentStreak)
	}
}

// Paused days must read as paused on the calendar, never as missed.
func TestGetAnalytics_MarksPausedCalendarDays(t *testing.T) {
	today := dateOnly(timeutil.Today())
	pausedDay := today.AddDate(0, 0, -1)
	targetMonth := int(pausedDay.Month())

	repo := &mockAnalyticsRepo{}

	svc := usecase.New(repo, nil).WithTierProvider(mockTierProvider{tier: entitlement.TierPro}).WithPauseRangeReader(staticPauseRanges{
		ranges: entity.PauseRanges{{StartDate: pausedDay, EndDate: pausedDay}},
	})

	data, err := svc.GetAnalytics(context.Background(), "user-1", usecase.AnalyticsParams{
		Period: "month",
		Month:  targetMonth,
		Year:   today.Year(),
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	statusByDate := make(map[string]string, len(data.Overview.Monthly.Calendar))
	for _, day := range data.Overview.Monthly.Calendar {
		statusByDate[day.Date] = day.Status
	}

	key := timeutil.FormatDate(pausedDay)
	if statusByDate[key] != "paused" {
		t.Errorf("expected %s to be paused, got %q", key, statusByDate[key])
	}
}
