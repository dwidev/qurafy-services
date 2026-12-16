package usecase

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"strings"
	"time"

	"qurafy-services/internal/analytics/entity"
	"qurafy-services/pkg/apperror"
	"qurafy-services/pkg/entitlement"
	"qurafy-services/pkg/timeutil"
)

const (
	defaultDays        = 35
	minDays            = 7
	maxDays            = 90
	defaultRecentLimit = 5
	// defaultDailyTargetMinutes is the analytics target when the reader never
	// set one, matching the behaviour before the setting existed.
	defaultDailyTargetMinutes = 20
	minRecentLimit            = 1
	maxRecentLimit            = 20
	maxWeekOffset             = 260
	cacheTTL                  = 1 * time.Hour
	// analyticsCachePrefix adalah satu-satunya sumber kebenaran bentuk key cache
	// analytics. Writer (GetAnalytics) dan semua invalidator (GlobalCachePattern
	// serta domain khatam) wajib merujuk konstanta ini, supaya mengganti skema
	// key tidak diam-diam membuat invalidasi berhenti bekerja.
	analyticsCachePrefix = "analytics"
)

// AnalyticsCachePrefix mengembalikan prefix key cache analytics yang dipakai
// bersama lintas domain. Domain lain memberantas cache lewat
// GlobalCachePattern(userID), bukan dengan menulis ulang string key di sini.
func AnalyticsCachePrefix() string {
	return analyticsCachePrefix
}

type AnalyticsParams struct {
	Month       int
	Year        int
	WeekOffset  int
	Days        int
	RecentLimit int
	// Period scopes speedInsight.timeDistribution/primeTimeWindow (and the
	// average minutes per page) to one range: "week", "month", "year" or "all".
	// Empty keeps the legacy behaviour — the insight folds the whole dailyStats
	// window — so older clients are untouched.
	Period string
}

// periodWeek, periodMonth, periodYear and periodAll are the accepted values of
// AnalyticsParams.Period.
const (
	periodWeek  = "week"
	periodMonth = "month"
	periodYear  = "year"
	periodAll   = "all"
)

