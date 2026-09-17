package usecase

import (
	"context"
	"testing"
	"time"

	"qurafy-services/internal/khatam/entity"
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
		ScheduleID:      "sch-1",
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

	if result.DurationSeconds != 600 {
		t.Errorf("expected durationSeconds 600, got %d", result.DurationSeconds)
	}

	if result.StartPosition.SurahName != "Al-Fatihah" {
		t.Errorf("expected startPosition surahName Al-Fatihah, got %s", result.StartPosition.SurahName)
	}

	if result.EndPosition == nil || result.EndPosition.SurahName != "Al-Baqarah" {
		t.Errorf("expected endPosition surahName Al-Baqarah, got %+v", result.EndPosition)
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
		ScheduleID:    "sch-1",
		StartPosition: entity.ReadingPosition{Surah: 1, Verse: 1},
		StartedAt:     time.Now(),
	})
	if err == nil {
		t.Error("expected error for startPosition before schedule boundary, got nil")
	}

	// 2. EndPosition after schedule boundary (2:60 is after 2:50)
	_, err = svc.CreateSession(context.Background(), CreateSessionInput{
		ScheduleID:    "sch-1",
		StartPosition: entity.ReadingPosition{Surah: 2, Verse: 10},
		EndPosition:   &entity.ReadingPosition{Surah: 2, Verse: 60},
		StartedAt:     time.Now(),
	})
	if err == nil {
		t.Error("expected error for endPosition after schedule boundary, got nil")
	}

	// 3a. EndPosition equal to StartPosition
	_, err = svc.CreateSession(context.Background(), CreateSessionInput{
		ScheduleID:    "sch-1",
		StartPosition: entity.ReadingPosition{Surah: 2, Verse: 20},
		EndPosition:   &entity.ReadingPosition{Surah: 2, Verse: 20},
		StartedAt:     time.Now(),
	})
	if err == nil {
		t.Error("expected error for endPosition == startPosition, got nil")
	}

	// 3b. EndPosition before StartPosition
	_, err = svc.CreateSession(context.Background(), CreateSessionInput{
		ScheduleID:    "sch-1",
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
		ScheduleID:    "sch-1",
		StartPosition: entity.ReadingPosition{Surah: 2, Verse: 10},
		EndPosition:   &entity.ReadingPosition{Surah: 2, Verse: 20},
		StartedAt:     time.Now(),
	})
	if err == nil {
		t.Fatal("expected continuity validation error when startPosition <= last session endPosition")
	}

	// Attempt to start session 2 at 2:11 (next verse after 2:10) -> valid
	result, err := svc.CreateSession(context.Background(), CreateSessionInput{
		ScheduleID:    "sch-1",
		StartPosition: entity.ReadingPosition{Surah: 2, Verse: 11},
		EndPosition:   &entity.ReadingPosition{Surah: 2, Verse: 20},
		StartedAt:     time.Now(),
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

	history, err := svc.GetSessionHistory(context.Background(), "sch-1")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if history.ScheduleID != "sch-1" {
		t.Errorf("expected scheduleID 'sch-1', got '%s'", history.ScheduleID)
	}

	if history.TotalSessions != 2 {
		t.Errorf("expected totalSessions 2, got %d", history.TotalSessions)
	}

	if history.TotalDurationSeconds != 1080 {
		t.Errorf("expected totalDurationSeconds 1080, got %d", history.TotalDurationSeconds)
	}

	if len(history.Sessions) != 2 {
		t.Fatalf("expected 2 session items, got %d", len(history.Sessions))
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
		ScheduleID:    "sch-1",
		StartPosition: entity.ReadingPosition{Surah: 1, Verse: 1},
	})
	if err == nil {
		t.Fatal("expected error when exceeding max sessions limit, got nil")
	}
}
