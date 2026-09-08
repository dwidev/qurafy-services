package usecase

import (
	"context"
	"slices"
	"time"

	"qurafy-services/internal/khatam/entity"
	"qurafy-services/pkg/apperror"
	quranpkg "qurafy-services/pkg/quran"
)

const (
	minutesPerPage         = 15
	overviewSchedulesLimit = 10
)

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

	totalDays, completedDays, err := s.schedules.GetProgressStats(ctx, planID)
	if err != nil {
		return entity.PlanOverview{}, err
	}

	consistencyRows, err := s.schedules.FindConsistencyByPlanID(ctx, planID)
	if err != nil {
		return entity.PlanOverview{}, err
	}

	topSchedules, _, err := s.schedules.FindByPlanIDPaginated(ctx, planID, overviewSchedulesLimit, 0)
	if err != nil {
		return entity.PlanOverview{}, err
	}

	todaySchedule, hasTodaySchedule, err := s.schedules.FindTodayByPlanID(ctx, planID, today)
	if err != nil {
		return entity.PlanOverview{}, err
	}

	progress := computeProgressFromStats(totalDays, completedDays, consistencyRows, today)
	scheduleItems := computeScheduleItems(topSchedules)
	consistency := computeConsistencyFromRows(consistencyRows)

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

		var status string
		if todaySchedule.Status != nil {
			status = string(*todaySchedule.Status)
		}

		overview.Today = &entity.TodayOverview{
			ID:               todaySchedule.ID,
			DayNumber:        todaySchedule.DayNumber,
			ScheduledDate:    todaySchedule.ScheduledDate,
			StartPosition:    todaySchedule.StartPosition,
			EndPosition:      todaySchedule.EndPosition,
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

func computeProgressFromStats(totalDays, completedDays int, rows []entity.ScheduleConsistency, today time.Time) progressResult {
	if totalDays == 0 {
		return progressResult{}
	}

	dayNumber := 0
	for _, r := range rows {
		schedDate := normalizeDate(r.ScheduledDate)
		if !schedDate.After(today) {
			dayNumber = r.DayNumber
		}
	}

	if dayNumber == 0 {
		dayNumber = 1
	}

	daysRemaining := max(totalDays-dayNumber, 0)

	percentCompleted := 0
	if totalDays > 0 {
		percentCompleted = completedDays * 100 / totalDays
	}

	streak := computeStreakFromRows(rows)

	return progressResult{
		dayNumber:        dayNumber,
		percentCompleted: percentCompleted,
		daysRemaining:    daysRemaining,
		streak:           streak,
		exactDaysDone:    completedDays,
	}
}

func computeStreakFromRows(rows []entity.ScheduleConsistency) int {
	streak := 0

	for _, r := range slices.Backward(rows) {
		if r.Status == nil {
			continue
		}

		status := *r.Status
		if status == entity.ScheduleStatusUpComing || status == entity.ScheduleStatusToday {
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
			StartPosition: sch.StartPosition,
			EndPosition:   sch.EndPosition,
			VerseCount:    verseCount,
			Status:        status,
		})
	}

	return items
}

func computeConsistencyFromRows(rows []entity.ScheduleConsistency) []entity.ConsistencyEntry {
	entries := make([]entity.ConsistencyEntry, 0, len(rows))

	for _, r := range rows {
		var status string
		if r.Status != nil {
			status = string(*r.Status)
		}

		entries = append(entries, entity.ConsistencyEntry{
			Date:   r.ScheduledDate.Format("2006-01-02"),
			Status: status,
		})
	}

	return entries
}
