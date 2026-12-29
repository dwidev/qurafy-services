package usecase

import (
	"context"
	"slices"
	"strings"
	"time"

	"qurafy-services/internal/khatam/entity"
	"qurafy-services/pkg/apperror"
	quranpkg "qurafy-services/pkg/quran"
	"qurafy-services/pkg/timeutil"
)

const overviewSchedulesLimit = 10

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

	plan, _, err = s.ResumeIfExpired(ctx, plan)
	if err != nil {
		return entity.PlanOverview{}, err
	}

	// The detail screen draws the full journey, so it always carries the pause
	// history, not only while a pause is running.
	pauses, err := s.plans.FindPausesByPlanID(ctx, plan.ID)
	if err != nil {
		return entity.PlanOverview{}, err
	}

	plan.Pauses = pauses

	if err := s.attachHaidPause(ctx, &plan); err != nil {
		return entity.PlanOverview{}, err
	}

	today := timeutil.Today(ctx)

	if err := s.schedules.MarkPastMissed(ctx, planID, today); err != nil {
		return entity.PlanOverview{}, err
	}

	totalDays, completedDays, err := s.schedules.GetProgressStats(ctx, planID)
	if err != nil {
		return entity.PlanOverview{}, err
	}

	schedulesSummary, err := s.schedules.GetSchedulesSummary(ctx, planID)
	if err != nil {
		return entity.PlanOverview{}, err
	}

	consistencyRows, err := s.schedules.FindConsistencyByPlanID(ctx, planID)
	if err != nil {
		return entity.PlanOverview{}, err
	}

	// The detail screen lists the remaining journey, not the history: days
	// already behind the reader are trimmed so the first row is never a stale
	// `missed` day. Mobile paginates the rest through the schedules endpoint
	// with the same `from=today` filter, so both views stay aligned.
	//
	// The same call returns the filtered count, which is the number of days left
	// from today - exactly what the client needs to drive pagination without
	// recomputing it from schedulesSummary (that one covers the whole plan).
	topSchedules, schedulesRemaining, err := s.schedules.FindByPlanIDPaginated(ctx, planID, overviewSchedulesLimit, 0, "all", &today)
	if err != nil {
		return entity.PlanOverview{}, err
	}

	todaySchedule, hasTodaySchedule, err := s.schedules.FindTodayByPlanID(ctx, planID, today)
	if err != nil {
		return entity.PlanOverview{}, err
	}

	progress := computeProgressFromStats(totalDays, completedDays, consistencyRows, today, plan.LastRegeneratedAt, plan.StartDate)

	scheduleIDs := make([]string, 0, len(topSchedules)+1)
	for _, sch := range topSchedules {
		scheduleIDs = append(scheduleIDs, sch.ID)
	}
	if hasTodaySchedule {
		scheduleIDs = append(scheduleIDs, todaySchedule.ID)
	}

	sessionsMap := make(map[string][]entity.ReadingSession)
	if s.sessions != nil && len(scheduleIDs) > 0 {
		sessions, _ := s.sessions.FindByScheduleIDs(ctx, scheduleIDs)
		for _, sess := range sessions {
			sessionsMap[sess.ScheduleID] = append(sessionsMap[sess.ScheduleID], sess)
		}
	}

	reflectionsMap := make(map[string]entity.ScheduleReflection)
	if len(scheduleIDs) > 0 {
		reflections, _ := s.schedules.FindReflectionsByScheduleIDs(ctx, scheduleIDs)
		for _, ref := range reflections {
			reflectionsMap[ref.ScheduleID] = ref
		}
	}

	scheduleItems := computeScheduleItems(topSchedules, sessionsMap, reflectionsMap)
	consistency := computeConsistencyFromRows(consistencyRows)
	if s.haid != nil {
		closedPeriods, haidErr := s.haid.ClosedHaidPeriods(ctx, userID)
		if haidErr != nil {
			return entity.PlanOverview{}, haidErr
		}
		consistency = mergeHaidHolidayConsistency(consistency, closedPeriods, plan.StartDate, plan.TargetDate)
	}

	if progress.hasMissedSchedule {
		lockReason := "MISSED_SCHEDULE_NEEDS_RECOVERY"
		for i := range scheduleItems {
			if !timeutil.BeforeDate(scheduleItems[i].ScheduledDate, today) {
				scheduleItems[i].IsLocked = true
				scheduleItems[i].LockReason = &lockReason
			}
		}
	}

	overview := entity.PlanOverview{
		Plan: entity.PlanSummary{
			ID:           plan.ID,
			Name:         plan.Name,
			StartDate:    plan.StartDate,
			TargetDate:   plan.TargetDate,
			Status:       plan.Status,
			IsPaused:     plan.IsPaused,
			PausedUntil:  plan.PausedUntil,
			Pauses:       plan.Pauses,
			HaidPause:    plan.HaidPause,
			IsFullKhatam: plan.IsFullKhatam,
		},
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
		// remaining/hasNext derive from the filtered count, so they describe the
		// journey from today onwards. hasNext compares the rows actually returned
		// against that count rather than assuming the limit was filled, because
		// the last page is usually shorter.
		SchedulesSummary: entity.PlanSchedulesSummary{
			Total:     schedulesSummary.Total,
			Upcoming:  schedulesSummary.Upcoming,
			Completed: schedulesSummary.Completed,
			Remaining: schedulesRemaining,
			HasNext:   len(scheduleItems) < schedulesRemaining,
		},
		Schedules:   scheduleItems,
		Consistency: consistency,
	}

	if hasTodaySchedule {
		todayItems := computeScheduleItems([]entity.PlanSchedule{todaySchedule}, sessionsMap, reflectionsMap)
		if len(todayItems) > 0 {
			todayItem := todayItems[0]
			if progress.hasMissedSchedule {
				todayItem.IsLocked = true
				lockReason := "MISSED_SCHEDULE_NEEDS_RECOVERY"
				todayItem.LockReason = &lockReason
			}
			overview.Today = &todayItem
		}
	}

	return overview, nil
}

