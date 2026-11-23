package usecase

import (
	"context"
	"fmt"
	"sort"
	"time"

	"qurafy-services/internal/calendar/entity"
	quranpkg "qurafy-services/pkg/quran"
	"qurafy-services/pkg/timeutil"
)

func (s *Service) Day(ctx context.Context, userID string, date time.Time, loc *time.Location) (entity.DayResponse, error) {
	today := s.today(loc)
	dateNorm := timeutil.DateOnly(date)

	plan, schedules, slots, pauses, stats, habits, groupInfos, err := s.fetchAll(ctx, userID, dateNorm, dateNorm, loc.String())
	if err != nil {
		return entity.DayResponse{}, err
	}

	pauseSet := buildPauseSet(pauses, dateNorm, dateNorm)
	groupMap := buildGroupMap(groupInfos)
	statsByDate := groupStats(stats)
	habitsByDate := groupHabitEntriesByDate(habits)

	daySchedules := make([]entity.DaySchedule, 0, len(schedules)+len(slots))

	for _, sch := range schedules {
		if !timeutil.EqualDate(sch.ScheduledDate, dateNorm) {
			continue
		}

		paused := pauseSet[timeutil.FormatDate(sch.ScheduledDate)]
		status := entity.PersonalDayStatus(sch.Status, sch.ScheduledDate, today, paused)

		startPos := sch.StartPosition
		endPos := sch.EndPosition
		verseCount, estimated := verseSpan(startPos.Surah, startPos.Verse, endPos.Surah, endPos.Verse)
		juz := entity.JuzLabelFor(startPos.Surah, startPos.Verse)

		var prayerWindow *string
		if sch.FirstStartedAt != nil {
			pw := timeutil.PrayerWindowKey(*sch.FirstStartedAt, loc)
			prayerWindow = &pw
		}

		var startedAt, endedAt *string
		if sch.FirstStartedAt != nil {
			s := sch.FirstStartedAt.Format(time.RFC3339)
			startedAt = &s
		}
		if sch.LastEndedAt != nil {
			s := sch.LastEndedAt.Format(time.RFC3339)
			endedAt = &s
		}

		readingDuration := entity.NewDuration(sch.TotalDurationSeconds)

		var resumeFrom *entity.Position
		if sch.LastEndedAt != nil && status != "completed" {
			// ponytail: resume bisa lebih tepat dari end_position sesi terakhir,
			// tapi data reading_sessions.end_position belum dijoin — cukup pakai nil untuk v1.
		}

		planName := ""
		if plan != nil {
			planName = plan.Name
		}

		title := fmt.Sprintf("Hal. %d–%d", startPos.Page, endPos.Page)
		subtitle := formatSubtitle(startPos, endPos, juz)

		daySchedules = append(daySchedules, entity.DaySchedule{
			ID:               sch.ID,
			System:           "personalPlan",
			SourceID:         sch.PlanID,
			SourceName:       planName,
			Title:            title,
			Subtitle:         subtitle,
			Status:           status,
			DayNumber:        sch.DayNumber,
			StartTime:        nil,
			EndTime:          nil,
			PrayerWindow:     prayerWindow,
			StartedAt:        startedAt,
			EndedAt:          endedAt,
			CompletedAt:      endedAt,
			Start:            startPos,
			End:              endPos,
			VerseCount:       verseCount,
			EstimatedReading: estimated,
			ReadingDuration:  readingDuration,
			Juz:              juz,
			IsMine:           true,
			IsOpenForRelay:   false,
			IsOverdue:        false,
			Member:           nil,
			ResumeFrom:       resumeFrom,
			DeepLink:         entity.DeepLink{Kind: "personalSchedule", ScheduleID: sch.ID},
		})
	}

	for _, slot := range slots {
		if !timeutil.EqualDate(slot.ScheduledDate, dateNorm) {
			continue
		}

		if !slot.ShouldEmit(userID) {
			continue
		}

		gi := groupMap[slot.GroupID]
		isStarted := gi != nil && gi.IsStarted
		slotsForDay := filterSlotsByDate(slots, slot.ScheduledDate)
		groupStatus := entity.GroupDayStatus(isStarted, slotsForDay, slot.ScheduledDate, today)
		_ = groupStatus

		startPos := quranpkg.NewPosition(slot.StartSurah, slot.StartAyah)
		endPos := quranpkg.NewPosition(slot.EndSurah, slot.EndAyah)
		verseCount, estimated := verseSpan(slot.StartSurah, slot.StartAyah, slot.EndSurah, slot.EndAyah)
		juz := entity.JuzLabelFor(slot.StartSurah, slot.StartAyah)

		isMine := slot.AssigneeID != nil && *slot.AssigneeID == userID
		isOverdue := slot.ScheduledDate.Before(today) && slot.Status != "done"

		slotStatus := slot.Status
		if !isStarted {
			slotStatus = "paused"
		}

		var startTime, endTime *string
		startTime = slot.SlotStart
		endTime = slot.SlotEnd

		var prayerWindow *string
		if slot.CompletedAt != nil {
			pw := timeutil.PrayerWindowKey(*slot.CompletedAt, loc)
			prayerWindow = &pw
		} else if slot.SlotStart != nil {
			// ponytail: prayerWindow dari slot_start TIME membutuhkan parse + hari — skip v1.
		}

		var completedAt *string
		if slot.CompletedAt != nil {
			s := slot.CompletedAt.Format(time.RFC3339)
			completedAt = &s
		}

		groupName := ""
		if gi != nil {
			groupName = gi.Name
		}

		title := fmt.Sprintf("Porsi %d", slot.DayNumber)
		subtitle := formatSubtitle(startPos, endPos, juz)

		daySchedules = append(daySchedules, entity.DaySchedule{
			ID:               slot.ID,
			System:           "group",
			SourceID:         slot.GroupID,
			SourceName:       groupName,
			Title:            title,
			Subtitle:         subtitle,
			Status:           slotStatus,
			DayNumber:        slot.DayNumber,
			StartTime:        startTime,
			EndTime:          endTime,
			PrayerWindow:     prayerWindow,
			StartedAt:        nil,
			EndedAt:          nil,
			CompletedAt:      completedAt,
			Start:            startPos,
			End:              endPos,
			VerseCount:       verseCount,
			EstimatedReading: estimated,
			Juz:              juz,
			IsMine:           isMine,
			IsOpenForRelay:   slot.OpenForRelay,
			IsOverdue:        isOverdue,
			Member:           nil,
			ResumeFrom:       nil,
			DeepLink:         entity.DeepLink{Kind: "groupSlot", GroupID: slot.GroupID, SlotID: slot.ID},
		})
	}

	sortDaySchedules(daySchedules)

	counts := buildCounts(daySchedules)

	plans := make([]entity.PlanInfo, 0, len(groupInfos)+1)
	if plan != nil {
		hasSchedules := false
		for _, ds := range daySchedules {
			if ds.System == "personalPlan" && ds.SourceID == plan.ID {
				hasSchedules = true
				break
			}
		}

		planStatus := "upcoming"
		if pauseSet[timeutil.FormatDate(dateNorm)] {
			planStatus = "paused"
		} else if timeutil.EqualDate(dateNorm, today) {
			planStatus = "today"
		} else if dateNorm.Before(today) {
			planStatus = "missed"
		}

		plans = append(plans, entity.PlanInfo{
			System:            "personalPlan",
			SourceID:          plan.ID,
			SourceName:        plan.Name,
			Status:            planStatus,
			HasSchedulesToday: hasSchedules,
		})
	}

	for _, gi := range groupInfos {
		plans = append(plans, entity.PlanInfo{
			System:            "group",
			SourceID:          gi.GroupID,
			SourceName:        gi.Name,
			Status:            groupDayStatusFromInfo(gi, dateNorm, today),
			HasSchedulesToday: hasGroupSchedules(daySchedules, gi.GroupID),
		})
	}

	totals := buildTotals(statsByDate, dateNorm)

	var groupInfo *entity.GroupInfo
	if len(groupInfos) > 0 {
		gi := groupInfos[0]
		groupInfo = &entity.GroupInfo{
			GroupID:          gi.GroupID,
			MemberCount:      gi.MemberCount,
			DailyTargetPages: gi.DailyTargetPages(),
		}
	}

	weekStart, _ := timeutil.WeekRangeFor(dateNorm)

	return entity.DayResponse{
		Date:      timeutil.FormatDate(dateNorm),
		WeekStart: timeutil.FormatDate(weekStart),
		Timezone:  loc.String(),
		Schedules: daySchedules,
		Habits:    buildHabitItems(habitsByDate[timeutil.FormatDate(dateNorm)], today),
		Counts:    counts,
		GroupInfo: groupInfo,
		Plans:     plans,
		Totals:    totals,
	}, nil
}

