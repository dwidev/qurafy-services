package usecase

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"

	"qurafy-services/internal/khatam/entity"
	"qurafy-services/pkg/apperror"
	quranpkg "qurafy-services/pkg/quran"
	"qurafy-services/pkg/timeutil"
)

// EnrichPosition mengisi field derived (Juz, Page, SurahName) dari sumber
// kebenaran Surah+Verse — BUKAN dari Page lagi (backend-requirements.md §2.7-§2.8).
// Juz presisi 100%. Page approximate (lihat pkg/quran.PageForGlobalIndex).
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
	pos.SurahName = quranpkg.SurahByNumber(pos.Surah).NameEn

	return pos
}

func enrichPositionPtr(pos *entity.ReadingPosition) *entity.ReadingPosition {
	if pos == nil {
		return nil
	}

	enriched := EnrichPosition(*pos)
	return &enriched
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
// (backend-requirements.md §2.8). No overlap: hari berikutnya mulai dari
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
			DayNumber:     day,
			ScheduledDate: currentDate,
			StartPosition: buildPositionFromVerse(startSurah, startAyah),
			EndPosition:   buildPositionFromVerse(endSurah, endAyah),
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
// hard boundary completion (backend-requirements.md §2.2, §2.7-§2.8).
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

	for _, s := range sessions {
		if s.DurationSeconds != nil {
			totalDuration += *s.DurationSeconds
		}
		if s.EndPosition != nil {
			lastReadPos = s.EndPosition
		}
	}

	return &entity.SessionSummary{
		SessionCount:         len(sessions),
		TotalDurationSeconds: totalDuration,
		LastReadPosition:     lastReadPos,
	}
}

func isFinalKhatamVerse(pos entity.ReadingPosition) bool {
	return pos.Surah == 114 && pos.Verse == 6
}

const defaultSecondsPerVerse = 15

func estimatedReadingSeconds(verseCount int) int {
	return verseCount * defaultSecondsPerVerse
}

func estimatedReadingMinutes(verseCount int) int {
	seconds := estimatedReadingSeconds(verseCount)
	minutes := (seconds + 59) / 60
	if minutes == 0 {
		minutes = 1
	}
	return minutes
}

func EstimatedReading(verseCount int) string {
	totalMinutes := estimatedReadingMinutes(verseCount)

	hours := totalMinutes / 60
	minutes := totalMinutes % 60

	if hours == 0 {
		return strconv.Itoa(minutes) + "m"
	}
	if minutes == 0 {
		return strconv.Itoa(hours) + "j"
	}
	return strconv.Itoa(hours) + "j " + strconv.Itoa(minutes) + "m"
}

func resolveRequestID(raw *string) string {
	if raw != nil && strings.TrimSpace(*raw) != "" {
		val := strings.TrimSpace(*raw)
		if _, err := uuid.Parse(val); err == nil {
			return val
		}
		return uuid.NewSHA1(uuid.NameSpaceOID, []byte(val)).String()
	}
	return uuid.NewString()
}
