package usecase

import (
	"context"
	"fmt"
	"strings"
	"time"

	"qurafy-services/internal/khatam/entity"
	"qurafy-services/pkg/apperror"
	quranpkg "qurafy-services/pkg/quran"
	"qurafy-services/pkg/requestid"
	"qurafy-services/pkg/timeutil"
)

// errPlanNotFound is the single not-found error for a plan that does not exist
// or is not owned by the caller. The two cases share one error on purpose: a
// distinct "forbidden" would let a caller probe for other readers' plan ids
// (SEC-AC-1).
var errPlanNotFound = apperror.New("KHATAM_PLAN_NOT_FOUND", "khatam plan is not found", 404)

// errScheduleNotFound is the same not-found discipline for schedules.
var errScheduleNotFound = apperror.New("KHATAM_SCHEDULE_NOT_FOUND", "schedule not found", 404)

// ownedPlan loads a plan by id and fails with not-found unless userID owns it.
// Every client-facing entry point that takes a plan id from the request must
// go through here, so a plan id belonging to another reader can neither be read
// nor mutated (SEC-AC-1).
func (s *Service) ownedPlan(ctx context.Context, planID, userID string) (entity.KhatamPlan, error) {
	if strings.TrimSpace(planID) == "" || strings.TrimSpace(userID) == "" {
		return entity.KhatamPlan{}, errPlanNotFound
	}

	plan, ok, err := s.plans.FindByIDForUser(ctx, planID, userID)
	if err != nil {
		return entity.KhatamPlan{}, err
	}

	if !ok {
		return entity.KhatamPlan{}, errPlanNotFound
	}

	return plan, nil
}

// ownedSchedule loads a schedule by id and fails with not-found unless the
// caller owns the plan it belongs to. Ownership lives on the plan, so the
// repository resolves it through a join (SEC-AC-1).
func (s *Service) ownedSchedule(ctx context.Context, scheduleID, userID string) (entity.PlanSchedule, error) {
	if strings.TrimSpace(scheduleID) == "" || strings.TrimSpace(userID) == "" {
		return entity.PlanSchedule{}, errScheduleNotFound
	}

	schedule, ok, err := s.schedules.FindByIDForUser(ctx, scheduleID, userID)
	if err != nil {
		return entity.PlanSchedule{}, err
	}

	if !ok {
		return entity.PlanSchedule{}, errScheduleNotFound
	}

	return schedule, nil
}

// EnrichPosition mengisi field derived (Juz, Page, SurahNameID, SurahNameArabic)
// dari sumber kebenaran Surah+Verse — BUKAN dari Page lagi
// (docs/core/backend-requirements.md §2.7-§2.8). Juz presisi 100%; Page
// approximate (lihat pkg/quran.PageForGlobalIndex).
func EnrichPosition(pos entity.ReadingPosition) entity.ReadingPosition {
	if pos.Surah < 1 || pos.Verse < 1 {
		return pos
	}

	idx, err := quranpkg.GlobalVerseIndex(pos.Surah, pos.Verse)
	if err != nil {
		return pos
	}

	pos.Juz = quranpkg.JuzForGlobalIndex(idx)
	pos.Page = quranpkg.PageForGlobalIndex(idx)

	meta := quranpkg.SurahByNumber(pos.Surah)
	pos.SurahNameID = meta.NameEn
	pos.SurahNameArabic = meta.NameAr

	return pos
}

