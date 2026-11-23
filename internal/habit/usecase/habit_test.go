package usecase_test

import (
	"context"
	"strings"
	"testing"
	"time"

	"qurafy-services/internal/habit/entity"
	"qurafy-services/internal/habit/repository"
	"qurafy-services/internal/habit/usecase"
	"qurafy-services/pkg/apperror"
)

// fakeRepo is an in-memory repository for the usecase tests.
type fakeRepo struct {
	habits   map[string]entity.Habit
	entries  map[string][]entity.Entry
	prayers  map[string]map[string]bool // "user|YYYY-MM-DD" -> prayer keys
	activity map[string][]time.Time     // user -> reading activity dates
	seq      int
}

func newFakeRepo() *fakeRepo {
	return &fakeRepo{
		habits:   make(map[string]entity.Habit),
		entries:  make(map[string][]entity.Entry),
		prayers:  make(map[string]map[string]bool),
		activity: make(map[string][]time.Time),
	}
}

func (f *fakeRepo) ListHabits(_ context.Context, userID string, status entity.Status) ([]entity.Habit, error) {
	var out []entity.Habit
	for _, habit := range f.habits {
		if habit.UserID == userID && habit.Status == status {
			out = append(out, habit)
		}
	}

	return out, nil
}

func (f *fakeRepo) GetHabit(_ context.Context, userID, id string) (entity.Habit, bool, error) {
	habit, ok := f.habits[id]
	if !ok || habit.UserID != userID {
		return entity.Habit{}, false, nil
	}

	return habit, true, nil
}

func (f *fakeRepo) HabitTitleExists(_ context.Context, userID, title, excludeID, requestID string) (bool, error) {
	for _, habit := range f.habits {
		if habit.UserID != userID || habit.Status != entity.StatusActive || habit.ID == excludeID {
			continue
		}
		if requestID != "" && habit.RequestID == requestID {
			continue
		}
		if strings.EqualFold(strings.TrimSpace(habit.Title), strings.TrimSpace(title)) {
			return true, nil
		}
	}

	return false, nil
}

func (f *fakeRepo) InsertHabit(_ context.Context, habit entity.Habit) (entity.Habit, error) {
	if habit.RequestID != "" {
		for _, existing := range f.habits {
			if existing.UserID == habit.UserID && existing.RequestID == habit.RequestID {
				return existing, nil
			}
		}
	}

	if habit.Source == entity.SourceDerivedTilawah {
		for _, existing := range f.habits {
			if existing.UserID == habit.UserID && existing.Source == entity.SourceDerivedTilawah {
				return entity.Habit{}, repository.ErrDuplicate
			}
		}
	}

	f.seq++
	habit.ID = "habit-" + string(rune('0'+f.seq))
	habit.CreatedAt = time.Now()
	habit.UpdatedAt = habit.CreatedAt
	f.habits[habit.ID] = habit

	return habit, nil
}

func (f *fakeRepo) UpdateHabit(_ context.Context, habit entity.Habit) (entity.Habit, error) {
	habit.UpdatedAt = time.Now()
	f.habits[habit.ID] = habit

	return habit, nil
}

func (f *fakeRepo) DeleteHabit(_ context.Context, userID, id string) (bool, error) {
	habit, ok := f.habits[id]
	if !ok || habit.UserID != userID {
		return false, nil
	}

	delete(f.habits, id)
	delete(f.entries, id)

	return true, nil
}

func (f *fakeRepo) HabitHasEntryBefore(_ context.Context, habitID string, date time.Time) (bool, error) {
	for _, entry := range f.entries[habitID] {
		if entry.Date.Before(date) {
			return true, nil
		}
	}

	return false, nil
}

func (f *fakeRepo) ListEntriesForUser(_ context.Context, userID string, status entity.Status, from, to time.Time, limit, offset int) ([]entity.Entry, error) {
	var out []entity.Entry
	for id, habit := range f.habits {
		if habit.UserID != userID || habit.Status != status {
			continue
		}
		for _, entry := range f.entries[id] {
			if within(entry.Date, from, to) {
				out = append(out, entry)
			}
		}
	}
	if offset >= len(out) {
		return []entity.Entry{}, nil
	}
	end := offset + limit
	if end > len(out) {
		end = len(out)
	}

	return out[offset:end], nil
}

func (f *fakeRepo) ListHabitStreaks(_ context.Context, userID string, status entity.Status, today time.Time) (map[string]entity.Streak, error) {
	result := make(map[string]entity.Streak)
	for id, habit := range f.habits {
		if habit.UserID != userID || habit.Status != status || habit.Source == entity.SourceDerivedTilawah {
			continue
		}
		done := make(map[string]bool)
		for _, entry := range f.entries[id] {
			if entryDoneForTest(habit, entry.Value) {
				done[entry.Date.Format("2006-01-02")] = true
			}
		}
		count, doneToday := streakFromDone(done, today)
		result[id] = entity.Streak{Count: count, DoneToday: doneToday}
	}

	return result, nil
}

