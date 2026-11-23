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

func TestCreatePlan_DefaultStartDateToToday(t *testing.T) {
	planRepo := &mockPlanRepo{}
	ktx := &mockKhatamTx{}

	svc := New(planRepo, nil, nil, &mockTxBeginner{}, nil)
	svc.newTx = func(database.Tx) repository.KhatamTx { return ktx }

	today := timeutil.Today()

	plan, schedules, celebration, err := svc.CreatePlan(context.Background(), CreatePlanInput{
		UserID:        "user-1",
		TargetDate:    today.Add(29 * 24 * time.Hour),
		StartPosition: entity.ReadingPosition{Surah: 1, Verse: 1},
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if celebration != nil {
		t.Errorf("expected no celebration without a recorder, got %+v", celebration)
	}

	if !plan.StartDate.Equal(today) {
		t.Errorf("expected plan startDate to default to today %v, got %v", today, plan.StartDate)
	}

	if len(schedules) != 30 {
		t.Errorf("expected 30 schedules, got %d", len(schedules))
	}

	if len(ktx.createdSchedules) != 30 {
		t.Errorf("expected 30 saved schedules, got %d", len(ktx.createdSchedules))
	}
}

func TestCreatePlan_Success(t *testing.T) {
	planRepo := &mockPlanRepo{}
	ktx := &mockKhatamTx{}

	svc := New(planRepo, nil, nil, &mockTxBeginner{}, nil)
	svc.newTx = func(database.Tx) repository.KhatamTx { return ktx }

	today := timeutil.Today()
	startDate := today
	targetDate := today.Add(29 * 24 * time.Hour) // 30 days inclusive

	plan, schedules, _, err := svc.CreatePlan(context.Background(), CreatePlanInput{
		UserID:        "user-1",
		StartDate:     startDate,
		TargetDate:    targetDate,
		StartPosition: entity.ReadingPosition{Surah: 1, Verse: 1},
		StartSource:   entity.StartSourceManual,
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if plan.UserID != "user-1" {
		t.Errorf("expected userID 'user-1', got '%s'", plan.UserID)
	}

	if len(schedules) != 30 {
		t.Errorf("expected 30 schedules, got %d", len(schedules))
	}

	if len(ktx.createdSchedules) != 30 {
		t.Errorf("expected 30 saved schedules, got %d", len(ktx.createdSchedules))
	}
}

// TestCreatePlan_RollsBackWhenSchedulesFail guards the reason the two writes
// share a transaction: a plan left without its schedule is an active plan the
// reader can neither complete nor replace, because only one active plan is
// allowed at a time.
func TestCreatePlan_RollsBackWhenSchedulesFail(t *testing.T) {
	planRepo := &mockPlanRepo{}
	txn := &mockTx{}
	ktx := &mockKhatamTx{
		createSchedulesFn: func(context.Context, []entity.PlanSchedule) error {
			return errors.New("schedule write failed")
		},
	}

	svc := New(planRepo, nil, nil, &mockTxBeginner{
		beginTxFn: func(context.Context) (database.Tx, error) {
			return txn, nil
		},
	}, nil)
	svc.newTx = func(database.Tx) repository.KhatamTx { return ktx }

	today := timeutil.Today()

	_, _, _, err := svc.CreatePlan(context.Background(), CreatePlanInput{
		UserID:        "user-1",
		StartDate:     today,
		TargetDate:    today.Add(29 * 24 * time.Hour),
		StartPosition: entity.ReadingPosition{Surah: 1, Verse: 1},
	})
	if err == nil {
		t.Fatal("expected the schedule failure to surface")
	}

	if !txn.rolledBack {
		t.Error("expected the transaction to be rolled back")
	}

	if txn.committed {
		t.Error("expected the transaction not to be committed")
	}
}

// fakeAchievementRecorder stands in for the notification adapter. It reports a
// fixed celebration, or nil when the reader has had a plan before. It records
// the last khatam start it was handed, so a test can assert the position was
// passed through untouched.
type fakeAchievementRecorder struct {
	celebration *entity.Notification
	err         error
	khatamStart entity.ReadingPosition
	khatamCalls int
}

func (f *fakeAchievementRecorder) RecordKhatamCompleted(_ context.Context, _, _ string, start entity.ReadingPosition) error {
	f.khatamStart = start
	f.khatamCalls++

	return nil
}

func (f *fakeAchievementRecorder) RecordFirstPlan(context.Context, string) (*entity.Notification, error) {
	return f.celebration, f.err
}

func newCreatePlanService(t *testing.T, recorder AchievementRecorder) *Service {
	t.Helper()

	ktx := &mockKhatamTx{}
	svc := New(&mockPlanRepo{}, nil, nil, &mockTxBeginner{}, nil)
	svc.newTx = func(database.Tx) repository.KhatamTx { return ktx }
	svc.WithAchievementRecorder(recorder)

	return svc
}

// TestCreatePlan_ReturnsTheFirstPlanCelebration is what lets the app show the
// first-plan moment locally: the create response carries the server-authored
// text, so the app never composes the wording itself.
func TestCreatePlan_ReturnsTheFirstPlanCelebration(t *testing.T) {
	celebration := &entity.Notification{
		NotificationID: "notif-1",
		Category:       "pencapaian",
		Kind:           "first_plan",
		Title:          "Langkah pertamamu dimulai",
		Body:           "Rencana khatammu sudah siap.",
	}

	svc := newCreatePlanService(t, &fakeAchievementRecorder{celebration: celebration})

	today := timeutil.Today()
	_, _, got, err := svc.CreatePlan(context.Background(), CreatePlanInput{
		UserID:        "user-1",
		StartDate:     today,
		TargetDate:    today.Add(29 * 24 * time.Hour),
		StartPosition: entity.ReadingPosition{Surah: 1, Verse: 1},
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if got != celebration {
		t.Fatalf("expected the celebration to be returned, got %+v", got)
	}
}

// TestCreatePlan_NoCelebrationAfterTheFirstPlan keeps the replayed create from
// re-celebrating: the recorder reports nil, so the response has no notification.
func TestCreatePlan_NoCelebrationAfterTheFirstPlan(t *testing.T) {
	svc := newCreatePlanService(t, &fakeAchievementRecorder{})

	today := timeutil.Today()
	_, _, got, err := svc.CreatePlan(context.Background(), CreatePlanInput{
		UserID:        "user-1",
		StartDate:     today,
		TargetDate:    today.Add(29 * 24 * time.Hour),
		StartPosition: entity.ReadingPosition{Surah: 1, Verse: 1},
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if got != nil {
		t.Errorf("expected no celebration on a repeat, got %+v", got)
	}
}

func TestCreatePlan_ActivePlanConflict(t *testing.T) {
	planRepo := &mockPlanRepo{
		findActiveFn: func(ctx context.Context, userID string) (entity.KhatamPlan, bool, error) {
			return entity.KhatamPlan{ID: "active-plan-id", UserID: userID, Status: entity.PlanStatusActive}, true, nil
		},
	}

	svc := New(planRepo, nil, nil, nil, nil)

	today := timeutil.Today()
	_, _, _, err := svc.CreatePlan(context.Background(), CreatePlanInput{
		UserID:        "user-1",
		StartDate:     today,
		TargetDate:    today.Add(30 * 24 * time.Hour),
		StartPosition: entity.ReadingPosition{Surah: 1, Verse: 1},
	})
	if err == nil {
		t.Fatal("expected conflict error, got nil")
	}

	appErr := apperror.As(err)
	if appErr.Code != "KHATAM_PLAN_ALREADY_ACTIVE" {
		t.Errorf("expected error code KHATAM_PLAN_ALREADY_ACTIVE, got %s", appErr.Code)
	}

	if appErr.HTTPStatus != 409 {
		t.Errorf("expected HTTP status 409, got %d", appErr.HTTPStatus)
	}
}

func TestCreatePlan_TargetBeforeStartDate(t *testing.T) {
	svc := New(&mockPlanRepo{}, nil, nil, nil, nil)

	today := timeutil.Today()
	_, _, _, err := svc.CreatePlan(context.Background(), CreatePlanInput{
		UserID:        "user-1",
		StartDate:     today.Add(24 * time.Hour),
		TargetDate:    today,
		StartPosition: entity.ReadingPosition{Surah: 1, Verse: 1},
	})
	if err == nil {
		t.Fatal("expected validation error, got nil")
	}
}

func TestActivePlan_DashboardWithTodayPending(t *testing.T) {
	today := timeutil.Today()
	planRepo := &mockPlanRepo{
		findActiveFn: func(ctx context.Context, userID string) (entity.KhatamPlan, bool, error) {
			return entity.KhatamPlan{
				ID:         "plan-1",
				UserID:     userID,
				StartDate:  today,
				TargetDate: today.Add(29 * 24 * time.Hour),
				Status:     entity.PlanStatusActive,
			}, true, nil
		},
	}

	todaySchedule := entity.PlanSchedule{
		ID:            "sch-1",
		PlanID:        "plan-1",
		DayNumber:     1,
		ScheduledDate: today,
		StartPosition: entity.ReadingPosition{Surah: 1, Verse: 1, Page: 1},
		EndPosition:   entity.ReadingPosition{Surah: 2, Verse: 25, Page: 4},
		Status:        nil, // pending
	}

	scheduleRepo := &mockScheduleRepo{
		getProgressStatsFn: func(ctx context.Context, planID string) (int, int, error) {
			return 30, 0, nil
		},
		findConsistencyFn: func(ctx context.Context, planID string) ([]entity.ScheduleConsistency, error) {
			return []entity.ScheduleConsistency{
				{DayNumber: 1, ScheduledDate: today, Status: nil},
			}, nil
		},
		findTodayFn: func(ctx context.Context, planID string, date time.Time) (entity.PlanSchedule, bool, error) {
			return todaySchedule, true, nil
		},
	}

	svc := New(planRepo, scheduleRepo, nil, nil, nil)

	dashboard, err := svc.ActivePlan(context.Background(), "user-1")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if dashboard.Plan.ID != "plan-1" {
		t.Errorf("expected plan ID 'plan-1', got '%s'", dashboard.Plan.ID)
	}

	if dashboard.CurrentSchedule == nil {
		t.Fatal("expected currentSchedule to not be nil")
	}

	if !dashboard.CurrentSchedule.IsToday {
		t.Errorf("expected isToday true, got false")
	}

	if dashboard.CurrentSchedule.ID != "sch-1" {
		t.Errorf("expected schedule ID 'sch-1', got '%s'", dashboard.CurrentSchedule.ID)
	}
}

func TestActivePlan_DashboardWithTodayCompleted_FallbacksToNext(t *testing.T) {
	today := timeutil.Today()
	planRepo := &mockPlanRepo{
		findActiveFn: func(ctx context.Context, userID string) (entity.KhatamPlan, bool, error) {
			return entity.KhatamPlan{
				ID:         "plan-1",
				UserID:     userID,
				StartDate:  today,
				TargetDate: today.Add(29 * 24 * time.Hour),
				Status:     entity.PlanStatusActive,
			}, true, nil
		},
	}

	completedStatus := entity.ScheduleStatusCompleted
	todaySchedule := entity.PlanSchedule{
		ID:            "sch-1",
		PlanID:        "plan-1",
		DayNumber:     1,
		ScheduledDate: today,
		StartPosition: entity.ReadingPosition{Surah: 1, Verse: 1, Page: 1},
		EndPosition:   entity.ReadingPosition{Surah: 2, Verse: 25, Page: 4},
		Status:        &completedStatus,
	}

	nextSchedule := entity.PlanSchedule{
		ID:            "sch-2",
		PlanID:        "plan-1",
		DayNumber:     2,
		ScheduledDate: today.Add(24 * time.Hour),
		StartPosition: entity.ReadingPosition{Surah: 2, Verse: 26, Page: 5},
		EndPosition:   entity.ReadingPosition{Surah: 2, Verse: 50, Page: 7},
		Status:        nil,
	}

	scheduleRepo := &mockScheduleRepo{
		getProgressStatsFn: func(ctx context.Context, planID string) (int, int, error) {
			return 30, 1, nil
		},
		findConsistencyFn: func(ctx context.Context, planID string) ([]entity.ScheduleConsistency, error) {
			return []entity.ScheduleConsistency{
				{DayNumber: 1, ScheduledDate: today, Status: &completedStatus},
				{DayNumber: 2, ScheduledDate: today.Add(24 * time.Hour), Status: nil},
			}, nil
		},
		findTodayFn: func(ctx context.Context, planID string, date time.Time) (entity.PlanSchedule, bool, error) {
			return todaySchedule, true, nil
		},
		findNextUpcomingFn: func(ctx context.Context, planID string, afterDate time.Time) (entity.PlanSchedule, bool, error) {
			return nextSchedule, true, nil
		},
	}

	svc := New(planRepo, scheduleRepo, nil, nil, nil)

	dashboard, err := svc.ActivePlan(context.Background(), "user-1")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if dashboard.CurrentSchedule == nil {
		t.Fatal("expected currentSchedule to not be nil")
	}

	if dashboard.CurrentSchedule.IsToday {
		t.Errorf("expected isToday false for next schedule, got true")
	}

	if dashboard.CurrentSchedule.ID != "sch-2" {
		t.Errorf("expected schedule ID 'sch-2', got '%s'", dashboard.CurrentSchedule.ID)
	}
}

func TestCancelPlan(t *testing.T) {
	var updatedID string
	var updatedStatus entity.PlanStatus

	planRepo := &mockPlanRepo{
		findByIDFn: func(ctx context.Context, id string) (entity.KhatamPlan, bool, error) {
			return entity.KhatamPlan{ID: id, UserID: "user-1", Status: entity.PlanStatusActive}, true, nil
		},
		updateStatFn: func(ctx context.Context, id string, status entity.PlanStatus) error {
			updatedID = id
			updatedStatus = status
			return nil
		},
	}

	svc := New(planRepo, nil, nil, nil, nil)

	err := svc.Cancel(context.Background(), "plan-to-cancel", "user-1")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if updatedID != "plan-to-cancel" || updatedStatus != entity.PlanStatusCancelled {
		t.Errorf("expected cancel on 'plan-to-cancel', got %s with status %s", updatedID, updatedStatus)
	}
}

func TestActivePlan_WithSessionSummary(t *testing.T) {
	today := timeutil.Today()
	planRepo := &mockPlanRepo{
		findActiveFn: func(ctx context.Context, userID string) (entity.KhatamPlan, bool, error) {
			return entity.KhatamPlan{
				ID:         "plan-1",
				UserID:     userID,
				StartDate:  today,
				TargetDate: today.Add(29 * 24 * time.Hour),
				Status:     entity.PlanStatusActive,
			}, true, nil
		},
	}

	todaySchedule := entity.PlanSchedule{
		ID:            "sch-1",
		PlanID:        "plan-1",
		DayNumber:     1,
		ScheduledDate: today,
		StartPosition: entity.ReadingPosition{Surah: 1, Verse: 1, Page: 1},
		EndPosition:   entity.ReadingPosition{Surah: 2, Verse: 25, Page: 4},
		Status:        nil,
	}

	dur := 450
	session := entity.ReadingSession{
		ID:              "ses-1",
		ScheduleID:      "sch-1",
		StartPosition:   entity.ReadingPosition{Surah: 1, Verse: 1},
		EndPosition:     &entity.ReadingPosition{Surah: 2, Verse: 10},
		DurationSeconds: &dur,
	}

	scheduleRepo := &mockScheduleRepo{
		getProgressStatsFn: func(ctx context.Context, planID string) (int, int, error) {
			return 30, 0, nil
		},
		findConsistencyFn: func(ctx context.Context, planID string) ([]entity.ScheduleConsistency, error) {
			return []entity.ScheduleConsistency{
				{DayNumber: 1, ScheduledDate: today, Status: nil},
			}, nil
		},
		findTodayFn: func(ctx context.Context, planID string, date time.Time) (entity.PlanSchedule, bool, error) {
			return todaySchedule, true, nil
		},
	}

	sessionRepo := &mockSessionRepo{
		findByScheduleIDFn: func(ctx context.Context, scheduleID string) ([]entity.ReadingSession, error) {
			return []entity.ReadingSession{session}, nil
		},
	}

	svc := New(planRepo, scheduleRepo, sessionRepo, nil, nil)

	dashboard, err := svc.ActivePlan(context.Background(), "user-1")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if dashboard.CurrentSchedule == nil || dashboard.CurrentSchedule.SessionSummary == nil {
		t.Fatal("expected currentSchedule.SessionSummary to not be nil")
	}

	if dashboard.CurrentSchedule.SessionSummary.SessionCount != 1 {
		t.Errorf("expected sessionCount 1, got %d", dashboard.CurrentSchedule.SessionSummary.SessionCount)
	}

	if dashboard.CurrentSchedule.SessionSummary.TotalDuration.Seconds != 450 {
		t.Errorf("expected totalDurationSeconds 450, got %d", dashboard.CurrentSchedule.SessionSummary.TotalDuration.Seconds)
	}
}

func TestActivePlan_WithMissedScheduleLock(t *testing.T) {
	today := timeutil.Today()
	yesterday := today.Add(-24 * time.Hour)
	planRepo := &mockPlanRepo{
		findActiveFn: func(ctx context.Context, userID string) (entity.KhatamPlan, bool, error) {
			return entity.KhatamPlan{
				ID:         "plan-1",
				UserID:     userID,
				StartDate:  yesterday,
				TargetDate: today.Add(28 * 24 * time.Hour),
				Status:     entity.PlanStatusActive,
			}, true, nil
		},
	}

	todaySchedule := entity.PlanSchedule{
		ID:            "sch-today",
		PlanID:        "plan-1",
		DayNumber:     2,
		ScheduledDate: today,
		StartPosition: entity.ReadingPosition{Surah: 2, Verse: 26, Page: 5},
		EndPosition:   entity.ReadingPosition{Surah: 2, Verse: 50, Page: 7},
		Status:        nil,
	}

	missedStatus := entity.ScheduleStatusMissed
	scheduleRepo := &mockScheduleRepo{
		getProgressStatsFn: func(ctx context.Context, planID string) (int, int, error) {
			return 30, 0, nil
		},
		findConsistencyFn: func(ctx context.Context, planID string) ([]entity.ScheduleConsistency, error) {
			return []entity.ScheduleConsistency{
				{DayNumber: 1, ScheduledDate: yesterday, Status: &missedStatus},
				{DayNumber: 2, ScheduledDate: today, Status: nil},
			}, nil
		},
		findTodayFn: func(ctx context.Context, planID string, date time.Time) (entity.PlanSchedule, bool, error) {
			return todaySchedule, true, nil
		},
	}

	svc := New(planRepo, scheduleRepo, nil, nil, nil)
	dashboard, err := svc.ActivePlan(context.Background(), "user-1")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if !dashboard.Progress.HasMissedSchedule {
		t.Errorf("expected hasMissedSchedule true, got false")
	}
	if dashboard.Progress.MissedDaysCount != 1 {
		t.Errorf("expected missedDaysCount 1, got %d", dashboard.Progress.MissedDaysCount)
	}
	if dashboard.CurrentSchedule == nil {
		t.Fatal("expected currentSchedule not nil")
	}
	if !dashboard.CurrentSchedule.IsLocked {
		t.Errorf("expected currentSchedule.IsLocked true, got false")
	}
	if dashboard.CurrentSchedule.LockReason == nil || *dashboard.CurrentSchedule.LockReason != "MISSED_SCHEDULE_NEEDS_RECOVERY" {
		t.Errorf("expected lockReason 'MISSED_SCHEDULE_NEEDS_RECOVERY'")
	}
}

func TestActivePlan_AfterRegenerateUnlocked(t *testing.T) {
	today := timeutil.Today()
	yesterday := today.Add(-24 * time.Hour)
	regenTime := today.Add(1 * time.Hour)

	planRepo := &mockPlanRepo{
		findActiveFn: func(ctx context.Context, userID string) (entity.KhatamPlan, bool, error) {
			return entity.KhatamPlan{
				ID:                "plan-1",
				UserID:            userID,
				StartDate:         yesterday,
				TargetDate:        today.Add(28 * 24 * time.Hour),
				Status:            entity.PlanStatusActive,
				LastRegeneratedAt: &regenTime,
			}, true, nil
		},
	}

	todaySchedule := entity.PlanSchedule{
		ID:            "sch-today",
		PlanID:        "plan-1",
		DayNumber:     2,
		ScheduledDate: today,
		StartPosition: entity.ReadingPosition{Surah: 2, Verse: 26, Page: 5},
		EndPosition:   entity.ReadingPosition{Surah: 2, Verse: 50, Page: 7},
		Status:        nil,
	}

	missedStatus := entity.ScheduleStatusMissed
	scheduleRepo := &mockScheduleRepo{
		getProgressStatsFn: func(ctx context.Context, planID string) (int, int, error) {
			return 30, 0, nil
		},
		findConsistencyFn: func(ctx context.Context, planID string) ([]entity.ScheduleConsistency, error) {
			return []entity.ScheduleConsistency{
				{DayNumber: 1, ScheduledDate: yesterday, Status: &missedStatus},
				{DayNumber: 2, ScheduledDate: today, Status: nil},
			}, nil
		},
		findTodayFn: func(ctx context.Context, planID string, date time.Time) (entity.PlanSchedule, bool, error) {
			return todaySchedule, true, nil
		},
	}

	svc := New(planRepo, scheduleRepo, nil, nil, nil)
	dashboard, err := svc.ActivePlan(context.Background(), "user-1")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if dashboard.Progress.HasMissedSchedule {
		t.Errorf("expected hasMissedSchedule false after regeneration, got true")
	}
	if dashboard.Progress.MissedDaysCount != 1 {
		t.Errorf("expected historical missedDaysCount 1, got %d", dashboard.Progress.MissedDaysCount)
	}
	if dashboard.CurrentSchedule == nil {
		t.Fatal("expected currentSchedule not nil")
	}
	if dashboard.CurrentSchedule.IsLocked {
		t.Errorf("expected currentSchedule.IsLocked false, got true")
	}
	if dashboard.CurrentSchedule.LockReason != nil {
		t.Errorf("expected nil lockReason, got %v", *dashboard.CurrentSchedule.LockReason)
	}
}

func TestActivePlan_MissedAfterRegenerate_LocksPlan(t *testing.T) {
	today := timeutil.Today()
	yesterday := today.Add(-24 * time.Hour)
	regenDate := yesterday

	planRepo := &mockPlanRepo{
		findActiveFn: func(ctx context.Context, userID string) (entity.KhatamPlan, bool, error) {
			return entity.KhatamPlan{
				ID:                "plan-1",
				UserID:            userID,
				StartDate:         yesterday.Add(-7 * 24 * time.Hour),
				TargetDate:        today.Add(20 * 24 * time.Hour),
				Status:            entity.PlanStatusActive,
				LastRegeneratedAt: &regenDate,
			}, true, nil
		},
	}

	todaySchedule := entity.PlanSchedule{
		ID:            "sch-today",
		PlanID:        "plan-1",
		DayNumber:     9,
		ScheduledDate: today,
		StartPosition: entity.ReadingPosition{Surah: 78, Verse: 39},
		EndPosition:   entity.ReadingPosition{Surah: 79, Verse: 17},
		Status:        nil,
	}

	missedStatus := entity.ScheduleStatusMissed
	scheduleRepo := &mockScheduleRepo{
		getProgressStatsFn: func(ctx context.Context, planID string) (int, int, error) {
			return 30, 1, nil
		},
		findConsistencyFn: func(ctx context.Context, planID string) ([]entity.ScheduleConsistency, error) {
			return []entity.ScheduleConsistency{
				{DayNumber: 8, ScheduledDate: yesterday, Status: &missedStatus},
				{DayNumber: 9, ScheduledDate: today, Status: nil},
			}, nil
		},
		findTodayFn: func(ctx context.Context, planID string, date time.Time) (entity.PlanSchedule, bool, error) {
			return todaySchedule, true, nil
		},
	}

	svc := New(planRepo, scheduleRepo, nil, nil, nil)
	dashboard, err := svc.ActivePlan(context.Background(), "user-1")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !dashboard.Progress.HasMissedSchedule {
		t.Errorf("expected hasMissedSchedule true when schedule on regen date is missed, got false")
	}
	if dashboard.CurrentSchedule == nil || !dashboard.CurrentSchedule.IsLocked {
		t.Errorf("expected currentSchedule.IsLocked true, got false")
	}
}
