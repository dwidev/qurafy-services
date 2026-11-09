package usecase

import (
	"strconv"
	"strings"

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

	// The khatam has two forms, chosen by where the plan began. "Full" is only
	// true when the plan started at Al-Fatihah 1:1; a plan that began mid-Quran
	// finished its own schedule, not the whole Quran, so the wording names the
	// surah it started at instead of claiming the first page. The title is the
	// same either way — only the body differs.
	khatamTitle    = "Khatam! Selamat, ya"
	khatamFullBody = "Rencana khatammu tuntas, dari halaman pertama sampai halaman terakhir Al-Qur'an. Semoga kebiasaan membaca yang kamu bangun hari ini bertahan jauh setelah rencana ini usai."
	// The continued body is assembled from a prefix and a tail so the starting
	// surah drops into the middle. The tail is shared verbatim with the full form,
	// so the closing sentence never drifts between the two.
	khatamContinuedPrefix = "Rencana khatammu tuntas, dari "
	khatamContinuedTail   = " sampai halaman terakhir Al-Qur'an. Semoga kebiasaan membaca yang kamu bangun hari ini bertahan jauh setelah rencana ini usai."
	// khatamContinuedUnknownSurah is the fallback for a plan whose starting surah
	// name is missing, which can happen on rows written before the name was
	// enriched. It stays true without naming a surah: it never claims the first
	// page, and it fits the same push-body budget as a named surah.
	khatamContinuedUnknownSurah = "titik awalmu"

	streak7Title   = "Sepekan penuh, tanpa putus"
	streak7Body    = "Tujuh hari berturut-turut kamu membaca tanpa putus. Ritme inilah yang membuat perjalanan panjang terasa ringan. Pertahankan, ya — kamu sedang membangun sesuatu yang baik."
	streak30Title  = "Sebulan penuh, tanpa putus"
	streak30Body   = "Tiga puluh hari kamu menjaga bacaanmu. Ini bukan lagi soal semangat — ini sudah menjadi kebiasaan, dan kebiasaan itulah yang membawamu sejauh ini."
	streak100Title = "Seratus hari, tanpa putus"
	streak100Body  = "Seratus hari kamu membaca tanpa putus. Satu hari demi satu hari, kamu membuktikan bahwa konsistensi memang bisa dibangun — dan kamu yang membangunnya."

	// Plan-specific juz achievement copy
	juz5Title  = "Lima juz telah selesai"
	juz5Body   = "Alhamdulillah, lima juz sudah tuntas kamu baca. Langkah awalmu kini semakin kokoh dan bermakna. Teruslah melangkah dengan tenang setiap harinya."
	juz10Title = "Sepuluh juz telah selesai"
	juz10Body  = "Alhamdulillah, Sepuluh juz telah selesai kamu baca di rencana ini. Sepertiga perjalanan khatammu sudah terlewati dengan indah. Jaga ritme bacaan ini dengan konsisten."
	juz15Title = "Separuh perjalanan telah tuntas"
	juz15Body  = "Alhamdulillah, Lima belas juz telah selesai, menandai separuh perjalanan rencanamu. Kamu sudah membuktikan komitmenmu sejauh ini. Lanjutkan sisa perjalanan dengan tenang."
	juz20Title = "Dua puluh juz telah terlewati"
	juz20Body  = "Alhamdulillah, Dua puluh juz sudah berhasil kamu tuntaskan. Dua pertiga Al-Qur'an kini telah kamu arungi bersama rencanamu. Semangatmu semakin dekat menuju garis akhir."
	juz25Title = "Dua puluh lima juz telah selesai"
	juz25Body  = "Alhamdulillah, Luar biasa, dua puluh lima juz telah kamu baca. Hanya tersisa sedikit langkah lagi menuju akhir perjalanan rencanamu. Nikmati setiap ayat yang kamu lantunkan."
	juz29Title = "Puncak perjalanan, juz 29 tuntas"
	juz29Body  = "Alhamdulillah, Satu juz lagi menuju khatam. Dua puluh sembilan juz telah kamu daki hingga puncaknya. Bersiaplah menuntaskan langkah terakhir dalam rencanamu dengan penuh syukur."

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

	// Group copy (Khatam Bareng). {groupName} is the free-text group name, which
	// is allowed on the lock screen (BR-NOTIF-4 exception, same as a khatam plan
	// name). No member is ever named, no one is singled out for falling behind,
	// and there is no ranking or comparison between members (BR-GROUP-3,
	// BR-NOTIF-14).
	groupTurnTitle = "Giliranmu di {groupName}"
	groupTurnBody  = "Hari ini porsi estafetmu. Baca kapan saja hari ini — yang penting selesai sebelum hari berganti."

	groupRelayOpenedTitle = "Porsi terbuka di {groupName}"
	// {count} adalah jumlah porsi yang terbuka sekaligus; diganti angka lewat
	// RenderRelayOpened. Satu event "N porsi terbuka" cukup satu notif per
	// anggota, bukan satu notif per porsi (§10.2).
	groupRelayOpenedBody = "Ada {count} porsi estafet yang siap diambil alih. Bila kamu sempat, ambillah — bantu kelompokmu melangkah."

	groupMemberJoinedTitle = "Anggota baru di {groupName}"
	groupMemberJoinedBody  = "Seseorang telah bergabung. Porsi bacaan kelompokmu sudah diperbarui — cek porsi terbarumu, ya."

	// Invite-accepted is the host-only sibling of member-joined, used when someone
	// joins a group that has NOT started yet (accepting an invitation or using the
	// invite code). The member-joined body ("porsi bacaan sudah diperbarui") would
	// be false here — there are no portions yet — so the wording stays about the
	// group filling up, not about portions. It is neutral ("seseorang bergabung")
	// because the door is the invite code, which may be a personal invitation or a
	// shared link; the host is the only one who needs to know the roster grew.
	groupInviteAcceptedTitle = "Undanganmu diterima"
	groupInviteAcceptedBody  = "Seseorang bergabung ke {groupName}. Kelompokmu bertambah satu anggota — saat waktunya tiba, perjalanan akan dibagi bersama."

	groupCompletedTitle = "Khatam Bareng tuntas!"
	groupCompletedBody  = "Kelompokmu menuntaskan bacaan bersama. Terima kasih sudah menempuh perjalanan ini selangkah demi selangkah."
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
// The facts it may use are deliberately limited to the milestone's own fields —
// its value, and for a khatam the point it began at — so the text physically
// cannot reference a remaining target, a deadline, or a count of missed days. An
// unknown kind falls back to the first-plan wording rather than sending nothing,
// but no unknown kind can reach here in the first place: the database check
// constraint rejects it at insert.
func RenderAchievement(milestone entity.Milestone) Message {
	message := achievementCopy(milestone)

	if icon := iconFor(milestone.Kind); icon != "" {
		message.Title = icon + " " + message.Title
	}

	return message
}

// achievementCopy holds the wording without its icon, so the two can be reviewed
// apart: the icon ladder is a visual decision, the wording is a voice decision,
// and a reviewer checking BR-NOTIF-3 should not have to read past an emoji.
func achievementCopy(milestone entity.Milestone) Message {
	switch milestone.Kind {
	case entity.KindFirstPlan:
		return Message{Title: firstPlanTitle, Body: firstPlanBody}

	case entity.KindKhatamCompleted:
		return khatamCopy(milestone.Khatam)

	case entity.KindStreak7:
		return Message{Title: streak7Title, Body: streak7Body}

	case entity.KindStreak30:
		return Message{Title: streak30Title, Body: streak30Body}

	case entity.KindStreak100:
		return Message{Title: streak100Title, Body: streak100Body}

	// Plan-specific juz achievements
	case entity.KindJuz5:
		return Message{Title: juz5Title, Body: juz5Body}

	case entity.KindJuz10:
		return Message{Title: juz10Title, Body: juz10Body}

	case entity.KindJuz15:
		return Message{Title: juz15Title, Body: juz15Body}

	case entity.KindJuz20:
		return Message{Title: juz20Title, Body: juz20Body}

	case entity.KindJuz25:
		return Message{Title: juz25Title, Body: juz25Body}

	case entity.KindJuz29:
		return Message{Title: juz29Title, Body: juz29Body}

	default:
		return Message{Title: firstPlanTitle, Body: firstPlanBody}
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
func khatamCopy(fact *entity.KhatamFact) Message {
	if fact != nil && fact.IsFull {
		return Message{Title: khatamTitle, Body: khatamFullBody}
	}

	start := khatamContinuedUnknownSurah
	if fact != nil && fact.StartingSurah != "" {
		start = fact.StartingSurah
	}

	return Message{Title: khatamTitle, Body: khatamContinuedPrefix + start + khatamContinuedTail}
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
// name, substituted for {groupName}. It must never name a member, single out
// anyone who fell behind, or rank members against one another (BR-GROUP-3).
func RenderGroup(kind entity.Kind, groupName string) Message {
	message := groupCopy(kind, groupName)

	if icon := groupIcons[kind]; icon != "" {
		message.Title = icon + " " + message.Title
	}

	return message
}

// RenderRelayOpened composes the "porsi terbuka" notification with the count of
// portions that just opened, so a batch of N openings is one notification with
// "N porsi" rather than N identical notifications (one per portion).
func RenderRelayOpened(groupName string, count int) Message {
	if count < 1 {
		count = 1
	}

	title := strings.ReplaceAll(groupRelayOpenedTitle, "{groupName}", truncateGroupName(groupName))
	body := strings.ReplaceAll(groupRelayOpenedBody, "{count}", strconv.Itoa(count))

	if icon := groupIcons[entity.KindGroupRelayOpened]; icon != "" {
		title = icon + " " + title
	}

	return Message{Title: title, Body: body}
}

// groupCopy holds the wording without its icon, mirroring achievementCopy so the
// voice and the icon ladder stay reviewable apart.
func groupCopy(kind entity.Kind, groupName string) Message {
	title := func(template string) string {
		return strings.ReplaceAll(template, "{groupName}", truncateGroupName(groupName))
	}

	switch kind {
	case entity.KindGroupTurnToday:
		return Message{Title: title(groupTurnTitle), Body: groupTurnBody}

	case entity.KindGroupRelayOpened:
		return Message{Title: title(groupRelayOpenedTitle), Body: strings.ReplaceAll(groupRelayOpenedBody, "{count}", "1")}

	case entity.KindGroupMemberJoined:
		return Message{Title: title(groupMemberJoinedTitle), Body: groupMemberJoinedBody}

	case entity.KindGroupInviteAccepted:
		// Body menyebut {groupName}; judulnya tidak (sudah "Undanganmu diterima").
		return Message{Title: title(groupInviteAcceptedTitle), Body: title(groupInviteAcceptedBody)}

	case entity.KindGroupCompleted:
		return Message{Title: groupCompletedTitle, Body: groupCompletedBody}

	default:
		// Unreachable: the storage constraint rejects an unknown kind at insert.
		return Message{Title: groupTurnTitle, Body: groupTurnBody}
	}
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
	copy := []string{
		firstPlanTitle, firstPlanBody,
		khatamTitle, khatamFullBody,
		khatamContinuedPrefix, khatamContinuedTail, khatamContinuedUnknownSurah,
		streak7Title, streak7Body,
		streak30Title, streak30Body,
		streak100Title, streak100Body,
		juz5Title, juz5Body,
		juz10Title, juz10Body,
		juz15Title, juz15Body,
		juz20Title, juz20Body,
		juz25Title, juz25Body,
		juz29Title, juz29Body,
		hikmahTitle,
		recapTitle,
	}

	for _, kind := range AchievementKinds() {
		// A nil khatam fact renders the continued-without-a-name form, so the
		// lint sees the honest fallback for the one kind whose body varies.
		message := RenderAchievement(entity.Milestone{Kind: kind})
		copy = append(copy, message.Title, message.Body)
	}

	// The khatam's other two bodies are chosen at run time and are not reachable
	// from a bare kind, so each is rendered here and linted alongside the rest.
	copy = append(copy, khatamFullBody, khatamContinuedPrefix+khatamContinuedUnknownSurah+khatamContinuedTail)
	copy = append(copy, khatamCopy(&entity.KhatamFact{StartingSurah: "An-Nas"}).Body)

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

	// The group bodies are assembled at run time with the group name substituted,
	// so a sample with a dummy name is rendered here and linted alongside the
	// constants: a banned word slipped into a renderer would otherwise be missed.
	for _, kind := range GroupKinds() {
		message := RenderGroup(kind, "Grup Khatam Ramadhan")
		copy = append(copy, message.Title, message.Body)
	}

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
