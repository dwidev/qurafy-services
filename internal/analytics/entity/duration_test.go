package entity_test

import (
	"testing"

	"qurafy-services/internal/analytics/entity"
	calendarentity "qurafy-services/internal/calendar/entity"
	grouventity "qurafy-services/internal/group/entity"
)

// TestNewDurationSmallValuesStaySmall guards the regression where any positive
// duration below 30 seconds was reported as a full minute. Seven days of six
// seconds used to surface as "7 menit" for 42 seconds of reading.
func TestNewDurationSmallValuesStaySmall(t *testing.T) {
	tests := []struct {
		seconds int
		minutes int
	}{
		{0, 0},
		{1, 0},
		{6, 0},
		{29, 0},
		{30, 1},
		{59, 1},
		{60, 1},
		{89, 1},
		{90, 2},
	}

	for _, tt := range tests {
		got := entity.NewDuration(tt.seconds)
		if got.Seconds != tt.seconds {
			t.Errorf("NewDuration(%d).Seconds = %d, want %d", tt.seconds, got.Seconds, tt.seconds)
		}
		if got.Minutes != tt.minutes {
			t.Errorf("NewDuration(%d).Minutes = %d, want %d", tt.seconds, got.Minutes, tt.minutes)
		}
	}
}

// TestNewDurationNeverInventsActivity pins the empty-state contract: a duration
// built from zero (or a negative, which must never reach the wire) is entirely
// zero so the client renders "belum ada bacaan", not "0 menit baca".
func TestNewDurationNeverInventsActivity(t *testing.T) {
	for _, seconds := range []int{0, -1, -3600} {
		got := entity.NewDuration(seconds)
		if got != (entity.Duration{}) {
			t.Errorf("NewDuration(%d) = %+v, want zero Duration", seconds, got)
		}
	}
}

// TestNewDurationSecondsIsSourceOfTruth locks the invariant that matters for
// correctness: seconds is never rounded, so a caller that sums daily seconds
// gets exactly the total seconds. minutes/hours are display conveniences and
// rounding them per row then summing can legitimately differ by <1 minute per
// row — that is arithmetic, not drift we can remove.
func TestNewDurationSecondsIsSourceOfTruth(t *testing.T) {
	daily := []int{29, 29, 29, 29, 29, 29, 29}

	totalSeconds := 0
	for _, seconds := range daily {
		totalSeconds += entity.NewDuration(seconds).Seconds
	}

	total := entity.NewDuration(totalSeconds)
	if total.Seconds != totalSeconds {
		t.Fatalf("total seconds = %d, want %d", total.Seconds, totalSeconds)
	}
	if total.Seconds != 203 {
		t.Fatalf("summed seconds = %d, want 203", total.Seconds)
	}

	// The per-day minutes must not exceed what the seconds can justify: the old
	// minimum-1-minute rule reported 1 minute per day (7 total) for 203 seconds.
	sumOfDailyMinutes := 0
	for _, seconds := range daily {
		sumOfDailyMinutes += entity.NewDuration(seconds).Minutes
	}
	if sumOfDailyMinutes != 0 {
		t.Errorf("sum of daily minutes = %d, want 0 (7x29s never reaches a minute)", sumOfDailyMinutes)
	}
	if total.Minutes != 3 {
		t.Errorf("total minutes = %d, want 3", total.Minutes)
	}
}

// TestNewDurationHoursDerivedFromMinutes keeps hours from contradicting minutes.
// Hours carries one decimal, so 57-62 minutes all display as 1.0 hour; the
// point of this test is that hours is never computed from a different base
// than minutes (the old code rounded 3540s to 1.0h while reporting 59 minutes).
func TestNewDurationHoursDerivedFromMinutes(t *testing.T) {
	tests := []struct {
		seconds int
		minutes int
		hours   float64
	}{
		{1800, 30, 0.5},
		{3600, 60, 1.0},
		{5400, 90, 1.5},
		{7200, 120, 2.0},
	}

	for _, tt := range tests {
		got := entity.NewDuration(tt.seconds)
		if got.Minutes != tt.minutes {
			t.Errorf("NewDuration(%d).Minutes = %d, want %d", tt.seconds, got.Minutes, tt.minutes)
		}
		if got.Hours != tt.hours {
			t.Errorf("NewDuration(%d).Hours = %v, want %v", tt.seconds, got.Hours, tt.hours)
		}
	}
}

// TestDurationParityAcrossPackages prevents the three copy-pasted Duration
// builders from drifting apart again. Recap reads analytics' builder, but group
// and calendar carry their own copies, so a fix applied to one must land in all.
func TestDurationParityAcrossPackages(t *testing.T) {
	samples := []int{0, 1, 6, 29, 30, 60, 89, 90, 179, 180, 1740, 1800, 3540, 3600, 7200, 360000}

	for _, seconds := range samples {
		analytics := entity.NewDuration(seconds)
		group := grouventity.NewDuration(seconds)
		calendar := calendarentity.NewDuration(seconds)

		if group.Seconds != analytics.Seconds || group.Minutes != analytics.Minutes || group.Hours != analytics.Hours {
			t.Errorf("group.NewDuration(%d) = %+v, analytics = %+v", seconds, group, analytics)
		}
		if calendar.Seconds != analytics.Seconds || calendar.Minutes != analytics.Minutes || calendar.Hours != analytics.Hours {
			t.Errorf("calendar.NewDuration(%d) = %+v, analytics = %+v", seconds, calendar, analytics)
		}
	}
}

// TestNewDurationMinutesNeverExceedRoundedSeconds makes sure the display value
// can never overstate the reading time by more than the rounding unit itself.
func TestNewDurationMinutesNeverExceedRoundedSeconds(t *testing.T) {
	for seconds := 0; seconds <= 7200; seconds += 7 {
		got := entity.NewDuration(seconds)

		// minutes*60 must stay within half a minute of the true seconds.
		diff := got.Minutes*60 - seconds
		if diff > 30 || diff < -30 {
			t.Fatalf("NewDuration(%d).Minutes = %d overstates by %ds", seconds, got.Minutes, diff)
		}
	}
}
