package usecase

import (
	"context"
	"time"

	"qurafy-services/internal/calendar/entity"
	"qurafy-services/pkg/timeutil"
)

var dayNames = [7]string{"Sen", "Sel", "Rab", "Kam", "Jum", "Sab", "Min"}

func (s *Service) Week(ctx context.Context, userID string, refDate time.Time, weekOffset int, loc *time.Location) (entity.WeekResponse, error) {
	today := s.today(loc)

	// weekOffset: 0 = pekan yang memuat refDate, positif = pekan lalu,
	// negatif = pekan depan. timeutil.WeekRangeOffset meng-clamp nilai negatif
	// ke 0 (parameternya weeksAgo), jadi arah maju dihitung dari weekStart.
	weekStart, _ := timeutil.WeekRangeFor(refDate)
	if weekOffset != 0 {
		weekStart, _ = timeutil.WeekRangeFor(weekStart.AddDate(0, 0, -7*weekOffset))
	}
	from, to := weekStart, weekStart.AddDate(0, 0, 6)

	_, schedules, slots, pauses, _, habits, groupInfos, err := s.fetchAll(ctx, userID, from, to, loc.String())
	if err != nil {
		return entity.WeekResponse{}, err
	}

	pauseSet := buildPauseSet(pauses, from, to)
	groupMap := buildGroupMap(groupInfos)
	habitsByDate := groupHabitEntriesByDate(habits)

	weekDays := make([]entity.WeekDay, 0, 7)
	d := from
	for i := 0; i < 7; i++ {
		dateKey := timeutil.FormatDate(d)
		isToday := timeutil.EqualDate(d, today)

		systemSet := make(map[string]bool)
		var firstJuz *entity.JuzLabel

		for _, sch := range schedules {
			if !timeutil.EqualDate(sch.ScheduledDate, d) {
				continue
			}
			systemSet["personalPlan"] = true
			if firstJuz == nil {
				firstJuz = entity.JuzLabelFor(sch.StartPosition.Surah, sch.StartPosition.Verse)
			}
		}

		for _, slot := range slots {
			if !timeutil.EqualDate(slot.ScheduledDate, d) {
				continue
			}
			if !slot.ShouldEmit(userID) {
				continue
			}
			systemSet["group"] = true
			if firstJuz == nil {
				firstJuz = entity.JuzLabelFor(slot.StartSurah, slot.StartAyah)
			}
		}

		if len(habitsByDate[dateKey]) > 0 {
			systemSet["habit"] = true
		}

		_ = pauseSet
		_ = groupMap

		systems := make([]string, 0, len(systemSet))
		if systemSet["personalPlan"] {
			systems = append(systems, "personalPlan")
		}
		if systemSet["group"] {
			systems = append(systems, "group")
		}
		if systemSet["habit"] {
			systems = append(systems, "habit")
		}

		weekDays = append(weekDays, entity.WeekDay{
			Date:       dateKey,
			DayName:    dayNames[i],
			IsToday:    isToday,
			HasContent: len(systems) > 0,
			Systems:    systems,
			Juz:        firstJuz,
		})

		d = d.AddDate(0, 0, 1)
	}

	return entity.WeekResponse{
		WeekStart: timeutil.FormatDate(from),
		WeekEnd:   timeutil.FormatDate(to),
		Timezone:  loc.String(),
		Days:      weekDays,
	}, nil
}
