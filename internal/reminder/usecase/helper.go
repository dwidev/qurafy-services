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

// reminderLimits resolves the package limits for a user. The fallback for an
// absent provider lives in entitlement.Resolver.
func (s *Service) reminderLimits(ctx context.Context, userID string) (entitlement.Limits, error) {
	return s.tiers.Limits(ctx, userID)
}

// tierFor resolves just the tier, for the read model. The daily reminder never
// calls this (MR-7).
func (s *Service) tierFor(ctx context.Context, userID string) (entitlement.Tier, error) {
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

// effectiveSendHour is the hour a user is actually allowed to send at. A custom
// hour is a Pro choice, so a Free user — including one who chose a custom hour
// while Pro and then downgraded — is pinned back to the server default without
// their stored row being rewritten. That keeps MR-12 intact: the choice is not
// destroyed, it just stops taking effect, and upgrading again restores it.
//
// Every path that schedules a send must resolve the hour through here: the read
// model, the settings write, and the delivery job. Reading SendHour directly is
// only correct where the stored value itself is the subject, such as the tier
// gate on an explicit custom-hour write.
func (s *Service) effectiveSendHour(shared entity.ReminderSharedSettings, tier entitlement.Tier) int {
	if tier != entitlement.TierPro {
		return s.defaultSendHour
	}

	return shared.SendHour
}

// effectiveSharedSettings returns a copy of the settings with sendHour resolved
// for the tier. Callers that schedule a send use this instead of the raw row so
// a downgraded user's stale custom hour cannot leak into a delivery slot.
func (s *Service) effectiveSharedSettings(shared entity.ReminderSharedSettings, tier entitlement.Tier) entity.ReminderSharedSettings {
	shared.SendHour = s.effectiveSendHour(shared, tier)

	// A separate behind hour is a Pro choice, exactly like a custom send hour. A
	// Free user (including one who chose a behind hour while Pro and then
	// downgraded) falls back to the default behind hour, so the stored custom
	// value must not leak into the effective settings or any delivery slot.
	if tier != entitlement.TierPro {
		shared.BehindSendHour = nil
	}

	return shared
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

// localDayAt returns the given local date at the given hour.
func localDayAt(localDate time.Time, hour int, loc *time.Location) time.Time {
	return time.Date(localDate.Year(), localDate.Month(), localDate.Day(), hour, 0, 0, 0, loc)
}

// slotForKind returns the next send instant for one kind, or nil when no usable
// slot exists. The daily reminder uses the ordinary send hour; the weekend
// reminder is anchored to the next Friday; the behind reminder fires at the
// user's behind hour (defaulting to the send hour plus an offset), so it lands
// after the daily nudge as a safety net.
func slotForKind(kind entity.ReminderKind, now time.Time, scheduled entity.ReminderSharedSettings, loc *time.Location) *time.Time {
	switch kind {
	case entity.ReminderKindWeekend:
		return nextWeekendSlot(now, scheduled, loc)

	case entity.ReminderKindBehind:
		return nextBehindSlot(now, scheduled, loc)

	default:
		return nextSlotAfter(now, scheduled, loc)
	}
}

// effectiveBehindSendHour returns the hour the behind reminder fires at: the
// user's chosen behind_send_hour, or the daily send hour plus the default offset
// (clamped to MaxSendHour) when none was set.
func effectiveBehindSendHour(shared entity.ReminderSharedSettings) int {
	if shared.BehindSendHour != nil {
		return *shared.BehindSendHour
	}

	return min(shared.SendHour+entity.DefaultBehindSendHourOffset, entity.MaxSendHour)
}

// behindHourChanged reports whether the effective behind hour moved between two
// settings states, so a change to the behind hour reschedules the behind kind.
func behindHourChanged(previous, next entity.ReminderSharedSettings) bool {
	return effectiveBehindSendHour(previous) != effectiveBehindSendHour(next)
}

// nextBehindSlot returns the next send instant for the behind reminder, at the
// user's behind hour rather than the daily send hour.
func nextBehindSlot(now time.Time, scheduled entity.ReminderSharedSettings, loc *time.Location) *time.Time {
	hour := effectiveBehindSendHour(scheduled)

	return nextSlotAfter(now, entity.ReminderSharedSettings{
		SendHour:   hour,
		QuietHours: scheduled.QuietHours,
	}, loc)
}

// nextWeekendSlot returns the send instant on the coming Friday (the day before
// the weekend), or nil when no usable slot exists. If today is Friday but its
// slot has already passed, it advances to the following week, so the weekend
// reminder is never scheduled in the past.
func nextWeekendSlot(now time.Time, scheduled entity.ReminderSharedSettings, loc *time.Location) *time.Time {
	day := localDateOf(now, loc)

	for day.Weekday() != entity.WeekendEveWeekday {
		day = day.AddDate(0, 0, 1)
	}

	if slot, ok := quiethours.ResolveSendSlot(day, scheduled.SendHour, scheduled.QuietHours, loc); ok && slot.After(now) {
		return &slot
	}

	slot, ok := quiethours.ResolveSendSlot(day.AddDate(0, 0, 7), scheduled.SendHour, scheduled.QuietHours, loc)
	if !ok {
		return nil
	}

	return &slot
}
