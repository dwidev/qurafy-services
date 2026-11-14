package usecase

import (
	"context"

	"qurafy-services/internal/khatam/entity"
)

// ScheduleShareSummary merakit payload share card satu jadwal. Dua query saja:
// jadwal ber-scope pemilik dan sesi jadwal itu. Ringkasan dihitung di memori
// dengan ComputeSessionSummary, definisi yang sama dengan dashboard dan riwayat.
//
// Tidak ada refleksi, catatan tadabbur, atau daftar sesi mentah di payload:
// share card hanya butuh konteks jadwal + agregat.
func (s *Service) ScheduleShareSummary(ctx context.Context, scheduleID, userID string) (entity.ScheduleShareSummary, error) {
	schedule, err := s.ownedSchedule(ctx, scheduleID, userID)
	if err != nil {
		return entity.ScheduleShareSummary{}, err
	}

	plan, found, err := s.plans.FindByIDForUser(ctx, schedule.PlanID, userID)
	if err != nil {
		return entity.ScheduleShareSummary{}, err
	}
	if !found {
		return entity.ScheduleShareSummary{}, errPlanNotFound
	}

	sessions, err := s.sessions.FindByScheduleID(ctx, schedule.ID)
	if err != nil {
		return entity.ScheduleShareSummary{}, err
	}

	return entity.ScheduleShareSummary{
		ScheduleID:     schedule.ID,
		PlanID:         schedule.PlanID,
		PlanName:       plan.Name,
		DayNumber:      schedule.DayNumber,
		ScheduledDate:  schedule.ScheduledDate,
		StartPosition:  EnrichPosition(schedule.StartPosition),
		EndPosition:    EnrichPosition(schedule.EndPosition),
		VerseCount:     schedule.VerseCount,
		Status:         schedule.Status,
		IsPaused:       schedule.IsPaused,
		SessionSummary: ComputeSessionSummary(sessions),
	}, nil
}
