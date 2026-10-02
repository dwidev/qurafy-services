package usecase_test

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"

	"fmt"
	"qurafy-services/internal/analytics/entity"
	"qurafy-services/internal/analytics/usecase"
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

type mockAnalyticsRepo struct {
	summary        entity.Summary
	dailyStats     []entity.DailyStat
	distSeconds    entity.TimeDistribution
	comparison     entity.Comparison
	recentSessions []entity.RecentSession
	completedPlans []entity.CompletedPlan
	err            error
}

func (m *mockAnalyticsRepo) FindSummary(ctx context.Context, userID string, today time.Time) (entity.Summary, error) {
	if m.err != nil {
		return entity.Summary{}, m.err
	}
	return m.summary, nil
}

func (m *mockAnalyticsRepo) FindDailyStatsRange(ctx context.Context, userID string, startDate, endDate time.Time) ([]entity.DailyStat, entity.TimeDistribution, error) {
	if m.err != nil {
		return nil, entity.TimeDistribution{}, m.err
	}
	return m.dailyStats, m.distSeconds, nil
}

func (m *mockAnalyticsRepo) GetComparison(
	ctx context.Context,
	userID string,
	thisWeekStart, thisWeekEnd,
	lastWeekStart, lastWeekEnd,
	thisMonthStart, thisMonthEnd,
	lastMonthStart, lastMonthEnd time.Time,
) (entity.Comparison, error) {
	if m.err != nil {
		return entity.Comparison{}, m.err
	}
	return m.comparison, nil
}

func (m *mockAnalyticsRepo) FindRecentSessions(ctx context.Context, userID string, limit int) ([]entity.RecentSession, error) {
	if m.err != nil {
		return nil, m.err
	}
	return m.recentSessions, nil
}

func (m *mockAnalyticsRepo) FindCompletedPlans(ctx context.Context, userID string) ([]entity.CompletedPlan, error) {
	if m.err != nil {
		return nil, m.err
	}
	return m.completedPlans, nil
}

func (m *mockAnalyticsRepo) RecordSessionRollup(ctx context.Context, userID string, activityDate time.Time, durationSeconds, pagesRead, versesRead int, windowKey string, pauseRanges entity.PauseRanges) error {
	return m.err
}

func (m *mockAnalyticsRepo) RecordTargetMet(ctx context.Context, userID string, activityDate time.Time) error {
	return m.err
}

func (m *mockAnalyticsRepo) RecordPlanCompleted(ctx context.Context, userID string, planID string, completedAt time.Time, totalReadingSeconds, totalDays int) error {
	return m.err
}

type mockRedisStore struct {
	data map[string]string
}

func newMockRedis() *mockRedisStore {
	return &mockRedisStore{data: make(map[string]string)}
}

func (r *mockRedisStore) Ping(ctx context.Context) error { return nil }
func (r *mockRedisStore) Get(ctx context.Context, key string) (string, bool, error) {
	v, ok := r.data[key]
	return v, ok, nil
}
func (r *mockRedisStore) Set(ctx context.Context, key string, val any, exp time.Duration) error {
	if s, ok := val.(string); ok {
		r.data[key] = s
	}
	return nil
}
func (r *mockRedisStore) Exists(ctx context.Context, key string) (bool, error) {
	_, ok := r.data[key]
	return ok, nil
}
func (r *mockRedisStore) Incr(ctx context.Context, key string, exp time.Duration) (int64, error) {
	return 1, nil
}
func (r *mockRedisStore) Del(ctx context.Context, keys ...string) error {
	for _, k := range keys {
		delete(r.data, k)
	}
	return nil
}
func (r *mockRedisStore) DelPattern(ctx context.Context, pattern string) error {
	return nil
}

func TestGetAnalytics_Unauthorized(t *testing.T) {
	svc := usecase.New(&mockAnalyticsRepo{}, newMockRedis()).WithTierProvider(mockTierProvider{tier: entitlement.TierPro})
	_, err := svc.GetAnalytics(context.Background(), "", usecase.AnalyticsParams{})
	if err == nil {
		t.Fatal("expected unauthorized error, got nil")
	}
	if !errors.Is(err, apperror.ErrUnauthorized) {
		t.Errorf("expected ErrUnauthorized, got %v", err)
	}
}

func TestGetAnalytics_FreeTierRejected(t *testing.T) {
	svc := usecase.New(&mockAnalyticsRepo{}, newMockRedis())
	_, err := svc.GetAnalytics(context.Background(), "user-1", usecase.AnalyticsParams{})
	if !errors.Is(err, apperror.ErrAnalyticsProRequired) {
		t.Fatalf("expected ErrAnalyticsProRequired, got %v", err)
	}
}

