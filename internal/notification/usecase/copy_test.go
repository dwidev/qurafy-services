package usecase

import (
	"strings"
	"testing"
	"unicode/utf8"

	"qurafy-services/internal/notification/entity"
)

// TestCopyPassesTheWordingLint enforces BR-NOTIF-3 and BR-NOTIF-11 as a rule
// rather than as a review habit: every string the catalogue can produce is
// checked against the banned vocabulary, including the ones assembled by the
// renderers rather than written as constants.
func TestCopyPassesTheWordingLint(t *testing.T) {
	for _, text := range AllCopy() {
		lowered := strings.ToLower(text)

		for _, term := range ForbiddenTerms {
			if strings.Contains(lowered, term) {
				t.Errorf("copy %q contains the forbidden term %q", text, term)
			}
		}
	}
}

// TestEveryAchievementKindRendersSomething guards against a kind the catalogue
// silently falls through, which would ship an achievement with the wrong wording.
func TestEveryAchievementKindRendersSomething(t *testing.T) {
	seen := map[string]bool{}

	for _, kind := range AchievementKinds() {
		message := RenderAchievement(kind, 0)

		if message.Title == "" || message.Body == "" {
			t.Errorf("kind %s rendered an empty message", kind)
		}

		if seen[message.Title] && kind != entity.KindFirstPlan {
			t.Errorf("kind %s reuses another kind's title %q", kind, message.Title)
		}

		seen[message.Title] = true
	}
}

// TestAchievementKindsMatchTheDatabaseConstraint keeps the Go list and the
// check constraint from drifting: a kind the Go side knows but the column
// rejects would fail every insert at runtime.
func TestAchievementKindsMatchTheDatabaseConstraint(t *testing.T) {
	for _, kind := range AchievementKinds() {
		if !entity.IsValidKind(string(kind)) {
			t.Errorf("kind %s is not accepted by the storage constraint", kind)
		}

		if entity.CategoryOf(kind) != entity.CategoryPencapaian {
			t.Errorf("kind %s is not an achievement category", kind)
		}
	}
}

// TestAchievementCopyFitsThePushBodyBudget keeps the bodies inside the band
// §4.11 documents. The lower bound is the point of the band: a one-clause body
// reads as a status line rather than as encouragement, which is the register
// BR-NOTIF-3 asks for. The upper bound is where a collapsed push truncates.
func TestAchievementCopyFitsThePushBodyBudget(t *testing.T) {
	const (
		minBodyRunes  = 110
		maxBodyRunes  = 180
		maxTitleRunes = 40
	)

	for _, kind := range AchievementKinds() {
		message := RenderAchievement(kind, 0)

		if runes := utf8.RuneCountInString(message.Body); runes < minBodyRunes {
			t.Errorf("kind %s: body is %d characters, below the %d floor, so it reads as a status line: %q",
				kind, runes, minBodyRunes, message.Body)
		}

		if runes := utf8.RuneCountInString(message.Body); runes > maxBodyRunes {
			t.Errorf("kind %s: body is %d characters, above the %d ceiling, so a collapsed push truncates it: %q",
				kind, runes, maxBodyRunes, message.Body)
		}

		if runes := utf8.RuneCountInString(message.Title); runes > maxTitleRunes {
			t.Errorf("kind %s: title is %d characters, above the %d ceiling: %q",
				kind, runes, maxTitleRunes, message.Title)
		}
	}
}

// TestWeeklyRecapFitsThePushBudget keeps the recap message inside the same band
// as the rest of the catalogue: a full week of numbers must still fit a
// collapsed push without truncating.
func TestWeeklyRecapFitsThePushBudget(t *testing.T) {
	const (
		maxBodyRunes  = 180
		maxTitleRunes = 40
	)

	// A deliberately long week: a wide date range, and the largest plausible
	// numbers a seven-day span can produce.
	message := RenderWeeklyRecap(entity.WeeklyRecapSummary{
		WeekLabel:            "28 Des 2026 - 3 Jan 2027",
		ActiveDays:           7,
		TotalPagesRead:       604,
		TotalDurationMinutes: 1440,
	})

	if message.Title == "" || message.Body == "" {
		t.Fatal("expected a non-empty recap message")
	}

	if runes := utf8.RuneCountInString(message.Body); runes > maxBodyRunes {
		t.Errorf("recap body is %d characters, above the %d ceiling: %q", runes, maxBodyRunes, message.Body)
	}

	if runes := utf8.RuneCountInString(message.Title); runes > maxTitleRunes {
		t.Errorf("recap title is %d characters, above the %d ceiling: %q", runes, maxTitleRunes, message.Title)
	}

	if !strings.HasPrefix(message.Title, iconCalendarRise+" ") {
		t.Errorf("expected the recap title to open with %q, got %q", iconCalendarRise, message.Title)
	}
}

