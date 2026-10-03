package adapter

import (
	"context"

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

func (a *QuranSchedule) FindSchedule(ctx context.Context, scheduleID string) (quranusecase.ScheduleInfo, bool, error) {
	schedule, ok, err := a.schedules.FindByID(ctx, scheduleID)
	if err != nil || !ok {
		return quranusecase.ScheduleInfo{}, ok, err
	}

	return quranusecase.ScheduleInfo{
		ID:         schedule.ID,
		StartPage:  schedule.StartPosition.Page,
		EndPage:    schedule.EndPosition.Page,
		StartSurah: schedule.StartPosition.Surah,
		StartVerse: schedule.StartPosition.Verse,
		EndSurah:   schedule.EndPosition.Surah,
		EndVerse:   schedule.EndPosition.Verse,
	}, true, nil
}
