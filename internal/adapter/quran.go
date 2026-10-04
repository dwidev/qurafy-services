package adapter

import (
	"context"

	khatamentity "qurafy-services/internal/khatam/entity"
	khatamrepo "qurafy-services/internal/khatam/repository"
	quranusecase "qurafy-services/internal/quran/usecase"
)

// QuranSchedule exposes khatam schedule boundaries to the quran domain as the
// narrower information quran needs for navigation.
type QuranSchedule struct {
	schedules khatamrepo.ScheduleRepository
}

// NewQuranSchedule builds a QuranSchedule adapter.
func NewQuranSchedule(schedules khatamrepo.ScheduleRepository) *QuranSchedule {
	return &QuranSchedule{schedules: schedules}
}

func (a *QuranSchedule) FindScheduleForUser(ctx context.Context, scheduleID, userID string) (quranusecase.ScheduleInfo, bool, error) {
	schedule, ok, err := a.schedules.FindByIDForUser(ctx, scheduleID, userID)
	if err != nil || !ok {
		return quranusecase.ScheduleInfo{}, ok, err
	}

	return toScheduleInfo(schedule), true, nil
}

func toScheduleInfo(schedule khatamentity.PlanSchedule) quranusecase.ScheduleInfo {
	return quranusecase.ScheduleInfo{
		ID:         schedule.ID,
		StartPage:  schedule.StartPosition.Page,
		EndPage:    schedule.EndPosition.Page,
		StartSurah: schedule.StartPosition.Surah,
		StartVerse: schedule.StartPosition.Verse,
		EndSurah:   schedule.EndPosition.Surah,
		EndVerse:   schedule.EndPosition.Verse,
	}
}
