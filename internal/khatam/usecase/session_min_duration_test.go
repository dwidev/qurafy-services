package usecase

import (
	"context"
	"testing"
	"time"

	"qurafy-services/internal/khatam/entity"
	"qurafy-services/pkg/apperror"
)

// minDurationFixture builds a service whose schedule accepts a read from 1:1 to
// 1:2, counting how many sessions actually reached the store.
func minDurationFixture() (Service, *int) {
	stored := 0

	schedule := entity.PlanSchedule{
		ID:            "sch-1",
		PlanID:        "plan-1",
		StartPosition: entity.ReadingPosition{Surah: 1, Verse: 1},
		EndPosition:   entity.ReadingPosition{Surah: 1, Verse: 7},
	}

	scheduleRepo := &mockScheduleRepo{
		findByIDFn: func(context.Context, string) (entity.PlanSchedule, bool, error) {
			return schedule, true, nil
		},
	}
	sessionRepo := &mockSessionRepo{
		findByScheduleIDFn: func(context.Context, string) ([]entity.ReadingSession, error) {
			return nil, nil
		},
		createFn: func(_ context.Context, session entity.ReadingSession) (entity.ReadingSession, error) {
			stored++

			return session, nil
		},
	}

	return *New(nil, scheduleRepo, sessionRepo, nil, nil), &stored
}

// TestCreateSession_RejectsSubMinuteDuration locks the one-minute floor.
//
// A session shorter than a minute is not a reading session: it still marks the
// day as active, yet shows as "0 menit" everywhere. The boundary is exact, so
// 59 seconds is rejected and 60 is kept — an off-by-one here would either let a
// zero-minute row through or throw away a legitimate minute.
func TestCreateSession_RejectsSubMinuteDuration(t *testing.T) {
	svc, stored := minDurationFixture()

	seconds := 59
	_, err := svc.CreateSession(context.Background(), CreateSessionInput{
		ReadingSource:   "app",
		ScheduleID:      "sch-1",
		UserID:          "user-1",
		StartPosition:   entity.ReadingPosition{Surah: 1, Verse: 1},
		EndPosition:     &entity.ReadingPosition{Surah: 1, Verse: 2},
		StartedAt:       time.Now(),
		DurationSeconds: &seconds,
	})
	if apperror.As(err).Code != apperror.ErrInvalidRequest.Code {
		t.Fatalf("59s must be rejected as invalid request, got %v", err)
	}
	if *stored != 0 {
		t.Errorf("a rejected session must not be stored, store holds %d", *stored)
	}
}

// TestCreateSession_ZeroDurationRejected is the case the app hits when the
// client ends a session immediately: no elapsed time at all.
func TestCreateSession_ZeroDurationRejected(t *testing.T) {
	svc, stored := minDurationFixture()

	zero := 0
	_, err := svc.CreateSession(context.Background(), CreateSessionInput{
		ReadingSource:   "app",
		ScheduleID:      "sch-1",
		UserID:          "user-1",
		StartPosition:   entity.ReadingPosition{Surah: 1, Verse: 1},
		EndPosition:     &entity.ReadingPosition{Surah: 1, Verse: 2},
		StartedAt:       time.Now(),
		DurationSeconds: &zero,
	})
	if apperror.As(err).Code != apperror.ErrInvalidRequest.Code {
		t.Fatalf("0s must be rejected, got %v", err)
	}
	if *stored != 0 {
		t.Errorf("a zero-length session must not be stored, store holds %d", *stored)
	}
}

// TestCreateSession_RejectsShortElapsedWindow covers the other way a duration is
// derived: when the client sends only timestamps, a 20-second window must be
// rejected just like an explicit 20-second duration.
func TestCreateSession_RejectsShortElapsedWindow(t *testing.T) {
	svc, stored := minDurationFixture()

	startedAt := time.Now().Add(-20 * time.Second)
	endedAt := time.Now()

	_, err := svc.CreateSession(context.Background(), CreateSessionInput{
		ReadingSource: "app",
		ScheduleID:    "sch-1",
		UserID:        "user-1",
		StartPosition: entity.ReadingPosition{Surah: 1, Verse: 1},
		EndPosition:   &entity.ReadingPosition{Surah: 1, Verse: 2},
		StartedAt:     startedAt,
		EndedAt:       &endedAt,
	})
	if apperror.As(err).Code != apperror.ErrInvalidRequest.Code {
		t.Fatalf("20s elapsed window must be rejected, got %v", err)
	}
	if *stored != 0 {
		t.Errorf("a short window must not be stored, store holds %d", *stored)
	}
}

// TestCreateSession_ExactlyOneMinuteAccepted is the boundary on the other side:
// a session of exactly 60 seconds must still be saved, so the floor never
// becomes a "more than a minute" rule by accident.
func TestCreateSession_ExactlyOneMinuteAccepted(t *testing.T) {
	svc, stored := minDurationFixture()

	sixty := 60
	result, err := svc.CreateSession(context.Background(), CreateSessionInput{
		ReadingSource:   "app",
		ScheduleID:      "sch-1",
		UserID:          "user-1",
		StartPosition:   entity.ReadingPosition{Surah: 1, Verse: 1},
		EndPosition:     &entity.ReadingPosition{Surah: 1, Verse: 2},
		StartedAt:       time.Now(),
		DurationSeconds: &sixty,
	})
	if err != nil {
		t.Fatalf("exactly 60s must be accepted, got %v", err)
	}
	if result.Duration.Seconds != 60 {
		t.Errorf("stored duration = %ds, want 60", result.Duration.Seconds)
	}
	if *stored != 1 {
		t.Errorf("accepted session must be stored once, store holds %d", *stored)
	}
}
