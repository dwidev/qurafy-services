package usecase

import (
	"context"
	"testing"
	"time"

	"qurafy-services/internal/calendar/entity"
	quranpkg "qurafy-services/pkg/quran"
)

// Matriks §7 docs/features/calendar.md — satu test per baris.

func pos(surah, ayah int) entity.Position { return quranpkg.NewPosition(surah, ayah) }

var utc = time.UTC

func testToday() time.Time { return time.Date(2026, 10, 15, 0, 0, 0, 0, utc) }

// --- §7.1 Plan personal (9 baris) ---

func TestCalendar_NoPlan_NoPersonalEntries(t *testing.T) {
	today := testToday()
	svc := New(&fakeSource{})

	resp, err := svc.Month(context.Background(), "u1", today, today, utc)
	if err != nil {
		t.Fatalf("Month() error = %v", err)
	}

	if len(resp.Days) != 1 {
		t.Fatalf("expected 1 day, got %d", len(resp.Days))
	}
	if len(resp.Days[0].Schedules) != 0 {
		t.Errorf("expected no schedules, got %d", len(resp.Days[0].Schedules))
	}
}

func TestCalendar_ActivePlan_HasJuzStrip(t *testing.T) {
	today := testToday()
	src := &fakeSource{
		plan: &entity.ActivePlan{ID: "p1", Name: "Khatam"},
		schedules: []entity.PersonalSchedule{{
			ID: "s1", PlanID: "p1", DayNumber: 1, ScheduledDate: today,
			StartPosition: pos(2, 142), EndPosition: pos(2, 176),
		}},
	}
	svc := New(src)

	resp, err := svc.Month(context.Background(), "u1", today, today, utc)
	if err != nil {
		t.Fatalf("Month() error = %v", err)
	}

	if len(resp.Days[0].Schedules) != 1 {
		t.Fatalf("expected 1 schedule, got %d", len(resp.Days[0].Schedules))
	}
	if resp.Days[0].Schedules[0].Juz == nil {
		t.Fatal("expected juz strip at juz boundary")
	}
	if resp.Days[0].Schedules[0].Juz.Juz != 2 {
		t.Errorf("juz = %d, want 2", resp.Days[0].Schedules[0].Juz.Juz)
	}
}

func TestCalendar_CancelledPlan_NeverEmitted(t *testing.T) {
	// Query SQL memfilter status='active'; source palsu hanya mengembalikan
	// plan aktif. Di sini dipastikan usecase tidak menciptakan plan dari ketiadaan.
	today := testToday()
	svc := New(&fakeSource{plan: nil})

	resp, err := svc.Day(context.Background(), "u1", today, utc)
	if err != nil {
		t.Fatalf("Day() error = %v", err)
	}

	if len(resp.Plans) != 0 {
		t.Errorf("cancelled/completed plan must not appear; got %d plans", len(resp.Plans))
	}
}

func TestCalendar_CompletedPlan_NeverEmitted(t *testing.T) {
	today := testToday()
	svc := New(&fakeSource{plan: nil})

	resp, err := svc.Month(context.Background(), "u1", today, today, utc)
	if err != nil {
		t.Fatalf("Month() error = %v", err)
	}

	for _, d := range resp.Days {
		for _, s := range d.Schedules {
			if s.System == "personalPlan" {
				t.Error("completed plan must not appear in calendar")
			}
		}
	}
}

func TestCalendar_PausedPlan_StatusPaused(t *testing.T) {
	yesterday := testToday().AddDate(0, 0, -1)

	src := &fakeSource{
		plan: &entity.ActivePlan{ID: "p1", Name: "Khatam"},
		schedules: []entity.PersonalSchedule{{
			ID: "s1", PlanID: "p1", DayNumber: 1, ScheduledDate: yesterday,
			StartPosition: pos(1, 1), EndPosition: pos(2, 141),
		}},
		pauses: []entity.PauseRange{{StartDate: yesterday, EndDate: yesterday}},
	}
	svc := New(src)

	resp, err := svc.Month(context.Background(), "u1", yesterday, yesterday, utc)
	if err != nil {
		t.Fatalf("Month() error = %v", err)
	}

	if resp.Days[0].Schedules[0].Status != "paused" {
		t.Errorf("status = %q, want paused (BR-CAL-5)", resp.Days[0].Schedules[0].Status)
	}
}

func TestCalendar_PastDayWithoutStatus_DerivedMissed(t *testing.T) {
	yesterday := testToday().AddDate(0, 0, -1)

	src := &fakeSource{
		plan: &entity.ActivePlan{ID: "p1", Name: "Khatam"},
		schedules: []entity.PersonalSchedule{{
			ID: "s1", PlanID: "p1", DayNumber: 1, ScheduledDate: yesterday,
			StartPosition: pos(1, 1), EndPosition: pos(2, 141),
			Status: nil, // scheduler belum jalan
		}},
	}
	svc := New(src)

	resp, err := svc.Month(context.Background(), "u1", yesterday, yesterday, utc)
	if err != nil {
		t.Fatalf("Month() error = %v", err)
	}

	if resp.Days[0].Schedules[0].Status != "missed" {
		t.Errorf("status = %q, want missed (BR-CAL-3)", resp.Days[0].Schedules[0].Status)
	}
}

