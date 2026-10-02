package usecase

import (
	"context"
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
	errPlanNotFound  = apperror.New("KHATAM_PLAN_NOT_FOUND", "khatam plan is not found", 404)
	errPlanNotActive = apperror.New("KHATAM_PLAN_NOT_ACTIVE", "khatam plan is not active", 409)
	errPlanNotPaused = apperror.New("PLAN_NOT_PAUSED", "khatam plan is not paused", 409)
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
		// continues from the previous end so coverage stays contiguous.
		startDate = timeutil.DateOnly(latest.EndDate).AddDate(0, 0, 1)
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
		return entity.PauseResult{}, apperror.WithMessage(apperror.ErrInvalidRequest, "endDate must be on or after the pause start date")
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
	}

	s.invalidateAnalytics(ctx, userID)

	return result, nil
}

// ResumeIfExpired runs the pending resume for a plan whose pause end date has
// passed, the same lazy way missed days are marked on read paths. It returns the
// refreshed plan so callers do not keep serving the paused snapshot.
func (s *Service) ResumeIfExpired(ctx context.Context, plan entity.KhatamPlan) (entity.KhatamPlan, bool, error) {
	if !plan.IsPaused || plan.PausedUntil == nil {
		return plan, false, nil
	}

	today := timeutil.Today(ctx)
	if timeutil.BeforeDate(today, *plan.PausedUntil) {
		return plan, false, nil
	}

	if _, err := s.resumePlan(ctx, plan, today); err != nil {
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
func (s *Service) resumePlan(ctx context.Context, plan entity.KhatamPlan, today time.Time) (entity.ResumeResult, error) {
	latest, found, err := s.plans.FindLatestPauseByPlanID(ctx, plan.ID)
	if err != nil {
		return entity.ResumeResult{}, err
	}

	if !found {
		return entity.ResumeResult{}, errPlanNotPaused
	}

	resumeDate := timeutil.DateOnly(today)
	actualEnd := resumeDate
	if timeutil.BeforeDate(timeutil.DateOnly(latest.EndDate), resumeDate) {
		actualEnd = timeutil.DateOnly(latest.EndDate)
	}

	shiftDays := 0
	if !timeutil.BeforeDate(actualEnd, latest.StartDate) {
		shiftDays = timeutil.DaysInclusive(latest.StartDate, actualEnd)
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

	if err := ktx.UpdatePause(ctx, latest.ID, actualEnd, shiftDays); err != nil {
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
	if s.tiers == nil {
		return entitlement.LimitsFor(entitlement.TierFree), nil
	}

	tier, err := s.tiers.Tier(ctx, userID)
	if err != nil {
		return entitlement.Limits{}, err
	}

	return entitlement.LimitsFor(tier), nil
}

func (s *Service) ownedActivePlan(ctx context.Context, planID, userID string) (entity.KhatamPlan, error) {
	plan, ok, err := s.plans.FindByID(ctx, planID)
	if err != nil {
		return entity.KhatamPlan{}, err
	}

	if !ok || plan.UserID != userID {
		return entity.KhatamPlan{}, errPlanNotFound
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
