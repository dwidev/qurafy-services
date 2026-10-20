package usecase

import (
	"context"
	"testing"
	"time"

	"qurafy-services/internal/khatam/entity"
	"qurafy-services/internal/khatam/repository"
	"qurafy-services/pkg/apperror"
	"qurafy-services/pkg/database"
	"qurafy-services/pkg/entitlement"
	"qurafy-services/pkg/timeutil"
)

func TestRegenerate_TodayNotCompleted(t *testing.T) {
	today := timeutil.Today()
	oldTarget := today.Add(10 * 24 * time.Hour)
	newTarget := today.Add(20 * 24 * time.Hour)

	plan := entity.KhatamPlan{
		ID:            "plan-1",
		UserID:        "user-1",
		StartPosition: entity.ReadingPosition{Surah: 1, Verse: 1},
		StartDate:     today.Add(-5 * 24 * time.Hour),
		TargetDate:    oldTarget,
		Status:        entity.PlanStatusActive,
	}

	lastCompletedSchedule := entity.PlanSchedule{
		ID:            "sch-past-5",
		PlanID:        "plan-1",
		DayNumber:     5,
		ScheduledDate: today.Add(-1 * 24 * time.Hour),
		StartPosition: entity.ReadingPosition{Surah: 2, Verse: 1},
		EndPosition:   entity.ReadingPosition{Surah: 2, Verse: 100},
	}

	existingPastSchedules := []entity.PlanSchedule{
		{ID: "sch-1", DayNumber: 1},
		{ID: "sch-2", DayNumber: 2},
		{ID: "sch-3", DayNumber: 3},
		{ID: "sch-4", DayNumber: 4},
		{ID: "sch-5", DayNumber: 5},
	}

	var deletedFutureDate time.Time
	var createdNewSchedules []entity.PlanSchedule
	var updatedTargetDate time.Time
	adjustmentCount := 0

	planRepo := &mockPlanRepo{
		findByIDFn: func(ctx context.Context, id string) (entity.KhatamPlan, bool, error) {
			return plan, true, nil
		},
		updateDateFn: func(ctx context.Context, id string, targetDate time.Time) error {
			updatedTargetDate = targetDate
			return nil
		},
	}

	scheduleRepo := &mockScheduleRepo{
		findLastCompFn: func(ctx context.Context, planID string) (entity.PlanSchedule, bool, error) {
			return lastCompletedSchedule, true, nil
		},
		findTodayFn: func(ctx context.Context, planID string, date time.Time) (entity.PlanSchedule, bool, error) {
			// Today schedule exists but not completed yet
			return entity.PlanSchedule{
				ID:            "sch-today",
				PlanID:        "plan-1",
				DayNumber:     6,
				ScheduledDate: today,
				Status:        nil,
			}, true, nil
		},
		deleteFutureFn: func(ctx context.Context, id string, scheduledDate time.Time) error {
			deletedFutureDate = scheduledDate
			return nil
		},
		findByPlanIDFn: func(ctx context.Context, planID string) ([]entity.PlanSchedule, error) {
			return existingPastSchedules, nil
		},
		createManyFn: func(ctx context.Context, schedules []entity.PlanSchedule) error {
			createdNewSchedules = schedules
			return nil
		},
	}

	ktx := &mockKhatamTx{
		maxDayNumberFn: func(ctx context.Context, planID string) int { return 5 },
		deleteFutureFn: func(ctx context.Context, id string, from time.Time) error {
			deletedFutureDate = from
			return nil
		},
		updateTargetDateFn: func(ctx context.Context, id string, targetDate time.Time) error {
			updatedTargetDate = targetDate
			return nil
		},
		createSchedulesFn: func(ctx context.Context, schedules []entity.PlanSchedule) error {
			createdNewSchedules = schedules
			return nil
		},
		incrementAdjustmentFn: func(context.Context, string) error {
			adjustmentCount++
			return nil
		},
	}

	svc := New(planRepo, scheduleRepo, nil, &mockTxBeginner{}, nil)
	svc.newTx = func(tx database.Tx) repository.KhatamTx { return ktx }

	_, _, err := svc.Regenerate(context.Background(), "plan-1", "user-1", newTarget, entity.RegenerateOperationTargetChange)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if adjustmentCount != 1 {
		t.Fatalf("expected one adjustment to be recorded, got %d", adjustmentCount)
	}

	// When today is not completed, DeleteFuture deletes starting from today
	if !deletedFutureDate.Equal(today) {
		t.Errorf("expected DeleteFuture to be called with today %v, got %v", today, deletedFutureDate)
	}

	// Target date updated on plan
	if !updatedTargetDate.Equal(newTarget) {
		t.Errorf("expected plan target date to be updated to %v, got %v", newTarget, updatedTargetDate)
	}

	// New schedules resume from next verse of last completed (2:101)
	if len(createdNewSchedules) == 0 {
		t.Fatal("expected new future schedules to be created")
	}

	firstNew := createdNewSchedules[0]
	if firstNew.StartPosition.Surah != 2 || firstNew.StartPosition.Verse != 101 {
		t.Errorf("expected new schedule to resume from 2:101, got %d:%d", firstNew.StartPosition.Surah, firstNew.StartPosition.Verse)
	}

	if !firstNew.ScheduledDate.Equal(today) {
		t.Errorf("expected first new schedule to be today %v, got %v", today, firstNew.ScheduledDate)
	}

	// DayNumber continues sequentially from past count (starts at 6)
	if firstNew.DayNumber != 6 {
		t.Errorf("expected first new schedule dayNumber 6, got %d", firstNew.DayNumber)
	}
}

