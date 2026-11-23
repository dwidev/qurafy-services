package repository

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"qurafy-services/db/generated"
	"qurafy-services/internal/habit/entity"
)

type habitRepository struct {
	pool *pgxpool.Pool
}

func NewRepository(pool *pgxpool.Pool) Repository {
	return &habitRepository{pool: pool}
}

func (r *habitRepository) ListHabits(ctx context.Context, userID string, status entity.Status) ([]entity.Habit, error) {
	uid, err := parseUUID(userID)
	if err != nil {
		return nil, err
	}

	rows, err := generated.New(r.pool).ListHabits(ctx, generated.ListHabitsParams{
		UserID: uid,
		Status: string(status),
	})
	if err != nil {
		return nil, err
	}

	habits := make([]entity.Habit, len(rows))
	for i, row := range rows {
		habits[i] = mapHabit(row)
	}

	return habits, nil
}

func (r *habitRepository) GetHabit(ctx context.Context, userID, id string) (entity.Habit, bool, error) {
	uid, err := parseUUID(userID)
	if err != nil {
		return entity.Habit{}, false, err
	}
	habitID, err := parseUUID(id)
	if err != nil {
		return entity.Habit{}, false, err
	}

	row, err := generated.New(r.pool).GetHabit(ctx, generated.GetHabitParams{ID: habitID, UserID: uid})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return entity.Habit{}, false, nil
		}

		return entity.Habit{}, false, err
	}

	return mapHabit(row), true, nil
}

func (r *habitRepository) HabitTitleExists(ctx context.Context, userID, title, excludeID, requestID string) (bool, error) {
	uid, err := parseUUID(userID)
	if err != nil {
		return false, err
	}

	exclude := pgtype.UUID{Valid: true} // zero UUID: exclude no row
	if excludeID != "" {
		exclude, err = parseUUID(excludeID)
		if err != nil {
			return false, err
		}
	}

	return generated.New(r.pool).HabitTitleExists(ctx, generated.HabitTitleExistsParams{
		UserID:    uid,
		Title:     title,
		ExcludeID: exclude,
		RequestID: requestID,
	})
}

func (r *habitRepository) InsertHabit(ctx context.Context, habit entity.Habit) (entity.Habit, error) {
	uid, err := parseUUID(habit.UserID)
	if err != nil {
		return entity.Habit{}, err
	}

	queries := generated.New(r.pool)

	row, err := queries.InsertHabit(ctx, generated.InsertHabitParams{
		UserID:          uid,
		RequestID:       textValue(habit.RequestID),
		Title:           habit.Title,
		IconKey:         habit.IconKey,
		Category:        categoryToDB(habit.Category),
		Mode:            string(habit.Mode),
		ScheduleLabel:   habit.ScheduleLabel,
		Target:          int4Ptr(habit.Target),
		TargetUnit:      habit.TargetUnit,
		IsPinned:        habit.IsPinned,
		Source:          string(habit.Source),
		StartDate:       dateValue(habit.StartDate),
		ReminderEnabled: habit.ReminderEnabled,
		ReminderTime:    textValue(habit.ReminderTime),
	})
	if err == nil {
		return mapHabit(row), nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return entity.Habit{}, err
	}

	// ON CONFLICT DO NOTHING swallowed a duplicate. A repeated requestId is an
	// idempotent retry: return the row the first call created. Anything else
	// (a second derived habit) is a real conflict.
	if habit.RequestID != "" {
		existing, getErr := queries.GetHabitByRequestID(ctx, generated.GetHabitByRequestIDParams{
			UserID:    uid,
			RequestID: textValue(habit.RequestID),
		})
		if getErr == nil {
			return mapHabit(existing), nil
		}
		if !errors.Is(getErr, pgx.ErrNoRows) {
			return entity.Habit{}, getErr
		}
	}

	return entity.Habit{}, ErrDuplicate
}

func (r *habitRepository) UpdateHabit(ctx context.Context, habit entity.Habit) (entity.Habit, error) {
	uid, err := parseUUID(habit.UserID)
	if err != nil {
		return entity.Habit{}, err
	}
	habitID, err := parseUUID(habit.ID)
	if err != nil {
		return entity.Habit{}, err
	}

	row, err := generated.New(r.pool).UpdateHabit(ctx, generated.UpdateHabitParams{
		ID:              habitID,
		UserID:          uid,
		Title:           habit.Title,
		IconKey:         habit.IconKey,
		Target:          int4Ptr(habit.Target),
		TargetUnit:      habit.TargetUnit,
		IsPinned:        habit.IsPinned,
		Status:          string(habit.Status),
		StartDate:       dateValue(habit.StartDate),
		ReminderEnabled: habit.ReminderEnabled,
		ReminderTime:    textValue(habit.ReminderTime),
	})
	if err != nil {
		return entity.Habit{}, err
	}

	return mapHabit(row), nil
}

