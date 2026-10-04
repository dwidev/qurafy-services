package timeutil_test

import (
	"context"
	"testing"
	"time"

	"qurafy-services/pkg/timeutil"
)

func TestDateOnly(t *testing.T) {
	input := time.Date(2026, 9, 8, 15, 30, 45, 12345, time.FixedZone("WIB", 7*3600))
	date := timeutil.DateOnly(input)

	if date.Hour() != 0 || date.Minute() != 0 || date.Second() != 0 || date.Nanosecond() != 0 {
		t.Errorf("expected midnight, got %v", date)
	}

	if date.Location() != time.UTC {
		t.Errorf("expected UTC location, got %v", date.Location())
	}
}

func TestToday_WithContextLocation(t *testing.T) {
	locWIT, err := time.LoadLocation("Asia/Jayapura")
	if err != nil {
		t.Fatalf("failed to load location: %v", err)
	}

	ctx := timeutil.WithLocation(context.Background(), locWIT)
	today := timeutil.Today(ctx)
	expected := timeutil.TodayIn(locWIT)

	if !today.Equal(expected) {
		t.Errorf("expected %v, got %v", expected, today)
	}
}

func TestParseDate(t *testing.T) {
	parsed, err := timeutil.ParseDate("2026-09-08")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if parsed.Year() != 2026 || parsed.Month() != 9 || parsed.Day() != 8 {
		t.Errorf("expected 2026-09-08, got %v", parsed)
	}

	_, err = timeutil.ParseDate("invalid-date")
	if err == nil {
		t.Error("expected error for invalid date, got nil")
	}
}

func TestParseDateTime(t *testing.T) {
	parsed, err := timeutil.ParseDateTime("2026-09-08T15:00:00Z")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if parsed.Year() != 2026 || parsed.Hour() != 15 {
		t.Errorf("expected 2026-09-08 15:00:00Z, got %v", parsed)
	}
}

func TestFormatDate(t *testing.T) {
	date := time.Date(2026, 9, 8, 12, 0, 0, 0, time.UTC)
	str := timeutil.FormatDate(date)

	if str != "2026-09-08" {
		t.Errorf("expected 2026-09-08, got %s", str)
	}
}

func TestDateComparisons(t *testing.T) {
	today := timeutil.Today()
	yesterday := today.Add(-24 * time.Hour)
	tomorrow := today.Add(24 * time.Hour)

	if !timeutil.IsToday(today) {
		t.Error("expected IsToday to be true for Today()")
	}

	if !timeutil.IsPast(yesterday) {
		t.Error("expected IsPast to be true for yesterday")
	}

	if !timeutil.IsFuture(tomorrow) {
		t.Error("expected IsFuture to be true for tomorrow")
	}

	if !timeutil.EqualDate(today, today.Add(5*time.Hour)) {
		t.Error("expected EqualDate to be true for same day different hour")
	}

	if !timeutil.BeforeDate(yesterday, today) {
		t.Error("expected BeforeDate to be true for yesterday < today")
	}

	if !timeutil.AfterDate(tomorrow, today) {
		t.Error("expected AfterDate to be true for tomorrow > today")
	}
}

func TestDaysInclusive(t *testing.T) {
	start := time.Date(2026, 9, 1, 10, 0, 0, 0, time.UTC)
	end := time.Date(2026, 9, 30, 10, 0, 0, 0, time.UTC)

	days := timeutil.DaysInclusive(start, end)
	if days != 30 {
		t.Errorf("expected 30 days, got %d", days)
	}

	sameDay := timeutil.DaysInclusive(start, start)
	if sameDay != 1 {
		t.Errorf("expected 1 day for same day, got %d", sameDay)
	}
}

func TestDateOnly_UTCToWIB(t *testing.T) {
	// 2026-09-23 22:29:42 UTC is 2026-09-24 05:29:42 WIB
	utcTime := time.Date(2026, 9, 23, 22, 29, 42, 0, time.UTC)
	date := timeutil.DateOnly(utcTime)

	if date.Year() != 2026 || date.Month() != 9 || date.Day() != 24 {
		t.Errorf("expected 2026-09-24 for UTC time 22:29, got %v", date)
	}

	// With explicit context location
	locUTC := time.UTC
	ctx := timeutil.WithLocation(context.Background(), locUTC)
	dateInUTC := timeutil.DateOnly(utcTime, ctx)
	if dateInUTC.Day() != 23 {
		t.Errorf("expected 2026-09-23 with UTC context, got %v", dateInUTC)
	}
}

