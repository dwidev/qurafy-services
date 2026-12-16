package usecase

import (
	"context"
	"sort"
	"time"

	"github.com/google/uuid"

	"qurafy-services/internal/khatam/entity"
	"qurafy-services/internal/khatam/repository"
	"qurafy-services/pkg/apperror"
	"qurafy-services/pkg/timeutil"
)

const (
	maxExcludedRangeDays    = 14
	maxExcludedBackdateDays = 7
	maxExcludedShiftDays    = 90
)

var (
	errExcludedRangeInvalid = apperror.New("EXCLUDED_RANGE_INVALID", "endDate must be on or after startDate", 400)
	errExcludedRangeTooLong = apperror.New("EXCLUDED_RANGE_TOO_LONG", "an excluded range may span at most 14 days", 400)
	errExcludedRangeTooOld  = apperror.New("EXCLUDED_RANGE_TOO_OLD", "an excluded range may start at most 7 days in the past", 400)
	errExcludedShiftExceed  = apperror.New("EXCLUDED_SHIFT_EXCEEDED", "total target shift for this plan may not exceed 90 days", 422)
)

// AddExcludedRangeInput names the inclusive date window the plan does not owe.
type AddExcludedRangeInput struct {
	PlanID    string
	UserID    string
	StartDate time.Time
	EndDate   time.Time
}

// AddExcludedRange marks a date window as excluded: its days stop being owed,
// they no longer count as missed, and the target moves later by the days the
// reader gains. Overlapping ranges merge into one. The endpoint is for the
// active plan only; a period that began before the plan applies only to the
// dates from the plan start onwards.
func (s *Service) AddExcludedRange(ctx context.Context, input AddExcludedRangeInput) (entity.PlanOverview, error) {
	if input.PlanID == "" || input.UserID == "" {
		return entity.PlanOverview{}, apperror.ErrUnauthorized
	}

	plan, err := s.ownedActivePlan(ctx, input.PlanID, input.UserID)
	if err != nil {
		return entity.PlanOverview{}, err
	}

	today := timeutil.Today(ctx)
	start := timeutil.DateOnly(input.StartDate)
	end := timeutil.DateOnly(input.EndDate)

	if input.StartDate.IsZero() || input.EndDate.IsZero() || timeutil.BeforeDate(end, start) {
		return entity.PlanOverview{}, errExcludedRangeInvalid
	}
	if timeutil.DaysInclusive(start, end) > maxExcludedRangeDays {
		return entity.PlanOverview{}, errExcludedRangeTooLong
	}
	if timeutil.BeforeDate(start, today.AddDate(0, 0, -maxExcludedBackdateDays)) {
		return entity.PlanOverview{}, errExcludedRangeTooOld
	}

	ktx, txn, err := s.beginLockedTx(ctx, plan.ID)
	if err != nil {
		return entity.PlanOverview{}, err
	}
	defer func() {
		_ = txn.Rollback(ctx)
	}()

	existing, err := s.plans.FindExcludedRangesByPlanID(ctx, plan.ID)
	if err != nil {
		return entity.PlanOverview{}, err
	}

	oldDays := excludedDaysFrom(existing, plan.StartDate)

	merged := entity.ExcludedRange{
		ID:        uuid.NewString(),
		PlanID:    plan.ID,
		StartDate: start,
		EndDate:   end,
	}

	var overlapping []entity.ExcludedRange
	kept := make([]entity.ExcludedRange, 0, len(existing)+1)
	for _, window := range existing {
		if rangesOverlap(window, merged) {
			overlapping = append(overlapping, window)
			if timeutil.BeforeDate(window.StartDate, merged.StartDate) {
				merged.StartDate = timeutil.DateOnly(window.StartDate)
			}
			if timeutil.AfterDate(window.EndDate, merged.EndDate) {
				merged.EndDate = timeutil.DateOnly(window.EndDate)
			}
			continue
		}
		kept = append(kept, window)
	}

	if timeutil.DaysInclusive(merged.StartDate, merged.EndDate) > maxExcludedRangeDays {
		return entity.PlanOverview{}, errExcludedRangeTooLong
	}

	newDays := excludedDaysFrom(append(kept, merged), plan.StartDate)
	delta := newDays - oldDays

	pauseShift, err := s.plans.SumPauseShiftDaysByPlanID(ctx, plan.ID)
	if err != nil {
		return entity.PlanOverview{}, err
	}
	if pauseShift+newDays > maxExcludedShiftDays {
		return entity.PlanOverview{}, errExcludedShiftExceed
	}

	if len(overlapping) > 0 {
		merged.ID = overlapping[0].ID
		if err := ktx.UpdateExcludedRange(ctx, merged); err != nil {
			return entity.PlanOverview{}, err
		}
		for _, extra := range overlapping[1:] {
			if err := ktx.DeleteExcludedRange(ctx, plan.ID, extra.ID); err != nil {
				return entity.PlanOverview{}, err
			}
		}
	} else if err := ktx.CreateExcludedRange(ctx, merged); err != nil {
		return entity.PlanOverview{}, err
	}

	if err := s.rebuildForExcluded(ctx, ktx, plan, today, delta); err != nil {
		return entity.PlanOverview{}, err
	}

	if err := txn.Commit(ctx); err != nil {
		return entity.PlanOverview{}, err
	}

	s.invalidateAnalytics(ctx, input.UserID)

	return s.Overview(ctx, plan.ID, input.UserID)
}