func (s *Service) GetAnalytics(ctx context.Context, userID string, params AnalyticsParams) (entity.AnalyticsData, error) {
	if userID == "" {
		return entity.AnalyticsData{}, apperror.ErrUnauthorized
	}

	// Gate: the historical retrospective is a Pro feature. The daily progress
	// endpoints (/plans/active, /plans/:id/overview) live in khatam and stay free.
	tier, err := s.tierFor(ctx, userID)
	if err != nil {
		return entity.AnalyticsData{}, err
	}
	if tier != entitlement.TierPro {
		return entity.AnalyticsData{}, apperror.ErrAnalyticsProRequired
	}

	today := timeutil.Today(ctx)
	targetMonth := params.Month
	if targetMonth < 1 || targetMonth > 12 {
		targetMonth = int(today.Month())
	}

	targetYear := params.Year
	if targetYear <= 0 {
		targetYear = today.Year()
	}
	// Tab tahun menjanjikan 12 bucket untuk tahun kalender yang sudah berjalan,
	// jadi tahun masa depan ditolak alih-alih dirender sebagai 12 bulan kosong.
	// Tahun lampau tetap boleh (retrospektif Pro).
	if params.Period == periodYear && targetYear > today.Year() {
		return entity.AnalyticsData{}, apperror.WithMessage(
			apperror.ErrInvalidRequest,
			"year cannot be in the future",
		)
	}

	days := params.Days
	if days <= 0 {
		days = defaultDays
	}
	if days < minDays {
		days = minDays
	}
	if days > maxDays {
		days = maxDays
	}

	recentLimit := params.RecentLimit
	if recentLimit <= 0 {
		recentLimit = defaultRecentLimit
	}
	if recentLimit < minRecentLimit {
		recentLimit = minRecentLimit
	}
	if recentLimit > maxRecentLimit {
		recentLimit = maxRecentLimit
	}

	// weekOffset navigates the weekly view (and the thisWeek/lastWeek comparison)
	// backwards: 0 = current week, 1 = previous week, and so on. Negative values
	// are clamped to 0 so the parameter can never look into the future.
	weekOffset := params.WeekOffset
	if weekOffset < 0 {
		weekOffset = 0
	}
	if weekOffset > maxWeekOffset {
		weekOffset = maxWeekOffset
	}

	// period memilih tab sekaligus bentuk overview yang dikirim. Nilai kosong
	// atau tak dikenal diperlakukan sebagai "all": itu perilaku paling aman
	// karena tidak mengklaim satu rentang yang tidak diminta klien.
	period := normalizePeriod(params.Period)

	cacheKey := fmt.Sprintf("%s:%s:%s:%d:%d:%d:%d:%d:%s", analyticsCachePrefix, userID, today.Format(timeutil.DateFormat), targetMonth, targetYear, weekOffset, days, recentLimit, period)
	if s.cache != nil {
		if cached, found, err := s.cache.Get(ctx, cacheKey); err == nil && found && cached != "" {
			var data entity.AnalyticsData
			if jsonErr := json.Unmarshal([]byte(cached), &data); jsonErr == nil {
				return data, nil
			}
		}
	}
	targetMinutes := defaultDailyTargetMinutes
	if minutes, found, targetErr := s.repo.FindDailyTargetMinutes(ctx, userID); targetErr != nil {
		return entity.AnalyticsData{}, targetErr
	} else if found {
		targetMinutes = minutes
	}

	monthStart := time.Date(targetYear, time.Month(targetMonth), 1, 0, 0, 0, 0, time.UTC)
	monthEnd := monthStart.AddDate(0, 1, -1)

	// Weekly view follows weekOffset; when weekOffset > 0 the range is the full
	// Monday-Sunday of that past week, otherwise it runs up to today like before.
	thisWeekStart, thisWeekEnd := timeutil.ThisWeekRange(today)
	lastWeekStart, lastWeekEnd := timeutil.LastWeekRange(today)
	if weekOffset > 0 {
		weekStart, weekEnd := timeutil.WeekRangeOffset(today, weekOffset)
		prevStart, prevEnd := timeutil.WeekRangeOffset(today, weekOffset+1)
		thisWeekStart, thisWeekEnd = weekStart, weekEnd
		lastWeekStart, lastWeekEnd = prevStart, prevEnd
	}

	// Monthly comparison follows the selected month. The current month keeps the
	// "1st up to today" shape; a past month is compared as a full month against
	// the full month before it.
	thisMonthStart, thisMonthEnd := timeutil.ThisMonthRange(today)
	lastMonthStart, lastMonthEnd := timeutil.LastMonthRange(today)
	if targetMonth != int(today.Month()) || targetYear != today.Year() {
		thisMonthStart, thisMonthEnd = monthStart, monthEnd
		prevStart, prevEnd := timeutil.MonthRange(monthStart.AddDate(0, -1, 0).Year(), monthStart.AddDate(0, -1, 0).Month())
		lastMonthStart, lastMonthEnd = prevStart, prevEnd
	}

	// Satu rentang per periode: seluruh query dan komputasi memakai rentang ini,
	// sehingga tab yang dipilih tidak pernah membaca atau menghitung periode lain.
	window := resolvePeriodWindow(period, periodWindowInput{
		today:        today,
		year:         targetYear,
		monthStart:   monthStart,
		monthEnd:     monthEnd,
		thisWeekFrom: thisWeekStart,
		thisWeekTo:   thisWeekEnd,
		lastWeekFrom: lastWeekStart,
		days:         days,
	})

	var summary entity.Summary
	if period == periodAll {
		summary, err = s.repo.FindSummary(ctx, userID, today)
	} else {
		summary, err = s.repo.FindSummaryRange(ctx, userID, today, window.insightStart, window.insightEnd)
	}
	if err != nil {
		return entity.AnalyticsData{}, err
	}

	pauseRanges := s.pauseRanges(ctx, userID)
	applyStreakStaleness(&summary, today, s.activePauseRanges(ctx, userID))

	dailyStats, _, err := s.repo.FindDailyStatsRange(ctx, userID, window.queryStart, window.queryEnd)
	if err != nil {
		return entity.AnalyticsData{}, err
	}

	speedInsight, err := s.speedInsightForRange(ctx, userID, window.insightStart, window.insightEnd)
	if err != nil {
		return entity.AnalyticsData{}, err
	}

	result := entity.AnalyticsData{
		Period:       period,
		Range:        entity.Range{Start: window.insightStart.Format(timeutil.DateFormat), End: window.insightEnd.Format(timeutil.DateFormat)},
		Summary:      summary,
		SpeedInsight: speedInsight,
	}

	// Hanya cabang yang dipilih yang di-query dan dihitung. Tab minggu tidak
	// membayar 12 bucket tahunan, dan tab tahun tidak membayar kalender bulanan.
	switch period {
	case periodWeek:
		comparison, cmpErr := s.repo.GetComparison(
			ctx,
			userID,
			thisWeekStart, thisWeekEnd,
			lastWeekStart, lastWeekEnd,
			thisMonthStart, thisMonthEnd,
			lastMonthStart, lastMonthEnd,
		)
		if cmpErr != nil {
			return entity.AnalyticsData{}, cmpErr
		}

		recentSessions, sessErr := s.repo.FindRecentSessions(ctx, userID, recentLimit)
		if sessErr != nil {
			return entity.AnalyticsData{}, sessErr
		}

		weekly := computeWeeklyOverview(thisWeekStart, today, dailyStats, targetMinutes)
		result.Overview = entity.AnalyticsOverview{Type: entity.OverviewWeekly, Weekly: &weekly}
		result.Comparison = &comparison
		result.RecentSessions = recentSessions

	case periodMonth:
		comparison, cmpErr := s.repo.GetComparison(
			ctx,
			userID,
			thisWeekStart, thisWeekEnd,
			lastWeekStart, lastWeekEnd,
			thisMonthStart, thisMonthEnd,
			lastMonthStart, lastMonthEnd,
		)
		if cmpErr != nil {
			return entity.AnalyticsData{}, cmpErr
		}

		monthly := computeMonthlyOverview(monthStart, monthEnd, today, dailyStats, pauseRanges)
		result.Overview = entity.AnalyticsOverview{Type: entity.OverviewMonthly, Monthly: &monthly}
		result.Comparison = &comparison

	case periodYear:
		yearly := computeYearlyOverview(targetYear, today, dailyStats)
		result.Overview = entity.AnalyticsOverview{Type: entity.OverviewYearly, Yearly: &yearly}

	default: // periodAll
		completedPlans, plansErr := s.repo.FindCompletedPlans(ctx, userID)
		if plansErr != nil {
			return entity.AnalyticsData{}, plansErr
		}

		result.Overview = entity.AnalyticsOverview{Type: entity.OverviewAllTime}
		result.CompletedPlans = completedPlans
	}

	if s.cache != nil {
		if marshaled, mErr := json.Marshal(result); mErr == nil {
			_ = s.cache.Set(ctx, cacheKey, string(marshaled), cacheTTL)
		}
	}

	return result, nil
}

