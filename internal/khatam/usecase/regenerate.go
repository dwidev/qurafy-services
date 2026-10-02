package usecase

import (
	"context"
	"time"

	"qurafy-services/internal/khatam/entity"
	"qurafy-services/pkg/apperror"
	"qurafy-services/pkg/entitlement"
	"qurafy-services/pkg/timeutil"
)

// Regenerate recomputes the remaining schedule from the last recorded reading
// position. It shares one engine with resume (see schedule_engine.go) and writes
// inside a single transaction.
func (s *Service) Regenerate(ctx context.Context, planID string, targetDate time.Time, operation entity.RegenerateOperation) (entity.KhatamPlan, []entity.PlanSchedule, error) {
	if !entity.IsValidRegenerateOperation(operation) {
		return entity.KhatamPlan{}, nil, apperror.WithMessage(apperror.ErrInvalidRequest, "operation must be smart_recovery or target_change")
	}

	plan, ok, err := s.plans.FindByID(ctx, planID)
	if err != nil {
		return entity.KhatamPlan{}, nil, err
	}

	if !ok {
		return entity.KhatamPlan{}, nil, apperror.ErrInvalidRequest
	}

	if operation == entity.RegenerateOperationSmartRecovery {
		tier, err := s.tiers.Tier(ctx, plan.UserID)
		if err != nil {
			return entity.KhatamPlan{}, nil, err
		}

		if tier == entitlement.TierFree && smartRecoveryWindowActive(plan.LastSmartRecoveryAt, time.Now()) {
			nextAvailable := plan.LastSmartRecoveryAt.UTC().Add(SmartRecoveryWindowDuration)
			err := apperror.WithData(
				apperror.ErrSmartRecoveryLimitExceeded,
				map[string]any{"nextAvailableAt": nextAvailable.Format(time.RFC3339)},
			)
			return entity.KhatamPlan{}, nil, err
		}
	}

	today := timeutil.Today(ctx)
	targetDate = timeutil.DateOnly(targetDate)

	if timeutil.BeforeDate(targetDate, today) {
		return entity.KhatamPlan{}, nil, apperror.WithMessage(apperror.ErrInvalidRequest, "target date must be today or in the future")
	}

	anchor, err := s.resolveRebuildAnchor(ctx, plan, today)
	if err != nil {
		return entity.KhatamPlan{}, nil, err
	}

	if isFinalKhatamVerse(highestPosValue(anchor.HighestPos, plan.StartPosition)) {
		return entity.KhatamPlan{}, nil, apperror.WithMessage(apperror.ErrInvalidRequest, "plan is already completed")
	}

	if timeutil.BeforeDate(targetDate, anchor.StartDate) {
		return entity.KhatamPlan{}, nil, apperror.WithMessage(apperror.ErrInvalidRequest, "target date must be on or after schedule start date")
	}

	ktx, txn, err := s.beginLockedTx(ctx, planID)
	if err != nil {
		return entity.KhatamPlan{}, nil, err
	}

	defer func() {
		_ = txn.Rollback(ctx)
	}()

	if _, err := rebuildSchedule(ctx, ktx, plan, anchor, targetDate, false); err != nil {
		return entity.KhatamPlan{}, nil, err
	}

	if err := ktx.IncrementAdjustmentCount(ctx, plan.ID); err != nil {
		return entity.KhatamPlan{}, nil, err
	}

	if operation == entity.RegenerateOperationSmartRecovery {
		if err := ktx.RecordSmartRecovery(ctx, plan.ID); err != nil {
			return entity.KhatamPlan{}, nil, err
		}
		plan.SmartRecoveryCount++
		nowAt := time.Now().UTC()
		plan.LastSmartRecoveryAt = &nowAt
	}

	if err := txn.Commit(ctx); err != nil {
		return entity.KhatamPlan{}, nil, err
	}

	now := time.Now().UTC()
	plan.TargetDate = targetDate
	plan.LastRegeneratedAt = &now

	allSchedules, err := s.schedules.FindByPlanID(ctx, planID)
	if err != nil {
		return entity.KhatamPlan{}, nil, err
	}

	return plan, enrichSchedules(allSchedules), nil
}

func highestPosValue(highestPos *entity.ReadingPosition, defaultPos entity.ReadingPosition) entity.ReadingPosition {
	if highestPos != nil {
		return *highestPos
	}
	return defaultPos
}

// SmartRecoveryWindowDuration is the Free-tier recovery window: 1x per
// rolling 7 days, gated on last_smart_recovery_at. ponytail: calendar-week
// reset when retention metrics justify the added scheduler/cron complexity.
const SmartRecoveryWindowDuration = 7 * 24 * time.Hour

func smartRecoveryWindowActive(lastUsedAt *time.Time, now time.Time) bool {
	if lastUsedAt == nil {
		return false
	}

	return now.Sub(lastUsedAt.UTC()) < SmartRecoveryWindowDuration
}