// RemoveExcludedRange drops one excluded window and moves the target back by
// the days it covered, then rebuilds the remaining schedule.
func (s *Service) RemoveExcludedRange(ctx context.Context, planID, rangeID, userID string) (entity.PlanOverview, error) {
	if planID == "" || userID == "" {
		return entity.PlanOverview{}, apperror.ErrUnauthorized
	}

	plan, err := s.ownedActivePlan(ctx, planID, userID)
	if err != nil {
		return entity.PlanOverview{}, err
	}

	today := timeutil.Today(ctx)

	ktx, txn, err := s.beginLockedTx(ctx, plan.ID)
	if err != nil {
		return entity.PlanOverview{}, err
	}
	defer func() {
		_ = txn.Rollback(ctx)
	}()

	existing, err := s.plans.FindExcludedRangesByPlanID(ctx, plan.ID)
	if err != nil {
		return entity.PlanOverview{}, err
	}

	found := false
	removedDays := 0
	remaining := make([]entity.ExcludedRange, 0, len(existing))
	for _, window := range existing {
		if window.ID == rangeID {
			found = true
			removedDays = excludedDaysFrom([]entity.ExcludedRange{window}, plan.StartDate)
			continue
		}
		remaining = append(remaining, window)
	}
	if !found {
		return entity.PlanOverview{}, apperror.New("EXCLUDED_RANGE_NOT_FOUND", "excluded range not found", 404)
	}

	if err := ktx.DeleteExcludedRange(ctx, plan.ID, rangeID); err != nil {
		return entity.PlanOverview{}, err
	}

	newDays := excludedDaysFrom(remaining, plan.StartDate)
	// The target never moves earlier than the day before the rebuild can lay
	// out the remaining reading days.
	_ = newDays
	if err := s.rebuildForExcluded(ctx, ktx, plan, today, -removedDays); err != nil {
		return entity.PlanOverview{}, err
	}

	if err := txn.Commit(ctx); err != nil {
		return entity.PlanOverview{}, err
	}

	s.invalidateAnalytics(ctx, userID)

	return s.Overview(ctx, plan.ID, userID)
}

