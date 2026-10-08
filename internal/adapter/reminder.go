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

// DayReading describes the plan's schedule for one local date. The day's reading
// is a range, so both its start and its end are reported: the two ends are what
// let a message name the passage the reader is due to cover. Nothing here is
// personal (BR-REM-7) — a surah name, a verse number, and pages are the whole of
// it.
func (a *ReminderPlan) DayReading(ctx context.Context, userID string, localDate time.Time) (reminderusecase.DayReading, bool, error) {
	plan, found, err := a.plans.FindActiveByUserID(ctx, userID)
	if err != nil || !found {
		return reminderusecase.DayReading{}, false, err
	}

	schedule, found, err := a.schedules.FindTodayByPlanID(ctx, plan.ID, localDate)
	if err != nil || !found {
		return reminderusecase.DayReading{}, false, err
	}

	start := schedule.StartPosition
	end := schedule.EndPosition

	startSurah := surahNameOr(start)
	endSurah := surahNameOr(end)
	if endSurah == "" {
		endSurah = startSurah
	}

	pages := max(end.Page-start.Page+1, 1)

	return reminderusecase.DayReading{
		HasRead:    schedule.Status != nil && *schedule.Status == khatamentity.ScheduleStatusCompleted,
		Pages:      pages,
		StartSurah: startSurah,
		StartVerse: start.Verse,
		EndSurah:   endSurah,
		EndVerse:   end.Verse,
	}, true, nil
}

// surahNameOr resolves a position's surah name, falling back to the in-memory
// metadata when the stored name is empty. The fallback keeps a message
// well-formed even for a position written before names were denormalised.
func surahNameOr(position khatamentity.ReadingPosition) string {
	if position.SurahNameID != "" {
		return position.SurahNameID
	}

	return quranpkg.SurahByNumber(position.Surah).NameEn
}

// IsBehind reports whether the reader is currently behind: the plan's most
// recent schedule day before the given date has not been completed. Only the
// latest past day matters, so a reader who missed days and then resumed is no
// longer behind. Historical missed rows are never altered (BR-PAUSE-9,
// BR-ARCH-1); this only reads them.
func (a *ReminderPlan) IsBehind(ctx context.Context, userID string, beforeDate time.Time) (bool, error) {
	plan, found, err := a.plans.FindActiveByUserID(ctx, userID)
	if err != nil || !found {
		return false, err
	}

	return a.schedules.IsBehind(ctx, plan.ID, beforeDate)
}
