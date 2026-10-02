package usecase_test

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"

	"qurafy-services/internal/recap/entity"
	"qurafy-services/internal/recap/usecase"
	"qurafy-services/pkg/apperror"
	"qurafy-services/pkg/entitlement"
	"qurafy-services/pkg/timeutil"
)

type mockTierProvider struct {
	tier entitlement.Tier
}

func (m mockTierProvider) Tier(context.Context, string) (entitlement.Tier, error) {
	return m.tier, nil
}

type mockStatsReader struct {
	stats []entity.DailyStat
	err   error
}

func (m *mockStatsReader) FindDailyStatsRange(context.Context, string, time.Time, time.Time) ([]entity.DailyStat, error) {
	if m.err != nil {
		return nil, m.err
	}
	return m.stats, nil
}

type mockPauseReader struct {
	ranges entity.PauseRanges
	err    error
}

func (m *mockPauseReader) FindPauseRanges(context.Context, string) (entity.PauseRanges, error) {
	if m.err != nil {
		return nil, m.err
	}
	return m.ranges, nil
}

func parseDate(val string) time.Time {
	t, _ := timeutil.ParseDate(val)
	return t
}

func TestGetWeeklyRecap_FreeTierRejected(t *testing.T) {
	svc := usecase.New(&mockStatsReader{})
	_, err := svc.GetWeeklyRecap(context.Background(), "user-1", "2026-09-28")
	if !errors.Is(err, apperror.ErrWeeklyRecapProRequired) {
		t.Fatalf("expected ErrWeeklyRecapProRequired, got %v", err)
	}
}

func TestGetWeeklyRecap_ValidationErrors(t *testing.T) {
	svc := usecase.New(&mockStatsReader{}).WithTierProvider(mockTierProvider{tier: entitlement.TierPro})

	t.Run("empty user id", func(t *testing.T) {
		_, err := svc.GetWeeklyRecap(context.Background(), "", "2026-09-28")
		if !errors.Is(err, apperror.ErrUnauthorized) {
			t.Fatalf("expected unauthorized, got %v", err)
		}
	})

	t.Run("invalid date format", func(t *testing.T) {
		_, err := svc.GetWeeklyRecap(context.Background(), "user-1", "not-a-date")
		if err == nil || apperror.As(err).Code != apperror.ErrInvalidRequest.Code {
			t.Fatalf("expected INVALID_REQUEST, got %v", err)
		}
	})

	t.Run("non-Monday rejected", func(t *testing.T) {
		// 2026-09-29 is a Tuesday.
		_, err := svc.GetWeeklyRecap(context.Background(), "user-1", "2026-09-29")
		if err == nil || apperror.As(err).Code != apperror.ErrInvalidRequest.Code {
			t.Fatalf("expected INVALID_REQUEST for Tuesday, got %v", err)
		}
	})

	t.Run("future weekStart rejected", func(t *testing.T) {
		_, err := svc.GetWeeklyRecap(context.Background(), "user-1", "2099-01-05")
		if err == nil || apperror.As(err).Code != apperror.ErrInvalidRequest.Code {
			t.Fatalf("expected INVALID_REQUEST for future date, got %v", err)
		}
	})
}

func TestGetWeeklyRecap_EmptyWeek(t *testing.T) {
	svc := usecase.New(&mockStatsReader{stats: nil}).WithTierProvider(mockTierProvider{tier: entitlement.TierPro})

	res, err := svc.GetWeeklyRecap(context.Background(), "user-1", "2020-01-06")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !res.IsEmpty {
		t.Errorf("expected IsEmpty=true, got false")
	}
	if res.ActiveDays != 0 || res.TotalPagesRead != 0 || res.TotalDurationMinutes != 0 {
		t.Errorf("expected zero metrics, got %+v", res)
	}
	if len(res.DailyBreakdown) != 7 {
		t.Fatalf("expected exactly 7 breakdown items, got %d", len(res.DailyBreakdown))
	}
	// All past days without reading are marked missed.
	if res.MissedDays != 7 {
		t.Errorf("expected 7 missed days, got %d", res.MissedDays)
	}
	for _, day := range res.DailyBreakdown {
		if day.Status != "missed" {
			t.Errorf("expected status 'missed', got %q for date %s", day.Status, day.Date)
		}
	}
}

