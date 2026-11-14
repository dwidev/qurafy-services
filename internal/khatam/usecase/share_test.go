package usecase

import (
	"context"
	"testing"
	"time"

	"qurafy-services/internal/khatam/entity"
	"qurafy-services/pkg/apperror"
)

func TestScheduleShareSummary_ReturnsScheduleContextAndSummary(t *testing.T) {
	status := entity.ScheduleStatusCompleted
	planName := "Khatam Ramadhan"
	schedule := entity.PlanSchedule{
		ID:            "sch-share",
		PlanID:        "plan-share",
		DayNumber:     12,
		ScheduledDate: time.Date(2026, 10, 12, 0, 0, 0, 0, time.UTC),
		StartPosition: entity.ReadingPosition{Surah: 2, Verse: 1},
		EndPosition:   entity.ReadingPosition{Surah: 2, Verse: 20},
		VerseCount:    20,
		Status:        &status,
	}

	scheduleRepo := &mockScheduleRepo{
		findByIDFn: func(context.Context, string) (entity.PlanSchedule, bool, error) {
			return schedule, true, nil
		},
	}
	sessionRepo := &mockSessionRepo{
		findByScheduleIDFn: func(context.Context, string) ([]entity.ReadingSession, error) {
			return []entity.ReadingSession{
				{
					ID:              "sess-1",
					StartPosition:   entity.ReadingPosition{Surah: 2, Verse: 1},
					EndPosition:     &entity.ReadingPosition{Surah: 2, Verse: 10},
					DurationSeconds: durationPtr(600),
				},
				{
					ID:              "sess-2",
					StartPosition:   entity.ReadingPosition{Surah: 2, Verse: 11},
					EndPosition:     &entity.ReadingPosition{Surah: 2, Verse: 20},
					DurationSeconds: durationPtr(300),
				},
			}, nil
		},
	}

	planRepo := &mockPlanRepo{
		findByIDForUserFn: func(context.Context, string, string) (entity.KhatamPlan, bool, error) {
			return entity.KhatamPlan{ID: schedule.PlanID, Name: &planName}, true, nil
		},
	}

	svc := New(planRepo, scheduleRepo, sessionRepo, nil, nil)

	got, err := svc.ScheduleShareSummary(context.Background(), schedule.ID, "user-1")
	if err != nil {
		t.Fatalf("ScheduleShareSummary: %v", err)
	}

	if got.ScheduleID != schedule.ID || got.PlanID != schedule.PlanID || got.DayNumber != 12 {
		t.Fatalf("konteks jadwal salah: %+v", got)
	}
	if got.PlanName == nil || *got.PlanName != planName {
		t.Errorf("planName = %v, mau %q", got.PlanName, planName)
	}
	if got.StartPosition.SurahNameID != "Al-Baqarah" {
		t.Errorf("startPosition tidak diperkaya: %+v", got.StartPosition)
	}
	if got.SessionSummary == nil {
		t.Fatal("sessionSummary nil, mau terisi")
	}
	if got.SessionSummary.SessionCount != 2 || got.SessionSummary.TotalDuration.Seconds != 900 {
		t.Errorf("ringkasan sesi salah: %+v", got.SessionSummary)
	}
}

func TestScheduleShareSummary_RejectsAnotherUsersSchedule(t *testing.T) {
	scheduleRepo := &mockScheduleRepo{
		findByIDForUserFn: func(context.Context, string, string) (entity.PlanSchedule, bool, error) {
			return entity.PlanSchedule{}, false, nil
		},
	}

	svc := New(nil, scheduleRepo, &mockSessionRepo{}, nil, nil)

	_, err := svc.ScheduleShareSummary(context.Background(), "sch-other", "user-attacker")
	if err == nil {
		t.Fatal("mau error not-found untuk jadwal milik pengguna lain")
	}
	if code := apperror.As(err).Code; code != "KHATAM_SCHEDULE_NOT_FOUND" {
		t.Fatalf("code = %q, mau KHATAM_SCHEDULE_NOT_FOUND", code)
	}
}

func durationPtr(v int) *int {
	return &v
}
