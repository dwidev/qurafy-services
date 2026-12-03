package usecase

import (
	"fmt"
	"strings"

	"qurafy-services/internal/notification/entity"
	"qurafy-services/pkg/i18n"
)

// Message is the rendered text of one notification.
type Message struct {
	Title string
	Body  string
}

// The copy catalogue lives in pkg/i18n/catalog, embedded per language and loaded
// once at start. The text is not in the database so wording can be corrected
// without a migration, and every string can be reviewed in one place against
// BR-NOTIF-3.
//
// The rules these strings follow: never blame, never frighten, never cite a
// count of missed days, never compare the reader with anyone else, never offer a
// subscription, and never mention a note or reflection. A broken streak has no
// entry at all — a kind the catalogue does not define cannot be emitted.
//
// The register is warm and forward-looking: every message names what the reader
// built and invites the next step, and none of them measure the reader against a
// target. Two sentences per body, around 130–175 characters. That ceiling is not
// cosmetic: Android and iOS both truncate a collapsed push body near 180
// characters, and a message whose second sentence is cut off reads worse than a
// short one.
const (
	keyFirstPlan = "notification.firstPlan"

	keyKhatam          = "notification.khatam"
	keyStreak7         = "notification.streak7"
	keyStreak30        = "notification.streak30"
	keyStreak100       = "notification.streak100"
	keyJuz5            = "notification.juz5"
	keyJuz10           = "notification.juz10"
	keyJuz15           = "notification.juz15"
	keyJuz20           = "notification.juz20"
	keyJuz25           = "notification.juz25"
	keyJuz29           = "notification.juz29"
	keyHikmah          = "notification.hikmah"
	keyRecap           = "notification.recap"
	keyGroupTurn       = "notification.group.turn"
	keyGroupRelay      = "notification.group.relayOpened"
	keyGroupJoined     = "notification.group.memberJoined"
	keyGroupInvite     = "notification.group.inviteAccepted"
	keyGroupCompleted  = "notification.group.completed"
	keyKhatamContinued = "notification.khatam.continuedBody"
	keyUnknownSurah    = "notification.khatam.unknownSurah"
)

// achievementKeys maps every kind to its catalogue prefix. A kind that is
// missing here cannot render more than the first-plan fallback, which is the
// same behaviour as the old switch default.
var achievementKeys = map[entity.Kind]string{
	entity.KindFirstPlan:       keyFirstPlan,
	entity.KindKhatamCompleted: keyKhatam,
	entity.KindStreak7:         keyStreak7,
	entity.KindStreak30:        keyStreak30,
	entity.KindStreak100:       keyStreak100,
	entity.KindJuz5:            keyJuz5,
	entity.KindJuz10:           keyJuz10,
	entity.KindJuz15:           keyJuz15,
	entity.KindJuz20:           keyJuz20,
	entity.KindJuz25:           keyJuz25,
	entity.KindJuz29:           keyJuz29,
}

var groupKeys = map[entity.Kind]string{
	entity.KindGroupTurnToday:      keyGroupTurn,
	entity.KindGroupRelayOpened:    keyGroupRelay,
	entity.KindGroupMemberJoined:   keyGroupJoined,
	entity.KindGroupInviteAccepted: keyGroupInvite,
	entity.KindGroupCompleted:      keyGroupCompleted,
}

// khatamContinuedUnknownSurah is the fallback start, kept as a variable so the
// copy test compares against the catalogue instead of a copy of it.
var khatamContinuedUnknownSurah = i18n.T(i18n.LocaleID, keyUnknownSurah)

// Icons mark the category before the title is read. A collapsed push on the lock
// screen shows little more than the title, so the mark is what tells the reader
// at a glance whether this is a verse or a milestone.
//
// Exactly one icon per message, and only ever in the title. An icon in the body
// as well reads as decoration, and the verse body is scripture — it carries no
// icon at all beyond the one marking the message.
//
// The ladder is deliberate: a sprout for the first steps, a full tree for a
// hundred days, a medal at the half-way mark, and confetti reserved for the one
// moment that earns it. Using the loudest mark for everything would spend it.
const (
	iconSprout       = "🌱"
	iconFern         = "🌿"
	iconTree         = "🌳"
	iconBook         = "📖"
	iconMedal        = "🏅"
	iconStar         = "🌟"
	iconMountain     = "🏔️"
	iconParty        = "🎉"
	iconMoon         = "🌙"
	iconCalendarRise = "📈"
	// Group icons are collective, not personal: a people symbol for the shared
	// turn, a handoff for the relay, a door for a new member, and the existing
	// confetti reused for a group completion (the moment is collective, but the
	// celebration is the same shape as a personal khatam).
	iconPeople  = "👥"
	iconHandoff = "🤝"
	iconDoor    = "🚪"
)

var achievementIcons = map[entity.Kind]string{
	entity.KindFirstPlan:       iconSprout,
	entity.KindStreak7:         iconSprout,
	entity.KindStreak30:        iconFern,
	entity.KindStreak100:       iconTree,
	entity.KindJuz5:            iconBook,
	entity.KindJuz10:           iconBook,
	entity.KindJuz15:           iconMedal,
	entity.KindJuz20:           iconMedal,
	entity.KindJuz25:           iconStar,
	entity.KindJuz29:           iconMountain,
	entity.KindKhatamCompleted: iconParty,
}

