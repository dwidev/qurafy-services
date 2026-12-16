package repository

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"qurafy-services/db/generated"
	"qurafy-services/internal/haid/entity"
)

type repository struct{ pool *pgxpool.Pool }

func New(pool *pgxpool.Pool) Repository {
	return &repository{pool: pool}
}

func parseUUID(value string) (pgtype.UUID, error) {
	id, err := uuid.Parse(value)
	if err != nil {
		return pgtype.UUID{}, err
	}
	return pgtype.UUID{Bytes: id, Valid: true}, nil
}

func date(value time.Time) pgtype.Date {
	return pgtype.Date{Time: value.UTC(), Valid: true}
}

func nullableDate(value *time.Time) pgtype.Date {
	if value == nil {
		return pgtype.Date{}
	}
	return date(*value)
}

func nullableText(value *string) pgtype.Text {
	if value == nil {
		return pgtype.Text{}
	}
	return pgtype.Text{String: *value, Valid: true}
}

func mapPeriod(row generated.MenstrualCycle) entity.Period {
	period := entity.Period{
		ID:        uuid.UUID(row.ID.Bytes).String(),
		UserID:    uuid.UUID(row.UserID.Bytes).String(),
		StartedOn: row.StartedOn.Time,
		CreatedAt: row.CreatedAt.Time,
		UpdatedAt: row.UpdatedAt.Time,
	}
	if row.EndedOn.Valid {
		ended := row.EndedOn.Time
		period.EndedOn = &ended
	}
	if row.Note.Valid {
		note := row.Note.String
		period.Note = &note
	}
	if row.PlanChoiceApplied.Valid {
		choice := row.PlanChoiceApplied.String
		period.PlanChoiceApplied = &choice
	}
	return period
}

func (r *repository) ListPeriods(ctx context.Context, userID string) ([]entity.Period, error) {
	parsed, err := parseUUID(userID)
	if err != nil {
		return nil, err
	}
	rows, err := generated.New(r.pool).ListMenstrualCycles(ctx, parsed)
	if err != nil {
		return nil, err
	}
	periods := make([]entity.Period, 0, len(rows))
	for _, row := range rows {
		periods = append(periods, mapPeriod(row))
	}
	return periods, nil
}

func (r *repository) FindByIDForUser(ctx context.Context, id, userID string) (entity.Period, bool, error) {
	parsedID, err := parseUUID(id)
	if err != nil {
		return entity.Period{}, false, err
	}
	parsedUser, err := parseUUID(userID)
	if err != nil {
		return entity.Period{}, false, err
	}
	row, err := generated.New(r.pool).FindMenstrualCycleByIDForUser(ctx, generated.FindMenstrualCycleByIDForUserParams{ID: parsedID, UserID: parsedUser})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return entity.Period{}, false, nil
		}
		return entity.Period{}, false, err
	}
	return mapPeriod(row), true, nil
}

func (r *repository) FindOpen(ctx context.Context, userID string) (entity.Period, bool, error) {
	parsed, err := parseUUID(userID)
	if err != nil {
		return entity.Period{}, false, err
	}
	row, err := generated.New(r.pool).FindOpenMenstrualCycle(ctx, parsed)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return entity.Period{}, false, nil
		}
		return entity.Period{}, false, err
	}
	return mapPeriod(row), true, nil
}

func (r *repository) FindByStartedOn(ctx context.Context, userID string, startedOn time.Time) (entity.Period, bool, error) {
	parsed, err := parseUUID(userID)
	if err != nil {
		return entity.Period{}, false, err
	}
	row, err := generated.New(r.pool).FindMenstrualCycleByStartedOn(ctx, generated.FindMenstrualCycleByStartedOnParams{UserID: parsed, StartedOn: date(startedOn)})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return entity.Period{}, false, nil
		}
		return entity.Period{}, false, err
	}
	return mapPeriod(row), true, nil
}

