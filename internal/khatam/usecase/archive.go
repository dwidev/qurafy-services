package usecase

import (
	"bytes"
	"context"
	"encoding/csv"
	"strconv"
	"strings"
	"time"

	"qurafy-services/internal/khatam/entity"
	"qurafy-services/pkg/apperror"
	"qurafy-services/pkg/entitlement"
	"qurafy-services/pkg/pagination"
	quranpkg "qurafy-services/pkg/quran"
	"qurafy-services/pkg/timeutil"
)

var errKhatamArchiveNotFound = apperror.New("KHATAM_ARCHIVE_NOT_FOUND", "khatam archive was not found", 404)
var errArchiveShareProRequired = apperror.ErrArchiveShareProRequired

func (s *Service) ListArchives(ctx context.Context, userID string, params pagination.Params) ([]entity.KhatamArchive, pagination.Meta, error) {
	archives, total, err := s.plans.ListArchives(ctx, userID, params.Limit, params.Offset())
	if err != nil {
		return nil, pagination.Meta{}, err
	}

	for i := range archives {
		archives[i] = enrichArchive(archives[i])
	}

	return archives, pagination.NewMeta(params, total), nil
}

func (s *Service) Archive(ctx context.Context, userID, planID string) (entity.KhatamArchiveDetail, error) {
	detail, found, err := s.plans.FindArchiveDetail(ctx, userID, planID)
	if err != nil {
		return entity.KhatamArchiveDetail{}, err
	}
	if !found {
		return entity.KhatamArchiveDetail{}, errKhatamArchiveNotFound
	}

	detail.Archive = enrichArchive(detail.Archive)

	// One batched reflection read for every schedule day in the plan, keyed by
	// schedule. It replaces a per-day lookup: the archive loads reflections in a
	// single statement no matter how many days or sessions it carries.
	reflections, err := s.archiveReflections(ctx, detail.ReadingHistory.Days)
	if err != nil {
		return entity.KhatamArchiveDetail{}, err
	}

	loc := timeutil.LocationFromContext(ctx)
	detail.ReadingHistory.Days = decorateArchiveDays(detail.ReadingHistory.Days, reflections, loc)
	detail.PrayerDistribution = buildPrayerDistribution(detail.ReadingHistory.Days)
	detail.Totals = buildArchiveTotals(detail.ReadingHistory.Days)

	return detail, nil
}

// archiveReflections resolves every reflection for the plan's schedule days in a
// single read, keyed by schedule id. A plan with no days or no reflections costs
// nothing — the empty slice short-circuits before touching the database.
func (s *Service) archiveReflections(ctx context.Context, days []entity.KhatamArchiveDay) (map[string]entity.ScheduleReflection, error) {
	if s.schedules == nil || len(days) == 0 {
		return nil, nil
	}

	scheduleIDs := make([]string, 0, len(days))

	for _, day := range days {
		if day.ScheduleID != "" {
			scheduleIDs = append(scheduleIDs, day.ScheduleID)
		}
	}

	if len(scheduleIDs) == 0 {
		return nil, nil
	}

	reflections, err := s.schedules.FindReflectionsByScheduleIDs(ctx, scheduleIDs)
	if err != nil {
		return nil, err
	}

	bySchedule := make(map[string]entity.ScheduleReflection, len(reflections))

	for _, reflection := range reflections {
		bySchedule[reflection.ScheduleID] = reflection
	}

	return bySchedule, nil
}

// decorateArchiveDays stamps each session with the prayer window it started in
// and attaches the day's reflection. A reflection is unique per schedule day, so
// it is set once on the day rather than copied onto every session.
func decorateArchiveDays(days []entity.KhatamArchiveDay, reflections map[string]entity.ScheduleReflection, loc *time.Location) []entity.KhatamArchiveDay {
	for i := range days {
		day := &days[i]

		if stored, ok := reflections[day.ScheduleID]; ok {
			value := stored
			day.Reflection = &value
		}

		for j := range day.Sessions {
			day.Sessions[j].PrayerWindow = timeutil.PrayerWindowKey(day.Sessions[j].StartedAt, loc)
		}
	}

	return days
}

// prayerWindowOrder is the display order of the prayer windows, from dawn to the
// small hours. A fixed order keeps the object the client renders stable.
var prayerWindowOrder = []string{"subuh", "dhuha", "dzuhur", "ashar", "maghrib", "isya", "night"}

