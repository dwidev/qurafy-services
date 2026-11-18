package usecase

import (
	"context"
	"fmt"
	"time"

	"qurafy-services/internal/khatam/entity"
	"qurafy-services/internal/khatam/repository"
	"qurafy-services/pkg/apperror"
	quranpkg "qurafy-services/pkg/quran"
	"qurafy-services/pkg/readingsource"
	"qurafy-services/pkg/timeutil"

	analyticsentity "qurafy-services/internal/analytics/entity"
	analyticsusecase "qurafy-services/internal/analytics/usecase"

	"github.com/google/uuid"
)

const MaxSessionsPerSchedule = 30

type CreateSessionInput struct {
	ScheduleID      string
	UserID          string
	StartPosition   entity.ReadingPosition
	EndPosition     *entity.ReadingPosition
	StartedAt       time.Time
	EndedAt         *time.Time
	DurationSeconds *int
	// ReadingSource wajib: "app" atau "physical" (BR-CORE-10).
	ReadingSource string
	RequestID     *string
}

func (s *Service) CreateSession(ctx context.Context, input CreateSessionInput) (entity.CreateSessionResult, error) {
	if input.ScheduleID == "" {
		return entity.CreateSessionResult{}, apperror.ErrInvalidRequest
	}

	source, ok := readingsource.ParseClient(input.ReadingSource)
	if !ok {
		return entity.CreateSessionResult{}, apperror.WithMessage(
			apperror.ErrInvalidRequest,
			`readingSource is required and must be "app" or "physical"`,
		)
	}

	// Owner-scoped: a schedule id that belongs to another reader reads as not
	// found, so no session (nor its analytics rollup, which is written under the
	// plan owner's id) can be created against their plan (SEC-AC-1).
	schedule, err := s.ownedSchedule(ctx, input.ScheduleID, input.UserID)
	if err != nil {
		return entity.CreateSessionResult{}, err
	}

	if input.StartPosition.Surah <= 0 || input.StartPosition.Verse <= 0 {
		return entity.CreateSessionResult{}, apperror.WithMessage(apperror.ErrInvalidRequest, "startPosition.surah and startPosition.verse are required")
	}

	startPos := EnrichPosition(input.StartPosition)

	inStartBoundary, err := withinBoundary(startPos, schedule.StartPosition, schedule.EndPosition)
	if err != nil {
		return entity.CreateSessionResult{}, apperror.WithMessage(apperror.ErrInvalidRequest, "unable to validate startPosition against schedule boundary")
	}

	if !inStartBoundary {
		return entity.CreateSessionResult{}, apperror.WithMessage(apperror.ErrInvalidRequest, "startPosition is outside schedule boundary")
	}

	var endPos *entity.ReadingPosition
	if input.EndPosition != nil {
		if input.EndPosition.Surah <= 0 || input.EndPosition.Verse <= 0 {
			return entity.CreateSessionResult{}, apperror.WithMessage(apperror.ErrInvalidRequest, "endPosition.surah and endPosition.verse are required")
		}

		enrichedEnd := EnrichPosition(*input.EndPosition)
		inEndBoundary, bErr := withinBoundary(enrichedEnd, schedule.StartPosition, schedule.EndPosition)
		if bErr != nil {
			return entity.CreateSessionResult{}, apperror.WithMessage(apperror.ErrInvalidRequest, "unable to validate endPosition against schedule boundary")
		}

		if !inEndBoundary {
			return entity.CreateSessionResult{}, apperror.WithMessage(apperror.ErrInvalidRequest, "endPosition is outside schedule boundary")
		}

		cmp, cErr := ComparePositions(startPos, enrichedEnd)
		if cErr != nil {
			return entity.CreateSessionResult{}, apperror.WithMessage(apperror.ErrInvalidRequest, "unable to compare startPosition and endPosition")
		}

		if cmp >= 0 {
			return entity.CreateSessionResult{}, apperror.WithMessage(apperror.ErrInvalidRequest, "endPosition must be greater than startPosition")
		}

		endPos = &enrichedEnd
	}

	existingSessions, err := s.sessions.FindByScheduleID(ctx, input.ScheduleID)
	if err != nil {
		return entity.CreateSessionResult{}, err
	}

	if len(existingSessions) >= MaxSessionsPerSchedule {
		return entity.CreateSessionResult{}, apperror.New("KHATAM_MAX_SESSIONS_EXCEEDED", "maximum reading sessions reached for this schedule", 422)
	}

	if len(existingSessions) > 0 {
		var lastEndPos *entity.ReadingPosition
		for _, sess := range existingSessions {
			if sess.EndPosition != nil {
				if lastEndPos == nil {
					lastEndPos = sess.EndPosition
				} else {
					cmp, cErr := ComparePositions(*sess.EndPosition, *lastEndPos)
					if cErr == nil && cmp > 0 {
						lastEndPos = sess.EndPosition
					}
				}
			}
		}

		if lastEndPos != nil {
			cmp, cErr := ComparePositions(startPos, *lastEndPos)
			if cErr == nil && cmp <= 0 {
				return entity.CreateSessionResult{}, apperror.WithMessage(
					apperror.ErrInvalidRequest,
					fmt.Sprintf("startPosition must continue after previous session end position (%d:%d)", lastEndPos.Surah, lastEndPos.Verse),
				)
			}
		}
	}

	// A negative or reversed interval is never a real reading window; storing it
	// (or silently collapsing it to 0) writes a bogus duration into both
	// reading_sessions and the analytics rollup. Reject it instead so the client
	// fixes its clock/session pairing.
	if input.EndedAt != nil && !input.StartedAt.IsZero() && input.EndedAt.Before(input.StartedAt) {
		return entity.CreateSessionResult{}, apperror.WithMessage(apperror.ErrInvalidRequest, "endedAt must not be before startedAt")
	}

	duration := 0
	if input.DurationSeconds != nil && *input.DurationSeconds >= 0 {
		duration = *input.DurationSeconds
	} else if input.EndedAt != nil && !input.StartedAt.IsZero() {
		diff := int(input.EndedAt.Sub(input.StartedAt).Seconds())
		if diff > 0 {
			duration = diff
		}
	}

	// A reading session shorter than a minute is not a reading session. Such a
	// row is noise: it shows up in history as "0 menit", still counts as a day of
	// activity, and makes the recap report minutes the reader never spent. The
	// floor is a full minute rather than the 30-second status threshold so the
	// stored duration can never round down to zero minutes — every saved session
	// is at least one whole minute.
	const minSessionDurationSeconds = 60
	if duration < minSessionDurationSeconds {
		return entity.CreateSessionResult{}, apperror.WithMessage(
			apperror.ErrInvalidRequest,
			"durationSeconds must be at least 60 seconds to end a session",
		)
	}

	// No single reading session can plausibly last a day. A duration past this
	// ceiling means the payload carried the wrong unit (minutes, millis) or the
	// wrong clock, and would poison the daily rollup with a huge value.
	const maxSessionDurationSeconds = 24 * 60 * 60
	if duration > maxSessionDurationSeconds {
		return entity.CreateSessionResult{}, apperror.WithMessage(apperror.ErrInvalidRequest, "durationSeconds exceeds the maximum of 24 hours")
	}

	sessionNumber := len(existingSessions) + 1

	if input.RequestID != nil && *input.RequestID != "" && s.cache != nil {
		idempotencyKey := "idempotency:" + *input.RequestID
		if exists, exErr := s.cache.Exists(ctx, idempotencyKey); exErr == nil && exists {
			milestone := s.milestoneProgress(ctx, input.UserID)

			return entity.CreateSessionResult{
				ScheduleID:     input.ScheduleID,
				SessionNumber:  sessionNumber,
				StartPosition:  startPos,
				EndPosition:    endPos,
				Duration:       timeutil.NewDuration(duration),
				CreatedAt:      time.Now(),
				SessionSummary: ComputeSessionSummary(existingSessions),
				Milestone:      milestone,
			}, nil
		}
	}

	reqID := resolveRequestID(input.RequestID)

	session := entity.ReadingSession{
		ID:              uuid.NewString(),
		ScheduleID:      input.ScheduleID,
		StartPosition:   startPos,
		EndPosition:     endPos,
		StartedAt:       input.StartedAt,
		EndedAt:         input.EndedAt,
		DurationSeconds: &duration,
		ReadingSource:   source,
		RequestID:       &reqID,
	}

	var plan entity.KhatamPlan
	planFound := false
	if s.plans != nil {
		if p, ok, pErr := s.plans.FindByID(ctx, schedule.PlanID); pErr == nil && ok {
			plan = p
			planFound = true
		}
	}

	pagesRead := 0
	versesRead := 0
	if endPos != nil {
		startIdx, sErr := quranpkg.GlobalVerseIndex(startPos.Surah, startPos.Verse)
		endIdx, eErr := quranpkg.GlobalVerseIndex(endPos.Surah, endPos.Verse)
		if sErr == nil && eErr == nil && endIdx >= startIdx {
			versesRead = endIdx - startIdx + 1
			pagesRead = quranpkg.PageForGlobalIndex(endIdx) - quranpkg.PageForGlobalIndex(startIdx) + 1
			if pagesRead < 1 {
				pagesRead = 1
			}
		}
	}

	windowKey := timeutil.PrayerWindowKey(input.StartedAt, timeutil.LocationFromContext(ctx))
	activityDate := schedule.ScheduledDate
	if !input.StartedAt.IsZero() {
		activityDate = timeutil.DateOnly(input.StartedAt, ctx)
	}

	var pauseRanges analyticsentity.PauseRanges
	if planFound {
		pauseRanges, err = s.analyticsPauseRanges(ctx, plan.ID)
		if err != nil {
			return entity.CreateSessionResult{}, err
		}
	}

	var created entity.ReadingSession
	var milestoneOverlay *entity.MilestoneOverlay
	if s.tx != nil {
		txn, txErr := s.tx.BeginTx(ctx)
		if txErr != nil {
			return entity.CreateSessionResult{}, fmt.Errorf("begin tx: %w", txErr)
		}
		defer txn.Rollback(ctx)

		var ktx repository.KhatamTx
		if s.newTx != nil {
			ktx = s.newTx(txn)
		} else {
			ktx = repository.NewKhatamTx(txn.PgxTx())
		}

		if s.milestones != nil && planFound && plan.UserID != "" {
			if mErr := s.milestones.Prepare(ctx, txn, plan.UserID); mErr != nil {
				return entity.CreateSessionResult{}, fmt.Errorf("prepare milestone: %w", mErr)
			}
		}

		var cErr error
		created, cErr = ktx.CreateSession(ctx, session)
		if cErr != nil {
			return entity.CreateSessionResult{}, cErr
		}

		if planFound && plan.UserID != "" {
			// Best-effort: the rollup feeds analytics, not the session itself, so
			// a failure must not roll the transaction back. Logged, not returned.
			if rollErr := ktx.RecordSessionRollup(ctx, plan.UserID, activityDate, duration, pagesRead, versesRead, windowKey, pauseRanges); rollErr != nil {
				s.logger.ErrorContext(ctx, "record session rollup failed",
					"user_id", plan.UserID,
					"schedule_id", input.ScheduleID,
					"error", rollErr,
				)
			}

			if s.milestones != nil {
				overlay, mErr := s.milestones.EvaluateSession(ctx, txn, entity.MilestoneSessionEvent{
					UserID:    plan.UserID,
					StartedAt: input.StartedAt,
				})
				if mErr != nil {
					return entity.CreateSessionResult{}, fmt.Errorf("evaluate milestone: %w", mErr)
				}

				milestoneOverlay = &overlay
			}
		}

		if err := txn.Commit(ctx); err != nil {
			return entity.CreateSessionResult{}, fmt.Errorf("commit tx: %w", err)
		}
	} else {
		var err error
		created, err = s.sessions.Create(ctx, session)
		if err != nil {
			return entity.CreateSessionResult{}, err
		}
	}

	if input.RequestID != nil && *input.RequestID != "" && s.cache != nil {
		_ = s.cache.Set(ctx, "idempotency:"+*input.RequestID, "1", 24*time.Hour)
	}

	if s.cache != nil && planFound && plan.UserID != "" {
		_ = s.cache.DelPattern(ctx, analyticsusecase.GlobalCachePattern(plan.UserID))
	}

	allSessions := make([]entity.ReadingSession, 0, len(existingSessions)+1)
	allSessions = append(allSessions, existingSessions...)
	allSessions = append(allSessions, session)

	return entity.CreateSessionResult{
		SessionID:     created.ID,
		ScheduleID:    created.ScheduleID,
		SessionNumber: sessionNumber,
		StartPosition: created.StartPosition,
		EndPosition:   created.EndPosition,
		Duration:      timeutil.NewDuration(duration),
		CreatedAt:     created.CreatedAt,
		// Ringkasan dihitung dari sesi yang tersimpan SEBELUM sesi ini plus sesi
		// yang baru dibuat, jadi resumePosition langsung menunjuk ayat berikutnya.
		SessionSummary: ComputeSessionSummary(allSessions),
		Milestone:      milestoneOverlay,
	}, nil
}

