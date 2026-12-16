package handler_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"
	"time"

	"qurafy-services/internal/analytics/entity"
	analyticshandler "qurafy-services/internal/analytics/handler"
	"qurafy-services/internal/analytics/usecase"
	appmiddleware "qurafy-services/internal/middleware"
	"qurafy-services/pkg/entitlement"
	"qurafy-services/pkg/timeutil"
)

// periodRepo is a minimal AnalyticsRepository that records how the scoped range
// was asked for. Daily stats always return a populated distribution, so if any
// branch ever folded it instead of the scoped aggregate the tests would catch it.
type periodRepo struct {
	dist      entity.TimeDistribution
	scoped    entity.TimeDistributionAggregate
	aggCalls  int
	rangeFrom time.Time
	rangeTo   time.Time
}

func (r *periodRepo) FindSummary(context.Context, string, time.Time) (entity.Summary, error) {
	return entity.Summary{}, nil
}

func (r *periodRepo) FindSummaryRange(context.Context, string, time.Time, time.Time, time.Time) (entity.Summary, error) {
	return entity.Summary{}, nil
}

func (r *periodRepo) FindDailyStatsRange(context.Context, string, time.Time, time.Time) ([]entity.DailyStat, entity.TimeDistribution, error) {
	return nil, r.dist, nil
}

func (r *periodRepo) FindTimeDistributionAggregate(_ context.Context, _ string, start, end time.Time) (entity.TimeDistributionAggregate, error) {
	r.aggCalls++
	r.rangeFrom, r.rangeTo = start, end
	return r.scoped, nil
}

func (r *periodRepo) GetComparison(context.Context, string, time.Time, time.Time, time.Time, time.Time, time.Time, time.Time, time.Time, time.Time) (entity.Comparison, error) {
	return entity.Comparison{}, nil
}

func (r *periodRepo) FindRecentSessions(context.Context, string, int) ([]entity.RecentSession, error) {
	return nil, nil
}

func (r *periodRepo) FindCompletedPlans(context.Context, string) ([]entity.CompletedPlan, error) {
	return []entity.CompletedPlan{{ID: "plan-1"}}, nil
}

func (r *periodRepo) RecordSessionRollup(context.Context, string, time.Time, int, int, int, string, entity.PauseRanges) error {
	return nil
}

func (r *periodRepo) RecordGroupSessionRollup(context.Context, string, time.Time, int, int, int, string) error {
	return nil
}

func (r *periodRepo) RecordTargetMet(context.Context, string, time.Time) error { return nil }

func (r *periodRepo) RecordPlanCompleted(context.Context, string, string, time.Time, int, int) error {
	return nil
}

func (r *periodRepo) ListMilestoneCandidates(context.Context, time.Time) ([]entity.MilestoneCandidate, error) {
	return nil, nil
}

type proTier struct{}

func (proTier) Tier(context.Context, string) (entitlement.Tier, error) {
	return entitlement.TierPro, nil
}

