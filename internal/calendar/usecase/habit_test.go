package usecase

import (
	"context"
	"testing"
	"time"

	"qurafy-services/internal/calendar/entity"
)

// Habit di kalender: satu baris per habit yang punya entry pada tanggal itu,
// dengan status done/inProgress ditentukan di SQL (source palsu meniru baris
// yang sudah diagregasi database — usecase tidak menghitung ulang status).

func habitRow(id string, date time.Time, mode string, target *int, value int, done bool) entity.HabitEntryRow {
	return entity.HabitEntryRow{
		HabitID:   id,
		EntryDate: date,
		Title:     "Habit " + id,
		IconKey:   "star",
		Mode:      mode,
		Target:    target,
		Value:     value,
		IsDone:    done,
	}
}

func TestCalendar_HabitDay_PastUndoneIsMissed(t *testing.T) {
	today := testToday()
	yesterday := today.AddDate(0, 0, -1)
	target := 5

	src := &fakeSource{
		habits: []entity.HabitEntryRow{
			habitRow("h1", yesterday, "done", nil, 0, false),          // untouched -> missed
			habitRow("h2", yesterday, "increment", &target, 2, false), // partial but past -> missed
			habitRow("h3", yesterday, "done", nil, 1, true),           // completed -> done
		},
	}
	svc := New(src).WithToday(func(*time.Location) time.Time { return today })

	resp, err := svc.Day(context.Background(), "u1", yesterday, utc)
	if err != nil {
		t.Fatalf("Day() error = %v", err)
	}

	want := []string{"missed", "missed", "done"}
	if len(resp.Habits) != len(want) {
		t.Fatalf("expected %d habits, got %d", len(want), len(resp.Habits))
	}
	for i, w := range want {
		if resp.Habits[i].Status != w {
			t.Errorf("habits[%d].status = %q, want %q", i, resp.Habits[i].Status, w)
		}
	}
}

func TestCalendar_HabitDay_EmitsPerDate(t *testing.T) {
	d := testToday()
	target := 5

	src := &fakeSource{
		habits: []entity.HabitEntryRow{
			habitRow("h1", d, "increment", &target, 5, true),  // target met
			habitRow("h2", d, "increment", &target, 2, false), // in progress
			habitRow("h3", d, "done", nil, 0, false),          // untouched -> pending
			habitRow("h4", d.AddDate(0, 0, 1), "done", nil, 1, true),
		},
	}
	svc := New(src).WithToday(func(*time.Location) time.Time { return d })

	resp, err := svc.Day(context.Background(), "u1", d, utc)
	if err != nil {
		t.Fatalf("Day() error = %v", err)
	}

	if len(resp.Habits) != 3 {
		t.Fatalf("expected 3 habits on the date, got %d", len(resp.Habits))
	}
	if resp.Habits[0].Status != "done" {
		t.Errorf("habits[0].status = %q, want done", resp.Habits[0].Status)
	}
	if resp.Habits[1].Status != "inProgress" {
		t.Errorf("habits[1].status = %q, want inProgress", resp.Habits[1].Status)
	}
	if resp.Habits[2].Status != "pending" {
		t.Errorf("habits[2].status = %q, want pending (untouched habit still shown)", resp.Habits[2].Status)
	}
	if resp.Habits[1].Value != 2 || resp.Habits[1].Target == nil || *resp.Habits[1].Target != 5 {
		t.Errorf("increment progress not carried: %+v", resp.Habits[1])
	}
	// Habits are separate from schedules: they must not inflate counts.
	if resp.Counts.Total != 0 {
		t.Errorf("counts.total = %d, want 0 (habits are not schedules)", resp.Counts.Total)
	}
}

func TestCalendar_HabitMonth_EmitsPerDay(t *testing.T) {
	from := time.Date(2026, 10, 1, 0, 0, 0, 0, utc)
	to := time.Date(2026, 10, 31, 0, 0, 0, 0, utc)
	d := time.Date(2026, 10, 12, 0, 0, 0, 0, utc)

	src := &fakeSource{
		habits: []entity.HabitEntryRow{habitRow("h1", d, "done", nil, 1, true)},
	}
	svc := New(src)

	resp, err := svc.Month(context.Background(), "u1", from, to, utc)
	if err != nil {
		t.Fatalf("Month() error = %v", err)
	}

	for _, day := range resp.Days {
		if day.Date == "2026-10-12" {
			if len(day.Habits) != 1 {
				t.Fatalf("expected 1 habit on 10-12, got %d", len(day.Habits))
			}
			return
		}
	}
	t.Fatal("date 2026-10-12 not found in month days")
}

func TestCalendar_HabitWeek_MarksSystemAndContent(t *testing.T) {
	d := testToday() // 2026-10-15, Kamis

	src := &fakeSource{
		habits: []entity.HabitEntryRow{habitRow("h1", d, "done", nil, 1, true)},
	}
	svc := New(src).WithToday(func(*time.Location) time.Time { return d })

	resp, err := svc.Week(context.Background(), "u1", d, 0, utc)
	if err != nil {
		t.Fatalf("Week() error = %v", err)
	}

	for _, day := range resp.Days {
		if day.Date != "2026-10-15" {
			continue
		}
		if !day.HasContent {
			t.Error("hasContent must be true on a habit day")
		}
		found := false
		for _, s := range day.Systems {
			if s == "habit" {
				found = true
			}
		}
		if !found {
			t.Errorf("systems = %v, want to include habit", day.Systems)
		}
		return
	}
	t.Fatal("date 2026-10-15 not found in week days")
}