func (r *repository) Create(ctx context.Context, userID string, startedOn time.Time, endedOn *time.Time, note *string) (entity.Period, error) {
	parsed, err := parseUUID(userID)
	if err != nil {
		return entity.Period{}, err
	}
	row, err := generated.New(r.pool).CreateMenstrualCycle(ctx, generated.CreateMenstrualCycleParams{
		UserID:    parsed,
		StartedOn: date(startedOn),
		EndedOn:   nullableDate(endedOn),
		Note:      nullableText(note),
	})
	if err != nil {
		return entity.Period{}, err
	}
	return mapPeriod(row), nil
}

func (r *repository) Update(ctx context.Context, id, userID string, startedOn time.Time, endedOn *time.Time, note *string) (entity.Period, error) {
	parsedID, err := parseUUID(id)
	if err != nil {
		return entity.Period{}, err
	}
	parsedUser, err := parseUUID(userID)
	if err != nil {
		return entity.Period{}, err
	}
	row, err := generated.New(r.pool).UpdateMenstrualCycle(ctx, generated.UpdateMenstrualCycleParams{
		ID:        parsedID,
		StartedOn: date(startedOn),
		EndedOn:   nullableDate(endedOn),
		Note:      nullableText(note),
		UserID:    parsedUser,
	})
	if err != nil {
		return entity.Period{}, err
	}
	return mapPeriod(row), nil
}

func (r *repository) Finish(ctx context.Context, id, userID string, startedOn, endedOn time.Time, note *string, planChoice string) (entity.Period, bool, error) {
	parsedID, err := parseUUID(id)
	if err != nil {
		return entity.Period{}, false, err
	}
	parsedUser, err := parseUUID(userID)
	if err != nil {
		return entity.Period{}, false, err
	}
	row, err := generated.New(r.pool).FinishMenstrualCycle(ctx, generated.FinishMenstrualCycleParams{
		ID:                parsedID,
		StartedOn:         date(startedOn),
		EndedOn:           date(endedOn),
		Note:              nullableText(note),
		PlanChoiceApplied: nullableText(&planChoice),
		UserID:            parsedUser,
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return entity.Period{}, false, nil
		}
		return entity.Period{}, false, err
	}
	return mapPeriod(row), true, nil
}

func (r *repository) Delete(ctx context.Context, id, userID string) (bool, error) {
	parsedID, err := parseUUID(id)
	if err != nil {
		return false, err
	}
	parsedUser, err := parseUUID(userID)
	if err != nil {
		return false, err
	}
	rows, err := generated.New(r.pool).DeleteMenstrualCycle(ctx, generated.DeleteMenstrualCycleParams{ID: parsedID, UserID: parsedUser})
	if err != nil {
		return false, err
	}
	return rows > 0, nil
}

func (r *repository) ListOpenForReminder(ctx context.Context) ([]entity.ReminderCandidate, error) {
	rows, err := generated.New(r.pool).ListOpenMenstrualCyclesForReminder(ctx)
	if err != nil {
		return nil, err
	}
	candidates := make([]entity.ReminderCandidate, 0, len(rows))
	for _, row := range rows {
		candidates = append(candidates, entity.ReminderCandidate{
			PeriodID:         uuid.UUID(row.ID.Bytes).String(),
			UserID:           uuid.UUID(row.UserID.Bytes).String(),
			StartedOn:        row.StartedOn.Time,
			Timezone:         row.Timezone,
			PeriodLengthDays: int(row.PeriodLengthDays),
		})
	}
	return candidates, nil
}

func (r *repository) ClaimReminder(ctx context.Context, id string) (bool, error) {
	parsed, err := parseUUID(id)
	if err != nil {
		return false, err
	}
	rows, err := generated.New(r.pool).ClaimMenstrualCycleHReminder(ctx, parsed)
	if err != nil {
		return false, err
	}
	return rows > 0, nil
}
