package usecase

import (
	"context"
	"strings"
	"time"

	"qurafy-services/internal/reminder/entity"
	"qurafy-services/pkg/apperror"
	"qurafy-services/pkg/entitlement"
	"qurafy-services/pkg/quiethours"
	"qurafy-services/pkg/timeutil"
)

// reminderLimits resolves the package limits for a user. It mirrors the pause
// side: the default is free, and the Pro implementation arrives with the
// subscription phase.
func (s *Service) reminderLimits(ctx context.Context, userID string) (entitlement.Limits, error) {
	if s.tiers == nil {
		return entitlement.LimitsFor(entitlement.TierFree), nil
	}

	tier, err := s.tiers.Tier(ctx, userID)
	if err != nil {
		return entitlement.Limits{}, err
	}

	return entitlement.LimitsFor(tier), nil
}

// tierFor resolves just the tier, for the read model. The daily reminder never
// calls this (MR-7).
func (s *Service) tierFor(ctx context.Context, userID string) (entitlement.Tier, error) {
	if s.tiers == nil {
		return entitlement.TierFree, nil
	}

	return s.tiers.Tier(ctx, userID)
}

// locationFor resolves a stored timezone. A value that no longer resolves falls
// back to the default rather than failing a read: a wrong timezone is worse
// than an old one, but refusing the request would be worse still.
func locationFor(timezone string) *time.Location {
	trimmed := strings.TrimSpace(timezone)
	if trimmed == "" {
		return timeutil.DefaultLocation()
	}

	loc, err := time.LoadLocation(trimmed)
	if err != nil {
		return timeutil.DefaultLocation()
	}

	return loc
}

// parseTimezone validates a client-supplied timezone. It is only used where a
// bad value is worth rejecting, which is an explicit write, not a header.
func parseTimezone(value string) (*time.Location, error) {
	trimmed := strings.TrimSpace(value)
	if trimmed == "" {
		return nil, apperror.WithMessage(apperror.ErrReminderTimezoneInvalid, "timezone must not be empty")
	}

	loc, err := time.LoadLocation(trimmed)
	if err != nil {
		return nil, apperror.WithMessage(apperror.ErrReminderTimezoneInvalid, "timezone \""+trimmed+"\" is not a valid IANA name")
	}

	return loc, nil
}

// timezoneFromHeader resolves the optional X-Timezone header. A header that
// cannot be resolved is ignored rather than rejected, and the string is empty
// so callers keep whatever is already stored.
func timezoneFromHeader(value string) string {
	trimmed := strings.TrimSpace(value)
	if trimmed == "" {
		return ""
	}

	if _, err := time.LoadLocation(trimmed); err != nil {
		return ""
	}

	return trimmed
}

func parseKind(value string) (entity.ReminderKind, error) {
	kind := entity.ReminderKind(strings.TrimSpace(value))
	if !entity.IsValidReminderKind(kind) {
		return "", apperror.WithMessage(apperror.ErrReminderKindInvalid, "reminder kind \""+value+"\" is not recognised")
	}

	return kind, nil
}

// parseToggleableKind rejects the system kind, which has no settings row and
// cannot be switched on by a user.
func parseToggleableKind(value string) (entity.ReminderKind, error) {
	kind, err := parseKind(value)
	if err != nil {
		return "", err
	}

	if !entity.IsToggleableKind(kind) {
		return "", apperror.WithMessage(apperror.ErrReminderKindInvalid, "reminder kind \""+value+"\" cannot be switched on")
	}

	return kind, nil
}

func defaultSharedSettings(userID string) entity.ReminderSharedSettings {
	return entity.ReminderSharedSettings{
		UserID:   userID,
		Timezone: entity.DefaultTimezone,
		SendHour: entity.DefaultSendHour,
		QuietHours: quiethours.QuietHours{
			Enabled:      entity.DefaultQuietHoursEnabled,
			StartMinutes: entity.DefaultQuietStartMinutes,
			EndMinutes:   entity.DefaultQuietEndMinutes,
		},
	}
}

// isCustomSendHour reports whether the stored hour differs from the server
// default. The read model uses it so the app can show which hours are a Pro
// choice rather than the shipped value.
func (s *Service) isCustomSendHour(hour int) bool {
	return hour != s.defaultSendHour
}

// defaultKindReminder builds the shape returned for a kind the user has never
// touched, so the read model always lists every toggleable kind.
func defaultKindReminder(userID string, kind entity.ReminderKind) entity.UserReminder {
	return entity.UserReminder{
		UserID:   userID,
		Kind:     kind,
		IsActive: false,
	}
}

// localDateOf returns the calendar date of an instant in the user's location.
func localDateOf(value time.Time, loc *time.Location) time.Time {
	local := value.In(loc)
	return time.Date(local.Year(), local.Month(), local.Day(), 0, 0, 0, 0, time.UTC)
}
