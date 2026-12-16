package usecase

import (
	"context"
	"errors"
	"testing"
	"time"

	"qurafy-services/internal/khatam/entity"
	"qurafy-services/internal/khatam/repository"
	"qurafy-services/pkg/apperror"
	"qurafy-services/pkg/database"
	"qurafy-services/pkg/timeutil"
)

type excludedFixture struct {
	svc       *Service
	plan      *entity.KhatamPlan
	planRepo  *mockPlanRepo
	schedRepo *mockScheduleRepo
	ktx       *mockKhatamTx
	today     time.Time
}

func newExcludedFixture(t *testing.T) *excludedFixture {
	t.Helper()

	ctx := context.Background()
	today := timeutil.Today(ctx)
	plan := &entity.KhatamPlan{
		ID:            "plan-1",
		UserID:        "user-1",
		StartPosition: entity.ReadingPosition{Surah: 1, Verse: 1},
		StartDate:     today,
		TargetDate:    today.AddDate(0, 0, 29),
		Status:        entity.PlanStatusActive,
	}

	ktx := &mockKhatamTx{
		maxDayNumberFn: func(context.Context, string) int { return 0 },
	}
	ktx.updateTargetDateFn = func(_ context.Context, _ string, target time.Time) error {
		plan.TargetDate = target
		ktx.targetDate = target
		return nil
	}

	planRepo := &mockPlanRepo{
		findByIDFn: func(context.Context, string) (entity.KhatamPlan, bool, error) {
			return *plan, true, nil
		},
		findActiveFn: func(context.Context, string) (entity.KhatamPlan, bool, error) {
			return *plan, true, nil
		},
		excludedRangesFn: func(context.Context, string) ([]entity.ExcludedRange, error) {
			return ktx.excludedRanges, nil
		},
	}
	schedRepo := &mockScheduleRepo{}

	svc := New(planRepo, schedRepo, nil, &mockTxBeginner{}, newMockRedisStore())
	svc.newTx = func(database.Tx) repository.KhatamTx { return ktx }

	return &excludedFixture{svc: svc, plan: plan, planRepo: planRepo, schedRepo: schedRepo, ktx: ktx, today: today}
}

func excludedErrorCode(err error) string {
	var appErr *apperror.Error
	if errors.As(err, &appErr) {
		return appErr.Code
	}
	return ""
}

func TestAddExcludedRange_ShiftsTargetAndReportsOverview(t *testing.T) {
	ctx := context.Background()
	f := newExcludedFixture(t)
	oldTarget := f.plan.TargetDate

	overview, err := f.svc.AddExcludedRange(ctx, AddExcludedRangeInput{
		PlanID:    "plan-1",
		UserID:    "user-1",
		StartDate: f.today,
		EndDate:   f.today.AddDate(0, 0, 2),
	})
	if err != nil {
		t.Fatalf("AddExcludedRange: %v", err)
	}

	wantTarget := oldTarget.AddDate(0, 0, 3)
	if !timeutil.EqualDate(f.plan.TargetDate, wantTarget) {
		t.Errorf("target = %s, want %s", timeutil.FormatDate(f.plan.TargetDate), timeutil.FormatDate(wantTarget))
	}
	if len(f.ktx.excludedRanges) != 1 {
		t.Fatalf("ranges = %d, want 1", len(f.ktx.excludedRanges))
	}
	if len(f.ktx.createdSchedules) == 0 {
		t.Error("schedule was not rebuilt")
	}
	if overview.Plan.ExcludedDays != 3 || len(overview.Plan.ExcludedRanges) != 1 {
		t.Errorf("overview excluded = %d / %d, want 3 / 1", overview.Plan.ExcludedDays, len(overview.Plan.ExcludedRanges))
	}
}

func TestAddExcludedRange_Validation(t *testing.T) {
	ctx := context.Background()
	f := newExcludedFixture(t)

	cases := []struct {
		name  string
		start time.Time
		end   time.Time
		code  string
	}{
		{"end before start", f.today, f.today.AddDate(0, 0, -1), "EXCLUDED_RANGE_INVALID"},
		{"longer than 14 days", f.today, f.today.AddDate(0, 0, 14), "EXCLUDED_RANGE_TOO_LONG"},
		{"retroactive beyond 7 days", f.today.AddDate(0, 0, -8), f.today, "EXCLUDED_RANGE_TOO_OLD"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := f.svc.AddExcludedRange(ctx, AddExcludedRangeInput{
				PlanID: "plan-1", UserID: "user-1", StartDate: tc.start, EndDate: tc.end,
			})
			if got := excludedErrorCode(err); got != tc.code {
				t.Errorf("code = %q, want %q", got, tc.code)
			}
		})
	}
}