func TestRegenerate_TodayCompleted_PreservesTodayAndStartsTomorrow(t *testing.T) {
	today := timeutil.Today()
	tomorrow := today.AddDate(0, 0, 1)
	newTarget := today.AddDate(0, 0, 15)

	plan := entity.KhatamPlan{
		ID:            "plan-1",
		UserID:        "user-1",
		StartPosition: entity.ReadingPosition{Surah: 1, Verse: 1},
		StartDate:     today.AddDate(0, 0, -5),
		TargetDate:    today.AddDate(0, 0, 10),
		Status:        entity.PlanStatusActive,
	}

	statusCompleted := entity.ScheduleStatusCompleted
	todaySchedule := entity.PlanSchedule{
		ID:            "sch-today-6",
		PlanID:        "plan-1",
		DayNumber:     6,
		ScheduledDate: today,
		StartPosition: entity.ReadingPosition{Surah: 2, Verse: 1},
		EndPosition:   entity.ReadingPosition{Surah: 2, Verse: 100},
		Status:        &statusCompleted,
	}

	existingSchedulesWithToday := []entity.PlanSchedule{
		{ID: "sch-1", DayNumber: 1},
		{ID: "sch-2", DayNumber: 2},
		{ID: "sch-3", DayNumber: 3},
		{ID: "sch-4", DayNumber: 4},
		{ID: "sch-5", DayNumber: 5},
		todaySchedule,
	}

	var deletedFutureDate time.Time
	var createdNewSchedules []entity.PlanSchedule

	planRepo := &mockPlanRepo{
		findByIDFn: func(ctx context.Context, id string) (entity.KhatamPlan, bool, error) {
			return plan, true, nil
		},
		updateDateFn: func(ctx context.Context, id string, targetDate time.Time) error {
			return nil
		},
	}

	scheduleRepo := &mockScheduleRepo{
		findLastCompFn: func(ctx context.Context, planID string) (entity.PlanSchedule, bool, error) {
			return todaySchedule, true, nil
		},
		findTodayFn: func(ctx context.Context, planID string, date time.Time) (entity.PlanSchedule, bool, error) {
			return todaySchedule, true, nil
		},
		deleteFutureFn: func(ctx context.Context, id string, scheduledDate time.Time) error {
			deletedFutureDate = scheduledDate
			return nil
		},
		findByPlanIDFn: func(ctx context.Context, planID string) ([]entity.PlanSchedule, error) {
			return existingSchedulesWithToday, nil
		},
		createManyFn: func(ctx context.Context, schedules []entity.PlanSchedule) error {
			createdNewSchedules = schedules
			return nil
		},
	}

	ktx := &mockKhatamTx{
		maxDayNumberFn: func(ctx context.Context, planID string) int { return 6 },
		deleteFutureFn: func(ctx context.Context, id string, from time.Time) error {
			deletedFutureDate = from
			return nil
		},
		createSchedulesFn: func(ctx context.Context, schedules []entity.PlanSchedule) error {
			createdNewSchedules = schedules
			return nil
		},
	}

	svc := New(planRepo, scheduleRepo, nil, &mockTxBeginner{}, nil)
	svc.newTx = func(tx database.Tx) repository.KhatamTx { return ktx }

	_, _, err := svc.Regenerate(context.Background(), "plan-1", "user-1", newTarget, entity.RegenerateOperationTargetChange)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	// When today is completed, DeleteFuture should ONLY delete starting tomorrow
	if !deletedFutureDate.Equal(tomorrow) {
		t.Errorf("expected DeleteFuture to be called with tomorrow %v, got %v", tomorrow, deletedFutureDate)
	}

	if len(createdNewSchedules) == 0 {
		t.Fatal("expected new future schedules to be created")
	}

	firstNew := createdNewSchedules[0]
	// Should resume from 2:101
	if firstNew.StartPosition.Surah != 2 || firstNew.StartPosition.Verse != 101 {
		t.Errorf("expected new schedule to resume from 2:101, got %d:%d", firstNew.StartPosition.Surah, firstNew.StartPosition.Verse)
	}

	// First new schedule date must be tomorrow, NOT today
	if !firstNew.ScheduledDate.Equal(tomorrow) {
		t.Errorf("expected first new schedule date to be tomorrow %v, got %v", tomorrow, firstNew.ScheduledDate)
	}

	// DayNumber continues from existing count (which includes today = 6), so starts at 7
	if firstNew.DayNumber != 7 {
		t.Errorf("expected first new schedule dayNumber 7, got %d", firstNew.DayNumber)
	}
}