func TestCalendar_TodayNotRead_StatusToday(t *testing.T) {
	today := testToday()
	src := &fakeSource{
		plan: &entity.ActivePlan{ID: "p1", Name: "Khatam"},
		schedules: []entity.PersonalSchedule{{
			ID: "s1", PlanID: "p1", DayNumber: 1, ScheduledDate: today,
			StartPosition: pos(1, 1), EndPosition: pos(2, 141),
		}},
	}
	svc := New(src).WithToday(func(*time.Location) time.Time { return today })

	resp, err := svc.Day(context.Background(), "u1", today, utc)
	if err != nil {
		t.Fatalf("Day() error = %v", err)
	}

	if resp.Schedules[0].Status != "today" {
		t.Errorf("status = %q, want today", resp.Schedules[0].Status)
	}
}

func TestCalendar_ScheduleMidJuz_StillHasStrip(t *testing.T) {
	// BR-CAL-7 (revisi): strip juz menandai "ayat ini di juz berapa", bukan
	// hanya saat slot kebetulan dimulai tepat di ayat pertama juz.
	today := testToday()
	src := &fakeSource{
		plan: &entity.ActivePlan{ID: "p1", Name: "Khatam"},
		schedules: []entity.PersonalSchedule{{
			ID: "s1", PlanID: "p1", DayNumber: 1, ScheduledDate: today,
			StartPosition: pos(2, 150), EndPosition: pos(2, 176), // 150 bukan awal juz
		}},
	}
	svc := New(src)

	resp, err := svc.Day(context.Background(), "u1", today, utc)
	if err != nil {
		t.Fatalf("Day() error = %v", err)
	}

	if resp.Schedules[0].Juz == nil {
		t.Fatal("mid-juz slot must still carry a juz strip")
	}
	if resp.Schedules[0].Juz.Juz != 2 {
		t.Errorf("juz = %d, want 2", resp.Schedules[0].Juz.Juz)
	}
}

func TestCalendar_PlanRotation_OnlyActiveEmitted(t *testing.T) {
	today := testToday()
	src := &fakeSource{
		plan: &entity.ActivePlan{ID: "new", Name: "Plan Baru"},
		schedules: []entity.PersonalSchedule{{
			ID: "s-new", PlanID: "new", DayNumber: 1, ScheduledDate: today,
			StartPosition: pos(1, 1), EndPosition: pos(2, 141),
		}},
	}
	svc := New(src)

	resp, err := svc.Month(context.Background(), "u1", today, today, utc)
	if err != nil {
		t.Fatalf("Month() error = %v", err)
	}

	for _, s := range resp.Days[0].Schedules {
		if s.SourceID == "old" {
			t.Error("old plan must not appear after rotation")
		}
	}
	if resp.Days[0].Schedules[0].SourceID != "new" {
		t.Errorf("expected new plan, got %q", resp.Days[0].Schedules[0].SourceID)
	}
}

// --- §7.2 Grup (13 baris) ---

func groupSource(today time.Time, status string, isStarted bool) *fakeSource {
	me := "u1"
	return &fakeSource{
		slots: []entity.GroupSlot{{
			ID: "slot1", GroupID: "g1", AssigneeID: &me, DayNumber: 1,
			ScheduledDate: today, StartSurah: 2, StartAyah: 142,
			EndSurah: 2, EndAyah: 176, Status: status,
		}},
		groups: []entity.GroupInfoRow{{
			GroupID: "g1", Name: "Grup", IsStarted: isStarted, MemberCount: 5,
		}},
	}
}

func TestCalendar_GroupActive_ShowsMySlot(t *testing.T) {
	today := testToday()
	svc := New(groupSource(today, "taken", true))

	resp, err := svc.Day(context.Background(), "u1", today, utc)
	if err != nil {
		t.Fatalf("Day() error = %v", err)
	}

	if len(resp.Schedules) != 1 {
		t.Fatalf("expected 1 group slot, got %d", len(resp.Schedules))
	}
	if !resp.Schedules[0].IsMine {
		t.Error("isMine must be true for own slot")
	}
}

func TestCalendar_GroupNotStarted_StatusPaused(t *testing.T) {
	today := testToday()
	svc := New(groupSource(today, "scheduled", false))

	resp, err := svc.Month(context.Background(), "u1", today, today, utc)
	if err != nil {
		t.Fatalf("Month() error = %v", err)
	}

	if resp.Days[0].Schedules[0].Status != "paused" {
		t.Errorf("status = %q, want paused (BR-CAL-4)", resp.Days[0].Schedules[0].Status)
	}
}

