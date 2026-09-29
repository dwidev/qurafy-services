package usecase

import (
	"strconv"
	"time"

	"qurafy-services/internal/reminder/entity"
	"qurafy-services/pkg/apperror"
)

// IsQuietAt reports whether a minute of the local day falls inside the quiet
// window. The window is half-open, [start, end), so the minute it ends on is
// allowed again.
func IsQuietAt(minuteOfDay int, quiet entity.QuietHours) bool {
	if !quiet.Enabled || quiet.StartMinutes == quiet.EndMinutes {
		return false
	}

	if quiet.StartMinutes < quiet.EndMinutes {
		return minuteOfDay >= quiet.StartMinutes && minuteOfDay < quiet.EndMinutes
	}

	// The window wraps past midnight, which is the normal case for a sleep
	// window: it covers [start, midnight) and [midnight, end).
	return minuteOfDay >= quiet.StartMinutes || minuteOfDay < quiet.EndMinutes
}

// QuietWindowMinutes returns how much of the day the quiet window covers,
// counting a wrapping window correctly.
func QuietWindowMinutes(quiet entity.QuietHours) int {
	if !quiet.Enabled || quiet.StartMinutes == quiet.EndMinutes {
		return 0
	}

	if quiet.StartMinutes < quiet.EndMinutes {
		return quiet.EndMinutes - quiet.StartMinutes
	}

	return (entity.MinutesPerDay - quiet.StartMinutes) + quiet.EndMinutes
}

// AllowedMinutesPerDay is how much of the day is left outside the quiet window,
// which is the budget the send time has to fit into.
func AllowedMinutesPerDay(quiet entity.QuietHours) int {
	return entity.MinutesPerDay - QuietWindowMinutes(quiet)
}

// QuietHoursLabel renders the window as "22:00-04:30" for error messages the app
// can show as-is.
func QuietHoursLabel(quiet entity.QuietHours) string {
	return FormatMinuteOfDay(quiet.StartMinutes) + "-" + FormatMinuteOfDay(quiet.EndMinutes)
}

// NearestAllowedClockTimes returns the two clock times closest to a quiet window:
// the minute it ends on, and the minute before it starts. They are the only
// answers that make sense when a chosen send hour cannot be placed, so an error
// message can name them and let the app offer a real alternative.
func NearestAllowedClockTimes(quiet entity.QuietHours) (string, string) {
	forward := quiet.EndMinutes
	backward := (quiet.StartMinutes - 1 + entity.MinutesPerDay) % entity.MinutesPerDay

	return FormatMinuteOfDay(forward), FormatMinuteOfDay(backward)
}

// ValidateQuietHours checks the quiet window is usable. Start equal to end is
// refused rather than guessed at: a zero-length window is either "no quiet
// hours at all" or "quiet all day", and those need opposite handling. A window
// that leaves too little of the day free is refused because it would make most
// send hours impossible to place, which BR-REM-4 would then have to cancel.
func ValidateQuietHours(quiet entity.QuietHours) error {
	if !quiet.Enabled {
		return nil
	}

	if quiet.StartMinutes < 0 || quiet.StartMinutes > entity.MaxQuietHoursMinute {
		return apperror.WithMessage(apperror.ErrReminderQuietHoursInvalid, "quietHours.startMinutes must be between 0 and 1439")
	}

	if quiet.EndMinutes < 0 || quiet.EndMinutes > entity.MaxQuietHoursMinute {
		return apperror.WithMessage(apperror.ErrReminderQuietHoursInvalid, "quietHours.endMinutes must be between 0 and 1439")
	}

	if quiet.StartMinutes == quiet.EndMinutes {
		return apperror.WithMessage(apperror.ErrReminderQuietHoursInvalid, "quietHours.startMinutes and endMinutes must differ")
	}

	allowed := AllowedMinutesPerDay(quiet)
	if allowed < entity.MinAllowedWindowMinute {
		return apperror.WithMessage(
			apperror.ErrReminderQuietHoursTooLong,
			"quietHours "+QuietHoursLabel(quiet)+" leaves "+strconv.Itoa(allowed)+
				" minutes free per day; at least "+strconv.Itoa(entity.MinAllowedWindowMinute)+" are required",
		)
	}

	return nil
}