func TestRegenerate_ResumeFromMaxSessionEndPosition(t *testing.T) {
	today := timeutil.Today()
	newTarget := today.Add(20 * 24 * time.Hour)

	plan := entity.KhatamPlan{
		ID:            "plan-1",
		UserID:        "user-1",
		StartPosition: entity.ReadingPosition{Surah: 1, Verse: 1},
		StartDate:     today.Add(-5 * 24 * time.Hour),
		TargetDate:    today.Add(10 * 24 * time.Hour),
		Status:        entity.PlanStatusActive,
	}

	// Last completed schedule was up to Surah 2 Verse 50
	lastCompletedSchedule := entity.PlanSchedule{
		ID:            "sch-past-5",
		PlanID:        "plan-1",
		DayNumber:     5,
		ScheduledDate: today.Add(-1 * 24 * time.Hour),
		StartPosition: entity.ReadingPosition{Surah: 2, Verse: 1},
		EndPosition:   entity.ReadingPosition{Surah: 2, Verse: 50},
	}

	// But user logged a reading session today up to Surah 2 Verse 80
	dur := 300
	session := entity.ReadingSession{
		ID:              "ses-today-1",
		ScheduleID:      "sch-today",
		StartPosition:   entity.ReadingPosition{Surah: 2, Verse: 51},
		EndPosition:     &entity.ReadingPosition{Surah: 2, Verse: 80},
		DurationSeconds: &dur,
	}

	var createdNewSchedules []entity.PlanSchedule

	planRepo := &mockPlanRepo{
		findByIDFn: func(ctx context.Context, id string) (entity.KhatamPlan, bool, error) {
			return plan, true, nil
		},
		updateDateFn: func(ctx context.Context, id string, targetDate time.Time) error {
			return nil
		},
	}

	scheduleRepo := &mockScheduleRepo{
		findLastCompFn: func(ctx context.Context, planID string) (entity.PlanSchedule, bool, error) {
			return lastCompletedSchedule, true, nil
		},
		deleteFutureFn: func(ctx context.Context, id string, scheduledDate time.Time) error {
			return nil
		},
		findByPlanIDFn: func(ctx context.Context, planID string) ([]entity.PlanSchedule, error) {
			return []entity.PlanSchedule{lastCompletedSchedule}, nil
		},
		createManyFn: func(ctx context.Context, schedules []entity.PlanSchedule) error {
			createdNewSchedules = schedules
			return nil
		},
	}

	sessionRepo := &mockSessionRepo{
		findByPlanIDFn: func(ctx context.Context, planID string) ([]entity.ReadingSession, error) {
			return []entity.ReadingSession{session}, nil
		},
	}

	ktx := &mockKhatamTx{
		maxDayNumberFn: func(ctx context.Context, planID string) int { return 5 },
		createSchedulesFn: func(ctx context.Context, schedules []entity.PlanSchedule) error {
			createdNewSchedules = schedules
			return nil
		},
	}

	svc := New(planRepo, scheduleRepo, sessionRepo, &mockTxBeginner{}, nil)
	svc.newTx = func(tx database.Tx) repository.KhatamTx { return ktx }

	_, _, err := svc.Regenerate(context.Background(), "plan-1", "user-1", newTarget, entity.RegenerateOperationTargetChange)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if len(createdNewSchedules) == 0 {
		t.Fatal("expected new schedules to be created")
	}

	// Sesi bacaan terakhir di 2:80 -> new schedule harus resume dari 2:81 (MAX end_position)
	firstNew := createdNewSchedules[0]
	if firstNew.StartPosition.Surah != 2 || firstNew.StartPosition.Verse != 81 {
		t.Errorf("expected schedule to resume from MAX session position 2:81, got %d:%d", firstNew.StartPosition.Surah, firstNew.StartPosition.Verse)
	}
}

