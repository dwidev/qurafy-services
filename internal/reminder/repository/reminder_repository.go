package repository

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"qurafy-services/db/generated"
	"qurafy-services/internal/reminder/entity"
)

type reminderRepository struct {
	pool *pgxpool.Pool
}

// NewReminderRepository builds the reminder store over the connection pool.
func NewReminderRepository(pool *pgxpool.Pool) ReminderRepository {
	return &reminderRepository{pool: pool}
}

func (r *reminderRepository) FindSettingsByUserID(ctx context.Context, userID string) (entity.ReminderSharedSettings, bool, error) {
	parsed, err := parseUUID(userID)
	if err != nil {
		return entity.ReminderSharedSettings{}, false, err
	}

	row, err := generated.New(r.pool).FindReminderSettingsByUserID(ctx, parsed)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return entity.ReminderSharedSettings{}, false, nil
		}

		return entity.ReminderSharedSettings{}, false, err
	}

	return mapSharedSettings(row), true, nil
}

func (r *reminderRepository) FindSettingsByUserIDs(ctx context.Context, userIDs []string) (map[string]entity.ReminderSharedSettings, error) {
	parsed, err := parseUUIDs(userIDs)
	if err != nil {
		return nil, err
	}

	rows, err := generated.New(r.pool).ListReminderSettingsByUserIDs(ctx, parsed)
	if err != nil {
		return nil, err
	}

	settings := make(map[string]entity.ReminderSharedSettings, len(rows))

	for _, row := range rows {
		settings[formatUUID(row.UserID)] = mapSharedSettings(row)
	}

	return settings, nil
}

func (r *reminderRepository) UpsertSettings(ctx context.Context, settings entity.ReminderSharedSettings) (entity.ReminderSharedSettings, error) {
	parsed, err := parseUUID(settings.UserID)
	if err != nil {
		return entity.ReminderSharedSettings{}, err
	}

	row, err := generated.New(r.pool).UpsertReminderSettings(ctx, generated.UpsertReminderSettingsParams{
		UserID:                 parsed,
		Timezone:               settings.Timezone,
		SendHour:               int16(settings.SendHour),
		BehindSendHour:         optionalInt2(settings.BehindSendHour),
		QuietHoursEnabled:      settings.QuietHours.Enabled,
		QuietHoursStartMinutes: int16(settings.QuietHours.StartMinutes),
		QuietHoursEndMinutes:   int16(settings.QuietHours.EndMinutes),
	})
	if err != nil {
		return entity.ReminderSharedSettings{}, err
	}

	return mapSharedSettings(row), nil
}

func (r *reminderRepository) FindByUserID(ctx context.Context, userID string) ([]entity.UserReminder, error) {
	parsed, err := parseUUID(userID)
	if err != nil {
		return nil, err
	}

	rows, err := generated.New(r.pool).ListUserReminders(ctx, parsed)
	if err != nil {
		return nil, err
	}

	reminders := make([]entity.UserReminder, 0, len(rows))

	for _, row := range rows {
		reminders = append(reminders, mapReminder(row))
	}

	return reminders, nil
}

func (r *reminderRepository) UpsertKind(ctx context.Context, reminder entity.UserReminder) (entity.UserReminder, error) {
	parsed, err := parseUUID(reminder.UserID)
	if err != nil {
		return entity.UserReminder{}, err
	}

	row, err := generated.New(r.pool).UpsertUserReminder(ctx, generated.UpsertUserReminderParams{
		UserID:     parsed,
		Kind:       string(reminder.Kind),
		IsActive:   reminder.IsActive,
		NextSendAt: optionalTimestamptz(reminder.NextSendAt),
	})
	if err != nil {
		return entity.UserReminder{}, err
	}

	return mapReminder(row), nil
}

func (r *reminderRepository) DeactivateKinds(ctx context.Context, userID string, kinds []entity.ReminderKind) (int, error) {
	parsed, err := parseUUID(userID)
	if err != nil {
		return 0, err
	}

	names := make([]string, 0, len(kinds))

	for _, kind := range kinds {
		names = append(names, string(kind))
	}

	affected, err := generated.New(r.pool).DeactivateUserReminderKinds(ctx, generated.DeactivateUserReminderKindsParams{
		UserID:  parsed,
		Column2: names,
	})
	if err != nil {
		return 0, err
	}

	return int(affected), nil
}

func (r *reminderRepository) UpdateNextSendAt(ctx context.Context, id string, nextSendAt *time.Time) error {
	parsed, err := parseUUID(id)
	if err != nil {
		return err
	}

	return generated.New(r.pool).UpdateUserReminderNextSendAt(ctx, generated.UpdateUserReminderNextSendAtParams{
		ID:         parsed,
		NextSendAt: optionalTimestamptz(nextSendAt),
	})
}

func (r *reminderRepository) ListDue(ctx context.Context, now time.Time, limit int) ([]entity.ScheduledReminder, error) {
	rows, err := generated.New(r.pool).ListDueUserReminders(ctx, generated.ListDueUserRemindersParams{
		NextSendAt: timestamptz(now),
		Limit:      int32(limit),
	})
	if err != nil {
		return nil, err
	}

	due := make([]entity.ScheduledReminder, 0, len(rows))

	for _, row := range rows {
		due = append(due, mapDueReminder(row))
	}

	return due, nil
}

func (r *reminderRepository) ListDormant(ctx context.Context, limit int) ([]entity.ScheduledReminder, error) {
	rows, err := generated.New(r.pool).ListDormantUserReminders(ctx, int32(limit))
	if err != nil {
		return nil, err
	}

	dormant := make([]entity.ScheduledReminder, 0, len(rows))

	for _, row := range rows {
		dormant = append(dormant, mapDormantReminder(row))
	}

	return dormant, nil
}

func (r *reminderRepository) TouchReconciled(ctx context.Context, ids []string, at time.Time) error {
	if len(ids) == 0 {
		return nil
	}

	parsed, err := parseUUIDs(ids)
	if err != nil {
		return err
	}

	return generated.New(r.pool).TouchUserRemindersReconciled(ctx, generated.TouchUserRemindersReconciledParams{
		Column1:          parsed,
		LastReconciledAt: timestamptz(at),
	})
}