type progressResult struct {
	dayNumber         int
	percentCompleted  int
	daysRemaining     int
	streak            int
	exactDaysDone     int
	hasMissedSchedule bool
	missedDaysCount   int
}

func computeProgressFromStats(totalDays, completedDays int, rows []entity.ScheduleConsistency, today time.Time, lastRegeneratedAt *time.Time, startDate time.Time) progressResult {
	if totalDays == 0 {
		return progressResult{}
	}

	dayNumber := 0
	for _, r := range rows {
		if r.DayNumber > 0 && !timeutil.AfterDate(r.ScheduledDate, today) {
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

	hasMissed := false
	missedCount := 0
	effectiveDate := timeutil.DateOnly(startDate)
	if lastRegeneratedAt != nil {
		effectiveDate = timeutil.DateOnly(*lastRegeneratedAt)
	}

	for _, r := range rows {
		if r.Status != nil && *r.Status == entity.ScheduleStatusMissed {
			missedCount++
			if !timeutil.BeforeDate(r.ScheduledDate, effectiveDate) {
				hasMissed = true
			}
		}
	}

	return progressResult{
		dayNumber:         dayNumber,
		percentCompleted:  percentCompleted,
		daysRemaining:     daysRemaining,
		streak:            streak,
		exactDaysDone:     completedDays,
		hasMissedSchedule: hasMissed,
		missedDaysCount:   missedCount,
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

		// A paused day is frozen: it neither breaks the streak nor extends it.
		if status == entity.ScheduleStatusPaused {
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

func computeScheduleItems(schedules []entity.PlanSchedule, sessionsMap map[string][]entity.ReadingSession, reflectionsMap map[string]entity.ScheduleReflection) []entity.OverviewScheduleItem {
	items := make([]entity.OverviewScheduleItem, 0, len(schedules))

	for _, sch := range schedules {
		var status string
		if sch.Status != nil {
			status = string(*sch.Status)
		}

		verseCount := quranpkg.VersesBetween(sch.StartPosition.Surah, sch.StartPosition.Verse, sch.EndPosition.Surah, sch.EndPosition.Verse)

		var summary *entity.SessionSummary
		if sessionsMap != nil {
			summary = ComputeSessionSummary(sessionsMap[sch.ID])
		}

		var refPtr *entity.ScheduleReflection
		if reflectionsMap != nil {
			if ref, found := reflectionsMap[sch.ID]; found {
				refCopy := ref
				refPtr = &refCopy
			}
		}

		items = append(items, entity.OverviewScheduleItem{
			ID:               sch.ID,
			DayNumber:        sch.DayNumber,
			ScheduledDate:    sch.ScheduledDate,
			StartPosition:    sch.StartPosition,
			EndPosition:      sch.EndPosition,
			VerseCount:       verseCount,
			EstimatedReading: quranpkg.EstimatedReading(verseCount),
			Status:           status,
			Reflection:       refPtr,
			SessionSummary:   summary,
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
			Date:   timeutil.FormatDate(r.ScheduledDate),
			Status: status,
		})
	}

	slices.SortFunc(entries, func(a, b entity.ConsistencyEntry) int {
		return strings.Compare(a.Date, b.Date)
	})

	return entries
}

// mergeHaidHolidayConsistency adds derived "haid" entries for finished haid
// dates inside the plan range that have no schedule-backed consistency row.
// Existing dates (completed, paused, missed, upcoming, etc.) are never replaced
// or duplicated. Progress and streak are computed from the original schedule
// rows before this merge, so holiday markers cannot change them.
func mergeHaidHolidayConsistency(entries []entity.ConsistencyEntry, periods []ClosedHaidRange, planStart, planEnd time.Time) []entity.ConsistencyEntry {
	if len(periods) == 0 {
		return entries
	}

	seen := make(map[string]struct{}, len(entries))
	merged := make([]entity.ConsistencyEntry, len(entries))
	copy(merged, entries)
	for _, entry := range merged {
		seen[entry.Date] = struct{}{}
	}

	floor := timeutil.DateOnly(planStart)
	ceil := timeutil.DateOnly(planEnd)
	if timeutil.AfterDate(floor, ceil) {
		return entries
	}

	for _, period := range periods {
		if period.StartedOn.IsZero() || period.EndedOn.IsZero() {
			continue
		}
		start := timeutil.DateOnly(period.StartedOn)
		end := timeutil.DateOnly(period.EndedOn)
		if timeutil.BeforeDate(end, start) {
			continue
		}
		if timeutil.BeforeDate(start, floor) {
			start = floor
		}
		if timeutil.AfterDate(end, ceil) {
			end = ceil
		}
		if timeutil.AfterDate(start, end) {
			continue
		}
		for day := start; !timeutil.AfterDate(day, end); day = day.AddDate(0, 0, 1) {
			date := timeutil.FormatDate(day)
			if _, exists := seen[date]; exists {
				continue
			}
			seen[date] = struct{}{}
			merged = append(merged, entity.ConsistencyEntry{
				Date:   date,
				Status: string(entity.ScheduleStatusHaid),
			})
		}
	}

	slices.SortFunc(merged, func(a, b entity.ConsistencyEntry) int {
		return strings.Compare(a.Date, b.Date)
	})
	return merged
}
