package usecase

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"qurafy-services/internal/khatam/entity"
	"qurafy-services/pkg/apperror"
	quranpkg "qurafy-services/pkg/quran"
	"qurafy-services/pkg/timeutil"

	"github.com/google/uuid"
)

type CreatePlanInput struct {
	UserID        string
	Name          *string
	StartDate     time.Time
	TargetDate    time.Time
	StartPosition entity.ReadingPosition
	StartSource   entity.StartSource
}

func (s *Service) CreatePlan(ctx context.Context, input CreatePlanInput) (entity.KhatamPlan, []entity.PlanSchedule, *entity.Notification, error) {
	if input.UserID == "" {
		return entity.KhatamPlan{}, nil, nil, apperror.ErrInvalidRequest
	}

	if input.StartDate.IsZero() {
		input.StartDate = timeutil.Today(ctx)
	}

	if timeutil.BeforeDate(input.StartDate, timeutil.Today(ctx)) {
		return entity.KhatamPlan{}, nil, nil, apperror.WithMessage(apperror.ErrInvalidRequest, "start date must be on or after today")
	}

	if timeutil.BeforeDate(input.TargetDate, input.StartDate) {
		return entity.KhatamPlan{}, nil, nil, apperror.WithMessage(apperror.ErrInvalidRequest, "target date must be on or after start date")
	}

	if active, ok, err := s.plans.FindActiveByUserID(ctx, input.UserID); err != nil {
		if !errors.Is(err, sql.ErrNoRows) {
			return entity.KhatamPlan{}, nil, nil, fmt.Errorf("check active plan: %w", err)
		}
	} else if ok && active.ID != "" {
		return entity.KhatamPlan{}, nil, nil, apperror.New("KHATAM_PLAN_ALREADY_ACTIVE", "user already has an active khatam plan", 409)
	}

	// Resolve starting position ke (surah, ayah) kanonik, apapun bentuk input
	// dari klien: Surah+Ayat (paling presisi), Juz (presisi), atau Page
	// (approximate — lihat pkg/quran ApproxVerseForPage). §5.2 PRD.
	surah, ayah, err := resolveStartPosition(input.StartPosition)
	if err != nil {
		return entity.KhatamPlan{}, nil, nil, err
	}

	startPosition := EnrichPosition(entity.ReadingPosition{Surah: surah, Verse: ayah})

	plan := entity.KhatamPlan{
		ID:            uuid.NewString(),
		UserID:        input.UserID,
		Name:          input.Name,
		StartPosition: startPosition,
		StartSource:   input.StartSource,
		StartDate:     timeutil.DateOnly(input.StartDate),
		TargetDate:    timeutil.DateOnly(input.TargetDate),
		Status:        entity.PlanStatusActive,
	}

	schedules, err := GenerateSchedules(plan.StartPosition, plan.StartDate, plan.TargetDate)
	if err != nil {
		return entity.KhatamPlan{}, nil, nil, err
	}

	ktx, txn, err := s.beginTx(ctx)
	if err != nil {
		return entity.KhatamPlan{}, nil, nil, err
	}

	defer func() {
		_ = txn.Rollback(ctx)
	}()

	created, err := ktx.CreatePlan(ctx, plan)
	if err != nil {
		return entity.KhatamPlan{}, nil, nil, err
	}

	for i := range schedules {
		schedules[i].ID = uuid.NewString()
		schedules[i].PlanID = created.ID
	}

	if err := ktx.CreateSchedules(ctx, schedules); err != nil {
		return entity.KhatamPlan{}, nil, nil, err
	}

	if err := txn.Commit(ctx); err != nil {
		return entity.KhatamPlan{}, nil, nil, err
	}

	// Emitted once per reader, ever, and only after the plan has committed. The
	// dedup key carries no discriminator, so the unique index decides: the first
	// plan wins the insert and every later one conflicts, which also makes this
	// safe on the creation retry path. The celebration comes back so the handler
	// can hand its text to the app, which shows it without composing its own.
	celebration := s.recordFirstPlan(ctx, created.UserID)

	return created, schedules, celebration, nil
}