func TestAddExcludedRange_OverlapMergesIntoOneRange(t *testing.T) {
	ctx := context.Background()
	f := newExcludedFixture(t)
	oldTarget := f.plan.TargetDate

	if _, err := f.svc.AddExcludedRange(ctx, AddExcludedRangeInput{
		PlanID: "plan-1", UserID: "user-1", StartDate: f.today, EndDate: f.today.AddDate(0, 0, 2),
	}); err != nil {
		t.Fatalf("first add: %v", err)
	}
	if _, err := f.svc.AddExcludedRange(ctx, AddExcludedRangeInput{
		PlanID: "plan-1", UserID: "user-1", StartDate: f.today.AddDate(0, 0, 1), EndDate: f.today.AddDate(0, 0, 4),
	}); err != nil {
		t.Fatalf("overlapping add: %v", err)
	}

	if len(f.ktx.excludedRanges) != 1 {
		t.Fatalf("ranges = %d, want 1 merged range", len(f.ktx.excludedRanges))
	}
	start := timeutil.DateOnly(f.ktx.excludedRanges[0].StartDate)
	end := timeutil.DateOnly(f.ktx.excludedRanges[0].EndDate)
	if !timeutil.EqualDate(start, f.today) || !timeutil.EqualDate(end, f.today.AddDate(0, 0, 4)) {
		t.Errorf("merged range = %s..%s", timeutil.FormatDate(start), timeutil.FormatDate(end))
	}
	wantTarget := oldTarget.AddDate(0, 0, 5)
	if !timeutil.EqualDate(f.plan.TargetDate, wantTarget) {
		t.Errorf("target = %s, want %s", timeutil.FormatDate(f.plan.TargetDate), timeutil.FormatDate(wantTarget))
	}
}

func TestAddExcludedRange_TotalShiftCapIs90Days(t *testing.T) {
	ctx := context.Background()
	f := newExcludedFixture(t)

	// Seven two-week windows cover 98 days; the seventh crosses the 90-day cap.
	for i := 0; i < 7; i++ {
		start := f.today.AddDate(0, 0, i*15)
		_, err := f.svc.AddExcludedRange(ctx, AddExcludedRangeInput{
			PlanID: "plan-1", UserID: "user-1", StartDate: start, EndDate: start.AddDate(0, 0, 13),
		})
		if i < 6 {
			if err != nil {
				t.Fatalf("add %d: %v", i, err)
			}
			continue
		}
		if got := excludedErrorCode(err); got != "EXCLUDED_SHIFT_EXCEEDED" {
			t.Errorf("7th add code = %q, want EXCLUDED_SHIFT_EXCEEDED", got)
		}
	}
}

func TestRemoveExcludedRange_RestoresTargetAndRebuilds(t *testing.T) {
	ctx := context.Background()
	f := newExcludedFixture(t)
	oldTarget := f.plan.TargetDate

	if _, err := f.svc.AddExcludedRange(ctx, AddExcludedRangeInput{
		PlanID: "plan-1", UserID: "user-1", StartDate: f.today, EndDate: f.today.AddDate(0, 0, 2),
	}); err != nil {
		t.Fatalf("add: %v", err)
	}
	rangeID := f.ktx.excludedRanges[0].ID

	if _, err := f.svc.RemoveExcludedRange(ctx, "plan-1", rangeID, "user-1"); err != nil {
		t.Fatalf("remove: %v", err)
	}
	if len(f.ktx.excludedRanges) != 0 {
		t.Errorf("ranges = %d, want 0", len(f.ktx.excludedRanges))
	}
	if !timeutil.EqualDate(f.plan.TargetDate, oldTarget) {
		t.Errorf("target = %s, want %s", timeutil.FormatDate(f.plan.TargetDate), timeutil.FormatDate(oldTarget))
	}

	if _, err := f.svc.RemoveExcludedRange(ctx, "plan-1", "missing", "user-1"); excludedErrorCode(err) != "EXCLUDED_RANGE_NOT_FOUND" {
		t.Errorf("missing range code = %q", excludedErrorCode(err))
	}
}

func TestAddExcludedRange_RejectsAnotherUserAndInactivePlan(t *testing.T) {
	ctx := context.Background()
	f := newExcludedFixture(t)

	_, err := f.svc.AddExcludedRange(ctx, AddExcludedRangeInput{
		PlanID: "plan-1", UserID: "user-2", StartDate: f.today, EndDate: f.today,
	})
	if err == nil {
		t.Fatal("another user must not add excluded days")
	}

	f.plan.Status = entity.PlanStatusCompleted
	_, err = f.svc.AddExcludedRange(ctx, AddExcludedRangeInput{
		PlanID: "plan-1", UserID: "user-1", StartDate: f.today, EndDate: f.today,
	})
	if got := excludedErrorCode(err); got != "KHATAM_PLAN_NOT_ACTIVE" {
		t.Errorf("inactive plan code = %q", got)
	}
}