// periodWindowInput membawa tanggal yang sudah diresolusi GetAnalytics agar
// resolver rentang tetap fungsi murni dan mudah dites.
type periodWindowInput struct {
	today        time.Time
	year         int
	monthStart   time.Time
	monthEnd     time.Time
	thisWeekFrom time.Time
	thisWeekTo   time.Time
	lastWeekFrom time.Time
	days         int
}

// periodWindow adalah rentang efektif satu periode. queryStart/queryEnd adalah
// jendela yang ditarik dari dailyStats (cukup lebar untuk grafik dan
// perbandingan), sedangkan insightStart/insightEnd adalah rentang yang benar-
// benar diwakili speedInsight — keduanya sering sama, kecuali pada tab minggu
// yang juga perlu minggu sebelumnya untuk delta.
type periodWindow struct {
	queryStart   time.Time
	queryEnd     time.Time
	insightStart time.Time
	insightEnd   time.Time
}

func resolvePeriodWindow(period string, in periodWindowInput) periodWindow {
	switch period {
	case periodWeek:
		// Grafik mingguan butuh minggu berjalan plus minggu sebelumnya untuk
		// delta; insight hanya memakai minggu berjalan.
		queryStart := in.lastWeekFrom
		if in.thisWeekFrom.Before(queryStart) {
			queryStart = in.thisWeekFrom
		}
		return periodWindow{
			queryStart:   queryStart,
			queryEnd:     in.thisWeekTo,
			insightStart: in.thisWeekFrom,
			insightEnd:   in.thisWeekTo,
		}

	case periodMonth:
		queryStart := in.monthStart
		if in.lastWeekFrom.Before(queryStart) {
			queryStart = in.lastWeekFrom
		}
		if in.thisWeekFrom.Before(queryStart) {
			queryStart = in.thisWeekFrom
		}
		return periodWindow{
			queryStart:   queryStart,
			queryEnd:     in.monthEnd,
			insightStart: in.monthStart,
			insightEnd:   in.monthEnd,
		}

	case periodYear:
		start := time.Date(in.year, time.January, 1, 0, 0, 0, 0, time.UTC)
		end := time.Date(in.year, time.December, 31, 0, 0, 0, 0, time.UTC)
		return periodWindow{queryStart: start, queryEnd: end, insightStart: start, insightEnd: end}

	default: // periodAll
		start := time.Date(1, time.January, 1, 0, 0, 0, 0, time.UTC)
		return periodWindow{
			queryStart:   start,
			queryEnd:     in.today,
			insightStart: start,
			insightEnd:   time.Date(9999, time.December, 31, 0, 0, 0, 0, time.UTC),
		}
	}
}

