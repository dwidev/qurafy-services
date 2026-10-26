package adapter

import (
	"context"
	"sync"
	"time"

	analyticsentity "qurafy-services/internal/analytics/entity"
	analyticsrepo "qurafy-services/internal/analytics/repository"
	khatamentity "qurafy-services/internal/khatam/entity"
	khatamrepo "qurafy-services/internal/khatam/repository"
	quranentity "qurafy-services/internal/quran/entity"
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

// surahNameLookup resolves a surah number to its Indonesian display name. The
// quran repository satisfies it; a narrow interface keeps the adapter testable.
type surahNameLookup interface {
	GetSurahByID(ctx context.Context, id int) (quranentity.Surah, bool, error)
}

// RecapScheduleSource exposes the per-date schedule slice (plan name + surah +
// reflection ciphertext) to the recap domain without letting recap touch khatam
// tables. Surah names are resolved here: Indonesian from the quran repository,
// Arabic from the static mushaf metadata.
type RecapScheduleSource struct {
	schedules khatamrepo.ScheduleRepository
	surahs    surahNameLookup

	// cache memoises surah names. It is read and written from every request that
	// builds a recap, and this adapter is a singleton, so the map must be guarded:
	// a concurrent read and write on a Go map aborts the process outright, and a
	// panic cannot be recovered from. mu only ever guards cache, never the
	// repository calls, so locking it does not serialise requests behind I/O.
	mu    sync.RWMutex
	cache map[int]recapentity.RecapSchedule
}

// NewRecapScheduleSource builds a RecapScheduleSource adapter.
func NewRecapScheduleSource(schedules khatamrepo.ScheduleRepository, surahs surahNameLookup) *RecapScheduleSource {
	return &RecapScheduleSource{schedules: schedules, surahs: surahs, cache: make(map[int]recapentity.RecapSchedule)}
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
	for _, row := range rows {
		_, surahNameID, surahNameArabic := a.resolveSurah(ctx, row.StartPosition.Surah)

		item := recapentity.RecapSchedule{
			Date:            timeutil.DateOnly(row.ScheduledDate),
			DayNumber:       row.DayNumber,
			TotalDays:       row.PlanTotalDays,
			PlanName:        row.PlanName,
			PlanOrder:       planOrderKey(row.PlanStartDate),
			SurahNameID:     surahNameID,
			SurahNameArabic: surahNameArabic,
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

		converted = append(converted, item)
	}

	return converted, nil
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
			SessionID:     row.SessionID,
			Scope:         row.Scope,
			StartPosition: a.buildPosition(ctx, row.StartPosition),
			Duration:      buildSessionDuration(row.DurationSeconds),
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

// resolveSurah returns the surah id, Indonesian name, and Arabic name. Names are
// memoised per surah number because a week's schedules repeat the same surah.
//
// The Latin transliteration (name_simple, e.g. "Al-Baqarah") is used, not the
// translated meaning (name_id, e.g. "Sapi Betina"): the recap names the surah,
// not its meaning. Same rule as the notification copy — see quranentity.Surah.
func (a *RecapScheduleSource) resolveSurah(ctx context.Context, surah int) (int, string, string) {
	if surah <= 0 {
		return surah, "", ""
	}

	a.mu.RLock()
	cached, ok := a.cache[surah]
	a.mu.RUnlock()

	if ok {
		return surah, cached.SurahNameID, cached.SurahNameArabic
	}

	nameID := ""
	if a.surahs != nil {
		if s, found, err := a.surahs.GetSurahByID(ctx, surah); err == nil && found {
			nameID = s.NameSimple
		}
	}

	nameArabic := quranpkg.SurahByNumber(surah).NameAr

	// Store without the I/O above held under the lock, then re-check so two
	// requests racing on a cold surah resolve the same value rather than one
	// overwriting the other's entry.
	a.mu.Lock()
	if _, exists := a.cache[surah]; !exists {
		a.cache[surah] = recapentity.RecapSchedule{SurahNameID: nameID, SurahNameArabic: nameArabic}
	}
	a.mu.Unlock()

	return surah, nameID, nameArabic
}
