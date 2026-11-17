package usecase

import (
	"context"
	"errors"
	"strings"
	"time"

	"qurafy-services/internal/habit/entity"
	"qurafy-services/internal/habit/repository"
	"qurafy-services/pkg/apperror"
)

type CreateHabitInput struct {
	UserID          string
	RequestID       string
	Title           string
	IconKey         string
	Category        string
	Mode            string
	ScheduleLabel   string
	Target          *int
	TargetUnit      string
	IsPinned        bool
	Source          string
	StartDate       string
	ReminderEnabled bool
	ReminderTime    *string
	Timezone        string
	Today           time.Time // optional override (tests)
}

func (s *Service) CreateHabit(ctx context.Context, input CreateHabitInput) (entity.HabitView, error) {
	if strings.TrimSpace(input.UserID) == "" {
		return entity.HabitView{}, apperror.ErrUnauthorized
	}

	title, err := normalizeTitle(input.Title)
	if err != nil {
		return entity.HabitView{}, err
	}

	iconKey, err := normalizeIconKey(input.IconKey)
	if err != nil {
		return entity.HabitView{}, err
	}

	category, err := parseCategory(input.Category)
	if err != nil {
		return entity.HabitView{}, err
	}

	mode, err := parseMode(input.Mode)
	if err != nil {
		return entity.HabitView{}, err
	}

	source, err := parseSource(input.Source)
	if err != nil {
		return entity.HabitView{}, err
	}

	scheduleLabel, err := normalizeScheduleLabel(input.ScheduleLabel)
	if err != nil {
		return entity.HabitView{}, err
	}

	today := s.resolveToday(ctx, input.UserID, input.Timezone, input.Today)

	startDate, err := parseStartDate(input.StartDate, today)
	if err != nil {
		return entity.HabitView{}, err
	}

	// A derived-tilawah habit has no manual quota: it is done when reading
	// activity exists, so mode/target are forced to the done shape.
	var target *int
	targetUnit := ""
	reminderEnabled := input.ReminderEnabled
	reminderTime := ""
	if source == entity.SourceDerivedTilawah {
		mode = entity.ModeDone
		reminderEnabled = false
	} else {
		targetUnit, err = validateTarget(mode, input.Target, input.TargetUnit)
		if err != nil {
			return entity.HabitView{}, err
		}
		target = input.Target

		if input.ReminderTime != nil {
			reminderTime, err = normalizeReminderTime(*input.ReminderTime)
			if err != nil {
				return entity.HabitView{}, err
			}
		}
		if reminderEnabled && reminderTime == "" {
			return entity.HabitView{}, apperror.WithMessage(apperror.ErrInvalidRequest, "reminderEnabled requires reminderTime")
		}
	}

	if err := s.ensureTitleAvailable(ctx, input.UserID, title, "", strings.TrimSpace(input.RequestID)); err != nil {
		return entity.HabitView{}, err
	}

	habit := entity.Habit{
		UserID:          input.UserID,
		RequestID:       strings.TrimSpace(input.RequestID),
		Title:           title,
		IconKey:         iconKey,
		Category:        category,
		Mode:            mode,
		ScheduleLabel:   scheduleLabel,
		Target:          target,
		TargetUnit:      targetUnit,
		IsPinned:        input.IsPinned,
		Source:          source,
		Status:          entity.StatusActive,
		StartDate:       startDate,
		ReminderEnabled: reminderEnabled,
		ReminderTime:    reminderTime,
	}

	created, err := s.repo.InsertHabit(ctx, habit)
	if err != nil {
		if errors.Is(err, repository.ErrDuplicate) {
			return entity.HabitView{}, apperror.ErrHabitDuplicate
		}

		return entity.HabitView{}, apperror.Wrap(apperror.ErrInternal, err)
	}

	return buildManualView(created, nil, entity.Streak{}, created.CreatedAt, created.CreatedAt, today), nil
}
