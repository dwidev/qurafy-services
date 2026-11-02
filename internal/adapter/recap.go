package adapter

import (
	"context"
	"sort"
	"time"

	analyticsentity "qurafy-services/internal/analytics/entity"
	analyticsrepo "qurafy-services/internal/analytics/repository"
	khatamentity "qurafy-services/internal/khatam/entity"
	khatamrepo "qurafy-services/internal/khatam/repository"
	recapentity "qurafy-services/internal/recap/entity"
	quranpkg "qurafy-services/pkg/quran"
	"qurafy-services/pkg/timeutil"
)

// RecapDailyStats exposes the analytics read model to the recap domain as the
// narrower recap entity, dropping fields the recap must not read.
type RecapDailyStats struct {
	analytics analyticsrepo.AnalyticsRepository
}

// NewRecapDailyStats builds a RecapDailyStats adapter.
func NewRecapDailyStats(analytics analyticsrepo.AnalyticsRepository) *RecapDailyStats {
	return &RecapDailyStats{analytics: analytics}
}

func (a *RecapDailyStats) FindDailyStatsRange(ctx context.Context, userID string, startDate, endDate time.Time) ([]recapentity.DailyStat, error) {
	stats, _, err := a.analytics.FindDailyStatsRange(ctx, userID, startDate, endDate)
	if err != nil {
		return nil, err
	}

	// One source row per (date, scope) is preserved as-is: the recap service
	// splits personal and group the same way the analytics week view does.
	// Collapsing them here would drop a day's other scope.
	converted := make([]recapentity.DailyStat, 0, len(stats))
	for _, stat := range stats {
		parsedDate, pErr := timeutil.ParseDate(stat.Date)
		if pErr != nil {
			continue
		}

		converted = append(converted, recapentity.DailyStat{
			Date:            parsedDate,
			Scope:           stat.Scope,
			DurationSeconds: stat.Duration.Seconds,
			PagesRead:       stat.PagesRead,
			VersesRead:      stat.VersesRead,
			SessionCount:    stat.SessionCount,
			IsTargetMet:     stat.IsTargetMet,
		})
	}

	return converted, nil
}

// RecapPauseRange exposes khatam pause windows to the recap domain without
// letting recap touch khatam tables.
type RecapPauseRange struct {
	plans khatamrepo.PlanRepository
}

// NewRecapPauseRange builds a RecapPauseRange adapter.
func NewRecapPauseRange(plans khatamrepo.PlanRepository) *RecapPauseRange {
	return &RecapPauseRange{plans: plans}
}

func (a *RecapPauseRange) FindPauseRanges(ctx context.Context, userID string) (recapentity.PauseRanges, error) {
	ranges, err := a.plans.FindPauseRangesByUserID(ctx, userID)
	if err != nil {
		return nil, err
	}

	if len(ranges) == 0 {
		return nil, nil
	}

	converted := make(recapentity.PauseRanges, 0, len(ranges))
	for _, window := range ranges {
		converted = append(converted, recapentity.PauseRange{
			StartDate: timeutil.DateOnly(window.StartDate),
			EndDate:   timeutil.DateOnly(window.EndDate),
		})
	}

	return converted, nil
}

// RecapScheduleSource exposes the per-date schedule slice (plan name + surah +
// reflection ciphertext) to the recap domain without letting recap touch khatam
// tables. Both surah names come from the static mushaf metadata in pkg/quran,
// so no per-surah query is needed.
type RecapScheduleSource struct {
	schedules khatamrepo.ScheduleRepository
	// No surah lookup is held here on purpose: names come from the static mushaf
	// table in pkg/quran, so building a recap never queries per surah.
}

// NewRecapScheduleSource builds a RecapScheduleSource adapter.
func NewRecapScheduleSource(schedules khatamrepo.ScheduleRepository) *RecapScheduleSource {
	return &RecapScheduleSource{schedules: schedules}
}

