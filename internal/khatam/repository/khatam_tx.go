package repository

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"qurafy-services/db/generated"
	analyticsrepo "qurafy-services/internal/analytics/repository"
	"qurafy-services/internal/khatam/entity"
)

type khatamTx struct {
	tx            generated.DBTX
	analyticsRepo analyticsrepo.AnalyticsRepository
}

func NewKhatamTx(tx generated.DBTX) KhatamTx {
	return &khatamTx{
		tx:            tx,
		analyticsRepo: analyticsrepo.NewAnalyticsRepository(tx),
	}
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

func (h *khatamTx) CompletePlanWithStats(ctx context.Context, planID, userID string, completedAt time.Time, totalReadingSeconds, totalDays int) error {
	return h.analyticsRepo.RecordPlanCompleted(ctx, userID, planID, completedAt, totalReadingSeconds, totalDays)
}

func (h *khatamTx) RecordSessionRollup(ctx context.Context, userID string, activityDate time.Time, durationSeconds, pagesRead, versesRead int, windowKey string) error {
	return h.analyticsRepo.RecordSessionRollup(ctx, userID, activityDate, durationSeconds, pagesRead, versesRead, windowKey)
}

func (h *khatamTx) RecordTargetMet(ctx context.Context, userID string, activityDate time.Time) error {
	return h.analyticsRepo.RecordTargetMet(ctx, userID, activityDate)
}

func (h *khatamTx) CreateReflection(ctx context.Context, ref entity.ScheduleReflection) (entity.ScheduleReflection, error) {
	id, err := parseUUID(ref.ID)
	if err != nil {
		return entity.ScheduleReflection{}, err
	}

	schID, err := parseUUID(ref.ScheduleID)
	if err != nil {
		return entity.ScheduleReflection{}, err
	}

	pID, err := parseUUID(ref.PlanID)
	if err != nil {
		return entity.ScheduleReflection{}, err
	}

	uID, err := parseUUID(ref.UserID)
	if err != nil {
		return entity.ScheduleReflection{}, err
	}

	var iv pgtype.Text
	if ref.EncryptionIv != nil {
		iv = pgtype.Text{String: *ref.EncryptionIv, Valid: true}
	}

	row, err := generated.New(h.tx).CreateScheduleReflection(ctx, generated.CreateScheduleReflectionParams{
		ID:               id,
		ScheduleID:       schID,
		PlanID:           pID,
		UserID:           uID,
		FeelingEmoji:     ref.FeelingEmoji,
		FeelingLabel:     ref.FeelingLabel,
		EncryptedContent: ref.EncryptedContent,
		EncryptionIv:     iv,
	})
	if err != nil {
		return entity.ScheduleReflection{}, err
	}

	return mapScheduleReflection(row, nil)
}
