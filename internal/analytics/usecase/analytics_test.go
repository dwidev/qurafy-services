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
	dailyTargetMinutes int
	summary            entity.Summary
	dailyStats         []entity.DailyStat
	distSeconds        entity.TimeDistribution
	comparison         entity.Comparison
	recentSessions     []entity.RecentSession
	completedPlans     []entity.CompletedPlan
	err                error
	// periodAggregate backs FindTimeDistributionAggregate. When aggregateSet is
	// true the returned aggregate is used as-is (so a test can assert the
	// scoped range is honoured); otherwise the legacy distSeconds is folded.
	periodAggregate    entity.TimeDistributionAggregate
	aggregateSet       bool
	lastAggregateStart time.Time
	lastAggregateEnd   time.Time
	aggregateCalls     int
}

func (m *mockAnalyticsRepo) FindSummary(ctx context.Context, userID string, today time.Time) (entity.Summary, error) {
	if m.err != nil {
		return entity.Summary{}, m.err
	}
	return m.summary, nil
}

func (m *mockAnalyticsRepo) FindSummaryRange(ctx context.Context, userID string, today, startDate, endDate time.Time) (entity.Summary, error) {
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

func (m *mockAnalyticsRepo) FindTimeDistributionAggregate(ctx context.Context, userID string, startDate, endDate time.Time) (entity.TimeDistributionAggregate, error) {
	m.aggregateCalls++
	m.lastAggregateStart = startDate
	m.lastAggregateEnd = endDate
	if m.err != nil {
		return entity.TimeDistributionAggregate{}, m.err
	}
	if m.aggregateSet {
		return m.periodAggregate, nil
	}
	return entity.TimeDistributionAggregate{Distribution: m.distSeconds}, nil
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

func (m *mockAnalyticsRepo) RecordGroupSessionRollup(ctx context.Context, userID string, activityDate time.Time, durationSeconds, pagesRead, versesRead int, windowKey string) error {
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
			TotalReading:         entity.NewDuration(1800),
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
		aggregateSet: true,
		periodAggregate: entity.TimeDistributionAggregate{
			TotalSeconds: 1800,
			TotalPages:   10,
			Distribution: entity.TimeDistribution{Subuh: 1200, Maghrib: 600},
		},
		comparison: entity.Comparison{
			ThisWeek: entity.PeriodStats{Duration: entity.NewDuration(1800), PagesRead: 10, SessionCount: 2},
		},
		dailyStats: []entity.DailyStat{
			{Date: "2026-09-18", Duration: entity.NewDuration(1800), PagesRead: 10, VersesRead: 60, SessionCount: 2, IsTargetMet: true},
		},
		recentSessions: []entity.RecentSession{
			{ID: "sess-1", Title: "Target Khatam #1", Duration: entity.NewDuration(900), PagesRead: 5, VersesRead: 30, IsCompleted: true},
		},
		completedPlans: []entity.CompletedPlan{
			{ID: "plan-1", Title: "Target Ramadhan", TotalDays: 30, TotalReading: entity.NewDuration(36000)},
		},
	}
	cache := newMockRedis()
	svc := usecase.New(repo, cache).WithTierProvider(mockTierProvider{tier: entitlement.TierPro})

	res, err := svc.GetAnalytics(context.Background(), "user-123", usecase.AnalyticsParams{Days: 30, RecentLimit: 5, Period: "week"})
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
	if len(res.Overview.Weekly.Bars) != 7 {
		t.Errorf("expected 7 weekly bars, got %d", len(res.Overview.Weekly.Bars))
	}
	if res.Overview.Weekly.WeekRange == "" {
		t.Error("expected non-empty weekRange")
	}
	// The week tab must not carry the month calendar nor completed plans.
	if res.Overview.Monthly != nil {
		t.Error("period=week must not carry a monthly overview")
	}
	if res.CompletedPlans != nil {
		t.Error("period=week must not carry completedPlans")
	}
}

func TestGetAnalytics_CacheHit(t *testing.T) {
	cache := newMockRedis()
	cachedData := entity.AnalyticsData{
		Summary: entity.Summary{TotalPagesRead: 999},
	}
	raw, _ := json.Marshal(cachedData)
	// The cache key carries the normalised period; an empty request period
	// normalises to "all", so the key must use that suffix.
	_ = cache.Set(context.Background(), fmt.Sprintf("analytics:user-cached:%s:%d:%d:0:35:5:all", timeutil.Today().Format(timeutil.DateFormat), int(timeutil.Today().Month()), timeutil.Today().Year()), string(raw), time.Hour)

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

// TestGetAnalytics_WeekOffset checks that weekOffset shifts the weekly view
// (and the week range label) into the past.
func TestGetAnalytics_WeekOffset(t *testing.T) {
	svc := usecase.New(&mockAnalyticsRepo{}, newMockRedis()).WithTierProvider(mockTierProvider{tier: entitlement.TierPro})

	today := timeutil.Today()
	thisMonday, _ := timeutil.WeekRangeOffset(today, 0)
	lastMonday, _ := timeutil.WeekRangeOffset(today, 1)

	current, err := svc.GetAnalytics(context.Background(), "user-week", usecase.AnalyticsParams{WeekOffset: 0, Period: "week"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if current.Overview.Weekly.Bars[0].Date != thisMonday.Format(timeutil.DateFormat) {
		t.Errorf("offset 0: expected first bar %s, got %s",
			thisMonday.Format(timeutil.DateFormat), current.Overview.Weekly.Bars[0].Date)
	}

	previous, err := svc.GetAnalytics(context.Background(), "user-week", usecase.AnalyticsParams{WeekOffset: 1, Period: "week"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if previous.Overview.Weekly.Bars[0].Date != lastMonday.Format(timeutil.DateFormat) {
		t.Errorf("offset 1: expected first bar %s, got %s",
			lastMonday.Format(timeutil.DateFormat), previous.Overview.Weekly.Bars[0].Date)
	}
	if previous.Overview.Weekly.WeekRange == current.Overview.Weekly.WeekRange {
		t.Errorf("expected different weekRange between offset 0 and 1, both %q", current.Overview.Weekly.WeekRange)
	}

	// negative offset clamps to the current week, so it must match offset 0
	clamped, err := svc.GetAnalytics(context.Background(), "user-week-clamped", usecase.AnalyticsParams{WeekOffset: -5, Period: "week"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if clamped.Overview.Weekly.Bars[0].Date != thisMonday.Format(timeutil.DateFormat) {
		t.Errorf("negative offset: expected clamp to current week %s, got %s",
			thisMonday.Format(timeutil.DateFormat), clamped.Overview.Weekly.Bars[0].Date)
	}
}

// TestGetAnalytics_BackdatedMonth checks that a past month is rendered from its
// own first day — a different calendar/label than the current month.
func TestGetAnalytics_BackdatedMonth(t *testing.T) {
	svc := usecase.New(&mockAnalyticsRepo{}, newMockRedis()).WithTierProvider(mockTierProvider{tier: entitlement.TierPro})

	today := timeutil.Today()
	prev := time.Date(today.Year(), today.Month(), 1, 0, 0, 0, 0, time.UTC).AddDate(0, -1, 0)

	res, err := svc.GetAnalytics(context.Background(), "user-month", usecase.AnalyticsParams{
		Month:  int(prev.Month()),
		Year:   prev.Year(),
		Period: "month",
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	fullMonths := []string{
		"", "Januari", "Februari", "Maret", "April", "Mei", "Juni",
		"Juli", "Agustus", "September", "Oktober", "November", "Desember",
	}
	if res.Overview.Monthly.Year != prev.Year() || res.Overview.Monthly.Month != fullMonths[int(prev.Month())] {
		t.Errorf("expected monthly overview for %s %d, got %s %d",
			prev.Format("Jan"), prev.Year(), res.Overview.Monthly.Month, res.Overview.Monthly.Year)
	}
	if len(res.Overview.Monthly.Calendar) == 0 {
		t.Error("expected a non-empty calendar for the backdated month")
	}
	if got := res.Overview.Monthly.Calendar[0].Date; got != prev.Format(timeutil.DateFormat) {
		t.Errorf("expected first calendar day %s, got %s", prev.Format(timeutil.DateFormat), got)
	}
}

func TestGetAnalytics_ZeroPagesSpeedInsight(t *testing.T) {
	repo := &mockAnalyticsRepo{
		summary: entity.Summary{
			TotalReading:   entity.NewDuration(0),
			TotalPagesRead: 0,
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

// findBar mengembalikan bar untuk tanggal tertentu (format YYYY-MM-DD).
func findBar(bars []entity.WeeklyBar, date string) (entity.WeeklyBar, bool) {
	for _, bar := range bars {
		if bar.Date == date {
			return bar, true
		}
	}
	return entity.WeeklyBar{}, false
}

// TestGetAnalytics_WeeklyBarStacksPersonalAndGroup memastikan satu hari dengan
// bacaan personal DAN grup menghasilkan dua segmen terpisah (stacked) pada bar
// yang sama, sementara total mingguan menjumlahkan keduanya.
func TestGetAnalytics_WeeklyBarStacksPersonalAndGroup(t *testing.T) {
	weekStart, _ := timeutil.ThisWeekRange(timeutil.Today())
	day1 := weekStart.Format(timeutil.DateFormat)

	repo := &mockAnalyticsRepo{
		dailyStats: []entity.DailyStat{
			{Date: day1, Scope: "personal", Duration: entity.NewDuration(600), PagesRead: 4, VersesRead: 10},
			{Date: day1, Scope: "group", Duration: entity.NewDuration(300), PagesRead: 2, VersesRead: 5},
		},
	}
	svc := usecase.New(repo, newMockRedis()).WithTierProvider(mockTierProvider{tier: entitlement.TierPro})

	res, err := svc.GetAnalytics(context.Background(), "user-stack", usecase.AnalyticsParams{Period: "week"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	bar, ok := findBar(res.Overview.Weekly.Bars, day1)
	if !ok {
		t.Fatalf("bar untuk %s tak ditemukan", day1)
	}
	if bar.Duration.Minutes != 10 {
		t.Errorf("segmen personal = %d menit, mau 10", bar.Duration.Minutes)
	}
	if bar.GroupDuration.Minutes != 5 {
		t.Errorf("segmen grup = %d menit, mau 5", bar.GroupDuration.Minutes)
	}
	if bar.PagesRead != 4 || bar.GroupPagesRead != 2 {
		t.Errorf("halaman personal/grup = %d/%d, mau 4/2", bar.PagesRead, bar.GroupPagesRead)
	}

	// Total mingguan = gabungan personal + group.
	if res.Overview.Weekly.TotalDuration.Seconds != 900 {
		t.Errorf("total gabungan = %d detik, mau 900 (personal 600 + group 300)", res.Overview.Weekly.TotalDuration.Seconds)
	}
	if res.Overview.Weekly.TotalPagesRead != 6 {
		t.Errorf("total halaman = %d, mau 6", res.Overview.Weekly.TotalPagesRead)
	}
}

// TestGetAnalytics_WeeklyBarPersonalOnly memastikan hari tanpa bacaan grup
// meninggalkan segmen grup nol.
func TestGetAnalytics_WeeklyBarPersonalOnly(t *testing.T) {
	weekStart, _ := timeutil.ThisWeekRange(timeutil.Today())
	day1 := weekStart.Format(timeutil.DateFormat)

	repo := &mockAnalyticsRepo{
		dailyStats: []entity.DailyStat{
			{Date: day1, Scope: "personal", Duration: entity.NewDuration(600), PagesRead: 4},
		},
	}
	svc := usecase.New(repo, newMockRedis()).WithTierProvider(mockTierProvider{tier: entitlement.TierPro})

	res, _ := svc.GetAnalytics(context.Background(), "user-p", usecase.AnalyticsParams{Period: "week"})
	bar, _ := findBar(res.Overview.Weekly.Bars, day1)
	if bar.Duration.Minutes != 10 {
		t.Errorf("personal = %d menit, mau 10", bar.Duration.Minutes)
	}
	if bar.PagesRead != 4 {
		t.Errorf("personal = %d halaman, mau 4", bar.PagesRead)
	}
	if bar.GroupDuration.Minutes != 0 || bar.GroupPagesRead != 0 {
		t.Errorf("segmen grup harus nol, dapat %d menit / %d halaman", bar.GroupDuration.Minutes, bar.GroupPagesRead)
	}
}

// TestGetAnalytics_WeeklyBarGroupOnly memastikan hari yang hanya berisi bacaan
// grup mengisi segmen grup (bukan personal) — DAN tak menandai target harian
// tercapai, karena target adalah disiplin pribadi.
func TestGetAnalytics_WeeklyBarGroupOnly(t *testing.T) {
	weekStart, _ := timeutil.ThisWeekRange(timeutil.Today())
	day1 := weekStart.Format(timeutil.DateFormat)

	repo := &mockAnalyticsRepo{
		dailyStats: []entity.DailyStat{
			{Date: day1, Scope: "group", Duration: entity.NewDuration(900), PagesRead: 6, IsTargetMet: true},
		},
	}
	svc := usecase.New(repo, newMockRedis()).WithTierProvider(mockTierProvider{tier: entitlement.TierPro})

	res, _ := svc.GetAnalytics(context.Background(), "user-g", usecase.AnalyticsParams{Period: "week"})
	bar, _ := findBar(res.Overview.Weekly.Bars, day1)
	if bar.Duration.Minutes != 0 || bar.PagesRead != 0 {
		t.Errorf("segmen personal harus nol, dapat %d menit / %d halaman", bar.Duration.Minutes, bar.PagesRead)
	}
	if bar.GroupDuration.Minutes != 15 {
		t.Errorf("segmen grup = %d menit, mau 15", bar.GroupDuration.Minutes)
	}
	if bar.GroupPagesRead != 6 {
		t.Errorf("halaman grup = %d, mau 6", bar.GroupPagesRead)
	}
	if bar.IsTargetMet {
		t.Errorf("target harian tak boleh tercapai dari bacaan grup saja")
	}
}

// TestGetAnalytics_MonthlyCalendarSeparatesScope memastikan kalender bulanan
// memisahkan menit & halaman personal vs grup (stacked) pada hari yang sama,
// sementara total bulanan menjumlahkan keduanya.
func TestGetAnalytics_MonthlyCalendarSeparatesScope(t *testing.T) {
	today := timeutil.Today()
	dateStr := today.Format(timeutil.DateFormat)

	repo := &mockAnalyticsRepo{
		dailyStats: []entity.DailyStat{
			{Date: dateStr, Scope: "personal", Duration: entity.NewDuration(600), PagesRead: 4},
			{Date: dateStr, Scope: "group", Duration: entity.NewDuration(300), PagesRead: 2},
		},
	}
	svc := usecase.New(repo, newMockRedis()).WithTierProvider(mockTierProvider{tier: entitlement.TierPro})

	res, _ := svc.GetAnalytics(context.Background(), "user-m", usecase.AnalyticsParams{Period: "month"})

	var found *entity.MonthlyCalendarDay
	for i := range res.Overview.Monthly.Calendar {
		if res.Overview.Monthly.Calendar[i].Date == dateStr {
			found = &res.Overview.Monthly.Calendar[i]
			break
		}
	}
	if found == nil {
		t.Fatalf("hari %s tak ada di kalender", dateStr)
	}
	if found.Duration.Minutes != 10 {
		t.Errorf("kalender personal = %d menit, mau 10", found.Duration.Minutes)
	}
	if found.GroupDuration.Minutes != 5 {
		t.Errorf("kalender grup = %d menit, mau 5", found.GroupDuration.Minutes)
	}
	if found.PagesRead != 4 || found.GroupPagesRead != 2 {
		t.Errorf("kalender halaman personal/grup = %d/%d, mau 4/2", found.PagesRead, found.GroupPagesRead)
	}
	if found.Status != "completed" {
		t.Errorf("status hari = %q, mau completed", found.Status)
	}

	// Total bulanan harus menggabungkan personal + group (konsisten dengan
	// yearly), bukan hanya personal saja.
	if res.Overview.Monthly.TotalDuration.Seconds != 900 {
		t.Errorf("TotalDuration.Seconds = %d, mau 900 (personal 600 + group 300)", res.Overview.Monthly.TotalDuration.Seconds)
	}
	if res.Overview.Monthly.TotalPagesRead != 6 {
		t.Errorf("TotalPagesRead = %d, mau 6 (personal 4 + group 2)", res.Overview.Monthly.TotalPagesRead)
	}
}

// TestGetAnalytics_WeeksBreakdownSumsBothScopes mengunci bahwa weeksBreakdown
// (total per minggu) menjumlahkan personal + group — konsisten dengan
// monthlyOverview.totalPagesRead — meskipun calendar menyimpan segmen terpisah
// (stacked). Bug lama: weeksBreakdown memakai calDay.PagesRead (personal saja)
// sehingga total mingguan lebih kecil dari totalPagesRead.
func TestGetAnalytics_WeeksBreakdownSumsBothScopes(t *testing.T) {
	today := timeutil.Today()
	dateStr := today.Format(timeutil.DateFormat)

	repo := &mockAnalyticsRepo{
		dailyStats: []entity.DailyStat{
			{Date: dateStr, Scope: "personal", Duration: entity.NewDuration(600), PagesRead: 4},
			{Date: dateStr, Scope: "group", Duration: entity.NewDuration(300), PagesRead: 2},
		},
	}
	svc := usecase.New(repo, newMockRedis()).WithTierProvider(mockTierProvider{tier: entitlement.TierPro})

	res, _ := svc.GetAnalytics(context.Background(), "user-wb", usecase.AnalyticsParams{Period: "month"})

	// Cari minggu yang memuat today, lalu pastikan pagesRead = personal + group.
	day := today.Day()
	weekIdx := (day - 1) / 7 // minggu 0..3
	if weekIdx > 3 {
		weekIdx = 3
	}
	wb := res.Overview.Monthly.WeeksBreakdown[weekIdx]
	if wb.PagesRead != 6 {
		t.Errorf("weeksBreakdown[%d].PagesRead = %d, mau 6 (personal 4 + group 2)", weekIdx, wb.PagesRead)
	}
	if wb.Duration.Seconds != 900 {
		t.Errorf("weeksBreakdown[%d].Duration.Seconds = %d, mau 900 (personal 600 + group 300)", weekIdx, wb.Duration.Seconds)
	}
}

func (m *mockAnalyticsRepo) FindDailyTargetMinutes(context.Context, string) (int, bool, error) {
	if m.dailyTargetMinutes == 0 {
		return 0, false, nil
	}
	return m.dailyTargetMinutes, true, nil
}

// The weekly target line follows user_settings.daily_target_minutes, and a bar
// is met when personal seconds reach that target even if the khatam rollup did
// not mark it. Unset falls back to 20.
func TestGetAnalytics_WeeklyTargetUsesUserSetting(t *testing.T) {
	today := timeutil.Today(context.Background())
	dateStr := today.Format(timeutil.DateFormat)
	stats := []entity.DailyStat{
		{Date: dateStr, Duration: entity.NewDuration(30 * 60), PagesRead: 5},
	}

	for _, tc := range []struct {
		name       string
		setting    int
		wantTarget int
		wantMet    bool
	}{
		{"default 20", 0, 20, true},
		{"45 minutes", 45, 45, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			repo := &mockAnalyticsRepo{dailyTargetMinutes: tc.setting, dailyStats: stats}
			svc := usecase.New(repo, newMockRedis()).WithTierProvider(mockTierProvider{tier: entitlement.TierPro})

			res, err := svc.GetAnalytics(context.Background(), "user-123", usecase.AnalyticsParams{Period: "week"})
			if err != nil {
				t.Fatalf("GetAnalytics: %v", err)
			}
			if res.Overview.Weekly == nil {
				t.Fatal("weekly overview missing")
			}
			weekly := res.Overview.Weekly
			if weekly.DailyTargetMinutes != tc.wantTarget {
				t.Errorf("dailyTargetMinutes = %d, want %d", weekly.DailyTargetMinutes, tc.wantTarget)
			}
			bar, ok := findBar(weekly.Bars, dateStr)
			if !ok {
				t.Fatalf("bar for %s missing", dateStr)
			}
			if bar.IsTargetMet != tc.wantMet {
				t.Errorf("isTargetMet = %v, want %v", bar.IsTargetMet, tc.wantMet)
			}
		})
	}
}
