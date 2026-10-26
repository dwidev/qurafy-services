package usecase

import (
	"context"
	"fmt"
	"strings"
	"time"

	analyticsentity "qurafy-services/internal/analytics/entity"
	"qurafy-services/internal/recap/entity"
	"qurafy-services/pkg/apperror"
	"qurafy-services/pkg/entitlement"
	"qurafy-services/pkg/timeutil"
)

// GetWeeklyRecap returns the on-demand in-app recap for the week beginning at
// weekStart (must be the Monday local date). It reads the preceding week's
// stats from user_daily_reading_stats via a single ranged query and produces
// a paused-aware breakdown per day.
// ponytail: if push-on-Monday or "seen" achievements arrive, dedup needs
//   weekly_recap_records (UNIQUE user_id, week_start); this read-model stays.

var dayNames = []string{"Sen", "Sel", "Rab", "Kam", "Jum", "Sab", "Min"}

func (s *Service) GetWeeklyRecap(ctx context.Context, userID string, weekStartRaw string) (entity.WeeklyRecap, error) {
	if strings.TrimSpace(userID) == "" {
		return entity.WeeklyRecap{}, apperror.ErrUnauthorized
	}

	tier, err := s.tierFor(ctx, userID)
	if err != nil {
		return entity.WeeklyRecap{}, err
	}
	if tier != entitlement.TierPro {
		return entity.WeeklyRecap{}, apperror.ErrWeeklyRecapProRequired
	}

	return s.buildWeeklyRecap(ctx, userID, weekStartRaw)
}

// WeeklyRecapForPro builds the recap for a reader whose Pro tier has already
// been established by the caller. It is the fan-out path's entry point: the
// notification domain gates on tier once before emitting, so re-reading the tier
// here would be a redundant point-read. It must never be exposed over HTTP,
// where the tier check is the only guard.
func (s *Service) WeeklyRecapForPro(ctx context.Context, userID string, weekStartRaw string) (entity.WeeklyRecap, error) {
	if strings.TrimSpace(userID) == "" {
		return entity.WeeklyRecap{}, apperror.ErrUnauthorized
	}

	return s.buildWeeklyRecap(ctx, userID, weekStartRaw)
}

func (s *Service) buildWeeklyRecap(ctx context.Context, userID string, weekStartRaw string) (entity.WeeklyRecap, error) {
	weekStart, err := timeutil.ParseDate(strings.TrimSpace(weekStartRaw))
	if err != nil {
		return entity.WeeklyRecap{}, apperror.WithMessage(
			apperror.ErrInvalidRequest,
			"weekStart must be a valid date (YYYY-MM-DD)",
		)
	}

	if weekStart.Weekday() != time.Monday {
		return entity.WeeklyRecap{}, apperror.WithMessage(
			apperror.ErrInvalidRequest,
			"weekStart must be a Monday",
		)
	}

	today := timeutil.Today(ctx)
	if timeutil.AfterDate(weekStart, today) {
		return entity.WeeklyRecap{}, apperror.WithMessage(
			apperror.ErrInvalidRequest,
			"weekStart cannot be in the future",
		)
	}

	weekEnd := weekStart.AddDate(0, 0, 6)
	pauseRanges := s.pauseRanges(ctx, userID)

	if s.repo == nil {
		return entity.WeeklyRecap{}, apperror.ErrInternal
	}

	stats, err := s.repo.FindDailyStatsRange(ctx, userID, weekStart, weekEnd)
	if err != nil {
		return entity.WeeklyRecap{}, err
	}

	// Satu tanggal bisa punya DUA baris: satu personal, satu grup. Keduanya
	// disimpan terpisah, persis seperti analytics computeWeeklyOverview —
	// menaruhnya di map per tanggal akan membuat salah satunya menimpa yang lain
	// dan hari itu kehilangan durasi scope lainnya.
	personalByDate := make(map[string]entity.DailyStat, len(stats))
	groupByDate := make(map[string]entity.DailyStat, len(stats))
	for _, st := range stats {
		key := timeutil.FormatDate(st.Date)
		if st.Scope == entity.ScopeGroup {
			groupByDate[key] = st
		} else {
			personalByDate[key] = st
		}
	}

	scheduleByDate := s.scheduleByDate(ctx, userID, weekStart, weekEnd)

	result := entity.WeeklyRecap{
		WeekStart:      weekStart.Format(timeutil.DateFormat),
		WeekEnd:        weekEnd.Format(timeutil.DateFormat),
		WeekLabel:      weekLabel(weekStart, weekEnd),
		DailyBreakdown: make([]entity.DailyRecap, 7),
	}

	totalPersonalSeconds := 0
	totalGroupSeconds := 0
	totalPersonalPages := 0
	totalGroupPages := 0

	var dominantPlan dominantPlanPicker

	for i := range 7 {
		day := weekStart.AddDate(0, 0, i)
		dateStr := day.Format(timeutil.DateFormat)

		personalSeconds := 0
		personalPages := 0
		groupSeconds := 0
		groupPages := 0
		isTargetMet := false

		if st, ok := personalByDate[dateStr]; ok {
			personalSeconds = st.DurationSeconds
			personalPages = st.PagesRead
			isTargetMet = st.IsTargetMet
		}
		if st, ok := groupByDate[dateStr]; ok {
			groupSeconds = st.DurationSeconds
			groupPages = st.PagesRead
		}

		// Status & target mengikuti disiplin PRIBADI, sama seperti analytics yang
		// hanya menandai IsTargetMet dari segmen personal. Bacaan grup tetap
		// dihitung sebagai aktivitas supaya hari yang hanya-baca-grup tidak
		// terbaca "missed".
		durationSeconds := personalSeconds + groupSeconds
		pagesRead := personalPages + groupPages

		status := resolveDailyStatus(day, today, pauseRanges, durationSeconds, pagesRead)

		recap := entity.DailyRecap{
			Date:           dateStr,
			DayName:        dayNames[i],
			Status:         status,
			Duration:       analyticsentity.NewDuration(personalSeconds),
			GroupDuration:  analyticsentity.NewDuration(groupSeconds),
			PagesRead:      personalPages,
			GroupPagesRead: groupPages,
			IsTargetMet:    isTargetMet,
		}

		if sched, ok := scheduleByDate[dateStr]; ok {
			recap.PlanName = sched.PlanName
			recap.DayNumber = sched.DayNumber
			recap.TotalDays = sched.TotalDays
			recap.SurahNameID = sched.SurahNameID
			recap.SurahNameArabic = sched.SurahNameArabic
			recap.StartPosition = sched.StartPosition
			recap.EndPosition = sched.EndPosition
			recap.Sessions = sched.Sessions
			recap.Reflection = sched.Reflection

			dominantPlan.Observe(sched)
		}

		result.DailyBreakdown[i] = recap

		totalPersonalSeconds += personalSeconds
		totalGroupSeconds += groupSeconds
		totalPersonalPages += personalPages
		totalGroupPages += groupPages

		switch status {
		case "completed":
			result.ActiveDays++
			if isTargetMet {
				result.TargetMetDays++
			}
		case "paused":
			result.PausedDays++
		case "missed":
			result.MissedDays++
		}
	}

	// Total gabungan dijumlah dalam DETIK lalu dibulatkan sekali, sehingga
	// TotalPersonalReading + TotalGroupReading selalu sama persis dengan
	// TotalReading — menjumlahkan menit yang sudah dibulatkan tidak.
	result.TotalReading = analyticsentity.NewDuration(totalPersonalSeconds + totalGroupSeconds)
	result.TotalPersonalReading = analyticsentity.NewDuration(totalPersonalSeconds)
	result.TotalGroupReading = analyticsentity.NewDuration(totalGroupSeconds)
	result.TotalPagesRead = totalPersonalPages + totalGroupPages
	result.TotalPersonalPages = totalPersonalPages
	result.TotalGroupPages = totalGroupPages
	result.IsEmpty = result.ActiveDays == 0
	result.PlanName = dominantPlan.Name()

	return result, nil
}

