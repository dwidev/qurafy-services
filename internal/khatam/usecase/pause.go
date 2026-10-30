package usecase

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"

	analyticsentity "qurafy-services/internal/analytics/entity"
	"qurafy-services/internal/khatam/entity"
	"qurafy-services/pkg/apperror"
	"qurafy-services/pkg/entitlement"
	"qurafy-services/pkg/timeutil"
)

var (
	errPlanNotActive = apperror.New("KHATAM_PLAN_NOT_ACTIVE", "khatam plan is not active", 409)
	errPlanNotPaused = apperror.New("PLAN_NOT_PAUSED", "khatam plan is not paused", 409)
	// errPauseNotStarted marks a stored pause that has not begun yet. A resume
	// cannot act on it, and truncating it would break the pause range check, so
	// the call is refused. The lazy resume treats it as a no-op instead.
	errPauseNotStarted = apperror.New("PAUSE_NOT_STARTED", "this pause has not started yet", 409)
)

type PauseInput struct {
	PlanID     string
	UserID     string
	EndDate    time.Time
	ReasonCode *entity.PauseReason
	ReasonNote *string
	RequestID  string
}

// Pause marks the plan as paused until EndDate. The plan stays the single active
// plan, nothing in the past is touched, and the target date is not moved yet:
// the shift is applied on resume, and the response carries the projection so the
// user is told up front.
func (s *Service) Pause(ctx context.Context, input PauseInput) (entity.PauseResult, error) {
	if input.PlanID == "" || input.UserID == "" {
		return entity.PauseResult{}, apperror.ErrUnauthorized
	}

	plan, err := s.ownedActivePlan(ctx, input.PlanID, input.UserID)
	if err != nil {
		return entity.PauseResult{}, err
	}

	if input.RequestID != "" && s.cache != nil {
		if exists, cacheErr := s.cache.Exists(ctx, explicitPauseKey(input.UserID, input.RequestID)); cacheErr == nil && exists {
			return s.pauseSnapshot(ctx, plan)
		}
	}

	today := timeutil.Today(ctx)

	if input.EndDate.IsZero() {
		return entity.PauseResult{}, apperror.New("PAUSE_END_DATE_REQUIRED", "endDate is required", 400)
	}

	endDate := timeutil.DateOnly(input.EndDate)

	startDate, err := s.pauseStartDate(ctx, plan, today)
	if err != nil {
		return entity.PauseResult{}, err
	}

	latest, hasLatest, err := s.plans.FindLatestPauseByPlanID(ctx, plan.ID)
	if err != nil {
		return entity.PauseResult{}, err
	}

	if plan.IsPaused && hasLatest {
		// Extending a running pause counts as a new pause (BR-PAUSE-6): the range
		// continues from the previous end so coverage stays contiguous. Only a
		// pause that is genuinely running may be extended: one already resumed
		// (shift_days > 0) is history, and chaining onto it would create a pause
		// starting behind the reader. A running pause may start today or tomorrow
		// (today's reading already done); either way the extension simply appends
		// after its end date, so it never begins before the reader is.
		if latest.ShiftDays == 0 {
			startDate = timeutil.DateOnly(latest.EndDate).AddDate(0, 0, 1)
		}
	}

	reasonCode, reasonNote, err := normalizePauseReason(input.ReasonCode, input.ReasonNote)
	if err != nil {
		return entity.PauseResult{}, err
	}

	// Without a client-supplied requestId the key is derived from the intent of the
	// request, so a double tap or a retry after a lost response lands on one pause
	// instead of spending another slot. The cached entry is only honoured while the
	// plan still holds that exact pause, so pausing again after a resume is a new
	// action rather than a replay.
	idempotencyKey := explicitPauseKey(input.UserID, input.RequestID)
	if input.RequestID == "" {
		idempotencyKey = derivedPauseKey(input.UserID, plan.ID, endDate, reasonCode, reasonNote)

		if s.cache != nil {
			if exists, cacheErr := s.cache.Exists(ctx, idempotencyKey); cacheErr == nil && exists && holdsPauseUntil(plan, endDate) {
				return s.pauseSnapshot(ctx, plan)
			}
		}
	}

	if s.cache != nil && input.RequestID != "" {
		if exists, cacheErr := s.cache.Exists(ctx, idempotencyKey); cacheErr == nil && exists {
			return s.pauseSnapshot(ctx, plan)
		}
	}

	if timeutil.BeforeDate(endDate, startDate) {
		return entity.PauseResult{}, apperror.New(
			"PAUSE_RANGE_INVALID",
			fmt.Sprintf("endDate (%s) must be on or after the pause start date (%s)",
				timeutil.FormatDate(endDate), timeutil.FormatDate(startDate)),
			400,
		)
	}

	limits, err := s.pauseLimits(ctx, input.UserID)
	if err != nil {
		return entity.PauseResult{}, err
	}

	count, err := s.plans.CountPausesByPlanID(ctx, plan.ID)
	if err != nil {
		return entity.PauseResult{}, err
	}

	shiftedSoFar, err := s.plans.SumPauseShiftDaysByPlanID(ctx, plan.ID)
	if err != nil {
		return entity.PauseResult{}, err
	}

	if plan.IsPaused && hasLatest {
		shiftedSoFar += timeutil.DaysInclusive(latest.StartDate, latest.EndDate)
	}

	days := timeutil.DaysInclusive(startDate, endDate)

	// A zero limit means the capability is unmetered (Pro), so the product check
	// is skipped. Logical date validation above still applies to every tier.
	if limits.PauseMaxDays > 0 && days > limits.PauseMaxDays {
		return entity.PauseResult{}, apperror.New(
			"PAUSE_DURATION_EXCEEDED",
			fmt.Sprintf("a pause may last at most %d days on your package, requested %d days", limits.PauseMaxDays, days),
			422,
		)
	}

	if limits.PauseMaxCount > 0 && count+1 > limits.PauseMaxCount {
		return entity.PauseResult{}, apperror.New(
			"PAUSE_COUNT_EXCEEDED",
			fmt.Sprintf("a plan may be paused at most %d times on your package, this would be pause number %d", limits.PauseMaxCount, count+1),
			422,
		)
	}

	if limits.PauseMaxTotalShiftDays > 0 && shiftedSoFar+days > limits.PauseMaxTotalShiftDays {
		return entity.PauseResult{}, apperror.New(
			"PAUSE_TOTAL_SHIFT_EXCEEDED",
			fmt.Sprintf("total target shift may not exceed %d days on your package, this would reach %d days", limits.PauseMaxTotalShiftDays, shiftedSoFar+days),
			422,
		)
	}

	ktx, txn, err := s.beginLockedTx(ctx, plan.ID)
	if err != nil {
		return entity.PauseResult{}, err
	}

	defer func() {
		_ = txn.Rollback(ctx)
	}()

	pause := entity.PlanPause{
		ID:         uuid.NewString(),
		PlanID:     plan.ID,
		StartDate:  startDate,
		EndDate:    endDate,
		ReasonCode: reasonCode,
		ReasonNote: reasonNote,
	}

	if _, err := ktx.CreatePause(ctx, pause); err != nil {
		return entity.PauseResult{}, err
	}

	if err := ktx.IncrementAdjustmentCount(ctx, plan.ID); err != nil {
		return entity.PauseResult{}, err
	}

	if err := ktx.SetPausedUntil(ctx, plan.ID, &endDate); err != nil {
		return entity.PauseResult{}, err
	}

	if err := txn.Commit(ctx); err != nil {
		return entity.PauseResult{}, err
	}

	if s.cache != nil {
		_ = s.cache.Set(ctx, idempotencyKey, "1", idempotencyTTL)
	}

	s.invalidateAnalytics(ctx, input.UserID)

	refreshed, ok, err := s.plans.FindByID(ctx, plan.ID)
	if err != nil {
		return entity.PauseResult{}, err
	}

	if !ok {
		return entity.PauseResult{}, errPlanNotFound
	}

	return s.pauseSnapshot(ctx, refreshed)
}