func (f *fakeRepo) ReadingStreak(_ context.Context, userID string, today time.Time) (entity.Streak, error) {
	done := make(map[string]bool)
	for _, date := range f.activity[userID] {
		done[date.Format("2006-01-02")] = true
	}
	count, doneToday := streakFromDone(done, today)

	return entity.Streak{Count: count, DoneToday: doneToday}, nil
}

func entryDoneForTest(habit entity.Habit, value int) bool {
	if value <= 0 {
		return false
	}
	if habit.Mode != entity.ModeIncrement || habit.Target == nil {
		return true
	}

	return value >= *habit.Target
}

func streakFromDone(done map[string]bool, today time.Time) (int, bool) {
	todayDone := done[today.Format("2006-01-02")]
	day := today
	if !todayDone {
		day = day.AddDate(0, 0, -1)
	}
	count := 0
	for done[day.Format("2006-01-02")] {
		count++
		day = day.AddDate(0, 0, -1)
	}

	return count, todayDone
}

func (f *fakeRepo) ListEntries(_ context.Context, habitID string, from, to time.Time, limit, offset int) ([]entity.Entry, int, error) {
	var matched []entity.Entry
	for _, entry := range f.entries[habitID] {
		if within(entry.Date, from, to) {
			matched = append(matched, entry)
		}
	}
	total := len(matched)
	if offset >= total {
		return []entity.Entry{}, total, nil
	}
	end := offset + limit
	if end > total {
		end = total
	}

	return matched[offset:end], total, nil
}

func (f *fakeRepo) UpsertEntry(_ context.Context, habitID string, date time.Time, value int) error {
	entries := f.entries[habitID]
	for i, entry := range entries {
		if sameDate(entry.Date, date) {
			entries[i].Value = value
			f.entries[habitID] = entries
			return nil
		}
	}
	f.entries[habitID] = append(entries, entity.Entry{HabitID: habitID, Date: date, Value: value})

	return nil
}

func (f *fakeRepo) DeleteEntry(_ context.Context, habitID string, date time.Time) error {
	var kept []entity.Entry
	for _, entry := range f.entries[habitID] {
		if !sameDate(entry.Date, date) {
			kept = append(kept, entry)
		}
	}
	f.entries[habitID] = kept

	return nil
}

func prayerBucketKey(userID string, date time.Time) string {
	return userID + "|" + date.Format("2006-01-02")
}

func (f *fakeRepo) ListPrayerKeys(_ context.Context, userID string, date time.Time) ([]string, error) {
	var keys []string
	for key := range f.prayers[prayerBucketKey(userID, date)] {
		keys = append(keys, key)
	}

	return keys, nil
}

func (f *fakeRepo) CountPrayerKeys(_ context.Context, userID string, date time.Time) (int, error) {
	return len(f.prayers[prayerBucketKey(userID, date)]), nil
}

func (f *fakeRepo) InsertPrayerLog(_ context.Context, userID string, date time.Time, key string) error {
	bucket := prayerBucketKey(userID, date)
	if f.prayers[bucket] == nil {
		f.prayers[bucket] = make(map[string]bool)
	}
	f.prayers[bucket][key] = true

	return nil
}

func (f *fakeRepo) DeletePrayerLog(_ context.Context, userID string, date time.Time, key string) error {
	delete(f.prayers[prayerBucketKey(userID, date)], key)
	return nil
}

func (f *fakeRepo) ListReadingActivityDates(_ context.Context, userID string, from, to time.Time, limit, offset int) ([]time.Time, error) {
	var out []time.Time
	for _, date := range f.activity[userID] {
		if within(date, from, to) {
			out = append(out, date)
		}
	}
	if offset >= len(out) {
		return []time.Time{}, nil
	}
	end := offset + limit
	if end > len(out) {
		end = len(out)
	}

	return out[offset:end], nil
}

func (f *fakeRepo) CountReadingActivityDates(_ context.Context, userID string, from, to time.Time) (int, error) {
	count := 0
	for _, date := range f.activity[userID] {
		if within(date, from, to) {
			count++
		}
	}

	return count, nil
}

func within(date, from, to time.Time) bool {
	return !date.Before(from) && !date.After(to)
}

func sameDate(a, b time.Time) bool {
	return a.Format("2006-01-02") == b.Format("2006-01-02")
}

func date(value string) time.Time {
	parsed, err := time.Parse("2006-01-02", value)
	if err != nil {
		panic(err)
	}

	return parsed
}

func intPtr(value int) *int { return &value }

func boolPtr(value bool) *bool { return &value }

func stringPtr(value string) *string { return &value }

func assertCode(t *testing.T, err error, code string) {
	t.Helper()
	if err == nil {
		t.Fatalf("expected error %s, got nil", code)
	}
	appErr := apperror.As(err)
	if appErr.Code != code {
		t.Fatalf("expected code %s, got %s", code, appErr.Code)
	}
}

func newService(repo *fakeRepo) *usecase.Service {
	return usecase.New(repo, nil)
}

