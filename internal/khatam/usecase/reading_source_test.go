package usecase

import (
	"context"
	"testing"
	"time"

	"qurafy-services/internal/khatam/entity"
	"qurafy-services/pkg/apperror"
	"qurafy-services/pkg/readingsource"
)

// readingSourceFixture captures the session that reaches the store so a test can
// assert what was actually persisted, not just the response.
func readingSourceFixture() (svc *Service, stored *entity.ReadingSession) {
	schedule := entity.PlanSchedule{
		ID:            "sch-1",
		PlanID:        "plan-1",
		StartPosition: entity.ReadingPosition{Surah: 1, Verse: 1},
		EndPosition:   entity.ReadingPosition{Surah: 1, Verse: 7},
	}

	created := entity.ReadingSession{}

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
			created = session
			return session, nil
		},
	}

	return New(nil, scheduleRepo, sessionRepo, nil, nil), &created
}

// TestCreateSession_ReadingSourceRequired: klien wajib mengirim sumber bacaan;
// nilai kosong atau nilai yang tidak dikenal tidak boleh diam-diam menjadi "app".
func TestCreateSession_ReadingSourceRequired(t *testing.T) {
	for _, raw := range []string{"", "  ", "unknown", "mushaf"} {
		t.Run(raw, func(t *testing.T) {
			svc, stored := readingSourceFixture()
			seconds := 600

			_, err := svc.CreateSession(context.Background(), CreateSessionInput{
				ReadingSource:   raw,
				ScheduleID:      "sch-1",
				UserID:          "user-1",
				StartPosition:   entity.ReadingPosition{Surah: 1, Verse: 1},
				EndPosition:     &entity.ReadingPosition{Surah: 1, Verse: 2},
				StartedAt:       time.Now(),
				DurationSeconds: &seconds,
			})
			if apperror.As(err).Code != apperror.ErrInvalidRequest.Code {
				t.Fatalf("readingSource %q must be rejected, got %v", raw, err)
			}
			if stored.ID != "" {
				t.Errorf("rejected session must not be stored, got %+v", *stored)
			}
		})
	}
}

// TestCreateSession_PhysicalTimerOnly: bacaan Quran fisik boleh dicatat tanpa
// endPosition dan sumbernya tersimpan apa adanya.
func TestCreateSession_PhysicalTimerOnly(t *testing.T) {
	svc, stored := readingSourceFixture()
	seconds := 600

	_, err := svc.CreateSession(context.Background(), CreateSessionInput{
		ReadingSource:   string(readingsource.Physical),
		ScheduleID:      "sch-1",
		UserID:          "user-1",
		StartPosition:   entity.ReadingPosition{Surah: 1, Verse: 1},
		StartedAt:       time.Now(),
		DurationSeconds: &seconds,
	})
	if err != nil {
		t.Fatalf("timer-only physical session must be accepted, got %v", err)
	}
	if stored.ReadingSource != readingsource.Physical {
		t.Errorf("stored source = %q, want physical", stored.ReadingSource)
	}
	if stored.EndPosition != nil {
		t.Errorf("timer-only session must have no endPosition, got %+v", stored.EndPosition)
	}
}

// TestCompleteSchedule_ReadingSourceRequired: sesi penutup juga membawa sumber.
func TestCompleteSchedule_ReadingSourceRequired(t *testing.T) {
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

	svc := New(nil, scheduleRepo, &mockSessionRepo{}, nil, nil)

	_, err := svc.CompleteSchedule(context.Background(), CompleteScheduleInput{
		ScheduleID:      "sch-1",
		UserID:          "user-1",
		EndPosition:     entity.ReadingPosition{Surah: 1, Verse: 7},
		EndedAt:         time.Now(),
		DurationSeconds: 600,
	})
	if apperror.As(err).Code != apperror.ErrInvalidRequest.Code {
		t.Fatalf("complete without readingSource must be rejected, got %v", err)
	}
}