func TestGetAnalytics_Success(t *testing.T) {
	lastActive := "2026-09-18"
	repo := &mockAnalyticsRepo{
		summary: entity.Summary{
			TotalReadingSeconds:  1800,
			TotalPagesRead:       10,
			TotalVersesRead:      60,
			TotalSessionsCount:   2,
			TotalKhatamCompleted: 1,
			TotalActiveDays:      5,
			CurrentStreak:        3,
			LongestStreak:        5,
			LastActiveDate:       &lastActive,
		},
		distSeconds: entity.TimeDistribution{
			Subuh:   1200,
			Maghrib: 600,
		},
		comparison: entity.Comparison{
			ThisWeek: entity.PeriodStats{DurationSeconds: 1800, PagesRead: 10, SessionCount: 2},
		},
		dailyStats: []entity.DailyStat{
			{Date: "2026-09-18", DurationSeconds: 1800, PagesRead: 10, VersesRead: 60, SessionCount: 2, IsTargetMet: true},
		},
		recentSessions: []entity.RecentSession{
			{ID: "sess-1", Title: "Target Khatam #1", DurationSeconds: 900, PagesRead: 5, VersesRead: 30, IsCompleted: true},
		},
		completedPlans: []entity.CompletedPlan{
			{ID: "plan-1", Title: "Target Ramadhan", TotalDays: 30, TotalReadingMinutes: 600},
		},
	}
	cache := newMockRedis()
	svc := usecase.New(repo, cache).WithTierProvider(mockTierProvider{tier: entitlement.TierPro})

	res, err := svc.GetAnalytics(context.Background(), "user-123", usecase.AnalyticsParams{Days: 30, RecentLimit: 5})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if res.Summary.TotalPagesRead != 10 {
		t.Errorf("expected TotalPagesRead 10, got %d", res.Summary.TotalPagesRead)
	}
	if res.SpeedInsight.AverageMinutesPerPage != 3.0 {
		t.Errorf("expected avg 3.0 min/page, got %f", res.SpeedInsight.AverageMinutesPerPage)
	}
	if res.SpeedInsight.PrimeTimeWindow != "Ba'da Subuh" {
		t.Errorf("expected prime window 'Ba'da Subuh', got %s", res.SpeedInsight.PrimeTimeWindow)
	}
	if res.SpeedInsight.TimeDistribution.Subuh != 67 || res.SpeedInsight.TimeDistribution.Maghrib != 33 {
		t.Errorf("expected subuh 67%%, maghrib 33%%, got %+v", res.SpeedInsight.TimeDistribution)
	}
	if len(res.RecentSessions) != 1 {
		t.Errorf("expected 1 recent session, got %d", len(res.RecentSessions))
	}
	if len(res.CompletedPlans) != 1 {
		t.Errorf("expected 1 completed plan, got %d", len(res.CompletedPlans))
	}
	if len(res.WeeklyOverview.Bars) != 7 {
		t.Errorf("expected 7 weekly bars, got %d", len(res.WeeklyOverview.Bars))
	}
	if res.WeeklyOverview.WeekRange == "" {
		t.Error("expected non-empty weekRange")
	}
	if len(res.MonthlyOverview.WeeksBreakdown) != 4 {
		t.Errorf("expected 4 monthly week breakdowns, got %d", len(res.MonthlyOverview.WeeksBreakdown))
	}
	if len(res.MonthlyOverview.Calendar) < 28 {
		t.Errorf("expected at least 28 calendar days, got %d", len(res.MonthlyOverview.Calendar))
	}
}

func TestGetAnalytics_CacheHit(t *testing.T) {
	cache := newMockRedis()
	cachedData := entity.AnalyticsData{
		Summary: entity.Summary{TotalPagesRead: 999},
	}
	raw, _ := json.Marshal(cachedData)
	_ = cache.Set(context.Background(), fmt.Sprintf("analytics:global:user-cached:%s:%d:%d:35:5", timeutil.Today().Format(timeutil.DateFormat), int(timeutil.Today().Month()), timeutil.Today().Year()), string(raw), time.Hour)

	repo := &mockAnalyticsRepo{err: apperror.ErrDatabaseUnavailable}
	svc := usecase.New(repo, cache).WithTierProvider(mockTierProvider{tier: entitlement.TierPro})

	res, err := svc.GetAnalytics(context.Background(), "user-cached", usecase.AnalyticsParams{})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if res.Summary.TotalPagesRead != 999 {
		t.Errorf("expected cached TotalPagesRead 999, got %d", res.Summary.TotalPagesRead)
	}
}

func TestGetAnalytics_ZeroPagesSpeedInsight(t *testing.T) {
	repo := &mockAnalyticsRepo{
		summary: entity.Summary{
			TotalReadingSeconds: 0,
			TotalPagesRead:      0,
		},
	}
	svc := usecase.New(repo, newMockRedis()).WithTierProvider(mockTierProvider{tier: entitlement.TierPro})

	res, err := svc.GetAnalytics(context.Background(), "user-zero", usecase.AnalyticsParams{})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if res.SpeedInsight.AverageMinutesPerPage != 0.0 {
		t.Errorf("expected 0.0 avg minutes, got %f", res.SpeedInsight.AverageMinutesPerPage)
	}
	if res.SpeedInsight.TimeDistribution.Subuh != 0 {
		t.Errorf("expected 0%% subuh, got %d", res.SpeedInsight.TimeDistribution.Subuh)
	}
}

func (m *mockAnalyticsRepo) ListMilestoneCandidates(
	ctx context.Context,
	localDate time.Time,
) ([]entity.MilestoneCandidate, error) {
	return nil, m.err
}