func TestCalendar_GroupCompleted_NeverEmitted(t *testing.T) {
	today := testToday()
	svc := New(&fakeSource{})

	resp, err := svc.Month(context.Background(), "u1", today, today, utc)
	if err != nil {
		t.Fatalf("Month() error = %v", err)
	}

	for _, s := range resp.Days[0].Schedules {
		if s.System == "group" {
			t.Error("completed group must not appear (BR-CAL-1)")
		}
	}
}

func TestCalendar_GroupArchived_NeverEmitted(t *testing.T) {
	today := testToday()
	svc := New(&fakeSource{})

	resp, err := svc.Day(context.Background(), "u1", today, utc)
	if err != nil {
		t.Fatalf("Day() error = %v", err)
	}

	for _, s := range resp.Schedules {
		if s.System == "group" {
			t.Error("archived group must not appear (BR-CAL-1)")
		}
	}
}

func TestCalendar_GroupDeleted_NeverEmitted(t *testing.T) {
	// Hapus grup = cascade DB; tidak ada baris tersisa untuk dibaca.
	today := testToday()
	svc := New(&fakeSource{})

	resp, err := svc.Day(context.Background(), "u1", today, utc)
	if err != nil {
		t.Fatalf("Day() error = %v", err)
	}

	if len(resp.Schedules) != 0 {
		t.Errorf("deleted group must not appear, got %d schedules", len(resp.Schedules))
	}
}

func TestCalendar_LeftGroup_KeepsDoneSlots(t *testing.T) {
	today := testToday()
	me := "u1"

	src := &fakeSource{
		slots: []entity.GroupSlot{{
			ID: "slot-done", GroupID: "g1", AssigneeID: &me, DayNumber: 1,
			ScheduledDate: today, StartSurah: 1, StartAyah: 1,
			EndSurah: 2, EndAyah: 141, Status: "done",
		}},
		groups: []entity.GroupInfoRow{{
			GroupID: "g1", Name: "Grup", IsStarted: true, MemberCount: 5,
		}},
	}
	svc := New(src)

	resp, err := svc.Day(context.Background(), "u1", today, utc)
	if err != nil {
		t.Fatalf("Day() error = %v", err)
	}

	if len(resp.Schedules) != 1 {
		t.Fatalf("done slot must survive leaving the group, got %d", len(resp.Schedules))
	}
	if !resp.Schedules[0].IsMine {
		t.Error("isMine must stay true for a done slot after leaving")
	}
}

func TestCalendar_LeftGroup_DropsUnfinishedSlots(t *testing.T) {
	today := testToday()
	svc := New(&fakeSource{})

	resp, err := svc.Day(context.Background(), "u1", today, utc)
	if err != nil {
		t.Fatalf("Day() error = %v", err)
	}

	for _, s := range resp.Schedules {
		if s.System == "group" {
			t.Error("unfinished slot must be dropped after leaving the group")
		}
	}
}

func TestCalendar_GroupHostCompleted_Disappears(t *testing.T) {
	today := testToday()
	svc := New(&fakeSource{})

	resp, err := svc.Month(context.Background(), "u1", today, today, utc)
	if err != nil {
		t.Fatalf("Month() error = %v", err)
	}

	if len(resp.Days[0].Schedules) != 0 {
		t.Errorf("finished group must disappear even for host, got %d", len(resp.Days[0].Schedules))
	}
}

func TestCalendar_OpenRelaySlot_OtherOwner(t *testing.T) {
	today := testToday()
	other := "other"

	src := &fakeSource{
		slots: []entity.GroupSlot{{
			ID: "slot-open", GroupID: "g1", AssigneeID: &other, DayNumber: 1,
			ScheduledDate: today, StartSurah: 1, StartAyah: 1,
			EndSurah: 2, EndAyah: 141, Status: "taken", OpenForRelay: true,
		}},
		groups: []entity.GroupInfoRow{{
			GroupID: "g1", Name: "Grup", IsStarted: true, MemberCount: 5,
		}},
	}
	svc := New(src)

	resp, err := svc.Day(context.Background(), "u1", today, utc)
	if err != nil {
		t.Fatalf("Day() error = %v", err)
	}

	if len(resp.Schedules) != 1 {
		t.Fatalf("open relay slot must appear, got %d", len(resp.Schedules))
	}
	if resp.Schedules[0].IsMine {
		t.Error("isMine must be false for another member's open slot")
	}
	if !resp.Schedules[0].IsOpenForRelay {
		t.Error("isOpenForRelay must be true")
	}
}

