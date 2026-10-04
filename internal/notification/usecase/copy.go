package usecase

import (
	"strconv"

	"qurafy-services/internal/notification/entity"
)

// Message is the rendered text of one notification.
type Message struct {
	Title string
	Body  string
}

// The copy catalogue. The text lives here rather than in the database so wording
// can be corrected without a migration, and so every string can be reviewed in
// one place against BR-NOTIF-3.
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
	firstPlanTitle = "Langkah pertamamu dimulai"
	firstPlanBody  = "Rencana khatammu sudah siap, dimulai dari halaman pertama. Hari ini bagian pertamamu — jalani dengan tenang, sedikit demi sedikit, dan nikmati setiap bagiannya."

	khatamTitle = "Khatam! Selamat, ya"
	khatamBody  = "Rencana khatammu tuntas, dari halaman pertama sampai halaman terakhir Al-Qur'an. Semoga kebiasaan membaca yang kamu bangun hari ini bertahan jauh setelah rencana ini usai."

	streak7Title   = "Sepekan penuh, tanpa putus"
	streak7Body    = "Tujuh hari berturut-turut kamu membaca tanpa putus. Ritme inilah yang membuat perjalanan panjang terasa ringan. Pertahankan, ya — kamu sedang membangun sesuatu yang baik."
	streak30Title  = "Sebulan penuh, tanpa putus"
	streak30Body   = "Tiga puluh hari kamu menjaga bacaanmu. Ini bukan lagi soal semangat — ini sudah menjadi kebiasaan, dan kebiasaan itulah yang membawamu sejauh ini."
	streak100Title = "Seratus hari, tanpa putus"
	streak100Body  = "Seratus hari kamu membaca tanpa putus. Satu hari demi satu hari, kamu membuktikan bahwa konsistensi memang bisa dibangun — dan kamu yang membangunnya."

	juz5Title  = "Lima juz sudah selesai"
	juz5Body   = "Lima juz kamu tuntaskan, satu bagian demi satu bagian. Perjalananmu sudah berjalan lebih jauh dari yang mungkin kamu sadari — terus melangkah."
	juz10Title = "Sepuluh juz sudah selesai"
	juz10Body  = "Sepuluh juz sudah kamu tuntaskan. Setiap halaman yang kamu baca menumpuk menjadi sesuatu yang besar, dan kamu sedang membangunnya."
	juz15Title = "Separuh perjalanan sudah terlewati"
	juz15Body  = "Lima belas juz selesai — separuh perjalananmu sudah terlewati. Separuh sisanya menunggu dengan tenang, dan kamu sudah tahu cara menjalaninya."

	// The verse body is assembled by RenderHikmah, not written here: it is the
	// translation plus its reference. A closing line is deliberately not appended,
	// because the verse already fills the push body budget on its own
	// (entity.HikmahMaxTranslationChars).
	hikmahTitle = "Mutiara Ayat Hari Ini"

	// The recap body is assembled by RenderWeeklyRecap from the week's numbers.
	// It states the week plainly — days read, pages, minutes — and invites the
	// reader in for the detail. It never names a day missed and never compares the
	// week with a target, so it stays inside BR-NOTIF-3.
	recapTitle = "Rekap mingguanmu siap"
)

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
	iconParty        = "🎉"
	iconMoon         = "🌙"
	iconCalendarRise = "📈"
)

var achievementIcons = map[entity.Kind]string{
	entity.KindFirstPlan:       iconSprout,
	entity.KindStreak7:         iconSprout,
	entity.KindStreak30:        iconFern,
	entity.KindStreak100:       iconTree,
	entity.KindJuz5:            iconBook,
	entity.KindJuz10:           iconBook,
	entity.KindJuz15:           iconMedal,
	entity.KindKhatamCompleted: iconParty,
}

// RenderHikmah composes the daily verse message. It is rendered once per date,
// not once per reader, because the message is identical for everyone.
func RenderHikmah(verse entity.HikmahVerse) Message {
	return Message{
		Title: iconMoon + " " + hikmahTitle,
		Body:  "\"" + verse.TranslationID + "\" (QS. " + verse.SurahName + ": " + strconv.Itoa(verse.VerseNumber) + ")",
	}
}

