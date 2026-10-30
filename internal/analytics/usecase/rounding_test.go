package usecase_test

import (
	"context"
	"math"
	"testing"

	"qurafy-services/internal/analytics/entity"
	"qurafy-services/internal/analytics/usecase"
	"qurafy-services/pkg/entitlement"
	"qurafy-services/pkg/timeutil"
)

// hiddenRoundingSampleSeconds is deliberately below 30 seconds. A daily bucket
// of 29s rounds to 0 minutes on its own, so any code path that sums per-row
// minutes and reports that as a total will collapse to 0 while the true total
// is minutes? — the mismatch is impossible to miss. It also reproduces the old
// "minimum 1 minute" bug, which would turn 30 days of 29s (870s) into 30
// minutes instead of 14.
const hiddenRoundingSampleSeconds = 29

// analyticsRoundingDays is how many days of sample data to seed. 30 days fills
// a month view, touches two yearly buckets at most, and keeps the test fast.
const analyticsRoundingDays = 30

// newRoundingSampleRepo seeds one personal reading row per day for the last
// analyticsRoundingDays days, each carrying hiddenRoundingSampleSeconds.
func newRoundingSampleRepo() *mockAnalyticsRepo {
	today := timeutil.Today()
	totalSeconds := hiddenRoundingSampleSeconds * analyticsRoundingDays

	repo := &mockAnalyticsRepo{
		summary:      entity.Summary{TotalReading: entity.NewDuration(totalSeconds)},
		aggregateSet: true,
	}
	for i := range analyticsRoundingDays {
		date := today.AddDate(0, 0, -i).Format(timeutil.DateFormat)
		repo.dailyStats = append(repo.dailyStats, entity.DailyStat{
			Date:      date,
			Scope:     "personal",
			Duration:  entity.NewDuration(hiddenRoundingSampleSeconds),
			PagesRead: 1,
		})
	}

	return repo
}

// assertDurationDerivedFromSeconds fails when a Duration's minutes/hours do not
// match what its own seconds field implies. This is the single invariant the
// duration rework guarantees: seconds is the source of truth and the other two
// units are pure derivations of it. A value that was summed as minutes (or that
// went through the removed minimum-1-minute rule) will not satisfy it.
func assertDurationDerivedFromSeconds(t *testing.T, label string, d entity.Duration) {
	t.Helper()

	if d.Seconds <= 0 {
		if d != (entity.Duration{}) {
			t.Errorf("%s: zero seconds must yield zero Duration, got %+v", label, d)
		}
		return
	}

	wantMinutes := int(math.Round(float64(d.Seconds) / 60.0))
	wantHours := math.Round(float64(wantMinutes)/60.0*10) / 10

	if d.Minutes != wantMinutes {
		t.Errorf("%s: minutes = %d, want %d for %ds (summed as minutes?)",
			label, d.Minutes, wantMinutes, d.Seconds)
	}
	if math.Abs(d.Hours-wantHours) > 0.0001 {
		t.Errorf("%s: hours = %v, want %v for %ds/%dmin",
			label, d.Hours, wantHours, d.Seconds, d.Minutes)
	}
}