// groupIcons mirrors achievementIcons for the group kinds. The completed kind
// reuses the confetti already reserved for a khatam: the celebration reads the
// same even though the journey was shared.
var groupIcons = map[entity.Kind]string{
	entity.KindGroupTurnToday:      iconPeople,
	entity.KindGroupRelayOpened:    iconHandoff,
	entity.KindGroupMemberJoined:   iconDoor,
	entity.KindGroupInviteAccepted: iconDoor,
	entity.KindGroupCompleted:      iconParty,
}

// RenderHikmah composes the daily verse message. It is rendered once per date,
// not once per reader, because the message is identical for everyone. The verse
// translation itself is content, not interface copy, and is never translated
// here.
func RenderHikmah(locale i18n.Locale, verse entity.HikmahVerse) Message {
	return Message{
		Title: iconMoon + " " + i18n.T(locale, keyHikmah+".title"),
		Body: i18n.T(locale, keyHikmah+".body",
			verse.TranslationID, verse.SurahName, verse.VerseNumber),
	}
}

// RenderWeeklyRecap composes the Monday-morning summary from the week's numbers.
//
// It names only what the reader did — days, pages, minutes — and never a day the
// reader did not read, so the message counts a week's work without counting its
// gaps (BR-NOTIF-3). The renderer is only ever reached for a non-empty week: an
// empty one is dropped before a row is written, so there is no wording here for a
// week with nothing in it.
func RenderWeeklyRecap(locale i18n.Locale, summary entity.WeeklyRecapSummary) Message {
	return Message{
		Title: iconCalendarRise + " " + i18n.T(locale, keyRecap+".title"),
		Body:  recapBody(locale, summary),
	}
}

// recapBody states the week's shape in one sentence, then invites the reader to
// open the recap. Minutes are dropped when the week held no measured time, so a
// reader who reads without the timer is not told they spent zero minutes.
func recapBody(locale i18n.Locale, summary entity.WeeklyRecapSummary) string {
	switch {
	case summary.TotalPagesRead > 0 && summary.TotalDurationMinutes > 0:
		return i18n.T(locale, keyRecap+".body.pagesMinutes",
			summary.WeekLabel, summary.ActiveDays, summary.TotalPagesRead, summary.TotalDurationMinutes)

	case summary.TotalPagesRead > 0:
		return i18n.T(locale, keyRecap+".body.pages",
			summary.WeekLabel, summary.ActiveDays, summary.TotalPagesRead)

	case summary.TotalDurationMinutes > 0:
		return i18n.T(locale, keyRecap+".body.minutes",
			summary.WeekLabel, summary.ActiveDays, summary.TotalDurationMinutes)

	default:
		return i18n.T(locale, keyRecap+".body.plain", summary.WeekLabel, summary.ActiveDays)
	}
}

// iconFor returns the mark for a kind, or the empty string for a kind the
// catalogue has no icon for. The caller prefixes only when it gets one back, so
// an unlisted kind is rendered without a stray leading space. No unlisted kind
// can reach here in practice: the storage check constraint rejects it.
func iconFor(kind entity.Kind) string {
	return achievementIcons[kind]
}

// RenderAchievement composes an achievement message.
//
// The facts it may use are deliberately limited to the milestone's own fields —
// its value, and for a khatam the point it began at — so the text physically
// cannot reference a remaining target, a deadline, or a count of missed days. An
// unknown kind falls back to the first-plan wording rather than sending nothing,
// but no unknown kind can reach here in the first place: the database check
// constraint rejects it at insert.
func RenderAchievement(locale i18n.Locale, milestone entity.Milestone) Message {
	message := achievementCopy(locale, milestone)

	if icon := iconFor(milestone.Kind); icon != "" {
		message.Title = icon + " " + message.Title
	}

	return message
}

// achievementCopy holds the wording without its icon, so the two can be reviewed
// apart: the icon ladder is a visual decision, the wording is a voice decision,
// and a reviewer checking BR-NOTIF-3 should not have to read past an emoji.
func achievementCopy(locale i18n.Locale, milestone entity.Milestone) Message {
	if milestone.Kind == entity.KindKhatamCompleted {
		return khatamCopy(locale, milestone.Khatam)
	}

	prefix, ok := achievementKeys[milestone.Kind]
	if !ok {
		prefix = keyFirstPlan
	}

	return Message{
		Title: i18n.T(locale, prefix+".title"),
		Body:  i18n.T(locale, prefix+".body"),
	}
}

