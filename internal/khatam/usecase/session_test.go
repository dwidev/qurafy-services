package usecase

import (
	"context"
	"testing"
	"time"

	"qurafy-services/internal/khatam/entity"
	"qurafy-services/internal/khatam/repository"
	"qurafy-services/pkg/database"
)

func TestCreateSession_Success(t *testing.T) {
	schedule := entity.PlanSchedule{
		ID:            "sch-1",
		PlanID:        "plan-1",
		DayNumber:     1,
		StartPosition: entity.ReadingPosition{Surah: 1, Verse: 1},
		EndPosition:   entity.ReadingPosition{Surah: 2, Verse: 50},
	}

	var savedSession entity.ReadingSession
	sessionRepo := &mockSessionRepo{
		findByScheduleIDFn: func(ctx context.Context, scheduleID string) ([]entity.ReadingSession, error) {
			return nil, nil
		},
		createFn: func(ctx context.Context, session entity.ReadingSession) (entity.ReadingSession, error) {
			savedSession = session
			savedSession.CreatedAt = time.Now()
			return savedSession, nil
		},
	}

	scheduleRepo := &mockScheduleRepo{
		findByIDFn: func(ctx context.Context, id string) (entity.PlanSchedule, bool, error) {
			return schedule, true, nil
		},
	}

	svc := New(nil, scheduleRepo, sessionRepo, nil, nil)

	startedAt := time.Now().Add(-10 * time.Minute)
	endedAt := time.Now()
	duration := 600

	result, err := svc.CreateSession(context.Background(), CreateSessionInput{
		ReadingSource:   "app",
		ScheduleID:      "sch-1",
		UserID:          "user-1",
		StartPosition:   entity.ReadingPosition{Surah: 1, Verse: 1},
		EndPosition:     &entity.ReadingPosition{Surah: 2, Verse: 20},
		StartedAt:       startedAt,
		EndedAt:         &endedAt,
		DurationSeconds: &duration,
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if result.SessionNumber != 1 {
		t.Errorf("expected sessionNumber 1, got %d", result.SessionNumber)
	}

	if result.Duration.Seconds != 600 || result.Duration.Minutes != 10 {
		t.Errorf("expected duration 600s/10min, got %+v", result.Duration)
	}

	if result.StartPosition.SurahNameID != "Al-Fatihah" {
		t.Errorf("expected startPosition surahNameId Al-Fatihah, got %s", result.StartPosition.SurahNameID)
	}
	if result.StartPosition.SurahNameArabic != "الفاتحة" {
		t.Errorf("expected startPosition surahNameArabic الفاتحة, got %s", result.StartPosition.SurahNameArabic)
	}

	if result.EndPosition == nil || result.EndPosition.SurahNameID != "Al-Baqarah" {
		t.Errorf("expected endPosition surahNameId Al-Baqarah, got %+v", result.EndPosition)
	}

	if result.SessionSummary == nil {
		t.Fatal("expected sessionSummary after saving, got nil")
	}
	if result.SessionSummary.SessionCount != 1 {
		t.Errorf("expected sessionCount 1, got %d", result.SessionSummary.SessionCount)
	}
	if result.SessionSummary.LastReadPosition == nil || result.SessionSummary.LastReadPosition.Verse != 20 {
		t.Errorf("expected lastReadPosition 2:20, got %+v", result.SessionSummary.LastReadPosition)
	}
	if result.SessionSummary.ResumePosition == nil ||
		result.SessionSummary.ResumePosition.Surah != 2 ||
		result.SessionSummary.ResumePosition.Verse != 21 {
		t.Errorf("expected resumePosition 2:21, got %+v", result.SessionSummary.ResumePosition)
	}
}

func TestCreateSession_HardBoundaryValidation(t *testing.T) {
	schedule := entity.PlanSchedule{
		ID:            "sch-1",
		PlanID:        "plan-1",
		DayNumber:     1,
		StartPosition: entity.ReadingPosition{Surah: 2, Verse: 1},
		EndPosition:   entity.ReadingPosition{Surah: 2, Verse: 50},
	}

	scheduleRepo := &mockScheduleRepo{
		findByIDFn: func(ctx context.Context, id string) (entity.PlanSchedule, bool, error) {
			return schedule, true, nil
		},
	}

	sessionRepo := &mockSessionRepo{}
	svc := New(nil, scheduleRepo, sessionRepo, nil, nil)

	// 1. StartPosition before schedule boundary (1:1 is before 2:1)
	_, err := svc.CreateSession(context.Background(), CreateSessionInput{
		ReadingSource: "app",
		ScheduleID:    "sch-1",
		UserID:        "user-1",
		StartPosition: entity.ReadingPosition{Surah: 1, Verse: 1},
		StartedAt:     time.Now(),
	})
	if err == nil {
		t.Error("expected error for startPosition before schedule boundary, got nil")
	}

	// 2. EndPosition after schedule boundary (2:60 is after 2:50)
	_, err = svc.CreateSession(context.Background(), CreateSessionInput{
		ReadingSource: "app",
		ScheduleID:    "sch-1",
		UserID:        "user-1",
		StartPosition: entity.ReadingPosition{Surah: 2, Verse: 10},
		EndPosition:   &entity.ReadingPosition{Surah: 2, Verse: 60},
		StartedAt:     time.Now(),
	})
	if err == nil {
		t.Error("expected error for endPosition after schedule boundary, got nil")
	}

	// 3a. EndPosition equal to StartPosition
	_, err = svc.CreateSession(context.Background(), CreateSessionInput{
		ReadingSource: "app",
		ScheduleID:    "sch-1",
		UserID:        "user-1",
		StartPosition: entity.ReadingPosition{Surah: 2, Verse: 20},
		EndPosition:   &entity.ReadingPosition{Surah: 2, Verse: 20},
		StartedAt:     time.Now(),
	})
	if err == nil {
		t.Error("expected error for endPosition == startPosition, got nil")
	}

	// 3b. EndPosition before StartPosition
	_, err = svc.CreateSession(context.Background(), CreateSessionInput{
		ReadingSource: "app",
		ScheduleID:    "sch-1",
		UserID:        "user-1",
		StartPosition: entity.ReadingPosition{Surah: 2, Verse: 20},
		EndPosition:   &entity.ReadingPosition{Surah: 2, Verse: 10},
		StartedAt:     time.Now(),
	})
	if err == nil {
		t.Error("expected error for endPosition < startPosition, got nil")
	}
}

func TestCreateSession_ContinuityValidation(t *testing.T) {
	schedule := entity.PlanSchedule{
		ID:            "sch-1",
		PlanID:        "plan-1",
		DayNumber:     1,
		StartPosition: entity.ReadingPosition{Surah: 1, Verse: 1},
		EndPosition:   entity.ReadingPosition{Surah: 2, Verse: 50},
	}

	existingSession := entity.ReadingSession{
		ID:            "ses-1",
		ScheduleID:    "sch-1",
		StartPosition: entity.ReadingPosition{Surah: 1, Verse: 1},
		EndPosition:   &entity.ReadingPosition{Surah: 2, Verse: 10},
	}

	scheduleRepo := &mockScheduleRepo{
		findByIDFn: func(ctx context.Context, id string) (entity.PlanSchedule, bool, error) {
			return schedule, true, nil
		},
	}

	sessionRepo := &mockSessionRepo{
		findByScheduleIDFn: func(ctx context.Context, scheduleID string) ([]entity.ReadingSession, error) {
			return []entity.ReadingSession{existingSession}, nil
		},
		createFn: func(ctx context.Context, s entity.ReadingSession) (entity.ReadingSession, error) {
			s.CreatedAt = time.Now()
			return s, nil
		},
	}

	svc := New(nil, scheduleRepo, sessionRepo, nil, nil)

	// Attempt to start session 2 at 2:10 (same verse as end of session 1) -> invalid continuity
	_, err := svc.CreateSession(context.Background(), CreateSessionInput{
		ReadingSource: "app",
		ScheduleID:    "sch-1",
		UserID:        "user-1",
		StartPosition: entity.ReadingPosition{Surah: 2, Verse: 10},
		EndPosition:   &entity.ReadingPosition{Surah: 2, Verse: 20},
		StartedAt:     time.Now(),
	})
	if err == nil {
		t.Fatal("expected continuity validation error when startPosition <= last session endPosition")
	}

	// Attempt to start session 2 at 2:11 (next verse after 2:10) -> valid.
	// A saved session must last at least a minute, so the fixture carries 2m.
	validDuration := 120
	result, err := svc.CreateSession(context.Background(), CreateSessionInput{
		ReadingSource:   "app",
		ScheduleID:      "sch-1",
		UserID:          "user-1",
		StartPosition:   entity.ReadingPosition{Surah: 2, Verse: 11},
		EndPosition:     &entity.ReadingPosition{Surah: 2, Verse: 20},
		StartedAt:       time.Now(),
		DurationSeconds: &validDuration,
	})
	if err != nil {
		t.Fatalf("unexpected error for valid continuity: %v", err)
	}

	if result.SessionNumber != 2 {
		t.Errorf("expected sessionNumber 2, got %d", result.SessionNumber)
	}
}

func TestGetSessionHistory_Success(t *testing.T) {
	schedule := entity.PlanSchedule{
		ID:            "sch-1",
		PlanID:        "plan-1",
		DayNumber:     1,
		StartPosition: entity.ReadingPosition{Surah: 1, Verse: 1},
		EndPosition:   entity.ReadingPosition{Surah: 2, Verse: 50},
	}

	dur1 := 600
	dur2 := 480
	started1 := time.Now().Add(-2 * time.Hour)
	ended1 := started1.Add(10 * time.Minute)
	started2 := time.Now().Add(-1 * time.Hour)
	ended2 := started2.Add(8 * time.Minute)

	sessions := []entity.ReadingSession{
		{
			ID:              "ses-1",
			ScheduleID:      "sch-1",
			StartPosition:   entity.ReadingPosition{Surah: 1, Verse: 1},
			EndPosition:     &entity.ReadingPosition{Surah: 2, Verse: 10},
			StartedAt:       started1,
			EndedAt:         &ended1,
			DurationSeconds: &dur1,
		},
		{
			ID:              "ses-2",
			ScheduleID:      "sch-1",
			StartPosition:   entity.ReadingPosition{Surah: 2, Verse: 11},
			EndPosition:     &entity.ReadingPosition{Surah: 2, Verse: 25},
			StartedAt:       started2,
			EndedAt:         &ended2,
			DurationSeconds: &dur2,
		},
	}

	scheduleRepo := &mockScheduleRepo{
		findByIDFn: func(ctx context.Context, id string) (entity.PlanSchedule, bool, error) {
			return schedule, true, nil
		},
	}

	sessionRepo := &mockSessionRepo{
		findByScheduleIDFn: func(ctx context.Context, scheduleID string) ([]entity.ReadingSession, error) {
			return sessions, nil
		},
	}

	svc := New(nil, scheduleRepo, sessionRepo, nil, nil)

	history, err := svc.GetSessionHistory(context.Background(), "sch-1", "user-1")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if history.ScheduleID != "sch-1" {
		t.Errorf("expected scheduleID 'sch-1', got '%s'", history.ScheduleID)
	}

	if history.TotalSessions != 2 {
		t.Errorf("expected totalSessions 2, got %d", history.TotalSessions)
	}

	if history.TotalDuration.Seconds != 1080 {
		t.Errorf("expected totalDurationSeconds 1080, got %d", history.TotalDuration.Seconds)
	}

	if len(history.Sessions) != 2 {
		t.Fatalf("expected 2 session items, got %d", len(history.Sessions))
	}

	if history.SessionSummary == nil {
		t.Fatal("expected sessionSummary in history, got nil")
	}
	if history.SessionSummary.SessionCount != 2 {
		t.Errorf("expected sessionSummary sessionCount 2, got %d", history.SessionSummary.SessionCount)
	}
	if history.SessionSummary.ResumePosition == nil ||
		history.SessionSummary.ResumePosition.Surah != 2 ||
		history.SessionSummary.ResumePosition.Verse != 26 {
		t.Errorf("expected resumePosition 2:26, got %+v", history.SessionSummary.ResumePosition)
	}

	if history.Sessions[0].SessionNumber != 1 || history.Sessions[1].SessionNumber != 2 {
		t.Errorf("expected session numbers (1, 2), got (%d, %d)", history.Sessions[0].SessionNumber, history.Sessions[1].SessionNumber)
	}
}

func TestCreateSession_MaxLimitExceeded(t *testing.T) {
	schedule := entity.PlanSchedule{
		ID:            "sch-1",
		PlanID:        "plan-1",
		DayNumber:     1,
		StartPosition: entity.ReadingPosition{Surah: 1, Verse: 1},
		EndPosition:   entity.ReadingPosition{Surah: 2, Verse: 100},
	}

	existingSessions := make([]entity.ReadingSession, MaxSessionsPerSchedule)
	for i := 0; i < MaxSessionsPerSchedule; i++ {
		existingSessions[i] = entity.ReadingSession{
			ID:         "ses-existing",
			ScheduleID: "sch-1",
		}
	}

	scheduleRepo := &mockScheduleRepo{
		findByIDFn: func(ctx context.Context, id string) (entity.PlanSchedule, bool, error) {
			return schedule, true, nil
		},
	}
	sessionRepo := &mockSessionRepo{
		findByScheduleIDFn: func(ctx context.Context, scheduleID string) ([]entity.ReadingSession, error) {
			return existingSessions, nil
		},
	}

	svc := New(nil, scheduleRepo, sessionRepo, nil, nil)
	_, err := svc.CreateSession(context.Background(), CreateSessionInput{
		ReadingSource: "app",
		ScheduleID:    "sch-1",
		UserID:        "user-1",
		StartPosition: entity.ReadingPosition{Surah: 1, Verse: 1},
	})
	if err == nil {
		t.Fatal("expected error when exceeding max sessions limit, got nil")
	}
}

func TestCreateSession_ActivityDateTimezoneAware(t *testing.T) {
	schedule := entity.PlanSchedule{
		ID:            "sch-tz",
		PlanID:        "plan-tz",
		DayNumber:     1,
		ScheduledDate: time.Date(2026, 9, 23, 0, 0, 0, 0, time.UTC),
		StartPosition: entity.ReadingPosition{Surah: 1, Verse: 1},
		EndPosition:   entity.ReadingPosition{Surah: 2, Verse: 50},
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
	}

	sessionRepo := &mockSessionRepo{
		findByScheduleIDFn: func(ctx context.Context, scheduleID string) ([]entity.ReadingSession, error) {
			return nil, nil
		},
	}

	var recordedRollupDate time.Time
	mockTx := &mockTx{}
	mockKtx := &mockKhatamTx{
		createSessionFn: func(ctx context.Context, session entity.ReadingSession) (entity.ReadingSession, error) {
			return session, nil
		},
		recordRollupFn: func(ctx context.Context, userID string, activityDate time.Time, durationSeconds, pagesRead, versesRead int, windowKey string) error {
			recordedRollupDate = activityDate
			return nil
		},
	}

	txBeginner := &mockTxBeginner{
		beginTxFn: func(ctx context.Context) (database.Tx, error) {
			return mockTx, nil
		},
	}

	svc := New(planRepo, scheduleRepo, sessionRepo, txBeginner, nil)
	svc.newTx = func(tx database.Tx) repository.KhatamTx {
		return mockKtx
	}

	// 2026-09-23 23:15:00 UTC = 2026-09-24 06:15:00 WIB
	startedAtUTC := time.Date(2026, 9, 23, 23, 15, 0, 0, time.UTC)
	endedAtUTC := startedAtUTC.Add(10 * time.Minute)
	duration := 600

	_, err := svc.CreateSession(context.Background(), CreateSessionInput{
		ReadingSource:   "app",
		ScheduleID:      "sch-tz",
		UserID:          "user-1",
		StartPosition:   entity.ReadingPosition{Surah: 1, Verse: 1},
		EndPosition:     &entity.ReadingPosition{Surah: 1, Verse: 7},
		StartedAt:       startedAtUTC,
		EndedAt:         &endedAtUTC,
		DurationSeconds: &duration,
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	expectedDate := time.Date(2026, 9, 24, 0, 0, 0, 0, time.UTC)
	if !recordedRollupDate.Equal(expectedDate) {
		t.Errorf("expected rollup date %v (WIB next day), got %v", expectedDate, recordedRollupDate)
	}
}

// A reversed interval (endedAt before startedAt) is a client clock/pairing bug.
// It must be rejected rather than silently collapsed to a zero-second session.
func TestCreateSession_RejectsEndedAtBeforeStartedAt(t *testing.T) {
	schedule := entity.PlanSchedule{
		ID:            "sch-1",
		PlanID:        "plan-1",
		DayNumber:     1,
		StartPosition: entity.ReadingPosition{Surah: 1, Verse: 1},
		EndPosition:   entity.ReadingPosition{Surah: 2, Verse: 50},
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
	svc := New(nil, scheduleRepo, sessionRepo, nil, nil)

	startedAt := time.Now()
	endedAt := startedAt.Add(-30 * time.Second)

	_, err := svc.CreateSession(context.Background(), CreateSessionInput{
		ReadingSource: "app",
		ScheduleID:    "sch-1",
		UserID:        "user-1",
		StartPosition: entity.ReadingPosition{Surah: 1, Verse: 1},
		EndPosition:   &entity.ReadingPosition{Surah: 1, Verse: 7},
		StartedAt:     startedAt,
		EndedAt:       &endedAt,
	})
	if err == nil {
		t.Fatal("expected error when endedAt is before startedAt, got nil")
	}
}

// A duration beyond a day cannot be a real reading session — it means the
// payload carried the wrong unit or clock. Reject it instead of inflating the
// daily analytics rollup.
func TestCreateSession_RejectsUnreasonableDuration(t *testing.T) {
	schedule := entity.PlanSchedule{
		ID:            "sch-1",
		PlanID:        "plan-1",
		DayNumber:     1,
		StartPosition: entity.ReadingPosition{Surah: 1, Verse: 1},
		EndPosition:   entity.ReadingPosition{Surah: 2, Verse: 50},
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
	svc := New(nil, scheduleRepo, sessionRepo, nil, nil)

	duration := 25 * 60 * 60 // 25 hours

	_, err := svc.CreateSession(context.Background(), CreateSessionInput{
		ReadingSource:   "app",
		ScheduleID:      "sch-1",
		UserID:          "user-1",
		StartPosition:   entity.ReadingPosition{Surah: 1, Verse: 1},
		EndPosition:     &entity.ReadingPosition{Surah: 1, Verse: 7},
		StartedAt:       time.Now().Add(-25 * time.Hour),
		DurationSeconds: &duration,
	})
	if err == nil {
		t.Fatal("expected error when durationSeconds exceeds 24 hours, got nil")
	}
}

// Klien boleh mengirim startPosition/endPosition dengan surahNameId dan
// surahNameArabic kosong — BE mengisinya dari metadata sebelum menyimpan. Yang
// tersimpan harus nama surah yang benar, bukan string kosong.
func TestCreateSession_EnrichesClientPositionNames(t *testing.T) {
	schedule := entity.PlanSchedule{
		ID:            "sch-1",
		PlanID:        "plan-1",
		DayNumber:     1,
		StartPosition: entity.ReadingPosition{Surah: 1, Verse: 1},
		EndPosition:   entity.ReadingPosition{Surah: 2, Verse: 50},
	}

	var savedSession entity.ReadingSession
	sessionRepo := &mockSessionRepo{
		findByScheduleIDFn: func(ctx context.Context, scheduleID string) ([]entity.ReadingSession, error) {
			return nil, nil
		},
		createFn: func(ctx context.Context, session entity.ReadingSession) (entity.ReadingSession, error) {
			savedSession = session
			savedSession.CreatedAt = time.Now()
			return savedSession, nil
		},
	}
	scheduleRepo := &mockScheduleRepo{
		findByIDFn: func(ctx context.Context, id string) (entity.PlanSchedule, bool, error) {
			return schedule, true, nil
		},
	}

	svc := New(nil, scheduleRepo, sessionRepo, nil, nil)

	// Nama sengaja dikosongkan, meniru klien yang tak mengirimkannya.
	validDuration := 120
	_, err := svc.CreateSession(context.Background(), CreateSessionInput{
		ReadingSource:   "app",
		ScheduleID:      "sch-1",
		UserID:          "user-1",
		StartPosition:   entity.ReadingPosition{Surah: 1, Verse: 1},
		EndPosition:     &entity.ReadingPosition{Surah: 2, Verse: 20},
		StartedAt:       time.Now(),
		DurationSeconds: &validDuration,
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if savedSession.StartPosition.SurahNameID != "Al-Fatihah" {
		t.Errorf("start surahNameId = %q, mau Al-Fatihah", savedSession.StartPosition.SurahNameID)
	}
	if savedSession.StartPosition.SurahNameArabic != "الفاتحة" {
		t.Errorf("start surahNameArabic = %q, mau الفاتحة", savedSession.StartPosition.SurahNameArabic)
	}
	if savedSession.EndPosition == nil || savedSession.EndPosition.SurahNameID != "Al-Baqarah" {
		t.Errorf("end surahNameId = %+v, mau Al-Baqarah", savedSession.EndPosition)
	}
	if savedSession.EndPosition == nil || savedSession.EndPosition.SurahNameArabic != "البقرة" {
		t.Errorf("end surahNameArabic = %+v, mau البقرة", savedSession.EndPosition)
	}
}
