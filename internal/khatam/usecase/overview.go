package usecase

import (
	"context"
	"slices"
	"time"

	"qurafy-services/internal/khatam/entity"
	"qurafy-services/pkg/apperror"
	quranpkg "qurafy-services/pkg/quran"
)

const minutesPerPage = 15

func (s *Service) Overview(ctx context.Context, planID, userID string) (entity.PlanOverview, error) {
	plan, ok, err := s.plans.FindByID(ctx, planID)
	if err != nil {
		return entity.PlanOverview{}, err
	}

	if !ok {
		return entity.PlanOverview{}, apperror.New("KHATAM_PLAN_NOT_FOUND", "plan not found", 404)
	}

	if plan.UserID != userID {
		return entity.PlanOverview{}, apperror.New("KHATAM_PLAN_NOT_FOUND", "plan not found", 404)
	}

	today := normalizeDate(time.Now())

	if err := s.schedules.MarkPastMissed(ctx, planID, today); err != nil {
		return entity.PlanOverview{}, err
	}

	allSchedules, err := s.schedules.FindByPlanID(ctx, planID)
	if err != nil {
		return entity.PlanOverview{}, err
	}

	todaySchedule, hasTodaySchedule, err := s.schedules.FindTodayByPlanID(ctx, planID, today)
	if err != nil {
		return entity.PlanOverview{}, err
	}

	totalDays := len(allSchedules)
	progress := computeProgress(allSchedules, today)
	scheduleItems := computeScheduleItems(allSchedules)
	consistency := computeConsistency(allSchedules)

	overview := entity.PlanOverview{
		Plan: entity.PlanSummary{
			ID:         plan.ID,
			Name:       plan.Name,
			StartDate:  plan.StartDate,
			TargetDate: plan.TargetDate,
			Status:     plan.Status,
		},
		Progress: entity.OverviewProgress{
			DayNumber:        progress.dayNumber,
			TotalDays:        totalDays,
			PercentCompleted: progress.percentCompleted,
			DaysRemaining:    progress.daysRemaining,
			Streak:           progress.streak,
			ExactDaysDone:    progress.exactDaysDone,
		},
		Schedules:   scheduleItems,
		Consistency: consistency,
	}

	if hasTodaySchedule {
		pages := todaySchedule.EndPosition.Page - todaySchedule.StartPosition.Page + 1
		estimatedMinutes := pages * minutesPerPage

		startPos := EnrichPosition(todaySchedule.StartPosition)
		endPos := EnrichPosition(todaySchedule.EndPosition)
		var status string
		if todaySchedule.Status != nil {
			status = string(*todaySchedule.Status)
		}

		overview.Today = &entity.TodayOverview{
			ID:               todaySchedule.ID,
			DayNumber:        todaySchedule.DayNumber,
			ScheduledDate:    todaySchedule.ScheduledDate,
			StartPosition:    startPos,
			EndPosition:      endPos,
			EstimatedMinutes: estimatedMinutes,
			Status:           status,
		}
	}

	return overview, nil
}

type progressResult struct {
	dayNumber        int
	percentCompleted int
	daysRemaining    int
	streak           int
	exactDaysDone    int
}

func computeProgress(schedules []entity.PlanSchedule, today time.Time) progressResult {
	totalDays := len(schedules)
	if totalDays == 0 {
		return progressResult{}
	}

	exactDaysDone := 0
	dayNumber := 0

	for _, sch := range schedules {
		if sch.Status != nil && *sch.Status == entity.ScheduleStatusCompleted {
			exactDaysDone++
		}

		schedDate := normalizeDate(sch.ScheduledDate)
		if !schedDate.After(today) {
			dayNumber = sch.DayNumber
		}
	}

	if dayNumber == 0 {
		dayNumber = 1
	}

	daysRemaining := max(totalDays-dayNumber, 0)

	percentCompleted := 0
	if totalDays > 0 {
		percentCompleted = exactDaysDone * 100 / totalDays
	}

	streak := computeStreak(schedules)

	return progressResult{
		dayNumber:        dayNumber,
		percentCompleted: percentCompleted,
		daysRemaining:    daysRemaining,
		streak:           streak,
		exactDaysDone:    exactDaysDone,
	}
}

func computeStreak(schedules []entity.PlanSchedule) int {
	streak := 0

	for _, sch := range slices.Backward(schedules) {
		if sch.Status == nil {
			continue
		}

		status := *sch.Status
		if status == entity.ScheduleStatusUpComing {
			continue
		}

		if status == entity.ScheduleStatusToday {
			continue
		}

		if status == entity.ScheduleStatusCompleted {
			streak++
		} else {
			break
		}
	}

	return streak
}

func computeScheduleItems(schedules []entity.PlanSchedule) []entity.OverviewScheduleItem {
	items := make([]entity.OverviewScheduleItem, 0, len(schedules))

	for _, sch := range schedules {
		var status string
		if sch.Status != nil {
			status = string(*sch.Status)
		}

		verseCount := quranpkg.VersesBetween(sch.StartPosition.Surah, sch.StartPosition.Verse, sch.EndPosition.Surah, sch.EndPosition.Verse)

		items = append(items, entity.OverviewScheduleItem{
			ID:            sch.ID,
			DayNumber:     sch.DayNumber,
			ScheduledDate: sch.ScheduledDate,
			StartPosition: EnrichPosition(sch.StartPosition),
			EndPosition:   EnrichPosition(sch.EndPosition),
			VerseCount:    verseCount,
			Status:        status,
		})
	}

	return items
}

func computeConsistency(schedules []entity.PlanSchedule) []entity.ConsistencyEntry {
	entries := make([]entity.ConsistencyEntry, 0, len(schedules))

	for _, sch := range schedules {
		var status string
		if sch.Status != nil {
			status = string(*sch.Status)
		}

		entries = append(entries, entity.ConsistencyEntry{
			Date:   sch.ScheduledDate.Format("2006-01-02"),
			Status: status,
		})
	}

	return entries
}
