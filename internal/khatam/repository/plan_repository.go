package repository

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"qurafy-services/db/generated"
	"qurafy-services/internal/khatam/entity"
)

type planRepository struct{ pool *pgxpool.Pool }

func NewPlanRepository(pool *pgxpool.Pool) PlanRepository {
	return &planRepository{pool: pool}
}

func (r *planRepository) FindActiveByUserID(ctx context.Context, userID string) (entity.KhatamPlan, bool, error) {
	parsed, err := parseUUID(userID)
	if err != nil {
		return entity.KhatamPlan{}, false, err
	}

	row, err := generated.New(r.pool).FindActiveKhatamPlanByUserID(ctx, parsed)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return entity.KhatamPlan{}, false, nil
		}
		return entity.KhatamPlan{}, false, err
	}

	plan, mapErr := mapPlan(row, nil)
	return plan, true, mapErr
}

func (r *planRepository) FindByID(ctx context.Context, id string) (entity.KhatamPlan, bool, error) {
	parsed, err := parseUUID(id)
	if err != nil {
		return entity.KhatamPlan{}, false, err
	}

	row, err := generated.New(r.pool).FindKhatamPlanByID(ctx, parsed)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return entity.KhatamPlan{}, false, nil
		}
		return entity.KhatamPlan{}, false, err
	}

	plan, mapErr := mapPlan(row, nil)
	return plan, true, mapErr
}

func createPlan(ctx context.Context, db generated.DBTX, plan entity.KhatamPlan) (entity.KhatamPlan, error) {
	id, err := parseUUID(plan.ID)
	if err != nil {
		return entity.KhatamPlan{}, err
	}

	userID, err := parseUUID(plan.UserID)
	if err != nil {
		return entity.KhatamPlan{}, err
	}

	created, err := generated.New(db).CreateKhatamPlan(ctx, generated.CreateKhatamPlanParams{
		ID:            id,
		UserID:        userID,
		Name:          text(plan.Name),
		StartPosition: marshalPosition(plan.StartPosition),
		StartSource:   string(plan.StartSource),
		StartDate:     date(plan.StartDate),
		TargetDate:    date(plan.TargetDate),
		Status:        string(plan.Status),
	})

	return mapPlan(created, err)
}

func (r *planRepository) Create(ctx context.Context, plan entity.KhatamPlan) (entity.KhatamPlan, error) {
	return createPlan(ctx, r.pool, plan)
}

func (r *planRepository) UpdateTargetDate(ctx context.Context, id string, target time.Time) error {
	parsed, err := parseUUID(id)
	if err != nil {
		return err
	}

	return generated.New(r.pool).UpdateKhatamPlanTargetDate(ctx, generated.UpdateKhatamPlanTargetDateParams{
		ID:         parsed,
		TargetDate: date(target),
	})
}

func (r *planRepository) UpdateStatus(ctx context.Context, id string, status entity.PlanStatus) error {
	parsed, err := parseUUID(id)
	if err != nil {
		return err
	}

	return generated.New(r.pool).UpdateKhatamPlanStatus(ctx, generated.UpdateKhatamPlanStatusParams{
		ID:     parsed,
		Status: string(status),
	})
}

func (r *planRepository) FindPausesByPlanID(ctx context.Context, planID string) ([]entity.PlanPause, error) {
	parsed, err := parseUUID(planID)
	if err != nil {
		return nil, err
	}

	rows, err := generated.New(r.pool).FindPlanPausesByPlanID(ctx, parsed)
	if err != nil {
		return nil, err
	}

	pauses := make([]entity.PlanPause, 0, len(rows))
	for _, row := range rows {
		pauses = append(pauses, mapPlanPause(row))
	}

	return pauses, nil
}

func (r *planRepository) FindLatestPauseByPlanID(ctx context.Context, planID string) (entity.PlanPause, bool, error) {
	parsed, err := parseUUID(planID)
	if err != nil {
		return entity.PlanPause{}, false, err
	}

	row, err := generated.New(r.pool).FindLatestPlanPauseByPlanID(ctx, parsed)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return entity.PlanPause{}, false, nil
		}

		return entity.PlanPause{}, false, err
	}

	return mapPlanPause(row), true, nil
}

func (r *planRepository) CountPausesByPlanID(ctx context.Context, planID string) (int, error) {
	parsed, err := parseUUID(planID)
	if err != nil {
		return 0, err
	}

	count, err := generated.New(r.pool).CountPlanPausesByPlanID(ctx, parsed)
	if err != nil {
		return 0, err
	}

	return int(count), nil
}

func (r *planRepository) SumPauseShiftDaysByPlanID(ctx context.Context, planID string) (int, error) {
	parsed, err := parseUUID(planID)
	if err != nil {
		return 0, err
	}

	total, err := generated.New(r.pool).SumPlanPauseShiftDaysByPlanID(ctx, parsed)
	if err != nil {
		return 0, err
	}

	return int(total), nil
}

func (r *planRepository) UpdatePause(ctx context.Context, pauseID string, endDate time.Time, shiftDays int) error {
	parsed, err := parseUUID(pauseID)
	if err != nil {
		return err
	}

	return generated.New(r.pool).UpdatePlanPause(ctx, generated.UpdatePlanPauseParams{
		ID:        parsed,
		EndDate:   date(endDate),
		ShiftDays: int32(shiftDays),
	})
}

func (r *planRepository) FindPauseRangesByUserID(ctx context.Context, userID string) ([]entity.PauseRange, error) {
	parsed, err := parseUUID(userID)
	if err != nil {
		return nil, err
	}

	rows, err := generated.New(r.pool).FindPauseRangesByUserID(ctx, parsed)
	if err != nil {
		return nil, err
	}

	return mapPauseRangesByUserID(rows), nil
}

func (r *planRepository) HasAnyPlan(ctx context.Context, userID string) (bool, error) {
	parsed, err := parseUUID(userID)
	if err != nil {
		return false, err
	}

	return generated.New(r.pool).HasAnyKhatamPlan(ctx, parsed)
}
