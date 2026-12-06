package job

import (
	"strings"
	"testing"
	"unicode/utf8"

	"qurafy-services/internal/reminder/entity"
	"qurafy-services/internal/reminder/usecase"
	"qurafy-services/pkg/i18n"
)

// TestReminderCopyPassesTheWordingLint enforces BR-REM-5 as a rule rather than a
// review habit: every string the catalog can produce is checked against the
// banned vocabulary, including the ones the daily body assembles at run time.
func TestReminderCopyPassesTheWordingLint(t *testing.T) {
	for _, text := range AllCopy() {
		lowered := strings.ToLower(text)

		for _, term := range ForbiddenTerms {
			if strings.Contains(lowered, term) {
				t.Errorf("copy %q contains the forbidden term %q", text, term)
			}
		}
	}
}

// TestDailyBodyNamesTheReadingRange pins the whole point of the change: the
// daily reminder must tell the reader which passage the day covers, not merely
// that there is reading. Both a single-surah day and a day that crosses a surah
// boundary are named end to end.
func TestDailyBodyNamesTheReadingRange(t *testing.T) {
	sameSurah := usecase.ReminderFacts{
		Pages:      4,
		StartSurah: "Al-Baqarah",
		StartVerse: 25,
		EndSurah:   "Al-Baqarah",
		EndVerse:   28,
	}

	body := Render(i18n.LocaleID, entity.ReminderKindDaily, sameSurah).Body
	if body != "Hari ini 4 halaman, dari Al-Baqarah ayat 25 sampai 28." {
		t.Errorf("unexpected single-surah body: %q", body)
	}

	if !strings.Contains(body, "4 halaman") {
		t.Errorf("expected the page count in the body, got %q", body)
	}

	crossSurah := usecase.ReminderFacts{
		Pages:      3,
		StartSurah: "Al-Baqarah",
		StartVerse: 280,
		EndSurah:   "Ali 'Imran",
		EndVerse:   2,
	}

	body = Render(i18n.LocaleID, entity.ReminderKindDaily, crossSurah).Body
	if body != "Hari ini 3 halaman, dari Al-Baqarah ayat 280 sampai Ali 'Imran ayat 2." {
		t.Errorf("unexpected cross-surah body: %q", body)
	}
}

// TestDailyBodyFallsBackWhenThereIsNoRange keeps a half-known schedule from
// producing a broken sentence: a missing surah or start verse degrades to the
// plain line instead of "dari  ayat 0".
func TestDailyBodyFallsBackWhenThereIsNoRange(t *testing.T) {
	cases := map[string]usecase.ReminderFacts{
		"no surah":       {Pages: 4, StartVerse: 25},
		"no start verse": {Pages: 4, StartSurah: "Al-Baqarah"},
		"no pages":       {StartSurah: "Al-Baqarah", StartVerse: 25},
	}

	for name, facts := range cases {
		if body := Render(i18n.LocaleID, entity.ReminderKindDaily, facts).Body; body != dailyBodyPlain {
			t.Errorf("%s: expected the plain fallback, got %q", name, body)
		}
	}
}

// TestDailyBodySubstitutesAMissingEnd keeps a one-ended range readable: when the
// end is unknown the start stands in for it rather than leaving a dangling
// "sampai".
func TestDailyBodySubstitutesAMissingEnd(t *testing.T) {
	facts := usecase.ReminderFacts{Pages: 1, StartSurah: "An-Nas", StartVerse: 6}

	body := Render(i18n.LocaleID, entity.ReminderKindDaily, facts).Body
	if body != "Hari ini 1 halaman, dari An-Nas ayat 6 sampai 6." {
		t.Errorf("unexpected body for a missing end: %q", body)
	}
}

// TestReminderBodiesFitThePushBudget keeps every body inside the band a
// collapsed push can show. The reminder bodies carry a page count and a passage,
// so the ceiling matters more here than for a plain nudge.
func TestReminderBodiesFitThePushBudget(t *testing.T) {
	const (
		maxBodyRunes  = 180
		maxTitleRunes = 40
	)

	facts := usecase.ReminderFacts{
		Pages:      12,
		StartSurah: "Ali 'Imran",
		StartVerse: 190,
		EndSurah:   "An-Nisa",
		EndVerse:   11,
	}

	kinds := []entity.ReminderKind{
		entity.ReminderKindDaily,
		entity.ReminderKindWeekend,
		entity.ReminderKindBehind,
		entity.ReminderKindResume,
	}

	for _, kind := range kinds {
		message := Render(i18n.LocaleID, kind, facts)

		if message.Title == "" || message.Body == "" {
			t.Errorf("kind %s rendered an empty message", kind)
		}

		if runes := utf8.RuneCountInString(message.Body); runes > maxBodyRunes {
			t.Errorf("kind %s: body is %d characters, above the %d ceiling: %q",
				kind, runes, maxBodyRunes, message.Body)
		}

		if runes := utf8.RuneCountInString(message.Title); runes > maxTitleRunes {
			t.Errorf("kind %s: title is %d characters, above the %d ceiling: %q",
				kind, runes, maxTitleRunes, message.Title)
		}
	}
}