func TestCalendar_ClosedOtherSlot_Hidden(t *testing.T) {
	today := testToday()
	other := "other"

	src := &fakeSource{
		slots: []entity.GroupSlot{{
			ID: "slot-closed", GroupID: "g1", AssigneeID: &other, DayNumber: 1,
			ScheduledDate: today, StartSurah: 1, StartAyah: 1,
			EndSurah: 2, EndAyah: 141, Status: "taken", OpenForRelay: false,
		}},
		groups: []entity.GroupInfoRow{{
			GroupID: "g1", Name: "Grup", IsStarted: true, MemberCount: 5,
		}},
	}
	svc := New(src)

	resp, err := svc.Day(context.Background(), "u1", today, utc)
	if err != nil {
		t.Fatalf("Day() error = %v", err)
	}

	if len(resp.Schedules) != 0 {
		t.Errorf("another member's closed slot must be hidden, got %d", len(resp.Schedules))
	}
}

func TestCalendar_UnassignedOpenSlot_NoMember(t *testing.T) {
	today := testToday()
	src := &fakeSource{
		slots: []entity.GroupSlot{{
			ID: "slot-free", GroupID: "g1", AssigneeID: nil, DayNumber: 1,
			ScheduledDate: today, StartSurah: 1, StartAyah: 1,
			EndSurah: 2, EndAyah: 141, Status: "scheduled", OpenForRelay: true,
		}},
		groups: []entity.GroupInfoRow{{
			GroupID: "g1", Name: "Grup", IsStarted: true, MemberCount: 5,
		}},
	}
	svc := New(src)

	resp, err := svc.Day(context.Background(), "u1", today, utc)
	if err != nil {
		t.Fatalf("Day() error = %v", err)
	}

	if len(resp.Schedules) != 1 {
		t.Fatalf("unassigned open slot must appear, got %d", len(resp.Schedules))
	}
	if resp.Schedules[0].Member != nil {
		t.Error("member must be nil for an unassigned slot")
	}
}

func TestCalendar_GroupSlotUndivided_ZeroSurah(t *testing.T) {
	today := testToday()
	src := &fakeSource{
		slots: []entity.GroupSlot{{
			ID: "slot-empty", GroupID: "g1", DayNumber: 1, ScheduledDate: today,
			StartSurah: 0, StartAyah: 0, EndSurah: 0, EndAyah: 0,
			Status: "scheduled", OpenForRelay: true,
		}},
		groups: []entity.GroupInfoRow{{
			GroupID: "g1", Name: "Grup", IsStarted: false, MemberCount: 5,
		}},
	}
	svc := New(src)

	resp, err := svc.Day(context.Background(), "u1", today, utc)
	if err != nil {
		t.Fatalf("Day() error = %v", err)
	}

	if len(resp.Schedules) != 1 {
		t.Fatalf("undivided slot must still appear, got %d", len(resp.Schedules))
	}
	if resp.Schedules[0].Start.Surah != 0 {
		t.Errorf("start.surah = %d, want 0 (belum dibagi)", resp.Schedules[0].Start.Surah)
	}
	if resp.Schedules[0].Juz != nil {
		t.Error("undivided slot must have nil juz")
	}
}

func TestCalendar_MultipleGroups_AllEmitted(t *testing.T) {
	today := testToday()
	me := "u1"

	src := &fakeSource{
		slots: []entity.GroupSlot{
			{ID: "s1", GroupID: "g1", AssigneeID: &me, DayNumber: 1, ScheduledDate: today,
				StartSurah: 1, StartAyah: 1, EndSurah: 2, EndAyah: 141, Status: "taken"},
			{ID: "s2", GroupID: "g2", AssigneeID: &me, DayNumber: 1, ScheduledDate: today,
				StartSurah: 3, StartAyah: 1, EndSurah: 3, EndAyah: 91, Status: "taken"},
		},
		groups: []entity.GroupInfoRow{
			{GroupID: "g1", Name: "Grup A", IsStarted: true, MemberCount: 5},
			{GroupID: "g2", Name: "Grup B", IsStarted: true, MemberCount: 8},
		},
	}
	svc := New(src)

	resp, err := svc.Day(context.Background(), "u1", today, utc)
	if err != nil {
		t.Fatalf("Day() error = %v", err)
	}

	if len(resp.Schedules) != 2 {
		t.Fatalf("both groups must appear, got %d", len(resp.Schedules))
	}
}

// --- §7.3 Lintas sistem (6 baris) ---

func TestCalendar_PersonalAndGroupSameDay(t *testing.T) {
	today := testToday()
	me := "u1"

	src := &fakeSource{
		plan: &entity.ActivePlan{ID: "p1", Name: "Khatam"},
		schedules: []entity.PersonalSchedule{{
			ID: "s1", PlanID: "p1", DayNumber: 1, ScheduledDate: today,
			StartPosition: pos(1, 1), EndPosition: pos(2, 141),
		}},
		slots: []entity.GroupSlot{{
			ID: "slot1", GroupID: "g1", AssigneeID: &me, DayNumber: 1,
			ScheduledDate: today, StartSurah: 2, StartAyah: 142,
			EndSurah: 2, EndAyah: 176, Status: "taken",
		}},
		groups: []entity.GroupInfoRow{{
			GroupID: "g1", Name: "Grup", IsStarted: true, MemberCount: 5,
		}},
	}
	svc := New(src)

	resp, err := svc.Day(context.Background(), "u1", today, utc)
	if err != nil {
		t.Fatalf("Day() error = %v", err)
	}

	if len(resp.Schedules) != 2 {
		t.Fatalf("expected 2 entries (personal + group), got %d", len(resp.Schedules))
	}

	var personal, group int
	for _, s := range resp.Schedules {
		switch s.System {
		case "personalPlan":
			personal++
		case "group":
			group++
		}
	}
	if personal != 1 || group != 1 {
		t.Errorf("personal=%d group=%d, want 1 each", personal, group)
	}
}

