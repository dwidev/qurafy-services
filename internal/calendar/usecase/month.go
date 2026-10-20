package usecase

import (
	"context"
	"time"

	"qurafy-services/internal/calendar/entity"
	"qurafy-services/pkg/apperror"
	"qurafy-services/pkg/timeutil"
)

func (s *Service) Month(ctx context.Context, userID string, from, to time.Time, loc *time.Location) (entity.MonthResponse, error) {
	if to.Before(from) {
		return entity.MonthResponse{}, apperror.ErrInvalidDateRange
	}

	days := int(to.Sub(from).Hours()/24) + 1
	if days > 42 {
		return entity.MonthResponse{}, apperror.ErrCalendarRangeTooWide
	}

	today := s.today(loc)

	plan, schedules, slots, pauses, stats, groupInfos, err := s.fetchAll(ctx, userID, from, to)
	if err != nil {
		return entity.MonthResponse{}, err
	}

	pauseSet := buildPauseSet(pauses, from, to)
	groupMap := buildGroupMap(groupInfos)
	statsByDate := groupStats(stats)

	monthDays := make([]entity.MonthDay, 0, days)
	d := from
	for !d.After(to) {
		dateKey := timeutil.FormatDate(d)
		isToday := timeutil.EqualDate(d, today)

		daySchedules := make([]entity.MonthSchedule, 0)

		for _, sch := range schedules {
			if !timeutil.EqualDate(sch.ScheduledDate, d) {
				continue
			}

			paused := pauseSet[dateKey]
			status := entity.PersonalDayStatus(sch.Status, sch.ScheduledDate, today, paused)
			juz := entity.JuzLabelFor(sch.StartPosition.Surah, sch.StartPosition.Verse)

			planName := ""
			if plan != nil {
				planName = plan.Name
			}

			daySchedules = append(daySchedules, entity.MonthSchedule{
				System:     "personalPlan",
				SourceID:   sch.PlanID,
				SourceName: planName,
				Status:     status,
				DayNumber:  sch.DayNumber,
				Juz:        juz,
			})
		}

		for _, slot := range slots {
			if !timeutil.EqualDate(slot.ScheduledDate, d) {
				continue
			}
			if !slot.ShouldEmit(userID) {
				continue
			}

			gi := groupMap[slot.GroupID]
			isStarted := gi != nil && gi.IsStarted
			slotsForDay := filterSlotsByDate(slots, d)
			groupStatus := entity.GroupDayStatus(isStarted, slotsForDay, d, today)

			juz := entity.JuzLabelFor(slot.StartSurah, slot.StartAyah)

			groupName := ""
			if gi != nil {
				groupName = gi.Name
			}

			daySchedules = append(daySchedules, entity.MonthSchedule{
				System:     "group",
				SourceID:   slot.GroupID,
				SourceName: groupName,
				Status:     groupStatus,
				DayNumber:  slot.DayNumber,
				Juz:        juz,
			})
		}

		totals := buildTotals(statsByDate, d)

		monthDays = append(monthDays, entity.MonthDay{
			Date:      dateKey,
			IsToday:   isToday,
			Schedules: daySchedules,
			Totals:    totals,
		})

		d = d.AddDate(0, 0, 1)
	}

	return entity.MonthResponse{
		From:     timeutil.FormatDate(from),
		To:       timeutil.FormatDate(to),
		Timezone: loc.String(),
		Days:     monthDays,
	}, nil
}