// resolveStartPosition menerjemahkan input starting position klien (§5.2 PRD:
// Surah+Ayat, Juz, atau Page) ke (surah, ayah) kanonik dengan validasi ketat
// terhadap konflik dan inkonsistensi data antar field.
func resolveStartPosition(pos entity.ReadingPosition) (surah, ayah int, err error) {
	hasSurah := pos.Surah > 0
	hasVerse := pos.Verse > 0
	hasPage := pos.Page > 0
	hasJuz := pos.Juz > 0

	// Case 0: Posisi kosong default ke awal Al-Qur'an (Al-Fatihah 1:1)
	if !hasSurah && !hasVerse && !hasPage && !hasJuz {
		return 1, 1, nil
	}

	// Validasi parsial Surah / Verse
	if hasSurah && !hasVerse {
		return 0, 0, apperror.WithMessage(apperror.ErrInvalidRequest, "both surah and verse must be provided")
	}
	if !hasSurah && hasVerse {
		return 0, 0, apperror.WithMessage(apperror.ErrInvalidRequest, "both surah and verse must be provided")
	}

	// Case 1: Surah + Verse diberikan (titik mulai paling presisi)
	if hasSurah && hasVerse {
		if pos.Surah < 1 || pos.Surah > 114 {
			return 0, 0, apperror.WithMessage(apperror.ErrInvalidRequest, "surah must be between 1 and 114")
		}

		surahMeta := quranpkg.SurahByNumber(pos.Surah)
		if pos.Verse < 1 || pos.Verse > surahMeta.Verses {
			return 0, 0, apperror.WithMessage(apperror.ErrInvalidRequest, fmt.Sprintf("verse must be between 1 and %d for surah %d", surahMeta.Verses, pos.Surah))
		}

		idx, err := quranpkg.GlobalVerseIndex(pos.Surah, pos.Verse)
		if err != nil {
			return 0, 0, apperror.WithMessage(apperror.ErrInvalidRequest, err.Error())
		}

		if hasPage {
			expectedPage := quranpkg.PageForGlobalIndex(idx)
			if pos.Page != expectedPage {
				return 0, 0, apperror.WithMessage(apperror.ErrInvalidRequest, fmt.Sprintf("conflicting startPosition: page %d does not match surah %d verse %d (expected page %d)", pos.Page, pos.Surah, pos.Verse, expectedPage))
			}
		}

		if hasJuz {
			expectedJuz := quranpkg.JuzForGlobalIndex(idx)
			if pos.Juz != expectedJuz {
				return 0, 0, apperror.WithMessage(apperror.ErrInvalidRequest, fmt.Sprintf("conflicting startPosition: juz %d does not match surah %d verse %d (expected juz %d)", pos.Juz, pos.Surah, pos.Verse, expectedJuz))
			}
		}

		return pos.Surah, pos.Verse, nil
	}

	// Case 2: Halaman diberikan (tanpa surah/verse)
	if hasPage {
		if hasJuz {
			return 0, 0, apperror.WithMessage(apperror.ErrInvalidRequest, "conflicting startPosition: provide either page or juz, not both")
		}
		if pos.Page < 1 || pos.Page > quranpkg.TotalPages {
			return 0, 0, apperror.WithMessage(apperror.ErrInvalidRequest, "page must be between 1 and 604")
		}
		return quranpkg.ApproxVerseForPage(pos.Page)
	}

	// Case 3: Juz diberikan (tanpa surah/verse/page)
	if hasJuz {
		if pos.Juz < 1 || pos.Juz > 30 {
			return 0, 0, apperror.WithMessage(apperror.ErrInvalidRequest, "juz must be between 1 and 30")
		}
		return quranpkg.JuzStart(pos.Juz)
	}

	return 0, 0, apperror.WithMessage(apperror.ErrInvalidRequest, "starting position requires surah+verse, juz, or page")
}

// GenerateSchedules membangun satu PlanSchedule per hari dari start sampai
// akhir Al-Qur'an (An-Nas:6), dibagi rata secara AYAT (bukan page) antara
// startDate dan targetDate (inklusif). Sisa pembagian dialokasikan ke
// hari-hari PERTAMA, dan hari terakhir dijamin presisi landing di ayat 6236
// (docs/core/backend-requirements.md §2.8). No overlap: hari berikutnya mulai dari
// ayat setelah akhir hari sebelumnya.
func GenerateSchedules(start entity.ReadingPosition, startDate, targetDate time.Time) ([]entity.PlanSchedule, error) {
	startIdx, err := quranpkg.GlobalVerseIndex(start.Surah, start.Verse)
	if err != nil {
		return nil, apperror.WithMessage(apperror.ErrInvalidRequest, "start position must resolve to a valid surah:verse")
	}

	days := timeutil.DaysInclusive(startDate, targetDate)
	if days <= 0 {
		return nil, apperror.WithMessage(apperror.ErrInvalidRequest, "date range must be at least one day")
	}

	remainingVerses := quranpkg.TotalVerses - startIdx + 1
	if remainingVerses < days {
		return nil, apperror.WithMessage(apperror.ErrInvalidRequest, "not enough remaining verses for the given date range")
	}

	baseVersesPerDay := remainingVerses / days
	remainder := remainingVerses % days // dialokasikan ke `remainder` hari PERTAMA

	schedules := make([]entity.PlanSchedule, 0, days)
	cursor := startIdx
	currentDate := timeutil.DateOnly(startDate)

	for day := 1; day <= days; day++ {
		verseCount := baseVersesPerDay
		if day <= remainder {
			verseCount++
		}

		dayStartIdx := cursor
		dayEndIdx := dayStartIdx + verseCount - 1

		startSurah, startAyah, err := quranpkg.VerseFromGlobalIndex(dayStartIdx)
		if err != nil {
			return nil, err
		}

		endSurah, endAyah, err := quranpkg.VerseFromGlobalIndex(dayEndIdx)
		if err != nil {
			return nil, err
		}

		schedules = append(schedules, entity.PlanSchedule{
			DayNumber:        day,
			ScheduledDate:    currentDate,
			StartPosition:    buildPositionFromVerse(startSurah, startAyah),
			EndPosition:      buildPositionFromVerse(endSurah, endAyah),
			VerseCount:       verseCount,
			EstimatedReading: quranpkg.EstimatedReading(verseCount),
		})

		cursor = dayEndIdx + 1 // NO OVERLAP — hari berikutnya mulai dari ayat setelahnya
		currentDate = currentDate.Add(24 * time.Hour)
	}

	// Guard wajib: hari terakhir harus persis landing di An-Nas:6 (global index 6236).
	last := schedules[len(schedules)-1]

	lastIdx, err := quranpkg.GlobalVerseIndex(last.EndPosition.Surah, last.EndPosition.Verse)
	if err != nil {
		return nil, err
	}

	if lastIdx != quranpkg.TotalVerses {
		return nil, fmt.Errorf("schedule generation drift: last verse landed at global index %d, expected %d", lastIdx, quranpkg.TotalVerses)
	}

	return schedules, nil
}