// serveAnalytics drives the real handler and decodes the wire payload, so the
// assertions see exactly what a client receives.
func serveAnalytics(t *testing.T, repo *periodRepo, target string) (int, entity.AnalyticsData) {
	t.Helper()

	svc := usecase.New(repo, nil).WithTierProvider(proTier{})
	h := analyticshandler.New(svc)

	req := httptest.NewRequest(http.MethodGet, target, nil)
	ctx := appmiddleware.WithPrincipal(req.Context(), appmiddleware.Principal{UserID: "user-1"})
	req = req.WithContext(ctx)

	rec := httptest.NewRecorder()
	h.GetAnalytics(rec, req)

	var body struct {
		Data entity.AnalyticsData `json:"data"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &body)

	return rec.Code, body.Data
}

// TestGetAnalyticsHandler_PassesPeriodThrough proves ?period reaches the scoped
// aggregate and drives the overview branch.
func TestGetAnalyticsHandler_PassesPeriodThrough(t *testing.T) {
	repo := &periodRepo{scoped: entity.TimeDistributionAggregate{}}

	code, data := serveAnalytics(t, repo, "/analytics?period=week&weekOffset=1")

	if code != http.StatusOK {
		t.Fatalf("status = %d, want 200", code)
	}
	if repo.aggCalls != 1 {
		t.Fatalf("period=week must read the scoped aggregate exactly once, got %d", repo.aggCalls)
	}
	if data.Period != "week" {
		t.Fatalf("period echoed = %q, want week", data.Period)
	}
	if data.Overview.Type != entity.OverviewWeekly || data.Overview.Weekly == nil {
		t.Fatalf("overview = %+v, want weekly branch", data.Overview)
	}
	if data.SpeedInsight.TimeDistribution != (entity.TimeDistribution{}) {
		t.Fatalf("empty scoped range must yield an all-zero distribution, got %+v", data.SpeedInsight.TimeDistribution)
	}
	if data.SpeedInsight.PrimeTimeWindow != "" {
		t.Fatalf("empty scoped range must yield an empty prime window, got %q", data.SpeedInsight.PrimeTimeWindow)
	}
}

// TestGetAnalyticsHandler_ScopedAggregateWins proves the tab's own range is what
// feeds speedInsight, not the daily-stats distribution.
func TestGetAnalyticsHandler_ScopedAggregateWins(t *testing.T) {
	repo := &periodRepo{
		dist: entity.TimeDistribution{Subuh: 9000},
		scoped: entity.TimeDistributionAggregate{
			TotalSeconds: 300,
			TotalPages:   3,
			Distribution: entity.TimeDistribution{Isya: 300},
		},
	}

	code, data := serveAnalytics(t, repo, "/analytics?period=week&weekOffset=2")

	if code != http.StatusOK {
		t.Fatalf("status = %d, want 200", code)
	}
	if data.SpeedInsight.TimeDistribution.Isya != 100 {
		t.Fatalf("scoped distribution should be isya 100%%, got %+v", data.SpeedInsight.TimeDistribution)
	}
	if data.SpeedInsight.TimeDistribution.Subuh != 0 {
		t.Fatalf("daily-stats subuh must not leak into a scoped period, got %d", data.SpeedInsight.TimeDistribution.Subuh)
	}
}

// TestGetAnalyticsHandler_YearPeriodRendersTwelveMonths proves the yearly tab is
// served by the same endpoint via ?period=year.
func TestGetAnalyticsHandler_YearPeriodRendersTwelveMonths(t *testing.T) {
	repo := &periodRepo{}

	year := timeutil.Today().Year() - 1
	code, data := serveAnalytics(t, repo, "/analytics?period=year&year="+strconv.Itoa(year))

	if code != http.StatusOK {
		t.Fatalf("status = %d, want 200", code)
	}
	if data.Overview.Type != entity.OverviewYearly || data.Overview.Yearly == nil {
		t.Fatalf("overview = %+v, want yearly branch", data.Overview)
	}
	if len(data.Overview.Yearly.Months) != 12 {
		t.Fatalf("months = %d, want 12", len(data.Overview.Yearly.Months))
	}
	wantStart := time.Date(year, 1, 1, 0, 0, 0, 0, time.UTC)
	wantEnd := time.Date(year, 12, 31, 0, 0, 0, 0, time.UTC)
	if !repo.rangeFrom.Equal(wantStart) || !repo.rangeTo.Equal(wantEnd) {
		t.Fatalf("aggregate range = %s..%s, want full year", repo.rangeFrom, repo.rangeTo)
	}
}

// TestGetAnalyticsHandler_YearPeriodRejectsFutureYear proves the future-year
// guard survived the merge into the single endpoint.
func TestGetAnalyticsHandler_YearPeriodRejectsFutureYear(t *testing.T) {
	repo := &periodRepo{}

	code, _ := serveAnalytics(t, repo, "/analytics?period=year&year=9999")

	if code == http.StatusOK {
		t.Fatal("future year must not return 200")
	}
}

// TestGetAnalyticsHandler_MissingPeriodDefaultsToAll proves an absent period is
// treated as the all-time tab instead of guessing a range.
func TestGetAnalyticsHandler_MissingPeriodDefaultsToAll(t *testing.T) {
	repo := &periodRepo{}

	code, data := serveAnalytics(t, repo, "/analytics")

	if code != http.StatusOK {
		t.Fatalf("status = %d, want 200", code)
	}
	if data.Period != "all" {
		t.Fatalf("period = %q, want all", data.Period)
	}
	if data.Overview.Type != entity.OverviewAllTime {
		t.Fatalf("overview type = %q, want allTime", data.Overview.Type)
	}
	if len(data.CompletedPlans) != 1 {
		t.Fatalf("all tab must carry completedPlans, got %d", len(data.CompletedPlans))
	}
}

func (r *periodRepo) FindDailyTargetMinutes(context.Context, string) (int, bool, error) {
	return 0, false, nil
}