// buildPrayerDistribution folds every session's time into its prayer window. It
// runs over the already-loaded sessions, so it costs no query. Percentages are
// of the plan's total, rounded down, and sum to at most 100.
func buildPrayerDistribution(days []entity.KhatamArchiveDay) map[string]entity.PrayerWindowStat {
	type accumulator struct {
		sessions int
		seconds  int
		pages    int
	}

	counts := make(map[string]*accumulator, len(prayerWindowOrder))
	totalSeconds := 0
	totalSessions := 0

	for _, day := range days {
		for _, session := range day.Sessions {
			stat, ok := counts[session.PrayerWindow]
			if !ok {
				stat = &accumulator{}
				counts[session.PrayerWindow] = stat
			}

			stat.sessions++

			if session.Duration != nil {
				stat.seconds += session.Duration.Seconds
				totalSeconds += session.Duration.Seconds
			}

			stat.pages += sessionPages(session)
			totalSessions++
		}
	}

	// Only windows that actually saw reading are returned, so the object stays
	// small and the client does not render empty slices.
	distribution := make(map[string]entity.PrayerWindowStat, len(counts))

	for _, key := range prayerWindowOrder {
		stat, ok := counts[key]
		if !ok {
			continue
		}

		distribution[key] = entity.PrayerWindowStat{
			Key:         key,
			Label:       timeutil.PrayerWindowLabel(key),
			Sessions:    stat.sessions,
			Seconds:     stat.seconds,
			Pages:       stat.pages,
			SessionsPct: percentOf(stat.sessions, totalSessions),
			SecondsPct:  percentOf(stat.seconds, totalSeconds),
		}
	}

	return distribution
}

// buildArchiveTotals summarises the already-loaded days and sessions in one
// object, without a query.
func buildArchiveTotals(days []entity.KhatamArchiveDay) entity.KhatamArchiveTotals {
	totals := entity.KhatamArchiveTotals{Days: len(days)}

	secondsByWindow := make(map[string]int)

	// Akumulator detik mentah. Field Duration dibangun sekali di akhir, bukan
	// dijumlahkan sebagai menit yang sudah dibulatkan.
	readingSeconds := 0
	longestSessionSeconds := 0

	for _, day := range days {
		if day.Status != nil {
			switch *day.Status {
			case entity.ScheduleStatusCompleted:
				totals.CompletedDays++
			case entity.ScheduleStatusMissed:
				totals.MissedDays++
			}
		} else {
			totals.UnrecordedDays++
		}

		// A reflection is one per day, so it counts once here rather than once
		// per session of the day.
		if day.Reflection != nil {
			totals.Reflections++
		}

		for _, session := range day.Sessions {
			totals.Sessions++

			if session.Duration != nil {
				duration := session.Duration.Seconds
				readingSeconds += duration

				if duration > longestSessionSeconds {
					longestSessionSeconds = duration
				}

				secondsByWindow[session.PrayerWindow] += duration
			}

			totals.PagesRead += sessionPages(session)
		}
	}

	// Durasi dijumlah dalam detik mentah lalu dibulatkan sekali, supaya
	// totalReading.seconds selalu sama dengan jumlah durasi sesi harian.
	totals.TotalReading = timeutil.NewDuration(readingSeconds)
	totals.LongestSession = timeutil.NewDuration(longestSessionSeconds)

	if totals.Sessions > 0 {
		totals.AvgSession = timeutil.NewDuration(readingSeconds / totals.Sessions)
	}

	best := 0

	for _, key := range prayerWindowOrder {
		seconds, ok := secondsByWindow[key]
		if ok && seconds > best {
			best = seconds
			totals.MostReadWindow = key
		}
	}

	return totals
}

// sessionPages counts the pages a session covered, using the same page arithmetic
// the overview uses so totals line up across the app.
func sessionPages(session entity.KhatamArchiveSession) int {
	end := session.StartPosition

	if session.EndPosition != nil {
		end = *session.EndPosition
	}

	startIdx, startErr := quranpkg.GlobalVerseIndex(session.StartPosition.Surah, session.StartPosition.Verse)
	endIdx, endErr := quranpkg.GlobalVerseIndex(end.Surah, end.Verse)

	if startErr != nil || endErr != nil || endIdx < startIdx {
		return 0
	}

	pages := quranpkg.PageForGlobalIndex(endIdx) - quranpkg.PageForGlobalIndex(startIdx) + 1
	if pages < 1 {
		pages = 1
	}

	return pages
}

// percentOf returns part/whole as a floored percentage, and 0 when whole is 0.
func percentOf(part, whole int) int {
	if whole <= 0 {
		return 0
	}

	return part * 100 / whole
}

