package repository

import (
	"time"

	"qurafy-services/internal/analytics/entity"
	"qurafy-services/pkg/timeutil"
)

// nextReadingStreak advances the personal reading streak for a session recorded
// on actDate.
//
// A day already counted on the same date changes nothing. A session on the next
// day, or after a gap made only of paused days, continues the streak. Any other
// gap is a break: the streak restarts at 1, which is what the analytics summary
// must show after the reader starts over.
func nextReadingStreak(current, longest, activeDays int, lastActive *time.Time, actDate time.Time, pauseRanges entity.PauseRanges) (int, int, int) {
	if lastActive == nil {
		return 1, max(longest, 1), 1
	}

	last := timeutil.DateOnly(*lastActive)
	today := timeutil.DateOnly(actDate)

	switch {
	case last.Equal(today):
		// Second session of the day; the day is already counted.

	case last.Equal(today.AddDate(0, 0, -1)) || pauseRanges.FreezesGap(last, today):
		current++
		activeDays++

	default:
		current = 1
		activeDays++
	}

	if current > longest {
		longest = current
	}

	return current, longest, activeDays
}
