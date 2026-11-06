package usecase

import (
	"context"
	"testing"
	"time"

	"qurafy-services/internal/calendar/entity"
	quranpkg "qurafy-services/pkg/quran"
)

type fakeSource struct {
	plan      *entity.ActivePlan
	schedules []entity.PersonalSchedule
	slots     []entity.GroupSlot
	pauses    []entity.PauseRange
	stats     []entity.DailyStatRow
	habits    []entity.HabitEntryRow
	groups    []entity.GroupInfoRow
}

func (f *fakeSource) FindActivePlan(_ context.Context, _ string) (*entity.ActivePlan, error) {
	return f.plan, nil
}

func (f *fakeSource) ListPersonalSchedules(_ context.Context, _ string, _, _ time.Time) ([]entity.PersonalSchedule, error) {
	return f.schedules, nil
}

func (f *fakeSource) ListGroupSlots(_ context.Context, _ string, _, _ time.Time) ([]entity.GroupSlot, error) {
	return f.slots, nil
}

func (f *fakeSource) ListPauses(_ context.Context, _ string, _, _ time.Time) ([]entity.PauseRange, error) {
	return f.pauses, nil
}

func (f *fakeSource) ListDailyStats(_ context.Context, _ string, _, _ time.Time) ([]entity.DailyStatRow, error) {
	return f.stats, nil
}

func (f *fakeSource) ListHabitEntries(_ context.Context, _ string, _, _ time.Time, _ string) ([]entity.HabitEntryRow, error) {
	return f.habits, nil
}

func (f *fakeSource) ListGroupInfos(_ context.Context, _ string) ([]entity.GroupInfoRow, error) {
	return f.groups, nil
}

func TestDay_PersonalAndGroup(t *testing.T) {
	loc := time.UTC
	today := time.Date(2026, 10, 15, 0, 0, 0, 0, loc)
	userID := "user-1"

	src := &fakeSource{
		plan: &entity.ActivePlan{ID: "plan-1", Name: "Khatam Ramadhan"},
		schedules: []entity.PersonalSchedule{{
			ID:            "sch-1",
			PlanID:        "plan-1",
			DayNumber:     7,
			ScheduledDate: today,
			StartPosition: quranpkg.NewPosition(2, 142),
			EndPosition:   quranpkg.NewPosition(2, 176),
		}},
		slots: []entity.GroupSlot{{
			ID:            "slot-1",
			GroupID:       "group-1",
			AssigneeID:    &userID,
			DayNumber:     2,
			ScheduledDate: today,
			StartSurah:    2,
			StartAyah:     176,
			EndSurah:      2,
			EndAyah:       200,
			Status:        "taken",
		}},
		groups: []entity.GroupInfoRow{{
			GroupID:     "group-1",
			Name:        "Juz 4 Bareng",
			IsStarted:   true,
			MemberCount: 5,
		}},
	}

	svc := New(src)
	resp, err := svc.Day(context.Background(), userID, today, loc)
	if err != nil {
		t.Fatalf("Day() error = %v", err)
	}

	if len(resp.Schedules) != 2 {
		t.Fatalf("expected 2 schedules, got %d", len(resp.Schedules))
	}

	if resp.Schedules[0].System != "personalPlan" && resp.Schedules[1].System != "personalPlan" {
		t.Error("expected personalPlan in schedules")
	}

	if resp.Schedules[0].System != "group" && resp.Schedules[1].System != "group" {
		t.Error("expected group in schedules")
	}

	if resp.Counts.Total != 2 {
		t.Errorf("counts.total = %d, want 2", resp.Counts.Total)
	}
}

func TestDay_PausedDay(t *testing.T) {
	loc := time.UTC
	yesterday := time.Date(2026, 10, 14, 0, 0, 0, 0, loc)

	src := &fakeSource{
		plan: &entity.ActivePlan{ID: "plan-1", Name: "Test"},
		schedules: []entity.PersonalSchedule{{
			ID:            "sch-1",
			PlanID:        "plan-1",
			DayNumber:     1,
			ScheduledDate: yesterday,
			StartPosition: quranpkg.NewPosition(1, 1),
			EndPosition:   quranpkg.NewPosition(2, 141),
		}},
		pauses: []entity.PauseRange{{
			StartDate: yesterday,
			EndDate:   yesterday,
		}},
	}

	svc := New(src)
	resp, err := svc.Day(context.Background(), "user-1", yesterday, loc)
	if err != nil {
		t.Fatalf("Day() error = %v", err)
	}

	if len(resp.Schedules) != 1 {
		t.Fatalf("expected 1 schedule, got %d", len(resp.Schedules))
	}

	if resp.Schedules[0].Status != "paused" {
		t.Errorf("status = %q, want paused", resp.Schedules[0].Status)
	}
}