func computeSpeedInsight(totalSeconds, totalPages int, distSeconds entity.TimeDistribution) entity.SpeedInsight {
	avgMinutes := 0.0
	if totalPages > 0 && totalSeconds > 0 {
		avg := (float64(totalSeconds) / 60.0) / float64(totalPages)
		avgMinutes = math.Round(avg*10) / 10
	}

	sumSeconds := distSeconds.Subuh + distSeconds.Dhuha + distSeconds.Dzuhur +
		distSeconds.Ashar + distSeconds.Maghrib + distSeconds.Isya + distSeconds.Night

	pctDist := entity.TimeDistribution{}
	primeKey := "subuh"
	maxSec := -1

	keys := []struct {
		key string
		sec int
		set func(int)
	}{
		{"subuh", distSeconds.Subuh, func(v int) { pctDist.Subuh = v }},
		{"dhuha", distSeconds.Dhuha, func(v int) { pctDist.Dhuha = v }},
		{"dzuhur", distSeconds.Dzuhur, func(v int) { pctDist.Dzuhur = v }},
		{"ashar", distSeconds.Ashar, func(v int) { pctDist.Ashar = v }},
		{"maghrib", distSeconds.Maghrib, func(v int) { pctDist.Maghrib = v }},
		{"isya", distSeconds.Isya, func(v int) { pctDist.Isya = v }},
		{"night", distSeconds.Night, func(v int) { pctDist.Night = v }},
	}

	for _, item := range keys {
		if item.sec > maxSec {
			maxSec = item.sec
			primeKey = item.key
		}
	}

	if sumSeconds > 0 {
		totalPct := 0
		for _, item := range keys {
			pct := int(math.Round(float64(item.sec) * 100.0 / float64(sumSeconds)))
			item.set(pct)
			totalPct += pct
		}

		diff := 100 - totalPct
		if diff != 0 {
			for _, item := range keys {
				if item.key == primeKey {
					item.set(item.sec*100/sumSeconds + diff)
					break
				}
			}
		}
	}

	// No reading in the range: leave the prime window empty rather than naming a
	// default window that never occurred, so a client does not show "Ba'da Subuh"
	// over an empty distribution.
	primeLabel := ""
	if sumSeconds > 0 {
		primeLabel = timeutil.PrayerWindowLabel(primeKey)
	}

	return entity.SpeedInsight{
		AverageMinutesPerPage: avgMinutes,
		PrimeTimeWindow:       primeLabel,
		TimeDistribution:      pctDist,
	}
}

