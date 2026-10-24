package handler_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"qurafy-services/internal/analytics/entity"
	analyticshandler "qurafy-services/internal/analytics/handler"
	"qurafy-services/internal/analytics/usecase"
	appmiddleware "qurafy-services/internal/middleware"
	"qurafy-services/pkg/entitlement"
)

// periodRepo is a minimal AnalyticsRepository whose legacy distribution carries
// data while its scoped aggregate is empty. If the handler failed to pass
// ?period through, the response would fall back to the populated legacy
// distribution and the assertions below would fail.
type periodRepo struct {
	legacy   entity.TimeDistribution
	scoped   entity.TimeDistributionAggregate
	aggCalls int
}

func (r *periodRepo) FindSummary(context.Context, string, time.Time) (entity.Summary, error) {
	return entity.Summary{}, nil
}

func (r *periodRepo) FindDailyStatsRange(context.Context, string, time.Time, time.Time) ([]entity.DailyStat, entity.TimeDistribution, error) {
	return nil, r.legacy, nil
}

func (r *periodRepo) FindTimeDistributionAggregate(context.Context, string, time.Time, time.Time) (entity.TimeDistributionAggregate, error) {
	r.aggCalls++
	return r.scoped, nil
}

func (r *periodRepo) GetComparison(context.Context, string, time.Time, time.Time, time.Time, time.Time, time.Time, time.Time, time.Time, time.Time) (entity.Comparison, error) {
	return entity.Comparison{}, nil
}

func (r *periodRepo) FindRecentSessions(context.Context, string, int) ([]entity.RecentSession, error) {
	return nil, nil
}

func (r *periodRepo) FindCompletedPlans(context.Context, string) ([]entity.CompletedPlan, error) {
	return nil, nil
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

// TestGetAnalyticsHandler_PassesPeriodThrough proves the HTTP layer forwards
// ?period and that an empty scoped range yields a zero distribution even when
// the legacy distribution is populated.
func TestGetAnalyticsHandler_PassesPeriodThrough(t *testing.T) {
	repo := &periodRepo{
		legacy: entity.TimeDistribution{Subuh: 9000},
		scoped: entity.TimeDistributionAggregate{},
	}

	code, data := serveAnalytics(t, repo, "/analytics?period=week&weekOffset=1")

	if code != http.StatusOK {
		t.Fatalf("status = %d, want 200", code)
	}
	if repo.aggCalls != 1 {
		t.Fatalf("period=week must read the scoped aggregate exactly once, got %d", repo.aggCalls)
	}
	if data.SpeedInsight.TimeDistribution != (entity.TimeDistribution{}) {
		t.Fatalf("empty scoped range must yield an all-zero distribution, got %+v", data.SpeedInsight.TimeDistribution)
	}
	if data.SpeedInsight.PrimeTimeWindow != "" {
		t.Fatalf("empty scoped range must yield an empty prime window, got %q", data.SpeedInsight.PrimeTimeWindow)
	}
}

// TestGetAnalyticsHandler_NonEmptyPeriodWins proves a non-empty scoped aggregate
// overrides the legacy distribution for the selected period.
func TestGetAnalyticsHandler_NonEmptyPeriodWins(t *testing.T) {
	repo := &periodRepo{
		legacy: entity.TimeDistribution{Subuh: 9000},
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
		t.Fatalf("legacy subuh must not leak into a scoped period, got %d", data.SpeedInsight.TimeDistribution.Subuh)
	}
}

// TestGetAnalyticsHandler_WithoutPeriodKeepsLegacy proves that omitting period
// keeps the legacy fold and never consults the scoped aggregate.
func TestGetAnalyticsHandler_WithoutPeriodKeepsLegacy(t *testing.T) {
	repo := &periodRepo{legacy: entity.TimeDistribution{Subuh: 9000}}

	code, data := serveAnalytics(t, repo, "/analytics?weekOffset=1")

	if code != http.StatusOK {
		t.Fatalf("status = %d, want 200", code)
	}
	if repo.aggCalls != 0 {
		t.Fatalf("no period must not read the scoped aggregate, got %d calls", repo.aggCalls)
	}
	if data.SpeedInsight.TimeDistribution.Subuh != 100 {
		t.Fatalf("legacy fold expected subuh 100%%, got %+v", data.SpeedInsight.TimeDistribution)
	}
}