func (s *Service) fetchAll(ctx context.Context, userID string, from, to time.Time, tz string) (
	*entity.ActivePlan,
	[]entity.PersonalSchedule,
	[]entity.GroupSlot,
	[]entity.PauseRange,
	[]entity.DailyStatRow,
	[]entity.HabitEntryRow,
	[]entity.GroupInfoRow,
	error,
) {
	plan, err := s.source.FindActivePlan(ctx, userID)
	if err != nil {
		return nil, nil, nil, nil, nil, nil, nil, err
	}

	schedules, err := s.source.ListPersonalSchedules(ctx, userID, from, to)
	if err != nil {
		return nil, nil, nil, nil, nil, nil, nil, err
	}

	slots, err := s.source.ListGroupSlots(ctx, userID, from, to)
	if err != nil {
		return nil, nil, nil, nil, nil, nil, nil, err
	}

	pauses, err := s.source.ListPauses(ctx, userID, from, to)
	if err != nil {
		return nil, nil, nil, nil, nil, nil, nil, err
	}

	stats, err := s.source.ListDailyStats(ctx, userID, from, to)
	if err != nil {
		return nil, nil, nil, nil, nil, nil, nil, err
	}

	habits, err := s.source.ListHabitEntries(ctx, userID, from, to, tz)
	if err != nil {
		return nil, nil, nil, nil, nil, nil, nil, err
	}

	groupInfos, err := s.source.ListGroupInfos(ctx, userID)
	if err != nil {
		return nil, nil, nil, nil, nil, nil, nil, err
	}

	return plan, schedules, slots, pauses, stats, habits, groupInfos, nil
}

