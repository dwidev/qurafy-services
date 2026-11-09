package entity

import "time"

// Category is the kind of thing the reader was told. The database check
// constraint enforces the same list (BR-NOTIF-1).
type Category string

const (
	// CategoryReminder is the history of reminders that actually reached the
	// reader.
	CategoryReminder Category = "reminder"
	// CategoryPencapaian is an achievement worth celebrating.
	CategoryPencapaian Category = "pencapaian"
	// CategoryHikmah is the daily verse, identical for every reader on a date.
	CategoryHikmah Category = "hikmah"
	// CategoryRecap is the weekly reading summary. It is Pro-only, which is why
	// it is a category of its own rather than a pencapaian: a Pro reader can
	// silence achievements and still want the recap, and the filter needs to tell
	// the two apart.
	CategoryRecap Category = "recap"
	// CategoryKelompok is a Khatam Bareng group event. It is a category of its
	// own so a reader can silence the whole group without silencing personal
	// reading reminders (BR-NOTIF-14).
	CategoryKelompok Category = "kelompok"
)

// FilterableCategories lists the categories the app offers as filters, in the
// order it presents them.
func FilterableCategories() []Category {
	return []Category{CategoryReminder, CategoryPencapaian, CategoryHikmah, CategoryRecap, CategoryKelompok}
}

// IsValidCategory reports whether the value is one of the known categories.
func IsValidCategory(value string) bool {
	switch Category(value) {
	case CategoryReminder, CategoryPencapaian, CategoryHikmah, CategoryRecap, CategoryKelompok:
		return true
	default:
		return false
	}
}

// Kind names the specific notification within a category. The list is closed:
// a kind the app cannot render must never be emitted, so a broken streak has no
// kind at all and therefore cannot be sent (BR-NOTIF-7).
type Kind string

const (
	KindDaily               Kind = "daily"
	KindWeekend             Kind = "weekend"
	KindBehind              Kind = "behind"
	KindResume              Kind = "resume"
	KindFirstPlan           Kind = "first_plan"
	KindKhatamCompleted     Kind = "khatam_completed"
	KindStreak7             Kind = "streak_7"
	KindStreak30            Kind = "streak_30"
	KindStreak100           Kind = "streak_100"
	KindJuz5                Kind = "juz_5"
	KindJuz10               Kind = "juz_10"
	KindJuz15               Kind = "juz_15"
	KindJuz20               Kind = "juz_20"
	KindJuz25               Kind = "juz_25"
	KindJuz29               Kind = "juz_29"
	KindDailyVerse          Kind = "daily_verse"
	KindWeeklyRecap         Kind = "weekly_recap"
	KindGroupTurnToday      Kind = "group_turn_today"
	KindGroupRelayOpened    Kind = "group_relay_opened"
	KindGroupMemberJoined   Kind = "group_member_joined"
	KindGroupInviteAccepted Kind = "group_invite_accepted"
	KindGroupCompleted      Kind = "group_completed"
)

// CategoryOf reports the category a kind belongs to. An unknown kind falls to
// the achievement category, which is the only one with no side effects beyond
// the list row.
func CategoryOf(kind Kind) Category {
	switch kind {
	case KindDaily, KindWeekend, KindBehind, KindResume:
		return CategoryReminder
	case KindDailyVerse:
		return CategoryHikmah
	case KindWeeklyRecap:
		return CategoryRecap
	case KindGroupTurnToday, KindGroupRelayOpened, KindGroupMemberJoined, KindGroupInviteAccepted, KindGroupCompleted:
		return CategoryKelompok
	default:
		return CategoryPencapaian
	}
}

// IsValidKind reports whether the value is one of the known kinds, mirroring
// the database check constraint.
func IsValidKind(value string) bool {
	switch Kind(value) {
	case KindDaily, KindWeekend, KindBehind, KindResume,
		KindFirstPlan, KindKhatamCompleted,
		KindStreak7, KindStreak30, KindStreak100,
		KindJuz5, KindJuz10, KindJuz15, KindJuz20, KindJuz25, KindJuz29,
		KindDailyVerse,
		KindWeeklyRecap,
		KindGroupTurnToday, KindGroupRelayOpened, KindGroupMemberJoined, KindGroupInviteAccepted, KindGroupCompleted:
		return true
	default:
		return false
	}
}