func (a *RecapScheduleSource) FindSchedulesForRecap(ctx context.Context, userID string, startDate, endDate time.Time) ([]recapentity.RecapSchedule, error) {
	rows, err := a.schedules.FindSchedulesForRecap(ctx, userID, startDate, endDate)
	if err != nil {
		return nil, err
	}

	sessionsByDate, err := a.sessionsByDate(ctx, userID, startDate, endDate)
	if err != nil {
		return nil, err
	}

	converted := make([]recapentity.RecapSchedule, 0, len(rows))

	// A day is described by its plan schedule, but a group-only day has no plan
	// row at all: FindSchedulesForRecap reads plan_schedules, and a relay share
	// never writes one. Without a carrier schedule those sessions would be
	// dropped even though the day's totals counted them — the recap would show a
	// group entry with sessionCount 0 while the sessions sit right there. Track
	// which dates got a row so the leftovers can still be attached below.
	described := make(map[string]bool, len(rows))

	for _, row := range rows {
		item := recapentity.RecapSchedule{
			Date:      timeutil.DateOnly(row.ScheduledDate),
			DayNumber: row.DayNumber,
			TotalDays: row.PlanTotalDays,
			PlanName:  row.PlanName,
			PlanOrder: planOrderKey(row.PlanStartDate),
		}

		if row.EncryptedContent != nil {
			payload := &recapentity.ReflectionPayload{
				EncryptedContent: *row.EncryptedContent,
				EncryptionIv:     row.EncryptionIv,
			}
			// The mood is plaintext by design (docs/khatam/schedule-reflections.md
			// §1), stored NOT NULL on the reflection row, so it accompanies the
			// ciphertext whenever a reflection exists.
			if row.FeelingEmoji != nil {
				payload.FeelingEmoji = *row.FeelingEmoji
			}
			if row.FeelingLabel != nil {
				payload.FeelingLabel = *row.FeelingLabel
			}
			item.Reflection = payload
		}

		// The day's start/end come from the actual sessions, not the schedule:
		// what the reader really read is more truthful than what was planned.
		if sessions, ok := sessionsByDate[timeutil.FormatDate(row.ScheduledDate)]; ok && len(sessions) > 0 {
			item.StartPosition = sessions[0].StartPosition
			item.Sessions = sessions
			for _, session := range sessions {
				if session.EndPosition != nil {
					item.EndPosition = session.EndPosition
				}
			}
		}

		described[timeutil.FormatDate(row.ScheduledDate)] = true
		converted = append(converted, item)
	}

	// Days whose only reading was a group relay: carry their sessions on a bare
	// schedule so the recap can still list what was read. The carrier names no
	// plan, day number or surah, because none of those exist for a relay share.
	//
	// Carriers are emitted in date order and merged into the plan rows without
	// reordering them: the query already sorted its rows, and the recap relies on
	// that order (day_number within a date), so sorting everything here would
	// rearrange rows the caller never asked to touch.
	carriers := make([]recapentity.RecapSchedule, 0, len(sessionsByDate))
	for dateKey, sessions := range sessionsByDate {
		if described[dateKey] || len(sessions) == 0 {
			continue
		}

		parsed, err := timeutil.ParseDate(dateKey)
		if err != nil {
			continue
		}

		carriers = append(carriers, recapentity.RecapSchedule{
			Date:     parsed,
			Sessions: sessions,
		})
	}

	sort.SliceStable(carriers, func(i, j int) bool {
		return carriers[i].Date.Before(carriers[j].Date)
	})

	return append(converted, carriers...), nil
}

// planOrderKey turns a plan's start date into a monotonic key so the recap can
// tell which of two plans sharing a week is older: the lower key wins. It is a
// plain day count, not a business value, and a zero date (an unreadable row)
// sorts first without panicking.
func planOrderKey(startDate time.Time) int {
	if startDate.IsZero() {
		return 0
	}

	return int(timeutil.DateOnly(startDate).Unix() / 86400)
}