func newRegenerateSuccessFixture(t *testing.T, tier entitlement.Tier, smartRecoveryCount int, lastSmartRecoveryAt *time.Time) (context.Context, *Service, entity.KhatamPlan, *int) {
	t.Helper()

	today := timeutil.Today()

	plan := entity.KhatamPlan{
		ID:                  "plan-1",
		UserID:              "user-1",
		StartPosition:       entity.ReadingPosition{Surah: 1, Verse: 1},
		StartDate:           today.Add(-5 * 24 * time.Hour),
		TargetDate:          today.Add(10 * 24 * time.Hour),
		Status:              entity.PlanStatusActive,
		SmartRecoveryCount:  smartRecoveryCount,
		LastSmartRecoveryAt: lastSmartRecoveryAt,
	}

	lastCompletedSchedule := entity.PlanSchedule{
		ID:            "sch-past-5",
		PlanID:        "plan-1",
		DayNumber:     5,
		ScheduledDate: today.Add(-1 * 24 * time.Hour),
		StartPosition: entity.ReadingPosition{Surah: 2, Verse: 1},
		EndPosition:   entity.ReadingPosition{Surah: 2, Verse: 100},
	}

	planRepo := &mockPlanRepo{
		findByIDFn: func(ctx context.Context, id string) (entity.KhatamPlan, bool, error) {
			return plan, true, nil
		},
	}

	scheduleRepo := &mockScheduleRepo{
		findLastCompFn: func(ctx context.Context, planID string) (entity.PlanSchedule, bool, error) {
			return lastCompletedSchedule, true, nil
		},
		findTodayFn: func(ctx context.Context, planID string, date time.Time) (entity.PlanSchedule, bool, error) {
			return entity.PlanSchedule{}, false, nil
		},
		findByPlanIDFn: func(ctx context.Context, planID string) ([]entity.PlanSchedule, error) {
			return []entity.PlanSchedule{lastCompletedSchedule}, nil
		},
	}

	smartRecoveryCalls := 0
	ktx := &mockKhatamTx{
		maxDayNumberFn: func(ctx context.Context, planID string) int { return 5 },
		recordSmartRecoveryFn: func(context.Context, string) error {
			smartRecoveryCalls++
			return nil
		},
	}

	svc := New(planRepo, scheduleRepo, nil, &mockTxBeginner{}, nil).WithTierProvider(mockTierProvider{tier: tier})
	svc.newTx = func(tx database.Tx) repository.KhatamTx { return ktx }

	return context.Background(), svc, plan, &smartRecoveryCalls
}

func TestRegenerate_SmartRecovery_FreeFirstTimeSucceedsAndRecordsTimestamp(t *testing.T) {
	ctx, svc, _, smartRecoveryCalls := newRegenerateSuccessFixture(t, entitlement.TierFree, 0, nil)

	today := timeutil.Today()
	target := today.Add(20 * 24 * time.Hour)

	plan, _, err := svc.Regenerate(ctx, "plan-1", "user-1", target, entity.RegenerateOperationSmartRecovery)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if *smartRecoveryCalls != 1 {
		t.Fatalf("expected smart recovery counter to increment once, got %d", *smartRecoveryCalls)
	}

	if plan.SmartRecoveryCount != 1 {
		t.Errorf("expected returned plan count 1, got %d", plan.SmartRecoveryCount)
	}

	if plan.LastSmartRecoveryAt == nil {
		t.Fatal("expected LastSmartRecoveryAt to be set on success")
	}
}

