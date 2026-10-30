package usecase_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"qurafy-services/internal/analytics/entity"
	"qurafy-services/internal/analytics/usecase"
	"qurafy-services/pkg/apperror"
	"qurafy-services/pkg/entitlement"
	"qurafy-services/pkg/timeutil"
)

func statsDate(year, month, day int) string {
	return time.Date(year, time.Month(month), day, 0, 0, 0, 0, time.UTC).Format(timeutil.DateFormat)
}

// yearlyOf menegaskan overview bertipe yearly dan mengembalikannya.
func yearlyOf(t *testing.T, data entity.AnalyticsData) *entity.YearlyOverview {
	t.Helper()
	if data.Overview.Type != entity.OverviewYearly {
		t.Fatalf("overview type = %q, want %q", data.Overview.Type, entity.OverviewYearly)
	}
	if data.Overview.Yearly == nil {
		t.Fatal("overview.yearly is nil for period=year")
	}
	return data.Overview.Yearly
}

func TestGetAnalytics_YearPeriod_FreeTierRejected(t *testing.T) {
	svc := usecase.New(&mockAnalyticsRepo{}, newMockRedis())
	_, err := svc.GetAnalytics(context.Background(), "user-1", usecase.AnalyticsParams{Period: "year", Year: 2026})
	if !errors.Is(err, apperror.ErrAnalyticsProRequired) {
		t.Fatalf("expected ErrAnalyticsProRequired, got %v", err)
	}
}

func TestGetAnalytics_YearPeriod_PastYearFullyAvailable(t *testing.T) {
	const pastYear = 2020
	repo := &mockAnalyticsRepo{
		dailyStats: []entity.DailyStat{
			{Date: statsDate(pastYear, 1, 10), Duration: entity.NewDuration(1200), PagesRead: 10, SessionCount: 2},
			{Date: statsDate(pastYear, 6, 5), Duration: entity.NewDuration(600), PagesRead: 3, SessionCount: 1},
		},
	}
	svc := usecase.New(repo, newMockRedis()).WithTierProvider(mockTierProvider{tier: entitlement.TierPro})

	res, err := svc.GetAnalytics(context.Background(), "user-1", usecase.AnalyticsParams{Period: "year", Year: pastYear})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if res.Period != "year" {
		t.Errorf("period = %q, want year", res.Period)
	}
	if res.Range.Start != statsDate(pastYear, 1, 1) || res.Range.End != statsDate(pastYear, 12, 31) {
		t.Errorf("range = %s..%s, want full year", res.Range.Start, res.Range.End)
	}

	yearly := yearlyOf(t, res)
	if yearly.Year != pastYear {
		t.Fatalf("year = %d, want %d", yearly.Year, pastYear)
	}
	if len(yearly.Months) != 12 {
		t.Fatalf("expected 12 months, got %d", len(yearly.Months))
	}
	for i, m := range yearly.Months {
		if !m.IsAvailable {
			t.Fatalf("past-year month %d should be available", i+1)
		}
		if m.TotalDuration == nil || m.TotalPagesRead == nil {
			t.Fatalf("available month %d has nil metrics", i+1)
		}
	}
	if yearly.Totals.TotalDuration.Seconds != 1800 {
		t.Errorf("totals duration: expected 1800, got %d", yearly.Totals.TotalDuration.Seconds)
	}
	if yearly.Totals.TotalPagesRead != 13 {
		t.Errorf("totals pages: expected 13, got %d", yearly.Totals.TotalPagesRead)
	}
	if yearly.Totals.TotalSessionsCount != 3 {
		t.Errorf("totals sessions: expected 3, got %d", yearly.Totals.TotalSessionsCount)
	}
	if yearly.Totals.ActiveDays != 2 {
		t.Errorf("totals active days: expected 2, got %d", yearly.Totals.ActiveDays)
	}
	if *yearly.Months[0].TotalPagesRead != 10 {
		t.Errorf("Jan pages: expected 10, got %d", *yearly.Months[0].TotalPagesRead)
	}
	if *yearly.Months[5].TotalPagesRead != 3 {
		t.Errorf("Jun pages: expected 3, got %d", *yearly.Months[5].TotalPagesRead)
	}
	if *yearly.Months[1].TotalPagesRead != 0 {
		t.Errorf("Feb pages: expected 0, got %d", *yearly.Months[1].TotalPagesRead)
	}
}