func TestCreateHabit_AcceptsExtendedCategories(t *testing.T) {
	categories := []string{
		"prayer", "worship", "quran", "selfCare", "learning", "other",
		"exercise", "health", "sleep", "family", "work", "social",
		"morning", "night", "food", "finance",
		"hobby", "household", "creativity", "writing", "music", "hygiene",
		"reflection", "productivity", "cooking", "language",
	}

	for _, category := range categories {
		svc := newService(newFakeRepo())

		_, err := svc.CreateHabit(context.Background(), usecase.CreateHabitInput{
			UserID:   "user-1",
			Title:    "Coba",
			IconKey:  "star",
			Category: category,
			Mode:     "done",
		})
		if err != nil {
			t.Fatalf("category %q should be accepted: %v", category, err)
		}
	}
}

func TestCreateHabit_IncrementRequiresTarget(t *testing.T) {
	svc := newService(newFakeRepo())

	_, err := svc.CreateHabit(context.Background(), usecase.CreateHabitInput{
		UserID:   "user-1",
		Title:    "Tilawah",
		IconKey:  "bookOpen",
		Category: "quran",
		Mode:     "increment",
	})
	assertCode(t, err, "INVALID_REQUEST")
}

func TestCreateHabit_DoneRejectsTarget(t *testing.T) {
	svc := newService(newFakeRepo())

	_, err := svc.CreateHabit(context.Background(), usecase.CreateHabitInput{
		UserID:   "user-1",
		Title:    "Tadabbur",
		IconKey:  "book",
		Category: "quran",
		Mode:     "done",
		Target:   intPtr(3),
	})
	assertCode(t, err, "INVALID_REQUEST")
}

