package usecase

import (
	"context"
	"testing"
	"time"

	"qurafy-services/internal/khatam/entity"
	"qurafy-services/pkg/timeutil"
)

func TestOverview_MetricsAndLimits(t *testing.T) {
	today := timeutil.Today()
	plan := entity.KhatamPlan{
		ID:         "plan-1",
		UserID:     "user-1",
		StartDate:  today,
		TargetDate: today.Add(29 * 24 * time.Hour),
		Status:     entity.PlanStatusActive,
	}

	completedStatus := entity.ScheduleStatusCompleted
	consistencyRows := []entity.ScheduleConsistency{
		{DayNumber: 1, ScheduledDate: today.Add(-2 * 24 * time.Hour), Status: &completedStatus},
		{DayNumber: 2, ScheduledDate: today.Add(-1 * 24 * time.Hour), Status: &completedStatus},
		{DayNumber: 3, ScheduledDate: today, Status: nil},
	}

	// 10 paginated schedules
	top10Schedules := make([]entity.PlanSchedule, 10)
	for i := 0; i < 10; i++ {
		top10Schedules[i] = entity.PlanSchedule{
			ID:            "sch-id",
			PlanID:        "plan-1",
			DayNumber:     i + 1,
			ScheduledDate: today.Add(time.Duration(i) * 24 * time.Hour),
			StartPosition: entity.ReadingPosition{Surah: 1, Verse: 1},
			EndPosition:   entity.ReadingPosition{Surah: 2, Verse: 20},
		}
	}

	planRepo := &mockPlanRepo{
		findByIDFn: func(ctx context.Context, id string) (entity.KhatamPlan, bool, error) {
			return plan, true, nil
		},
	}

	scheduleRepo := &mockScheduleRepo{
		getProgressStatsFn: func(ctx context.Context, planID string) (int, int, error) {
			return 30, 2, nil
		},
		getSchedulesSummaryFn: func(ctx context.Context, planID string) (entity.PlanSchedulesSummary, error) {
			return entity.PlanSchedulesSummary{Total: 30, Upcoming: 28, Completed: 2}, nil
		},
		findConsistencyFn: func(ctx context.Context, planID string) ([]entity.ScheduleConsistency, error) {
			return consistencyRows, nil
		},
		findPaginatedFn: func(ctx context.Context, planID string, limit, offset int, status string, fromDate *time.Time) ([]entity.PlanSchedule, int, error) {
			return top10Schedules, 30, nil
		},
		findTodayFn: func(ctx context.Context, planID string, date time.Time) (entity.PlanSchedule, bool, error) {
			return top10Schedules[2], true, nil
		},
	}

	svc := New(planRepo, scheduleRepo, nil, nil, nil)

	overview, err := svc.Overview(context.Background(), "plan-1", "user-1")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	// Progress checks
	if overview.Progress.TotalDays != 30 {
		t.Errorf("expected totalDays 30, got %d", overview.Progress.TotalDays)
	}

	if overview.Progress.ExactDaysDone != 2 {
		t.Errorf("expected exactDaysDone 2, got %d", overview.Progress.ExactDaysDone)
	}

	if overview.Progress.Streak != 2 {
		t.Errorf("expected streak 2, got %d", overview.Progress.Streak)
	}

	if overview.SchedulesSummary.Total != 30 || overview.SchedulesSummary.Upcoming != 28 || overview.SchedulesSummary.Completed != 2 {
		t.Errorf("expected schedulesSummary (30, 28, 2), got %+v", overview.SchedulesSummary)
	}

	// Schedule preview is capped at 10
	if len(overview.Schedules) != 10 {
		t.Errorf("expected 10 preview schedules, got %d", len(overview.Schedules))
	}

	// Estimated reading string formatted
	if overview.Schedules[0].EstimatedReading == "" {
		t.Error("expected non-empty EstimatedReading string")
	}

	// Today overview is populated
	if overview.Today == nil || overview.Today.EstimatedReading == "" {
		t.Errorf("expected valid today overview with EstimatedReading string, got %+v", overview.Today)
	}

	// Consistency list
	if len(overview.Consistency) != 3 {
		t.Errorf("expected 3 consistency entries, got %d", len(overview.Consistency))
	}
}