// TestGetAnalytics_DurationAlwaysDerivedFromTotalSeconds walks every duration
// the analytics endpoint emits across all four periods and asserts each one is
// derived from its own seconds total.
//
// The regression this guards: a period total must be computed by summing raw
// seconds and rounding once, never by summing already-rounded minutes. With the
// 29s/day sample, per-row rounding collapses to 0 minutes while the true total
// is 14, so a minute-summing implementation fails loudly here.
func TestGetAnalytics_DurationAlwaysDerivedFromTotalSeconds(t *testing.T) {
	svc := usecase.New(newRoundingSampleRepo(), newMockRedis()).
		WithTierProvider(mockTierProvider{tier: entitlement.TierPro})

	for _, period := range []string{"week", "month", "year", "all"} {
		t.Run(period, func(t *testing.T) {
			res, err := svc.GetAnalytics(context.Background(), "user-rounding", usecase.AnalyticsParams{Period: period})
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}

			assertDurationDerivedFromSeconds(t, "summary.totalReading", res.Summary.TotalReading)

			switch period {
			case "week":
				weekly := res.Overview.Weekly
				if weekly == nil {
					t.Fatalf("overview.weekly is nil for period=week")
				}
				assertDurationDerivedFromSeconds(t, "weekly.totalDuration", weekly.TotalDuration)
				for i, bar := range weekly.Bars {
					assertDurationDerivedFromSeconds(t, "weekly.bars["+itoa(i)+"].duration", bar.Duration)
					assertDurationDerivedFromSeconds(t, "weekly.bars["+itoa(i)+"].groupDuration", bar.GroupDuration)
				}

			case "month":
				monthly := res.Overview.Monthly
				if monthly == nil {
					t.Fatalf("overview.monthly is nil for period=month")
				}
				assertDurationDerivedFromSeconds(t, "monthly.totalDuration", monthly.TotalDuration)
				for i, week := range monthly.WeeksBreakdown {
					assertDurationDerivedFromSeconds(t, "monthly.weeksBreakdown["+itoa(i)+"].duration", week.Duration)
				}
				for i, day := range monthly.Calendar {
					assertDurationDerivedFromSeconds(t, "monthly.calendar["+itoa(i)+"].duration", day.Duration)
				}

			case "year":
				yearly := res.Overview.Yearly
				if yearly == nil {
					t.Fatalf("overview.yearly is nil for period=year")
				}
				assertDurationDerivedFromSeconds(t, "yearly.totals.totalDuration", yearly.Totals.TotalDuration)
				for i, month := range yearly.Months {
					if month.TotalDuration == nil {
						continue
					}
					assertDurationDerivedFromSeconds(t, "yearly.months["+itoa(i)+"].totalDuration", *month.TotalDuration)
				}
			}
		})
	}
}

// TestGetAnalytics_YearlyTotalsSumSecondsNotMinutes pins the specific line in
// yearly.go that accumulates totals. Adding month durations by their Minutes
// field would compound rounding twelve times; adding by Seconds does not.
//
// Each seeded month holds hiddenRoundingSampleSeconds-derived totals, so the
// yearly total must equal the sum of the month seconds — not the sum of the
// month minutes.
func TestGetAnalytics_YearlyTotalsSumSecondsNotMinutes(t *testing.T) {
	svc := usecase.New(newRoundingSampleRepo(), newMockRedis()).
		WithTierProvider(mockTierProvider{tier: entitlement.TierPro})

	res, err := svc.GetAnalytics(context.Background(), "user-rounding-year", usecase.AnalyticsParams{Period: "year"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	yearly := res.Overview.Yearly
	if yearly == nil {
		t.Fatalf("overview.yearly is nil for period=year")
	}

	sumSeconds := 0
	sumMinutes := 0
	for _, month := range yearly.Months {
		if month.TotalDuration == nil {
			continue
		}
		sumSeconds += month.TotalDuration.Seconds
		sumMinutes += month.TotalDuration.Minutes
	}

	if yearly.Totals.TotalDuration.Seconds != sumSeconds {
		t.Errorf("yearly totals seconds = %d, want %d (sum of months)",
			yearly.Totals.TotalDuration.Seconds, sumSeconds)
	}

	// Guard the actual regression: the totals must be derived from the summed
	// seconds, not from the summed per-month minutes. These two differ whenever
	// any month has a sub-minute remainder.
	wantMinutes := int(math.Round(float64(sumSeconds) / 60.0))
	if yearly.Totals.TotalDuration.Minutes != wantMinutes {
		t.Errorf("yearly totals minutes = %d, want %d derived from %ds (got %d from summing month minutes)",
			yearly.Totals.TotalDuration.Minutes, wantMinutes, sumSeconds, sumMinutes)
	}
}

// itoa is a tiny local helper so the test reads without pulling strconv in just
// for subtest labels.
func itoa(v int) string {
	if v == 0 {
		return "0"
	}

	neg := v < 0
	if neg {
		v = -v
	}

	var buf []byte
	for v > 0 {
		buf = append([]byte{byte('0' + v%10)}, buf...)
		v /= 10
	}
	if neg {
		buf = append([]byte{'-'}, buf...)
	}

	return string(buf)
}