// Resume ends the pause, moves the target date by the days actually paused, and
// rebuilds the schedule from the last recorded reading position.
func (s *Service) Resume(ctx context.Context, planID, userID, requestID string) (entity.ResumeResult, error) {
	if planID == "" || userID == "" {
		return entity.ResumeResult{}, apperror.ErrUnauthorized
	}

	plan, err := s.ownedActivePlan(ctx, planID, userID)
	if err != nil {
		return entity.ResumeResult{}, err
	}

	idempotencyKey := explicitResumeKey(userID, requestID)
	if requestID != "" && s.cache != nil {
		if exists, cacheErr := s.cache.Exists(ctx, idempotencyKey); cacheErr == nil && exists {
			return s.resumeSnapshot(ctx, plan)
		}
	}

	latest, hasLatest, err := s.plans.FindLatestPauseByPlanID(ctx, planID)
	if err != nil {
		return entity.ResumeResult{}, err
	}

	// A resume repeats safely even without a requestId: the key names the pause it
	// closes, so a retry returns the same snapshot instead of a second rebuild. The
	// check runs before the paused check, because after a successful resume the plan
	// is no longer paused and the retry must not look like a fresh request.
	if requestID == "" && hasLatest {
		idempotencyKey = derivedResumeKey(userID, planID, latest.ID)
		if s.cache != nil {
			if exists, cacheErr := s.cache.Exists(ctx, idempotencyKey); cacheErr == nil && exists {
				return s.resumeSnapshot(ctx, plan)
			}
		}
	}

	if !plan.IsPaused {
		// A cancelled pause leaves no row behind, so a retry cannot rebuild the key
		// from the pause it closed. The per-plan marker remembers that this plan was
		// just resumed, so the retry still answers with the snapshot instead of a
		// spurious "not paused".
		if requestID == "" && s.cache != nil {
			if exists, cacheErr := s.cache.Exists(ctx, lastResumeKey(userID, planID)); cacheErr == nil && exists {
				return s.resumeSnapshot(ctx, plan)
			}
		}

		return entity.ResumeResult{}, errPlanNotPaused
	}

	if !hasLatest {
		return entity.ResumeResult{}, errPlanNotPaused
	}

	result, err := s.resumePlan(ctx, plan, timeutil.Today(ctx))
	if err != nil {
		return entity.ResumeResult{}, err
	}

	if s.cache != nil {
		_ = s.cache.Set(ctx, idempotencyKey, "1", idempotencyTTL)
		_ = s.cache.Set(ctx, lastResumeKey(userID, planID), "1", idempotencyTTL)
	}

	s.invalidateAnalytics(ctx, userID)

	return result, nil
}

