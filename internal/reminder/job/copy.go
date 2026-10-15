package job

import (
	"fmt"
	"strconv"

	"qurafy-services/internal/reminder/entity"
	"qurafy-services/internal/reminder/usecase"
)

// Message is the rendered text of one reminder.
type Message struct {
	Title string
	Body  string
}

// The copy catalog. The text lives here rather than in the database so wording
// can be corrected without a migration, and so every string can be reviewed in
// one place against BR-REM-5.
//
// The rules these strings follow: never blame, never frighten, never cite a
// count of missed days, never compare the reader with anyone else, and never
// mention a note or reflection. The facts they may use are limited to the
// fields of usecase.ReminderFacts.
//
// The register is informative and specific. A reminder earns its place on the
// lock screen by telling the reader something they did not already know: not
// just "there is reading today", but exactly which passage it covers. Naming the
// passage — the surahs and the verses it runs between — is what turns a nudge
// into an answer, and it is the one thing the schedule already knows that a bare
// "waktunya membaca" withholds.
const (
	dailyTitle = "Waktunya membaca"

	// The daily body is assembled by dailyBody from the day's reading range.
	// Two shapes exist: a reading that stays inside one surah, and one that runs
	// across a surah boundary. Both name the start and the end, so the reader
	// learns the whole passage and not only where it begins.
	dailyBodySameSurah  = "Hari ini %s, dari %s ayat %d sampai %d."
	dailyBodyCrossSurah = "Hari ini %s, dari %s ayat %d sampai %s ayat %d."

	// dailyBodyPlain is the fallback when the schedule carries no usable range:
	// there is a plan but no reading resolved for today. It says something true
	// without inventing a passage.
	dailyBodyPlain = "Luangkan waktu sebentar untuk melanjutkan khatam."

	weekendTitle = "Akhir pekan sudah dekat"
	weekendBody  = "Besok Sabtu. Membaca sedikit lebih awal hari ini membuat akhir pekan terasa lebih lapang."

	behindTitle = "Bacaanmu menunggu"
	behindBody  = "Satu halaman hari ini sudah cukup untuk mengembalikan langkahmu."

	resumeTitle = "Selamat kembali"
	resumeBody  = "Jeda sudah selesai dan jadwalmu sudah disusun ulang, mulai dari tempat terakhir kamu berhenti."
)

// Render composes the message for a reminder kind. An unknown kind falls back
// to the plain daily text rather than sending nothing.
func Render(kind entity.ReminderKind, facts usecase.ReminderFacts) Message {
	switch kind {
	case entity.ReminderKindWeekend:
		return Message{Title: weekendTitle, Body: weekendBody}

	case entity.ReminderKindBehind:
		return Message{Title: behindTitle, Body: behindBody}

	case entity.ReminderKindResume:
		return Message{Title: resumeTitle, Body: resumeBody}

	default:
		return Message{Title: dailyTitle, Body: dailyBody(facts)}
	}
}

// dailyBody composes the daily reminder from the day's reading range.
//
// It degrades rather than guesses. The passage needs a surah and a start verse;
// without both there is nothing concrete to name, so the plain sentence is used
// instead of a half-built range like "dari Al-Baqarah ayat 0". When the end is
// missing the start stands in for it, which reads as a single-verse day rather
// than an open-ended one.
func dailyBody(facts usecase.ReminderFacts) string {
	if facts.Pages <= 0 || facts.StartSurah == "" || facts.StartVerse <= 0 {
		return dailyBodyPlain
	}

	endSurah := facts.EndSurah
	if endSurah == "" {
		endSurah = facts.StartSurah
	}

	endVerse := facts.EndVerse
	if endVerse <= 0 {
		endVerse = facts.StartVerse
	}

	pages := pagesLabel(facts.Pages)

	if endSurah == facts.StartSurah {
		return fmt.Sprintf(dailyBodySameSurah, pages, facts.StartSurah, facts.StartVerse, endVerse)
	}

	return fmt.Sprintf(dailyBodyCrossSurah, pages, facts.StartSurah, facts.StartVerse, endSurah, endVerse)
}

func pagesLabel(pages int) string {
	if pages == 1 {
		return "1 halaman"
	}

	return strconv.Itoa(pages) + " halaman"
}

// AllCopy returns every string in the catalog, for the wording lint.
func AllCopy() []string {
	return []string{
		dailyTitle,
		dailyBodySameSurah,
		dailyBodyCrossSurah,
		dailyBodyPlain,
		weekendTitle,
		weekendBody,
		behindTitle,
		behindBody,
		resumeTitle,
		resumeBody,
	}
}

// ForbiddenTerms are the words BR-REM-5 rules out: blame, fear, failure counts,
// and comparisons. The list is blunt on purpose; it is a lint, not a grammar.
var ForbiddenTerms = []string{
	"gagal",
	"kegagalan",
	"terlambat",
	"malas",
	"seharusnya",
	"kewajibanmu",
	"menyesal",
	"ketinggalan",
	"tertinggal",
	"dosa",
	"hukuman",
}
