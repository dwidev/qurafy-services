package usecase

import (
	"context"
	"time"

	"github.com/google/uuid"

	"qurafy-services/internal/khatam/entity"
	"qurafy-services/internal/khatam/repository"
	"qurafy-services/pkg/apperror"
	"qurafy-services/pkg/database"
	quranpkg "qurafy-services/pkg/quran"
	"qurafy-services/pkg/timeutil"
)

// rebuildAnchor is everything both triggers of the schedule engine need to know
// before they may write: where reading actually stopped, and from which date the
// new schedule may start.
type rebuildAnchor struct {
	HighestPos *entity.ReadingPosition
	ResumePos  entity.ReadingPosition
	StartDate  time.Time
}

// resolveRebuildAnchor finds the last recorded reading position and the first date
// the schedule engine is allowed to touch. Past rows are never candidates: the
// anchor starts at today, moves to tomorrow when today is already completed, and
// skips any later row that carries reading history so read-ahead days are not
// re-covered by a second row on the same date.
func (s *Service) resolveRebuildAnchor(ctx context.Context, plan entity.KhatamPlan, today time.Time) (rebuildAnchor, error) {
	var highestPos *entity.ReadingPosition

	lastCompleted, found, err := s.schedules.FindLastCompletedByPlanID(ctx, plan.ID)
	if err != nil {
		return rebuildAnchor{}, err
	}

	if found {
		pos := lastCompleted.EndPosition
		highestPos = &pos
	}

	if s.sessions != nil {
		sessions, sErr := s.sessions.FindByPlanID(ctx, plan.ID)
		if sErr != nil {
			return rebuildAnchor{}, sErr
		}

		for _, sess := range sessions {
			if sess.EndPosition == nil {
				continue
			}

			if highestPos == nil {
				highestPos = sess.EndPosition
				continue
			}

			cmp, cmpErr := ComparePositions(*sess.EndPosition, *highestPos)
			if cmpErr == nil && cmp > 0 {
				highestPos = sess.EndPosition
			}
		}
	}

	resumePos := plan.StartPosition
	if highestPos != nil {
		resumePos = nextPosition(*highestPos)
	}

	// The schedule may start no earlier than today, but a plan whose start date
	// is still in the future (status "upcoming") must not begin early: its first
	// row lands on the plan start date, not today.
	startDate := today
	if timeutil.AfterDate(plan.StartDate, today) {
		startDate = timeutil.DateOnly(plan.StartDate)
	}

	todaySchedule, hasToday, todayErr := s.schedules.FindTodayByPlanID(ctx, plan.ID, today)
	if todayErr != nil {
		return rebuildAnchor{}, todayErr
	}

	if hasToday && todaySchedule.Status != nil && *todaySchedule.Status == entity.ScheduleStatusCompleted {
		startDate = today.AddDate(0, 0, 1)
	}

	lastKept, hasKept, keptErr := s.schedules.FindLastKeptScheduleDate(ctx, plan.ID)
	if keptErr != nil {
		return rebuildAnchor{}, keptErr
	}

	if hasKept {
		afterKept := timeutil.DateOnly(lastKept).AddDate(0, 0, 1)
		if timeutil.AfterDate(afterKept, startDate) {
			startDate = afterKept
		}
	}

	return rebuildAnchor{HighestPos: highestPos, ResumePos: resumePos, StartDate: startDate}, nil
}

// rebuildSchedule is the single schedule engine, shared by regenerate, target-date
// change, and resume. It runs entirely inside the caller's transaction: a partial
// rebuild would leave a shifted target with a half-built schedule. It returns the
// rows it created, so callers can report exactly what the rebuild produced.
func rebuildSchedule(ctx context.Context, ktx repository.KhatamTx, plan entity.KhatamPlan, anchor rebuildAnchor, targetDate time.Time, clearUntouchedPauses bool) ([]entity.PlanSchedule, error) {
	if clearUntouchedPauses {
		if err := ktx.DeleteUntouchedSchedulesInPauseRanges(ctx, plan.ID); err != nil {
			return nil, err
		}
	}

	if err := ktx.DeleteFutureSchedules(ctx, plan.ID, anchor.StartDate); err != nil {
		return nil, err
	}

	if err := ktx.UpdateTargetDate(ctx, plan.ID, targetDate); err != nil {
		return nil, err
	}

	schedules, err := GenerateSchedules(anchor.ResumePos, anchor.StartDate, targetDate)
	if err != nil {
		return nil, err
	}

	maxDay, err := ktx.MaxDayNumber(ctx, plan.ID)
	if err != nil {
		return nil, err
	}

	for i := range schedules {
		schedules[i].ID = uuid.NewString()
		schedules[i].PlanID = plan.ID
		schedules[i].DayNumber = maxDay + i + 1
	}

	if err := ktx.CreateSchedules(ctx, schedules); err != nil {
		return nil, err
	}

	return schedules, nil
}

// enrichSchedules fills the derived display fields for rows created before those
// fields were computed at write time.
func enrichSchedules(schedules []entity.PlanSchedule) []entity.PlanSchedule {
	for i := range schedules {
		if schedules[i].VerseCount == 0 && schedules[i].StartPosition.Surah > 0 && schedules[i].EndPosition.Surah > 0 {
			schedules[i].VerseCount = quranpkg.VersesBetween(
				schedules[i].StartPosition.Surah,
				schedules[i].StartPosition.Verse,
				schedules[i].EndPosition.Surah,
				schedules[i].EndPosition.Verse,
			)
			schedules[i].EstimatedReading = quranpkg.EstimatedReading(schedules[i].VerseCount)
		}
	}

	return schedules
}

// beginTx opens a transaction and builds the khatam-scoped runner over it. The
// caller owns the commit and the rollback.
func (s *Service) beginTx(ctx context.Context) (repository.KhatamTx, database.Tx, error) {
	if s.tx == nil {
		return nil, nil, apperror.WithMessage(apperror.ErrInternal, "transaction runner is not configured")
	}

	txn, err := s.tx.BeginTx(ctx)
	if err != nil {
		return nil, nil, err
	}

	ktx := s.newTx(txn)
	if ktx == nil {
		_ = txn.Rollback(ctx)
		return nil, nil, apperror.WithMessage(apperror.ErrInternal, "transaction runner is not configured")
	}

	return ktx, txn, nil
}

// beginLockedTx opens a transaction and takes a row lock on the plan, so two
// concurrent resumes (or a double tap) cannot interleave their delete and insert.
func (s *Service) beginLockedTx(ctx context.Context, planID string) (repository.KhatamTx, database.Tx, error) {
	ktx, txn, err := s.beginTx(ctx)
	if err != nil {
		return nil, nil, err
	}

	if err := ktx.LockPlan(ctx, planID); err != nil {
		_ = txn.Rollback(ctx)
		return nil, nil, err
	}

	return ktx, txn, nil
}