// dominantPlanPicker chooses the plan that names the week. A week can straddle
// two plans — one khatam ends Thursday, the next starts Friday — so the winner is
// the plan covering the most days, with the older plan taking a tie. Empty plan
// names are skipped: a nameless plan must not blank out the week's label.
type dominantPlanPicker struct {
	name  string
	days  int
	order int
	set   bool
}

func (p *dominantPlanPicker) Observe(sched entity.RecapSchedule) {
	if strings.TrimSpace(sched.PlanName) == "" {
		return
	}

	if p.set && sched.PlanName == p.name {
		p.days++

		return
	}

	// A plan the picker has not seen yet: it wins when it covers more days than
	// the incumbent, or the same days while being the older plan.
	if p.set && p.days > 1 {
		return
	}

	if p.set && sched.PlanOrder >= p.order {
		return
	}

	p.name = sched.PlanName
	p.days = 1
	p.order = sched.PlanOrder
	p.set = true
}

func (p *dominantPlanPicker) Name() string {
	return p.name
}

func resolveDailyStatus(
	day time.Time,
	today time.Time,
	pauseRanges entity.PauseRanges,
	durationSeconds, pagesRead int,
) string {
	if durationSeconds > 0 || pagesRead > 0 {
		return "completed"
	}
	if pauseRanges.Covers(day) {
		return "paused"
	}
	if timeutil.EqualDate(day, today) {
		return "today"
	}
	if timeutil.AfterDate(day, today) {
		return "upcoming"
	}
	return "missed"
}

func weekLabel(start, end time.Time) string {
	abbr := []string{"", "Jan", "Feb", "Mar", "Apr", "Mei", "Jun", "Jul", "Agu", "Sep", "Okt", "Nov", "Des"}
	if start.Month() == end.Month() {
		return fmt.Sprintf("%d - %d %s %d", start.Day(), end.Day(), abbr[end.Month()], end.Year())
	}
	return fmt.Sprintf("%d %s - %d %s %d", start.Day(), abbr[start.Month()], end.Day(), abbr[end.Month()], end.Year())
}

// scheduleByDate loads the week's schedules once and indexes them by local date.
// When more than one schedule lands on the same date, the lowest day number wins
// so the recap is deterministic. A reader error degrades to an empty map: the
// plan/surah/reflection enrichment is best-effort and must not fail the recap.
func (s *Service) scheduleByDate(ctx context.Context, userID string, weekStart, weekEnd time.Time) map[string]entity.RecapSchedule {
	if s.schedules == nil {
		return nil
	}

	schedules, err := s.schedules.FindSchedulesForRecap(ctx, userID, weekStart, weekEnd)
	if err != nil {
		return nil
	}

	byDate := make(map[string]entity.RecapSchedule, len(schedules))
	for _, sched := range schedules {
		key := timeutil.FormatDate(sched.Date)
		if existing, ok := byDate[key]; ok && existing.DayNumber <= sched.DayNumber {
			continue
		}
		byDate[key] = sched
	}

	return byDate
}