func (r *habitRepository) DeleteHabit(ctx context.Context, userID, id string) (bool, error) {
	uid, err := parseUUID(userID)
	if err != nil {
		return false, err
	}
	habitID, err := parseUUID(id)
	if err != nil {
		return false, err
	}

	deleted, err := generated.New(r.pool).DeleteHabit(ctx, generated.DeleteHabitParams{
		ID:     habitID,
		UserID: uid,
	})
	if err != nil {
		return false, err
	}

	return deleted > 0, nil
}

func (r *habitRepository) HabitHasEntryBefore(ctx context.Context, habitID string, date time.Time) (bool, error) {
	hid, err := parseUUID(habitID)
	if err != nil {
		return false, err
	}

	return generated.New(r.pool).HabitHasEntryBefore(ctx, generated.HabitHasEntryBeforeParams{
		HabitID:   hid,
		EntryDate: dateValue(date),
	})
}

func (r *habitRepository) ListEntriesForUser(ctx context.Context, userID string, status entity.Status, from, to time.Time, limit, offset int) ([]entity.Entry, error) {
	uid, err := parseUUID(userID)
	if err != nil {
		return nil, err
	}

	rows, err := generated.New(r.pool).ListEntriesForUser(ctx, generated.ListEntriesForUserParams{
		UserID:      uid,
		Status:      string(status),
		EntryDate:   dateValue(from),
		EntryDate_2: dateValue(to),
		Limit:       int32(limit),
		Offset:      int32(offset),
	})
	if err != nil {
		return nil, err
	}

	entries := make([]entity.Entry, len(rows))
	for i, row := range rows {
		entries[i] = entity.Entry{
			HabitID: uuidString(row.HabitID),
			Date:    row.EntryDate.Time,
			Value:   int(row.Value),
		}
	}

	return entries, nil
}

func (r *habitRepository) ListEntries(ctx context.Context, habitID string, from, to time.Time, limit, offset int) ([]entity.Entry, int, error) {
	hid, err := parseUUID(habitID)
	if err != nil {
		return nil, 0, err
	}

	queries := generated.New(r.pool)

	total, err := queries.CountEntries(ctx, generated.CountEntriesParams{
		HabitID:     hid,
		EntryDate:   dateValue(from),
		EntryDate_2: dateValue(to),
	})
	if err != nil {
		return nil, 0, err
	}

	rows, err := queries.ListEntries(ctx, generated.ListEntriesParams{
		HabitID:     hid,
		EntryDate:   dateValue(from),
		EntryDate_2: dateValue(to),
		Limit:       int32(limit),
		Offset:      int32(offset),
	})
	if err != nil {
		return nil, 0, err
	}

	entries := make([]entity.Entry, len(rows))
	for i, row := range rows {
		entries[i] = entity.Entry{
			ID:        uuidString(row.ID),
			HabitID:   uuidString(row.HabitID),
			Date:      row.EntryDate.Time,
			Value:     int(row.Value),
			CreatedAt: row.CreatedAt.Time,
			UpdatedAt: row.UpdatedAt.Time,
		}
	}

	return entries, int(total), nil
}

func (r *habitRepository) UpsertEntry(ctx context.Context, habitID string, date time.Time, value int) error {
	hid, err := parseUUID(habitID)
	if err != nil {
		return err
	}

	return generated.New(r.pool).UpsertEntry(ctx, generated.UpsertEntryParams{
		HabitID:   hid,
		EntryDate: dateValue(date),
		Value:     int32(value),
	})
}

func (r *habitRepository) DeleteEntry(ctx context.Context, habitID string, date time.Time) error {
	hid, err := parseUUID(habitID)
	if err != nil {
		return err
	}

	return generated.New(r.pool).DeleteEntry(ctx, generated.DeleteEntryParams{
		HabitID:   hid,
		EntryDate: dateValue(date),
	})
}