func TestOverview_WithSessionSummaries(t *testing.T) {
	today := timeutil.Today()
	plan := entity.KhatamPlan{
		ID:         "plan-1",
		UserID:     "user-1",
		StartDate:  today,
		TargetDate: today.Add(29 * 24 * time.Hour),
		Status:     entity.PlanStatusActive,
	}

	sch1 := entity.PlanSchedule{
		ID:            "sch-1",
		PlanID:        "plan-1",
		DayNumber:     1,
		ScheduledDate: today,
		StartPosition: entity.ReadingPosition{Surah: 1, Verse: 1},
		EndPosition:   entity.ReadingPosition{Surah: 2, Verse: 20},
	}

	dur := 300
	session := entity.ReadingSession{
		ID:              "ses-1",
		ScheduleID:      "sch-1",
		StartPosition:   entity.ReadingPosition{Surah: 1, Verse: 1},
		EndPosition:     &entity.ReadingPosition{Surah: 2, Verse: 10},
		DurationSeconds: &dur,
	}

	planRepo := &mockPlanRepo{
		findByIDFn: func(ctx context.Context, id string) (entity.KhatamPlan, bool, error) {
			return plan, true, nil
		},
	}

	scheduleRepo := &mockScheduleRepo{
		getProgressStatsFn: func(ctx context.Context, planID string) (int, int, error) {
			return 30, 0, nil
		},
		getSchedulesSummaryFn: func(ctx context.Context, planID string) (entity.PlanSchedulesSummary, error) {
			return entity.PlanSchedulesSummary{Total: 1, Upcoming: 1, Completed: 0}, nil
		},
		findConsistencyFn: func(ctx context.Context, planID string) ([]entity.ScheduleConsistency, error) {
			return []entity.ScheduleConsistency{}, nil
		},
		findPaginatedFn: func(ctx context.Context, planID string, limit, offset int, status string, fromDate *time.Time) ([]entity.PlanSchedule, int, error) {
			return []entity.PlanSchedule{sch1}, 1, nil
		},
		findTodayFn: func(ctx context.Context, planID string, date time.Time) (entity.PlanSchedule, bool, error) {
			return sch1, true, nil
		},
	}

	sessionRepo := &mockSessionRepo{
		findByScheduleIDsFn: func(ctx context.Context, scheduleIDs []string) ([]entity.ReadingSession, error) {
			return []entity.ReadingSession{session}, nil
		},
	}

	svc := New(planRepo, scheduleRepo, sessionRepo, nil, nil)

	overview, err := svc.Overview(context.Background(), "plan-1", "user-1")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if len(overview.Schedules) != 1 {
		t.Fatalf("expected 1 schedule, got %d", len(overview.Schedules))
	}

	if overview.Schedules[0].SessionSummary == nil {
		t.Fatal("expected sessionSummary on schedule item, got nil")
	}

	if overview.Schedules[0].SessionSummary.SessionCount != 1 {
		t.Errorf("expected sessionCount 1, got %d", overview.Schedules[0].SessionSummary.SessionCount)
	}

	if overview.Today == nil || overview.Today.SessionSummary == nil {
		t.Fatal("expected today schedule with sessionSummary")
	}

	if overview.Today.SessionSummary.TotalDuration.Seconds != 300 {
		t.Errorf("expected today totalDurationSeconds 300, got %d", overview.Today.SessionSummary.TotalDuration.Seconds)
	}
}

