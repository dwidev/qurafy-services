package usecase

import (
	"context"
	"time"

	"qurafy-services/internal/habit/entity"
	"qurafy-services/pkg/apperror"
)

// displayWindowDays is the one-month window returned alongside a single habit
// after a mutation. Longer history is read through the paginated endpoint.
const displayWindowDays = 32

// singleHabitView loads one habit's display entries and aggregated streak.
func (s *Service) singleHabitView(ctx context.Context, habit entity.Habit, today time.Time) (entity.HabitView, error) {
	from := today.AddDate(0, 0, -(displayWindowDays - 1))

	if habit.Source == entity.SourceDerivedTilawah {
		activityDates, err := s.repo.ListReadingActivityDates(ctx, habit.UserID, from, today, displayWindowDays, 0)
		if err != nil {
			return entity.HabitView{}, apperror.Wrap(apperror.ErrInternal, err)
		}

		activity := make(map[string]bool, len(activityDates))
		for _, date := range activityDates {
			activity[date.Format("2006-01-02")] = true
		}

		streak, err := s.repo.ReadingStreak(ctx, habit.UserID, today)
		if err != nil {
			return entity.HabitView{}, apperror.Wrap(apperror.ErrInternal, err)
		}

		return buildDerivedView(habit, activity, streak, from, today, today), nil
	}

	entries, _, err := s.repo.ListEntries(ctx, habit.ID, from, today, displayWindowDays, 0)
	if err != nil {
		return entity.HabitView{}, apperror.Wrap(apperror.ErrInternal, err)
	}

	streaks, err := s.repo.ListHabitStreaks(ctx, habit.UserID, habit.Status, today)
	if err != nil {
		return entity.HabitView{}, apperror.Wrap(apperror.ErrInternal, err)
	}

	return buildManualView(habit, entries, streaks[habit.ID], from, today, today), nil
}