// khatamCopy chooses the wording a finished plan deserves, from where it began.
//
// A plan that began at Al-Fatihah 1:1 carried the reader through the whole Quran,
// so the full sentence is true. A plan that began anywhere else finished its own
// schedule: it is still a real khatam of the plan, and the wording says so by
// naming the surah it started at rather than claiming a first page the reader
// never opened. A missing name — possible on rows written before the name was
// enriched — falls back to a sentence that stays true without naming a surah.
//
// A nil fact, which only a caller that built the milestone wrongly could produce,
// is treated as the continued form with no name: refusing to name a surah is
// always honest, whereas claiming the first page might not be.
func khatamCopy(locale i18n.Locale, fact *entity.KhatamFact) Message {
	if fact != nil && fact.IsFull {
		return Message{
			Title: i18n.T(locale, keyKhatam+".title"),
			Body:  i18n.T(locale, keyKhatam+".fullBody"),
		}
	}

	start := i18n.T(locale, keyUnknownSurah)
	if fact != nil && fact.StartingSurah != "" {
		start = fact.StartingSurah
	}

	return Message{
		Title: i18n.T(locale, keyKhatam+".title"),
		Body:  i18n.T(locale, keyKhatamContinued, start),
	}
}

// AchievementKinds is every kind the catalogue can render, for the wording lint.
func AchievementKinds() []entity.Kind {
	return []entity.Kind{
		entity.KindFirstPlan,
		entity.KindKhatamCompleted,
		entity.KindStreak7,
		entity.KindStreak30,
		entity.KindStreak100,
		entity.KindJuz5,
		entity.KindJuz10,
		entity.KindJuz15,
	}
}

// GroupKinds is every group kind the catalogue can render, for the wording lint
// and the group copy tests.
func GroupKinds() []entity.Kind {
	return []entity.Kind{
		entity.KindGroupTurnToday,
		entity.KindGroupRelayOpened,
		entity.KindGroupMemberJoined,
		entity.KindGroupInviteAccepted,
		entity.KindGroupCompleted,
	}
}

// RenderGroup composes a group notification. groupName is the free-text group
// name, substituted for the name placeholder. It must never name a member,
// single out anyone who fell behind, or rank members against one another
// (BR-GROUP-3).
func RenderGroup(locale i18n.Locale, kind entity.Kind, groupName string) Message {
	prefix, ok := groupKeys[kind]
	if !ok {
		prefix = keyGroupTurn
	}

	message := Message{
		Title: groupText(locale, prefix+".title", groupName),
		Body:  groupText(locale, prefix+".body", groupName),
	}

	if icon := groupIcons[kind]; icon != "" {
		message.Title = icon + " " + message.Title
	}

	return message
}

// RenderRelayOpened composes the "porsi terbuka" notification with the count of
// portions that just opened, so a batch of N openings is one notification with
// "N portions" rather than N identical notifications (one per portion).
func RenderRelayOpened(locale i18n.Locale, groupName string, count int) Message {
	if count < 1 {
		count = 1
	}

	title := groupText(locale, keyGroupRelay+".title", groupName)
	body := i18n.T(locale, keyGroupRelay+".body", count)

	if icon := groupIcons[entity.KindGroupRelayOpened]; icon != "" {
		title = icon + " " + title
	}

	return Message{Title: title, Body: body}
}

// groupText substitutes the group name only when the template asks for it, so a
// string without a placeholder is never rendered with a stray extra argument.
func groupText(locale i18n.Locale, key, groupName string) string {
	text := i18n.T(locale, key)
	if !strings.Contains(text, "%s") {
		return text
	}

	return fmt.Sprintf(text, truncateGroupName(groupName))
}

// maxGroupNameLen is the ceiling on the free-text group name when it appears in a
// push title. The full name is never truncated anywhere else — the payload and the
// body carry it verbatim — but the title competes with the icon and the prefix for
// the lock screen's short line, and a name with no bound would push the title past
// the point where iOS and Android ellipsize it mid-word.
const maxGroupNameLen = 40

// truncateGroupName bounds a group name for the push title. A name at or under the
// ceiling is returned unchanged; a longer one is cut at a rune boundary and marked
// with an ellipsis so the truncation is visible rather than a silent hard cut.
func truncateGroupName(name string) string {
	runes := []rune(name)
	if len(runes) <= maxGroupNameLen {
		return name
	}

	return string(runes[:maxGroupNameLen]) + "…"
}

// AllCopy returns every string in the catalogue, for the wording lint.
func AllCopy() []string {
	return i18n.AllStrings("notification.")
}

// ForbiddenTerms are the words BR-NOTIF-3 and BR-NOTIF-11 rule out: blame, fear,
// failure counts, comparisons, and subscription offers. The list is blunt on
// purpose; it is a lint, not a grammar. A wording lint test walks the catalogue
// against it, so the rule is enforced rather than merely reviewed.
var ForbiddenTerms = []string{
	// Blame and judgement.
	"gagal", "kegagalan", "terlambat", "malas", "seharusnya",
	"kewajibanmu", "menyesal", "dosa", "hukuman",
	// Failure counts.
	"ketinggalan", "tertinggal", "melewatkan", "hari terlewat",
	// Comparison and ranking.
	"peringkat", "terbaik", "paling rajin", "dibanding",
	"orang lain", "pengguna lain", "peringkatmu",
	// Subscription offers. "pro" alone is deliberately absent: it is a
	// substring of ordinary Indonesian words, so it would flag honest copy.
	"berlangganan", "langganan", "premium", "upgrade",
}
