package usecase

import (
	"context"
	"testing"
	"time"

	"qurafy-services/internal/calendar/entity"
)

// TestMonth_MultiSlotPerDay_BucketsByIdentity guards the Prioritas 7 pre-index:
// with several group slots on the same date (across assignees) and across several
// days, each day must see exactly its own slots, GroupDayStatus must be fed the
// whole day's set, and only slots the reader may see (own or open-for-relay) are
// emitted. This is the shape the old O(days×slots²) scan produced, so it proves
// the O(days+slots) buckets are equivalent.
func TestMonth_MultiSlotPerDay_BucketsByIdentity(t *testing.T) {
	me := "u1"
	other := "u2"

	day1 := time.Date(2026, 10, 14, 0, 0, 0, 0, utc)
	day2 := time.Date(2026, 10, 15, 0, 0, 0, 0, utc) // today
	day3 := time.Date(2026, 10, 16, 0, 0, 0, 0, utc)

	src := &fakeSource{
		groups: []entity.GroupInfoRow{{GroupID: "g1", Name: "Grup", IsStarted: true, MemberCount: 3}},
		slots: []entity.GroupSlot{
			// Day 1: both done -> group "completed". One mine, one not mine and
			// not open, so only one entry is emitted.
			{ID: "d1a", GroupID: "g1", AssigneeID: &me, DayNumber: 1, ScheduledDate: day1, Status: "done", StartSurah: 2, StartAyah: 1},
			{ID: "d1b", GroupID: "g1", AssigneeID: &other, DayNumber: 1, ScheduledDate: day1, Status: "done", StartSurah: 2, StartAyah: 2},
			// Day 2 (today): one done, one scheduled, both mine -> "partial".
			{ID: "d2a", GroupID: "g1", AssigneeID: &me, DayNumber: 2, ScheduledDate: day2, Status: "done", StartSurah: 2, StartAyah: 3},
			{ID: "d2b", GroupID: "g1", AssigneeID: &me, DayNumber: 2, ScheduledDate: day2, Status: "scheduled", StartSurah: 2, StartAyah: 4},
			// Day 3: not mine but open for relay -> emitted, "upcoming".
			{ID: "d3a", GroupID: "g1", AssigneeID: &other, DayNumber: 3, ScheduledDate: day3, Status: "scheduled", OpenForRelay: true, StartSurah: 2, StartAyah: 5},
		},
	}

	svc := New(src).WithToday(func(*time.Location) time.Time { return day2 })

	resp, err := svc.Month(context.Background(), me, day1, day3, utc)
	if err != nil {
		t.Fatalf("Month() error = %v", err)
	}

	if len(resp.Days) != 3 {
		t.Fatalf("expected 3 days, got %d", len(resp.Days))
	}

	type want struct {
		emitted int
		status  string
	}

	wants := []want{
		{emitted: 1, status: "completed"}, // day 1: one visible, both slots done
		{emitted: 2, status: "partial"},   // day 2: both mine, one done
		{emitted: 1, status: "upcoming"},  // day 3: relay-open slot visible
	}

	for i, w := range wants {
		day := resp.Days[i]

		groupEntries := 0

		for _, s := range day.Schedules {
			if s.System != "group" {
				continue
			}

			groupEntries++

			if s.Status != w.status {
				t.Errorf("day %d status = %q, want %q", i+1, s.Status, w.status)
			}
		}

		if groupEntries != w.emitted {
			t.Errorf("day %d emitted %d group entries, want %d", i+1, groupEntries, w.emitted)
		}
	}
}
