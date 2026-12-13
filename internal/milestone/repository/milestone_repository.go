package repository

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"qurafy-services/db/generated"
	"qurafy-services/internal/milestone/entity"
	"qurafy-services/pkg/database"
)

type milestoneRepository struct{}

func New() Repository {
	return &milestoneRepository{}
}

func (r *milestoneRepository) FindRollup(ctx context.Context, tx database.Tx, userID string) (entity.Rollup, bool, error) {
	id, err := parseUUID(userID)
	if err != nil {
		return entity.Rollup{}, false, err
	}

	row, err := generated.New(tx.PgxTx()).FindMilestoneRollup(ctx, id)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return entity.Rollup{}, false, nil
		}
		return entity.Rollup{}, false, err
	}

	return mapRollup(row), true, nil
}

func (r *milestoneRepository) EnsureRollup(ctx context.Context, tx database.Tx, userID string) (entity.Rollup, error) {
	id, err := parseUUID(userID)
	if err != nil {
		return entity.Rollup{}, err
	}

	queries := generated.New(tx.PgxTx())
	if err := queries.CreateMilestoneRollupIfMissing(ctx, id); err != nil {
		return entity.Rollup{}, err
	}

	row, err := queries.LockMilestoneRollup(ctx, id)
	if err != nil {
		return entity.Rollup{}, err
	}

	return mapRollup(row), nil
}

func (r *milestoneRepository) SaveRollup(ctx context.Context, tx database.Tx, rollup entity.Rollup) error {
	id, err := parseUUID(rollup.UserID)
	if err != nil {
		return err
	}

	completedJuz := make([]int32, len(rollup.CompletedJuz))
	for i, juz := range rollup.CompletedJuz {
		completedJuz[i] = int32(juz)
	}

	var backfilledAt pgtype.Timestamptz
	if rollup.BackfilledAt != nil {
		backfilledAt = pgtype.Timestamptz{Time: *rollup.BackfilledAt, Valid: true}
	}

	return generated.New(tx.PgxTx()).UpsertMilestoneRollup(ctx, generated.UpsertMilestoneRollupParams{
		UserID:             id,
		CompletedJuz:       completedJuz,
		SchedulesCompleted: int32(rollup.SchedulesCompleted),
		KhatamCount:        int32(rollup.KhatamCount),
		LongestStreakDays:  int32(rollup.LongestStreakDays),
		BackfilledAt:       backfilledAt,
	})
}

func (r *milestoneRepository) ListCompletedSchedules(ctx context.Context, tx database.Tx, userID string) ([]entity.ScheduleRange, error) {
	id, err := parseUUID(userID)
	if err != nil {
		return nil, err
	}

	rows, err := generated.New(tx.PgxTx()).ListCompletedScheduleRanges(ctx, id)
	if err != nil {
		return nil, err
	}

	ranges := make([]entity.ScheduleRange, 0, len(rows))

	for _, row := range rows {
		start, startErr := decodePosition(row.StartPosition)
		end, endErr := decodePosition(row.EndPosition)
		if startErr != nil || endErr != nil {
			continue
		}

		ranges = append(ranges, entity.ScheduleRange{
			PlanID:     uuid.UUID(row.PlanID.Bytes).String(),
			PlanStatus: row.PlanStatus,
			StartSurah: start.Surah,
			StartVerse: start.Verse,
			EndSurah:   end.Surah,
			EndVerse:   end.Verse,
		})
	}

	return ranges, nil
}

func (r *milestoneRepository) GetLongestStreak(ctx context.Context, tx database.Tx, userID string) (int, error) {
	id, err := parseUUID(userID)
	if err != nil {
		return 0, err
	}

	streak, err := generated.New(tx.PgxTx()).GetUserReadingLongestStreak(ctx, id)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return 0, nil
		}
		return 0, err
	}

	return int(streak), nil
}

func (r *milestoneRepository) GetUserCreatedAt(ctx context.Context, tx database.Tx, userID string) (time.Time, error) {
	id, err := parseUUID(userID)
	if err != nil {
		return time.Time{}, err
	}

	createdAt, err := generated.New(tx.PgxTx()).GetUserCreatedAt(ctx, id)
	if err != nil {
		return time.Time{}, err
	}

	return createdAt.Time, nil
}

func (r *milestoneRepository) ListPersonalSessionStarts(ctx context.Context, tx database.Tx, userID string) ([]time.Time, error) {
	id, err := parseUUID(userID)
	if err != nil {
		return nil, err
	}

	rows, err := generated.New(tx.PgxTx()).ListPersonalSessionStartTimes(ctx, id)
	if err != nil {
		return nil, err
	}

	starts := make([]time.Time, 0, len(rows))
	for _, row := range rows {
		if row.Valid {
			starts = append(starts, row.Time)
		}
	}

	return starts, nil
}