// normalizePeriod maps a raw period query value to one of the accepted periods.
// An unknown or empty value becomes "all", the only period that does not claim a
// range the client never asked for; a typo therefore degrades to a valid tab
// instead of failing the whole payload.
func normalizePeriod(raw string) string {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case periodWeek:
		return periodWeek
	case periodMonth:
		return periodMonth
	case periodYear:
		return periodYear
	default:
		return periodAll
	}
}

// speedInsightForRange reads one indexed aggregate for the given range, so a
// week/month/year/all view never loads rows outside it. The range always comes
// from periodWindow, so there is no legacy whole-window fallback any more.
func (s *Service) speedInsightForRange(ctx context.Context, userID string, start, end time.Time) (entity.SpeedInsight, error) {
	aggregate, err := s.repo.FindTimeDistributionAggregate(ctx, userID, start, end)
	if err != nil {
		return entity.SpeedInsight{}, err
	}

	return computeSpeedInsight(aggregate.TotalSeconds, aggregate.TotalPages, aggregate.Distribution), nil
}

var indonesianDays = []string{"Sen", "Sel", "Rab", "Kam", "Jum", "Sab", "Min"}
var indonesianMonths = []string{
	"", "Jan", "Feb", "Mar", "Apr", "Mei", "Jun", "Jul", "Agu", "Sep", "Okt", "Nov", "Des",
}
var indonesianFullMonths = []string{
	"", "Januari", "Februari", "Maret", "April", "Mei", "Juni",
	"Juli", "Agustus", "September", "Oktober", "November", "Desember",
}

func computeWeeklyOverview(thisWeekMonday, today time.Time, dailyStats []entity.DailyStat, targetMinutes int) entity.WeeklyOverview {
	// Baris rollup ber-scope: satu hari bisa punya entri personal DAN grup.
	// Bar per hari memisahkan keduanya (stacked), tapi total mingguan
	// (TotalDuration/TotalPagesRead) menjumlahkan personal + group.
	type daySegments struct {
		personal entity.DailyStat
		group    entity.DailyStat
		hasP     bool
		hasG     bool
	}
	dailyMap := make(map[string]*daySegments, len(dailyStats))
	for _, ds := range dailyStats {
		seg, ok := dailyMap[ds.Date]
		if !ok {
			seg = &daySegments{}
			dailyMap[ds.Date] = seg
		}
		if ds.Scope == "group" {
			seg.group = ds
			seg.hasG = true
		} else {
			seg.personal = ds
			seg.hasP = true
		}
	}

	sunday := thisWeekMonday.AddDate(0, 0, 6)
	var weekRange string
	if thisWeekMonday.Month() == sunday.Month() {
		weekRange = fmt.Sprintf("%d - %d %s %d", thisWeekMonday.Day(), sunday.Day(), indonesianMonths[thisWeekMonday.Month()], sunday.Year())
	} else {
		weekRange = fmt.Sprintf("%d %s - %d %s %d", thisWeekMonday.Day(), indonesianMonths[thisWeekMonday.Month()], sunday.Day(), indonesianMonths[sunday.Month()], sunday.Year())
	}

	bars := make([]entity.WeeklyBar, 7)
	totalDurationSeconds := 0
	totalPagesRead := 0

	for i := range 7 {
		d := thisWeekMonday.AddDate(0, 0, i)
		dateStr := d.Format(timeutil.DateFormat)
		personalSeconds, personalPages := 0, 0
		groupSeconds, groupPages := 0, 0
		isTargetMet := false

		if seg, ok := dailyMap[dateStr]; ok {
			if seg.hasP {
				personalSeconds = seg.personal.Duration.Seconds
				personalPages = seg.personal.PagesRead
				// Target harian adalah disiplin pribadi: hanya segmen personal
				// yang boleh menandai target tercapai.
				isTargetMet = seg.personal.IsTargetMet
			}
			if personalSeconds >= targetMinutes*60 {
				isTargetMet = true
			}
			if seg.hasG {
				groupSeconds = seg.group.Duration.Seconds
				groupPages = seg.group.PagesRead
			}
		}

		totalDurationSeconds += personalSeconds + groupSeconds
		totalPagesRead += personalPages + groupPages

		bars[i] = entity.WeeklyBar{
			Day:            indonesianDays[i],
			Date:           dateStr,
			Duration:       entity.NewDuration(personalSeconds),
			GroupDuration:  entity.NewDuration(groupSeconds),
			PagesRead:      personalPages,
			GroupPagesRead: groupPages,
			IsTargetMet:    isTargetMet,
			IsToday:        timeutil.EqualDate(d, today),
		}
	}

	return entity.WeeklyOverview{
		WeekRange:          weekRange,
		TotalDuration:      entity.NewDuration(totalDurationSeconds),
		TotalPagesRead:     totalPagesRead,
		DailyTargetMinutes: targetMinutes,
		Bars:               bars,
	}
}

