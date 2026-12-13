package usecase

import (
	"context"
	"sort"
	"testing"
	"time"

	"qurafy-services/internal/milestone/entity"
	"qurafy-services/pkg/database"
	quranpkg "qurafy-services/pkg/quran"
)

type fakeRepository struct {
	rollup   entity.Rollup
	ranges   []entity.ScheduleRange
	longest  int
	created  time.Time
	sessions []time.Time
	plans    []entity.CompletedPlan
	trophies map[string]time.Time
	notified map[string]time.Time
}

func (f *fakeRepository) FindRollup(context.Context, database.Tx, string) (entity.Rollup, bool, error) {
	return f.rollup, true, nil
}

func (f *fakeRepository) EnsureRollup(context.Context, database.Tx, string) (entity.Rollup, error) {
	return f.rollup, nil
}

func (f *fakeRepository) SaveRollup(_ context.Context, _ database.Tx, rollup entity.Rollup) error {
	f.rollup = rollup
	return nil
}

func (f *fakeRepository) ListCompletedSchedules(context.Context, database.Tx, string) ([]entity.ScheduleRange, error) {
	return f.ranges, nil
}

func (f *fakeRepository) GetLongestStreak(context.Context, database.Tx, string) (int, error) {
	return f.longest, nil
}

func (f *fakeRepository) GetUserCreatedAt(context.Context, database.Tx, string) (time.Time, error) {
	return f.created, nil
}

func (f *fakeRepository) ListPersonalSessionStarts(context.Context, database.Tx, string) ([]time.Time, error) {
	return f.sessions, nil
}

func (f *fakeRepository) ListCompletedPlanTimes(context.Context, database.Tx, string) ([]entity.CompletedPlan, error) {
	return f.plans, nil
}

func (f *fakeRepository) ListTrophies(context.Context, database.Tx, string) ([]entity.SpecialTrophy, error) {
	trophies := make([]entity.SpecialTrophy, 0, len(f.trophies))
	for code, unlockedAt := range f.trophies {
		value := unlockedAt
		trophies = append(trophies, entity.SpecialTrophy{Code: code, UnlockedAt: &value})
	}
	return trophies, nil
}

func (f *fakeRepository) AddTrophy(_ context.Context, _ database.Tx, _ string, code string, unlockedAt time.Time) (bool, error) {
	if _, exists := f.trophies[code]; exists {
		return false, nil
	}
	f.trophies[code] = unlockedAt
	return true, nil
}

func (f *fakeRepository) ListPendingTrophies(_ context.Context, _ database.Tx, _ string) ([]string, error) {
	codes := make([]string, 0, len(f.trophies))
	for code := range f.trophies {
		if _, seen := f.notified[code]; seen {
			continue
		}
		codes = append(codes, code)
	}
	sort.Strings(codes)
	return codes, nil
}

func (f *fakeRepository) MarkTrophiesNotified(_ context.Context, _ database.Tx, _ string, codes []string, notifiedAt time.Time) error {
	for _, code := range codes {
		if _, exists := f.trophies[code]; !exists {
			continue
		}
		if f.notified == nil {
			f.notified = make(map[string]time.Time)
		}
		f.notified[code] = notifiedAt
	}
	return nil
}

func backfilled() *time.Time {
	now := time.Now()
	return &now
}

func TestEvaluateSessionUnlocksStreakAndDawn(t *testing.T) {
	trophies := map[string]time.Time{}
	repo := &fakeRepository{
		rollup: entity.Rollup{
			UserID:       "user-1",
			BackfilledAt: backfilled(),
		},
		longest:  10,
		trophies: trophies,
	}
	svc := New(repo, nil)
	startedAt := time.Date(2026, 1, 1, 5, 0, 0, 0, time.FixedZone("WIB", 7*3600))

	first, err := svc.EvaluateSession(context.Background(), nil, entity.SessionEvent{UserID: "user-1", StartedAt: startedAt})
	if err != nil {
		t.Fatalf("EvaluateSession: %v", err)
	}

	want := []string{"streak_10", "dawn_guard"}
	if len(first.NewlyUnlocked) != len(want) {
		t.Fatalf("first unlock = %v, want %v", first.NewlyUnlocked, want)
	}
	for i := range want {
		if first.NewlyUnlocked[i] != want[i] {
			t.Fatalf("first unlock[%d] = %q, want %q", i, first.NewlyUnlocked[i], want[i])
		}
	}
	if first.LongestStreakDays != 10 {
		t.Fatalf("longest streak = %d, want 10", first.LongestStreakDays)
	}

	second, err := svc.EvaluateSession(context.Background(), nil, entity.SessionEvent{UserID: "user-1", StartedAt: startedAt})
	if err != nil {
		t.Fatalf("second EvaluateSession: %v", err)
	}
	if len(second.NewlyUnlocked) != 0 {
		t.Fatalf("replay emitted %v, want none", second.NewlyUnlocked)
	}
}