// ResumeIfExpired runs the pending resume for a plan whose pause end date has
// passed, the same lazy way missed days are marked on read paths. It returns the
// refreshed plan so callers do not keep serving the paused snapshot.
//
// A lazy resume is a self-heal on a read path, so it must never fail the request.
// When the stored pause has not started yet — inconsistent state that a resume
// cannot act on — the plan is served as it is and the error is swallowed rather
// than turning a readable plan into an error page.
func (s *Service) ResumeIfExpired(ctx context.Context, plan entity.KhatamPlan) (entity.KhatamPlan, bool, error) {
	if !plan.IsPaused || plan.PausedUntil == nil {
		return plan, false, nil
	}

	today := timeutil.Today(ctx)
	if !timeutil.AfterDate(today, *plan.PausedUntil) {
		return plan, false, nil
	}

	if _, err := s.resumePlan(ctx, plan, today); err != nil {
		var appErr *apperror.Error
		if errors.As(err, &appErr) && appErr.Code == errPauseNotStarted.Code {
			return plan, false, nil
		}

		return plan, false, err
	}

	s.invalidateAnalytics(ctx, plan.UserID)

	refreshed, ok, err := s.plans.FindByID(ctx, plan.ID)
	if err != nil {
		return plan, false, err
	}

	if !ok {
		return plan, false, errPlanNotFound
	}

	return refreshed, true, nil
}

