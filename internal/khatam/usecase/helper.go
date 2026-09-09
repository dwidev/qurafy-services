package usecase

import (
	"fmt"
	"strconv"
	"time"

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
// Surah+Ayat, Juz, atau Page) ke (surah, ayah) kanonik.
//   - Surah+Ayat: dipakai langsung — paling presisi.
//   - Juz saja: dikonversi via boundary ayat presisi (quranpkg.JuzStart).
//   - Page saja: dikonversi via estimasi interpolasi (quranpkg.ApproxVerseForPage)
//     — APPROXIMATE, karena kita tidak simpan boundary ayat presis per halaman.
func resolveStartPosition(pos entity.ReadingPosition) (surah, ayah int, err error) {
	switch {
	case pos.Surah > 0 && pos.Verse > 0:
		return pos.Surah, pos.Verse, nil
	case pos.Juz > 0:
		return quranpkg.JuzStart(pos.Juz)
	case pos.Page > 0:
		return quranpkg.ApproxVerseForPage(pos.Page)
	default:
		return 0, 0, apperror.WithMessage(apperror.ErrInvalidRequest, "starting position requires surah+verse, juz, or page")
	}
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