func TestFirstCompletionStillEmitsBadges(t *testing.T) {
	repo := &fakeRepository{
		rollup:   entity.Rollup{UserID: "user-1"},
		trophies: map[string]time.Time{},
	}
	svc := New(repo, nil)

	// The caller prepares before writing the new schedule.
	if err := svc.Prepare(context.Background(), nil, "user-1"); err != nil {
		t.Fatalf("Prepare: %v", err)
	}

	startSurah, startVerse, _ := quranpkg.JuzStart(1)
	nextSurah, nextVerse, _ := quranpkg.JuzStart(2)
	repo.ranges = []entity.ScheduleRange{{
		PlanID:     "plan-1",
		StartSurah: startSurah,
		StartVerse: startVerse,
		EndSurah:   nextSurah,
		EndVerse:   nextVerse - 1,
	}}

	overlay, err := svc.EvaluateCompletion(context.Background(), nil, entity.CompletionEvent{
		UserID:      "user-1",
		CompletedAt: time.Date(2026, 1, 1, 5, 30, 0, 0, time.UTC),
	})
	if err != nil {
		t.Fatalf("EvaluateCompletion: %v", err)
	}

	if len(overlay.NewlyUnlocked) == 0 {
		t.Fatal("first completion emitted no badges; backfill swallowed the event")
	}
}

func TestEvaluateCompletionCountsJuzAndActivity(t *testing.T) {
	startSurah, startVerse, _ := quranpkg.JuzStart(1)
	nextSurah, nextVerse, _ := quranpkg.JuzStart(2)

	repo := &fakeRepository{
		rollup: entity.Rollup{
			UserID:       "user-1",
			BackfilledAt: backfilled(),
		},
		ranges: []entity.ScheduleRange{{
			PlanID:     "plan-1",
			StartSurah: startSurah,
			StartVerse: startVerse,
			EndSurah:   nextSurah,
			EndVerse:   nextVerse - 1,
		}},
		trophies: map[string]time.Time{},
	}
	svc := New(repo, nil)

	overlay, err := svc.EvaluateCompletion(context.Background(), nil, entity.CompletionEvent{
		UserID:      "user-1",
		StartedAt:   time.Date(2026, 1, 1, 5, 0, 0, 0, time.UTC),
		CompletedAt: time.Date(2026, 1, 1, 5, 30, 0, 0, time.UTC),
	})
	if err != nil {
		t.Fatalf("EvaluateCompletion: %v", err)
	}

	if overlay.JuzCompleted != 1 {
		t.Fatalf("juzCompleted = %d, want 1", overlay.JuzCompleted)
	}
	if overlay.SchedulesCompleted != 1 {
		t.Fatalf("schedulesCompleted = %d, want 1", overlay.SchedulesCompleted)
	}

	want := []string{"juz_1", "activity_1"}
	if len(overlay.NewlyUnlocked) != len(want) {
		t.Fatalf("unlocked = %v, want %v", overlay.NewlyUnlocked, want)
	}
	for i := range want {
		if overlay.NewlyUnlocked[i] != want[i] {
			t.Fatalf("unlocked[%d] = %q, want %q", i, overlay.NewlyUnlocked[i], want[i])
		}
	}
}

func TestPioneerUnlocksOnFirstSessionNotAtSignup(t *testing.T) {
	trophies := map[string]time.Time{}
	repo := &fakeRepository{
		rollup:   entity.Rollup{UserID: "user-1"},
		created:  time.Date(2026, 1, 2, 3, 0, 0, 0, time.UTC),
		trophies: trophies,
	}
	svc := New(repo, nil)

	// Signup / first GET must not hand out Perintis for free.
	if err := svc.Prepare(context.Background(), nil, "user-1"); err != nil {
		t.Fatalf("Prepare: %v", err)
	}
	if _, ok := repo.trophies["pioneer_qurafy"]; ok {
		t.Fatal("pioneer unlocked at signup, want only on first read")
	}

	// The first personal session opens it.
	overlay, err := svc.EvaluateSession(context.Background(), nil, entity.SessionEvent{
		UserID:    "user-1",
		StartedAt: time.Date(2026, 1, 3, 12, 0, 0, 0, time.UTC),
	})
	if err != nil {
		t.Fatalf("EvaluateSession: %v", err)
	}

	found := false
	for _, code := range overlay.NewlyUnlocked {
		if code == "pioneer_qurafy" {
			found = true
		}
	}
	if !found {
		t.Fatalf("newlyUnlocked = %v, want pioneer_qurafy", overlay.NewlyUnlocked)
	}
}

func TestPioneerBackfilledForExistingReader(t *testing.T) {
	repo := &fakeRepository{
		rollup:   entity.Rollup{UserID: "user-1"},
		created:  time.Date(2026, 1, 2, 3, 0, 0, 0, time.UTC),
		sessions: []time.Time{time.Date(2026, 1, 5, 5, 0, 0, 0, time.UTC)},
		trophies: map[string]time.Time{},
	}

	if err := New(repo, nil).Prepare(context.Background(), nil, "user-1"); err != nil {
		t.Fatalf("Prepare: %v", err)
	}

	unlockedAt, ok := repo.trophies["pioneer_qurafy"]
	if !ok {
		t.Fatal("existing reader should backfill pioneer_qurafy")
	}
	if !unlockedAt.Equal(repo.sessions[0]) {
		t.Fatalf("unlockedAt = %v, want first read %v", unlockedAt, repo.sessions[0])
	}
}

func (f *fakeRepository) DeleteTrophy(_ context.Context, _ database.Tx, _ string, code string) (bool, error) {
	if _, exists := f.trophies[code]; !exists {
		return false, nil
	}
	delete(f.trophies, code)
	return true, nil
}
