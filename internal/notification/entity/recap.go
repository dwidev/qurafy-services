package entity

import "time"

// The weekly recap fires once a week, on Monday morning, read in each reader's
// local timezone. Like the daily verse hour it is not a per-reader setting: the
// recap summarises a shared calendar week, so there is nothing to personalise.
// Quiet hours may still shift the actual instant out of the window.
const (
	// WeeklyRecapSendWeekday is the day the recap goes out. Monday is the first
	// working morning after the week it summarises, which is when a look back is
	// most useful.
	WeeklyRecapSendWeekday = time.Monday
	// WeeklyRecapSendHour is the hour, in the reader's local timezone.
	WeeklyRecapSendHour = 6
)

// WeeklyRecapDedupKey is the idempotency key for one reader's recap of one week.
// The week start (a Monday) identifies the week, so a fan-out that runs twice
// writes one row and a reader never receives the same week twice.
func WeeklyRecapDedupKey(weekStart time.Time) string {
	year, month, day := weekStart.Date()

	return "recap:" + time.Date(year, month, day, 0, 0, 0, 0, time.UTC).Format("2006-01-02")
}

// WeeklyRecapSummary is the slice of the weekly recap a message may use. It is
// deliberately numbers-only: no plan name, no surah, no reflection, nothing that
// could carry a note or a personal reason (BR-NOTIF-4). It is what the recap
// domain hands over so the copy can name the week's shape without the
// notification domain reading recap tables.
type WeeklyRecapSummary struct {
	// WeekStart is the Monday the recap covers, and the key that makes the row
	// idempotent.
	WeekStart time.Time
	// WeekLabel is the human range, e.g. "1 - 7 Sep 2026".
	WeekLabel string
	// ActiveDays is how many days held a reading. A recap with zero active days
	// is empty and is not sent at all.
	ActiveDays int
	// TotalPagesRead is the week's page total.
	TotalPagesRead int
	// TotalDurationMinutes is the week's reading time in minutes.
	TotalDurationMinutes int
	// TargetMetDays is how many days met the reader's own target.
	TargetMetDays int
}

// IsEmpty reports whether there is nothing worth reporting. An empty week has no
// row and no push: a Monday message about a week the reader did not read would
// be a scold, and BR-NOTIF-3 rules that out.
func (s WeeklyRecapSummary) IsEmpty() bool {
	return s.ActiveDays == 0
}