func TestRegenerate_SmartRecovery_FreeAfter7DaysSucceeds(t *testing.T) {
	eightDaysAgo := time.Now().UTC().Add(-8 * 24 * time.Hour)
	ctx, svc, _, smartRecoveryCalls := newRegenerateSuccessFixture(t, entitlement.TierFree, 1, &eightDaysAgo)

	today := timeutil.Today()
	target := today.Add(20 * 24 * time.Hour)

	plan, _, err := svc.Regenerate(ctx, "plan-1", "user-1", target, entity.RegenerateOperationSmartRecovery)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if *smartRecoveryCalls != 1 {
		t.Fatalf("expected smart recovery counter to increment once, got %d", *smartRecoveryCalls)
	}

	if plan.SmartRecoveryCount != 2 {
		t.Errorf("expected returned plan count 2, got %d", plan.SmartRecoveryCount)
	}
}

// Smart Recovery is free for every tier, so a second recovery inside the old
// 7-day window must still succeed. This replaces the former rejection test.
func TestRegenerate_SmartRecovery_FreeWithin7DaysSucceeds(t *testing.T) {
	threeDaysAgo := time.Now().UTC().Add(-3 * 24 * time.Hour)
	ctx, svc, _, smartRecoveryCalls := newRegenerateSuccessFixture(t, entitlement.TierFree, 1, &threeDaysAgo)

	today := timeutil.Today()
	target := today.Add(20 * 24 * time.Hour)

	plan, _, err := svc.Regenerate(ctx, "plan-1", "user-1", target, entity.RegenerateOperationSmartRecovery)
	if err != nil {
		t.Fatalf("smart recovery must be free on every tier, got %v", err)
	}

	if *smartRecoveryCalls != 1 {
		t.Fatalf("expected smart recovery counter to increment once, got %d", *smartRecoveryCalls)
	}

	if plan.SmartRecoveryCount != 2 {
		t.Errorf("expected returned plan count 2, got %d", plan.SmartRecoveryCount)
	}
}

func TestRegenerate_SmartRecovery_ProIsUnmeteredEvenWithin7Days(t *testing.T) {
	yesterday := time.Now().UTC().Add(-24 * time.Hour)
	ctx, svc, _, smartRecoveryCalls := newRegenerateSuccessFixture(t, entitlement.TierPro, 5, &yesterday)

	today := timeutil.Today()
	target := today.Add(20 * 24 * time.Hour)

	plan, _, err := svc.Regenerate(ctx, "plan-1", "user-1", target, entity.RegenerateOperationSmartRecovery)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if *smartRecoveryCalls != 1 {
		t.Fatalf("expected smart recovery counter to increment once, got %d", *smartRecoveryCalls)
	}

	if plan.SmartRecoveryCount != 6 {
		t.Errorf("expected returned plan count 6, got %d", plan.SmartRecoveryCount)
	}
}

func TestRegenerate_TargetChange_DoesNotConsumeSmartRecoveryQuota(t *testing.T) {
	yesterday := time.Now().UTC().Add(-24 * time.Hour)
	ctx, svc, _, smartRecoveryCalls := newRegenerateSuccessFixture(t, entitlement.TierFree, 2, &yesterday)

	today := timeutil.Today()
	target := today.Add(25 * 24 * time.Hour)

	plan, _, err := svc.Regenerate(ctx, "plan-1", "user-1", target, entity.RegenerateOperationTargetChange)
	if err != nil {
		t.Fatalf("target change within recovery window must succeed, got %v", err)
	}

	if *smartRecoveryCalls != 0 {
		t.Errorf("expected target change to skip smart recovery counter, got %d", *smartRecoveryCalls)
	}

	if plan.SmartRecoveryCount != 2 {
		t.Errorf("expected smart recovery count to stay 2, got %d", plan.SmartRecoveryCount)
	}
}