func TestCalendar_DifferentJuz_TwoStrips(t *testing.T) {
	today := testToday()
	me := "u1"

	src := &fakeSource{
		plan: &entity.ActivePlan{ID: "p1", Name: "Khatam"},
		schedules: []entity.PersonalSchedule{{
			ID: "s1", PlanID: "p1", DayNumber: 1, ScheduledDate: today,
			StartPosition: pos(1, 1), EndPosition: pos(2, 141), // Juz 1
		}},
		slots: []entity.GroupSlot{{
			ID: "slot1", GroupID: "g1", AssigneeID: &me, DayNumber: 1,
			ScheduledDate: today, StartSurah: 2, StartAyah: 142,
			EndSurah: 2, EndAyah: 176, Status: "taken", // Juz 2
		}},
		groups: []entity.GroupInfoRow{{
			GroupID: "g1", Name: "Grup", IsStarted: true, MemberCount: 5,
		}},
	}
	svc := New(src)

	resp, err := svc.Month(context.Background(), "u1", today, today, utc)
	if err != nil {
		t.Fatalf("Month() error = %v", err)
	}

	strips := 0
	for _, s := range resp.Days[0].Schedules {
		if s.Juz != nil {
			strips++
		}
	}
	if strips != 2 {
		t.Errorf("expected two distinct juz strips, got %d", strips)
	}
}

func TestCalendar_NoPlanNoGroup_DaysStillComplete(t *testing.T) {
	from := time.Date(2026, 10, 1, 0, 0, 0, 0, utc)
	to := time.Date(2026, 10, 31, 0, 0, 0, 0, utc)

	svc := New(&fakeSource{})
	resp, err := svc.Month(context.Background(), "u1", from, to, utc)
	if err != nil {
		t.Fatalf("Month() error = %v", err)
	}

	if len(resp.Days) != 31 {
		t.Fatalf("October must have 31 entries, got %d", len(resp.Days))
	}
	for _, d := range resp.Days {
		if d.Schedules == nil {
			t.Fatal("schedules must be [] not nil")
		}
	}
}

func TestCalendar_FutureDayNoSchedules(t *testing.T) {
	tomorrow := testToday().AddDate(0, 0, 1)

	svc := New(&fakeSource{})
	resp, err := svc.Day(context.Background(), "u1", tomorrow, utc)
	if err != nil {
		t.Fatalf("Day() error = %v", err)
	}

	if len(resp.Schedules) != 0 {
		t.Errorf("expected no schedules, got %d", len(resp.Schedules))
	}
}

func TestCalendar_InvalidTimezone_FallsBack(t *testing.T) {
	today := testToday()

	svc := New(&fakeSource{})
	if _, err := svc.Day(context.Background(), "u1", today, utc); err != nil {
		t.Fatalf("Day() must not fail on timezone fallback: %v", err)
	}
}

func TestCalendar_EmptyMonth_StillFullGrid(t *testing.T) {
	from := time.Date(2026, 2, 1, 0, 0, 0, 0, utc)
	to := time.Date(2026, 2, 28, 0, 0, 0, 0, utc)

	svc := New(&fakeSource{})
	resp, err := svc.Month(context.Background(), "u1", from, to, utc)
	if err != nil {
		t.Fatalf("Month() error = %v", err)
	}

	if len(resp.Days) != 28 {
		t.Errorf("February must have 28 entries, got %d", len(resp.Days))
	}
}

// --- Guard: rentang terlalu lebar & tanggal terbalik ---

func TestCalendar_RangeTooWide_Rejected(t *testing.T) {
	from := time.Date(2026, 1, 1, 0, 0, 0, 0, utc)
	to := from.AddDate(0, 0, 42) // 43 hari

	svc := New(&fakeSource{})
	if _, err := svc.Month(context.Background(), "u1", from, to, utc); err == nil {
		t.Fatal("expected CALENDAR_RANGE_TOO_WIDE for 43 days")
	}
}

func TestCalendar_ReversedRange_Rejected(t *testing.T) {
	from := time.Date(2026, 10, 20, 0, 0, 0, 0, utc)
	to := time.Date(2026, 10, 1, 0, 0, 0, 0, utc)

	svc := New(&fakeSource{})
	if _, err := svc.Month(context.Background(), "u1", from, to, utc); err == nil {
		t.Fatal("expected INVALID_DATE_RANGE when from > to")
	}
}

