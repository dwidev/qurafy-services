package repository

import (
	"context"

	"github.com/jackc/pgx/v5/pgtype"

	"qurafy-services/db/generated"
	"qurafy-services/internal/khatam/entity"
)

type khatamTx struct {
	tx generated.DBTX
}

func NewKhatamTx(tx generated.DBTX) KhatamTx {
	return &khatamTx{tx: tx}
}

func (h *khatamTx) CreateSession(ctx context.Context, session entity.ReadingSession) (entity.ReadingSession, error) {
	return createSession(ctx, h.tx, session)
}

func (h *khatamTx) UpdateScheduleStatus(ctx context.Context, id string, status entity.ScheduleStatus) error {
	parsed, err := parseUUID(id)
	if err != nil {
		return err
	}

	return generated.New(h.tx).UpdateKhatamScheduleStatus(ctx, generated.UpdateKhatamScheduleStatusParams{
		ID:     parsed,
		Status: pgtype.Text{String: string(status), Valid: true},
	})
}

func (h *khatamTx) UpdatePlanStatus(ctx context.Context, id string, status entity.PlanStatus) error {
	parsed, err := parseUUID(id)
	if err != nil {
		return err
	}

	return generated.New(h.tx).UpdateKhatamPlanStatus(ctx, generated.UpdateKhatamPlanStatusParams{
		ID:     parsed,
		Status: string(status),
	})
}
