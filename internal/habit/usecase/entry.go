package usecase

import (
	"context"
	"strings"
	"time"

	"qurafy-services/internal/habit/entity"
	"qurafy-services/pkg/apperror"
	"qurafy-services/pkg/pagination"
	"qurafy-services/pkg/timeutil"
)

type SetEntryInput struct {
	UserID   string
	HabitID  string
	Date     string
	Value    int
	Timezone string
	Today    time.Time // optional override (tests)
}

func (s *Service) SetEntry(ctx context.Context, input SetEntryInput) (entity.EntryResult, error) {
	if strings.TrimSpace(input.UserID) == "" {
		return entity.EntryResult{}, apperror.ErrUnauthorized
	}

	habit, found, err := s.repo.GetHabit(ctx, input.UserID, input.HabitID)
	if err != nil {
		return entity.EntryResult{}, apperror.Wrap(apperror.ErrInternal, err)
	}
	if !found || habit.Status != entity.StatusActive {
		return entity.EntryResult{}, apperror.ErrHabitNotFound
	}

	if habit.Source == entity.SourceDerivedTilawah {
		return entity.EntryResult{}, apperror.ErrHabitDerivedReadOnly
	}

	today := s.resolveToday(ctx, input.UserID, input.Timezone, input.Today)

	date, err := timeutil.ParseDate(input.Date)
	if err != nil {
		return entity.EntryResult{}, apperror.WithMessage(apperror.ErrInvalidRequest, "date must be YYYY-MM-DD")
	}
	if date.After(today) {
		return entity.EntryResult{}, apperror.WithMessage(apperror.ErrInvalidRequest, "date must not be in the future")
	}
	if date.Before(habit.StartDate) {
		return entity.EntryResult{}, apperror.WithMessage(apperror.ErrInvalidRequest, "date must not be before startDate")
	}

	if habit.Mode == entity.ModeDone {
		if input.Value != 0 && input.Value != 1 {
			return entity.EntryResult{}, apperror.WithMessage(apperror.ErrInvalidRequest, "done habit value must be 0 or 1")
		}
	} else if input.Value < 0 {
		return entity.EntryResult{}, apperror.WithMessage(apperror.ErrInvalidRequest, "value must not be negative")
	}

	if input.Value == 0 {
		err = s.repo.DeleteEntry(ctx, habit.ID, date)
	} else {
		err = s.repo.UpsertEntry(ctx, habit.ID, date, input.Value)
	}
	if err != nil {
		return entity.EntryResult{}, apperror.Wrap(apperror.ErrInternal, err)
	}

	streaks, err := s.repo.ListHabitStreaks(ctx, input.UserID, entity.StatusActive, today)
	if err != nil {
		return entity.EntryResult{}, apperror.Wrap(apperror.ErrInternal, err)
	}

	return entity.EntryResult{
		ID:     habit.ID,
		Date:   date.Format(timeutil.DateFormat),
		Value:  input.Value,
		Done:   entryDone(habit, input.Value),
		Streak: streaks[habit.ID].Count,
	}, nil
}

type ListEntriesInput struct {
	UserID  string
	HabitID string
	From    time.Time
	To      time.Time
	Page    int
	Limit   int
}

type ListEntriesOutput struct {
	Items      []entity.EntryView
	Pagination pagination.Meta
}

func (s *Service) ListEntries(ctx context.Context, input ListEntriesInput) (ListEntriesOutput, error) {
	if strings.TrimSpace(input.UserID) == "" {
		return ListEntriesOutput{}, apperror.ErrUnauthorized
	}

	habit, found, err := s.repo.GetHabit(ctx, input.UserID, input.HabitID)
	if err != nil {
		return ListEntriesOutput{}, apperror.Wrap(apperror.ErrInternal, err)
	}
	if !found {
		return ListEntriesOutput{}, apperror.ErrHabitNotFound
	}

	if input.From.After(input.To) {
		return ListEntriesOutput{}, apperror.WithMessage(apperror.ErrInvalidRequest, "from must not be after to")
	}

	page := input.Page
	if page < 1 {
		page = pagination.DefaultPage
	}
	limit := input.Limit
	if limit < 1 {
		limit = 31
	}
	if limit > 366 {
		limit = 366
	}
	params := pagination.Params{Page: page, Limit: limit}

	if habit.Source == entity.SourceDerivedTilawah {
		return s.listDerivedEntries(ctx, habit, input, params)
	}

	entries, total, err := s.repo.ListEntries(ctx, habit.ID, input.From, input.To, limit, params.Offset())
	if err != nil {
		return ListEntriesOutput{}, apperror.Wrap(apperror.ErrInternal, err)
	}

	items := make([]entity.EntryView, 0, len(entries))
	for _, entry := range entries {
		items = append(items, entity.EntryView{Date: entry.Date.Format(timeutil.DateFormat), Value: entry.Value})
	}

	return ListEntriesOutput{Items: items, Pagination: pagination.NewMeta(params, total)}, nil
}

// listDerivedEntries paginates synthesised activity dates for a derived habit.
func (s *Service) listDerivedEntries(ctx context.Context, habit entity.Habit, input ListEntriesInput, params pagination.Params) (ListEntriesOutput, error) {
	from := input.From
	if from.Before(habit.StartDate) {
		from = habit.StartDate
	}

	total, err := s.repo.CountReadingActivityDates(ctx, habit.UserID, from, input.To)
	if err != nil {
		return ListEntriesOutput{}, apperror.Wrap(apperror.ErrInternal, err)
	}

	dates, err := s.repo.ListReadingActivityDates(ctx, habit.UserID, from, input.To, params.Limit, params.Offset())
	if err != nil {
		return ListEntriesOutput{}, apperror.Wrap(apperror.ErrInternal, err)
	}

	items := make([]entity.EntryView, 0, len(dates))
	for _, date := range dates {
		items = append(items, entity.EntryView{Date: date.Format(timeutil.DateFormat), Value: 1})
	}

	return ListEntriesOutput{Items: items, Pagination: pagination.NewMeta(params, total)}, nil
}
