package usecase

import (
	"strconv"
	"strings"
	"time"

	"qurafy-services/internal/habit/entity"
	"qurafy-services/pkg/apperror"
	"qurafy-services/pkg/timeutil"
)

func normalizeTitle(raw string) (string, error) {
	title := strings.TrimSpace(raw)
	length := len([]rune(title))
	if length < 1 || length > 100 {
		return "", apperror.WithMessage(apperror.ErrInvalidRequest, "title must be between 1 and 100 characters")
	}

	return title, nil
}

func normalizeIconKey(raw string) (string, error) {
	icon := strings.TrimSpace(raw)
	if !entity.ValidIconKey(icon) {
		return "", apperror.WithMessage(apperror.ErrInvalidRequest, "iconKey is not recognised")
	}

	return icon, nil
}

func normalizeScheduleLabel(raw string) (string, error) {
	label := strings.TrimSpace(raw)
	if len([]rune(label)) > 100 {
		return "", apperror.WithMessage(apperror.ErrInvalidRequest, "scheduleLabel must not exceed 100 characters")
	}

	return label, nil
}

func parseCategory(raw string) (entity.Category, error) {
	category := entity.Category(strings.TrimSpace(raw))
	if !category.IsValid() {
		return "", apperror.WithMessage(apperror.ErrInvalidRequest, "category is not recognised")
	}

	return category, nil
}

func parseMode(raw string) (entity.Mode, error) {
	mode := entity.Mode(strings.TrimSpace(raw))
	if !mode.IsValid() {
		return "", apperror.WithMessage(apperror.ErrInvalidRequest, "mode must be done or increment")
	}

	return mode, nil
}

// parseSource defaults to manual. derived_tilawah is accepted so a client can
// add the "tilawah hari ini" habit; the server still owns how it is evaluated.
func parseSource(raw string) (entity.Source, error) {
	source := entity.Source(strings.TrimSpace(raw))
	if source == "" {
		return entity.SourceManual, nil
	}
	if source != entity.SourceManual && source != entity.SourceDerivedTilawah {
		return "", apperror.WithMessage(apperror.ErrInvalidRequest, "source must be manual or derived_tilawah")
	}

	return source, nil
}

// parseStartDate defaults to today when no start date is supplied.
func parseStartDate(raw string, fallback time.Time) (time.Time, error) {
	if strings.TrimSpace(raw) == "" {
		return fallback, nil
	}

	date, err := timeutil.ParseDate(raw)
	if err != nil {
		return time.Time{}, apperror.WithMessage(apperror.ErrInvalidRequest, "startDate must be YYYY-MM-DD")
	}

	return date, nil
}

// normalizeReminderTime accepts the wall-clock HH:mm format used by the local
// device alarm. It is deliberately not resolved against a timezone.
func normalizeReminderTime(raw string) (string, error) {
	value := strings.TrimSpace(raw)
	if len(value) != 5 || value[2] != ':' {
		return "", apperror.WithMessage(apperror.ErrInvalidRequest, "reminderTime must use HH:mm (24-hour)")
	}

	hour, err := strconv.Atoi(value[:2])
	if err != nil || hour < 0 || hour > 23 {
		return "", apperror.WithMessage(apperror.ErrInvalidRequest, "reminderTime must use HH:mm (24-hour)")
	}

	minute, err := strconv.Atoi(value[3:])
	if err != nil || minute < 0 || minute > 59 {
		return "", apperror.WithMessage(apperror.ErrInvalidRequest, "reminderTime must use HH:mm (24-hour)")
	}

	return value, nil
}

// validateTarget enforces the target/targetUnit rules for a mode.
func validateTarget(mode entity.Mode, target *int, targetUnit string) (string, error) {
	unit := strings.TrimSpace(targetUnit)

	if mode == entity.ModeDone {
		if target != nil {
			return "", apperror.WithMessage(apperror.ErrInvalidRequest, "target must be null for mode done")
		}

		return "", nil
	}

	if target == nil || *target < 1 {
		return "", apperror.WithMessage(apperror.ErrInvalidRequest, "increment mode requires target >= 1")
	}
	if unit == "" {
		return "", apperror.WithMessage(apperror.ErrInvalidRequest, "increment mode requires targetUnit")
	}
	if len([]rune(unit)) > 40 {
		return "", apperror.WithMessage(apperror.ErrInvalidRequest, "targetUnit must not exceed 40 characters")
	}

	return unit, nil
}
