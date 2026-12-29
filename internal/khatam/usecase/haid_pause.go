package usecase

import (
	"context"
	"time"

	"qurafy-services/internal/khatam/entity"
	"qurafy-services/pkg/apperror"
	"qurafy-services/pkg/timeutil"
)

// ActiveHaidState is the haid tracker's open-period state as khatam needs it.
type ActiveHaidState struct {
	PeriodID      string
	StartedOn     time.Time
	ExpectedEndOn time.Time
}

// ClosedHaidRange is one finished haid period's inclusive date range, used to
// paint haid holidays on the overview consistency calendar.
type ClosedHaidRange struct {
	StartedOn time.Time
	EndedOn   time.Time
}

// HaidStateReader exposes haid periods without khatam importing the haid domain.
type HaidStateReader interface {
	ActiveHaid(ctx context.Context, userID string) (ActiveHaidState, bool, error)
	ClosedHaidPeriods(ctx context.Context, userID string) ([]ClosedHaidRange, error)
}

// HaidPlanChoice is the reader's keep/shift decision on finishing haid.
type HaidPlanChoice string

const (
	HaidPlanChoiceKeep  HaidPlanChoice = "keep"
	HaidPlanChoiceShift HaidPlanChoice = "shift"
)

// HaidResumeOn chooses whether the rebuilt schedule resumes on endedOn (today)
// or the day after endedOn (tomorrow, the default).
type HaidResumeOn string

const (
	HaidResumeOnToday    HaidResumeOn = "today"
	HaidResumeOnTomorrow HaidResumeOn = "tomorrow"
)

type FinishHaidPauseInput struct {
	UserID    string
	PeriodID  string
	StartedOn time.Time
	EndedOn   time.Time
	Choice    HaidPlanChoice
	ResumeOn  HaidResumeOn
}

func (s *Service) attachHaidPause(ctx context.Context, plan *entity.KhatamPlan) error {
	if s.haid == nil || plan == nil {
		return nil
	}
	if plan.Status != entity.PlanStatusActive && plan.Status != entity.PlanStatusUpcoming {
		plan.HaidPause = nil
		return nil
	}
	state, found, err := s.haid.ActiveHaid(ctx, plan.UserID)
	if err != nil {
		return err
	}
	if !found {
		plan.HaidPause = nil
		return nil
	}
	plan.HaidPause = &entity.HaidPause{
		PeriodID:      state.PeriodID,
		StartedOn:     timeutil.DateOnly(state.StartedOn),
		ExpectedEndOn: timeutil.DateOnly(state.ExpectedEndOn),
	}
	return nil
}

// FinishHaidPause applies the reader's keep/shift choice to the active plan once
// the period is finished. Haid days [startedOn, endedOn] become holidays: their
// untouched schedules are removed and the remaining reading is rebuilt from the
// day after endedOn (or the normal anchor if that is later). keep leaves the
// target date unchanged; shift moves it later by the actual inclusive duration.
func (s *Service) FinishHaidPause(ctx context.Context, input FinishHaidPauseInput) error {
	if input.UserID == "" {
		return apperror.ErrUnauthorized
	}
	if input.Choice != HaidPlanChoiceKeep && input.Choice != HaidPlanChoiceShift {
		return apperror.WithMessage(apperror.ErrInvalidRequest, "choice must be keep or shift")
	}
	if input.ResumeOn == "" {
		input.ResumeOn = HaidResumeOnTomorrow
	}
	if input.ResumeOn != HaidResumeOnToday && input.ResumeOn != HaidResumeOnTomorrow {
		return apperror.WithMessage(apperror.ErrInvalidRequest, "resumeOn must be today or tomorrow")
	}
	if input.StartedOn.IsZero() || input.EndedOn.IsZero() {
		return apperror.WithMessage(apperror.ErrInvalidRequest, "startedOn and endedOn are required")
	}

	plan, found, err := s.plans.FindActiveByUserID(ctx, input.UserID)
	if err != nil || !found {
		return err
	}
	if plan.Status != entity.PlanStatusActive && plan.Status != entity.PlanStatusUpcoming {
		return nil
	}

	today := timeutil.Today(ctx)
	started := timeutil.DateOnly(input.StartedOn)
	ended := timeutil.DateOnly(input.EndedOn)
	if timeutil.BeforeDate(ended, started) {
		ended = started
	}
	duration := timeutil.DaysInclusive(started, ended)

	anchor, err := s.resolveRebuildAnchor(ctx, plan, today)
	if err != nil {
		return err
	}
	resumeFloor := ended.AddDate(0, 0, 1)
	if input.ResumeOn == HaidResumeOnToday {
		resumeFloor = ended
	}
	if timeutil.AfterDate(resumeFloor, anchor.StartDate) {
		anchor.StartDate = resumeFloor
	}

	newTarget := timeutil.DateOnly(plan.TargetDate)
	if input.Choice == HaidPlanChoiceShift {
		newTarget = newTarget.AddDate(0, 0, duration)
	}
	newTarget = clampTargetDate(anchor.ResumePos, anchor.StartDate, newTarget)

	ktx, txn, err := s.beginLockedTx(ctx, plan.ID)
	if err != nil {
		return err
	}
	defer func() {
		_ = txn.Rollback(ctx)
	}()

	if err := ktx.DeleteUntouchedSchedulesInDateRange(ctx, plan.ID, started, ended); err != nil {
		return err
	}
	if _, err := rebuildSchedule(ctx, ktx, plan, anchor, newTarget, false); err != nil {
		return err
	}
	if err := ktx.IncrementAdjustmentCount(ctx, plan.ID); err != nil {
		return err
	}
	if err := txn.Commit(ctx); err != nil {
		return err
	}

	s.invalidateAnalytics(ctx, input.UserID)
	return nil
}