// TestEveryAchievementKindHasAnIcon keeps a new kind from shipping unmarked. The
// map is separate from the wording switch, so adding a kind in one place and not
// the other would leave a message whose only visual cue is missing.
func TestEveryAchievementKindHasAnIcon(t *testing.T) {
	for _, kind := range AchievementKinds() {
		icon := iconFor(kind)

		if icon == "" {
			t.Errorf("kind %s has no icon, so its push carries no category mark", kind)
			continue
		}

		if runes := utf8.RuneCountInString(icon); runes != 1 {
			t.Errorf("kind %s: icon %q is %d characters, expected exactly one", kind, icon, runes)
		}

		if !strings.HasPrefix(RenderAchievement(kind, 0).Title, icon+" ") {
			t.Errorf("kind %s: rendered title does not open with the icon %q", kind, icon)
		}
	}
}

// TestBodyCarriesNoIcon holds the line that only the title is marked. An icon in
// the body as well is what turns a message from marked into decorated.
func TestBodyCarriesNoIcon(t *testing.T) {
	const icons = "🌱🌿🌳📖🏅🎉🌙"

	for _, kind := range AchievementKinds() {
		if body := RenderAchievement(kind, 0).Body; strings.ContainsAny(body, icons) {
			t.Errorf("kind %s: body carries an icon: %q", kind, body)
		}
	}

	verse := entity.HikmahVerse{
		VerseNumber:   133,
		TranslationID: "Dan bersegeralah kamu kepada ampunan Tuhanmu.",
		SurahName:     "Ali 'Imran",
	}

	if body := RenderHikmah(verse).Body; strings.ContainsAny(body, icons) {
		t.Errorf("hikmah body carries an icon: %q", body)
	}
}

// TestHikmahTitleCarriesItsOwnIcon pins the moon, which is the one mark shared
// by every reader every day and therefore the one most likely to be changed by
// accident.
func TestHikmahTitleCarriesItsOwnIcon(t *testing.T) {
	verse := entity.HikmahVerse{VerseNumber: 1, TranslationID: "Terjemahan.", SurahName: "Al-Fatihah"}

	if title := RenderHikmah(verse).Title; !strings.HasPrefix(title, iconMoon+" ") {
		t.Errorf("expected the hikmah title to open with %q, got %q", iconMoon, title)
	}
}

func TestRenderHikmahCarriesTheReference(t *testing.T) {
	verse := entity.HikmahVerse{
		VerseNumber:   133,
		TranslationID: "Dan bersegeralah kamu kepada ampunan Tuhanmu.",
		SurahName:     "Ali 'Imran",
	}

	message := RenderHikmah(verse)

	if message.Title == "" {
		t.Fatal("expected a title")
	}

	if !strings.Contains(message.Body, verse.TranslationID) {
		t.Errorf("expected the verse text in the body, got %q", message.Body)
	}

	if !strings.Contains(message.Body, "Ali 'Imran: 133") {
		t.Errorf("expected the reference in the body, got %q", message.Body)
	}
}

// TestRenderHikmahNamesTheSurahByItsLatinName pins the choice: the body carries
// the transliterated name the pool provides ("Al-Baqarah"), never the translated
// meaning ("Sapi Betina").
func TestRenderHikmahNamesTheSurahByItsLatinName(t *testing.T) {
	verse := entity.HikmahVerse{
		VerseNumber:   1,
		TranslationID: "Terjemahan.",
		SurahName:     "Al-Baqarah",
	}

	body := RenderHikmah(verse).Body
	if !strings.Contains(body, "Al-Baqarah: 1") {
		t.Errorf("expected the Latin surah name in the body, got %q", body)
	}

	if strings.Contains(body, "Sapi Betina") {
		t.Errorf("expected the translated meaning to stay out of the body, got %q", body)
	}
}