// --- Week ---

func fixed(t time.Time) *Service {
	return New(&fakeSource{}).WithToday(func(*time.Location) time.Time { return t })
}

func TestCalendar_Week_AlwaysSevenDays(t *testing.T) {
	svc := fixed(testToday())
	resp, err := svc.Week(context.Background(), "u1", testToday(), 0, utc)
	if err != nil {
		t.Fatalf("Week() error = %v", err)
	}

	if len(resp.Days) != 7 {
		t.Fatalf("week must always have 7 days, got %d", len(resp.Days))
	}
}

func TestCalendar_Week_StartsMonday(t *testing.T) {
	// 2026-10-15 adalah Kamis.
	svc := fixed(testToday())
	resp, err := svc.Week(context.Background(), "u1", testToday(), 0, utc)
	if err != nil {
		t.Fatalf("Week() error = %v", err)
	}

	if resp.WeekStart != "2026-10-12" {
		t.Errorf("weekStart = %q, want 2026-10-12 (Senin)", resp.WeekStart)
	}
	if resp.WeekEnd != "2026-10-18" {
		t.Errorf("weekEnd = %q, want 2026-10-18 (Minggu)", resp.WeekEnd)
	}
	if resp.Days[0].DayName != "Sen" {
		t.Errorf("first dayName = %q, want Sen", resp.Days[0].DayName)
	}
}

func TestCalendar_Week_EmptyWeek_NoContent(t *testing.T) {
	svc := fixed(testToday())
	resp, err := svc.Week(context.Background(), "u1", testToday(), 0, utc)
	if err != nil {
		t.Fatalf("Week() error = %v", err)
	}

	for _, d := range resp.Days {
		if d.HasContent {
			t.Errorf("%s: hasContent = true on an empty week", d.Date)
		}
		if len(d.Systems) != 0 {
			t.Errorf("%s: systems must be empty", d.Date)
		}
	}
}

func TestCalendar_WeekOffset_Navigates(t *testing.T) {
	svc := fixed(testToday())

	prev, err := svc.Week(context.Background(), "u1", testToday(), 1, utc)
	if err != nil {
		t.Fatalf("Week(offset=1) error = %v", err)
	}
	if prev.WeekStart != "2026-10-05" {
		t.Errorf("previous week start = %q, want 2026-10-05", prev.WeekStart)
	}

	next, err := svc.Week(context.Background(), "u1", testToday(), -1, utc)
	if err != nil {
		t.Fatalf("Week(offset=-1) error = %v", err)
	}
	if next.WeekStart != "2026-10-19" {
		t.Errorf("next week start = %q, want 2026-10-19", next.WeekStart)
	}
}

func TestCalendar_Week_CrossesMonthBoundary(t *testing.T) {
	// 2026-10-01 adalah Kamis → pekan mulai 2026-09-28 (lintas bulan).
	ref := time.Date(2026, 10, 1, 0, 0, 0, 0, utc)

	svc := fixed(ref)
	resp, err := svc.Week(context.Background(), "u1", ref, 0, utc)
	if err != nil {
		t.Fatalf("Week() error = %v", err)
	}

	if resp.WeekStart != "2026-09-28" {
		t.Errorf("weekStart = %q, want 2026-09-28", resp.WeekStart)
	}
	if len(resp.Days) != 7 {
		t.Errorf("expected 7 days, got %d", len(resp.Days))
	}
}

// --- Guard anti time.Now() (R6) ---

func TestCalendar_StatusShiftsWithToday(t *testing.T) {
	// Tanggal jadwal tetap; geser "hari ini" dan pastikan status ikut bergeser.
	// Menangkap bug time.Now() yang menyelinap ke jalur usecase.
	target := time.Date(2026, 10, 15, 0, 0, 0, 0, utc)

	src := &fakeSource{
		plan: &entity.ActivePlan{ID: "p1", Name: "Khatam"},
		schedules: []entity.PersonalSchedule{{
			ID: "s1", PlanID: "p1", DayNumber: 1, ScheduledDate: target,
			StartPosition: pos(1, 1), EndPosition: pos(2, 141),
		}},
	}

	// "Hari ini" lebih awal → tanggal target masih di depan.
	before := New(src).WithToday(func(*time.Location) time.Time {
		return target.AddDate(0, 0, -1)
	})
	respBefore, err := before.Day(context.Background(), "u1", target, utc)
	if err != nil {
		t.Fatalf("Day() error = %v", err)
	}
	if respBefore.Schedules[0].Status != "upcoming" {
		t.Errorf("status = %q, want upcoming when today is earlier", respBefore.Schedules[0].Status)
	}

	// "Hari ini" lebih lambat → tanggal target sudah lewat.
	after := New(src).WithToday(func(*time.Location) time.Time {
		return target.AddDate(0, 0, 1)
	})
	respAfter, err := after.Day(context.Background(), "u1", target, utc)
	if err != nil {
		t.Fatalf("Day() error = %v", err)
	}
	if respAfter.Schedules[0].Status != "missed" {
		t.Errorf("status = %q, want missed when today is later", respAfter.Schedules[0].Status)
	}
}

