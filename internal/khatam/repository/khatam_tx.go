package repository

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"qurafy-services/db/generated"
	analyticsentity "qurafy-services/internal/analytics/entity"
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

func (h *khatamTx) CreatePlan(ctx context.Context, plan entity.KhatamPlan) (entity.KhatamPlan, error) {
	return createPlan(ctx, h.tx, plan)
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

func (h *khatamTx) RecordSessionRollup(ctx context.Context, userID string, activityDate time.Time, durationSeconds, pagesRead, versesRead int, windowKey string, pauseRanges analyticsentity.PauseRanges) error {
	return h.analyticsRepo.RecordSessionRollup(ctx, userID, activityDate, durationSeconds, pagesRead, versesRead, windowKey, pauseRanges)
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

func (h *khatamTx) LockPlan(ctx context.Context, planID string) error {
	parsed, err := parseUUID(planID)
	if err != nil {
		return err
	}

	_, err = generated.New(h.tx).LockKhatamPlanForUpdate(ctx, parsed)
	return err
}

func (h *khatamTx) CreatePause(ctx context.Context, pause entity.PlanPause) (entity.PlanPause, error) {
	id, err := parseUUID(pause.ID)
	if err != nil {
		return entity.PlanPause{}, err
	}

	planID, err := parseUUID(pause.PlanID)
	if err != nil {
		return entity.PlanPause{}, err
	}

	var reasonCode pgtype.Text
	if pause.ReasonCode != nil {
		reasonCode = pgtype.Text{String: string(*pause.ReasonCode), Valid: true}
	}

	var reasonNote pgtype.Text
	if pause.ReasonNote != nil {
		reasonNote = pgtype.Text{String: *pause.ReasonNote, Valid: true}
	}

	row, err := generated.New(h.tx).CreatePlanPause(ctx, generated.CreatePlanPauseParams{
		ID:         id,
		PlanID:     planID,
		StartDate:  date(pause.StartDate),
		EndDate:    date(pause.EndDate),
		ShiftDays:  int32(pause.ShiftDays),
		ReasonCode: reasonCode,
		ReasonNote: reasonNote,
	})
	if err != nil {
		return entity.PlanPause{}, err
	}

	return mapPlanPause(row), nil
}

func (h *khatamTx) UpdatePause(ctx context.Context, pauseID string, endDate time.Time, shiftDays int) error {
	parsed, err := parseUUID(pauseID)
	if err != nil {
		return err
	}

	return generated.New(h.tx).UpdatePlanPause(ctx, generated.UpdatePlanPauseParams{
		ID:        parsed,
		EndDate:   date(endDate),
		ShiftDays: int32(shiftDays),
	})
}

func (h *khatamTx) DeletePause(ctx context.Context, pauseID string) error {
	parsed, err := parseUUID(pauseID)
	if err != nil {
		return err
	}

	return generated.New(h.tx).DeletePlanPause(ctx, parsed)
}

func (h *khatamTx) DeleteRunningPauses(ctx context.Context, planID string) error {
	parsed, err := parseUUID(planID)
	if err != nil {
		return err
	}

	return generated.New(h.tx).DeleteRunningPausesByPlanID(ctx, parsed)
}

func (h *khatamTx) SetPausedUntil(ctx context.Context, planID string, pausedUntil *time.Time) error {
	parsed, err := parseUUID(planID)
	if err != nil {
		return err
	}

	var value pgtype.Date
	if pausedUntil != nil {
		value = date(*pausedUntil)
	}

	return generated.New(h.tx).SetPlanPausedUntil(ctx, generated.SetPlanPausedUntilParams{
		ID:          parsed,
		PausedUntil: value,
	})
}

func (h *khatamTx) UpdateTargetDate(ctx context.Context, planID string, targetDate time.Time) error {
	parsed, err := parseUUID(planID)
	if err != nil {
		return err
	}

	return generated.New(h.tx).UpdateKhatamPlanTargetDate(ctx, generated.UpdateKhatamPlanTargetDateParams{
		ID:         parsed,
		TargetDate: date(targetDate),
	})
}

func (h *khatamTx) IncrementAdjustmentCount(ctx context.Context, planID string) error {
	parsed, err := parseUUID(planID)
	if err != nil {
		return err
	}

	return generated.New(h.tx).IncrementKhatamPlanAdjustmentCount(ctx, parsed)
}

func (h *khatamTx) RecordSmartRecovery(ctx context.Context, planID string) error {
	parsed, err := parseUUID(planID)
	if err != nil {
		return err
	}

	return generated.New(h.tx).RecordKhatamPlanSmartRecovery(ctx, parsed)
}

func (h *khatamTx) DeleteFutureSchedules(ctx context.Context, planID string, from time.Time) error {
	parsed, err := parseUUID(planID)
	if err != nil {
		return err
	}

	return generated.New(h.tx).DeleteFutureKhatamSchedules(ctx, generated.DeleteFutureKhatamSchedulesParams{
		PlanID:        parsed,
		ScheduledDate: date(from),
	})
}

func (h *khatamTx) DeleteUntouchedSchedulesInPauseRanges(ctx context.Context, planID string) error {
	parsed, err := parseUUID(planID)
	if err != nil {
		return err
	}

	return generated.New(h.tx).DeleteUntouchedSchedulesInPauseRanges(ctx, parsed)
}

func (h *khatamTx) CreateSchedules(ctx context.Context, schedules []entity.PlanSchedule) error {
	return createManySchedules(ctx, h.tx, schedules)
}

func (h *khatamTx) MaxDayNumber(ctx context.Context, planID string) (int, error) {
	parsed, err := parseUUID(planID)
	if err != nil {
		return 0, err
	}

	maxDay, err := generated.New(h.tx).FindMaxScheduleDayNumber(ctx, parsed)
	if err != nil {
		return 0, err
	}

	return int(maxDay), nil
}

func (h *khatamTx) DeleteUntouchedSchedulesInExcludedRanges(ctx context.Context, planID string) error {
	parsed, err := parseUUID(planID)
	if err != nil {
		return err
	}

	return generated.New(h.tx).DeleteUntouchedSchedulesInExcludedRanges(ctx, parsed)
}

func (h *khatamTx) CreateExcludedRange(ctx context.Context, excluded entity.ExcludedRange) error {
	id, err := parseUUID(excluded.ID)
	if err != nil {
		return err
	}
	planID, err := parseUUID(excluded.PlanID)
	if err != nil {
		return err
	}

	haidCycleID, err := optionalUUID(excluded.HaidCycleID)
	if err != nil {
		return err
	}

	_, err = generated.New(h.tx).CreatePlanExcludedRange(ctx, generated.CreatePlanExcludedRangeParams{
		ID:          id,
		PlanID:      planID,
		StartDate:   date(excluded.StartDate),
		EndDate:     date(excluded.EndDate),
		HaidCycleID: haidCycleID,
	})

	return err
}

func (h *khatamTx) UpdateExcludedRange(ctx context.Context, excluded entity.ExcludedRange) error {
	id, err := parseUUID(excluded.ID)
	if err != nil {
		return err
	}
	planID, err := parseUUID(excluded.PlanID)
	if err != nil {
		return err
	}

	return generated.New(h.tx).UpdatePlanExcludedRange(ctx, generated.UpdatePlanExcludedRangeParams{
		ID:        id,
		StartDate: date(excluded.StartDate),
		EndDate:   date(excluded.EndDate),
		PlanID:    planID,
	})
}

func (h *khatamTx) DeleteExcludedRange(ctx context.Context, planID, id string) error {
	parsedPlan, err := parseUUID(planID)
	if err != nil {
		return err
	}
	parsedID, err := parseUUID(id)
	if err != nil {
		return err
	}

	return generated.New(h.tx).DeletePlanExcludedRange(ctx, generated.DeletePlanExcludedRangeParams{
		ID:     parsedID,
		PlanID: parsedPlan,
	})
}

func optionalUUID(value *string) (pgtype.UUID, error) {
	if value == nil || *value == "" {
		return pgtype.UUID{}, nil
	}
	return parseUUID(*value)
}
