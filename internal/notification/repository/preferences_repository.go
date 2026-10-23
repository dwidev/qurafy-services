package repository

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"qurafy-services/db/generated"
	"qurafy-services/internal/notification/entity"
)

type preferencesRepository struct {
	pool *pgxpool.Pool
}

// NewPreferencesRepository builds the system notification preferences store.
func NewPreferencesRepository(pool *pgxpool.Pool) PreferencesRepository {
	return &preferencesRepository{pool: pool}
}

func (r *preferencesRepository) Find(ctx context.Context, userID string) (entity.Preferences, bool, error) {
	parsed, err := parseUUID(userID)
	if err != nil {
		return entity.Preferences{}, false, err
	}

	row, err := generated.New(r.pool).FindNotificationPreferences(ctx, parsed)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return entity.Preferences{}, false, nil
		}

		return entity.Preferences{}, false, err
	}

	return mapPreferences(row), true, nil
}

func (r *preferencesRepository) FindMany(ctx context.Context, userIDs []string) (map[string]entity.Preferences, error) {
	if len(userIDs) == 0 {
		return map[string]entity.Preferences{}, nil
	}

	parsed, err := parseUUIDs(userIDs)
	if err != nil {
		return nil, err
	}

	rows, err := generated.New(r.pool).FindManyNotificationPreferences(ctx, parsed)
	if err != nil {
		return nil, err
	}

	preferences := make(map[string]entity.Preferences, len(rows))

	for _, row := range rows {
		mapped := mapPreferences(row)
		preferences[mapped.UserID] = mapped
	}

	return preferences, nil
}

func (r *preferencesRepository) BackfillMissing(ctx context.Context, limit int) (int, error) {
	affected, err := generated.New(r.pool).BackfillMissingNotificationPreferences(ctx, int32(limit))
	if err != nil {
		return 0, err
	}

	return int(affected), nil
}

func (r *preferencesRepository) Upsert(ctx context.Context, preferences entity.Preferences) (entity.Preferences, error) {
	parsed, err := parseUUID(preferences.UserID)
	if err != nil {
		return entity.Preferences{}, err
	}

	row, err := generated.New(r.pool).UpsertNotificationPreferences(ctx, generated.UpsertNotificationPreferencesParams{
		UserID:            parsed,
		HikmahEnabled:     preferences.HikmahEnabled,
		PencapaianEnabled: preferences.PencapaianEnabled,
		GroupEnabled:      preferences.GroupEnabled,
	})
	if err != nil {
		return entity.Preferences{}, err
	}

	return mapPreferences(row), nil
}

func (r *preferencesRepository) ListDue(ctx context.Context, now time.Time, limit int) ([]entity.ScheduledPreference, error) {
	rows, err := generated.New(r.pool).ListDueHikmahPreferences(ctx, generated.ListDueHikmahPreferencesParams{
		HikmahNextSendAt: timestamptz(now),
		Limit:            int32(limit),
	})
	if err != nil {
		return nil, err
	}

	due := make([]entity.ScheduledPreference, 0, len(rows))

	for _, row := range rows {
		due = append(due, mapDuePreference(row))
	}

	return due, nil
}

func (r *preferencesRepository) ListDormant(ctx context.Context, limit int) ([]entity.ScheduledPreference, error) {
	rows, err := generated.New(r.pool).ListDormantHikmahPreferences(ctx, int32(limit))
	if err != nil {
		return nil, err
	}

	dormant := make([]entity.ScheduledPreference, 0, len(rows))

	for _, row := range rows {
		dormant = append(dormant, mapDormantPreference(row))
	}

	return dormant, nil
}

func (r *preferencesRepository) UpdateNextSendAt(ctx context.Context, userID string, nextSendAt *time.Time) error {
	parsed, err := parseUUID(userID)
	if err != nil {
		return err
	}

	return generated.New(r.pool).UpdateHikmahNextSendAt(ctx, generated.UpdateHikmahNextSendAtParams{
		UserID:           parsed,
		HikmahNextSendAt: optionalTimestamptz(nextSendAt),
	})
}

func (r *preferencesRepository) UpdateNextSendAtBatch(ctx context.Context, values []NextSendAt) error {
	if len(values) == 0 {
		return nil
	}

	userIDs := make([]string, 0, len(values))
	nextSends := make([]pgtype.Timestamptz, 0, len(values))

	for _, value := range values {
		userIDs = append(userIDs, value.UserID)
		nextSends = append(nextSends, optionalTimestamptz(value.NextSendAt))
	}

	parsed, err := parseUUIDs(userIDs)
	if err != nil {
		return err
	}

	return generated.New(r.pool).UpdateHikmahNextSendAtBatch(ctx, generated.UpdateHikmahNextSendAtBatchParams{
		UserIds:    parsed,
		NextSendAt: nextSends,
	})
}

