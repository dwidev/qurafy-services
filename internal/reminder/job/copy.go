package job

import (
	"qurafy-services/internal/reminder/entity"
	"qurafy-services/internal/reminder/usecase"
	"qurafy-services/pkg/i18n"
)

// Message is the rendered text of one reminder.
type Message struct {
	Title string
	Body  string
}

// The copy catalog lives in pkg/i18n/catalog, embedded per language and loaded
// once at start. The text is not in the database so wording can be corrected
// without a migration, and every string can be reviewed in one place against
// BR-REM-5.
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
	keyDailyTitle      = "reminder.daily.title"
	keyDailySameSurah  = "reminder.daily.bodySameSurah"
	keyDailyCrossSurah = "reminder.daily.bodyCrossSurah"
	keyDailyPlain      = "reminder.daily.bodyPlain"
	keyPagesOne        = "reminder.daily.pagesOne"
	keyPagesMany       = "reminder.daily.pagesMany"
	keyWeekendTitle    = "reminder.weekend.title"
	keyWeekendBody     = "reminder.weekend.body"
	keyBehindTitle     = "reminder.behind.title"
	keyBehindBody      = "reminder.behind.body"
	keyResumeTitle     = "reminder.resume.title"
	keyResumeBody      = "reminder.resume.body"
)

// dailyBodyPlain is the fallback sentence, kept as a variable so the wording
// lint and the fallback test compare against the catalogue instead of a copy.
var dailyBodyPlain = i18n.T(i18n.LocaleID, keyDailyPlain)

// Render composes the message for a reminder kind in the reader's language. An
// unknown kind falls back to the plain daily text rather than sending nothing.
func Render(locale i18n.Locale, kind entity.ReminderKind, facts usecase.ReminderFacts) Message {
	switch kind {
	case entity.ReminderKindWeekend:
		return Message{Title: i18n.T(locale, keyWeekendTitle), Body: i18n.T(locale, keyWeekendBody)}

	case entity.ReminderKindBehind:
		return Message{Title: i18n.T(locale, keyBehindTitle), Body: i18n.T(locale, keyBehindBody)}

	case entity.ReminderKindResume:
		return Message{Title: i18n.T(locale, keyResumeTitle), Body: i18n.T(locale, keyResumeBody)}

	default:
		return Message{Title: i18n.T(locale, keyDailyTitle), Body: dailyBody(locale, facts)}
	}
}

// dailyBody composes the daily reminder from the day's reading range.
//
// It degrades rather than guesses. The passage needs a surah and a start verse;
// without both there is nothing concrete to name, so the plain sentence is used
// instead of a half-built range like "dari Al-Baqarah ayat 0". When the end is
// missing the start stands in for it, which reads as a single-verse day rather
// than an open-ended one.
func dailyBody(locale i18n.Locale, facts usecase.ReminderFacts) string {
	if facts.Pages <= 0 || facts.StartSurah == "" || facts.StartVerse <= 0 {
		return i18n.T(locale, keyDailyPlain)
	}

	endSurah := facts.EndSurah
	if endSurah == "" {
		endSurah = facts.StartSurah
	}

	endVerse := facts.EndVerse
	if endVerse <= 0 {
		endVerse = facts.StartVerse
	}

	pages := pagesLabel(locale, facts.Pages)

	if endSurah == facts.StartSurah {
		return i18n.T(locale, keyDailySameSurah, pages, facts.StartSurah, facts.StartVerse, endVerse)
	}

	return i18n.T(locale, keyDailyCrossSurah, pages, facts.StartSurah, facts.StartVerse, endSurah, endVerse)
}

func pagesLabel(locale i18n.Locale, pages int) string {
	if pages == 1 {
		return i18n.T(locale, keyPagesOne)
	}

	return i18n.T(locale, keyPagesMany, pages)
}

// AllCopy returns every string in the catalog, for the wording lint.
func AllCopy() []string {
	return i18n.AllStrings("reminder.")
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