func TestWeekRangeFor(t *testing.T) {
	// Wednesday 2026-09-09 → week is Mon 2026-09-07 .. Sun 2026-09-13
	ref := time.Date(2026, 9, 9, 10, 0, 0, 0, time.UTC)
	start, end := timeutil.WeekRangeFor(ref)

	if start.Format(timeutil.DateFormat) != "2026-09-07" {
		t.Errorf("expected start 2026-09-07, got %s", start.Format(timeutil.DateFormat))
	}
	if end.Format(timeutil.DateFormat) != "2026-09-13" {
		t.Errorf("expected end 2026-09-13, got %s", end.Format(timeutil.DateFormat))
	}
	if end.Weekday() != time.Sunday {
		t.Errorf("expected end to be Sunday, got %s", end.Weekday())
	}
}

func TestWeekRangeOffset(t *testing.T) {
	today := time.Date(2026, 9, 9, 10, 0, 0, 0, time.UTC) // Wednesday

	start, end := timeutil.WeekRangeOffset(today, 0)
	if start.Format(timeutil.DateFormat) != "2026-09-07" || end.Format(timeutil.DateFormat) != "2026-09-13" {
		t.Errorf("offset 0: expected 2026-09-07..2026-09-13, got %s..%s",
			start.Format(timeutil.DateFormat), end.Format(timeutil.DateFormat))
	}

	start, end = timeutil.WeekRangeOffset(today, 1)
	if start.Format(timeutil.DateFormat) != "2026-08-31" || end.Format(timeutil.DateFormat) != "2026-09-06" {
		t.Errorf("offset 1: expected 2026-08-31..2026-09-06, got %s..%s",
			start.Format(timeutil.DateFormat), end.Format(timeutil.DateFormat))
	}

	start, end = timeutil.WeekRangeOffset(today, 2)
	if start.Format(timeutil.DateFormat) != "2026-08-24" || end.Format(timeutil.DateFormat) != "2026-08-30" {
		t.Errorf("offset 2: expected 2026-08-24..2026-08-30, got %s..%s",
			start.Format(timeutil.DateFormat), end.Format(timeutil.DateFormat))
	}

	// negative offsets clamp to the current week
	start, _ = timeutil.WeekRangeOffset(today, -3)
	if start.Format(timeutil.DateFormat) != "2026-09-07" {
		t.Errorf("negative offset: expected clamp to 2026-09-07, got %s", start.Format(timeutil.DateFormat))
	}
}

func TestMonthRange(t *testing.T) {
	start, end := timeutil.MonthRange(2026, time.February)
	if start.Format(timeutil.DateFormat) != "2026-02-01" || end.Format(timeutil.DateFormat) != "2026-02-28" {
		t.Errorf("February 2026: expected 2026-02-01..2026-02-28, got %s..%s",
			start.Format(timeutil.DateFormat), end.Format(timeutil.DateFormat))
	}

	// leap year
	start, end = timeutil.MonthRange(2024, time.February)
	if end.Format(timeutil.DateFormat) != "2024-02-29" {
		t.Errorf("February 2024: expected leap day 2024-02-29, got %s", end.Format(timeutil.DateFormat))
	}

	start, end = timeutil.MonthRange(2026, time.December)
	if start.Format(timeutil.DateFormat) != "2026-12-01" || end.Format(timeutil.DateFormat) != "2026-12-31" {
		t.Errorf("December 2026: expected 2026-12-01..2026-12-31, got %s..%s",
			start.Format(timeutil.DateFormat), end.Format(timeutil.DateFormat))
	}
}

func TestSecondsToMinutes(t *testing.T) {
	tests := []struct {
		name    string
		seconds int
		want    int
	}{
		{"zero", 0, 0},
		{"negative", -10, 0},
		{"1 second min 1 min", 1, 1},
		{"29 seconds min 1 min", 29, 1},
		{"30 seconds rounds to 1 min", 30, 1},
		{"59 seconds rounds to 1 min", 59, 1},
		{"60 seconds exactly 1 min", 60, 1},
		{"89 seconds rounds to 1 min", 89, 1},
		{"90 seconds rounds to 2 min", 90, 2},
		{"420 seconds exactly 7 min", 420, 7},
		{"421 seconds (7m 1s) rounds to 7 min", 421, 7},
		{"432 seconds (7m 12s) rounds to 7 min", 432, 7},
		{"449 seconds (7m 29s) rounds to 7 min", 449, 7},
		{"450 seconds (7m 30s) rounds to 8 min", 450, 8},
		{"479 seconds (7m 59s) rounds to 8 min", 479, 8},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := timeutil.SecondsToMinutes(tt.seconds)
			if got != tt.want {
				t.Errorf("SecondsToMinutes(%d) = %d, want %d", tt.seconds, got, tt.want)
			}
		})
	}
}