func (r *preferencesRepository) TouchReconciled(ctx context.Context, userIDs []string, at time.Time) error {
	if len(userIDs) == 0 {
		return nil
	}

	parsed, err := parseUUIDs(userIDs)
	if err != nil {
		return err
	}

	return generated.New(r.pool).TouchHikmahReconciled(ctx, generated.TouchHikmahReconciledParams{
		Column1:          parsed,
		LastReconciledAt: timestamptz(at),
	})
}

func (r *preferencesRepository) ListDueRecap(ctx context.Context, now time.Time, limit int) ([]entity.ScheduledPreference, error) {
	rows, err := generated.New(r.pool).ListDueRecapPreferences(ctx, generated.ListDueRecapPreferencesParams{
		RecapNextSendAt: timestamptz(now),
		Limit:           int32(limit),
	})
	if err != nil {
		return nil, err
	}

	due := make([]entity.ScheduledPreference, 0, len(rows))

	for _, row := range rows {
		due = append(due, mapDueRecapPreference(row))
	}

	return due, nil
}

func (r *preferencesRepository) ListDormantRecap(ctx context.Context, limit int) ([]entity.ScheduledPreference, error) {
	rows, err := generated.New(r.pool).ListDormantRecapPreferences(ctx, int32(limit))
	if err != nil {
		return nil, err
	}

	dormant := make([]entity.ScheduledPreference, 0, len(rows))

	for _, row := range rows {
		dormant = append(dormant, mapDormantRecapPreference(row))
	}

	return dormant, nil
}

func (r *preferencesRepository) UpdateRecapNextSendAt(ctx context.Context, userID string, nextSendAt *time.Time) error {
	parsed, err := parseUUID(userID)
	if err != nil {
		return err
	}

	return generated.New(r.pool).UpdateRecapNextSendAt(ctx, generated.UpdateRecapNextSendAtParams{
		UserID:          parsed,
		RecapNextSendAt: optionalTimestamptz(nextSendAt),
	})
}

func (r *preferencesRepository) UpdateRecapNextSendAtBatch(ctx context.Context, values []NextSendAt) error {
	if len(values) == 0 {
		return nil
	}

	userIDs := make([]string, 0, len(values))
	nextSends := make([]pgtype.Timestamptz, 0, len(values))

	for _, value := range values {
		userIDs = append(userIDs, value.UserID)
		nextSends = append(nextSends, optionalTimestamptz(value.NextSendAt))
	}

	parsed, err := parseUUIDs(userIDs)
	if err != nil {
		return err
	}

	return generated.New(r.pool).UpdateRecapNextSendAtBatch(ctx, generated.UpdateRecapNextSendAtBatchParams{
		UserIds:    parsed,
		NextSendAt: nextSends,
	})
}

type dailyVerseRepository struct {
	pool *pgxpool.Pool
}

// NewDailyVerseRepository builds the frozen daily verse store.
func NewDailyVerseRepository(pool *pgxpool.Pool) DailyVerseRepository {
	return &dailyVerseRepository{pool: pool}
}

func (r *dailyVerseRepository) Find(ctx context.Context, day time.Time) (entity.DailyVerse, bool, error) {
	row, err := generated.New(r.pool).FindDailyVerse(ctx, date(day))
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return entity.DailyVerse{}, false, nil
		}

		return entity.DailyVerse{}, false, err
	}

	return mapDailyVerse(row), true, nil
}

func (r *dailyVerseRepository) Claim(ctx context.Context, verse entity.DailyVerse) (entity.DailyVerse, bool, error) {
	row, err := generated.New(r.pool).ClaimDailyVerse(ctx, generated.ClaimDailyVerseParams{
		VerseDate:     date(verse.VerseDate),
		VerseID:       int16(verse.VerseID),
		SelectionAlgo: verse.SelectionAlgo,
		PushTitle:     verse.PushTitle,
		PushBody:      verse.PushBody,
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			// Another writer published this date first; the caller reads it back.
			return entity.DailyVerse{}, false, nil
		}

		return entity.DailyVerse{}, false, err
	}

	return mapDailyVerse(row), true, nil
}
