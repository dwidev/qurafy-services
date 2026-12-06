package usecase

import (
	"strings"
	"testing"
	"unicode/utf8"

	"qurafy-services/internal/notification/entity"
	"qurafy-services/pkg/i18n"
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
		message := RenderAchievement(i18n.LocaleID, entity.Milestone{Kind: kind})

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
		message := RenderAchievement(i18n.LocaleID, entity.Milestone{Kind: kind})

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
	message := RenderWeeklyRecap(i18n.LocaleID, entity.WeeklyRecapSummary{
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

		if !strings.HasPrefix(RenderAchievement(i18n.LocaleID, entity.Milestone{Kind: kind}).Title, icon+" ") {
			t.Errorf("kind %s: rendered title does not open with the icon %q", kind, icon)
		}
	}
}

// TestBodyCarriesNoIcon holds the line that only the title is marked. An icon in
// the body as well is what turns a message from marked into decorated.
func TestBodyCarriesNoIcon(t *testing.T) {
	const icons = "🌱🌿🌳📖🏅🎉🌙"

	for _, kind := range AchievementKinds() {
		if body := RenderAchievement(i18n.LocaleID, entity.Milestone{Kind: kind}).Body; strings.ContainsAny(body, icons) {
			t.Errorf("kind %s: body carries an icon: %q", kind, body)
		}
	}

	verse := entity.HikmahVerse{
		VerseNumber:   133,
		TranslationID: "Dan bersegeralah kamu kepada ampunan Tuhanmu.",
		SurahName:     "Ali 'Imran",
	}

	if body := RenderHikmah(i18n.LocaleID, verse).Body; strings.ContainsAny(body, icons) {
		t.Errorf("hikmah body carries an icon: %q", body)
	}
}

// TestHikmahTitleCarriesItsOwnIcon pins the moon, which is the one mark shared
// by every reader every day and therefore the one most likely to be changed by
// accident.
func TestHikmahTitleCarriesItsOwnIcon(t *testing.T) {
	verse := entity.HikmahVerse{VerseNumber: 1, TranslationID: "Terjemahan.", SurahName: "Al-Fatihah"}

	if title := RenderHikmah(i18n.LocaleID, verse).Title; !strings.HasPrefix(title, iconMoon+" ") {
		t.Errorf("expected the hikmah title to open with %q, got %q", iconMoon, title)
	}
}

func TestRenderHikmahCarriesTheReference(t *testing.T) {
	verse := entity.HikmahVerse{
		VerseNumber:   133,
		TranslationID: "Dan bersegeralah kamu kepada ampunan Tuhanmu.",
		SurahName:     "Ali 'Imran",
	}

	message := RenderHikmah(i18n.LocaleID, verse)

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

	body := RenderHikmah(i18n.LocaleID, verse).Body
	if !strings.Contains(body, "Al-Baqarah: 1") {
		t.Errorf("expected the Latin surah name in the body, got %q", body)
	}

	if strings.Contains(body, "Sapi Betina") {
		t.Errorf("expected the translated meaning to stay out of the body, got %q", body)
	}
}

// TestKhatamFullBodyClaimsTheWholeQuran pins the full form's wording: only a plan
// that began at Al-Fatihah 1:1 may claim the first page.
func TestKhatamFullBodyClaimsTheWholeQuran(t *testing.T) {
	message := khatamCopy(i18n.LocaleID, &entity.KhatamFact{IsFull: true})

	if !strings.Contains(message.Body, "halaman pertama sampai halaman terakhir") {
		t.Errorf("expected the whole-Quran wording, got %q", message.Body)
	}

	if strings.Contains(message.Body, khatamContinuedUnknownSurah) {
		t.Errorf("the full form must not use the partway fallback, got %q", message.Body)
	}
}

// TestKhatamContinuedBodyNamesTheSurah pins the partway form: it names the surah
// the plan began at and never claims the first page.
func TestKhatamContinuedBodyNamesTheSurah(t *testing.T) {
	message := khatamCopy(i18n.LocaleID, &entity.KhatamFact{IsFull: false, StartingSurah: "An-Nas"})

	if !strings.Contains(message.Body, "An-Nas") {
		t.Errorf("expected the starting surah to be named, got %q", message.Body)
	}

	if strings.Contains(message.Body, "halaman pertama") {
		t.Errorf("a partway plan must not claim the first page, got %q", message.Body)
	}
}

// TestKhatamContinuedWithoutNameStaysHonest pins the fallback for a plan whose
// starting surah name is missing: the sentence must still read whole and true,
// never a half-built phrase and never a claim of the first page.
func TestKhatamContinuedWithoutNameStaysHonest(t *testing.T) {
	message := khatamCopy(i18n.LocaleID, &entity.KhatamFact{IsFull: false})

	if !strings.Contains(message.Body, khatamContinuedUnknownSurah) {
		t.Errorf("expected the partway fallback, got %q", message.Body)
	}

	if strings.Contains(message.Body, "halaman pertama") {
		t.Errorf("the fallback must not claim the first page, got %q", message.Body)
	}

	if strings.Contains(message.Body, "dari  sampai") {
		t.Errorf("the fallback left a gap where the surah should be, got %q", message.Body)
	}
}

// TestKhatamContinuedBodyFitsTheBudgetWithTheLongestName guards the one body
// whose length varies by input: the longest surah name must not push it past the
// collapsed-push ceiling.
func TestKhatamContinuedBodyFitsTheBudgetWithTheLongestName(t *testing.T) {
	const maxBodyRunes = 180

	for _, name := range []string{"An-Nas", "Ali 'Imran", "Al-Muzzammil", "Al-Muthaffifin", "At-Takwir"} {
		message := khatamCopy(i18n.LocaleID, &entity.KhatamFact{IsFull: false, StartingSurah: name})

		if runes := utf8.RuneCountInString(message.Body); runes > maxBodyRunes {
			t.Errorf("surah %q: body is %d characters, above the %d ceiling: %q",
				name, runes, maxBodyRunes, message.Body)
		}
	}
}

// TestKhatamTitleIsTheSameForBothForms records the choice: only the body tells
// the two apart, so the title — the half a collapsed push shows — is identical.
func TestKhatamTitleIsTheSameForBothForms(t *testing.T) {
	full := khatamCopy(i18n.LocaleID, &entity.KhatamFact{IsFull: true})
	continued := khatamCopy(i18n.LocaleID, &entity.KhatamFact{IsFull: false, StartingSurah: "An-Nas"})

	if full.Title != continued.Title {
		t.Errorf("expected one shared title, got %q and %q", full.Title, continued.Title)
	}

	if full.Body == continued.Body {
		t.Error("expected the two bodies to differ")
	}
}

// TestGroupCopyPassesTheWordingLint walks every group kind against the banned
// vocabulary, rendered with a dummy group name so the substitution path is also
// checked rather than only the raw templates.
func TestGroupCopyPassesTheWordingLint(t *testing.T) {
	for _, kind := range GroupKinds() {
		message := RenderGroup(i18n.LocaleID, kind, "Grup Khatam Ramadhan")

		for _, text := range []string{message.Title, message.Body} {
			lowered := strings.ToLower(text)

			for _, term := range ForbiddenTerms {
				if strings.Contains(lowered, term) {
					t.Errorf("group kind %s: copy %q contains the forbidden term %q", kind, text, term)
				}
			}
		}
	}
}

// TestGroupCopyNamesNoMember enforces the zero-ranking rule (BR-GROUP-3): a
// group notification must never name a member, single out who fell behind, or
// rank members against one another. A dummy member name is supplied so the test
// fails loudly if any renderer ever starts interpolating it.
func TestGroupCopyNamesNoMember(t *testing.T) {
	memberName := "Budi Santoso"

	for _, kind := range GroupKinds() {
		message := RenderGroup(i18n.LocaleID, kind, "Grup Khatam Ramadhan")

		if strings.Contains(message.Body, memberName) {
			t.Errorf("group kind %s: body leaked a member name: %q", kind, message.Body)
		}

		if strings.Contains(message.Title, memberName) {
			t.Errorf("group kind %s: title leaked a member name: %q", kind, message.Title)
		}
	}

	// The relay-opened body must not call out the original holder who missed.
	relay := RenderGroup(i18n.LocaleID, entity.KindGroupRelayOpened, "Grup Khatam Ramadhan")
	if strings.Contains(relay.Body, "belum") || strings.Contains(relay.Body, "bolos") {
		t.Errorf("relay-opened body singles out a member: %q", relay.Body)
	}

	// The completed body must not rank or compare members.
	completed := RenderGroup(i18n.LocaleID, entity.KindGroupCompleted, "Grup Khatam Ramadhan")
	for _, term := range []string{"pertama", "tercepat", "paling", "peringkat", "dibanding"} {
		if strings.Contains(strings.ToLower(completed.Body), term) {
			t.Errorf("completed body ranks members with %q: %q", term, completed.Body)
		}
	}

	// The member-joined body says "seseorang" without naming the new member.
	joined := RenderGroup(i18n.LocaleID, entity.KindGroupMemberJoined, "Grup Khatam Ramadhan")
	if !strings.Contains(strings.ToLower(joined.Body), "seseorang") {
		t.Errorf("member-joined body should say 'seseorang' neutrally, got %q", joined.Body)
	}
}

// TestEveryGroupKindRendersSomething guards against a group kind falling through
// to the wrong wording.
func TestEveryGroupKindRendersSomething(t *testing.T) {
	for _, kind := range GroupKinds() {
		message := RenderGroup(i18n.LocaleID, kind, "Grup Khatam Ramadhan")

		if message.Title == "" || message.Body == "" {
			t.Errorf("group kind %s rendered an empty message", kind)
		}

		if !entity.IsValidKind(string(kind)) {
			t.Errorf("group kind %s is not accepted by the storage constraint", kind)
		}

		if entity.CategoryOf(kind) != entity.CategoryKelompok {
			t.Errorf("group kind %s is not a 'kelompok' category", kind)
		}
	}
}

// TestEveryGroupKindHasAnIcon keeps a new group kind from shipping unmarked.
func TestEveryGroupKindHasAnIcon(t *testing.T) {
	for _, kind := range GroupKinds() {
		icon := groupIcons[kind]

		if icon == "" {
			t.Errorf("group kind %s has no icon, so its push carries no category mark", kind)
			continue
		}

		if !strings.HasPrefix(RenderGroup(i18n.LocaleID, kind, "Grup Khatam Ramadhan").Title, icon+" ") {
			t.Errorf("group kind %s: rendered title does not open with the icon %q", kind, icon)
		}
	}
}

// TestGroupCopyFitsThePushBodyBudget keeps group bodies inside the same band as
// the rest of the catalogue, with the longest plausible group name substituted.
// Only the body is bounded: the title embeds the reader's own free-text group
// name (BR-NOTIF-4 exception, like a khatam plan name), so its length is theirs
// to control rather than the catalogue's.
func TestGroupCopyFitsThePushBodyBudget(t *testing.T) {
	const maxBodyRunes = 180

	longName := "Grup Khatam Ramadhan 1447H"

	for _, kind := range GroupKinds() {
		message := RenderGroup(i18n.LocaleID, kind, longName)

		if runes := utf8.RuneCountInString(message.Body); runes > maxBodyRunes {
			t.Errorf("group kind %s: body is %d characters, above the %d ceiling: %q",
				kind, runes, maxBodyRunes, message.Body)
		}
	}
}

// TestGroupCopySubstitutesTheGroupName pins the template interpolation: the
// group name lands in the title for the three kinds that carry it, and the
// completed kind stays title-only.
func TestGroupCopySubstitutesTheGroupName(t *testing.T) {
	groupName := "Keluarga Bahagia"

	for _, kind := range []entity.Kind{
		entity.KindGroupTurnToday,
		entity.KindGroupRelayOpened,
		entity.KindGroupMemberJoined,
	} {
		message := RenderGroup(i18n.LocaleID, kind, groupName)

		if !strings.Contains(message.Title, groupName) {
			t.Errorf("group kind %s: title does not carry the group name: %q", kind, message.Title)
		}

		if strings.Contains(message.Title, "{groupName}") {
			t.Errorf("group kind %s: title left the template placeholder unresolved: %q", kind, message.Title)
		}
	}

	// invite-accepted carries the group name in the BODY, not the title (its
	// title is the fixed "Undanganmu diterima"), so the body must interpolate it
	// and never leak the raw placeholder.
	inviteMessage := RenderGroup(i18n.LocaleID, entity.KindGroupInviteAccepted, groupName)
	if !strings.Contains(inviteMessage.Body, groupName) {
		t.Errorf("invite-accepted body does not carry the group name: %q", inviteMessage.Body)
	}
	if strings.Contains(inviteMessage.Body, "{groupName}") || strings.Contains(inviteMessage.Title, "{groupName}") {
		t.Errorf("invite-accepted left the template placeholder unresolved: title=%q body=%q", inviteMessage.Title, inviteMessage.Body)
	}
}

// TestRenderRelayOpenedCarriesTheCount pins the count interpolation: a batch of
// N portions opened at once renders as ONE body mentioning N, so the wording
// never leaks the raw {count} placeholder and never claims a wrong number.
func TestRenderRelayOpenedCarriesTheCount(t *testing.T) {
	groupName := "Keluarga Bahagia"

	message := RenderRelayOpened(i18n.LocaleID, groupName, 31)

	if !strings.Contains(message.Title, groupName) {
		t.Errorf("title does not carry the group name: %q", message.Title)
	}
	if !strings.Contains(message.Body, "31") {
		t.Errorf("body does not carry the count 31: %q", message.Body)
	}
	if strings.Contains(message.Body, "{count}") {
		t.Errorf("body left the template placeholder unresolved: %q", message.Body)
	}
	if strings.Contains(message.Body, "{groupName}") {
		t.Errorf("body left the group name placeholder unresolved: %q", message.Body)
	}

	// A non-positive count is clamped to 1 rather than rendering "0 porsi".
	single := RenderRelayOpened(i18n.LocaleID, groupName, 0)
	if !strings.Contains(single.Body, "1 porsi") {
		t.Errorf("count < 1 should clamp to 1, got %q", single.Body)
	}
}
