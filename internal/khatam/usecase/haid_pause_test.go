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

type fakeHaidState struct {
	state  ActiveHaidState
	found  bool
	closed []ClosedHaidRange
}

func (f fakeHaidState) ActiveHaid(context.Context, string) (ActiveHaidState, bool, error) {
	return f.state, f.found, nil
}

func (f fakeHaidState) ClosedHaidPeriods(context.Context, string) ([]ClosedHaidRange, error) {
	return f.closed, nil
}

func newHaidPauseFixture(t *testing.T) (*Service, *entity.KhatamPlan, *mockKhatamTx, time.Time) {
	t.Helper()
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
	}
	ktx := &mockKhatamTx{
		maxDayNumberFn: func(context.Context, string) int { return 10 },
	}
	svc := New(planRepo, &mockScheduleRepo{}, nil, &mockTxBeginner{}, newMockRedisStore())
	svc.newTx = func(database.Tx) repository.KhatamTx { return ktx }
	return svc, plan, ktx, today
}

func TestFinishHaidPauseKeepKeepsTargetAndSkipsHaidDays(t *testing.T) {
	ctx := context.Background()
	svc, plan, ktx, today := newHaidPauseFixture(t)
	oldTarget := timeutil.DateOnly(plan.TargetDate)
	started := today.AddDate(0, 0, -2)
	ended := today

	if err := svc.FinishHaidPause(ctx, FinishHaidPauseInput{
		UserID: "user-1", PeriodID: "period-1", StartedOn: started, EndedOn: ended, Choice: HaidPlanChoiceKeep,
	}); err != nil {
		t.Fatalf("FinishHaidPause: %v", err)
	}

	if ktx.deletedRange == nil || !timeutil.EqualDate(ktx.deletedRange[0], started) || !timeutil.EqualDate(ktx.deletedRange[1], ended) {
		t.Errorf("haid range deletion = %v, want %s..%s", ktx.deletedRange, timeutil.FormatDate(started), timeutil.FormatDate(ended))
	}
	resumeDay := ended.AddDate(0, 0, 1)
	if ktx.deletedFrom == nil || !timeutil.EqualDate(*ktx.deletedFrom, resumeDay) {
		t.Errorf("delete future from = %v, want %s", ktx.deletedFrom, timeutil.FormatDate(resumeDay))
	}
	if !timeutil.EqualDate(ktx.targetDate, oldTarget) {
		t.Errorf("keep target = %s, want original %s", timeutil.FormatDate(ktx.targetDate), timeutil.FormatDate(oldTarget))
	}
	if len(ktx.createdSchedules) == 0 || !timeutil.EqualDate(ktx.createdSchedules[0].ScheduledDate, resumeDay) {
		t.Errorf("first rebuilt schedule = %+v, want date %s", ktx.createdSchedules, timeutil.FormatDate(resumeDay))
	}
}

func TestFinishHaidPauseShiftMovesTargetByActualDuration(t *testing.T) {
	ctx := context.Background()
	svc, plan, ktx, today := newHaidPauseFixture(t)
	oldTarget := timeutil.DateOnly(plan.TargetDate)
	started := today.AddDate(0, 0, -2)
	ended := today

	if err := svc.FinishHaidPause(ctx, FinishHaidPauseInput{
		UserID: "user-1", PeriodID: "period-1", StartedOn: started, EndedOn: ended, Choice: HaidPlanChoiceShift,
	}); err != nil {
		t.Fatalf("FinishHaidPause: %v", err)
	}

	wantTarget := oldTarget.AddDate(0, 0, 3) // inclusive duration 3 days
	if !timeutil.EqualDate(ktx.targetDate, wantTarget) {
		t.Errorf("shift target = %s, want %s", timeutil.FormatDate(ktx.targetDate), timeutil.FormatDate(wantTarget))
	}
	if ktx.deletedRange == nil || !timeutil.EqualDate(ktx.deletedRange[0], started) || !timeutil.EqualDate(ktx.deletedRange[1], ended) {
		t.Errorf("haid range deletion = %v", ktx.deletedRange)
	}
}

func TestAttachHaidPauseDerivesOpenPeriod(t *testing.T) {
	ctx := context.Background()
	h := time.Date(2026, 12, 20, 0, 0, 0, 0, time.UTC)
	svc := New(nil, nil, nil, nil, nil)
	svc.WithHaidState(fakeHaidState{found: true, state: ActiveHaidState{
		PeriodID: "period-1", StartedOn: h.AddDate(0, 0, -4), ExpectedEndOn: h,
	}})
	plan := entity.KhatamPlan{UserID: "user-1", Status: entity.PlanStatusActive}
	if err := svc.attachHaidPause(ctx, &plan); err != nil {
		t.Fatalf("attachHaidPause: %v", err)
	}
	if plan.HaidPause == nil || plan.HaidPause.PeriodID != "period-1" || !timeutil.EqualDate(plan.HaidPause.ExpectedEndOn, h) {
		t.Errorf("haidPause = %+v", plan.HaidPause)
	}

	idle := New(nil, nil, nil, nil, nil).WithHaidState(fakeHaidState{found: false})
	idlePlan := entity.KhatamPlan{UserID: "user-1", Status: entity.PlanStatusActive}
	if err := idle.attachHaidPause(ctx, &idlePlan); err != nil {
		t.Fatalf("idle attach: %v", err)
	}
	if idlePlan.HaidPause != nil {
		t.Errorf("idle haidPause = %+v, want nil", idlePlan.HaidPause)
	}
}