// rebuildForExcluded drops untouched schedules in excluded windows, shifts the
// target by delta days, and regenerates the future through the shared engine.
func (s *Service) rebuildForExcluded(ctx context.Context, ktx repository.KhatamTx, plan entity.KhatamPlan, today time.Time, delta int) error {
	if err := ktx.DeleteUntouchedSchedulesInExcludedRanges(ctx, plan.ID); err != nil {
		return err
	}

	anchor, err := s.resolveRebuildAnchor(ctx, plan, today)
	if err != nil {
		return err
	}

	newTarget := clampTargetDate(anchor.ResumePos, anchor.StartDate, plan.TargetDate.AddDate(0, 0, delta))

	_, err = rebuildSchedule(ctx, ktx, plan, anchor, newTarget, false)

	return err
}

func rangesOverlap(a, b entity.ExcludedRange) bool {
	aStart := timeutil.DateOnly(a.StartDate)
	aEnd := timeutil.DateOnly(a.EndDate)
	bStart := timeutil.DateOnly(b.StartDate)
	bEnd := timeutil.DateOnly(b.EndDate)

	return !timeutil.BeforeDate(aEnd, bStart) && !timeutil.BeforeDate(bEnd, aStart)
}

// excludedDaysFrom counts the union of excluded days from the plan start
// onwards. Days before the plan existed are not owed, and overlapping ranges
// (a manual one and a haid-linked one) never double-count a shift.
func excludedDaysFrom(ranges []entity.ExcludedRange, planStart time.Time) int {
	floor := timeutil.DateOnly(planStart)
	type span struct{ start, end time.Time }
	spans := make([]span, 0, len(ranges))
	for _, window := range ranges {
		start := timeutil.DateOnly(window.StartDate)
		end := timeutil.DateOnly(window.EndDate)
		if timeutil.BeforeDate(end, floor) {
			continue
		}
		if timeutil.BeforeDate(start, floor) {
			start = floor
		}
		spans = append(spans, span{start: start, end: end})
	}
	sort.Slice(spans, func(i, j int) bool { return spans[i].start.Before(spans[j].start) })

	total := 0
	var current span
	for i, s := range spans {
		if i == 0 {
			current = s
			continue
		}
		if !timeutil.AfterDate(s.start, current.end.AddDate(0, 0, 1)) {
			if timeutil.AfterDate(s.end, current.end) {
				current.end = s.end
			}
			continue
		}
		total += timeutil.DaysInclusive(current.start, current.end)
		current = s
	}
	if len(spans) > 0 {
		total += timeutil.DaysInclusive(current.start, current.end)
	}

	return total
}

func (s *Service) attachExcludedRanges(ctx context.Context, plan *entity.KhatamPlan) error {
	ranges, err := s.plans.FindExcludedRangesByPlanID(ctx, plan.ID)
	if err != nil {
		return err
	}

	plan.ExcludedRanges = ranges
	plan.ExcludedDays = excludedDaysFrom(ranges, plan.StartDate)

	return nil
}