func TestOverview_WithMissedScheduleLock(t *testing.T) {
	today := timeutil.Today()
	yesterday := today.Add(-24 * time.Hour)
	plan := entity.KhatamPlan{
		ID:         "plan-1",
		UserID:     "user-1",
		StartDate:  yesterday,
		TargetDate: today.Add(28 * 24 * time.Hour),
		Status:     entity.PlanStatusActive,
	}

	missedStatus := entity.ScheduleStatusMissed
	consistencyRows := []entity.ScheduleConsistency{
		{DayNumber: 1, ScheduledDate: yesterday, Status: &missedStatus},
		{DayNumber: 2, ScheduledDate: today, Status: nil},
	}

	todaySchedule := entity.PlanSchedule{
		ID:            "sch-today",
		PlanID:        "plan-1",
		DayNumber:     2,
		ScheduledDate: today,
		StartPosition: entity.ReadingPosition{Surah: 1, Verse: 1},
		EndPosition:   entity.ReadingPosition{Surah: 2, Verse: 20},
	}

	planRepo := &mockPlanRepo{
		findByIDFn: func(ctx context.Context, id string) (entity.KhatamPlan, bool, error) {
			return plan, true, nil
		},
	}

	scheduleRepo := &mockScheduleRepo{
		getProgressStatsFn: func(ctx context.Context, planID string) (int, int, error) {
			return 30, 0, nil
		},
		getSchedulesSummaryFn: func(ctx context.Context, planID string) (entity.PlanSchedulesSummary, error) {
			return entity.PlanSchedulesSummary{Total: 30, Upcoming: 29, Completed: 0}, nil
		},
		findConsistencyFn: func(ctx context.Context, planID string) ([]entity.ScheduleConsistency, error) {
			return consistencyRows, nil
		},
		findPaginatedFn: func(ctx context.Context, planID string, limit, offset int, status string, fromDate *time.Time) ([]entity.PlanSchedule, int, error) {
			return []entity.PlanSchedule{todaySchedule}, 1, nil
		},
		findTodayFn: func(ctx context.Context, planID string, date time.Time) (entity.PlanSchedule, bool, error) {
			return todaySchedule, true, nil
		},
	}

	svc := New(planRepo, scheduleRepo, nil, nil, nil)
	overview, err := svc.Overview(context.Background(), "plan-1", "user-1")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if !overview.Progress.HasMissedSchedule {
		t.Errorf("expected hasMissedSchedule true, got false")
	}
	if overview.Progress.MissedDaysCount != 1 {
		t.Errorf("expected missedDaysCount 1, got %d", overview.Progress.MissedDaysCount)
	}
	if overview.Today == nil {
		t.Fatal("expected today schedule not nil")
	}
	if !overview.Today.IsLocked {
		t.Errorf("expected today.IsLocked true, got false")
	}
	if overview.Today.LockReason == nil || *overview.Today.LockReason != "MISSED_SCHEDULE_NEEDS_RECOVERY" {
		t.Errorf("expected lockReason 'MISSED_SCHEDULE_NEEDS_RECOVERY'")
	}
}

func TestOverview_MissedAfterRegenerate_LocksTodayAndSchedules(t *testing.T) {
	today := timeutil.Today()
	yesterday := today.Add(-24 * time.Hour)
	regenDate := yesterday

	plan := entity.KhatamPlan{
		ID:                "plan-1",
		UserID:            "user-1",
		StartDate:         yesterday.Add(-7 * 24 * time.Hour),
		TargetDate:        today.Add(20 * 24 * time.Hour),
		Status:            entity.PlanStatusActive,
		LastRegeneratedAt: &regenDate,
	}

	missedStatus := entity.ScheduleStatusMissed
	consistencyRows := []entity.ScheduleConsistency{
		{DayNumber: 8, ScheduledDate: yesterday, Status: &missedStatus},
		{DayNumber: 9, ScheduledDate: today, Status: nil},
	}

	todaySchedule := entity.PlanSchedule{
		ID:            "sch-9",
		PlanID:        "plan-1",
		DayNumber:     9,
		ScheduledDate: today,
		StartPosition: entity.ReadingPosition{Surah: 78, Verse: 39},
		EndPosition:   entity.ReadingPosition{Surah: 79, Verse: 17},
	}

	planRepo := &mockPlanRepo{
		findByIDFn: func(ctx context.Context, id string) (entity.KhatamPlan, bool, error) {
			return plan, true, nil
		},
	}

	scheduleRepo := &mockScheduleRepo{
		getProgressStatsFn: func(ctx context.Context, planID string) (int, int, error) {
			return 30, 1, nil
		},
		getSchedulesSummaryFn: func(ctx context.Context, planID string) (entity.PlanSchedulesSummary, error) {
			return entity.PlanSchedulesSummary{Total: 30, Upcoming: 28, Completed: 1}, nil
		},
		findConsistencyFn: func(ctx context.Context, planID string) ([]entity.ScheduleConsistency, error) {
			return consistencyRows, nil
		},
		findPaginatedFn: func(ctx context.Context, planID string, limit, offset int, status string, fromDate *time.Time) ([]entity.PlanSchedule, int, error) {
			return []entity.PlanSchedule{todaySchedule}, 1, nil
		},
		findTodayFn: func(ctx context.Context, planID string, date time.Time) (entity.PlanSchedule, bool, error) {
			return todaySchedule, true, nil
		},
	}

	svc := New(planRepo, scheduleRepo, nil, nil, nil)
	overview, err := svc.Overview(context.Background(), "plan-1", "user-1")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if !overview.Progress.HasMissedSchedule {
		t.Errorf("expected hasMissedSchedule true, got false")
	}
	if overview.Today == nil || !overview.Today.IsLocked {
		t.Errorf("expected overview.Today.IsLocked true, got false")
	}
	if len(overview.Schedules) == 0 || !overview.Schedules[0].IsLocked {
		t.Errorf("expected overview.Schedules[0].IsLocked true, got false")
	}
}