func (s *Service) ActivePlan(ctx context.Context, userID string) (entity.ActivePlanDashboard, error) {
	plan, ok, err := s.plans.FindActiveByUserID(ctx, userID)
	if err != nil {
		return entity.ActivePlanDashboard{}, err
	}

	if !ok {
		return entity.ActivePlanDashboard{}, apperror.New("KHATAM_NO_ACTIVE_PLAN", "no active khatam plan found", 404)
	}

	plan, _, err = s.ResumeIfExpired(ctx, plan)
	if err != nil {
		return entity.ActivePlanDashboard{}, err
	}

	today := timeutil.Today(ctx)
	if err := s.schedules.MarkPastMissed(ctx, plan.ID, today); err != nil {
		return entity.ActivePlanDashboard{}, err
	}

	if err := s.attachPauses(ctx, &plan); err != nil {
		return entity.ActivePlanDashboard{}, err
	}

	if err := s.attachExcludedRanges(ctx, &plan); err != nil {
		return entity.ActivePlanDashboard{}, err
	}

	totalDays, completedDays, err := s.schedules.GetProgressStats(ctx, plan.ID)
	if err != nil {
		return entity.ActivePlanDashboard{}, err
	}

	consistencyRows, err := s.schedules.FindConsistencyByPlanID(ctx, plan.ID)
	if err != nil {
		return entity.ActivePlanDashboard{}, err
	}

	progress := computeProgressFromStats(totalDays, completedDays, consistencyRows, today, plan.LastRegeneratedAt, plan.StartDate)

	var currentSchedule *entity.CurrentScheduleOverview
	todaySchedule, hasToday, err := s.schedules.FindTodayByPlanID(ctx, plan.ID, today)
	if err == nil && hasToday && (todaySchedule.Status == nil || *todaySchedule.Status != entity.ScheduleStatusCompleted) {
		currentSchedule = buildCurrentScheduleOverview(todaySchedule, true)
	} else {
		nextSchedule, hasNext, nextErr := s.schedules.FindNextUpcomingByPlanID(ctx, plan.ID, today)
		if nextErr == nil && hasNext {
			currentSchedule = buildCurrentScheduleOverview(nextSchedule, false)
		}
	}

	if currentSchedule != nil && s.sessions != nil {
		sessions, _ := s.sessions.FindByScheduleID(ctx, currentSchedule.ID)
		currentSchedule.SessionSummary = ComputeSessionSummary(sessions)
	}

	if currentSchedule != nil {
		if ref, found, _ := s.schedules.FindReflectionByScheduleID(ctx, currentSchedule.ID); found {
			currentSchedule.Reflection = &ref
		}
	}

	if currentSchedule != nil && progress.hasMissedSchedule {
		currentSchedule.IsLocked = true
		lockReason := "MISSED_SCHEDULE_NEEDS_RECOVERY"
		currentSchedule.LockReason = &lockReason
	}

	return entity.ActivePlanDashboard{
		Plan:            plan,
		CurrentSchedule: currentSchedule,
		Progress: entity.OverviewProgress{
			DayNumber:         progress.dayNumber,
			TotalDays:         totalDays,
			PercentCompleted:  progress.percentCompleted,
			DaysRemaining:     progress.daysRemaining,
			Streak:            progress.streak,
			ExactDaysDone:     progress.exactDaysDone,
			HasMissedSchedule: progress.hasMissedSchedule,
			MissedDaysCount:   progress.missedDaysCount,
		},
	}, nil
}

func buildCurrentScheduleOverview(sch entity.PlanSchedule, isToday bool) *entity.CurrentScheduleOverview {
	verseCount := quranpkg.VersesBetween(
		sch.StartPosition.Surah,
		sch.StartPosition.Verse,
		sch.EndPosition.Surah,
		sch.EndPosition.Verse,
	)

	var status string
	if sch.Status != nil {
		status = string(*sch.Status)
	} else if isToday {
		status = string(entity.ScheduleStatusToday)
	} else {
		status = string(entity.ScheduleStatusUpComing)
	}

	return &entity.CurrentScheduleOverview{
		ID:               sch.ID,
		DayNumber:        sch.DayNumber,
		ScheduledDate:    sch.ScheduledDate,
		StartPosition:    sch.StartPosition,
		EndPosition:      sch.EndPosition,
		VerseCount:       verseCount,
		EstimatedReading: quranpkg.EstimatedReading(verseCount),
		IsToday:          isToday,
		Status:           status,
	}
}

func (s *Service) Detail(ctx context.Context, planID, userID string) (entity.KhatamPlan, error) {
	plan, err := s.ownedPlan(ctx, planID, userID)
	if err != nil {
		return entity.KhatamPlan{}, err
	}

	plan, _, err = s.ResumeIfExpired(ctx, plan)
	if err != nil {
		return entity.KhatamPlan{}, err
	}

	if err := s.attachPauses(ctx, &plan); err != nil {
		return entity.KhatamPlan{}, err
	}

	if err := s.attachExcludedRanges(ctx, &plan); err != nil {
		return entity.KhatamPlan{}, err
	}

	return plan, nil
}

// Cancel ends the plan. A pause that is still running is closed at today so the
// streak freeze stops with the plan, and the pause history stays as a record.
func (s *Service) Cancel(ctx context.Context, planID, userID string) error {
	plan, err := s.ownedPlan(ctx, planID, userID)
	if err != nil {
		return err
	}

	if err := s.plans.UpdateStatus(ctx, planID, entity.PlanStatusCancelled); err != nil {
		return err
	}

	if !plan.IsPaused {
		return nil
	}

	latest, found, err := s.plans.FindLatestPauseByPlanID(ctx, planID)
	if err != nil {
		return err
	}

	if found {
		today := timeutil.Today(ctx)
		endDate := today
		if timeutil.BeforeDate(timeutil.DateOnly(latest.EndDate), today) {
			endDate = timeutil.DateOnly(latest.EndDate)
		}

		// A stored pause that starts in the future would make the truncation write
		// end_date < start_date and break ck_plan_pauses_range, so the end date is
		// never allowed to fall before the start date.
		if timeutil.BeforeDate(endDate, latest.StartDate) {
			endDate = timeutil.DateOnly(latest.StartDate)
		}

		shiftDays := 0
		if !timeutil.BeforeDate(endDate, latest.StartDate) {
			shiftDays = timeutil.DaysInclusive(latest.StartDate, endDate)
		}

		if err := s.plans.UpdatePause(ctx, latest.ID, endDate, shiftDays); err != nil {
			return err
		}
	}

	ktx, txn, err := s.beginLockedTx(ctx, planID)
	if err != nil {
		return err
	}

	defer func() {
		_ = txn.Rollback(ctx)
	}()

	if err := ktx.SetPausedUntil(ctx, planID, nil); err != nil {
		return err
	}

	return txn.Commit(ctx)
}

// attachPauses fills the pause history on a plan payload, so the client can draw
// the pause window instead of a row of unexplained empty days.
func (s *Service) attachPauses(ctx context.Context, plan *entity.KhatamPlan) error {
	if !plan.IsPaused {
		return nil
	}

	pauses, err := s.plans.FindPausesByPlanID(ctx, plan.ID)
	if err != nil {
		return err
	}

	plan.Pauses = pauses

	return nil
}