func (s *Service) GetSessionHistory(ctx context.Context, scheduleID, userID string) (entity.ScheduleSessionHistory, error) {
	if scheduleID == "" {
		return entity.ScheduleSessionHistory{}, apperror.ErrInvalidRequest
	}

	if _, err := s.ownedSchedule(ctx, scheduleID, userID); err != nil {
		return entity.ScheduleSessionHistory{}, err
	}

	sessions, err := s.sessions.FindByScheduleID(ctx, scheduleID)
	if err != nil {
		return entity.ScheduleSessionHistory{}, err
	}

	items := make([]entity.SessionHistoryItem, 0, len(sessions))
	totalDuration := 0

	for i, sess := range sessions {
		duration := 0
		if sess.DurationSeconds != nil {
			duration = *sess.DurationSeconds
		}
		totalDuration += duration

		items = append(items, entity.SessionHistoryItem{
			ID:            sess.ID,
			SessionNumber: i + 1,
			StartPosition: sess.StartPosition,
			EndPosition:   sess.EndPosition,
			StartedAt:     sess.StartedAt,
			EndedAt:       sess.EndedAt,
			Duration:      timeutil.NewDuration(duration),
			ReadingSource: sess.ReadingSource,
		})
	}

	return entity.ScheduleSessionHistory{
		ScheduleID:     scheduleID,
		TotalSessions:  len(sessions),
		TotalDuration:  timeutil.NewDuration(totalDuration),
		SessionSummary: ComputeSessionSummary(sessions),
		Sessions:       items,
	}, nil
}
