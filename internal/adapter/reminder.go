package adapter

import (
	"context"
	"time"

	khatamentity "qurafy-services/internal/khatam/entity"
	khatamrepo "qurafy-services/internal/khatam/repository"
	reminderusecase "qurafy-services/internal/reminder/usecase"
	quranpkg "qurafy-services/pkg/quran"
	"qurafy-services/pkg/timeutil"
)

// ReminderPlan answers the plan and reading questions the reminder domain needs
// without letting it reach into khatam tables. It satisfies both
// reminderusecase.PlanStateReader and reminderusecase.ReadingStateReader.
type ReminderPlan struct {
	plans     khatamrepo.PlanRepository
	schedules khatamrepo.ScheduleRepository
}

// NewReminderPlan builds a ReminderPlan adapter.
func NewReminderPlan(plans khatamrepo.PlanRepository, schedules khatamrepo.ScheduleRepository) *ReminderPlan {
	return &ReminderPlan{plans: plans, schedules: schedules}
}

// ActivePlanState reports the running plan. A plan whose pause has run out but
// not yet been resumed still counts as paused; the reminder domain reads
// PausedUntil to tell that case apart. LastPauseEndedOn is filled in only once
// the plan is running again, which is what carries the comeback message after
// an explicit resume.
func (a *ReminderPlan) ActivePlanState(ctx context.Context, userID string) (reminderusecase.PlanState, bool, error) {
	plan, found, err := a.plans.FindActiveByUserID(ctx, userID)
	if err != nil || !found {
		return reminderusecase.PlanState{}, false, err
	}

	state := reminderusecase.PlanState{
		PlanID:      plan.ID,
		IsPaused:    plan.IsPaused,
		PausedUntil: plan.PausedUntil,
	}

	if !plan.IsPaused {
		pause, hasPause, pauseErr := a.plans.FindLatestPauseByPlanID(ctx, plan.ID)
		if pauseErr != nil {
			return reminderusecase.PlanState{}, false, pauseErr
		}

		if hasPause {
			ended := timeutil.DateOnly(pause.EndDate)
			state.LastPauseEndedOn = &ended
		}
	}

	return state, true, nil
}

// HasAnyPlan reports whether the reader has ever created a plan. BR-REM-1 holds
// the reminder offer back until they have.
func (a *ReminderPlan) HasAnyPlan(ctx context.Context, userID string) (bool, error) {
	return a.plans.HasAnyPlan(ctx, userID)
}

// DayReading describes the plan's schedule for one local date. Pages and the
// surah name are the only facts a message may use (BR-REM-7).
func (a *ReminderPlan) DayReading(ctx context.Context, userID string, localDate time.Time) (reminderusecase.DayReading, bool, error) {
	plan, found, err := a.plans.FindActiveByUserID(ctx, userID)
	if err != nil || !found {
		return reminderusecase.DayReading{}, false, err
	}

	schedule, found, err := a.schedules.FindTodayByPlanID(ctx, plan.ID, localDate)
	if err != nil || !found {
		return reminderusecase.DayReading{}, false, err
	}

	surahName := schedule.StartPosition.SurahName
	if surahName == "" {
		surahName = quranpkg.SurahByNumber(schedule.StartPosition.Surah).NameEn
	}

	pages := max(schedule.EndPosition.Page-schedule.StartPosition.Page+1, 1)

	return reminderusecase.DayReading{
		HasRead:   schedule.Status != nil && *schedule.Status == khatamentity.ScheduleStatusCompleted,
		Pages:     pages,
		SurahName: surahName,
	}, true, nil
}

// CountUnreadPastDays counts schedule days before the given date that were never
// completed. It counts rows rather than reading the stored status, because
// missed days are only marked when the app reads them.
func (a *ReminderPlan) CountUnreadPastDays(ctx context.Context, userID string, beforeDate time.Time) (int, error) {
	plan, found, err := a.plans.FindActiveByUserID(ctx, userID)
	if err != nil || !found {
		return 0, err
	}

	return a.schedules.CountUnreadPastDays(ctx, plan.ID, beforeDate)
}