func TestExcludedConsistencyAndStreakSkipExcludedDays(t *testing.T) {
	planStart := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	planEnd := time.Date(2026, 12, 10, 0, 0, 0, 0, time.UTC)
	rows := []entity.ScheduleConsistency{
		{DayNumber: 1, ScheduledDate: planStart, Status: statusPtr(entity.ScheduleStatusCompleted)},
		{DayNumber: 2, ScheduledDate: planStart.AddDate(0, 0, 1), Status: statusPtr(entity.ScheduleStatusMissed)},
	}
	excluded := []entity.ExcludedRange{{
		ID: "r1", StartDate: planStart.AddDate(0, 0, 1), EndDate: planStart.AddDate(0, 0, 3),
	}}

	entries := computeConsistencyFromRows(rows, excluded, planStart, planEnd)
	statusByDate := make(map[string]string, len(entries))
	for _, e := range entries {
		statusByDate[e.Date] = e.Status
	}
	for _, day := range []int{1, 2, 3} {
		date := timeutil.FormatDate(planStart.AddDate(0, 0, day))
		if statusByDate[date] != string(entity.ScheduleStatusExcluded) {
			t.Errorf("consistency %s = %q, want excluded", date, statusByDate[date])
		}
	}

	consistencyRows := []entity.ScheduleConsistency{
		{DayNumber: 1, ScheduledDate: planStart, Status: statusPtr(entity.ScheduleStatusCompleted)},
		{DayNumber: 2, ScheduledDate: planStart.AddDate(0, 0, 1), Status: statusPtr(entity.ScheduleStatusExcluded)},
		{DayNumber: 3, ScheduledDate: planStart.AddDate(0, 0, 2), Status: statusPtr(entity.ScheduleStatusCompleted)},
	}
	if got := computeStreakFromRows(consistencyRows); got != 2 {
		t.Errorf("streak = %d, want 2 (excluded day frozen)", got)
	}
}

func statusPtr(s entity.ScheduleStatus) *entity.ScheduleStatus { return &s }

func TestSyncHaidRange_MovesAndRemovesLinkedRange(t *testing.T) {
	ctx := context.Background()
	f := newExcludedFixture(t)
	oldTarget := f.plan.TargetDate

	if err := f.svc.SyncHaidRange(ctx, "user-1", "cycle-1", f.today, f.today.AddDate(0, 0, 4)); err != nil {
		t.Fatalf("SyncHaidRange: %v", err)
	}
	if len(f.ktx.excludedRanges) != 1 {
		t.Fatalf("ranges = %d, want 1", len(f.ktx.excludedRanges))
	}
	linked := f.ktx.excludedRanges[0]
	if linked.HaidCycleID == nil || *linked.HaidCycleID != "cycle-1" {
		t.Errorf("haid cycle link = %v", linked.HaidCycleID)
	}
	if !timeutil.EqualDate(f.plan.TargetDate, oldTarget.AddDate(0, 0, 5)) {
		t.Errorf("target = %s, want +5 days", timeutil.FormatDate(f.plan.TargetDate))
	}

	// Finishing earlier shrinks the same row and gives the extra days back.
	if err := f.svc.SyncHaidRange(ctx, "user-1", "cycle-1", f.today, f.today.AddDate(0, 0, 1)); err != nil {
		t.Fatalf("second sync: %v", err)
	}
	if len(f.ktx.excludedRanges) != 1 {
		t.Fatalf("ranges after update = %d, want 1", len(f.ktx.excludedRanges))
	}
	if !timeutil.EqualDate(f.plan.TargetDate, oldTarget.AddDate(0, 0, 2)) {
		t.Errorf("target after shrink = %s, want +2 days", timeutil.FormatDate(f.plan.TargetDate))
	}

	if err := f.svc.RemoveHaidRange(ctx, "user-1", "cycle-1"); err != nil {
		t.Fatalf("RemoveHaidRange: %v", err)
	}
	if len(f.ktx.excludedRanges) != 0 {
		t.Errorf("ranges after remove = %d, want 0", len(f.ktx.excludedRanges))
	}
	if !timeutil.EqualDate(f.plan.TargetDate, oldTarget) {
		t.Errorf("target after remove = %s, want %s", timeutil.FormatDate(f.plan.TargetDate), timeutil.FormatDate(oldTarget))
	}
}

func TestSyncHaidRange_OldCycleNeverMovesThePlan(t *testing.T) {
	ctx := context.Background()
	f := newExcludedFixture(t)
	oldTarget := f.plan.TargetDate

	if err := f.svc.SyncHaidRange(ctx, "user-1", "cycle-old", f.today.AddDate(0, 0, -10), f.today.AddDate(0, 0, -6)); err != nil {
		t.Fatalf("SyncHaidRange: %v", err)
	}
	if len(f.ktx.excludedRanges) != 0 {
		t.Errorf("historical cycle created a range: %+v", f.ktx.excludedRanges)
	}
	if !timeutil.EqualDate(f.plan.TargetDate, oldTarget) {
		t.Errorf("historical cycle moved target to %s", timeutil.FormatDate(f.plan.TargetDate))
	}
}
