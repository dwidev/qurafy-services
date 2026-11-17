package usecase

import (
	"context"
	"strings"
	"time"

	"qurafy-services/internal/habit/entity"
	"qurafy-services/pkg/apperror"
)

type UpdateHabitInput struct {
	UserID          string
	HabitID         string
	Title           *string
	IconKey         *string
	Target          *int
	TargetUnit      *string
	IsPinned        *bool
	Status          *string
	StartDate       *string
	ReminderEnabled *bool
	ReminderTimeSet bool
	ReminderTime    *string
	Timezone        string
	Today           time.Time // optional override (tests)
}

func (s *Service) UpdateHabit(ctx context.Context, input UpdateHabitInput) (entity.HabitView, error) {
	if strings.TrimSpace(input.UserID) == "" {
		return entity.HabitView{}, apperror.ErrUnauthorized
	}
	if strings.TrimSpace(input.HabitID) == "" {
		return entity.HabitView{}, apperror.WithMessage(apperror.ErrInvalidRequest, "habit id is required")
	}

	habit, found, err := s.repo.GetHabit(ctx, input.UserID, input.HabitID)
	if err != nil {
		return entity.HabitView{}, apperror.Wrap(apperror.ErrInternal, err)
	}
	if !found {
		return entity.HabitView{}, apperror.ErrHabitNotFound
	}

	if habit.Source == entity.SourceDerivedTilawah {
		if input.Title != nil || input.IconKey != nil || input.Target != nil || input.TargetUnit != nil ||
			input.StartDate != nil || input.ReminderEnabled != nil || input.ReminderTimeSet {
			return entity.HabitView{}, apperror.ErrHabitDerivedReadOnly
		}
	}

	if input.Title != nil {
		title, validErr := normalizeTitle(*input.Title)
		if validErr != nil {
			return entity.HabitView{}, validErr
		}
		habit.Title = title
	}

	if input.IconKey != nil {
		iconKey, validErr := normalizeIconKey(*input.IconKey)
		if validErr != nil {
			return entity.HabitView{}, validErr
		}
		habit.IconKey = iconKey
	}

	if input.Target != nil {
		value := *input.Target
		habit.Target = &value
	}

	if input.TargetUnit != nil {
		habit.TargetUnit = *input.TargetUnit
	}

	if input.IsPinned != nil {
		habit.IsPinned = *input.IsPinned
	}

	if input.StartDate != nil {
		if strings.TrimSpace(*input.StartDate) == "" {
			return entity.HabitView{}, apperror.WithMessage(apperror.ErrInvalidRequest, "startDate must be YYYY-MM-DD")
		}

		startDate, validErr := parseStartDate(*input.StartDate, habit.StartDate)
		if validErr != nil {
			return entity.HabitView{}, validErr
		}

		hasEntryBefore, entryErr := s.repo.HabitHasEntryBefore(ctx, habit.ID, startDate)
		if entryErr != nil {
			return entity.HabitView{}, apperror.Wrap(apperror.ErrInternal, entryErr)
		}
		if hasEntryBefore {
			return entity.HabitView{}, apperror.WithMessage(apperror.ErrInvalidRequest, "startDate cannot be after an existing entry")
		}

		habit.StartDate = startDate
	}

	if input.Status != nil {
		status := entity.Status(strings.TrimSpace(*input.Status))
		if !status.IsValid() {
			return entity.HabitView{}, apperror.WithMessage(apperror.ErrInvalidRequest, "status must be active or archived")
		}
		habit.Status = status
	}

	if input.ReminderTimeSet {
		if input.ReminderTime == nil {
			habit.ReminderTime = ""
			habit.ReminderEnabled = false
		} else {
			reminderTime, validErr := normalizeReminderTime(*input.ReminderTime)
			if validErr != nil {
				return entity.HabitView{}, validErr
			}
			habit.ReminderTime = reminderTime
		}
	}

	if input.ReminderEnabled != nil {
		if *input.ReminderEnabled {
			if input.ReminderTimeSet && input.ReminderTime == nil {
				return entity.HabitView{}, apperror.WithMessage(apperror.ErrInvalidRequest, "reminderEnabled cannot be true when reminderTime is null")
			}
			if habit.ReminderTime == "" {
				return entity.HabitView{}, apperror.WithMessage(apperror.ErrInvalidRequest, "reminderEnabled requires reminderTime")
			}
			habit.ReminderEnabled = true
		} else {
			habit.ReminderEnabled = false
		}
	}

	targetUnit, err := validateTarget(habit.Mode, habit.Target, habit.TargetUnit)
	if err != nil {
		return entity.HabitView{}, err
	}
	habit.TargetUnit = targetUnit

	if (input.Title != nil || input.Status != nil) && habit.Status == entity.StatusActive {
		if err := s.ensureTitleAvailable(ctx, input.UserID, habit.Title, habit.ID, ""); err != nil {
			return entity.HabitView{}, err
		}
	}

	updated, err := s.repo.UpdateHabit(ctx, habit)
	if err != nil {
		return entity.HabitView{}, apperror.Wrap(apperror.ErrInternal, err)
	}

	today := s.resolveToday(ctx, input.UserID, input.Timezone, input.Today)

	return s.singleHabitView(ctx, updated, today)
}
