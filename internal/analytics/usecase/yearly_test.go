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

func TestGetYearlyAnalytics_FreeTierRejected(t *testing.T) {
	svc := usecase.New(&mockAnalyticsRepo{}, newMockRedis())
	_, err := svc.GetYearlyAnalytics(context.Background(), "user-1", 2026)
	if !errors.Is(err, apperror.ErrAnalyticsProRequired) {
		t.Fatalf("expected ErrAnalyticsProRequired, got %v", err)
	}
}

func TestGetYearlyAnalytics_FutureYearRejected(t *testing.T) {
	svc := usecase.New(&mockAnalyticsRepo{}, newMockRedis()).WithTierProvider(mockTierProvider{tier: entitlement.TierPro})

	_, err := svc.GetYearlyAnalytics(context.Background(), "user-1", 9999)
	if err == nil || apperror.As(err).Code != apperror.ErrInvalidRequest.Code {
		t.Fatalf("expected INVALID_REQUEST for future year, got %v", err)
	}
}

func TestGetYearlyAnalytics_PastYearFullyAvailable(t *testing.T) {
	const pastYear = 2020
	repo := &mockAnalyticsRepo{
		dailyStats: []entity.DailyStat{
			{Date: statsDate(pastYear, 1, 10), Duration: entity.NewDuration(1200), PagesRead: 10, SessionCount: 2},
			{Date: statsDate(pastYear, 6, 5), Duration: entity.NewDuration(600), PagesRead: 3, SessionCount: 1},
		},
	}
	svc := usecase.New(repo, newMockRedis()).WithTierProvider(mockTierProvider{tier: entitlement.TierPro})

	res, err := svc.GetYearlyAnalytics(context.Background(), "user-1", pastYear)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(res.Months) != 12 {
		t.Fatalf("expected 12 months, got %d", len(res.Months))
	}
	for i, m := range res.Months {
		if !m.IsAvailable {
			t.Fatalf("past-year month %d should be available", i+1)
		}
		if m.TotalDuration == nil || m.TotalPagesRead == nil {
			t.Fatalf("available month %d has nil metrics", i+1)
		}
	}
	if res.Totals.TotalDuration.Seconds != 1800 {
		t.Errorf("totals duration: expected 1800, got %d", res.Totals.TotalDuration.Seconds)
	}
	if res.Totals.TotalPagesRead != 13 {
		t.Errorf("totals pages: expected 13, got %d", res.Totals.TotalPagesRead)
	}
	if res.Totals.TotalSessionsCount != 3 {
		t.Errorf("totals sessions: expected 3, got %d", res.Totals.TotalSessionsCount)
	}
	if res.Totals.ActiveDays != 2 {
		t.Errorf("totals active days: expected 2, got %d", res.Totals.ActiveDays)
	}
	if *res.Months[0].TotalPagesRead != 10 {
		t.Errorf("Jan pages: expected 10, got %d", *res.Months[0].TotalPagesRead)
	}
	if *res.Months[5].TotalPagesRead != 3 {
		t.Errorf("Jun pages: expected 3, got %d", *res.Months[5].TotalPagesRead)
	}
	if *res.Months[1].TotalPagesRead != 0 {
		t.Errorf("Feb pages: expected 0, got %d", *res.Months[1].TotalPagesRead)
	}
}

func TestGetYearlyAnalytics_CurrentYearFutureMonthsUnavailable(t *testing.T) {
	today := timeutil.Today()
	currentYear := today.Year()
	currentMonth := int(today.Month())

	svc := usecase.New(&mockAnalyticsRepo{}, newMockRedis()).WithTierProvider(mockTierProvider{tier: entitlement.TierPro})

	res, err := svc.GetYearlyAnalytics(context.Background(), "user-1", currentYear)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	for month := 1; month <= 12; month++ {
		m := res.Months[month-1]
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

func TestGetYearlyAnalytics_DefaultYearIsCurrent(t *testing.T) {
	svc := usecase.New(&mockAnalyticsRepo{}, newMockRedis()).WithTierProvider(mockTierProvider{tier: entitlement.TierPro})

	res, err := svc.GetYearlyAnalytics(context.Background(), "user-1", 0)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if res.Year != timeutil.Today().Year() {
		t.Fatalf("expected default year %d, got %d", timeutil.Today().Year(), res.Year)
	}
}