func computeMonthlyOverview(monthStart, monthEnd, today time.Time, dailyStats []entity.DailyStat, pauseRanges entity.PauseRanges) entity.MonthlyOverview {
	// Baris rollup ber-scope: satu hari bisa punya entri personal DAN grup.
	type daySegments struct {
		personal entity.DailyStat
		group    entity.DailyStat
		hasP     bool
		hasG     bool
	}
	dailyMap := make(map[string]*daySegments, len(dailyStats))
	for _, ds := range dailyStats {
		seg, ok := dailyMap[ds.Date]
		if !ok {
			seg = &daySegments{}
			dailyMap[ds.Date] = seg
		}
		if ds.Scope == "group" {
			seg.group = ds
			seg.hasG = true
		} else {
			seg.personal = ds
			seg.hasP = true
		}
	}

	monthInt := int(monthStart.Month())
	yearInt := monthStart.Year()
	totalDaysInMonth := monthEnd.Day()

	monthName := indonesianFullMonths[monthInt]
	monthLabel := fmt.Sprintf("1 - %d %s %d", totalDaysInMonth, monthName, yearInt)

	totalDurationSeconds := 0
	totalPagesRead := 0
	totalVersesRead := 0

	calendar := make([]entity.MonthlyCalendarDay, totalDaysInMonth)
	dailyDurSec := make([]int, totalDaysInMonth)

	for d := 1; d <= totalDaysInMonth; d++ {
		curDate := time.Date(yearInt, monthStart.Month(), d, 0, 0, 0, 0, time.UTC)
		dateStr := curDate.Format(timeutil.DateFormat)

		durSec := 0
		pages := 0
		verses := 0
		groupSec := 0
		groupPages := 0
		groupVerses := 0

		if seg, ok := dailyMap[dateStr]; ok {
			if seg.hasP {
				durSec = seg.personal.Duration.Seconds
				pages = seg.personal.PagesRead
				verses = seg.personal.VersesRead
			}
			if seg.hasG {
				groupSec = seg.group.Duration.Seconds
				groupPages = seg.group.PagesRead
				groupVerses = seg.group.VersesRead
			}
		}

		// Total harian (durasi & halaman) = gabungan personal + grup, konsisten
		// dengan overview tahunan yang menjumlahkan seluruh dailyStats
		// tanpa memilah scope. dailyDurSec menyimpan gabungan untuk weeksBreakdown.
		totalDaySec := durSec + groupSec
		totalDayPages := pages + groupPages
		dailyDurSec[d-1] = totalDaySec

		totalDurationSeconds += totalDaySec
		totalPagesRead += totalDayPages
		totalVersesRead += verses + groupVerses

		// Satu hari dianggap "completed" bila ada bacaan personal MAUPUN grup.
		var status string
		if totalDaySec > 0 || totalDayPages > 0 {
			status = "completed"
		} else if timeutil.EqualDate(curDate, today) {
			status = "today"
		} else if pauseRanges.Covers(curDate) {
			// A paused day is neither a failure nor a reading day.
			status = "paused"
		} else if curDate.Before(today) {
			status = "missed"
		} else {
			status = "upcoming"
		}

		// Sel kalender bertumpuk: duration/pagesRead = personal, groupDuration/
		// groupPagesRead = Khatam Bareng (stacked).
		calendar[d-1] = entity.MonthlyCalendarDay{
			Date:           dateStr,
			DayNumber:      d,
			Status:         status,
			Duration:       entity.NewDuration(durSec),
			GroupDuration:  entity.NewDuration(groupSec),
			PagesRead:      pages,
			GroupPagesRead: groupPages,
		}
	}

	weeksBreakdown := make([]entity.MonthlyWeekBreakdown, 4)
	weekBuckets := [4][2]int{
		{1, 7},
		{8, 14},
		{15, 21},
		{22, totalDaysInMonth},
	}

	shortMonth := indonesianMonths[monthInt]
	for i, bucket := range weekBuckets {
		startDay, endDay := bucket[0], bucket[1]
		wPages := 0
		wDurationSec := 0
		wActiveDays := 0

		for d := startDay; d <= endDay; d++ {
			calDay := calendar[d-1]
			// weeksBreakdown = gabungan personal + group (konsisten dengan
			// monthlyOverview.totalPagesRead). dailyDurSec sudah gabungan,
			// sedangkan calDay.PagesRead/GroupPagesRead dipisah untuk stacked.
			if calDay.PagesRead > 0 || calDay.GroupPagesRead > 0 || dailyDurSec[d-1] > 0 {
				wActiveDays++
			}
			wPages += calDay.PagesRead + calDay.GroupPagesRead
			wDurationSec += dailyDurSec[d-1]
		}

		weeksBreakdown[i] = entity.MonthlyWeekBreakdown{
			WeekNumber: i + 1,
			Label:      fmt.Sprintf("%d - %d %s", startDay, endDay, shortMonth),
			PagesRead:  wPages,
			Duration:   entity.NewDuration(wDurationSec),
			ActiveDays: wActiveDays,
		}
	}

	juzEstimate := math.Round((float64(totalPagesRead)/20.0)*10) / 10
	completionPercentage := int(math.Round((float64(totalPagesRead) / 604.0) * 100.0))

	return entity.MonthlyOverview{
		Month:                monthName,
		Year:                 yearInt,
		MonthLabel:           monthLabel,
		TotalDuration:        entity.NewDuration(totalDurationSeconds),
		TotalPagesRead:       totalPagesRead,
		TotalVersesRead:      totalVersesRead,
		JuzEstimate:          juzEstimate,
		CompletionPercentage: completionPercentage,
		WeeksBreakdown:       weeksBreakdown,
		Calendar:             calendar,
	}
}

// applyStreakStaleness zeroes a streak that has really lapsed: the last reading day
// is older than yesterday and the missing days were not paused. A gap made only of
// paused days is frozen, so the streak survives the pause (BR-PAUSE-7).
func applyStreakStaleness(summary *entity.Summary, today time.Time, pauseRanges entity.PauseRanges) {
	if summary.LastActiveDate == nil {
		return
	}

	lastActive, err := timeutil.ParseDate(*summary.LastActiveDate)
	if err != nil {
		return
	}

	lastActive = timeutil.DateOnly(lastActive)
	yesterday := timeutil.DateOnly(today).AddDate(0, 0, -1)

	if !lastActive.Before(yesterday) {
		return
	}

	if pauseRanges.FreezesGap(lastActive, timeutil.DateOnly(today)) {
		return
	}

	summary.CurrentStreak = 0
}

// GlobalCachePattern is the owner of the analytics cache key shape. Other domains
// invalidate through this helper instead of hardcoding the format: the health of
// cache invalidation depends on this pattern matching what GetAnalytics writes.
func GlobalCachePattern(userID string) string {
	return analyticsCachePrefix + ":" + userID + ":*"
}