// ResolveSendSlot returns the instant a reminder for one local day should be
// sent at, after moving it out of quiet hours (BR-REM-4).
//
// The preferred time is the chosen hour. If that falls inside quiet hours the
// two nearest allowed instants are the end of the window going forward and one
// minute before the window started going backward; the closer of the two wins,
// provided it is within MaxShift minutes and still on the same local day.
// Moving past midnight is never allowed: the local date is the unit the daily
// ceiling, the "already read today" check, and the slot uniqueness all key on.
//
// The bool is false when no allowed time qualifies, which means the reminder is
// cancelled rather than sent late.
func ResolveSendSlot(localDay time.Time, sendHour int, quiet entity.QuietHours, loc *time.Location) (time.Time, bool) {
	target := time.Date(localDay.Year(), localDay.Month(), localDay.Day(), sendHour, 0, 0, 0, loc)

	if !IsQuietAt(sendHour*60, quiet) {
		return target, true
	}

	start, end := quietWindowBounds(target, quiet, loc)
	forward := end
	backward := start.Add(-time.Minute)

	var (
		best      time.Time
		bestDelta time.Duration
		found     bool
	)

	for _, candidate := range []time.Time{forward, backward} {
		if !entity.SameLocalDay(candidate, localDay, loc) {
			continue
		}

		delta := candidate.Sub(target)
		if delta < 0 {
			delta = -delta
		}

		if delta > time.Duration(entity.MaxShiftMinutes)*time.Minute {
			continue
		}

		if !found || delta < bestDelta {
			best = candidate
			bestDelta = delta
			found = true
		}
	}

	return best, found
}

// NextSendSlot returns the first allowed send instant after the given moment,
// looking at today first and then tomorrow. The bool is false when neither day
// has a usable slot, which is a scheduling state the caller records rather than
// retries.
func NextSendSlot(from time.Time, sendHour int, quiet entity.QuietHours, loc *time.Location) (time.Time, bool) {
	if slot, ok := ResolveSendSlot(from.In(loc), sendHour, quiet, loc); ok && slot.After(from) {
		return slot, true
	}

	tomorrow := from.In(loc).AddDate(0, 0, 1)
	if slot, ok := ResolveSendSlot(tomorrow, sendHour, quiet, loc); ok {
		return slot, true
	}

	return time.Time{}, false
}

// quietWindowBounds returns the start and end instants of the quiet window that
// contains the target, resolving a wrapping window to the right pair of days.
func quietWindowBounds(target time.Time, quiet entity.QuietHours, loc *time.Location) (time.Time, time.Time) {
	year, month, day := target.In(loc).Date()

	startToday := time.Date(year, month, day, quiet.StartMinutes/60, quiet.StartMinutes%60, 0, 0, loc)
	endToday := time.Date(year, month, day, quiet.EndMinutes/60, quiet.EndMinutes%60, 0, 0, loc)

	if quiet.StartMinutes < quiet.EndMinutes {
		return startToday, endToday
	}

	if minuteOfDay(target, loc) >= quiet.StartMinutes {
		return startToday, endToday.AddDate(0, 0, 1)
	}

	return startToday.AddDate(0, 0, -1), endToday
}

func minuteOfDay(value time.Time, loc *time.Location) int {
	local := value.In(loc)
	return local.Hour()*60 + local.Minute()
}

// FormatMinuteOfDay renders a minute offset as HH:MM, for the read model.
func FormatMinuteOfDay(minuteOfDay int) string {
	hour := minuteOfDay / 60
	minute := minuteOfDay % 60

	return time.Date(2000, 1, 1, hour, minute, 0, 0, time.UTC).Format("15:04")
}

// FormatClock renders just the clock part of an instant, for the read model.
func FormatClock(value time.Time, loc *time.Location) string {
	return value.In(loc).Format("15:04")
}