func TestRegenerate_InvalidOperationIsRejected(t *testing.T) {
	ctx, svc, _, _ := newRegenerateSuccessFixture(t, entitlement.TierFree, 0, nil)

	today := timeutil.Today()
	target := today.Add(20 * 24 * time.Hour)

	_, _, err := svc.Regenerate(ctx, "plan-1", "user-1", target, "")
	if apperror.As(err).Code != apperror.ErrInvalidRequest.Code {
		t.Fatalf("expected invalid request for empty operation, got %v", err)
	}

	_, _, err = svc.Regenerate(ctx, "plan-1", "user-1", target, "unknown")
	if apperror.As(err).Code != apperror.ErrInvalidRequest.Code {
		t.Fatalf("expected invalid request for unknown operation, got %v", err)
	}
}

// TestRegenerate_UpcomingPlanStartsAtPlanStartDate pins that a plan whose start
// date is still in the future (status "upcoming") is rebuilt from its start
// date, never from today.
func TestRegenerate_UpcomingPlanStartsAtPlanStartDate(t *testing.T) {
	today := timeutil.Today()
	startDate := today.AddDate(0, 0, 5)
	newTarget := startDate.AddDate(0, 0, 10)

	plan := entity.KhatamPlan{
		ID:            "plan-1",
		UserID:        "user-1",
		StartPosition: entity.ReadingPosition{Surah: 1, Verse: 1},
		StartDate:     startDate,
		TargetDate:    startDate.AddDate(0, 0, 20),
		Status:        entity.PlanStatusUpcoming,
	}

	var deletedFutureDate time.Time
	var createdNewSchedules []entity.PlanSchedule
	var updatedTargetDate time.Time

	planRepo := &mockPlanRepo{
		findByIDFn: func(ctx context.Context, id string) (entity.KhatamPlan, bool, error) {
			return plan, true, nil
		},
		updateDateFn: func(ctx context.Context, id string, targetDate time.Time) error {
			updatedTargetDate = targetDate
			return nil
		},
	}

	scheduleRepo := &mockScheduleRepo{
		findLastCompFn: func(ctx context.Context, planID string) (entity.PlanSchedule, bool, error) {
			return entity.PlanSchedule{}, false, nil
		},
		findTodayFn: func(ctx context.Context, planID string, date time.Time) (entity.PlanSchedule, bool, error) {
			return entity.PlanSchedule{}, false, nil
		},
		lastKeptFn: func(ctx context.Context, planID string) (time.Time, bool, error) {
			return time.Time{}, false, nil
		},
		deleteFutureFn: func(ctx context.Context, id string, scheduledDate time.Time) error {
			deletedFutureDate = scheduledDate
			return nil
		},
		findByPlanIDFn: func(ctx context.Context, planID string) ([]entity.PlanSchedule, error) {
			return nil, nil
		},
		createManyFn: func(ctx context.Context, schedules []entity.PlanSchedule) error {
			createdNewSchedules = schedules
			return nil
		},
	}

	ktx := &mockKhatamTx{
		maxDayNumberFn: func(ctx context.Context, planID string) int { return 0 },
		deleteFutureFn: func(ctx context.Context, id string, from time.Time) error {
			deletedFutureDate = from
			return nil
		},
		updateTargetDateFn: func(ctx context.Context, id string, targetDate time.Time) error {
			updatedTargetDate = targetDate
			return nil
		},
		createSchedulesFn: func(ctx context.Context, schedules []entity.PlanSchedule) error {
			createdNewSchedules = schedules
			return nil
		},
		incrementAdjustmentFn: func(context.Context, string) error { return nil },
	}

	svc := New(planRepo, scheduleRepo, nil, &mockTxBeginner{}, nil)
	svc.newTx = func(tx database.Tx) repository.KhatamTx { return ktx }

	_, _, err := svc.Regenerate(context.Background(), "plan-1", "user-1", newTarget, entity.RegenerateOperationTargetChange)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	// Target date must still be advanced to the requested date.
	if !updatedTargetDate.Equal(newTarget) {
		t.Errorf("expected plan target date %v, got %v", newTarget, updatedTargetDate)
	}

	// DeleteFuture must start from the plan's future start date, not today.
	if !deletedFutureDate.Equal(startDate) {
		t.Errorf("expected DeleteFuture to start at plan start date %v, got %v", startDate, deletedFutureDate)
	}

	if len(createdNewSchedules) == 0 {
		t.Fatal("expected new schedules to be created")
	}

	firstNew := createdNewSchedules[0]
	if !firstNew.ScheduledDate.Equal(startDate) {
		t.Errorf("expected first new schedule date %v, got %v", startDate, firstNew.ScheduledDate)
	}
}