// SyncHaidRange mirrors a haid cycle as one excluded range on the reader's
// active plan: opening or finishing a period moves the range, and finishing it
// earlier shrinks the range so the remaining days are owed again. A cycle whose
// start is outside the 7-day backdate window (an old period recorded for the
// history) never shifts the plan; any linked range from when it was current is
// removed. No active plan is a no-op.
func (s *Service) SyncHaidRange(ctx context.Context, userID, cycleID string, start, end time.Time) error {
	plan, found, err := s.plans.FindActiveByUserID(ctx, userID)
	if err != nil || !found {
		return err
	}

	today := timeutil.Today(ctx)
	startDate := timeutil.DateOnly(start)
	endDate := timeutil.DateOnly(end)
	if timeutil.BeforeDate(endDate, startDate) {
		endDate = startDate
	}
	maxEnd := startDate.AddDate(0, 0, maxExcludedRangeDays-1)
	if timeutil.AfterDate(endDate, maxEnd) {
		endDate = maxEnd
	}

	wantRange := !timeutil.BeforeDate(startDate, today.AddDate(0, 0, -maxExcludedBackdateDays))

	ktx, txn, err := s.beginLockedTx(ctx, plan.ID)
	if err != nil {
		return err
	}
	defer func() {
		_ = txn.Rollback(ctx)
	}()

	existing, err := s.plans.FindExcludedRangesByPlanID(ctx, plan.ID)
	if err != nil {
		return err
	}

	var linked *entity.ExcludedRange
	kept := make([]entity.ExcludedRange, 0, len(existing)+1)
	for i := range existing {
		if existing[i].HaidCycleID != nil && *existing[i].HaidCycleID == cycleID {
			linked = &existing[i]
			continue
		}
		kept = append(kept, existing[i])
	}

	if !wantRange && linked == nil {
		return nil
	}

	oldDays := excludedDaysFrom(existing, plan.StartDate)
	newRanges := kept
	if wantRange {
		cycle := cycleID
		target := entity.ExcludedRange{
			ID:          uuid.NewString(),
			PlanID:      plan.ID,
			StartDate:   startDate,
			EndDate:     endDate,
			HaidCycleID: &cycle,
		}
		if linked != nil {
			target.ID = linked.ID
			if err := ktx.UpdateExcludedRange(ctx, target); err != nil {
				return err
			}
		} else if err := ktx.CreateExcludedRange(ctx, target); err != nil {
			return err
		}
		newRanges = append(newRanges, target)
	} else if linked != nil {
		if err := ktx.DeleteExcludedRange(ctx, plan.ID, linked.ID); err != nil {
			return err
		}
	}

	newDays := excludedDaysFrom(newRanges, plan.StartDate)
	pauseShift, err := s.plans.SumPauseShiftDaysByPlanID(ctx, plan.ID)
	if err != nil {
		return err
	}
	if pauseShift+newDays > maxExcludedShiftDays {
		s.logger.WarnContext(ctx, "haid excluded range skipped: plan shift cap reached",
			"user_id", userID, "plan_id", plan.ID)
		return nil
	}

	if err := s.rebuildForExcluded(ctx, ktx, plan, today, newDays-oldDays); err != nil {
		return err
	}

	if err := txn.Commit(ctx); err != nil {
		return err
	}

	s.invalidateAnalytics(ctx, userID)

	return nil
}

// RemoveHaidRange removes the excluded range linked to a deleted haid cycle.
func (s *Service) RemoveHaidRange(ctx context.Context, userID, cycleID string) error {
	plan, found, err := s.plans.FindActiveByUserID(ctx, userID)
	if err != nil || !found {
		return err
	}

	today := timeutil.Today(ctx)

	ktx, txn, err := s.beginLockedTx(ctx, plan.ID)
	if err != nil {
		return err
	}
	defer func() {
		_ = txn.Rollback(ctx)
	}()

	existing, err := s.plans.FindExcludedRangesByPlanID(ctx, plan.ID)
	if err != nil {
		return err
	}

	var linked *entity.ExcludedRange
	remaining := make([]entity.ExcludedRange, 0, len(existing))
	for i := range existing {
		if existing[i].HaidCycleID != nil && *existing[i].HaidCycleID == cycleID {
			linked = &existing[i]
			continue
		}
		remaining = append(remaining, existing[i])
	}
	if linked == nil {
		return nil
	}

	oldDays := excludedDaysFrom(existing, plan.StartDate)
	newDays := excludedDaysFrom(remaining, plan.StartDate)

	if err := ktx.DeleteExcludedRange(ctx, plan.ID, linked.ID); err != nil {
		return err
	}

	if err := s.rebuildForExcluded(ctx, ktx, plan, today, newDays-oldDays); err != nil {
		return err
	}

	if err := txn.Commit(ctx); err != nil {
		return err
	}

	s.invalidateAnalytics(ctx, userID)

	return nil
}