// PushStatus is where a notification stands with respect to delivery. The list
// is passive: every status except `not_applicable` still leaves a row the reader
// can find (BR-NOTIF-2).
type PushStatus string

const (
	// PushNotApplicable marks a row that is deliberately not pushed: a reminder
	// projection, whose push state lives in reminder_logs, or an in-app
	// celebration the reader has already been shown, like the first-plan
	// message. The row still appears in the list.
	PushNotApplicable PushStatus = "not_applicable"
	// PushPending means the row is queued for the flusher.
	PushPending PushStatus = "pending"
	// PushSent means at least one device accepted the push.
	PushSent PushStatus = "sent"
	// PushFailed means delivery was attempted and did not succeed.
	PushFailed PushStatus = "failed"
	// PushSkipped means there was no device to deliver to.
	PushSkipped PushStatus = "skipped"
	// PushSuppressed means quiet hours or a daily ceiling (the system cap or the
	// group cap) stopped it. It is never retried: a push landing at a random
	// later hour is exactly what the quiet hours rule exists to prevent.
	PushSuppressed PushStatus = "suppressed"
)

// Item is one row of the notification list. The text is frozen at creation
// rather than re-rendered on read, so a change to the copy catalogue never
// rewrites history.
type Item struct {
	ID        string
	UserID    string
	Category  Category
	Kind      Kind
	LocalDate time.Time
	Title     string
	Body      string
	// Payload mirrors the push data map, so the app has one deep-link contract
	// for the list and for the notification tap. It carries identifiers only.
	Payload    map[string]string
	SourceID   *string
	DedupKey   string
	ReadAt     *time.Time
	PushStatus PushStatus
	PushedAt   *time.Time
	CreatedAt  time.Time
}

// IsRead reports whether the reader has seen this item in the list. It is not
// the same fact as a reminder's opened_at: that measures usefulness inside a
// 24-hour window, while this one never expires.
func (i Item) IsRead() bool {
	return i.ReadAt != nil
}

// MaxListLimit bounds how many items one page may carry, matching the shared
// pagination ceiling.
const MaxListLimit = 50

// MaxSystemPushesPerDay is the ceiling on pushes outside the reminder class, on
// one local day (BR-NOTIF-8). It exists because exempting system notifications
// from the reminder quota without a ceiling of their own would let a day hold
// three reminders plus a verse plus an achievement burst — exactly the
// over-notification problem the reminder quota was built to prevent.
//
// It covers the "system" class only: pencapaian, hikmah, and recap. The
// kelompok category is a separate frequency class with its own ceiling
// (MaxGroupPushesPerDay), so a group turn is never starved by an achievement
// or verse that landed first (BR-NOTIF-14).
const MaxSystemPushesPerDay = 1

// MaxGroupPushesPerDay is the ceiling on kelompok pushes on one local day,
// separate from the system class (BR-NOTIF-14). Group events — a turn today,
// a relay opened, members joining, a group completing — can legitimately stack
// in one day, so they are given their own allowance instead of competing with
// achievements and the daily verse for the single system slot. The ceiling is
// deliberately higher than the system class because several distinct events may
// fire for one reader on the same day; the per-event dedup keys still prevent
// the same event from being announced twice.
//
// Raised from 5 to 10: a busy day could already spend the whole budget before
// "porsi terbuka" (relay-opened) landed — a run of members joining plus the
// day's turn, all FIFO ahead of it, left relay-opened suppressed even though it
// is the one event a member can still act on. Ten leaves headroom for the
// actionable relay-opened push without opening the door to an unbounded day.
const MaxGroupPushesPerDay = 10

// RetentionDays is how long a notification row is kept before pruning. It never
// touches reminder_logs, reading history, or reflections (BR-NOTIF-12).
const RetentionDays = 90