func TestGetAnalytics_YearPeriod_CurrentYearFutureMonthsUnavailable(t *testing.T) {
	today := timeutil.Today()
	currentYear := today.Year()
	currentMonth := int(today.Month())

	svc := usecase.New(&mockAnalyticsRepo{}, newMockRedis()).WithTierProvider(mockTierProvider{tier: entitlement.TierPro})

	res, err := svc.GetAnalytics(context.Background(), "user-1", usecase.AnalyticsParams{Period: "year", Year: currentYear})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	yearly := yearlyOf(t, res)
	for month := 1; month <= 12; month++ {
		m := yearly.Months[month-1]
		available := month <= currentMonth
		if m.IsAvailable != available {
			t.Fatalf("month %d: isAvailable=%v, want %v", month, m.IsAvailable, available)
		}
		if !available && (m.TotalDuration != nil || m.TotalPagesRead != nil) {
			t.Fatalf("future month %d must have nil metrics", month)
		}
		if available && (m.TotalDuration == nil || m.TotalPagesRead == nil) {
			t.Fatalf("available month %d must have metrics (even if zero)", month)
		}
	}
}

func TestGetAnalytics_YearPeriod_DefaultYearIsCurrent(t *testing.T) {
	svc := usecase.New(&mockAnalyticsRepo{}, newMockRedis()).WithTierProvider(mockTierProvider{tier: entitlement.TierPro})

	res, err := svc.GetAnalytics(context.Background(), "user-1", usecase.AnalyticsParams{Period: "year"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	yearly := yearlyOf(t, res)
	if yearly.Year != timeutil.Today().Year() {
		t.Fatalf("expected default year %d, got %d", timeutil.Today().Year(), yearly.Year)
	}
}

// TestGetAnalytics_YearPeriod_RejectsFutureYear mengunci bahwa tahun masa depan
// ditolak, sama seperti endpoint yearly lama.
func TestGetAnalytics_YearPeriod_RejectsFutureYear(t *testing.T) {
	svc := usecase.New(&mockAnalyticsRepo{}, newMockRedis()).WithTierProvider(mockTierProvider{tier: entitlement.TierPro})

	_, err := svc.GetAnalytics(context.Background(), "user-1", usecase.AnalyticsParams{Period: "year", Year: 9999})
	if err == nil || apperror.As(err).Code != apperror.ErrInvalidRequest.Code {
		t.Fatalf("expected INVALID_REQUEST for future year, got %v", err)
	}
}

// TestGetAnalytics_YearPeriod_SkipsComparisonAndSessions memastikan tab tahun
// tidak membayar query yang tidak dipakai: comparison, recentSessions, dan
// completedPlans tidak dikirim (dan tidak di-query).
func TestGetAnalytics_YearPeriod_SkipsComparisonAndSessions(t *testing.T) {
	repo := &mockAnalyticsRepo{}
	svc := usecase.New(repo, newMockRedis()).WithTierProvider(mockTierProvider{tier: entitlement.TierPro})

	res, err := svc.GetAnalytics(context.Background(), "user-1", usecase.AnalyticsParams{Period: "year"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if res.Comparison != nil {
		t.Error("period=year must not carry comparison")
	}
	if res.RecentSessions != nil {
		t.Error("period=year must not carry recentSessions")
	}
	if res.CompletedPlans != nil {
		t.Error("period=year must not carry completedPlans")
	}
}
