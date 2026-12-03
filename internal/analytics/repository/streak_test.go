package repository

import (
	"testing"
	"time"

	"qurafy-services/internal/analytics/entity"
)

func day(offset int) time.Time {
	base := time.Date(2026, 12, 10, 0, 0, 0, 0, time.UTC)

	return base.AddDate(0, 0, offset)
}

// A missed day is a break: the next sessions starts the streak at 1, and the
// analytics summary therefore resets instead of continuing the old number.
func TestNextReadingStreak_BreakRestartsAtOne(t *testing.T) {
	last := day(-3)
	today := day(0)

	current, longest, activeDays := nextReadingStreak(7, 14, 30, &last, today, nil)

	if current != 1 {
		t.Errorf("current = %d, want 1 after a missed day", current)
	}

	if longest != 14 {
		t.Errorf("longest = %d, want the record to stay 14", longest)
	}

	if activeDays != 31 {
		t.Errorf("activeDays = %d, want 31", activeDays)
	}
}

func TestNextReadingStreak_ContinuesOnNextDay(t *testing.T) {
	last := day(-1)

	current, _, activeDays := nextReadingStreak(7, 14, 30, &last, day(0), nil)

	if current != 8 || activeDays != 31 {
		t.Errorf("current, activeDays = %d, %d; want 8, 31", current, activeDays)
	}
}

func TestNextReadingStreak_SameDayDoesNotCountTwice(t *testing.T) {
	last := day(0)

	current, _, activeDays := nextReadingStreak(7, 14, 30, &last, day(0), nil)

	if current != 7 || activeDays != 30 {
		t.Errorf("current, activeDays = %d, %d; want 7, 30", current, activeDays)
	}
}

func TestNextReadingStreak_PausedGapIsFrozen(t *testing.T) {
	last := day(-4)
	pauses := entity.PauseRanges{
		{StartDate: day(-3), EndDate: day(-1)},
	}

	current, _, _ := nextReadingStreak(7, 14, 30, &last, day(0), pauses)

	if current != 8 {
		t.Errorf("current = %d, want the paused gap to continue at 8", current)
	}
}

func TestNextReadingStreak_RaisesLongestOnNewRecord(t *testing.T) {
	last := day(-1)

	_, longest, _ := nextReadingStreak(7, 7, 30, &last, day(0), nil)

	if longest != 8 {
		t.Errorf("longest = %d, want 8", longest)
	}
}
