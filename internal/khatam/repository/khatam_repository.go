package repository

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"qurafy-services/db/generated"
	"qurafy-services/internal/khatam/entity"
)

type planRepository struct{ pool *pgxpool.Pool }
type scheduleRepository struct{ pool *pgxpool.Pool }
type sessionRepository struct{ pool *pgxpool.Pool }

func NewPlanRepository(pool *pgxpool.Pool) PlanRepository {
	return &planRepository{pool: pool}
}

func NewScheduleRepository(pool *pgxpool.Pool) ScheduleRepository {
	return &scheduleRepository{pool: pool}
}

func NewSessionRepository(pool *pgxpool.Pool) SessionRepository {
	return &sessionRepository{pool: pool}
}

func (r *planRepository) FindActiveByUserID(ctx context.Context, userID string) (entity.KhatamPlan, bool, error) {
	parsed, err := parseUUID(userID)
	if err != nil {
		return entity.KhatamPlan{}, false, err
	}

	row, err := generated.New(r.pool).FindActiveKhatamPlanByUserID(ctx, parsed)
	if err != nil {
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
	return generated.New(r.pool).UpdateKhatamPlanTargetDate(ctx, parsed, date(target))
}

func (r *planRepository) UpdateStatus(ctx context.Context, id string, status entity.PlanStatus) error {
	parsed, err := parseUUID(id)
	if err != nil {
		return err
	}
	return generated.New(r.pool).UpdateKhatamPlanStatus(ctx, parsed, string(status))
}

func (r *scheduleRepository) CreateMany(ctx context.Context, schedules []entity.PlanSchedule) error {
	queries := generated.New(r.pool)
	for _, schedule := range schedules {
		id, err := parseUUID(schedule.ID)
		if err != nil {
			return err
		}
		planID, err := parseUUID(schedule.PlanID)
		if err != nil {
			return err
		}
		_, err = queries.CreateKhatamSchedule(ctx, generated.CreateKhatamScheduleParams{
			ID:            id,
			PlanID:        planID,
			DayNumber:     int32(schedule.DayNumber),
			ScheduledDate: date(schedule.ScheduledDate),
			StartPosition: marshalPosition(schedule.StartPosition),
			EndPosition:   marshalPosition(schedule.EndPosition),
			Status:        pgtype.Text{},
		})
		if err != nil {
			return err
		}
	}
	return nil
}

func (r *scheduleRepository) FindByPlanID(ctx context.Context, id string) ([]entity.PlanSchedule, error) {
	parsed, err := parseUUID(id)
	if err != nil {
		return nil, err
	}

	rows, err := generated.New(r.pool).FindKhatamSchedulesByPlanID(ctx, parsed)
	if err != nil {
		return nil, err
	}

	items := make([]entity.PlanSchedule, 0, len(rows))
	for _, row := range rows {
		item, mapErr := mapSchedule(row, nil)
		if mapErr != nil {
			return nil, mapErr
		}
		items = append(items, item)
	}
	return items, nil
}

func (r *scheduleRepository) FindByID(ctx context.Context, id string) (entity.PlanSchedule, bool, error) {
	parsed, err := parseUUID(id)
	if err != nil {
		return entity.PlanSchedule{}, false, err
	}

	row, err := generated.New(r.pool).FindKhatamScheduleByID(ctx, parsed)
	if err != nil {
		return entity.PlanSchedule{}, false, err
	}

	item, mapErr := mapSchedule(row, nil)
	return item, true, mapErr
}

func (r *scheduleRepository) UpdateStatus(ctx context.Context, id string, status entity.ScheduleStatus) error {
	parsed, err := parseUUID(id)
	if err != nil {
		return err
	}
	return generated.New(r.pool).UpdateKhatamScheduleStatus(ctx, parsed, pgtype.Text{String: string(status), Valid: true})
}

func (r *scheduleRepository) DeleteFutureByPlanID(ctx context.Context, id string, scheduledDate time.Time) error {
	parsed, err := parseUUID(id)
	if err != nil {
		return err
	}
	return generated.New(r.pool).DeleteFutureKhatamSchedules(ctx, parsed, date(scheduledDate))
}

func (r *sessionRepository) Create(ctx context.Context, session entity.ReadingSession) (entity.ReadingSession, error) {
	id, err := parseUUID(session.ID)
	if err != nil {
		return entity.ReadingSession{}, err
	}
	scheduleID, err := parseUUID(session.ScheduleID)
	if err != nil {
		return entity.ReadingSession{}, err
	}

	var requestID pgtype.UUID
	if session.RequestID != nil {
		requestID, err = parseUUID(*session.RequestID)
		if err != nil {
			return entity.ReadingSession{}, err
		}
	}

	created, err := generated.New(r.pool).CreateKhatamSession(ctx, generated.CreateKhatamSessionParams{
		ID:              id,
		ScheduleID:      scheduleID,
		StartPosition:   marshalPosition(session.StartPosition),
		EndPosition:     marshalPositionValue(session.EndPosition),
		StartedAt:       timestamptz(&session.StartedAt),
		EndedAt:         timestamptz(session.EndedAt),
		DurationSeconds: int4(session.DurationSeconds),
		RequestID:       requestID,
	})
	return mapSession(created, err)
}

func (r *sessionRepository) FindByScheduleID(ctx context.Context, id string) ([]entity.ReadingSession, error) {
	parsed, err := parseUUID(id)
	if err != nil {
		return nil, err
	}

	rows, err := generated.New(r.pool).FindKhatamSessionsByScheduleID(ctx, parsed)
	if err != nil {
		return nil, err
	}

	items := make([]entity.ReadingSession, 0, len(rows))
	for _, row := range rows {
		item, mapErr := mapSession(row, nil)
		if mapErr != nil {
			return nil, mapErr
		}
		items = append(items, item)
	}
	return items, nil
}

func (r *sessionRepository) FindByID(ctx context.Context, id string) (entity.ReadingSession, bool, error) {
	parsed, err := parseUUID(id)
	if err != nil {
		return entity.ReadingSession{}, false, err
	}

	row, err := generated.New(r.pool).FindKhatamSessionByID(ctx, parsed)
	if err != nil {
		return entity.ReadingSession{}, false, err
	}

	item, mapErr := mapSession(row, nil)
	return item, true, mapErr
}