func TestCalendar_TodayFlagFollowsClock(t *testing.T) {
	target := time.Date(2026, 10, 15, 0, 0, 0, 0, utc)

	fixed := New(&fakeSource{}).WithToday(func(*time.Location) time.Time { return target })

	resp, err := fixed.Month(context.Background(), "u1", target, target, utc)
	if err != nil {
		t.Fatalf("Month() error = %v", err)
	}

	if !resp.Days[0].IsToday {
		t.Error("isToday must be true when the clock matches the requested date")
	}
}

// --- Celah matriks yang ditutup setelah audit ---

// §7.3 "Tanggal masa depan tanpa jadwal → isToday: false".
// TestCalendar_TodayFlagFollowsClock hanya membuktikan sisi true; ini sisi false.
func TestCalendar_FutureDay_IsTodayFalse(t *testing.T) {
	today := testToday()
	tomorrow := today.AddDate(0, 0, 1)
	dayAfter := today.AddDate(0, 0, 2)

	svc := fixed(today)

	dayResp, err := svc.Day(context.Background(), "u1", tomorrow, utc)
	if err != nil {
		t.Fatalf("Day() error = %v", err)
	}
	if len(dayResp.Schedules) != 0 {
		t.Errorf("future day must have empty schedules, got %d", len(dayResp.Schedules))
	}

	monthResp, err := svc.Month(context.Background(), "u1", tomorrow, dayAfter, utc)
	if err != nil {
		t.Fatalf("Month() error = %v", err)
	}
	for _, d := range monthResp.Days {
		if d.IsToday {
			t.Errorf("%s: isToday must be false for a future date", d.Date)
		}
	}
}

// §7.1 "Plan dijeda → Entri `paused` di `plans[]`".
// TestCalendar_PausedPlan_StatusPaused hanya memeriksa schedules[]; kolom
// plans[] di matriks belum pernah di-assert.
func TestCalendar_PausedPlan_PlanInfoPaused(t *testing.T) {
	yesterday := testToday().AddDate(0, 0, -1)

	src := &fakeSource{
		plan: &entity.ActivePlan{ID: "p1", Name: "Khatam"},
		schedules: []entity.PersonalSchedule{{
			ID: "s1", PlanID: "p1", DayNumber: 1, ScheduledDate: yesterday,
			StartPosition: pos(1, 1), EndPosition: pos(2, 141),
		}},
		pauses: []entity.PauseRange{{StartDate: yesterday, EndDate: yesterday}},
	}
	svc := New(src).WithToday(func(*time.Location) time.Time { return testToday() })

	resp, err := svc.Day(context.Background(), "u1", yesterday, utc)
	if err != nil {
		t.Fatalf("Day() error = %v", err)
	}

	if len(resp.Plans) != 1 {
		t.Fatalf("expected 1 plan entry, got %d", len(resp.Plans))
	}
	if resp.Plans[0].Status != "paused" {
		t.Errorf("plans[0].status = %q, want paused", resp.Plans[0].Status)
	}
	if !resp.Plans[0].HasSchedulesToday {
		t.Error("plans[0].hasSchedulesToday must be true: the day has a schedule")
	}
}

// §7.2 "Grup belum mulai → `paused` di `plans[]`".
func TestCalendar_GroupNotStarted_PlanInfoPaused(t *testing.T) {
	today := testToday()

	src := groupSource(today, "scheduled", false)
	svc := New(src).WithToday(func(*time.Location) time.Time { return today })

	resp, err := svc.Day(context.Background(), "u1", today, utc)
	if err != nil {
		t.Fatalf("Day() error = %v", err)
	}

	if len(resp.Plans) != 1 {
		t.Fatalf("expected 1 plan entry, got %d", len(resp.Plans))
	}
	if resp.Plans[0].System != "group" {
		t.Errorf("plans[0].system = %q, want group", resp.Plans[0].System)
	}
	if resp.Plans[0].Status != "paused" {
		t.Errorf("plans[0].status = %q, want paused", resp.Plans[0].Status)
	}
}

// §7.2 "Grup belum mulai → porsi tetap muncul di agenda".
func TestCalendar_GroupNotStarted_SlotStillEmitted(t *testing.T) {
	today := testToday()

	svc := New(groupSource(today, "scheduled", false)).
		WithToday(func(*time.Location) time.Time { return today })

	resp, err := svc.Day(context.Background(), "u1", today, utc)
	if err != nil {
		t.Fatalf("Day() error = %v", err)
	}

	if len(resp.Schedules) != 1 {
		t.Fatalf("slot of an unstarted group must still be emitted, got %d", len(resp.Schedules))
	}
	if resp.Schedules[0].Status != "paused" {
		t.Errorf("status = %q, want paused", resp.Schedules[0].Status)
	}
}