func buildPauseSet(pauses []entity.PauseRange, from, to time.Time) map[string]bool {
	set := make(map[string]bool)
	for _, p := range pauses {
		d := p.StartDate
		for !d.After(p.EndDate) && !d.After(to) {
			if !d.Before(from) {
				set[timeutil.FormatDate(d)] = true
			}
			d = d.AddDate(0, 0, 1)
		}
	}
	return set
}

func buildGroupMap(infos []entity.GroupInfoRow) map[string]*entity.GroupInfoRow {
	m := make(map[string]*entity.GroupInfoRow, len(infos))
	for i := range infos {
		m[infos[i].GroupID] = &infos[i]
	}
	return m
}

type dateStats struct {
	seconds     int
	pages       int
	isTargetMet bool
}

func groupStats(stats []entity.DailyStatRow) map[string]dateStats {
	m := make(map[string]dateStats)
	for _, s := range stats {
		key := timeutil.FormatDate(s.ActivityDate)
		ds := m[key]
		ds.seconds += s.TotalDurationSeconds
		ds.pages += s.TotalPagesRead
		if s.Scope == "personal" {
			ds.isTargetMet = ds.isTargetMet || s.IsTargetMet
		}
		m[key] = ds
	}
	return m
}

func buildTotals(statsByDate map[string]dateStats, date time.Time) entity.DayTotals {
	key := timeutil.FormatDate(date)
	ds := statsByDate[key]
	return entity.NewDayTotals(ds.seconds, ds.pages, ds.isTargetMet)
}

func buildCounts(schedules []entity.DaySchedule) entity.Counts {
	c := entity.Counts{Total: len(schedules)}
	for _, s := range schedules {
		switch s.Status {
		case "completed", "done":
			c.Completed++
		case "missed":
			c.Missed++
		}
	}
	c.Remaining = c.Total - c.Completed - c.Missed
	return c
}

func filterSlotsByDate(slots []entity.GroupSlot, date time.Time) []entity.GroupSlot {
	var result []entity.GroupSlot
	for _, s := range slots {
		if timeutil.EqualDate(s.ScheduledDate, date) {
			result = append(result, s)
		}
	}
	return result
}

// groupSlotsByDate buckets group slots by their local date once, so a per-day
// build can look them up in O(1) instead of scanning the whole slice for each
// day and each slot. FormatDate keys by DateOnly, matching EqualDate.
func groupSlotsByDate(slots []entity.GroupSlot) map[string][]entity.GroupSlot {
	byDate := make(map[string][]entity.GroupSlot, len(slots))

	for _, s := range slots {
		key := timeutil.FormatDate(s.ScheduledDate)
		byDate[key] = append(byDate[key], s)
	}

	return byDate
}