func (r *milestoneRepository) ListCompletedPlanTimes(ctx context.Context, tx database.Tx, userID string) ([]entity.CompletedPlan, error) {
	id, err := parseUUID(userID)
	if err != nil {
		return nil, err
	}

	rows, err := generated.New(tx.PgxTx()).ListCompletedPersonalPlanTimes(ctx, id)
	if err != nil {
		return nil, err
	}

	plans := make([]entity.CompletedPlan, 0, len(rows))
	for _, row := range rows {
		if !row.CompletedAt.Valid {
			continue
		}

		plans = append(plans, entity.CompletedPlan{
			PlanID:      uuid.UUID(row.ID.Bytes).String(),
			CompletedAt: row.CompletedAt.Time,
		})
	}

	return plans, nil
}

func (r *milestoneRepository) ListTrophies(ctx context.Context, tx database.Tx, userID string) ([]entity.SpecialTrophy, error) {
	id, err := parseUUID(userID)
	if err != nil {
		return nil, err
	}

	rows, err := generated.New(tx.PgxTx()).ListMilestoneTrophies(ctx, id)
	if err != nil {
		return nil, err
	}

	trophies := make([]entity.SpecialTrophy, 0, len(rows))

	for _, row := range rows {
		trophy := entity.SpecialTrophy{Code: row.Code}
		if row.UnlockedAt.Valid {
			unlockedAt := row.UnlockedAt.Time
			trophy.UnlockedAt = &unlockedAt
		}
		trophies = append(trophies, trophy)
	}

	return trophies, nil
}

func (r *milestoneRepository) AddTrophy(ctx context.Context, tx database.Tx, userID, code string, unlockedAt time.Time) (bool, error) {
	id, err := parseUUID(userID)
	if err != nil {
		return false, err
	}

	rows, err := generated.New(tx.PgxTx()).InsertMilestoneTrophy(ctx, generated.InsertMilestoneTrophyParams{
		UserID:     id,
		Code:       code,
		UnlockedAt: pgtype.Timestamptz{Time: unlockedAt, Valid: true},
	})
	if err != nil {
		return false, err
	}

	return rows > 0, nil
}

func (r *milestoneRepository) DeleteTrophy(ctx context.Context, tx database.Tx, userID, code string) (bool, error) {
	id, err := parseUUID(userID)
	if err != nil {
		return false, err
	}

	rows, err := generated.New(tx.PgxTx()).DeleteMilestoneTrophy(ctx, generated.DeleteMilestoneTrophyParams{
		UserID: id,
		Code:   code,
	})
	if err != nil {
		return false, err
	}

	return rows > 0, nil
}

func (r *milestoneRepository) ListPendingTrophies(ctx context.Context, tx database.Tx, userID string) ([]string, error) {
	id, err := parseUUID(userID)
	if err != nil {
		return nil, err
	}

	return generated.New(tx.PgxTx()).ListPendingMilestoneTrophies(ctx, id)
}

func (r *milestoneRepository) MarkTrophiesNotified(ctx context.Context, tx database.Tx, userID string, codes []string, notifiedAt time.Time) error {
	id, err := parseUUID(userID)
	if err != nil {
		return err
	}

	_, err = generated.New(tx.PgxTx()).MarkMilestoneTrophiesNotified(ctx, generated.MarkMilestoneTrophiesNotifiedParams{
		UserID:     id,
		Codes:      codes,
		NotifiedAt: pgtype.Timestamptz{Time: notifiedAt, Valid: true},
	})

	return err
}

func mapRollup(row generated.UserMilestoneRollup) entity.Rollup {
	completedJuz := make([]int, len(row.CompletedJuz))
	for i, juz := range row.CompletedJuz {
		completedJuz[i] = int(juz)
	}

	var backfilledAt *time.Time
	if row.BackfilledAt.Valid {
		value := row.BackfilledAt.Time
		backfilledAt = &value
	}

	return entity.Rollup{
		UserID:             uuid.UUID(row.UserID.Bytes).String(),
		CompletedJuz:       completedJuz,
		SchedulesCompleted: int(row.SchedulesCompleted),
		KhatamCount:        int(row.KhatamCount),
		LongestStreakDays:  int(row.LongestStreakDays),
		BackfilledAt:       backfilledAt,
	}
}

type storedPosition struct {
	Surah int `json:"surah"`
	Verse int `json:"verse"`
}

func decodePosition(raw []byte) (storedPosition, error) {
	var pos storedPosition
	if err := json.Unmarshal(raw, &pos); err != nil {
		return storedPosition{}, err
	}

	return pos, nil
}

func parseUUID(value string) (pgtype.UUID, error) {
	id, err := uuid.Parse(value)
	if err != nil {
		return pgtype.UUID{}, err
	}

	return pgtype.UUID{Bytes: id, Valid: true}, nil
}