func buildPositionFromVerse(surah, ayah int) entity.ReadingPosition {
	return EnrichPosition(entity.ReadingPosition{Surah: surah, Verse: ayah})
}

// nextPosition mengembalikan posisi 1 ayat setelah posisi yang diberikan —
// dipakai regenerate untuk resume dari ayat setelah bacaan terakhir yang
// sudah completed (bukan +1 page seperti sebelumnya).
func nextPosition(position entity.ReadingPosition) entity.ReadingPosition {
	idx, err := quranpkg.GlobalVerseIndex(position.Surah, position.Verse)
	if err != nil {
		return position
	}

	nextIdx := idx + 1
	if nextIdx > quranpkg.TotalVerses {
		nextIdx = quranpkg.TotalVerses
	}

	surah, ayah, err := quranpkg.VerseFromGlobalIndex(nextIdx)
	if err != nil {
		return position
	}

	return buildPositionFromVerse(surah, ayah)
}

// ComparePositions membandingkan dua posisi berdasarkan Global Verse Index.
// Mengembalikan -1 jika p1 < p2, 0 jika p1 == p2, 1 jika p1 > p2.
func ComparePositions(p1, p2 entity.ReadingPosition) (int, error) {
	idx1, err := quranpkg.GlobalVerseIndex(p1.Surah, p1.Verse)
	if err != nil {
		return 0, err
	}

	idx2, err := quranpkg.GlobalVerseIndex(p2.Surah, p2.Verse)
	if err != nil {
		return 0, err
	}

	if idx1 < idx2 {
		return -1, nil
	}
	if idx1 > idx2 {
		return 1, nil
	}

	return 0, nil
}

// withinBoundary membandingkan posisi via GLOBAL VERSE INDEX, bukan Page —
// Page sekarang cuma approximate/display, tidak aman dipakai untuk validasi
// hard boundary completion (docs/core/backend-requirements.md §2.2, §2.7-§2.8).
func withinBoundary(value, start, end entity.ReadingPosition) (bool, error) {
	valueIdx, err := quranpkg.GlobalVerseIndex(value.Surah, value.Verse)
	if err != nil {
		return false, err
	}

	startIdx, err := quranpkg.GlobalVerseIndex(start.Surah, start.Verse)
	if err != nil {
		return false, err
	}

	endIdx, err := quranpkg.GlobalVerseIndex(end.Surah, end.Verse)
	if err != nil {
		return false, err
	}

	return valueIdx >= startIdx && valueIdx <= endIdx, nil
}

func ComputeSessionSummary(sessions []entity.ReadingSession) *entity.SessionSummary {
	if len(sessions) == 0 {
		return nil
	}

	totalDuration := 0
	var lastReadPos *entity.ReadingPosition
	maxEndIdx := 0

	for _, s := range sessions {
		if s.DurationSeconds != nil {
			totalDuration += *s.DurationSeconds
		}
		if s.EndPosition == nil {
			continue
		}

		lastReadPos = s.EndPosition

		idx, err := quranpkg.GlobalVerseIndex(s.EndPosition.Surah, s.EndPosition.Verse)
		if err == nil && idx > maxEndIdx {
			maxEndIdx = idx
		}
	}

	return &entity.SessionSummary{
		SessionCount:     len(sessions),
		TotalDuration:    timeutil.NewDuration(totalDuration),
		LastReadPosition: lastReadPos,
		ResumePosition:   resumePositionAfter(maxEndIdx),
	}
}

// resumePositionAfter mengembalikan ayat setelah indeks global terakhir yang
// terbaca, dengan page/juz/nama surah sudah diisi. Memakai ujung TERJAUH (bukan
// sesi terakhir) supaya definisinya sama dengan validasi kelanjutan di
// CreateSession. nil bila belum ada bacaan atau sudah sampai ayat terakhir.
func resumePositionAfter(lastReadGlobalIndex int) *entity.ReadingPosition {
	if lastReadGlobalIndex < 1 || lastReadGlobalIndex >= quranpkg.TotalVerses {
		return nil
	}

	surah, ayah, err := quranpkg.VerseFromGlobalIndex(lastReadGlobalIndex + 1)
	if err != nil {
		return nil
	}

	pos := EnrichPosition(entity.ReadingPosition{Surah: surah, Verse: ayah})
	return &pos
}

func isFinalKhatamVerse(pos entity.ReadingPosition) bool {
	return pos.Surah == 114 && pos.Verse == 6
}

func resolveRequestID(raw *string) string {
	return requestid.Resolve(raw)
}
