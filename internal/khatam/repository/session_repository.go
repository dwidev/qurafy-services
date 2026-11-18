package repository

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"qurafy-services/db/generated"
	"qurafy-services/internal/khatam/entity"
	"qurafy-services/pkg/requestid"
)

type sessionRepository struct{ pool *pgxpool.Pool }

func NewSessionRepository(pool *pgxpool.Pool) SessionRepository {
	return &sessionRepository{pool: pool}
}

func createSession(ctx context.Context, db generated.DBTX, session entity.ReadingSession) (entity.ReadingSession, error) {
	sid, err := parseUUID(session.ID)
	if err != nil {
		return entity.ReadingSession{}, err
	}

	scheduleID, err := parseUUID(session.ScheduleID)
	if err != nil {
		return entity.ReadingSession{}, err
	}

	var requestID pgtype.UUID
	if session.RequestID != nil {
		// Nilai non-UUID (mis. timestamp epoch milidetik dari mobile) di-hash
		// menjadi UUID deterministik supaya retry klien tetap idempoten.
		if canonical, ok := requestid.Canonical(*session.RequestID); ok {
			if parsed, err := uuid.Parse(canonical); err == nil {
				requestID = pgtype.UUID{Bytes: parsed, Valid: true}
			}
		}
	}

	created, err := generated.New(db).CreateKhatamSession(ctx, generated.CreateKhatamSessionParams{
		ID:              sid,
		ScheduleID:      scheduleID,
		StartPosition:   marshalPosition(session.StartPosition),
		EndPosition:     marshalPositionValue(session.EndPosition),
		StartedAt:       timestamptz(&session.StartedAt),
		EndedAt:         timestamptz(session.EndedAt),
		DurationSeconds: int4(session.DurationSeconds),
		RequestID:       requestID,
		ReadingSource:   string(session.ReadingSource),
	})

	return mapSession(created, err)
}

func (r *sessionRepository) Create(ctx context.Context, session entity.ReadingSession) (entity.ReadingSession, error) {
	return createSession(ctx, r.pool, session)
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

func (r *sessionRepository) FindByScheduleIDs(ctx context.Context, ids []string) ([]entity.ReadingSession, error) {
	if len(ids) == 0 {
		return []entity.ReadingSession{}, nil
	}

	uuids := make([]pgtype.UUID, 0, len(ids))
	for _, id := range ids {
		parsed, err := parseUUID(id)
		if err != nil {
			return nil, err
		}
		uuids = append(uuids, parsed)
	}

	rows, err := generated.New(r.pool).FindKhatamSessionsByScheduleIDs(ctx, uuids)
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

func (r *sessionRepository) FindByPlanID(ctx context.Context, planID string) ([]entity.ReadingSession, error) {
	parsed, err := parseUUID(planID)
	if err != nil {
		return nil, err
	}

	rows, err := generated.New(r.pool).FindKhatamSessionsByPlanID(ctx, parsed)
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
		if errors.Is(err, pgx.ErrNoRows) {
			return entity.ReadingSession{}, false, nil
		}
		return entity.ReadingSession{}, false, err
	}

	item, mapErr := mapSession(row, nil)
	return item, true, mapErr
}