// sessionsByDate loads the week's sessions once and groups them by local
// schedule date, preserving the query's started_at order so the first session
// is the day's start and the last end is the day's end.
func (a *RecapScheduleSource) sessionsByDate(ctx context.Context, userID string, startDate, endDate time.Time) (map[string][]recapentity.RecapSession, error) {
	rows, err := a.schedules.FindSessionsForRecap(ctx, userID, startDate, endDate)
	if err != nil {
		return nil, err
	}

	grouped := make(map[string][]recapentity.RecapSession, len(rows))
	for _, row := range rows {
		session := recapentity.RecapSession{
			SessionID:         row.SessionID,
			Scope:             row.Scope,
			StartPosition:     a.buildPosition(ctx, row.StartPosition),
			Duration:          buildSessionDuration(row.DurationSeconds),
			ScheduleID:        row.ScheduleID,
			ScheduleDayNumber: row.ScheduleDayNumber,
			GroupName:         row.GroupName,
			SlotStartSurah:    row.SlotStartSurah,
			SlotStartAyah:     row.SlotStartAyah,
			SlotEndSurah:      row.SlotEndSurah,
			SlotEndAyah:       row.SlotEndAyah,
			ScheduledDate:     timeutil.DateOnly(row.ScheduledDate),
		}
		if row.DurationSeconds != nil {
			session.Seconds = *row.DurationSeconds
		}
		if row.EndPosition != nil {
			session.EndPosition = a.buildPosition(ctx, *row.EndPosition)
		}
		if !row.StartedAt.IsZero() {
			startedAt := row.StartedAt
			session.StartedAt = &startedAt
		}
		session.EndedAt = row.EndedAt

		key := timeutil.FormatDate(row.ScheduledDate)
		grouped[key] = append(grouped[key], session)
	}

	return grouped, nil
}

// buildSessionDuration folds the stored seconds into the wire Duration. A
// session the store never timed returns nil so the JSON block is omitted
// entirely rather than sent as zeros — the client then shows "tidak tercatat".
func buildSessionDuration(seconds *int) *analyticsentity.Duration {
	if seconds == nil {
		return nil
	}
	duration := analyticsentity.NewDuration(*seconds)

	return &duration
}

// buildPosition maps a stored reading position into the recap shape, resolving
// the surah's Latin and Arabic names. Tipe recap kini sama dengan tipe posisi
// bersama (quran.Position), jadi field-nya wajib dan tak perlu pointer.
func (a *RecapScheduleSource) buildPosition(ctx context.Context, pos khatamentity.ReadingPosition) *recapentity.RecapPosition {
	_, surahNameID, surahNameArabic := a.resolveSurah(ctx, pos.Surah)

	return &recapentity.RecapPosition{
		Page:            pos.Page,
		Surah:           pos.Surah,
		Verse:           pos.Verse,
		Juz:             pos.Juz,
		SurahNameID:     surahNameID,
		SurahNameArabic: surahNameArabic,
	}
}

// resolveSurah returns the surah id and both names (Indonesian transliteration
// and Arabic).
//
// It reads the static mushaf table in pkg/quran and therefore performs NO I/O.
// The surah catalogue is a fixed 114-entry table, identical to the `surahs`
// table in the database (name_simple / name_arabic), so there is nothing to gain
// from asking Postgres — only a query to lose. The previous implementation
// looked the name up per surah through a repository with no cache, which made a
// week with many distinct surahs issue one query per surah (an N+1 that grew
// with every session added to the day).
//
// The Latin transliteration (name_simple, e.g. "Al-Baqarah") is used, not the
// translated meaning (name_id, e.g. "Sapi Betina"): the recap names the surah,
// not its meaning. Same rule as the notification copy — see quranentity.Surah.
func (a *RecapScheduleSource) resolveSurah(_ context.Context, surah int) (int, string, string) {
	if surah <= 0 {
		return surah, "", ""
	}

	meta := quranpkg.SurahByNumber(surah)

	return surah, meta.NameEn, meta.NameAr
}
