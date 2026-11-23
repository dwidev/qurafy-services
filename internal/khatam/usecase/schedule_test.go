package usecase

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"strings"
	"testing"
	"time"

	"qurafy-services/internal/khatam/entity"
	"qurafy-services/internal/khatam/repository"
	"qurafy-services/pkg/database"
	"qurafy-services/pkg/pagination"
	"qurafy-services/pkg/timeutil"
)

func TestCompleteSchedule_Success(t *testing.T) {
	schedule := entity.PlanSchedule{
		ID:            "sch-1",
		PlanID:        "plan-1",
		DayNumber:     1,
		StartPosition: entity.ReadingPosition{Surah: 1, Verse: 1},
		EndPosition:   entity.ReadingPosition{Surah: 2, Verse: 25},
	}

	completedStatus := entity.ScheduleStatusCompleted
	scheduleRepo := &mockScheduleRepo{
		findByIDFn: func(ctx context.Context, id string) (entity.PlanSchedule, bool, error) {
			return schedule, true, nil
		},
		getProgressStatsFn: func(ctx context.Context, planID string) (int, int, error) {
			return 30, 1, nil
		},
		findConsistencyFn: func(ctx context.Context, planID string) ([]entity.ScheduleConsistency, error) {
			return []entity.ScheduleConsistency{
				{DayNumber: 1, ScheduledDate: time.Now(), Status: &completedStatus},
			}, nil
		},
	}

	var updatedScheduleID string
	var updatedScheduleStatus entity.ScheduleStatus
	mockTx := &mockTx{}
	mockKtx := &mockKhatamTx{
		createSessionFn: func(ctx context.Context, session entity.ReadingSession) (entity.ReadingSession, error) {
			return session, nil
		},
		updateStatusFn: func(ctx context.Context, id string, status entity.ScheduleStatus) error {
			updatedScheduleID = id
			updatedScheduleStatus = status
			return nil
		},
	}

	txBeginner := &mockTxBeginner{
		beginTxFn: func(ctx context.Context) (database.Tx, error) {
			return mockTx, nil
		},
	}

	svc := New(nil, scheduleRepo, nil, txBeginner, nil)
	svc.newTx = func(tx database.Tx) repository.KhatamTx {
		return mockKtx
	}

	reqID := "req-123"
	result, err := svc.CompleteSchedule(context.Background(), CompleteScheduleInput{
		ReadingSource:   "app",
		ScheduleID:      "sch-1",
		UserID:          "user-1",
		EndPosition:     entity.ReadingPosition{Surah: 2, Verse: 20},
		EndedAt:         time.Now(),
		DurationSeconds: 600,
		RequestID:       &reqID,
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if result.ScheduleID != "sch-1" {
		t.Errorf("expected result scheduleID 'sch-1', got '%s'", result.ScheduleID)
	}

	if result.Status != string(entity.ScheduleStatusCompleted) {
		t.Errorf("expected result status 'completed', got '%s'", result.Status)
	}

	if result.IsPlanCompleted {
		t.Error("expected isPlanCompleted to be false")
	}

	if result.Progress.TotalDays != 30 || result.Progress.ExactDaysDone != 1 || result.Progress.Streak != 1 {
		t.Errorf("expected progress stats (30, 1, 1), got %+v", result.Progress)
	}

	if !mockTx.committed {
		t.Error("expected transaction to be committed")
	}

	if updatedScheduleID != "sch-1" || updatedScheduleStatus != entity.ScheduleStatusCompleted {
		t.Errorf("expected schedule status update to completed, got %s -> %s", updatedScheduleID, updatedScheduleStatus)
	}
}

// TestCompleteSchedule_AnalyticsFailureIsLoggedAndNonFatal menutup kontrak
// best-effort: bila rollup analytics gagal di dalam transaksi, penyelesaian
// jadwal tetap sukses (perilaku lama tidak berubah), tetapi kegagalannya tidak
// lagi hilang tanpa jejak -- ia harus muncul di log.
func TestCompleteSchedule_AnalyticsFailureIsLoggedAndNonFatal(t *testing.T) {
	schedule := entity.PlanSchedule{
		ID:            "sch-1",
		PlanID:        "plan-1",
		DayNumber:     1,
		StartPosition: entity.ReadingPosition{Surah: 1, Verse: 1},
		EndPosition:   entity.ReadingPosition{Surah: 2, Verse: 25},
	}

	completedStatus := entity.ScheduleStatusCompleted
	scheduleRepo := &mockScheduleRepo{
		findByIDFn: func(ctx context.Context, id string) (entity.PlanSchedule, bool, error) {
			return schedule, true, nil
		},
		getProgressStatsFn: func(ctx context.Context, planID string) (int, int, error) {
			return 30, 1, nil
		},
		findConsistencyFn: func(ctx context.Context, planID string) ([]entity.ScheduleConsistency, error) {
			return []entity.ScheduleConsistency{
				{DayNumber: 1, ScheduledDate: time.Now(), Status: &completedStatus},
			}, nil
		},
	}

	// Plan terisi supaya jalur rollup analytics benar-benar dieksekusi.
	planRepo := &mockPlanRepo{
		findByIDFn: func(ctx context.Context, id string) (entity.KhatamPlan, bool, error) {
			return entity.KhatamPlan{ID: "plan-1", UserID: "user-1"}, true, nil
		},
	}

	rollupErr := errors.New("analytics rollup down")
	mockKtx := &mockKhatamTx{
		createSessionFn: func(ctx context.Context, session entity.ReadingSession) (entity.ReadingSession, error) {
			return session, nil
		},
		updateStatusFn: func(ctx context.Context, id string, status entity.ScheduleStatus) error {
			return nil
		},
		recordRollupFn: func(ctx context.Context, userID string, activityDate time.Time, durationSeconds, pagesRead, versesRead int, windowKey string) error {
			return rollupErr
		},
		recordTargetMetFn: func(ctx context.Context, userID string, activityDate time.Time) error {
			return rollupErr
		},
	}

	mockTx := &mockTx{}
	txBeginner := &mockTxBeginner{
		beginTxFn: func(ctx context.Context) (database.Tx, error) {
			return mockTx, nil
		},
	}

	var logBuf bytes.Buffer
	logger := slog.New(slog.NewTextHandler(&logBuf, nil))

	svc := New(planRepo, scheduleRepo, nil, txBeginner, nil).WithLogger(logger)
	svc.newTx = func(tx database.Tx) repository.KhatamTx {
		return mockKtx
	}

	reqID := "req-123"
	result, err := svc.CompleteSchedule(context.Background(), CompleteScheduleInput{
		ReadingSource:   "app",
		ScheduleID:      "sch-1",
		UserID:          "user-1",
		EndPosition:     entity.ReadingPosition{Surah: 2, Verse: 20},
		EndedAt:         time.Now(),
		DurationSeconds: 600,
		RequestID:       &reqID,
	})

	// Kontrak lama tetap: kegagalan analytics tidak menggagalkan penyelesaian.
	if err != nil {
		t.Fatalf("analytics failure must not fail completion, got: %v", err)
	}
	if result.Status != string(entity.ScheduleStatusCompleted) {
		t.Errorf("expected status completed, got %s", result.Status)
	}
	if !mockTx.committed {
		t.Error("expected transaction to be committed despite analytics failure")
	}

	// Kontrak baru: kegagalan itu tercatat, bukan ditelan diam-diam.
	logged := logBuf.String()
	if !strings.Contains(logged, "record session rollup failed") {
		t.Errorf("expected rollup failure to be logged, log was: %q", logged)
	}
	if !strings.Contains(logged, "record target met failed") {
		t.Errorf("expected target-met failure to be logged, log was: %q", logged)
	}
}

func TestCompleteSchedule_HardBoundaryValidation(t *testing.T) {
	schedule := entity.PlanSchedule{
		ID:            "sch-1",
		PlanID:        "plan-1",
		DayNumber:     1,
		StartPosition: entity.ReadingPosition{Surah: 1, Verse: 1},
		EndPosition:   entity.ReadingPosition{Surah: 2, Verse: 25},
	}

	scheduleRepo := &mockScheduleRepo{
		findByIDFn: func(ctx context.Context, id string) (entity.PlanSchedule, bool, error) {
			return schedule, true, nil
		},
	}

	svc := New(nil, scheduleRepo, nil, &mockTxBeginner{}, nil)

	// Outside boundary: Surah 2 Verse 50 is past Surah 2 Verse 25
	_, err := svc.CompleteSchedule(context.Background(), CompleteScheduleInput{
		ReadingSource:   "app",
		ScheduleID:      "sch-1",
		UserID:          "user-1",
		EndPosition:     entity.ReadingPosition{Surah: 2, Verse: 50},
		EndedAt:         time.Now(),
		DurationSeconds: 300,
	})
	if err == nil {
		t.Fatal("expected boundary validation error, got nil")
	}
}

func TestCompleteSchedule_PlanCompletedOnFinalVerse(t *testing.T) {
	// Last schedule of Qur'an
	schedule := entity.PlanSchedule{
		ID:            "sch-last",
		PlanID:        "plan-1",
		DayNumber:     30,
		StartPosition: entity.ReadingPosition{Surah: 114, Verse: 1},
		EndPosition:   entity.ReadingPosition{Surah: 114, Verse: 6},
	}

	scheduleRepo := &mockScheduleRepo{
		findByIDFn: func(ctx context.Context, id string) (entity.PlanSchedule, bool, error) {
			return schedule, true, nil
		},
	}

	var updatedPlanID string
	var updatedPlanStatus entity.PlanStatus
	mockTx := &mockTx{}
	mockKtx := &mockKhatamTx{
		createSessionFn: func(ctx context.Context, session entity.ReadingSession) (entity.ReadingSession, error) {
			return session, nil
		},
		updateStatusFn: func(ctx context.Context, id string, status entity.ScheduleStatus) error {
			return nil
		},
		updatePlanFn: func(ctx context.Context, id string, status entity.PlanStatus) error {
			updatedPlanID = id
			updatedPlanStatus = status
			return nil
		},
	}

	svc := New(nil, scheduleRepo, nil, &mockTxBeginner{
		beginTxFn: func(ctx context.Context) (database.Tx, error) {
			return mockTx, nil
		},
	}, nil)
	svc.newTx = func(tx database.Tx) repository.KhatamTx {
		return mockKtx
	}

	result, err := svc.CompleteSchedule(context.Background(), CompleteScheduleInput{
		ReadingSource:   "app",
		ScheduleID:      "sch-last",
		UserID:          "user-1",
		EndPosition:     entity.ReadingPosition{Surah: 114, Verse: 6},
		EndedAt:         time.Now(),
		DurationSeconds: 300,
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if updatedPlanID != "plan-1" || updatedPlanStatus != entity.PlanStatusCompleted {
		t.Errorf("expected plan-1 to be marked completed, got plan '%s' with status '%s'", updatedPlanID, updatedPlanStatus)
	}

	if !result.IsPlanCompleted {
		t.Error("expected result isPlanCompleted to be true")
	}
}

func TestCompleteSchedule_PlanStatsIncludeClosingSession(t *testing.T) {
	schedule := entity.PlanSchedule{
		ID:            "sch-last",
		PlanID:        "plan-1",
		DayNumber:     30,
		StartPosition: entity.ReadingPosition{Surah: 114, Verse: 1},
		EndPosition:   entity.ReadingPosition{Surah: 114, Verse: 6},
	}
	plan := entity.KhatamPlan{ID: "plan-1", UserID: "user-1", Status: entity.PlanStatusActive}
	oldDuration := 600
	oldSession := entity.ReadingSession{ID: "session-old", DurationSeconds: &oldDuration}
	var totalReadingSeconds int

	planRepo := &mockPlanRepo{
		findByIDFn: func(context.Context, string) (entity.KhatamPlan, bool, error) {
			return plan, true, nil
		},
	}
	scheduleRepo := &mockScheduleRepo{
		findByIDFn: func(context.Context, string) (entity.PlanSchedule, bool, error) {
			return schedule, true, nil
		},
		getProgressStatsFn: func(context.Context, string) (int, int, error) {
			return 30, 29, nil
		},
	}
	sessionRepo := &mockSessionRepo{
		findByScheduleIDFn: func(context.Context, string) ([]entity.ReadingSession, error) {
			return nil, nil
		},
		findByPlanIDFn: func(context.Context, string) ([]entity.ReadingSession, error) {
			return []entity.ReadingSession{oldSession}, nil
		},
	}
	mockKtx := &mockKhatamTx{
		createSessionFn: func(_ context.Context, session entity.ReadingSession) (entity.ReadingSession, error) {
			return session, nil
		},
		updateStatusFn: func(context.Context, string, entity.ScheduleStatus) error { return nil },
		updatePlanFn:   func(context.Context, string, entity.PlanStatus) error { return nil },
	}
	mockKtx.completePlanWithStatsFn = func(_ context.Context, _, _ string, _ time.Time, totalSeconds, _ int) error {
		totalReadingSeconds = totalSeconds
		return nil
	}
	svc := New(planRepo, scheduleRepo, sessionRepo, &mockTxBeginner{}, nil)
	svc.newTx = func(database.Tx) repository.KhatamTx { return mockKtx }

	_, err := svc.CompleteSchedule(context.Background(), CompleteScheduleInput{
		ReadingSource:   "app",
		ScheduleID:      "sch-last",
		UserID:          "user-1",
		EndPosition:     entity.ReadingPosition{Surah: 114, Verse: 6},
		EndedAt:         time.Now(),
		DurationSeconds: 300,
	})
	if err != nil {
		t.Fatalf("unexpected completion error: %v", err)
	}
	if totalReadingSeconds != 900 {
		t.Fatalf("expected prior 600 seconds plus closing 300 seconds, got %d", totalReadingSeconds)
	}
}

// TestCompleteSchedule_PassesStartPositionToTheRecorder pins that the plan's
// starting position — the fact the wording needs to tell a whole-Quran khatam
// from a partway one — reaches the recorder untouched. The plan began at An-Nas,
// so a regression that dropped or zeroed the start would show up here.
func TestCompleteSchedule_PassesStartPositionToTheRecorder(t *testing.T) {
	schedule := entity.PlanSchedule{
		ID:            "sch-last",
		PlanID:        "plan-1",
		DayNumber:     30,
		StartPosition: entity.ReadingPosition{Surah: 114, Verse: 1},
		EndPosition:   entity.ReadingPosition{Surah: 114, Verse: 6},
	}
	start := entity.ReadingPosition{Surah: 114, Verse: 1, SurahNameID: "An-Nas"}
	plan := entity.KhatamPlan{ID: "plan-1", UserID: "user-1", Status: entity.PlanStatusActive, StartPosition: start}

	recorder := &fakeAchievementRecorder{}

	planRepo := &mockPlanRepo{
		findByIDFn: func(context.Context, string) (entity.KhatamPlan, bool, error) {
			return plan, true, nil
		},
	}
	scheduleRepo := &mockScheduleRepo{
		findByIDFn: func(context.Context, string) (entity.PlanSchedule, bool, error) {
			return schedule, true, nil
		},
		getProgressStatsFn: func(context.Context, string) (int, int, error) {
			return 30, 29, nil
		},
	}
	sessionRepo := &mockSessionRepo{
		findByScheduleIDFn: func(context.Context, string) ([]entity.ReadingSession, error) {
			return nil, nil
		},
		findByPlanIDFn: func(context.Context, string) ([]entity.ReadingSession, error) {
			return nil, nil
		},
	}
	mockKtx := &mockKhatamTx{
		createSessionFn: func(_ context.Context, session entity.ReadingSession) (entity.ReadingSession, error) {
			return session, nil
		},
		updateStatusFn: func(context.Context, string, entity.ScheduleStatus) error { return nil },
		updatePlanFn:   func(context.Context, string, entity.PlanStatus) error { return nil },
	}
	mockKtx.completePlanWithStatsFn = func(context.Context, string, string, time.Time, int, int) error {
		return nil
	}

	svc := New(planRepo, scheduleRepo, sessionRepo, &mockTxBeginner{}, nil)
	svc.newTx = func(database.Tx) repository.KhatamTx { return mockKtx }
	svc.WithAchievementRecorder(recorder)

	_, err := svc.CompleteSchedule(context.Background(), CompleteScheduleInput{
		ReadingSource:   "app",
		ScheduleID:      "sch-last",
		UserID:          "user-1",
		EndPosition:     entity.ReadingPosition{Surah: 114, Verse: 6},
		EndedAt:         time.Now(),
		DurationSeconds: 300,
	})
	if err != nil {
		t.Fatalf("unexpected completion error: %v", err)
	}

	if recorder.khatamCalls != 1 {
		t.Fatalf("expected exactly one khatam celebration, got %d", recorder.khatamCalls)
	}

	if recorder.khatamStart != start {
		t.Errorf("expected start %+v to reach the recorder, got %+v", start, recorder.khatamStart)
	}
}

func TestCompleteSchedule_Idempotency(t *testing.T) {
	redisStore := newMockRedisStore()
	redisStore.store["idempotency:req-duplicate"] = "1"

	schedule := entity.PlanSchedule{
		ID:            "sch-1",
		PlanID:        "plan-1",
		StartPosition: entity.ReadingPosition{Surah: 1, Verse: 1},
		EndPosition:   entity.ReadingPosition{Surah: 2, Verse: 25},
	}

	scheduleRepo := &mockScheduleRepo{
		findByIDFn: func(ctx context.Context, id string) (entity.PlanSchedule, bool, error) {
			return schedule, true, nil
		},
	}

	svc := New(nil, scheduleRepo, nil, nil, redisStore)

	reqID := "req-duplicate"
	result, err := svc.CompleteSchedule(context.Background(), CompleteScheduleInput{
		ReadingSource:   "app",
		ScheduleID:      "sch-1",
		UserID:          "user-1",
		EndPosition:     entity.ReadingPosition{Surah: 2, Verse: 25},
		EndedAt:         time.Now(),
		DurationSeconds: 300,
		RequestID:       &reqID,
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if result.ScheduleID != "sch-1" || result.Status != string(entity.ScheduleStatusCompleted) {
		t.Errorf("expected idempotent replay response with status completed, got %+v", result)
	}
}

func TestCompleteSchedule_NonUUIDRequestIDHandledGracefully(t *testing.T) {
	schedule := entity.PlanSchedule{
		ID:            "sch-1",
		PlanID:        "plan-1",
		DayNumber:     1,
		StartPosition: entity.ReadingPosition{Surah: 1, Verse: 1},
		EndPosition:   entity.ReadingPosition{Surah: 2, Verse: 25},
	}

	scheduleRepo := &mockScheduleRepo{
		findByIDFn: func(ctx context.Context, id string) (entity.PlanSchedule, bool, error) {
			return schedule, true, nil
		},
	}

	var savedSession entity.ReadingSession
	mockTx := &mockTx{}
	mockKtx := &mockKhatamTx{
		createSessionFn: func(ctx context.Context, session entity.ReadingSession) (entity.ReadingSession, error) {
			savedSession = session
			return session, nil
		},
		updateStatusFn: func(ctx context.Context, id string, status entity.ScheduleStatus) error {
			return nil
		},
	}

	txBeginner := &mockTxBeginner{
		beginTxFn: func(ctx context.Context) (database.Tx, error) {
			return mockTx, nil
		},
	}

	svc := New(nil, scheduleRepo, nil, txBeginner, nil)
	svc.newTx = func(tx database.Tx) repository.KhatamTx {
		return mockKtx
	}

	// 13-digit Unix millisecond timestamp like mobile sent
	reqID := "1789119030579"
	_, err := svc.CompleteSchedule(context.Background(), CompleteScheduleInput{
		ReadingSource:   "app",
		ScheduleID:      "sch-1",
		UserID:          "user-1",
		EndPosition:     entity.ReadingPosition{Surah: 2, Verse: 20},
		EndedAt:         time.Now(),
		DurationSeconds: 600,
		RequestID:       &reqID,
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if savedSession.RequestID == nil || *savedSession.RequestID == "" {
		t.Fatal("expected requestID to be resolved and saved")
	}

	// Must be valid UUID format
	if len(*savedSession.RequestID) != 36 {
		t.Errorf("expected 36-char UUID, got %s (len %d)", *savedSession.RequestID, len(*savedSession.RequestID))
	}
}

func TestCompleteSchedule_WithExistingSessions_ClosesRemainingRange(t *testing.T) {
	schedule := entity.PlanSchedule{
		ID:            "sch-1",
		PlanID:        "plan-1",
		DayNumber:     1,
		StartPosition: entity.ReadingPosition{Surah: 1, Verse: 1},
		EndPosition:   entity.ReadingPosition{Surah: 2, Verse: 56},
	}

	existingSession := entity.ReadingSession{
		ID:            "ses-1",
		ScheduleID:    "sch-1",
		StartPosition: entity.ReadingPosition{Surah: 1, Verse: 1},
		EndPosition:   &entity.ReadingPosition{Surah: 2, Verse: 25},
	}

	sessionRepo := &mockSessionRepo{
		findByScheduleIDFn: func(ctx context.Context, scheduleID string) ([]entity.ReadingSession, error) {
			return []entity.ReadingSession{existingSession}, nil
		},
	}

	scheduleRepo := &mockScheduleRepo{
		findByIDFn: func(ctx context.Context, id string) (entity.PlanSchedule, bool, error) {
			return schedule, true, nil
		},
	}

	var createdSession entity.ReadingSession
	mockTx := &mockTx{}
	mockKtx := &mockKhatamTx{
		createSessionFn: func(ctx context.Context, session entity.ReadingSession) (entity.ReadingSession, error) {
			createdSession = session
			return session, nil
		},
		updateStatusFn: func(ctx context.Context, id string, status entity.ScheduleStatus) error {
			return nil
		},
	}

	svc := New(nil, scheduleRepo, sessionRepo, &mockTxBeginner{
		beginTxFn: func(ctx context.Context) (database.Tx, error) {
			return mockTx, nil
		},
	}, nil)
	svc.newTx = func(tx database.Tx) repository.KhatamTx {
		return mockKtx
	}

	_, err := svc.CompleteSchedule(context.Background(), CompleteScheduleInput{
		ReadingSource:   "app",
		ScheduleID:      "sch-1",
		UserID:          "user-1",
		EndPosition:     entity.ReadingPosition{Surah: 2, Verse: 56},
		EndedAt:         time.Now(),
		DurationSeconds: 400,
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	// Closing session must start from verse 2:26 (next verse after session 1's end 2:25)
	if createdSession.StartPosition.Surah != 2 || createdSession.StartPosition.Verse != 26 {
		t.Errorf("expected closing session to start at 2:26, got %d:%d", createdSession.StartPosition.Surah, createdSession.StartPosition.Verse)
	}

	if createdSession.EndPosition == nil || createdSession.EndPosition.Surah != 2 || createdSession.EndPosition.Verse != 56 {
		t.Errorf("expected closing session end at 2:56, got %+v", createdSession.EndPosition)
	}
}

func TestTodaySchedule_WithSessionSummary(t *testing.T) {
	today := timeutil.Today()
	plan := entity.KhatamPlan{
		ID:     "plan-1",
		UserID: "user-1",
		Status: entity.PlanStatusActive,
	}

	schedule := entity.PlanSchedule{
		ID:            "sch-1",
		PlanID:        "plan-1",
		DayNumber:     1,
		ScheduledDate: today,
		StartPosition: entity.ReadingPosition{Surah: 1, Verse: 1},
		EndPosition:   entity.ReadingPosition{Surah: 2, Verse: 56},
	}

	dur := 600
	session := entity.ReadingSession{
		ID:              "ses-1",
		ScheduleID:      "sch-1",
		StartPosition:   entity.ReadingPosition{Surah: 1, Verse: 1},
		EndPosition:     &entity.ReadingPosition{Surah: 2, Verse: 25},
		DurationSeconds: &dur,
	}

	planRepo := &mockPlanRepo{
		findActiveFn: func(ctx context.Context, userID string) (entity.KhatamPlan, bool, error) {
			return plan, true, nil
		},
	}

	scheduleRepo := &mockScheduleRepo{
		findTodayFn: func(ctx context.Context, planID string, date time.Time) (entity.PlanSchedule, bool, error) {
			return schedule, true, nil
		},
	}

	sessionRepo := &mockSessionRepo{
		findByScheduleIDFn: func(ctx context.Context, scheduleID string) ([]entity.ReadingSession, error) {
			return []entity.ReadingSession{session}, nil
		},
	}

	svc := New(planRepo, scheduleRepo, sessionRepo, nil, nil)

	todaySch, err := svc.TodaySchedule(context.Background(), "user-1")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if todaySch.SessionSummary == nil {
		t.Fatal("expected sessionSummary to be present, got nil")
	}

	if todaySch.SessionSummary.SessionCount != 1 {
		t.Errorf("expected sessionCount 1, got %d", todaySch.SessionSummary.SessionCount)
	}

	if todaySch.SessionSummary.TotalDuration.Seconds != 600 {
		t.Errorf("expected totalDurationSeconds 600, got %d", todaySch.SessionSummary.TotalDuration.Seconds)
	}

	if todaySch.SessionSummary.LastReadPosition == nil || todaySch.SessionSummary.LastReadPosition.Verse != 25 {
		t.Errorf("expected lastReadPosition verse 25, got %+v", todaySch.SessionSummary.LastReadPosition)
	}
}

func TestSchedules_WithFilter(t *testing.T) {
	var capturedStatus string
	scheduleRepo := &mockScheduleRepo{
		markPastMissedFn: func(ctx context.Context, planID string, today time.Time) error {
			return nil
		},
		findPaginatedFn: func(ctx context.Context, planID string, limit, offset int, status string, fromDate *time.Time) ([]entity.PlanSchedule, int, error) {
			capturedStatus = status
			return []entity.PlanSchedule{}, 0, nil
		},
	}

	planRepo := &mockPlanRepo{
		findByIDFn: func(ctx context.Context, id string) (entity.KhatamPlan, bool, error) {
			return entity.KhatamPlan{ID: id, UserID: "user-1", Status: entity.PlanStatusActive}, true, nil
		},
	}

	svc := New(planRepo, scheduleRepo, nil, nil, nil)
	params := pagination.Params{Page: 1, Limit: 10}

	// Default / empty status -> "all"
	_, _, err := svc.Schedules(context.Background(), "plan-1", "user-1", params, "", "")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if capturedStatus != "all" {
		t.Errorf("expected status 'all', got '%s'", capturedStatus)
	}

	// Filter "upcoming"
	_, _, err = svc.Schedules(context.Background(), "plan-1", "user-1", params, "upcoming", "")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if capturedStatus != "upcoming" {
		t.Errorf("expected status 'upcoming', got '%s'", capturedStatus)
	}

	// Filter "completed"
	_, _, err = svc.Schedules(context.Background(), "plan-1", "user-1", params, "completed", "")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if capturedStatus != "completed" {
		t.Errorf("expected status 'completed', got '%s'", capturedStatus)
	}

	// Invalid filter
	_, _, err = svc.Schedules(context.Background(), "plan-1", "user-1", params, "invalid_status", "")
	if err == nil {
		t.Fatal("expected error for invalid status filter, got nil")
	}
}

// from=today hides the days already behind the reader and returns the rest of
// the journey up to the target date.
func TestSchedules_FromTodayCutsHistory(t *testing.T) {
	var capturedFrom *time.Time

	scheduleRepo := &mockScheduleRepo{
		markPastMissedFn: func(ctx context.Context, planID string, today time.Time) error {
			return nil
		},
		findPaginatedFn: func(ctx context.Context, planID string, limit, offset int, status string, fromDate *time.Time) ([]entity.PlanSchedule, int, error) {
			capturedFrom = fromDate
			return []entity.PlanSchedule{}, 0, nil
		},
	}

	planRepo := &mockPlanRepo{
		findByIDFn: func(ctx context.Context, id string) (entity.KhatamPlan, bool, error) {
			return entity.KhatamPlan{ID: id, UserID: "user-1", Status: entity.PlanStatusActive}, true, nil
		},
	}

	svc := New(planRepo, scheduleRepo, nil, nil, nil)
	params := pagination.Params{Page: 1, Limit: 10}

	t.Run("today forwards the current date", func(t *testing.T) {
		capturedFrom = nil

		if _, _, err := svc.Schedules(context.Background(), "plan-1", "user-1", params, "all", "today"); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}

		if capturedFrom == nil {
			t.Fatal("fromDate was not passed: history would not be cut")
		}

		want := timeutil.Today(context.Background()).Format("2006-01-02")
		if got := capturedFrom.Format("2006-01-02"); got != want {
			t.Errorf("fromDate = %s, want today (%s)", got, want)
		}
	})

	t.Run("empty leaves the whole plan visible", func(t *testing.T) {
		capturedFrom = nil

		if _, _, err := svc.Schedules(context.Background(), "plan-1", "user-1", params, "all", ""); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}

		if capturedFrom != nil {
			t.Errorf("fromDate = %s, want nil so existing clients are unaffected", capturedFrom.Format("2006-01-02"))
		}
	})

	t.Run("unknown value is rejected", func(t *testing.T) {
		if _, _, err := svc.Schedules(context.Background(), "plan-1", "user-1", params, "all", "yesterday"); err == nil {
			t.Fatal("expected error for unsupported from value, got nil")
		}
	})
}

// meta.totalItems adalah satu-satunya angka yang memberi mobile batas atas
// pagination "sisa hari": schedulesSummary di overview menghitung SELURUH plan,
// termasuk hari yang sudah lewat, jadi tidak bisa dipakai.
//
// Kontrak yang dikunci: total yang ditampilkan di meta harus berasal dari
// hitungan yang sudah tersaring from=today, bukan dari jumlah seluruh plan.
func TestSchedules_FromTodayTotalItemsCountsRemainingDays(t *testing.T) {
	const (
		allPlanDays   = 40
		remainingDays = 27
	)

	var countFrom *time.Time

	scheduleRepo := &mockScheduleRepo{
		markPastMissedFn: func(ctx context.Context, planID string, today time.Time) error {
			return nil
		},
		findPaginatedFn: func(ctx context.Context, planID string, limit, offset int, status string, fromDate *time.Time) ([]entity.PlanSchedule, int, error) {
			countFrom = fromDate

			// Repo meniru CountKhatamSchedulesByPlanID: filter ikut menentukan total.
			if fromDate == nil {
				return []entity.PlanSchedule{{ID: "sch-1", DayNumber: 1}}, allPlanDays, nil
			}

			return []entity.PlanSchedule{{ID: "sch-14", DayNumber: 14}}, remainingDays, nil
		},
	}

	planRepo := &mockPlanRepo{
		findByIDFn: func(ctx context.Context, id string) (entity.KhatamPlan, bool, error) {
			return entity.KhatamPlan{ID: id, UserID: "user-1", Status: entity.PlanStatusActive}, true, nil
		},
	}

	svc := New(planRepo, scheduleRepo, nil, nil, nil)
	params := pagination.Params{Page: 1, Limit: 10}

	t.Run("from=today menghitung sisa hari", func(t *testing.T) {
		countFrom = nil

		_, meta, err := svc.Schedules(context.Background(), "plan-1", "user-1", params, "all", "today")
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}

		if countFrom == nil {
			t.Fatal("fromDate nil: total akan menghitung seluruh plan, bukan sisa hari")
		}

		if meta.TotalItems != remainingDays {
			t.Errorf("totalItems = %d, want %d (sisa hari, bukan %d hari seluruh plan)",
				meta.TotalItems, remainingDays, allPlanDays)
		}

		// 27 sisa hari dengan limit 10 -> 3 halaman.
		if meta.TotalPages != 3 {
			t.Errorf("totalPages = %d, want 3", meta.TotalPages)
		}

		if !meta.HasNextPage {
			t.Error("hasNextPage = false, want true")
		}
	})

	t.Run("tanpa from menghitung seluruh plan", func(t *testing.T) {
		countFrom = nil

		_, meta, err := svc.Schedules(context.Background(), "plan-1", "user-1", params, "all", "")
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}

		if meta.TotalItems != allPlanDays {
			t.Errorf("totalItems = %d, want %d untuk tampilan tanpa filter", meta.TotalItems, allPlanDays)
		}
	})
}

func TestCompleteSchedule_WithReflection(t *testing.T) {
	schedule := entity.PlanSchedule{
		ID:            "sch-1",
		PlanID:        "plan-1",
		DayNumber:     1,
		ScheduledDate: time.Now().UTC(),
		StartPosition: entity.ReadingPosition{Surah: 1, Verse: 1},
		EndPosition:   entity.ReadingPosition{Surah: 1, Verse: 7},
	}

	plan := entity.KhatamPlan{
		ID:            "plan-1",
		UserID:        "user-1",
		StartPosition: entity.ReadingPosition{Surah: 1, Verse: 1},
		Status:        entity.PlanStatusActive,
	}

	planRepo := &mockPlanRepo{
		findByIDFn: func(ctx context.Context, id string) (entity.KhatamPlan, bool, error) {
			return plan, true, nil
		},
	}

	scheduleRepo := &mockScheduleRepo{
		findByIDFn: func(ctx context.Context, id string) (entity.PlanSchedule, bool, error) {
			return schedule, true, nil
		},
		getProgressStatsFn: func(ctx context.Context, planID string) (int, int, error) {
			return 30, 1, nil
		},
		findConsistencyFn: func(ctx context.Context, planID string) ([]entity.ScheduleConsistency, error) {
			return []entity.ScheduleConsistency{}, nil
		},
	}

	sessionRepo := &mockSessionRepo{
		findByScheduleIDFn: func(ctx context.Context, scheduleID string) ([]entity.ReadingSession, error) {
			return nil, nil
		},
	}

	mockTx := &mockTx{}
	mockKtx := &mockKhatamTx{
		createSessionFn: func(ctx context.Context, session entity.ReadingSession) (entity.ReadingSession, error) {
			return session, nil
		},
	}
	txBeginner := &mockTxBeginner{
		beginTxFn: func(ctx context.Context) (database.Tx, error) { return mockTx, nil },
	}
	svc := New(planRepo, scheduleRepo, sessionRepo, txBeginner, nil)
	svc.newTx = func(tx database.Tx) repository.KhatamTx { return mockKtx }

	iv := "sample-iv"
	result, err := svc.CompleteSchedule(context.Background(), CompleteScheduleInput{
		ReadingSource:   "app",
		ScheduleID:      "sch-1",
		UserID:          "user-1",
		EndPosition:     entity.ReadingPosition{Surah: 1, Verse: 7},
		EndedAt:         time.Now().UTC(),
		DurationSeconds: 120,
		Reflection: &entity.CreateReflectionInput{
			FeelingEmoji:     "🤲",
			FeelingLabel:     "Tenang & Bersyukur",
			EncryptedContent: "ciphertext-base64",
			EncryptionIv:     &iv,
		},
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if result.Reflection == nil {
		t.Fatal("expected non-nil result.Reflection")
	}
	if result.Reflection.FeelingEmoji != "🤲" {
		t.Errorf("expected feelingEmoji '🤲', got %s", result.Reflection.FeelingEmoji)
	}
	if result.Reflection.EncryptedContent != "ciphertext-base64" {
		t.Errorf("expected encryptedContent 'ciphertext-base64', got %s", result.Reflection.EncryptedContent)
	}
}

func TestCompleteSchedule_ActivityDateTimezoneAware(t *testing.T) {
	schedule := entity.PlanSchedule{
		ID:            "sch-tz",
		PlanID:        "plan-tz",
		DayNumber:     1,
		ScheduledDate: time.Date(2026, 9, 23, 0, 0, 0, 0, time.UTC),
		StartPosition: entity.ReadingPosition{Surah: 1, Verse: 1},
		EndPosition:   entity.ReadingPosition{Surah: 1, Verse: 7},
	}

	plan := entity.KhatamPlan{
		ID:            "plan-tz",
		UserID:        "user-tz",
		StartPosition: entity.ReadingPosition{Surah: 1, Verse: 1},
		Status:        entity.PlanStatusActive,
	}

	planRepo := &mockPlanRepo{
		findByIDFn: func(ctx context.Context, id string) (entity.KhatamPlan, bool, error) {
			return plan, true, nil
		},
	}
	scheduleRepo := &mockScheduleRepo{
		findByIDFn: func(ctx context.Context, id string) (entity.PlanSchedule, bool, error) {
			return schedule, true, nil
		},
		getProgressStatsFn: func(ctx context.Context, planID string) (int, int, error) {
			return 30, 1, nil
		},
		findConsistencyFn: func(ctx context.Context, planID string) ([]entity.ScheduleConsistency, error) {
			return []entity.ScheduleConsistency{}, nil
		},
	}

	var recordedRollupDate time.Time
	var recordedTargetMetDate time.Time
	mockTx := &mockTx{}
	mockKtx := &mockKhatamTx{
		createSessionFn: func(ctx context.Context, session entity.ReadingSession) (entity.ReadingSession, error) {
			return session, nil
		},
		recordRollupFn: func(ctx context.Context, userID string, activityDate time.Time, durationSeconds, pagesRead, versesRead int, windowKey string) error {
			recordedRollupDate = activityDate
			return nil
		},
		recordTargetMetFn: func(ctx context.Context, userID string, activityDate time.Time) error {
			recordedTargetMetDate = activityDate
			return nil
		},
	}

	txBeginner := &mockTxBeginner{
		beginTxFn: func(ctx context.Context) (database.Tx, error) {
			return mockTx, nil
		},
	}

	svc := New(planRepo, scheduleRepo, nil, txBeginner, nil)
	svc.newTx = func(tx database.Tx) repository.KhatamTx {
		return mockKtx
	}

	// 2026-09-23 22:30:00 UTC = 2026-09-24 05:30:00 WIB (Asia/Jakarta)
	endedAtUTC := time.Date(2026, 9, 23, 22, 30, 0, 0, time.UTC)
	_, err := svc.CompleteSchedule(context.Background(), CompleteScheduleInput{
		ReadingSource:   "app",
		ScheduleID:      "sch-tz",
		UserID:          "user-1",
		EndPosition:     entity.ReadingPosition{Surah: 1, Verse: 7},
		EndedAt:         endedAtUTC,
		DurationSeconds: 300,
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	expectedDate := time.Date(2026, 9, 24, 0, 0, 0, 0, time.UTC)
	if !recordedRollupDate.Equal(expectedDate) {
		t.Errorf("expected rollup date %v (WIB next day), got %v", expectedDate, recordedRollupDate)
	}
	if !recordedTargetMetDate.Equal(expectedDate) {
		t.Errorf("expected targetMet date %v (WIB next day), got %v", expectedDate, recordedTargetMetDate)
	}
}

// A failure to read the existing sessions must abort the completion. Falling
// back to the schedule start would record a closing session spanning verses the
// reader already finished (overlapping an existing session).
func TestCompleteSchedule_SessionLookupErrorFailsFast(t *testing.T) {
	schedule := entity.PlanSchedule{
		ID:            "sch-1",
		PlanID:        "plan-1",
		DayNumber:     1,
		StartPosition: entity.ReadingPosition{Surah: 1, Verse: 1},
		EndPosition:   entity.ReadingPosition{Surah: 2, Verse: 56},
	}

	scheduleRepo := &mockScheduleRepo{
		findByIDFn: func(ctx context.Context, id string) (entity.PlanSchedule, bool, error) {
			return schedule, true, nil
		},
	}
	sessionRepo := &mockSessionRepo{
		findByScheduleIDFn: func(ctx context.Context, scheduleID string) ([]entity.ReadingSession, error) {
			return nil, errors.New("db unavailable")
		},
	}

	var createdSession bool
	mockKtx := &mockKhatamTx{
		createSessionFn: func(ctx context.Context, session entity.ReadingSession) (entity.ReadingSession, error) {
			createdSession = true
			return session, nil
		},
		updateStatusFn: func(ctx context.Context, id string, status entity.ScheduleStatus) error {
			return nil
		},
	}

	svc := New(nil, scheduleRepo, sessionRepo, &mockTxBeginner{
		beginTxFn: func(ctx context.Context) (database.Tx, error) {
			return &mockTx{}, nil
		},
	}, nil)
	svc.newTx = func(tx database.Tx) repository.KhatamTx {
		return mockKtx
	}

	_, err := svc.CompleteSchedule(context.Background(), CompleteScheduleInput{
		ReadingSource:   "app",
		ScheduleID:      "sch-1",
		UserID:          "user-1",
		EndPosition:     entity.ReadingPosition{Surah: 2, Verse: 56},
		EndedAt:         time.Now(),
		DurationSeconds: 400,
	})
	if err == nil {
		t.Fatal("expected completion to fail when session lookup fails, got nil")
	}

	if createdSession {
		t.Error("expected no closing session to be written when session lookup fails")
	}
}

// A closing duration past a day means the client sent the wrong unit or clock.
// Reject it rather than writing a bogus row and inflating the daily rollup.
func TestCompleteSchedule_RejectsUnreasonableDuration(t *testing.T) {
	schedule := entity.PlanSchedule{
		ID:            "sch-1",
		PlanID:        "plan-1",
		DayNumber:     1,
		StartPosition: entity.ReadingPosition{Surah: 1, Verse: 1},
		EndPosition:   entity.ReadingPosition{Surah: 2, Verse: 56},
	}

	scheduleRepo := &mockScheduleRepo{
		findByIDFn: func(ctx context.Context, id string) (entity.PlanSchedule, bool, error) {
			return schedule, true, nil
		},
	}

	svc := New(nil, scheduleRepo, nil, nil, nil)

	_, err := svc.CompleteSchedule(context.Background(), CompleteScheduleInput{
		ReadingSource:   "app",
		ScheduleID:      "sch-1",
		UserID:          "user-1",
		EndPosition:     entity.ReadingPosition{Surah: 2, Verse: 56},
		EndedAt:         time.Now(),
		DurationSeconds: 25 * 60 * 60, // 25 hours
	})
	if err == nil {
		t.Fatal("expected error when durationSeconds exceeds 24 hours, got nil")
	}
}

// Klien boleh mengirim endPosition dengan surahNameId/surahNameArabic kosong —
// BE mengisinya dari metadata. Sesi penutup yang tersimpan harus punya nama
// surah yang benar di start maupun end, bukan string kosong.
func TestCompleteSchedule_EnrichesClientPositionNames(t *testing.T) {
	schedule := entity.PlanSchedule{
		ID:            "sch-1",
		PlanID:        "plan-1",
		DayNumber:     1,
		StartPosition: entity.ReadingPosition{Surah: 1, Verse: 1},
		EndPosition:   entity.ReadingPosition{Surah: 2, Verse: 56},
	}

	scheduleRepo := &mockScheduleRepo{
		findByIDFn: func(ctx context.Context, id string) (entity.PlanSchedule, bool, error) {
			return schedule, true, nil
		},
	}
	sessionRepo := &mockSessionRepo{
		findByScheduleIDFn: func(ctx context.Context, scheduleID string) ([]entity.ReadingSession, error) {
			return nil, nil
		},
	}

	var createdSession entity.ReadingSession
	mockKtx := &mockKhatamTx{
		createSessionFn: func(ctx context.Context, session entity.ReadingSession) (entity.ReadingSession, error) {
			createdSession = session
			return session, nil
		},
		updateStatusFn: func(ctx context.Context, id string, status entity.ScheduleStatus) error {
			return nil
		},
	}

	svc := New(nil, scheduleRepo, sessionRepo, &mockTxBeginner{
		beginTxFn: func(ctx context.Context) (database.Tx, error) {
			return &mockTx{}, nil
		},
	}, nil)
	svc.newTx = func(tx database.Tx) repository.KhatamTx {
		return mockKtx
	}

	_, err := svc.CompleteSchedule(context.Background(), CompleteScheduleInput{
		ReadingSource: "app",
		ScheduleID:    "sch-1",
		UserID:        "user-1",
		// Nama sengaja dikosongkan, meniru klien yang tak mengirimkannya.
		EndPosition:     entity.ReadingPosition{Surah: 2, Verse: 56},
		EndedAt:         time.Now(),
		DurationSeconds: 400,
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if createdSession.StartPosition.SurahNameID != "Al-Fatihah" {
		t.Errorf("start surahNameId = %q, mau Al-Fatihah", createdSession.StartPosition.SurahNameID)
	}
	if createdSession.EndPosition == nil || createdSession.EndPosition.SurahNameID != "Al-Baqarah" {
		t.Errorf("end surahNameId = %+v, mau Al-Baqarah", createdSession.EndPosition)
	}
	if createdSession.EndPosition == nil || createdSession.EndPosition.SurahNameArabic != "البقرة" {
		t.Errorf("end surahNameArabic = %+v, mau البقرة", createdSession.EndPosition)
	}
}