func TestGetWeeklyRecap_MixedWeekWithPauseAndReading(t *testing.T) {
	// Past week: Monday 2020-01-06 to Sunday 2020-01-12.
	// Mon: read 5 pages, 600s, target met
	// Tue: paused
	// Wed: paused
	// Thu: missed (no read, not paused)
	// Fri: read 10 pages, 1200s, target met
	// Sat: read 2 pages, 180s, target NOT met
	// Sun: missed
	stats := []entity.DailyStat{
		{Date: parseDate("2020-01-06"), DurationSeconds: 600, PagesRead: 5, IsTargetMet: true},
		{Date: parseDate("2020-01-10"), DurationSeconds: 1200, PagesRead: 10, IsTargetMet: true},
		{Date: parseDate("2020-01-11"), DurationSeconds: 180, PagesRead: 2, IsTargetMet: false},
	}
	pauseRanges := entity.PauseRanges{
		{
			StartDate: parseDate("2020-01-07"),
			EndDate:   parseDate("2020-01-08"),
		},
	}

	svc := usecase.New(&mockStatsReader{stats: stats}).
		WithTierProvider(mockTierProvider{tier: entitlement.TierPro}).
		WithPauseRangeReader(&mockPauseReader{ranges: pauseRanges})

	res, err := svc.GetWeeklyRecap(context.Background(), "user-1", "2020-01-06")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if res.IsEmpty {
		t.Errorf("expected IsEmpty=false")
	}
	if res.ActiveDays != 3 {
		t.Errorf("expected 3 active days, got %d", res.ActiveDays)
	}
	if res.TargetMetDays != 2 {
		t.Errorf("expected 2 target-met days, got %d", res.TargetMetDays)
	}
	if res.PausedDays != 2 {
		t.Errorf("expected 2 paused days, got %d", res.PausedDays)
	}
	// Missed: Thu, Sun = 2 days.
	if res.MissedDays != 2 {
		t.Errorf("expected 2 missed days, got %d", res.MissedDays)
	}
	if res.TotalPagesRead != 17 {
		t.Errorf("expected 17 total pages, got %d", res.TotalPagesRead)
	}
	// Total seconds: 600 + 1200 + 180 = 1980s => 33 minutes.
	if res.TotalDurationMinutes != 33 {
		t.Errorf("expected 33 minutes, got %d", res.TotalDurationMinutes)
	}

	// Verify day-by-day status:
	expectedStatuses := []string{
		"completed", // Mon
		"paused",    // Tue
		"paused",    // Wed
		"missed",    // Thu
		"completed", // Fri
		"completed", // Sat
		"missed",    // Sun
	}
	for i, expected := range expectedStatuses {
		actual := res.DailyBreakdown[i].Status
		if actual != expected {
			t.Errorf("day %d (%s): expected status %q, got %q", i, res.DailyBreakdown[i].Date, expected, actual)
		}
	}
}

func TestGetWeeklyRecap_MR21NoPrivateFieldsInJSON(t *testing.T) {
	svc := usecase.New(&mockStatsReader{}).WithTierProvider(mockTierProvider{tier: entitlement.TierPro})
	res, err := svc.GetWeeklyRecap(context.Background(), "user-1", "2020-01-06")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	marshaled, err := json.Marshal(res)
	if err != nil {
		t.Fatalf("marshal error: %v", err)
	}
	jsonStr := string(marshaled)

	// Disallowed private data per MR-21 and BR-RECAP:
	disallowed := []string{
		"reflection",
		"note",
		"pauseReason",
		"reasonCode",
		"timeDistribution",
		"subuh",
		"maghrib",
	}
	for _, term := range disallowed {
		if containsSubstring(jsonStr, term) {
			t.Errorf("MR-21 violation: JSON payload leaked private field %q: %s", term, jsonStr)
		}
	}
}

func containsSubstring(s, sub string) bool {
	for i := 0; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			return true
		}
	}
	return false
}