func (r *habitRepository) ListHabitStreaks(ctx context.Context, userID string, status entity.Status, today time.Time) (map[string]entity.Streak, error) {
	uid, err := parseUUID(userID)
	if err != nil {
		return nil, err
	}

	rows, err := generated.New(r.pool).ListHabitStreaks(ctx, generated.ListHabitStreaksParams{
		UserID:  uid,
		Status:  string(status),
		Column3: dateValue(today),
	})
	if err != nil {
		return nil, err
	}

	streaks := make(map[string]entity.Streak, len(rows))
	for _, row := range rows {
		streaks[uuidString(row.HabitID)] = entity.Streak{
			Count:     int(row.Streak),
			DoneToday: row.DoneToday,
		}
	}

	return streaks, nil
}

func (r *habitRepository) ReadingStreak(ctx context.Context, userID string, today time.Time) (entity.Streak, error) {
	uid, err := parseUUID(userID)
	if err != nil {
		return entity.Streak{}, err
	}

	row, err := generated.New(r.pool).ReadingStreak(ctx, generated.ReadingStreakParams{
		UserID:  uid,
		Column2: dateValue(today),
	})
	if err != nil {
		return entity.Streak{}, err
	}

	return entity.Streak{Count: int(row.Streak), DoneToday: row.DoneToday}, nil
}

func (r *habitRepository) ListPrayerKeys(ctx context.Context, userID string, date time.Time) ([]string, error) {
	uid, err := parseUUID(userID)
	if err != nil {
		return nil, err
	}

	return generated.New(r.pool).ListPrayerLogsByDate(ctx, generated.ListPrayerLogsByDateParams{
		UserID:     uid,
		PrayerDate: dateValue(date),
	})
}

func (r *habitRepository) CountPrayerKeys(ctx context.Context, userID string, date time.Time) (int, error) {
	uid, err := parseUUID(userID)
	if err != nil {
		return 0, err
	}

	count, err := generated.New(r.pool).CountPrayerLogs(ctx, generated.CountPrayerLogsParams{
		UserID:     uid,
		PrayerDate: dateValue(date),
	})
	if err != nil {
		return 0, err
	}

	return int(count), nil
}

func (r *habitRepository) InsertPrayerLog(ctx context.Context, userID string, date time.Time, key string) error {
	uid, err := parseUUID(userID)
	if err != nil {
		return err
	}

	return generated.New(r.pool).InsertPrayerLog(ctx, generated.InsertPrayerLogParams{
		UserID:     uid,
		PrayerDate: dateValue(date),
		PrayerKey:  key,
	})
}

func (r *habitRepository) DeletePrayerLog(ctx context.Context, userID string, date time.Time, key string) error {
	uid, err := parseUUID(userID)
	if err != nil {
		return err
	}

	return generated.New(r.pool).DeletePrayerLog(ctx, generated.DeletePrayerLogParams{
		UserID:     uid,
		PrayerDate: dateValue(date),
		PrayerKey:  key,
	})
}

func (r *habitRepository) ListReadingActivityDates(ctx context.Context, userID string, from, to time.Time, limit, offset int) ([]time.Time, error) {
	uid, err := parseUUID(userID)
	if err != nil {
		return nil, err
	}

	rows, err := generated.New(r.pool).ListReadingActivityDates(ctx, generated.ListReadingActivityDatesParams{
		UserID:         uid,
		ActivityDate:   dateValue(from),
		ActivityDate_2: dateValue(to),
		Limit:          int32(limit),
		Offset:         int32(offset),
	})
	if err != nil {
		return nil, err
	}

	dates := make([]time.Time, len(rows))
	for i, row := range rows {
		dates[i] = row.Time
	}

	return dates, nil
}

func (r *habitRepository) CountReadingActivityDates(ctx context.Context, userID string, from, to time.Time) (int, error) {
	uid, err := parseUUID(userID)
	if err != nil {
		return 0, err
	}

	count, err := generated.New(r.pool).CountReadingActivityDates(ctx, generated.CountReadingActivityDatesParams{
		UserID:         uid,
		ActivityDate:   dateValue(from),
		ActivityDate_2: dateValue(to),
	})
	if err != nil {
		return 0, err
	}

	return int(count), nil
}

func dateValue(value time.Time) pgtype.Date {
	return pgtype.Date{Time: value, Valid: true}
}

func int4Ptr(value *int) pgtype.Int4 {
	if value == nil {
		return pgtype.Int4{}
	}

	return pgtype.Int4{Int32: int32(*value), Valid: true}
}
