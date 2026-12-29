package usecase

import (
	"context"
	"testing"
	"time"

	"qurafy-services/internal/khatam/entity"
	"qurafy-services/internal/khatam/repository"
	"qurafy-services/pkg/database"
	"qurafy-services/pkg/timeutil"
)

func TestOverview_AfterFinishHaidPauseShift_InjectsHaidHolidayConsistency(t *testing.T) {
	ctx := context.Background()
	today := timeutil.Today(ctx)
	plan := &entity.KhatamPlan{
		ID:            "plan-1",
		UserID:        "user-1",
		StartPosition: entity.ReadingPosition{Surah: 1, Verse: 1},
		StartDate:     today.AddDate(0, 0, -10),
		TargetDate:    today.AddDate(0, 0, 20),
		Status:        entity.PlanStatusActive,
	}
	planRepo := &mockPlanRepo{
		findActiveFn: func(context.Context, string) (entity.KhatamPlan, bool, error) {
			return *plan, true, nil
		},
		findByIDFn: func(context.Context, string) (entity.KhatamPlan, bool, error) {
			return *plan, true, nil
		},
	}

	completed := entity.ScheduleStatusCompleted
	upcoming := entity.ScheduleStatusUpComing
	rows := []entity.ScheduleConsistency{
		{DayNumber: 8, ScheduledDate: today.AddDate(0, 0, -4), Status: &completed},
		{DayNumber: 9, ScheduledDate: today.AddDate(0, 0, -3), Status: &completed},
		{DayNumber: 11, ScheduledDate: today.AddDate(0, 0, 1), Status: &upcoming},
		{DayNumber: 12, ScheduledDate: today.AddDate(0, 0, 2), Status: &upcoming},
	}
	scheduleRepo := &mockScheduleRepo{
		findConsistencyFn: func(context.Context, string) ([]entity.ScheduleConsistency, error) {
			return rows, nil
		},
		getProgressStatsFn: func(context.Context, string) (int, int, error) {
			return 20, 2, nil
		},
		getSchedulesSummaryFn: func(context.Context, string) (entity.PlanSchedulesSummary, error) {
			return entity.PlanSchedulesSummary{Total: 20, Upcoming: 18, Completed: 2}, nil
		},
		findPaginatedFn: func(context.Context, string, int, int, string, *time.Time) ([]entity.PlanSchedule, int, error) {
			return nil, 0, nil
		},
		findTodayFn: func(context.Context, string, time.Time) (entity.PlanSchedule, bool, error) {
			return entity.PlanSchedule{}, false, nil
		},
	}

	ktx := &mockKhatamTx{
		maxDayNumberFn: func(context.Context, string) int { return 10 },
	}
	svc := New(planRepo, scheduleRepo, nil, &mockTxBeginner{}, newMockRedisStore())
	svc.newTx = func(database.Tx) repository.KhatamTx { return ktx }

	started := today.AddDate(0, 0, -2)
	ended := today
	if err := svc.FinishHaidPause(ctx, FinishHaidPauseInput{
		UserID: "user-1", PeriodID: "period-1", StartedOn: started, EndedOn: ended, Choice: HaidPlanChoiceShift,
	}); err != nil {
		t.Fatalf("FinishHaidPause: %v", err)
	}
	if !timeutil.EqualDate(ktx.targetDate, today.AddDate(0, 0, 23)) {
		t.Fatalf("shifted target = %s, want %s", timeutil.FormatDate(ktx.targetDate), timeutil.FormatDate(today.AddDate(0, 0, 23)))
	}
	plan.TargetDate = ktx.targetDate

	baselineOverview, err := New(planRepo, scheduleRepo, nil, nil, nil).Overview(ctx, plan.ID, plan.UserID)
	if err != nil {
		t.Fatalf("baseline Overview: %v", err)
	}

	svc.WithHaidState(fakeHaidState{closed: []ClosedHaidRange{{StartedOn: started, EndedOn: ended}}})
	overview, err := svc.Overview(ctx, plan.ID, plan.UserID)
	if err != nil {
		t.Fatalf("Overview: %v", err)
	}

	if overview.Progress != baselineOverview.Progress {
		t.Errorf("progress changed by haid holiday injection: got %+v, want %+v", overview.Progress, baselineOverview.Progress)
	}
	if overview.SchedulesSummary != baselineOverview.SchedulesSummary {
		t.Errorf("schedulesSummary changed: got %+v, want %+v", overview.SchedulesSummary, baselineOverview.SchedulesSummary)
	}

	if len(overview.Consistency) != 7 {
		t.Fatalf("consistency entries = %d, want 7: %+v", len(overview.Consistency), overview.Consistency)
	}
	wantStatus := map[string]string{
		timeutil.FormatDate(today.AddDate(0, 0, -4)):  "completed",
		timeutil.FormatDate(today.AddDate(0, 0, -3)):  "completed",
		timeutil.FormatDate(started):                  "haid",
		timeutil.FormatDate(started.AddDate(0, 0, 1)): "haid",
		timeutil.FormatDate(ended):                    "haid",
		timeutil.FormatDate(today.AddDate(0, 0, 1)):   "upcoming",
		timeutil.FormatDate(today.AddDate(0, 0, 2)):   "upcoming",
	}
	seen := make(map[string]struct{}, len(overview.Consistency))
	var previous string
	for _, entry := range overview.Consistency {
		if _, dup := seen[entry.Date]; dup {
			t.Errorf("duplicate consistency date %s", entry.Date)
		}
		seen[entry.Date] = struct{}{}
		if previous != "" && entry.Date < previous {
			t.Errorf("consistency not sorted: %s before %s", entry.Date, previous)
		}
		previous = entry.Date
		if want, ok := wantStatus[entry.Date]; !ok || entry.Status != want {
			t.Errorf("entry %s status = %q, want %q", entry.Date, entry.Status, want)
		}
	}
	if len(baselineOverview.Consistency) != 4 {
		t.Errorf("baseline consistency entries = %d, want 4", len(baselineOverview.Consistency))
	}
	for _, entry := range baselineOverview.Consistency {
		if entry.Status == "haid" {
			t.Errorf("baseline should not contain haid status: %+v", entry)
		}
	}
}