// resumePlan performs the resume write sequence: truncate the running pause to the
// resumed date, drop untouched rows inside pause windows, shift the target, and
// rebuild the schedule from the last recorded position.
//
// The resume date decides which of three things happens, and the boundary matters:
//
//   - resume on the day the pause starts: no day was skipped, so the pause is
//     cancelled and nothing moves. Recording it as a one-day pause would spend a
//     pause from the package quota and shift the target for a day the reader
//     never lost.
//   - resume before the pause starts: impossible in a healthy plan, because a
//     pause starts today or tomorrow and cannot start in the future. Reaching
//     here means the stored pause is inconsistent, and truncating it would write
//     end_date < start_date and violate ck_plan_pauses_range, so it is refused
//     instead of silently repaired.
//   - resume after the pause starts: the normal case. The pause row is truncated
//     to the day BEFORE the resume date, because the resume day is a reading day,
//     not a paused one: it must render "today"/"upcoming" again, and the target
//     only moves by the days the reader actually lost.
func (s *Service) resumePlan(ctx context.Context, plan entity.KhatamPlan, today time.Time) (entity.ResumeResult, error) {
	latest, found, err := s.plans.FindLatestPauseByPlanID(ctx, plan.ID)
	if err != nil {
		return entity.ResumeResult{}, err
	}

	if !found {
		return entity.ResumeResult{}, errPlanNotPaused
	}

	resumeDate := timeutil.DateOnly(today)
	startDate := timeutil.DateOnly(latest.StartDate)

	// The running pause is the row we truncate or cancel. By default it is the
	// latest row, but when a break was extended, several zero-shift rows chain
	// together and the earliest one is the real start of the break. The earliest
	// row also decides whether the pause has begun, because the tail of an
	// extension can start in the future even though the break already ran.
	runningPause := latest
	if latest.ShiftDays == 0 {
		pauses, pausesErr := s.plans.FindPausesByPlanID(ctx, plan.ID)
		if pausesErr != nil {
			return entity.ResumeResult{}, pausesErr
		}

		for _, pause := range pauses {
			if pause.ShiftDays != 0 {
				continue
			}

			chainStart := timeutil.DateOnly(pause.StartDate)
			if timeutil.BeforeDate(chainStart, startDate) {
				startDate = chainStart
				runningPause = pause
			}
		}
	}

	if timeutil.BeforeDate(resumeDate, startDate) {
		if timeutil.EqualDate(startDate, resumeDate.AddDate(0, 0, 1)) {
			return s.cancelPause(ctx, plan)
		}

		return entity.ResumeResult{}, apperror.WithMessage(
			errPauseNotStarted,
			fmt.Sprintf("this pause starts on %s and cannot be resumed before that date",
				timeutil.FormatDate(startDate)),
		)
	}

	if timeutil.EqualDate(resumeDate, startDate) {
		return s.cancelPause(ctx, plan)
	}

	// The resume day is a reading day, so the pause ends the day before it. The
	// truncated end_date never includes the resume day, which keeps that day out
	// of the derived "paused" range and shifts the target only by the days the
	// reader actually lost.
	actualEnd := resumeDate.AddDate(0, 0, -1)
	if timeutil.BeforeDate(timeutil.DateOnly(runningPause.EndDate), actualEnd) {
		actualEnd = timeutil.DateOnly(runningPause.EndDate)
	}

	// Belt and braces: the range check above already guarantees actualEnd is on or
	// after startDate, but the write must never be able to break the check
	// constraint even if the guard is refactored away.
	if timeutil.BeforeDate(actualEnd, startDate) {
		actualEnd = startDate
	}

	shiftDays := 0
	if !timeutil.BeforeDate(actualEnd, startDate) {
		shiftDays = timeutil.DaysInclusive(startDate, actualEnd)
	}

	anchor, err := s.resolveRebuildAnchor(ctx, plan, today)
	if err != nil {
		return entity.ResumeResult{}, err
	}

	oldTarget := timeutil.DateOnly(plan.TargetDate)
	newTarget := clampTargetDate(anchor.ResumePos, anchor.StartDate, oldTarget.AddDate(0, 0, shiftDays))

	ktx, txn, err := s.beginLockedTx(ctx, plan.ID)
	if err != nil {
		return entity.ResumeResult{}, err
	}

	defer func() {
		_ = txn.Rollback(ctx)
	}()

	// Truncate the earliest running row: it spans the days actually lost and keeps
	// the whole break's history. Its end_date is clamped to the day before the
	// resume day, so the resume day falls back outside the derived "paused" range.
	if err := ktx.UpdatePause(ctx, runningPause.ID, actualEnd, shiftDays); err != nil {
		return entity.ResumeResult{}, err
	}

	// Any other zero-shift row is a tail segment an extension chained on. The
	// truncated row above now carries shift_days > 0, so this sweep removes only
	// the leftover segments — otherwise their covered days keep rendering "paused"
	// after the resume. For a single-segment pause this deletes nothing.
	if err := ktx.DeleteRunningPauses(ctx, plan.ID); err != nil {
		return entity.ResumeResult{}, err
	}

	if err := ktx.SetPausedUntil(ctx, plan.ID, nil); err != nil {
		return entity.ResumeResult{}, err
	}

	created, err := rebuildSchedule(ctx, ktx, plan, anchor, newTarget, true)
	if err != nil {
		return entity.ResumeResult{}, err
	}

	if err := ktx.IncrementAdjustmentCount(ctx, plan.ID); err != nil {
		return entity.ResumeResult{}, err
	}

	if err := txn.Commit(ctx); err != nil {
		return entity.ResumeResult{}, err
	}

	refreshed, ok, err := s.plans.FindByID(ctx, plan.ID)
	if err != nil {
		return entity.ResumeResult{}, err
	}

	if !ok {
		return entity.ResumeResult{}, errPlanNotFound
	}

	return entity.ResumeResult{
		Plan: refreshed,
		Shift: entity.ResumeShift{
			OldTargetDate: oldTarget,
			NewTargetDate: newTarget,
			ShiftDays:     shiftDays,
			ResumedFrom:   anchor.ResumePos,
		},
		Schedules: enrichSchedules(created),
	}, nil
}

