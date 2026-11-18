package usecase

import (
	"context"
	"fmt"
	"strings"
	"time"

	analyticsentity "qurafy-services/internal/analytics/entity"
	analyticsusecase "qurafy-services/internal/analytics/usecase"
	"qurafy-services/internal/khatam/entity"
	"qurafy-services/internal/khatam/repository"
	"qurafy-services/pkg/apperror"
	"qurafy-services/pkg/pagination"
	quranpkg "qurafy-services/pkg/quran"
	"qurafy-services/pkg/readingsource"
	"qurafy-services/pkg/timeutil"

	"github.com/google/uuid"
)

func (s *Service) Schedules(ctx context.Context, planID, userID string, params pagination.Params, status string, from string) ([]entity.PlanSchedule, pagination.Meta, error) {
	switch status {
	case "", "all":
		status = "all"
	case "upcoming", "completed":
	default:
		return nil, pagination.Meta{}, apperror.WithMessage(apperror.ErrInvalidRequest, "status must be one of: all, upcoming, completed")
	}

	today := timeutil.Today(ctx)

	plan, err := s.ownedPlan(ctx, planID, userID)
	if err != nil {
		return nil, pagination.Meta{}, err
	}

	if _, _, resumeErr := s.ResumeIfExpired(ctx, plan); resumeErr != nil {
		return nil, pagination.Meta{}, resumeErr
	}

	err = s.schedules.MarkPastMissed(ctx, planID, today)
	if err != nil {
		return nil, pagination.Meta{}, err
	}

	// from=today trims the history and returns the remaining journey, which is
	// what the plan screen needs. Anything else (including empty) leaves the
	// full plan visible so existing clients keep their behaviour.
	var fromDate *time.Time
	switch from {
	case "":
	case "today":
		fromDate = &today
	default:
		return nil, pagination.Meta{}, apperror.WithMessage(apperror.ErrInvalidRequest, "from must be: today")
	}

	schedules, total, err := s.schedules.FindByPlanIDPaginated(ctx, planID, params.Limit, params.Offset(), status, fromDate)
	if err != nil {
		return nil, pagination.Meta{}, err
	}

	if len(schedules) > 0 {
		scheduleIDs := make([]string, len(schedules))
		for i, sch := range schedules {
			scheduleIDs[i] = sch.ID
		}
		reflections, _ := s.schedules.FindReflectionsByScheduleIDs(ctx, scheduleIDs)
		refMap := make(map[string]entity.ScheduleReflection, len(reflections))
		for _, ref := range reflections {
			refMap[ref.ScheduleID] = ref
		}
		for i := range schedules {
			if ref, found := refMap[schedules[i].ID]; found {
				refCopy := ref
				schedules[i].Reflection = &refCopy
			}
		}
	}

	for i := range schedules {
		if schedules[i].VerseCount == 0 && schedules[i].StartPosition.Surah > 0 && schedules[i].EndPosition.Surah > 0 {
			schedules[i].VerseCount = quranpkg.VersesBetween(schedules[i].StartPosition.Surah, schedules[i].StartPosition.Verse, schedules[i].EndPosition.Surah, schedules[i].EndPosition.Verse)
			schedules[i].EstimatedReading = quranpkg.EstimatedReading(schedules[i].VerseCount)
		}
	}

	meta := pagination.NewMeta(params, total)
	return schedules, meta, nil
}