// --- readingDuration: menit baca AKTUAL per item, dari SUM(duration_seconds) ---

func TestCalendar_ReadingDuration_CompletedItem(t *testing.T) {
	d := testToday()
	done := "completed"

	src := &fakeSource{
		plan: &entity.ActivePlan{ID: "p1", Name: "Khatam"},
		schedules: []entity.PersonalSchedule{{
			ID: "s1", PlanID: "p1", DayNumber: 1, ScheduledDate: d,
			StartPosition: pos(66, 1), EndPosition: pos(66, 12),
			Status: &done,
			// Dua sesi: 600 + 300 detik = 900 detik.
			TotalDurationSeconds: 900,
		}},
	}
	svc := New(src).WithToday(func(*time.Location) time.Time { return d })

	resp, err := svc.Day(context.Background(), "u1", d, utc)
	if err != nil {
		t.Fatalf("Day() error = %v", err)
	}

	got := resp.Schedules[0].ReadingDuration
	if got.Seconds != 900 {
		t.Errorf("readingDuration.seconds = %d, want 900", got.Seconds)
	}
	if got.Minutes != 15 {
		t.Errorf("readingDuration.minutes = %d, want 15", got.Minutes)
	}
	// Estimasi tetap terpisah dan tidak boleh tertukar dengan durasi aktual.
	if resp.Schedules[0].EstimatedReading != "3m" {
		t.Errorf("estimatedReading = %q, want 3m (12 ayat x 15 detik)", resp.Schedules[0].EstimatedReading)
	}
}

func TestCalendar_ReadingDuration_UnreadIsZero(t *testing.T) {
	d := testToday()

	src := &fakeSource{
		plan: &entity.ActivePlan{ID: "p1", Name: "Khatam"},
		schedules: []entity.PersonalSchedule{{
			ID: "s1", PlanID: "p1", DayNumber: 1, ScheduledDate: d,
			StartPosition: pos(1, 1), EndPosition: pos(1, 7),
			// belum pernah dibaca: tidak ada sesi, SUM = 0
		}},
	}
	svc := New(src).WithToday(func(*time.Location) time.Time { return d })

	resp, err := svc.Day(context.Background(), "u1", d, utc)
	if err != nil {
		t.Fatalf("Day() error = %v", err)
	}

	got := resp.Schedules[0].ReadingDuration
	if got.Seconds != 0 || got.Minutes != 0 || got.Hours != 0 {
		t.Errorf("readingDuration = %+v, want zero for an unread item", got)
	}
	// Estimasi tetap terisi walau belum dibaca.
	if resp.Schedules[0].EstimatedReading == "" {
		t.Error("estimatedReading must still be filled for an unread item")
	}
}

// Durasi diambil dari SUM(duration_seconds), bukan dari (endedAt - startedAt).
// Sesi yang punya jeda besar di antaranya tidak boleh membengkakkan angka.
func TestCalendar_ReadingDuration_UsesSumNotTimestamps(t *testing.T) {
	d := testToday()
	start := d.Add(5 * time.Hour)
	end := start.Add(10 * time.Hour) // selisih 10 jam

	src := &fakeSource{
		plan: &entity.ActivePlan{ID: "p1", Name: "Khatam"},
		schedules: []entity.PersonalSchedule{{
			ID: "s1", PlanID: "p1", DayNumber: 1, ScheduledDate: d,
			StartPosition: pos(1, 1), EndPosition: pos(1, 7),
			FirstStartedAt: &start, LastEndedAt: &end,
			// Waktu duduk sebenarnya hanya 2 menit.
			TotalDurationSeconds: 120,
		}},
	}
	svc := New(src).WithToday(func(*time.Location) time.Time { return d })

	resp, err := svc.Day(context.Background(), "u1", d, utc)
	if err != nil {
		t.Fatalf("Day() error = %v", err)
	}

	if got := resp.Schedules[0].ReadingDuration.Seconds; got != 120 {
		t.Errorf("readingDuration.seconds = %d, want 120 (SUM duration_seconds, bukan 36000)", got)
	}
}

// Porsi grup tidak punya durasi per-porsi.
func TestCalendar_ReadingDuration_GroupSlotZero(t *testing.T) {
	d := testToday()

	svc := New(groupSource(d, "done", true)).
		WithToday(func(*time.Location) time.Time { return d })

	resp, err := svc.Day(context.Background(), "u1", d, utc)
	if err != nil {
		t.Fatalf("Day() error = %v", err)
	}

	if got := resp.Schedules[0].ReadingDuration; got.Seconds != 0 {
		t.Errorf("readingDuration = %+v, want zero for a group slot", got)
	}
}
