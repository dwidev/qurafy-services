package entity

import "time"

// PauseRange is an inclusive window during which a khatam plan was paused.
type PauseRange struct {
	StartDate time.Time
	EndDate   time.Time
}

// PauseRanges is the analytics view of the pause history. The streak treats a gap
// that falls entirely inside a pause as frozen: it neither breaks the streak nor
// extends it (BR-PAUSE-7).
type PauseRanges []PauseRange

// FreezesGap reports whether every day strictly between lastActive and activityDate
// lies inside a pause window. Both bounds are expected to be user-local dates
// normalised to midnight.
func (ranges PauseRanges) FreezesGap(lastActive, activityDate time.Time) bool {
	from := lastActive.AddDate(0, 0, 1)
	if !from.Before(activityDate) {
		return false
	}

	for day := from; day.Before(activityDate); day = day.AddDate(0, 0, 1) {
		if !ranges.contains(day) {
			return false
		}
	}

	return true
}

// Covers reports whether a day falls inside one of the pause windows.
func (ranges PauseRanges) Covers(day time.Time) bool {
	return ranges.contains(day)
}

func (ranges PauseRanges) contains(day time.Time) bool {
	for _, window := range ranges {
		if !day.Before(window.StartDate) && !day.After(window.EndDate) {
			return true
		}
	}

	return false
}
