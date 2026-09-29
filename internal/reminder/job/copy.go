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
const (
	dailyTitle            = "Waktunya membaca"
	dailyBodyWithSchedule = "Hari ini %s, mulai dari %s."
	dailyBodyPlain        = "Luangkan waktu sebentar untuk melanjutkan khatam."
	weekendTitle          = "Akhir pekan sudah dekat"
	weekendBody           = "Besok Sabtu. Membaca sedikit lebih awal hari ini membuat akhir pekan terasa lebih lapang."
	behindTitle           = "Bacaanmu menunggu"
	behindBody            = "Satu halaman hari ini sudah cukup untuk mengembalikan langkahmu."
	resumeTitle           = "Selamat kembali"
	resumeBody            = "Jeda sudah selesai dan jadwalmu sudah disusun ulang, mulai dari tempat terakhir kamu berhenti."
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

func dailyBody(facts usecase.ReminderFacts) string {
	if facts.SurahName == "" || facts.Pages <= 0 {
		return dailyBodyPlain
	}

	return fmt.Sprintf(dailyBodyWithSchedule, pagesLabel(facts.Pages), facts.SurahName)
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
		dailyBodyWithSchedule,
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