// cancelPause drops a pause that never took effect because the reader resumed on
// the day it started. No day was skipped, so the rows are deleted rather than kept
// as a zero-length pause: the pause quota (which counts rows), the total-shift
// quota, the frozen streak, and the target date all stay untouched. Every
// unclosed segment is removed, because extending a running pause chains several
// zero-shift rows that all belong to the same never-taken break. The plan is
// simply unpaused and the schedule is left exactly as it is, because no scheduled
// day inside the pause was ever out of reach.
func (s *Service) cancelPause(ctx context.Context, plan entity.KhatamPlan) (entity.ResumeResult, error) {
	ktx, txn, err := s.beginLockedTx(ctx, plan.ID)
	if err != nil {
		return entity.ResumeResult{}, err
	}

	defer func() {
		_ = txn.Rollback(ctx)
	}()

	if err := ktx.DeleteRunningPauses(ctx, plan.ID); err != nil {
		return entity.ResumeResult{}, err
	}

	if err := ktx.SetPausedUntil(ctx, plan.ID, nil); err != nil {
		return entity.ResumeResult{}, err
	}

	if err := txn.Commit(ctx); err != nil {
		return entity.ResumeResult{}, err
	}

	refreshed, ok, err := s.plans.FindByID(ctx, plan.ID)
	if err != nil {
		return entity.ResumeResult{}, err
	}

	if !ok {
		return entity.ResumeResult{}, errPlanNotFound
	}

	schedules, err := s.schedules.FindByPlanID(ctx, plan.ID)
	if err != nil {
		return entity.ResumeResult{}, err
	}

	// The schedule is not rebuilt, but the response still reports where reading
	// stands, so the client sees the same shape as a normal resume.
	anchor, err := s.resolveRebuildAnchor(ctx, plan, timeutil.Today(ctx))
	if err != nil {
		return entity.ResumeResult{}, err
	}

	target := timeutil.DateOnly(refreshed.TargetDate)

	return entity.ResumeResult{
		Plan: refreshed,
		Shift: entity.ResumeShift{
			OldTargetDate: target,
			NewTargetDate: target,
			ShiftDays:     0,
			ResumedFrom:   anchor.ResumePos,
		},
		Schedules: enrichSchedules(schedules),
	}, nil
}

