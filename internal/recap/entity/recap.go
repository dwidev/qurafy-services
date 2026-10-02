package entity

import "time"

// DailyStat captures the per-date aggregate stats needed to build a weekly recap.
// Deliberately contains only numbers and flags — no reflection, note, or pauseReason
// (MR-21 allowlist).
type DailyStat struct {
	Date            time.Time
	DurationSeconds int
	PagesRead       int
	VersesRead      int
	SessionCount    int
	IsTargetMet     bool
}

// PauseRange is an inclusive window during which a khatam plan was paused.
type PauseRange struct {
	StartDate time.Time
	EndDate   time.Time
}

// PauseRanges represents multiple pause windows for a user.
type PauseRanges []PauseRange

// Covers reports whether a day falls inside one of the pause windows.
func (ranges PauseRanges) Covers(day time.Time) bool {
	for _, window := range ranges {
		if !day.Before(window.StartDate) && !day.After(window.EndDate) {
			return true
		}
	}
	return false
}

// DailyRecap is a single day in the weekly recap breakdown (always 7 items).
type DailyRecap struct {
	Date            string `json:"date"`
	DayName         string `json:"dayName"`
	Status          string `json:"status"` // "completed" | "paused" | "missed" | "today" | "upcoming"
	DurationMinutes int    `json:"durationMinutes"`
	PagesRead       int    `json:"pagesRead"`
	IsTargetMet     bool   `json:"isTargetMet"`
}

// WeeklyRecap represents the in-app Monday morning recap. It exposes only
// allowable aggregate data, explicitly marking empty state when there was no
// reading activity (MR-21, BR-RECAP).
type WeeklyRecap struct {
	WeekStart            string       `json:"weekStart"`
	WeekEnd              string       `json:"weekEnd"`
	WeekLabel            string       `json:"weekLabel"`
	IsEmpty              bool         `json:"isEmpty"`
	TotalDurationMinutes int          `json:"totalDurationMinutes"`
	TotalPagesRead       int          `json:"totalPagesRead"`
	ActiveDays           int          `json:"activeDays"`
	TargetMetDays        int          `json:"targetMetDays"`
	MissedDays           int          `json:"missedDays"`
	PausedDays           int          `json:"pausedDays"`
	DailyBreakdown       []DailyRecap `json:"dailyBreakdown"`
}