func (s *Service) ExportArchives(ctx context.Context, userID string) ([]byte, error) {
	tier, err := s.tiers.Tier(ctx, userID)
	if err != nil {
		return nil, err
	}
	if tier != entitlement.TierPro {
		return nil, apperror.ErrArchiveExportProRequired
	}

	rows, err := s.plans.ExportArchiveHistory(ctx, userID)
	if err != nil {
		return nil, err
	}

	var output bytes.Buffer
	writer := csv.NewWriter(&output)
	header := []string{
		"planId", "title", "startPage", "startSurah", "startVerse", "startJuz", "startSource", "startDate", "completedAt", "totalDays", "totalReadingSeconds", "pagesRead", "startingSurahNumber", "startingSurahName", "adjustmentCount",
		"scheduledDate", "dayNumber", "scheduleStatus", "scheduleStartPage", "scheduleStartSurah", "scheduleStartVerse", "scheduleStartJuz", "scheduleEndPage", "scheduleEndSurah", "scheduleEndVerse", "scheduleEndJuz",
		"sessionId", "sessionNumber", "startedAt", "endedAt", "sessionStartPage", "sessionStartSurah", "sessionStartVerse", "sessionStartJuz", "sessionEndPage", "sessionEndSurah", "sessionEndVerse", "sessionEndJuz", "durationSeconds",
	}
	if err := writer.Write(header); err != nil {
		return nil, err
	}

	for _, item := range rows {
		archive := enrichArchive(item.Archive)
		adjustmentCount := ""
		if archive.AdjustmentCount != nil {
			adjustmentCount = strconv.Itoa(*archive.AdjustmentCount)
		}
		row := []string{
			archive.PlanID, safeCSVText(archive.Title), strconv.Itoa(archive.StartPosition.Page), strconv.Itoa(archive.StartPosition.Surah), strconv.Itoa(archive.StartPosition.Verse), strconv.Itoa(archive.StartPosition.Juz), string(archive.StartSource), archive.StartDate, archive.CompletedAt.Format(time.RFC3339), strconv.Itoa(archive.TotalDays), strconv.Itoa(archive.TotalReading.Seconds), strconv.Itoa(archive.PagesRead), strconv.Itoa(archive.StartingSurah.Number), safeCSVText(archive.StartingSurah.Name), adjustmentCount,
		}
		row = appendArchiveDayCSV(row, item.Day)
		row = appendArchiveSessionCSV(row, item.Session)
		if err := writer.Write(row); err != nil {
			return nil, err
		}
	}

	writer.Flush()
	if err := writer.Error(); err != nil {
		return nil, err
	}

	return output.Bytes(), nil
}

func appendArchiveDayCSV(row []string, day *entity.KhatamArchiveDay) []string {
	if day == nil {
		return append(row, "", "", "", "", "", "", "", "", "", "", "")
	}
	status := ""
	if day.Status != nil {
		status = string(*day.Status)
	}
	return append(row,
		day.ScheduledDate, strconv.Itoa(day.DayNumber), status,
		strconv.Itoa(day.StartPosition.Page), strconv.Itoa(day.StartPosition.Surah), strconv.Itoa(day.StartPosition.Verse), strconv.Itoa(day.StartPosition.Juz),
		strconv.Itoa(day.EndPosition.Page), strconv.Itoa(day.EndPosition.Surah), strconv.Itoa(day.EndPosition.Verse), strconv.Itoa(day.EndPosition.Juz),
	)
}

func appendArchiveSessionCSV(row []string, session *entity.KhatamArchiveSession) []string {
	if session == nil {
		return append(row, "", "", "", "", "", "", "", "", "", "", "", "", "")
	}
	endedAt := ""
	if session.EndedAt != nil {
		endedAt = session.EndedAt.Format(time.RFC3339)
	}
	duration := ""
	if session.Duration != nil {
		duration = strconv.Itoa(session.Duration.Seconds)
	}
	var endPosition entity.ReadingPosition
	if session.EndPosition != nil {
		endPosition = *session.EndPosition
	}
	return append(row,
		session.SessionID, strconv.Itoa(session.SessionNumber), session.StartedAt.Format(time.RFC3339), endedAt,
		strconv.Itoa(session.StartPosition.Page), strconv.Itoa(session.StartPosition.Surah), strconv.Itoa(session.StartPosition.Verse), strconv.Itoa(session.StartPosition.Juz),
		optionalPosition(endPosition.Page, session.EndPosition != nil), optionalPosition(endPosition.Surah, session.EndPosition != nil), optionalPosition(endPosition.Verse, session.EndPosition != nil), optionalPosition(endPosition.Juz, session.EndPosition != nil), duration,
	)
}

func optionalPosition(value int, exists bool) string {
	if !exists {
		return ""
	}
	return strconv.Itoa(value)
}

func (s *Service) ArchiveShareSummary(ctx context.Context, userID, planID string) (entity.KhatamArchiveShareSummary, error) {
	tier, err := s.tiers.Tier(ctx, userID)
	if err != nil {
		return entity.KhatamArchiveShareSummary{}, errArchiveShareProRequired
	}
	if tier != entitlement.TierPro {
		return entity.KhatamArchiveShareSummary{}, errArchiveShareProRequired
	}

	detail, err := s.Archive(ctx, userID, planID)
	if err != nil {
		return entity.KhatamArchiveShareSummary{}, err
	}
	archive := detail.Archive

	return entity.KhatamArchiveShareSummary{
		StartDate:     archive.StartDate,
		CompletedAt:   archive.CompletedAt,
		TotalDays:     archive.TotalDays,
		TotalReading:  archive.TotalReading,
		PagesRead:     archive.PagesRead,
		StartingSurah: archive.StartingSurah,
	}, nil
}

func enrichArchive(archive entity.KhatamArchive) entity.KhatamArchive {
	archive.StartingSurah.Name = quranpkg.SurahByNumber(archive.StartingSurah.Number).NameEn
	return archive
}

func safeCSVText(value string) string {
	trimmed := strings.TrimLeft(value, "\t\r\n ")
	if trimmed != "" && strings.ContainsRune("=+-@", rune(trimmed[0])) {
		return "'" + value
	}
	return value
}