// pauseSnapshot builds the pause response, including the target-date projection so
// the user is told about the shift before it happens (BR-PAUSE-12). The projection
// sums every pause: recorded shift for finished ones, full range for the running one.
func (s *Service) pauseSnapshot(ctx context.Context, plan entity.KhatamPlan) (entity.PauseResult, error) {
	pauses, err := s.plans.FindPausesByPlanID(ctx, plan.ID)
	if err != nil {
		return entity.PauseResult{}, err
	}

	plan.Pauses = pauses
	plan.TargetDate = timeutil.DateOnly(plan.TargetDate)

	projected := 0
	for _, pause := range pauses {
		if pause.ShiftDays > 0 {
			projected += pause.ShiftDays
			continue
		}

		projected += timeutil.DaysInclusive(pause.StartDate, pause.EndDate)
	}

	return entity.PauseResult{
		Plan: plan,
		Projection: entity.PauseProjection{
			ProjectedTargetDate: plan.TargetDate.AddDate(0, 0, projected),
			ShiftDays:           projected,
		},
	}, nil
}

// resumeSnapshot rebuilds the resume response from stored state, so a repeated
// request returns the same body as the first one. After a resume the running pause
// carries its recorded shift, which is enough to reconstruct the target movement.
func (s *Service) resumeSnapshot(ctx context.Context, plan entity.KhatamPlan) (entity.ResumeResult, error) {
	schedules, err := s.schedules.FindByPlanID(ctx, plan.ID)
	if err != nil {
		return entity.ResumeResult{}, err
	}

	pauses, err := s.plans.FindPausesByPlanID(ctx, plan.ID)
	if err != nil {
		return entity.ResumeResult{}, err
	}

	totalShift := 0
	for _, pause := range pauses {
		totalShift += pause.ShiftDays
	}

	plan.Pauses = pauses
	plan.TargetDate = timeutil.DateOnly(plan.TargetDate)

	oldTarget := plan.TargetDate.AddDate(0, 0, -totalShift)

	return entity.ResumeResult{
		Plan: plan,
		Shift: entity.ResumeShift{
			OldTargetDate: oldTarget,
			NewTargetDate: plan.TargetDate,
			ShiftDays:     totalShift,
		},
		Schedules: enrichSchedules(schedules),
	}, nil
}

func (s *Service) pauseStartDate(ctx context.Context, plan entity.KhatamPlan, today time.Time) (time.Time, error) {
	todaySchedule, hasToday, err := s.schedules.FindTodayByPlanID(ctx, plan.ID, today)
	if err != nil {
		return time.Time{}, err
	}

	if hasToday && todaySchedule.Status != nil && *todaySchedule.Status == entity.ScheduleStatusCompleted {
		return today.AddDate(0, 0, 1), nil
	}

	return today, nil
}

// normalizePauseReason validates the optional reason. The reason is a courtesy,
// not a gate: an empty reason is fine, but a supplied one must be one of the known
// codes, and the free-text note must stay short. The note is user-written personal
// content and is never logged.
func normalizePauseReason(code *entity.PauseReason, note *string) (*entity.PauseReason, *string, error) {
	if code == nil && note == nil {
		return nil, nil, nil
	}

	if code == nil {
		return nil, nil, apperror.New("PAUSE_REASON_INVALID", "reasonCode is required when reasonNote is filled", 400)
	}

	if !entity.IsValidPauseReason(*code) {
		return nil, nil, apperror.New(
			"PAUSE_REASON_INVALID",
			"reasonCode must be one of: sick, travel, work, menstruation, family, rest, other",
			400,
		)
	}

	if note == nil {
		return code, nil, nil
	}

	trimmed := strings.TrimSpace(*note)
	if trimmed == "" {
		return code, nil, nil
	}

	if len([]rune(trimmed)) > entity.MaxPauseReasonNoteLength {
		return nil, nil, apperror.New(
			"PAUSE_REASON_NOTE_TOO_LONG",
			fmt.Sprintf("reasonNote may contain at most %d characters", entity.MaxPauseReasonNoteLength),
			400,
		)
	}

	return code, &trimmed, nil
}

func (s *Service) pauseLimits(ctx context.Context, userID string) (entitlement.Limits, error) {
	return s.tiers.Limits(ctx, userID)
}