// groupSchedulesByDate buckets personal schedules by their local date once, the
// same way groupSlotsByDate does for slots.
func groupSchedulesByDate(schedules []entity.PersonalSchedule) map[string][]entity.PersonalSchedule {
	byDate := make(map[string][]entity.PersonalSchedule, len(schedules))

	for _, s := range schedules {
		key := timeutil.FormatDate(s.ScheduledDate)
		byDate[key] = append(byDate[key], s)
	}

	return byDate
}

// groupHabitEntriesByDate buckets habit rows by their local date once, so day and
// month loops read O(1) instead of scanning the whole slice per date. The done
// flag is already decided in SQL; Go only formats.
func groupHabitEntriesByDate(entries []entity.HabitEntryRow) map[string][]entity.HabitEntryRow {
	byDate := make(map[string][]entity.HabitEntryRow, len(entries))

	for _, e := range entries {
		key := timeutil.FormatDate(e.EntryDate)
		byDate[key] = append(byDate[key], e)
	}

	return byDate
}

// buildHabitItems maps source rows to the wire shape. Every active habit yields
// a row from its creation date onward. A date before today that did not meet the
// target is "missed"; today/future untouched is "pending", partial is
// "inProgress", and a met target is "done".
func buildHabitItems(entries []entity.HabitEntryRow, today time.Time) []entity.HabitItem {
	items := make([]entity.HabitItem, 0, len(entries))
	for _, e := range entries {
		status := "pending"
		switch {
		case e.IsDone:
			status = "done"
		case e.EntryDate.Before(today):
			status = "missed"
		case e.Value > 0:
			status = "inProgress"
		}
		items = append(items, entity.HabitItem{
			ID:      e.HabitID,
			Title:   e.Title,
			IconKey: e.IconKey,
			Mode:    e.Mode,
			Value:   e.Value,
			Target:  e.Target,
			Status:  status,
		})
	}
	return items
}

func formatSubtitle(start, end entity.Position, juz *entity.JuzLabel) string {
	sub := fmt.Sprintf("QS. %s: %d–%d", start.SurahNameID, start.Verse, end.Verse)
	if start.Surah != end.Surah {
		sub = fmt.Sprintf("QS. %s: %d – %s: %d", start.SurahNameID, start.Verse, end.SurahNameID, end.Verse)
	}
	if juz != nil {
		sub += fmt.Sprintf(" · %s", juz.Label)
	}
	return sub
}

func groupDayStatusFromInfo(gi entity.GroupInfoRow, date, today time.Time) string {
	if !gi.IsStarted {
		return "paused"
	}
	if date.Before(today) {
		return "missed"
	}
	if timeutil.EqualDate(date, today) {
		return "today"
	}
	return "upcoming"
}

func hasGroupSchedules(schedules []entity.DaySchedule, groupID string) bool {
	for _, s := range schedules {
		if s.System == "group" && s.SourceID == groupID {
			return true
		}
	}
	return false
}

// verseSpan menghitung jumlah ayat dan estimasi waktu baca satu rentang.
func verseSpan(startSurah, startAyah, endSurah, endAyah int) (count int, estimated string) {
	count = quranpkg.VersesBetween(startSurah, startAyah, endSurah, endAyah)
	estimated = quranpkg.EstimatedReading(count)
	return
}

// sortDaySchedules menerapkan urutan deterministik §6.1: yang punya jam lebih
// dulu (naik), lalu personal menurut startedAt, lalu sourceId + id naik.
func sortDaySchedules(items []entity.DaySchedule) {
	sort.SliceStable(items, func(i, j int) bool {
		si, sj := items[i], items[j]

		ti := si.StartTime
		tj := sj.StartTime
		if (ti != nil) != (tj != nil) {
			return ti != nil
		}
		if ti != nil && tj != nil && *ti != *tj {
			return *ti < *tj
		}

		ai := si.StartedAt
		aj := sj.StartedAt
		if (ai != nil) != (aj != nil) {
			return ai != nil
		}
		if ai != nil && aj != nil && *ai != *aj {
			return *ai < *aj
		}

		if si.SourceID != sj.SourceID {
			return si.SourceID < sj.SourceID
		}
		return si.ID < sj.ID
	})
}