func TestMergeHaidHolidayConsistency_ClampsAndDeduplicates(t *testing.T) {
	day := func(dayOfMonth int) time.Time {
		return time.Date(2026, 12, dayOfMonth, 0, 0, 0, 0, time.UTC)
	}
	entries := []entity.ConsistencyEntry{
		{Date: "2026-12-10", Status: "completed"},
		{Date: "2026-12-12", Status: "paused"},
	}
	periods := []ClosedHaidRange{
		{StartedOn: day(8), EndedOn: day(13)},
		{StartedOn: day(10), EndedOn: day(11)},
	}
	merged := mergeHaidHolidayConsistency(entries, periods, day(9), day(12))

	want := []entity.ConsistencyEntry{
		{Date: "2026-12-09", Status: "haid"},
		{Date: "2026-12-10", Status: "completed"},
		{Date: "2026-12-11", Status: "haid"},
		{Date: "2026-12-12", Status: "paused"},
	}
	if len(merged) != len(want) {
		t.Fatalf("merged = %+v, want %+v", merged, want)
	}
	for i := range want {
		if merged[i] != want[i] {
			t.Errorf("merged[%d] = %+v, want %+v", i, merged[i], want[i])
		}
	}
}

func TestOverview_AfterFinishHaidPauseResumeToday_KeepsTodayRowAndHaidHolidays(t *testing.T) {
	ctx := context.Background()
	today := timeutil.Today(ctx)
	plan := &entity.KhatamPlan{
		ID:            "plan-1",
		UserID:        "user-1",
		StartPosition: entity.ReadingPosition{Surah: 1, Verse: 1},
		StartDate:     today.AddDate(0, 0, -10),
		TargetDate:    today.AddDate(0, 0, 20),
		Status:        entity.PlanStatusActive,
	}
	planRepo := &mockPlanRepo{
		findActiveFn: func(context.Context, string) (entity.KhatamPlan, bool, error) {
			return *plan, true, nil
		},
		findByIDFn: func(context.Context, string) (entity.KhatamPlan, bool, error) {
			return *plan, true, nil
		},
	}
	completed := entity.ScheduleStatusCompleted
	todayStatus := entity.ScheduleStatusToday
	upcoming := entity.ScheduleStatusUpComing
	rows := []entity.ScheduleConsistency{
		{DayNumber: 8, ScheduledDate: today.AddDate(0, 0, -4), Status: &completed},
		{DayNumber: 9, ScheduledDate: today.AddDate(0, 0, -3), Status: &completed},
		{DayNumber: 11, ScheduledDate: today, Status: &todayStatus},
		{DayNumber: 12, ScheduledDate: today.AddDate(0, 0, 1), Status: &upcoming},
	}
	scheduleRepo := &mockScheduleRepo{
		findConsistencyFn: func(context.Context, string) ([]entity.ScheduleConsistency, error) {
			return rows, nil
		},
		getProgressStatsFn: func(context.Context, string) (int, int, error) {
			return 20, 2, nil
		},
		getSchedulesSummaryFn: func(context.Context, string) (entity.PlanSchedulesSummary, error) {
			return entity.PlanSchedulesSummary{Total: 20, Upcoming: 18, Completed: 2}, nil
		},
		findPaginatedFn: func(context.Context, string, int, int, string, *time.Time) ([]entity.PlanSchedule, int, error) {
			return nil, 0, nil
		},
		findTodayFn: func(context.Context, string, time.Time) (entity.PlanSchedule, bool, error) {
			return entity.PlanSchedule{}, false, nil
		},
	}
	ktx := &mockKhatamTx{
		maxDayNumberFn: func(context.Context, string) int { return 10 },
	}
	svc := New(planRepo, scheduleRepo, nil, &mockTxBeginner{}, newMockRedisStore())
	svc.newTx = func(database.Tx) repository.KhatamTx { return ktx }

	started := today.AddDate(0, 0, -2)
	ended := today
	if err := svc.FinishHaidPause(ctx, FinishHaidPauseInput{
		UserID: "user-1", PeriodID: "period-1", StartedOn: started, EndedOn: ended,
		Choice: HaidPlanChoiceShift, ResumeOn: HaidResumeOnToday,
	}); err != nil {
		t.Fatalf("FinishHaidPause: %v", err)
	}
	if ktx.deletedFrom == nil || !timeutil.EqualDate(*ktx.deletedFrom, today) {
		t.Fatalf("delete future from = %v, want today", ktx.deletedFrom)
	}
	if len(ktx.createdSchedules) == 0 || !timeutil.EqualDate(ktx.createdSchedules[0].ScheduledDate, today) {
		t.Fatalf("first rebuilt schedule = %+v, want today", ktx.createdSchedules)
	}
	plan.TargetDate = ktx.targetDate

	baseline, err := New(planRepo, scheduleRepo, nil, nil, nil).Overview(ctx, plan.ID, plan.UserID)
	if err != nil {
		t.Fatalf("baseline Overview: %v", err)
	}
	svc.WithHaidState(fakeHaidState{closed: []ClosedHaidRange{{StartedOn: started, EndedOn: ended}}})
	overview, err := svc.Overview(ctx, plan.ID, plan.UserID)
	if err != nil {
		t.Fatalf("Overview: %v", err)
	}
	if overview.Progress != baseline.Progress {
		t.Errorf("progress changed: got %+v, want %+v", overview.Progress, baseline.Progress)
	}

	statuses := make(map[string]string, len(overview.Consistency))
	for _, entry := range overview.Consistency {
		if _, dup := statuses[entry.Date]; dup {
			t.Errorf("duplicate date %s", entry.Date)
		}
		statuses[entry.Date] = entry.Status
	}
	if len(statuses) != 6 {
		t.Fatalf("consistency entries = %d, want 6: %+v", len(statuses), overview.Consistency)
	}
	if statuses[timeutil.FormatDate(started)] != "haid" || statuses[timeutil.FormatDate(today.AddDate(0, 0, -1))] != "haid" {
		t.Errorf("earlier haid days not marked haid: %+v", statuses)
	}
	if statuses[timeutil.FormatDate(today)] != "today" {
		t.Errorf("today schedule row must stay 'today', got %q", statuses[timeutil.FormatDate(today)])
	}
}