func (s *Service) TodaySchedule(ctx context.Context, userID string) (entity.PlanSchedule, error) {
	plan, ok, err := s.plans.FindActiveByUserID(ctx, userID)
	if err != nil {
		return entity.PlanSchedule{}, err
	}

	if !ok {
		return entity.PlanSchedule{}, apperror.New("KHATAM_NO_ACTIVE_PLAN", "no active khatam plan found", 404)
	}

	plan, _, err = s.ResumeIfExpired(ctx, plan)
	if err != nil {
		return entity.PlanSchedule{}, err
	}

	today := timeutil.Today(ctx)
	err = s.schedules.MarkPastMissed(ctx, plan.ID, today)
	if err != nil {
		return entity.PlanSchedule{}, err
	}

	schedule, ok, err := s.schedules.FindTodayByPlanID(ctx, plan.ID, today)
	if err != nil {
		return entity.PlanSchedule{}, err
	}

	if !ok {
		return entity.PlanSchedule{}, apperror.New("KHATAM_NO_SCHEDULE_TODAY", "no schedule found for today", 404)
	}

	schedule.IsPaused = plan.IsPaused
	schedule.PausedUntil = plan.PausedUntil

	if schedule.VerseCount == 0 && schedule.StartPosition.Surah > 0 && schedule.EndPosition.Surah > 0 {
		schedule.VerseCount = quranpkg.VersesBetween(schedule.StartPosition.Surah, schedule.StartPosition.Verse, schedule.EndPosition.Surah, schedule.EndPosition.Verse)
		schedule.EstimatedReading = quranpkg.EstimatedReading(schedule.VerseCount)
	}

	if s.sessions != nil {
		sessions, _ := s.sessions.FindByScheduleID(ctx, schedule.ID)
		schedule.SessionSummary = ComputeSessionSummary(sessions)
	}

	if ref, found, _ := s.schedules.FindReflectionByScheduleID(ctx, schedule.ID); found {
		schedule.Reflection = &ref
	}

	return schedule, nil
}

type CompleteScheduleInput struct {
	ScheduleID      string
	UserID          string
	EndPosition     entity.ReadingPosition
	EndedAt         time.Time
	DurationSeconds int
	// ReadingSource wajib: "app" atau "physical" (BR-CORE-10).
	ReadingSource string
	RequestID     *string
	Reflection    *entity.CreateReflectionInput
}