func (s *Service) ownedActivePlan(ctx context.Context, planID, userID string) (entity.KhatamPlan, error) {
	plan, err := s.ownedPlan(ctx, planID, userID)
	if err != nil {
		return entity.KhatamPlan{}, err
	}

	if plan.Status != entity.PlanStatusActive {
		return entity.KhatamPlan{}, errPlanNotActive
	}

	return plan, nil
}

func (s *Service) invalidateAnalytics(ctx context.Context, userID string) {
	if s.analyticsCache == nil {
		return
	}

	_ = s.analyticsCache.InvalidateAnalytics(ctx, userID)
}

// clampTargetDate pulls the target date back until the remaining verses still fit
// the remaining days. Without it, resuming near the end of a plan asks the
// generator for an impossible range and the plan would be stuck paused.
func clampTargetDate(resumePos entity.ReadingPosition, startDate, targetDate time.Time) time.Time {
	targetDate = timeutil.DateOnly(targetDate)

	for !timeutil.BeforeDate(targetDate, startDate) {
		if _, err := GenerateSchedules(resumePos, startDate, targetDate); err == nil {
			return targetDate
		}

		targetDate = targetDate.AddDate(0, 0, -1)
	}

	return timeutil.DateOnly(startDate)
}

const idempotencyTTL = 24 * time.Hour

// explicitPauseKey namespaces a client-supplied requestId per endpoint and user.
func explicitPauseKey(userID, requestID string) string {
	return "idempotency:khatam:pause:" + userID + ":" + requestID
}

func explicitResumeKey(userID, requestID string) string {
	return "idempotency:khatam:resume:" + userID + ":" + requestID
}

// derivedPauseKey builds a deterministic key from the intent of a pause: which
// plan, until when, and why. Plan state is deliberately left out, so a retry that
// arrives after the first attempt succeeded still maps to the same action.
func derivedPauseKey(userID, planID string, endDate time.Time, reasonCode *entity.PauseReason, reasonNote *string) string {
	code := ""
	if reasonCode != nil {
		code = string(*reasonCode)
	}

	note := ""
	if reasonNote != nil {
		note = *reasonNote
	}

	payload := strings.Join([]string{
		planID,
		timeutil.FormatDate(endDate),
		code,
		note,
	}, "|")

	digest := uuid.NewSHA1(uuid.NameSpaceOID, []byte(payload)).String()

	return "idempotency:khatam:pause:" + userID + ":" + digest
}

// holdsPauseUntil reports whether the plan currently carries exactly the pause a
// cached derived key stands for.
func holdsPauseUntil(plan entity.KhatamPlan, endDate time.Time) bool {
	return plan.IsPaused && plan.PausedUntil != nil && timeutil.EqualDate(*plan.PausedUntil, endDate)
}

// derivedResumeKey binds a resume to the pause it closes, so a retry maps to the
// same action while a later pause gets its own key.
func derivedResumeKey(userID, planID, pauseID string) string {
	digest := uuid.NewSHA1(uuid.NameSpaceOID, []byte(planID+"|"+pauseID)).String()

	return "idempotency:khatam:resume:" + userID + ":" + digest
}

// lastResumeKey marks that a plan was just resumed, without naming the pause. It
// exists for the cancel case, where the pause row is deleted and a retry can no
// longer derive the key from it.
func lastResumeKey(userID, planID string) string {
	return "idempotency:khatam:resume:" + userID + ":plan:" + planID
}

// analyticsPauseRanges converts the plan's pause windows into the analytics view,
// so the global streak treats paused days as frozen. It is read before the write
// transaction: a failed lookup must not leave a half-applied completion behind.
func (s *Service) analyticsPauseRanges(ctx context.Context, planID string) (analyticsentity.PauseRanges, error) {
	ranges, err := s.schedules.FindPauseRangesByPlanID(ctx, planID)
	if err != nil {
		return nil, err
	}

	if len(ranges) == 0 {
		return nil, nil
	}

	converted := make(analyticsentity.PauseRanges, 0, len(ranges))
	for _, window := range ranges {
		converted = append(converted, analyticsentity.PauseRange{
			StartDate: timeutil.DateOnly(window.StartDate),
			EndDate:   timeutil.DateOnly(window.EndDate),
		})
	}

	return converted, nil
}
