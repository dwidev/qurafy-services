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

func (r *planRepository) Create(ctx context.Context, plan entity.KhatamPlan) (entity.KhatamPlan, error) {
	id, err := parseUUID(plan.ID)
	if err != nil {
		return entity.KhatamPlan{}, err
	}

	userID, err := parseUUID(plan.UserID)
	if err != nil {
		return entity.KhatamPlan{}, err
	}

	created, err := generated.New(r.pool).CreateKhatamPlan(ctx, generated.CreateKhatamPlanParams{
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