func TestDay_EmptySchedules(t *testing.T) {
	loc := time.UTC
	today := time.Date(2026, 10, 15, 0, 0, 0, 0, loc)

	src := &fakeSource{}
	svc := New(src)
	resp, err := svc.Day(context.Background(), "user-1", today, loc)
	if err != nil {
		t.Fatalf("Day() error = %v", err)
	}

	if resp.Schedules == nil {
		t.Error("schedules should be [] not nil")
	}

	if len(resp.Schedules) != 0 {
		t.Errorf("expected 0 schedules, got %d", len(resp.Schedules))
	}
}

func TestDay_PersonalStartTimeAlwaysNil(t *testing.T) {
	loc := time.UTC
	today := time.Date(2026, 10, 15, 0, 0, 0, 0, loc)

	src := &fakeSource{
		plan: &entity.ActivePlan{ID: "plan-1", Name: "Test"},
		schedules: []entity.PersonalSchedule{{
			ID:            "sch-1",
			PlanID:        "plan-1",
			DayNumber:     1,
			ScheduledDate: today,
			StartPosition: quranpkg.NewPosition(1, 1),
			EndPosition:   quranpkg.NewPosition(2, 141),
		}},
	}

	svc := New(src)
	resp, err := svc.Day(context.Background(), "user-1", today, loc)
	if err != nil {
		t.Fatalf("Day() error = %v", err)
	}

	if resp.Schedules[0].StartTime != nil {
		t.Error("personal startTime must be nil (BR-CAL-8)")
	}
}

func TestDay_GroupNotStarted(t *testing.T) {
	loc := time.UTC
	today := time.Date(2026, 10, 15, 0, 0, 0, 0, loc)
	userID := "user-1"

	src := &fakeSource{
		slots: []entity.GroupSlot{{
			ID:            "slot-1",
			GroupID:       "group-1",
			AssigneeID:    &userID,
			DayNumber:     1,
			ScheduledDate: today,
			StartSurah:    1,
			StartAyah:     1,
			EndSurah:      2,
			EndAyah:       141,
			Status:        "scheduled",
		}},
		groups: []entity.GroupInfoRow{{
			GroupID:     "group-1",
			Name:        "Not started",
			IsStarted:   false,
			MemberCount: 3,
		}},
	}

	svc := New(src)
	resp, err := svc.Day(context.Background(), userID, today, loc)
	if err != nil {
		t.Fatalf("Day() error = %v", err)
	}

	if len(resp.Schedules) != 1 {
		t.Fatalf("expected 1 schedule, got %d", len(resp.Schedules))
	}

	if resp.Schedules[0].Status != "paused" {
		t.Errorf("status = %q, want paused (group not started)", resp.Schedules[0].Status)
	}
}

func TestDay_OpenForRelaySlot(t *testing.T) {
	loc := time.UTC
	today := time.Date(2026, 10, 15, 0, 0, 0, 0, loc)
	other := "other-user"

	src := &fakeSource{
		slots: []entity.GroupSlot{{
			ID:            "slot-1",
			GroupID:       "group-1",
			AssigneeID:    &other,
			DayNumber:     1,
			ScheduledDate: today,
			StartSurah:    1,
			StartAyah:     1,
			EndSurah:      2,
			EndAyah:       141,
			Status:        "scheduled",
			OpenForRelay:  true,
		}},
		groups: []entity.GroupInfoRow{{
			GroupID:     "group-1",
			Name:        "Open relay",
			IsStarted:   true,
			MemberCount: 5,
		}},
	}

	svc := New(src)
	resp, err := svc.Day(context.Background(), "user-1", today, loc)
	if err != nil {
		t.Fatalf("Day() error = %v", err)
	}

	if len(resp.Schedules) != 1 {
		t.Fatalf("expected 1 schedule (open relay), got %d", len(resp.Schedules))
	}

	if resp.Schedules[0].IsMine {
		t.Error("isMine should be false for other's slot")
	}
	if !resp.Schedules[0].IsOpenForRelay {
		t.Error("isOpenForRelay should be true")
	}
}