func TestCreateHabit_Valid(t *testing.T) {
	svc := newService(newFakeRepo())

	view, err := svc.CreateHabit(context.Background(), usecase.CreateHabitInput{
		UserID:   "user-1",
		Title:    "Tadabbur",
		IconKey:  "book",
		Category: "quran",
		Mode:     "done",
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if view.Title != "Tadabbur" || view.Status != entity.StatusActive {
		t.Fatalf("unexpected view: %+v", view)
	}
}

func TestCreateHabit_DuplicateTitle(t *testing.T) {
	svc := newService(newFakeRepo())
	first := usecase.CreateHabitInput{
		UserID: "user-1", Title: "Tadabbur", IconKey: "book", Category: "quran", Mode: "done",
	}
	if _, err := svc.CreateHabit(context.Background(), first); err != nil {
		t.Fatalf("first create: %v", err)
	}

	second := first
	second.Title = "  tadabbur  "
	_, err := svc.CreateHabit(context.Background(), second)
	assertCode(t, err, "HABIT_DUPLICATE")
}

func TestCreateHabit_SameTitleAllowedForDifferentUser(t *testing.T) {
	svc := newService(newFakeRepo())
	input := usecase.CreateHabitInput{
		UserID: "user-1", Title: "Tadabbur", IconKey: "book", Category: "quran", Mode: "done",
	}
	if _, err := svc.CreateHabit(context.Background(), input); err != nil {
		t.Fatalf("first create: %v", err)
	}

	input.UserID = "user-2"
	if _, err := svc.CreateHabit(context.Background(), input); err != nil {
		t.Fatalf("same title for another user should be allowed: %v", err)
	}
}

func TestCreateHabit_ArchivedTitleCanBeReused(t *testing.T) {
	svc := newService(newFakeRepo())
	input := usecase.CreateHabitInput{
		UserID: "user-1", Title: "Tadabbur", IconKey: "book", Category: "quran", Mode: "done",
	}
	view, err := svc.CreateHabit(context.Background(), input)
	if err != nil {
		t.Fatalf("first create: %v", err)
	}

	status := "archived"
	if _, err := svc.UpdateHabit(context.Background(), usecase.UpdateHabitInput{
		UserID: "user-1", HabitID: view.ID, Status: &status, Today: date("2026-11-05"),
	}); err != nil {
		t.Fatalf("archive: %v", err)
	}

	if _, err := svc.CreateHabit(context.Background(), input); err != nil {
		t.Fatalf("archived title should be reusable: %v", err)
	}
}

func TestUpdateHabit_DuplicateTitleRejected(t *testing.T) {
	svc := newService(newFakeRepo())
	first, err := svc.CreateHabit(context.Background(), usecase.CreateHabitInput{
		UserID: "user-1", Title: "Tadabbur", IconKey: "book", Category: "quran", Mode: "done",
	})
	if err != nil {
		t.Fatalf("first create: %v", err)
	}
	second, err := svc.CreateHabit(context.Background(), usecase.CreateHabitInput{
		UserID: "user-1", Title: "Tilawah", IconKey: "bookOpen", Category: "quran", Mode: "done",
	})
	if err != nil {
		t.Fatalf("second create: %v", err)
	}

	title := "tadabbur"
	_, err = svc.UpdateHabit(context.Background(), usecase.UpdateHabitInput{
		UserID: "user-1", HabitID: second.ID, Title: &title, Today: date("2026-11-05"),
	})
	assertCode(t, err, "HABIT_DUPLICATE")

	if first.Title != "Tadabbur" {
		t.Fatalf("first habit should be unchanged")
	}
}

func TestSetEntry_RejectsFutureDate(t *testing.T) {
	repo := newFakeRepo()
	svc := newService(repo)
	today := date("2026-11-05")
	view, _ := svc.CreateHabit(context.Background(), usecase.CreateHabitInput{
		UserID: "user-1", Title: "T", IconKey: "book", Category: "quran", Mode: "done", Today: today,
	})

	_, err := svc.SetEntry(context.Background(), usecase.SetEntryInput{
		UserID: "user-1", HabitID: view.ID, Date: "2026-11-06", Value: 1, Today: today,
	})
	assertCode(t, err, "INVALID_REQUEST")
}

func TestSetEntry_DoneModeRejectsValueAboveOne(t *testing.T) {
	repo := newFakeRepo()
	svc := newService(repo)
	today := date("2026-11-05")
	view, _ := svc.CreateHabit(context.Background(), usecase.CreateHabitInput{
		UserID: "user-1", Title: "T", IconKey: "book", Category: "quran", Mode: "done", Today: today,
	})

	_, err := svc.SetEntry(context.Background(), usecase.SetEntryInput{
		UserID: "user-1", HabitID: view.ID, Date: "2026-11-05", Value: 2, Today: today,
	})
	assertCode(t, err, "INVALID_REQUEST")
}

func TestSetEntry_Ownership(t *testing.T) {
	repo := newFakeRepo()
	svc := newService(repo)
	today := date("2026-11-05")
	view, _ := svc.CreateHabit(context.Background(), usecase.CreateHabitInput{
		UserID: "user-1", Title: "T", IconKey: "book", Category: "quran", Mode: "done", Today: today,
	})

	_, err := svc.SetEntry(context.Background(), usecase.SetEntryInput{
		UserID: "user-2", HabitID: view.ID, Date: "2026-11-05", Value: 1, Today: today,
	})
	assertCode(t, err, "HABIT_NOT_FOUND")
}

func TestSetEntry_DerivedReadOnly(t *testing.T) {
	repo := newFakeRepo()
	repo.habits["derived-1"] = entity.Habit{
		ID: "derived-1", UserID: "user-1", Mode: entity.ModeDone,
		Source: entity.SourceDerivedTilawah, Status: entity.StatusActive,
	}
	svc := newService(repo)

	_, err := svc.SetEntry(context.Background(), usecase.SetEntryInput{
		UserID: "user-1", HabitID: "derived-1", Date: "2026-11-05", Value: 1, Today: date("2026-11-05"),
	})
	assertCode(t, err, "HABIT_DERIVED_READ_ONLY")
}

func TestSetEntry_ZeroDeletesRow(t *testing.T) {
	repo := newFakeRepo()
	svc := newService(repo)
	today := date("2026-11-05")
	view, _ := svc.CreateHabit(context.Background(), usecase.CreateHabitInput{
		UserID: "user-1", Title: "T", IconKey: "book", Category: "quran", Mode: "done", Today: today,
	})

	if _, err := svc.SetEntry(context.Background(), usecase.SetEntryInput{
		UserID: "user-1", HabitID: view.ID, Date: "2026-11-05", Value: 1, Today: today,
	}); err != nil {
		t.Fatalf("set entry: %v", err)
	}
	if len(repo.entries[view.ID]) != 1 {
		t.Fatalf("expected one entry, got %d", len(repo.entries[view.ID]))
	}

	if _, err := svc.SetEntry(context.Background(), usecase.SetEntryInput{
		UserID: "user-1", HabitID: view.ID, Date: "2026-11-05", Value: 0, Today: today,
	}); err != nil {
		t.Fatalf("clear entry: %v", err)
	}
	if len(repo.entries[view.ID]) != 0 {
		t.Fatalf("expected no entries, got %d", len(repo.entries[view.ID]))
	}
}

func TestDashboard_StreakIgnoresUnfinishedToday(t *testing.T) {
	repo := newFakeRepo()
	repo.habits["h1"] = entity.Habit{
		ID: "h1", UserID: "user-1", Mode: entity.ModeDone, Source: entity.SourceManual, Status: entity.StatusActive,
	}
	repo.entries["h1"] = []entity.Entry{
		{HabitID: "h1", Date: date("2026-11-04"), Value: 1},
		{HabitID: "h1", Date: date("2026-11-03"), Value: 1},
	}
	svc := newService(repo)

	out, err := svc.Dashboard(context.Background(), usecase.ListHabitsInput{
		UserID: "user-1", Today: date("2026-11-05"),
	})
	if err != nil {
		t.Fatalf("dashboard: %v", err)
	}
	if len(out.Habits) != 1 {
		t.Fatalf("expected one habit, got %d", len(out.Habits))
	}
	if out.Habits[0].Streak != 2 {
		t.Fatalf("expected streak 2, got %d", out.Habits[0].Streak)
	}
	if out.Habits[0].DoneToday {
		t.Fatalf("today should not be done")
	}
}

func TestDashboard_PrayersAlwaysFive(t *testing.T) {
	svc := newService(newFakeRepo())

	out, err := svc.Dashboard(context.Background(), usecase.ListHabitsInput{
		UserID: "user-1", Today: date("2026-11-05"),
	})
	if err != nil {
		t.Fatalf("dashboard: %v", err)
	}
	if out.Prayers.Total != 5 || len(out.Prayers.Items) != 5 {
		t.Fatalf("expected exactly 5 prayers, got total=%d items=%d", out.Prayers.Total, len(out.Prayers.Items))
	}
	if out.Prayers.Items[0].PrayerKey != entity.PrayerSubuh || out.Prayers.Items[4].PrayerKey != entity.PrayerIsya {
		t.Fatalf("unexpected prayer order: %+v", out.Prayers.Items)
	}
}

func TestSetPrayerDone_Idempotent(t *testing.T) {
	repo := newFakeRepo()
	svc := newService(repo)
	today := date("2026-11-05")

	first, err := svc.SetPrayerDone(context.Background(), usecase.SetPrayerDoneInput{
		UserID: "user-1", PrayerKey: "subuh", Date: "2026-11-05", Done: true, Today: today,
	})
	if err != nil {
		t.Fatalf("mark prayer: %v", err)
	}
	second, err := svc.SetPrayerDone(context.Background(), usecase.SetPrayerDoneInput{
		UserID: "user-1", PrayerKey: "subuh", Date: "2026-11-05", Done: true, Today: today,
	})
	if err != nil {
		t.Fatalf("repeat mark prayer: %v", err)
	}
	if first.DoneCount != 1 || second.DoneCount != 1 {
		t.Fatalf("expected doneCount 1 both times, got %d and %d", first.DoneCount, second.DoneCount)
	}

	cleared, err := svc.SetPrayerDone(context.Background(), usecase.SetPrayerDoneInput{
		UserID: "user-1", PrayerKey: "subuh", Date: "2026-11-05", Done: false, Today: today,
	})
	if err != nil {
		t.Fatalf("clear prayer: %v", err)
	}
	if cleared.DoneCount != 0 {
		t.Fatalf("expected doneCount 0 after clear, got %d", cleared.DoneCount)
	}
}

func TestSetPrayerDone_RejectsUnknownKeyAndFuture(t *testing.T) {
	svc := newService(newFakeRepo())
	today := date("2026-11-05")

	_, err := svc.SetPrayerDone(context.Background(), usecase.SetPrayerDoneInput{
		UserID: "user-1", PrayerKey: "dhuha", Date: "2026-11-05", Done: true, Today: today,
	})
	assertCode(t, err, "INVALID_REQUEST")

	_, err = svc.SetPrayerDone(context.Background(), usecase.SetPrayerDoneInput{
		UserID: "user-1", PrayerKey: "subuh", Date: "2026-11-06", Done: true, Today: today,
	})
	assertCode(t, err, "INVALID_REQUEST")
}

func TestCreateHabit_RejectsUnknownIcon(t *testing.T) {
	svc := newService(newFakeRepo())

	_, err := svc.CreateHabit(context.Background(), usecase.CreateHabitInput{
		UserID: "user-1", Title: "T", IconKey: "rocket", Category: "quran", Mode: "done",
	})
	assertCode(t, err, "INVALID_REQUEST")
}

func TestCreateHabit_RejectsLongScheduleLabel(t *testing.T) {
	svc := newService(newFakeRepo())

	_, err := svc.CreateHabit(context.Background(), usecase.CreateHabitInput{
		UserID: "user-1", Title: "T", IconKey: "book", Category: "quran", Mode: "done",
		ScheduleLabel: strings.Repeat("a", 101),
	})
	assertCode(t, err, "INVALID_REQUEST")
}

func TestCreateHabit_DerivedForcesDone(t *testing.T) {
	svc := newService(newFakeRepo())

	view, err := svc.CreateHabit(context.Background(), usecase.CreateHabitInput{
		UserID: "user-1", Title: "Tilawah hari ini", IconKey: "bookOpen", Category: "quran",
		Mode: "increment", Target: intPtr(5), TargetUnit: "halaman", Source: "derived_tilawah",
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if view.Mode != entity.ModeDone || view.Target != nil || view.TargetUnit != "" {
		t.Fatalf("derived habit should be done with no target, got %+v", view)
	}
	if view.Source != entity.SourceDerivedTilawah {
		t.Fatalf("expected derived source, got %s", view.Source)
	}
}

func TestCreateHabit_DuplicateDerived(t *testing.T) {
	svc := newService(newFakeRepo())
	input := usecase.CreateHabitInput{
		UserID: "user-1", Title: "Tilawah hari ini", IconKey: "bookOpen", Category: "quran",
		Mode: "done", Source: "derived_tilawah",
	}
	if _, err := svc.CreateHabit(context.Background(), input); err != nil {
		t.Fatalf("first derived: %v", err)
	}

	_, err := svc.CreateHabit(context.Background(), input)
	assertCode(t, err, "HABIT_DUPLICATE")
}

func TestCreateHabit_IdempotentRequestID(t *testing.T) {
	svc := newService(newFakeRepo())
	input := usecase.CreateHabitInput{
		UserID: "user-1", RequestID: "req-1", Title: "T", IconKey: "book", Category: "quran", Mode: "done",
	}

	first, err := svc.CreateHabit(context.Background(), input)
	if err != nil {
		t.Fatalf("first create: %v", err)
	}
	second, err := svc.CreateHabit(context.Background(), input)
	if err != nil {
		t.Fatalf("retry create: %v", err)
	}
	if first.ID != second.ID {
		t.Fatalf("expected same habit on retry, got %s and %s", first.ID, second.ID)
	}
}

func TestDeleteHabit_HardDeletes(t *testing.T) {
	repo := newFakeRepo()
	svc := newService(repo)
	view, _ := svc.CreateHabit(context.Background(), usecase.CreateHabitInput{
		UserID: "user-1", Title: "T", IconKey: "book", Category: "quran", Mode: "done",
	})
	repo.entries[view.ID] = []entity.Entry{{HabitID: view.ID, Date: date("2026-11-05"), Value: 1}}

	if err := svc.DeleteHabit(context.Background(), "user-1", view.ID); err != nil {
		t.Fatalf("delete: %v", err)
	}
	if _, ok := repo.habits[view.ID]; ok {
		t.Fatalf("habit should be gone")
	}
	if len(repo.entries[view.ID]) != 0 {
		t.Fatalf("entries should be gone")
	}
}

func TestDeleteHabit_Ownership(t *testing.T) {
	repo := newFakeRepo()
	svc := newService(repo)
	view, _ := svc.CreateHabit(context.Background(), usecase.CreateHabitInput{
		UserID: "user-1", Title: "T", IconKey: "book", Category: "quran", Mode: "done",
	})

	err := svc.DeleteHabit(context.Background(), "user-2", view.ID)
	assertCode(t, err, "HABIT_NOT_FOUND")
}

func TestDeleteHabit_RejectsEmptyID(t *testing.T) {
	svc := newService(newFakeRepo())

	err := svc.DeleteHabit(context.Background(), "user-1", " ")
	assertCode(t, err, "INVALID_REQUEST")
}

func TestUpdateHabit_DerivedReadOnly(t *testing.T) {
	repo := newFakeRepo()
	repo.habits["derived-1"] = entity.Habit{
		ID: "derived-1", UserID: "user-1", Mode: entity.ModeDone,
		Source: entity.SourceDerivedTilawah, Status: entity.StatusActive,
	}
	svc := newService(repo)

	title := "baru"
	_, err := svc.UpdateHabit(context.Background(), usecase.UpdateHabitInput{
		UserID: "user-1", HabitID: "derived-1", Title: &title, Today: date("2026-11-05"),
	})
	assertCode(t, err, "HABIT_DERIVED_READ_ONLY")

	status := "archived"
	view, err := svc.UpdateHabit(context.Background(), usecase.UpdateHabitInput{
		UserID: "user-1", HabitID: "derived-1", Status: &status, Today: date("2026-11-05"),
	})
	if err != nil {
		t.Fatalf("archive derived: %v", err)
	}
	if view.Status != entity.StatusArchived {
		t.Fatalf("expected archived, got %s", view.Status)
	}
}

func TestCreateHabit_ReminderDefaultsOff(t *testing.T) {
	svc := newService(newFakeRepo())

	view, err := svc.CreateHabit(context.Background(), usecase.CreateHabitInput{
		UserID: "user-1", Title: "T", IconKey: "book", Category: "quran", Mode: "done",
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if view.ReminderEnabled {
		t.Fatalf("reminder should default to off")
	}
	if view.ReminderTime != nil {
		t.Fatalf("reminderTime should default to null")
	}
}

func TestCreateHabit_ReminderValid(t *testing.T) {
	svc := newService(newFakeRepo())

	view, err := svc.CreateHabit(context.Background(), usecase.CreateHabitInput{
		UserID: "user-1", Title: "T", IconKey: "book", Category: "quran", Mode: "done",
		ReminderEnabled: true, ReminderTime: stringPtr("05:00"),
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !view.ReminderEnabled || view.ReminderTime == nil || *view.ReminderTime != "05:00" {
		t.Fatalf("unexpected reminder view: %+v", view)
	}
}

func TestCreateHabit_ReminderEnabledRequiresTime(t *testing.T) {
	svc := newService(newFakeRepo())

	_, err := svc.CreateHabit(context.Background(), usecase.CreateHabitInput{
		UserID: "user-1", Title: "T", IconKey: "book", Category: "quran", Mode: "done",
		ReminderEnabled: true,
	})
	assertCode(t, err, "INVALID_REQUEST")
}

func TestCreateHabit_ReminderRejectsInvalidTime(t *testing.T) {
	for _, value := range []string{"24:00", "5:00", "-1:00", "05:60", "05.00", ""} {
		svc := newService(newFakeRepo())

		_, err := svc.CreateHabit(context.Background(), usecase.CreateHabitInput{
			UserID: "user-1", Title: "T", IconKey: "book", Category: "quran", Mode: "done",
			ReminderTime: stringPtr(value),
		})
		assertCode(t, err, "INVALID_REQUEST")
	}
}

func TestCreateHabit_DerivedReminderForcedOff(t *testing.T) {
	svc := newService(newFakeRepo())

	view, err := svc.CreateHabit(context.Background(), usecase.CreateHabitInput{
		UserID: "user-1", Title: "Tilawah", IconKey: "book", Category: "quran", Mode: "done",
		Source: "derived_tilawah", ReminderEnabled: true, ReminderTime: stringPtr("05:00"),
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if view.ReminderEnabled || view.ReminderTime != nil {
		t.Fatalf("derived habit must not keep a reminder: %+v", view)
	}
}

func TestUpdateHabit_ReminderPartialUpdate(t *testing.T) {
	svc := newService(newFakeRepo())
	view, err := svc.CreateHabit(context.Background(), usecase.CreateHabitInput{
		UserID: "user-1", Title: "T", IconKey: "book", Category: "quran", Mode: "done",
	})
	if err != nil {
		t.Fatalf("create: %v", err)
	}

	view, err = svc.UpdateHabit(context.Background(), usecase.UpdateHabitInput{
		UserID: "user-1", HabitID: view.ID,
		ReminderEnabled: boolPtr(true), ReminderTimeSet: true, ReminderTime: stringPtr("04:30"),
		Today: date("2026-11-05"),
	})
	if err != nil {
		t.Fatalf("enable: %v", err)
	}
	if !view.ReminderEnabled || view.ReminderTime == nil || *view.ReminderTime != "04:30" {
		t.Fatalf("unexpected reminder after enable: %+v", view)
	}

	title := "Baru"
	view, err = svc.UpdateHabit(context.Background(), usecase.UpdateHabitInput{
		UserID: "user-1", HabitID: view.ID, Title: &title, Today: date("2026-11-05"),
	})
	if err != nil {
		t.Fatalf("title update: %v", err)
	}
	if !view.ReminderEnabled || view.ReminderTime == nil || *view.ReminderTime != "04:30" {
		t.Fatalf("omitted reminder fields must not change: %+v", view)
	}

	view, err = svc.UpdateHabit(context.Background(), usecase.UpdateHabitInput{
		UserID: "user-1", HabitID: view.ID,
		ReminderEnabled: boolPtr(false), Today: date("2026-11-05"),
	})
	if err != nil {
		t.Fatalf("disable: %v", err)
	}
	if view.ReminderEnabled || view.ReminderTime == nil || *view.ReminderTime != "04:30" {
		t.Fatalf("disable must keep the stored time: %+v", view)
	}

	view, err = svc.UpdateHabit(context.Background(), usecase.UpdateHabitInput{
		UserID: "user-1", HabitID: view.ID,
		ReminderTimeSet: true, ReminderTime: nil, Today: date("2026-11-05"),
	})
	if err != nil {
		t.Fatalf("clear time: %v", err)
	}
	if view.ReminderEnabled || view.ReminderTime != nil {
		t.Fatalf("null time must disable and clear: %+v", view)
	}
}

func TestUpdateHabit_ReminderEnabledUsesStoredTime(t *testing.T) {
	svc := newService(newFakeRepo())
	view, err := svc.CreateHabit(context.Background(), usecase.CreateHabitInput{
		UserID: "user-1", Title: "T", IconKey: "book", Category: "quran", Mode: "done",
		ReminderTime: stringPtr("05:15"),
	})
	if err != nil {
		t.Fatalf("create: %v", err)
	}

	view, err = svc.UpdateHabit(context.Background(), usecase.UpdateHabitInput{
		UserID: "user-1", HabitID: view.ID,
		ReminderEnabled: boolPtr(true), Today: date("2026-11-05"),
	})
	if err != nil {
		t.Fatalf("enable: %v", err)
	}
	if !view.ReminderEnabled || view.ReminderTime == nil || *view.ReminderTime != "05:15" {
		t.Fatalf("enable must reuse the stored time: %+v", view)
	}
}

func TestUpdateHabit_ReminderEnabledWithoutStoredTime(t *testing.T) {
	svc := newService(newFakeRepo())
	view, err := svc.CreateHabit(context.Background(), usecase.CreateHabitInput{
		UserID: "user-1", Title: "T", IconKey: "book", Category: "quran", Mode: "done",
	})
	if err != nil {
		t.Fatalf("create: %v", err)
	}

	_, err = svc.UpdateHabit(context.Background(), usecase.UpdateHabitInput{
		UserID: "user-1", HabitID: view.ID,
		ReminderEnabled: boolPtr(true), Today: date("2026-11-05"),
	})
	assertCode(t, err, "INVALID_REQUEST")
}

func TestUpdateHabit_ReminderEnabledRejectsNullTime(t *testing.T) {
	svc := newService(newFakeRepo())
	view, err := svc.CreateHabit(context.Background(), usecase.CreateHabitInput{
		UserID: "user-1", Title: "T", IconKey: "book", Category: "quran", Mode: "done",
		ReminderEnabled: true, ReminderTime: stringPtr("05:00"),
	})
	if err != nil {
		t.Fatalf("create: %v", err)
	}

	_, err = svc.UpdateHabit(context.Background(), usecase.UpdateHabitInput{
		UserID: "user-1", HabitID: view.ID,
		ReminderEnabled: boolPtr(true), ReminderTimeSet: true, ReminderTime: nil,
		Today: date("2026-11-05"),
	})
	assertCode(t, err, "INVALID_REQUEST")
}

func TestUpdateHabit_DerivedReminderRejected(t *testing.T) {
	repo := newFakeRepo()
	repo.habits["derived-1"] = entity.Habit{
		ID: "derived-1", UserID: "user-1", Mode: entity.ModeDone,
		Source: entity.SourceDerivedTilawah, Status: entity.StatusActive,
	}
	svc := newService(repo)

	_, err := svc.UpdateHabit(context.Background(), usecase.UpdateHabitInput{
		UserID: "user-1", HabitID: "derived-1",
		ReminderEnabled: boolPtr(false), Today: date("2026-11-05"),
	})
	assertCode(t, err, "HABIT_DERIVED_READ_ONLY")

	_, err = svc.UpdateHabit(context.Background(), usecase.UpdateHabitInput{
		UserID: "user-1", HabitID: "derived-1",
		ReminderTimeSet: true, ReminderTime: nil, Today: date("2026-11-05"),
	})
	assertCode(t, err, "HABIT_DERIVED_READ_ONLY")
}

func TestCreateHabit_FutureStartDateIsUpcoming(t *testing.T) {
	svc := newService(newFakeRepo())
	today := date("2026-11-05")

	view, err := svc.CreateHabit(context.Background(), usecase.CreateHabitInput{
		UserID: "user-1", Title: "T", IconKey: "book", Category: "quran", Mode: "done",
		StartDate: "2026-11-10", Today: today,
	})
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	if view.Status != entity.StatusUpcoming || view.StartDate != "2026-11-10" {
		t.Fatalf("expected upcoming with startDate, got %+v", view)
	}
}

func TestCreateHabit_StartDateTodayIsActive(t *testing.T) {
	svc := newService(newFakeRepo())
	today := date("2026-11-05")

	view, err := svc.CreateHabit(context.Background(), usecase.CreateHabitInput{
		UserID: "user-1", Title: "T", IconKey: "book", Category: "quran", Mode: "done", Today: today,
	})
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	if view.Status != entity.StatusActive || view.StartDate != "2026-11-05" {
		t.Fatalf("expected active today, got %+v", view)
	}
}

func TestSetEntry_RejectsBeforeStartDate(t *testing.T) {
	svc := newService(newFakeRepo())
	today := date("2026-11-05")
	view, _ := svc.CreateHabit(context.Background(), usecase.CreateHabitInput{
		UserID: "user-1", Title: "T", IconKey: "book", Category: "quran", Mode: "done",
		StartDate: "2026-11-03", Today: today,
	})

	_, err := svc.SetEntry(context.Background(), usecase.SetEntryInput{
		UserID: "user-1", HabitID: view.ID, Date: "2026-11-02", Value: 1, Today: today,
	})
	assertCode(t, err, "INVALID_REQUEST")

	if _, err := svc.SetEntry(context.Background(), usecase.SetEntryInput{
		UserID: "user-1", HabitID: view.ID, Date: "2026-11-03", Value: 1, Today: today,
	}); err != nil {
		t.Fatalf("start date itself must be checkable: %v", err)
	}
}

func TestUpdateHabit_StartDateCannotPassExistingEntry(t *testing.T) {
	repo := newFakeRepo()
	svc := newService(repo)
	today := date("2026-11-05")
	view, _ := svc.CreateHabit(context.Background(), usecase.CreateHabitInput{
		UserID: "user-1", Title: "T", IconKey: "book", Category: "quran", Mode: "done",
		StartDate: "2026-11-04", Today: today,
	})
	if _, err := svc.SetEntry(context.Background(), usecase.SetEntryInput{
		UserID: "user-1", HabitID: view.ID, Date: "2026-11-04", Value: 1, Today: today,
	}); err != nil {
		t.Fatalf("set entry: %v", err)
	}

	_, err := svc.UpdateHabit(context.Background(), usecase.UpdateHabitInput{
		UserID: "user-1", HabitID: view.ID, StartDate: stringPtr("2026-11-05"), Today: today,
	})
	assertCode(t, err, "INVALID_REQUEST")
}