func (s *Service) CompleteSchedule(ctx context.Context, input CompleteScheduleInput) (entity.CompleteScheduleResult, error) {
	// The schedule is loaded through the owner-scoped lookup, so a schedule id
	// that belongs to another reader reads as not found before any write
	// (SEC-AC-1). plan is therefore guaranteed to belong to input.UserID.
	schedule, err := s.ownedSchedule(ctx, input.ScheduleID, input.UserID)
	if err != nil {
		return entity.CompleteScheduleResult{}, err
	}

	var plan entity.KhatamPlan
	planFound := false
	if s.plans != nil {
		if p, pFound, pErr := s.plans.FindByID(ctx, schedule.PlanID); pErr == nil && pFound {
			plan = p
			planFound = true
		}
	}

	if input.RequestID != nil && *input.RequestID != "" && s.cache != nil {
		idempotencyKey := "idempotency:" + *input.RequestID
		if exists, err := s.cache.Exists(ctx, idempotencyKey); err == nil && exists {
			progress, pErr := s.getProgressSnapshot(ctx, schedule.PlanID)
			if pErr != nil {
				return entity.CompleteScheduleResult{}, pErr
			}

			isPlanCompleted := false
			if planFound {
				isPlanCompleted = plan.Status == entity.PlanStatusCompleted
			}

			var existingRef *entity.ScheduleReflection
			if ref, found, rErr := s.schedules.FindReflectionByScheduleID(ctx, schedule.ID); rErr == nil && found {
				existingRef = &ref
			}

			return entity.CompleteScheduleResult{
				ScheduleID:      input.ScheduleID,
				Status:          string(entity.ScheduleStatusCompleted),
				IsPlanCompleted: isPlanCompleted,
				Progress:        progress,
				Reflection:      existingRef,
				Milestone:       s.milestoneProgress(ctx, input.UserID),
			}, nil
		}
	}

	reqID := resolveRequestID(input.RequestID)

	source, ok := readingsource.ParseClient(input.ReadingSource)
	if !ok {
		return entity.CompleteScheduleResult{}, apperror.WithMessage(
			apperror.ErrInvalidRequest,
			`readingSource is required and must be "app" or "physical"`,
		)
	}

	if input.EndPosition.Surah <= 0 || input.EndPosition.Verse <= 0 {
		return entity.CompleteScheduleResult{}, apperror.WithMessage(apperror.ErrInvalidRequest, "endPosition.surah and endPosition.verse are required")
	}

	inBoundary, err := withinBoundary(input.EndPosition, schedule.StartPosition, schedule.EndPosition)
	if err != nil {
		return entity.CompleteScheduleResult{}, apperror.WithMessage(apperror.ErrInvalidRequest, "unable to validate reading position against schedule boundary")
	}

	if !inBoundary {
		return entity.CompleteScheduleResult{}, apperror.WithMessage(apperror.ErrInvalidRequest, "reading position is outside schedule boundary")
	}

	if input.Reflection != nil {
		if strings.TrimSpace(input.Reflection.EncryptedContent) == "" {
			return entity.CompleteScheduleResult{}, apperror.WithMessage(apperror.ErrInvalidRequest, "encryptedContent is required for reflection")
		}
		if strings.TrimSpace(input.Reflection.FeelingEmoji) == "" || strings.TrimSpace(input.Reflection.FeelingLabel) == "" {
			return entity.CompleteScheduleResult{}, apperror.WithMessage(apperror.ErrInvalidRequest, "feelingEmoji and feelingLabel are required for reflection")
		}
	}

	if input.DurationSeconds < 0 {
		return entity.CompleteScheduleResult{}, apperror.WithMessage(apperror.ErrInvalidRequest, "durationSeconds cannot be negative")
	}

	// Same one-minute floor as CreateSession: completing a schedule also closes a
	// reading session, so a sub-minute value would record the same useless row —
	// a day that reads "0 menit" while still counting as activity.
	const minClosingSessionDurationSeconds = 60
	if input.DurationSeconds < minClosingSessionDurationSeconds {
		return entity.CompleteScheduleResult{}, apperror.WithMessage(
			apperror.ErrInvalidRequest,
			"durationSeconds must be at least 60 seconds to end a session",
		)
	}

	// Same ceiling as CreateSession: a closing session that claims to run for
	// more than a day carries the wrong unit or clock, and would both record a
	// bogus reading_sessions row and inflate the daily analytics rollup.
	const maxClosingSessionDurationSeconds = 24 * 60 * 60
	if input.DurationSeconds > maxClosingSessionDurationSeconds {
		return entity.CompleteScheduleResult{}, apperror.WithMessage(apperror.ErrInvalidRequest, "durationSeconds exceeds the maximum of 24 hours")
	}

	endPos := EnrichPosition(input.EndPosition)

	closingStartPos := schedule.StartPosition
	if s.sessions != nil {
		// The closing session continues from the farthest recorded end. If this
		// read fails we must not silently fall back to the schedule start: that
		// would record a session spanning already-read verses. Fail the whole
		// completion instead, so the reader can retry with no partial write.
		sessions, sErr := s.sessions.FindByScheduleID(ctx, input.ScheduleID)
		if sErr != nil {
			return entity.CompleteScheduleResult{}, fmt.Errorf("find sessions for schedule %s: %w", input.ScheduleID, sErr)
		}
		var maxEndPos *entity.ReadingPosition
		for _, sess := range sessions {
			if sess.EndPosition != nil {
				if maxEndPos == nil {
					maxEndPos = sess.EndPosition
				} else {
					cmp, cErr := ComparePositions(*sess.EndPosition, *maxEndPos)
					if cErr == nil && cmp > 0 {
						maxEndPos = sess.EndPosition
					}
				}
			}
		}

		if maxEndPos != nil {
			closingStartPos = nextPosition(*maxEndPos)
		}
	}

	// nextPosition already carries metadata, but the schedule-start fallback is
	// whatever the row holds. Enrich unconditionally so the closing session is
	// never written with empty surahNameId/surahNameArabic, no matter which
	// branch produced the start.
	closingStartPos = EnrichPosition(closingStartPos)

	var pauseRanges analyticsentity.PauseRanges
	if planFound {
		pauseRanges, err = s.analyticsPauseRanges(ctx, plan.ID)
		if err != nil {
			return entity.CompleteScheduleResult{}, err
		}
	}

	if s.tx == nil {
		return entity.CompleteScheduleResult{}, apperror.WithMessage(apperror.ErrInternal, "transaction runner is not configured")
	}

	txn, err := s.tx.BeginTx(ctx)
	if err != nil {
		return entity.CompleteScheduleResult{}, fmt.Errorf("begin tx: %w", err)
	}
	defer txn.Rollback(ctx)

	var ktx repository.KhatamTx
	if s.newTx != nil {
		ktx = s.newTx(txn)
	} else {
		ktx = repository.NewKhatamTx(txn.PgxTx())
	}

	var milestoneOverlay *entity.MilestoneOverlay
	if s.milestones != nil && planFound && plan.UserID != "" {
		if mErr := s.milestones.Prepare(ctx, txn, plan.UserID); mErr != nil {
			return entity.CompleteScheduleResult{}, fmt.Errorf("prepare milestone: %w", mErr)
		}
	}

	closingSessionCreated := false
	cmp, cErr := ComparePositions(closingStartPos, endPos)
	if cErr == nil && cmp <= 0 {
		startedAt := input.EndedAt.Add(-time.Duration(input.DurationSeconds) * time.Second)
		_, err = ktx.CreateSession(ctx, entity.ReadingSession{
			ID:              uuid.NewString(),
			ScheduleID:      input.ScheduleID,
			StartPosition:   closingStartPos,
			EndPosition:     &endPos,
			StartedAt:       startedAt,
			EndedAt:         &input.EndedAt,
			DurationSeconds: &input.DurationSeconds,
			ReadingSource:   source,
			RequestID:       &reqID,
		})
		if err != nil {
			return entity.CompleteScheduleResult{}, err
		}
		closingSessionCreated = true

		if planFound && plan.UserID != "" {
			startIdx, sErr := quranpkg.GlobalVerseIndex(closingStartPos.Surah, closingStartPos.Verse)
			endIdx, eErr := quranpkg.GlobalVerseIndex(endPos.Surah, endPos.Verse)
			pagesRead := 0
			versesRead := 0
			if sErr == nil && eErr == nil && endIdx >= startIdx {
				versesRead = endIdx - startIdx + 1
				pagesRead = quranpkg.PageForGlobalIndex(endIdx) - quranpkg.PageForGlobalIndex(startIdx) + 1
				if pagesRead < 1 {
					pagesRead = 1
				}
			}
			windowKey := timeutil.PrayerWindowKey(startedAt, timeutil.LocationFromContext(ctx))
			activityDate := schedule.ScheduledDate
			if !startedAt.IsZero() {
				activityDate = timeutil.DateOnly(startedAt, ctx)
			}
			// Best-effort: the rollup feeds analytics, not the completion itself,
			// so a failure must not roll the transaction back. It is logged, not
			// returned, because a lost streak is invisible otherwise.
			if rollErr := ktx.RecordSessionRollup(ctx, plan.UserID, activityDate, input.DurationSeconds, pagesRead, versesRead, windowKey, pauseRanges); rollErr != nil {
				s.logger.ErrorContext(ctx, "record session rollup failed",
					"user_id", plan.UserID,
					"schedule_id", input.ScheduleID,
					"error", rollErr,
				)
			}
		}
	}

	var savedReflection *entity.ScheduleReflection
	if input.Reflection != nil && planFound && plan.UserID != "" {
		createdRef, refErr := ktx.CreateReflection(ctx, entity.ScheduleReflection{
			ID:               uuid.NewString(),
			ScheduleID:       input.ScheduleID,
			PlanID:           schedule.PlanID,
			UserID:           plan.UserID,
			FeelingEmoji:     input.Reflection.FeelingEmoji,
			FeelingLabel:     input.Reflection.FeelingLabel,
			EncryptedContent: input.Reflection.EncryptedContent,
			EncryptionIv:     input.Reflection.EncryptionIv,
		})
		if refErr != nil {
			return entity.CompleteScheduleResult{}, refErr
		}
		savedReflection = &createdRef
	}

	if err := ktx.UpdateScheduleStatus(ctx, input.ScheduleID, entity.ScheduleStatusCompleted); err != nil {
		return entity.CompleteScheduleResult{}, err
	}

	if planFound && plan.UserID != "" {
		activityDate := schedule.ScheduledDate
		if !input.EndedAt.IsZero() {
			activityDate = timeutil.DateOnly(input.EndedAt, ctx)
		}
		// Best-effort, same as the rollup above: the target met flag is analytics,
		// not part of the completion, so it is logged rather than returned.
		if targetErr := ktx.RecordTargetMet(ctx, plan.UserID, activityDate); targetErr != nil {
			s.logger.ErrorContext(ctx, "record target met failed",
				"user_id", plan.UserID,
				"schedule_id", input.ScheduleID,
				"error", targetErr,
			)
		}
	}

	isPlanCompleted := isFinalKhatamVerse(endPos)
	if isPlanCompleted {
		if err := ktx.UpdatePlanStatus(ctx, schedule.PlanID, entity.PlanStatusCompleted); err != nil {
			return entity.CompleteScheduleResult{}, err
		}

		if planFound && plan.UserID != "" {
			totalDays, _, statsErr := s.schedules.GetProgressStats(ctx, schedule.PlanID)
			if statsErr != nil {
				return entity.CompleteScheduleResult{}, statsErr
			}

			totalDuration := 0
			if s.sessions != nil {
				allSessions, sessionsErr := s.sessions.FindByPlanID(ctx, schedule.PlanID)
				if sessionsErr != nil {
					return entity.CompleteScheduleResult{}, sessionsErr
				}

				for _, sess := range allSessions {
					if sess.DurationSeconds != nil {
						totalDuration += *sess.DurationSeconds
					}
				}
			}
			if closingSessionCreated {
				totalDuration += input.DurationSeconds
			}
			if err := ktx.CompletePlanWithStats(ctx, schedule.PlanID, plan.UserID, input.EndedAt, totalDuration, totalDays); err != nil {
				return entity.CompleteScheduleResult{}, err
			}
		}
	}

	if s.milestones != nil && planFound && plan.UserID != "" {
		startedAt := input.EndedAt.Add(-time.Duration(input.DurationSeconds) * time.Second)
		overlay, mErr := s.milestones.EvaluateCompletion(ctx, txn, entity.MilestoneCompletionEvent{
			UserID:          plan.UserID,
			StartedAt:       startedAt,
			CompletedAt:     input.EndedAt,
			IsPlanCompleted: isPlanCompleted,
		})
		if mErr != nil {
			return entity.CompleteScheduleResult{}, fmt.Errorf("evaluate milestone: %w", mErr)
		}

		milestoneOverlay = &overlay
	}

	if err := txn.Commit(ctx); err != nil {
		return entity.CompleteScheduleResult{}, fmt.Errorf("commit tx: %w", err)
	}

	if input.RequestID != nil && *input.RequestID != "" && s.cache != nil {
		_ = s.cache.Set(ctx, "idempotency:"+*input.RequestID, "1", 24*time.Hour)
	}

	if s.cache != nil && planFound && plan.UserID != "" {
		_ = s.cache.DelPattern(ctx, analyticsusecase.GlobalCachePattern(plan.UserID))
	}

	// The celebration is recorded after the commit, never inside it: a push can
	// never be sent from within the khatam transaction, and a list row that could
	// not be written must not undo a finished khatam.
	if isPlanCompleted && planFound && plan.UserID != "" {
		s.recordKhatamCompleted(ctx, plan.UserID, schedule.PlanID, plan.StartPosition)
	}

	progress, err := s.getProgressSnapshot(ctx, schedule.PlanID)
	if err != nil {
		return entity.CompleteScheduleResult{}, err
	}

	return entity.CompleteScheduleResult{
		ScheduleID:      input.ScheduleID,
		Status:          string(entity.ScheduleStatusCompleted),
		IsPlanCompleted: isPlanCompleted,
		Progress:        progress,
		Reflection:      savedReflection,
		Milestone:       milestoneOverlay,
	}, nil
}

