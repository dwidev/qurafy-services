// Package quiethours holds the pure arithmetic of the do-not-disturb window and
// of placing a send instant outside it. It lives in pkg because two domains need
// it — the reminder scheduler and the notification scheduler — and a second
// implementation of the same shift rule would be a second set of bugs.
//
// Everything here is free of I/O and of the clock, so the whole package is
// table-testable.
package quiethours

import "time"

// QuietHours is a local-time window during which no push may arrive. It is
// expressed in minutes from local midnight so it can wrap past midnight, which
// is the normal case for a sleep window. Start equal to end is rejected at
// validation because a zero-length window has no unambiguous meaning.
type QuietHours struct {
	Enabled      bool
	StartMinutes int
	EndMinutes   int
}

// Bounds on the settings, mirroring the database constraints.
const (
	MinutesPerDay          = 24 * 60
	MaxQuietHoursMinute    = MinutesPerDay - 1
	MinAllowedWindowMinute = 240
	MaxShiftMinutes        = 120
)

// IsQuietAt reports whether a minute of the local day falls inside the quiet
// window. The window is half-open, [start, end), so the minute it ends on is
// allowed again.
func IsQuietAt(minuteOfDay int, quiet QuietHours) bool {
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
func QuietWindowMinutes(quiet QuietHours) int {
	if !quiet.Enabled || quiet.StartMinutes == quiet.EndMinutes {
		return 0
	}

	if quiet.StartMinutes < quiet.EndMinutes {
		return quiet.EndMinutes - quiet.StartMinutes
	}

	return (MinutesPerDay - quiet.StartMinutes) + quiet.EndMinutes
}

// AllowedMinutesPerDay is how much of the day is left outside the quiet window,
// which is the budget the send time has to fit into.
func AllowedMinutesPerDay(quiet QuietHours) int {
	return MinutesPerDay - QuietWindowMinutes(quiet)
}

// Label renders the window as "22:00-04:30" for error messages the app can show
// as-is.
func Label(quiet QuietHours) string {
	return FormatMinuteOfDay(quiet.StartMinutes) + "-" + FormatMinuteOfDay(quiet.EndMinutes)
}

// NearestAllowedClockTimes returns the two clock times closest to a quiet window:
// the minute it ends on, and the minute before it starts. They are the only
// answers that make sense when a chosen send hour cannot be placed, so an error
// message can name them and let the app offer a real alternative.
func NearestAllowedClockTimes(quiet QuietHours) (string, string) {
	forward := quiet.EndMinutes
	backward := (quiet.StartMinutes - 1 + MinutesPerDay) % MinutesPerDay

	return FormatMinuteOfDay(forward), FormatMinuteOfDay(backward)
}

// ResolveSendSlot returns the instant a send for one local day should happen at,
// after moving it out of quiet hours.
//
// The preferred time is the chosen hour. If that falls inside quiet hours the
// two nearest allowed instants are the end of the window going forward and one
// minute before the window started going backward; the closer of the two wins,
// provided it is within MaxShift minutes and still on the same local day.
// Moving past midnight is never allowed: the local date is the unit the daily
// ceiling, the "already read today" check, and the slot uniqueness all key on.
//
// The bool is false when no allowed time qualifies, which means the send is
// cancelled rather than sent late.
func ResolveSendSlot(localDay time.Time, sendHour int, quiet QuietHours, loc *time.Location) (time.Time, bool) {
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
		if !SameLocalDay(candidate, localDay, loc) {
			continue
		}

		delta := candidate.Sub(target)
		if delta < 0 {
			delta = -delta
		}

		if delta > time.Duration(MaxShiftMinutes)*time.Minute {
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
func NextSendSlot(from time.Time, sendHour int, quiet QuietHours, loc *time.Location) (time.Time, bool) {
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
func quietWindowBounds(target time.Time, quiet QuietHours, loc *time.Location) (time.Time, time.Time) {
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

// FormatMinuteOfDay renders a minute offset as HH:MM, for read models.
func FormatMinuteOfDay(minuteOfDay int) string {
	hour := minuteOfDay / 60
	minute := minuteOfDay % 60

	return time.Date(2000, 1, 1, hour, minute, 0, 0, time.UTC).Format("15:04")
}

// FormatClock renders just the clock part of an instant, for read models.
func FormatClock(value time.Time, loc *time.Location) string {
	return value.In(loc).Format("15:04")
}

// SameLocalDay reports whether two instants fall on the same local calendar day.
func SameLocalDay(a, b time.Time, loc *time.Location) bool {
	ay, am, ad := a.In(loc).Date()
	by, bm, bd := b.In(loc).Date()
	return ay == by && am == bm && ad == bd
}

// LocalDateOf returns the calendar date of an instant in the user's location,
// normalised to midnight UTC so it compares and stores as a plain date.
func LocalDateOf(value time.Time, loc *time.Location) time.Time {
	local := value.In(loc)
	return time.Date(local.Year(), local.Month(), local.Day(), 0, 0, 0, 0, time.UTC)
}
