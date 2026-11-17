package repository

import (
	"context"
	"errors"
	"time"

	"qurafy-services/internal/habit/entity"
)

// ErrDuplicate is returned when a create collides with an existing habit: a
// repeated requestId, or a second derived-tilawah habit for the same user.
var ErrDuplicate = errors.New("habit already exists")

// Repository is the storage contract consumed by the habit usecase.
type Repository interface {
	ListHabits(ctx context.Context, userID string, status entity.Status) ([]entity.Habit, error)
	GetHabit(ctx context.Context, userID, id string) (entity.Habit, bool, error)
	// HabitTitleExists reports whether another active habit already uses the
	// same title (case-insensitive). excludeID and requestID may be empty; they
	// keep PATCH on its own title and create retries idempotent.
	HabitTitleExists(ctx context.Context, userID, title, excludeID, requestID string) (bool, error)
	InsertHabit(ctx context.Context, habit entity.Habit) (entity.Habit, error)
	UpdateHabit(ctx context.Context, habit entity.Habit) (entity.Habit, error)
	// DeleteHabit hard-deletes the habit and its entries; false means no row
	// matched the owner.
	DeleteHabit(ctx context.Context, userID, id string) (bool, error)
	// HabitHasEntryBefore reports progress stored earlier than date, so a start
	// date cannot be moved past entries the user already has.
	HabitHasEntryBefore(ctx context.Context, habitID string, date time.Time) (bool, error)

	ListEntriesForUser(ctx context.Context, userID string, status entity.Status, from, to time.Time, limit, offset int) ([]entity.Entry, error)
	ListEntries(ctx context.Context, habitID string, from, to time.Time, limit, offset int) ([]entity.Entry, int, error)
	UpsertEntry(ctx context.Context, habitID string, date time.Time, value int) error
	DeleteEntry(ctx context.Context, habitID string, date time.Time) error

	// ListHabitStreaks aggregates streak + doneToday per manual habit in SQL.
	ListHabitStreaks(ctx context.Context, userID string, status entity.Status, today time.Time) (map[string]entity.Streak, error)
	// ReadingStreak aggregates the streak for derived-tilawah habits.
	ReadingStreak(ctx context.Context, userID string, today time.Time) (entity.Streak, error)

	ListPrayerKeys(ctx context.Context, userID string, date time.Time) ([]string, error)
	CountPrayerKeys(ctx context.Context, userID string, date time.Time) (int, error)
	InsertPrayerLog(ctx context.Context, userID string, date time.Time, key string) error
	DeletePrayerLog(ctx context.Context, userID string, date time.Time, key string) error

	ListReadingActivityDates(ctx context.Context, userID string, from, to time.Time, limit, offset int) ([]time.Time, error)
	CountReadingActivityDates(ctx context.Context, userID string, from, to time.Time) (int, error)
}
