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
	quranpkg "qurafy-services/pkg/quran"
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

	scopes, err := s.weekScopes(ctx, userID, weekStart, weekEnd)
	if err != nil {
		return entity.WeeklyRecap{}, err
	}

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

		personalDiscarded := false
		if st, ok := personalByDate[dateStr]; ok {
			personalSeconds = st.DurationSeconds
			personalPages = st.PagesRead
			isTargetMet = st.IsTargetMet

			if !readingReachedThreshold(st.DurationSeconds) {
				personalSeconds, personalPages = 0, 0
				isTargetMet = false
				personalDiscarded = true
			}
		}

		groupDiscarded := false
		if st, ok := groupByDate[dateStr]; ok {
			groupSeconds = st.DurationSeconds
			groupPages = st.PagesRead

			if !readingReachedThreshold(st.DurationSeconds) {
				groupSeconds, groupPages = 0, 0
				groupDiscarded = true
			}
		}

		// Status diperiksa PER SCOPE: hari baru "completed" kalau setiap scope
		// yang punya aktivitas memenuhi ambang. User yang hanya membaca personal
		// (atau hanya grup) tetap bisa completed; yang membaca keduanya harus
		// memenuhi keduanya. isTargetMet tetap disiplin personal.
		status, hasActivity, completed := resolveDailyStatus(
			day, today, pauseRanges,
			personalSeconds, personalPages, groupSeconds, groupPages,
		)

		recap := entity.DailyRecap{
			Date:        dateStr,
			DayName:     dayNames[i],
			Status:      status,
			IsTargetMet: isTargetMet,
		}

		plan := scopes.personal[dateStr]

		recap.Schedules = buildSchedules(dayScope{
			plan:            plan,
			personalSeconds: personalSeconds,
			personalPages:   personalPages,
			personalDropped: personalDiscarded,
			group:           scopes.group[dateStr],
			groupSeconds:    groupSeconds,
			groupPages:      groupPages,
			groupDropped:    groupDiscarded,
		})

		if plan != nil {
			dominantPlan.Observe(*plan)
		}

		result.DailyBreakdown[i] = recap

		totalPersonalSeconds += personalSeconds
		totalGroupSeconds += groupSeconds
		totalPersonalPages += personalPages
		totalGroupPages += groupPages

		// ActiveDays menghitung hari yang benar-benar ada bacaan (termasuk yang
		// belum memenuhi ambang), karena headline "X hari membaca" mengukur
		// keterlibatan, bukan penyelesaian target. CompletedDays terpisah.
		if hasActivity {
			result.ActiveDays++
		}
		if completed {
			result.CompletedDays++
			if isTargetMet {
				result.TargetMetDays++
			}
		}

		switch status {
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

const minReportableReadingSeconds = 60

func readingReachedThreshold(durationSeconds int) bool {
	return durationSeconds >= minReportableReadingSeconds
}

func scopeCompleted(durationSeconds, pagesRead int) bool {
	if durationSeconds <= 0 && pagesRead <= 0 {
		return false
	}

	return durationSeconds >= minReportableReadingSeconds
}

// scopePresent reports whether a scope had any activity, regardless of amount.
func scopePresent(durationSeconds, pagesRead int) bool {
	return durationSeconds > 0 || pagesRead > 0
}

// resolveDailyStatus derives a day's status from BOTH scopes.
//
// Rules (agreed with the client):
//   - completed: every scope that saw activity met the threshold. A day with
//     only personal reading, or only group reading, can be completed on its own;
//     a day with both needs both to qualify.
//   - paused / today / upcoming / missed: unchanged, decided only when the day
//     did not qualify.
//
// hasActivity is true when either scope saw anything. It is what counts as an
// "active day" for the weekly headline, so a 25-second reading still means the
// user opened the app and read — it simply is not "completed".
func resolveDailyStatus(
	day time.Time,
	today time.Time,
	pauseRanges entity.PauseRanges,
	personalSeconds, personalPages, groupSeconds, groupPages int,
) (status string, hasActivity, completed bool) {
	personalDone := scopeCompleted(personalSeconds, personalPages)
	groupDone := scopeCompleted(groupSeconds, groupPages)
	personalSeen := scopePresent(personalSeconds, personalPages)
	groupSeen := scopePresent(groupSeconds, groupPages)

	hasActivity = personalSeen || groupSeen
	completed = (personalSeen || groupSeen) && (!personalSeen || personalDone) && (!groupSeen || groupDone)

	if completed {
		return "completed", true, true
	}
	if hasActivity {
		// Read something, just not enough to count as done. Treated like a day
		// that was touched but not completed: never "missed", and the day's own
		// status stays "today" while it is still today.
		if timeutil.EqualDate(day, today) {
			return "today", true, false
		}
		if timeutil.AfterDate(day, today) {
			return "upcoming", true, false
		}
		if pauseRanges.Covers(day) {
			return "paused", true, false
		}

		return "incomplete", true, false
	}
	if pauseRanges.Covers(day) {
		return "paused", false, false
	}
	if timeutil.EqualDate(day, today) {
		return "today", false, false
	}
	if timeutil.AfterDate(day, today) {
		return "upcoming", false, false
	}

	return "missed", false, false
}

type dayScope struct {
	plan            *entity.RecapSchedule
	personalSeconds int
	personalPages   int
	personalDropped bool
	group           *entity.RecapSchedule
	groupSeconds    int
	groupPages      int
	groupDropped    bool
}

func buildSchedules(scope dayScope) []entity.RecapScheduleEntry {
	personal := buildPersonalSchedule(scope)
	group := buildGroupSchedules(scope)

	entries := make([]entity.RecapScheduleEntry, 0, len(personal)+len(group))
	entries = append(entries, personal...)
	entries = append(entries, group...)

	return entries
}

func buildPersonalSchedule(scope dayScope) []entity.RecapScheduleEntry {
	if scope.personalDropped {
		return nil
	}

	var plan entity.RecapSchedule
	if scope.plan != nil {
		plan = *scope.plan
	}

	entries := foldPersonalSessions(personalSessions(plan.Sessions), scope.plan)

	if len(entries) == 0 {
		// A day with a plan but no reading still describes that plan, so the app
		// can label a missed or upcoming day. A day with stored totals but no
		// plan row falls back to a bare entry carrying just those totals.
		if scope.plan == nil && scope.personalSeconds <= 0 {
			return nil
		}

		entries = append(entries, planEntry(plan, scope.personalSeconds, scope.personalPages))
	}

	if scope.plan != nil {
		entries[0].Reflection = scope.plan.Reflection
	}

	entries[0].PagesRead = scope.personalPages

	return entries
}

// buildGroupSchedules builds the day's single group entry from its stored total.
//
// Only sessions that clear the reporting floor may describe the entry: a day can
// pass the floor on its total while holding a stray 2-second session, and left
// in that session would make the entry report 2s next to a total of 61s.
//
// The duration reported is the day's stored total, not the sum of the sessions
// kept here — the two are written by different paths, and the totals are what
// status, activeDays and the week totals already use.
//
// When no session is left (none stored, or none above the floor) the entry is
// rebuilt from the totals alone: no group name, no surah, sessionCount 0.
func buildGroupSchedules(scope dayScope) []entity.RecapScheduleEntry {
	if scope.groupDropped || scope.groupSeconds <= 0 {
		return nil
	}

	sessions := reportableSessions(scope.group)

	if len(sessions) == 0 {
		return []entity.RecapScheduleEntry{{
			Scope:     entity.RecapSessionScopeGroup,
			Duration:  analyticsentity.NewDuration(scope.groupSeconds),
			PagesRead: scope.groupPages,
		}}
	}

	return []entity.RecapScheduleEntry{{
		Scope:         entity.RecapSessionScopeGroup,
		PlanName:      scope.group.PlanName,
		StartPosition: scope.group.StartPosition,
		EndPosition:   scope.group.EndPosition,
		Duration:      analyticsentity.NewDuration(scope.groupSeconds),
		PagesRead:     scope.groupPages,
		SessionCount:  len(sessions),
		Sessions:      sessions,
	}}
}

// reportableSessions drops sessions that never cleared the reporting floor, so
// an entry's session list can never contradict the day total it summarises.
// Session order is preserved.
func reportableSessions(sched *entity.RecapSchedule) []entity.RecapSession {
	if sched == nil {
		return nil
	}

	kept := make([]entity.RecapSession, 0, len(sched.Sessions))
	for _, session := range sched.Sessions {
		if session.Seconds < minReportableReadingSeconds {
			continue
		}

		kept = append(kept, session)
	}

	return kept
}

// foldPersonalSessions folds the plan's personal sessions into one entry per
// schedule. Group sessions never reach here: weekScopes already collects them
// into the day's single group schedule.
func foldPersonalSessions(sessions []entity.RecapSession, plan *entity.RecapSchedule) []entity.RecapScheduleEntry {
	bySchedule := make(map[string][]entity.RecapSession, len(sessions))
	order := make([]string, 0, len(sessions))

	for _, session := range sessions {
		key := sessionKey(session)

		if _, seen := bySchedule[key]; !seen {
			order = append(order, key)
		}
		bySchedule[key] = append(bySchedule[key], session)
	}

	entries := make([]entity.RecapScheduleEntry, 0, len(order))
	for _, key := range order {
		folded := bySchedule[key]

		seconds := 0
		for _, session := range folded {
			seconds += session.Seconds
		}

		entry := entity.RecapScheduleEntry{
			Scope:        entity.RecapSessionScopePersonal,
			Duration:     analyticsentity.NewDuration(seconds),
			SessionCount: len(folded),
			Sessions:     folded,
		}

		if plan != nil {
			entry.PlanName = plan.PlanName
			entry.DayNumber = plan.DayNumber
			entry.TotalDays = plan.TotalDays
			entry.StartPosition = plan.StartPosition
			entry.EndPosition = plan.EndPosition
		}

		entries = append(entries, entry)
	}

	return entries
}

func personalSessions(sessions []entity.RecapSession) []entity.RecapSession {
	picked := make([]entity.RecapSession, 0, len(sessions))

	for _, session := range sessions {
		if scopeOf(session) == entity.RecapSessionScopePersonal {
			picked = append(picked, session)
		}
	}

	return picked
}

func sessionKey(session entity.RecapSession) string {
	if session.ScheduleID != "" {
		return session.ScheduleID
	}

	return session.GroupName
}

func planEntry(plan entity.RecapSchedule, seconds, pages int) entity.RecapScheduleEntry {
	return entity.RecapScheduleEntry{
		Scope:         entity.RecapSessionScopePersonal,
		PlanName:      plan.PlanName,
		DayNumber:     plan.DayNumber,
		TotalDays:     plan.TotalDays,
		StartPosition: plan.StartPosition,
		EndPosition:   plan.EndPosition,
		Duration:      analyticsentity.NewDuration(seconds),
		PagesRead:     pages,
	}
}

func scopeOf(session entity.RecapSession) string {
	if session.Scope == "" {
		return entity.RecapSessionScopePersonal
	}

	return session.Scope
}

// groupSlotPosition builds a position from a relay slot's verse range. Page and
// juz are unknown to the slot, so they stay zero; the client shows the surah and
// verse it was assigned.
func groupSlotPosition(surah, ayah *int) *entity.RecapPosition {
	if surah == nil {
		return nil
	}

	verse := 1
	if ayah != nil {
		verse = *ayah
	}

	// A relay slot stores only surah/ayah, so page, juz and both surah names are
	// completed from quran metadata. That keeps the shape identical to every
	// other position in the recap instead of sending zeros.
	position := quranpkg.NewPosition(*surah, verse)

	return &position
}

func weekLabel(start, end time.Time) string {
	abbr := []string{"", "Jan", "Feb", "Mar", "Apr", "Mei", "Jun", "Jul", "Agu", "Sep", "Okt", "Nov", "Des"}
	if start.Month() == end.Month() {
		return fmt.Sprintf("%d - %d %s %d", start.Day(), end.Day(), abbr[end.Month()], end.Year())
	}
	return fmt.Sprintf("%d %s - %d %s %d", start.Day(), abbr[start.Month()], end.Day(), abbr[end.Month()], end.Year())
}

type weekScopeIndex struct {
	personal map[string]*entity.RecapSchedule
	group    map[string]*entity.RecapSchedule
}

// weekScopes splits the week's schedule rows into the two scopes the recap
// reports. Each day ends up with at most one personal schedule and one group
// schedule, whatever the rows looked like.
//
// A row describes a personal plan day whenever it actually is one — it names a
// plan and a range. Only a row that is nothing but a vehicle for group sessions
// is skipped: keeping it would emit a personal entry with zero duration for a
// plan day the reader never had. A real plan row with no sessions must survive,
// because the recap labels the day missed/upcoming from it.
func (s *Service) weekScopes(ctx context.Context, userID string, weekStart, weekEnd time.Time) (weekScopeIndex, error) {
	if s.schedules == nil {
		return weekScopeIndex{}, nil
	}

	schedules, err := s.schedules.FindSchedulesForRecap(ctx, userID, weekStart, weekEnd)
	if err != nil {
		return weekScopeIndex{}, err
	}

	scopes := weekScopeIndex{
		personal: make(map[string]*entity.RecapSchedule, len(schedules)),
		group:    make(map[string]*entity.RecapSchedule, len(schedules)),
	}

	for _, sched := range schedules {
		sched := sched
		key := timeutil.FormatDate(sched.Date)

		var personalSessions []entity.RecapSession

		for _, session := range sched.Sessions {
			if session.Scope == entity.RecapSessionScopeGroup {
				scopes.group[key] = appendGroupSession(scopes.group[key], session, sched.Date)

				continue
			}

			personalSessions = append(personalSessions, session)
		}

		describesPlan := sched.PlanName != "" || sched.TotalDays > 0 || sched.StartPosition != nil
		if len(personalSessions) == 0 && !describesPlan {
			continue
		}

		if existing, ok := scopes.personal[key]; ok && existing.DayNumber <= sched.DayNumber {
			continue
		}

		sched.Sessions = personalSessions
		scopes.personal[key] = &sched
	}

	return scopes, nil
}

// appendGroupSession collects every group session of a day into ONE schedule,
// however many relay slots the reader held that day. The day therefore always
// yields a single group entry whose Sessions list every relay in order: two
// sessions from the first relay followed by one from the second.
//
// The schedule is described by the FIRST relay seen — its group, day number,
// surah and range — because a second relay on the same day would otherwise need
// its own entry, which the response deliberately does not have. The first
// relay's range is the honest label for a single entry: it is where the day's
// group reading began.
//
// TotalDays, Reflection and PlanOrder belong to a khatam plan and are left zero.
func appendGroupSession(
	existing *entity.RecapSchedule,
	session entity.RecapSession,
	date time.Time,
) *entity.RecapSchedule {
	if existing == nil {
		return &entity.RecapSchedule{
			Date:          date,
			DayNumber:     session.ScheduleDayNumber,
			PlanName:      session.GroupName,
			StartPosition: groupSlotPosition(session.SlotStartSurah, session.SlotStartAyah),
			EndPosition:   groupSlotPosition(session.SlotEndSurah, session.SlotEndAyah),
			Sessions:      []entity.RecapSession{session},
		}
	}

	existing.Sessions = append(existing.Sessions, session)

	return existing
}