func (s *Service) getProgressSnapshot(ctx context.Context, planID string) (entity.OverviewProgress, error) {
	if s.schedules == nil {
		return entity.OverviewProgress{}, nil
	}

	totalDays, completedDays, err := s.schedules.GetProgressStats(ctx, planID)
	if err != nil {
		return entity.OverviewProgress{}, err
	}

	consistencyRows, err := s.schedules.FindConsistencyByPlanID(ctx, planID)
	if err != nil {
		return entity.OverviewProgress{}, err
	}

	var lastRegeneratedAt *time.Time
	var startDate time.Time
	if s.plans != nil {
		if plan, found, pErr := s.plans.FindByID(ctx, planID); pErr == nil && found {
			lastRegeneratedAt = plan.LastRegeneratedAt
			startDate = plan.StartDate
		}
	}

	today := timeutil.Today(ctx)
	progress := computeProgressFromStats(totalDays, completedDays, consistencyRows, today, lastRegeneratedAt, startDate)

	return entity.OverviewProgress{
		DayNumber:         progress.dayNumber,
		TotalDays:         totalDays,
		PercentCompleted:  progress.percentCompleted,
		DaysRemaining:     progress.daysRemaining,
		Streak:            progress.streak,
		ExactDaysDone:     progress.exactDaysDone,
		HasMissedSchedule: progress.hasMissedSchedule,
		MissedDaysCount:   progress.missedDaysCount,
	}, nil
}