// RenderWeeklyRecap composes the Monday-morning summary from the week's numbers.
//
// It names only what the reader did — days, pages, minutes — and never a day the
// reader did not read, so the message counts a week's work without counting its
// gaps (BR-NOTIF-3). The renderer is only ever reached for a non-empty week: an
// empty one is dropped before a row is written, so there is no wording here for a
// week with nothing in it.
func RenderWeeklyRecap(summary entity.WeeklyRecapSummary) Message {
	return Message{
		Title: iconCalendarRise + " " + recapTitle,
		Body:  recapBody(summary),
	}
}

// recapBody states the week's shape in one sentence, then invites the reader to
// open the recap. Minutes are dropped when the week held no measured time, so a
// reader who reads without the timer is not told they spent zero minutes.
func recapBody(summary entity.WeeklyRecapSummary) string {
	body := "Pekan " + summary.WeekLabel + ": " + strconv.Itoa(summary.ActiveDays) + " hari membaca"

	if summary.TotalPagesRead > 0 {
		body += ", " + strconv.Itoa(summary.TotalPagesRead) + " halaman"
	}

	if summary.TotalDurationMinutes > 0 {
		body += ", " + strconv.Itoa(summary.TotalDurationMinutes) + " menit"
	}

	return body + ". Buka untuk melihat rinciannya."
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
// The facts it may use are deliberately limited to the milestone value, so the
// text physically cannot reference a remaining target, a deadline, or a count of
// missed days. An unknown kind falls back to the first-plan wording rather than
// sending nothing, but no unknown kind can reach here in the first place: the
// database check constraint rejects it at insert.
func RenderAchievement(kind entity.Kind, value int) Message {
	message := achievementCopy(kind)

	if icon := iconFor(kind); icon != "" {
		message.Title = icon + " " + message.Title
	}

	return message
}

// achievementCopy holds the wording without its icon, so the two can be reviewed
// apart: the icon ladder is a visual decision, the wording is a voice decision,
// and a reviewer checking BR-NOTIF-3 should not have to read past an emoji.
func achievementCopy(kind entity.Kind) Message {
	switch kind {
	case entity.KindFirstPlan:
		return Message{Title: firstPlanTitle, Body: firstPlanBody}

	case entity.KindKhatamCompleted:
		return Message{Title: khatamTitle, Body: khatamBody}

	case entity.KindStreak7:
		return Message{Title: streak7Title, Body: streak7Body}

	case entity.KindStreak30:
		return Message{Title: streak30Title, Body: streak30Body}

	case entity.KindStreak100:
		return Message{Title: streak100Title, Body: streak100Body}

	case entity.KindJuz5:
		return Message{Title: juz5Title, Body: juz5Body}

	case entity.KindJuz10:
		return Message{Title: juz10Title, Body: juz10Body}

	case entity.KindJuz15:
		return Message{Title: juz15Title, Body: juz15Body}

	default:
		return Message{Title: firstPlanTitle, Body: firstPlanBody}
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

// AllCopy returns every string in the catalogue, for the wording lint.
func AllCopy() []string {
	copy := []string{
		firstPlanTitle, firstPlanBody,
		khatamTitle, khatamBody,
		streak7Title, streak7Body,
		streak30Title, streak30Body,
		streak100Title, streak100Body,
		juz5Title, juz5Body,
		juz10Title, juz10Body,
		juz15Title, juz15Body,
		hikmahTitle,
		recapTitle,
	}

	for _, kind := range AchievementKinds() {
		message := RenderAchievement(kind, 0)
		copy = append(copy, message.Title, message.Body)
	}

	// The recap body is assembled at run time, so a sample is rendered here and
	// linted alongside the constants: a banned word slipped into the renderer
	// would otherwise never be seen by the test that walks the catalogue.
	sample := RenderWeeklyRecap(entity.WeeklyRecapSummary{
		WeekLabel:            "1 - 7 Sep 2026",
		ActiveDays:           5,
		TotalPagesRead:       32,
		TotalDurationMinutes: 90,
	})
	copy = append(copy, sample.Title, sample.Body)

	return copy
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
	"berlangganan", "langganan", "qurafy pro", "premium", "upgrade",
	"bayar", "harga", "diskon", "promo",
}
