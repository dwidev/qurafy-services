package entity

import (
	"time"

	analyticsentity "qurafy-services/internal/analytics/entity"
	quranpkg "qurafy-services/pkg/quran"
)

// DailyStat captures the per-date aggregate stats needed to build a weekly recap.
// Deliberately contains only numbers and flags — no reflection, note, or pauseReason
// (MR-21 allowlist).
//
// One day may carry TWO rows: one per scope ("personal" and "group"). The
// analytics store keeps them apart, so recap must too — folding them into a
// single row per date silently drops whichever scope loses the overwrite.
type DailyStat struct {
	Date            time.Time
	Scope           string
	DurationSeconds int
	PagesRead       int
	VersesRead      int
	SessionCount    int
	IsTargetMet     bool
}

// ScopeGroup identifies the Khatam Bareng segment of a day. Any other value
// (including empty, from older callers) is treated as personal, matching the
// analytics week view.
const ScopeGroup = "group"

// PauseRange is an inclusive window during which a khatam plan was paused.
type PauseRange struct {
	StartDate time.Time
	EndDate   time.Time
}

// PauseRanges represents multiple pause windows for a user.
type PauseRanges []PauseRange

// Covers reports whether a day falls inside one of the pause windows.
func (ranges PauseRanges) Covers(day time.Time) bool {
	for _, window := range ranges {
		if !day.Before(window.StartDate) && !day.After(window.EndDate) {
			return true
		}
	}
	return false
}

// DailyRecap is a single day in the weekly recap breakdown (always 7 items).
// Plan/surah/reflection/position fields are optional: days with no schedule or
// no session leave them empty so the recap never invents data for a blank day.
//
// Split by scope, exactly like analytics WeeklyBar: Duration & PagesRead are
// the PERSONAL segment, GroupDuration & GroupPagesRead the Khatam Bareng
// segment. The day's combined total is Duration + GroupDuration; clients render
// the two stacked. Keeping them apart is what makes the recap agree with the
// analytics week tab — a day read alone and in a group reports both.
type DailyRecap struct {
	Date    string `json:"date"`
	DayName string `json:"dayName"`
	// Status is decided PER SCOPE and reports one of:
	//   "completed"  — every scope that saw activity met the threshold
	//   "incomplete" — read something, but at least one scope fell short
	//   "paused" | "today" | "upcoming" | "missed" — no reading at all
	// A day with only personal reading (or only group) can be "completed" on its
	// own; a day with both needs both to qualify.
	Status          string                   `json:"status"`
	Duration        analyticsentity.Duration `json:"duration"`
	GroupDuration   analyticsentity.Duration `json:"groupDuration"`
	PagesRead       int                      `json:"pagesRead"`
	GroupPagesRead  int                      `json:"groupPagesRead"`
	IsTargetMet     bool                     `json:"isTargetMet"`
	PlanName        string                   `json:"planName,omitempty"`
	DayNumber       int                      `json:"dayNumber,omitempty"`
	TotalDays       int                      `json:"totalDays,omitempty"`
	SurahNameID     string                   `json:"surahNameId,omitempty"`
	SurahNameArabic string                   `json:"surahNameArabic,omitempty"`
	StartPosition   *RecapPosition           `json:"startPosition,omitempty"`
	EndPosition     *RecapPosition           `json:"endPosition,omitempty"`
	Sessions        []RecapSession           `json:"sessions,omitempty"`
	Reflection      *ReflectionPayload       `json:"reflection,omitempty"`
}

// RecapPosition adalah alias dari tipe posisi bersama (quran.Position).
// Sebelumnya punya `surahName` + `surahNameAr` dan juz/page pointer; kini
// seragam: `surahNameId` + `surahNameArabic`, juz/page wajib.
//
// BREAKING (belum rilis): `surahNameAr` → `surahNameArabic`, `surahName` →
// `surahNameId`.
type RecapPosition = quranpkg.Position

// RecapSession is one reading session on a recap day.
//
// A day can hold BOTH kinds: what the reader did alone and what they read as
// their share of a group relay. They are reported as separate items, never
// merged, so the app can list "sesi personal" and "sesi grup" side by side for
// the same date. Scope tells the two apart.
type RecapSession struct {
	// SessionID lets the app key the list without relying on array position.
	SessionID string `json:"sessionId"`
	// Scope is "personal" or "group". Always present, so the client never has to
	// infer the kind of a session from a missing field.
	Scope         string         `json:"scope"`
	StartPosition *RecapPosition `json:"startPosition,omitempty"`
	EndPosition   *RecapPosition `json:"endPosition,omitempty"`
	// Duration is the wire format: seconds, minutes and hours together. A
	// pointer keeps the block out of JSON when the store never timed the
	// session, so the client renders "tidak tercatat" instead of "0 detik".
	Duration  *analyticsentity.Duration `json:"duration,omitempty"`
	StartedAt *time.Time                `json:"startedAt,omitempty"`
	EndedAt   *time.Time                `json:"endedAt,omitempty"`
}

// Session scope values, in sync with the reading_sessions.scope CHECK constraint.
const (
	RecapSessionScopePersonal = "personal"
	RecapSessionScopeGroup    = "group"
)

// ReflectionPayload carries the day's reflection. The body stays client-encrypted
// and the backend never decrypts it (E2E, docs/khatam/schedule-reflections.md);
// the recap only pipes the ciphertext through so the app can decrypt it locally.
// The mood, by contrast, is deliberately plaintext — the spec stores it openly so
// the app can visualise and filter by it — which is why feelingEmoji/feelingLabel
// travel alongside the ciphertext rather than inside it.
type ReflectionPayload struct {
	FeelingEmoji     string  `json:"feelingEmoji,omitempty"`
	FeelingLabel     string  `json:"feelingLabel,omitempty"`
	EncryptedContent string  `json:"encryptedContent"`
	EncryptionIv     *string `json:"encryptionIv,omitempty"`
}

// RecapSchedule is the per-date slice of a plan schedule the recap needs: which
// plan the day belonged to (name plus the plan's 0-based age, used only to pick
// the week's dominant plan), the surah it covered, the reflection when one
// exists (plaintext mood plus ciphertext body), and the day's actual reading
// positions and sessions. Deliberately narrow — no ids, no status.
type RecapSchedule struct {
	Date            time.Time
	DayNumber       int
	TotalDays       int
	PlanName        string
	PlanOrder       int
	SurahNameID     string
	SurahNameArabic string
	StartPosition   *RecapPosition
	EndPosition     *RecapPosition
	Sessions        []RecapSession
	Reflection      *ReflectionPayload
}

// WeeklyRecap represents the in-app Monday morning recap. It exposes only
// allowable data, explicitly marking empty state when there was no reading
// activity (MR-21, BR-RECAP). Reflections are included only as client-encrypted
// ciphertext; the backend does not hold the plaintext.
//
// Scope split mirrors analytics WeeklyOverview: TotalReading & TotalPagesRead
// are combined (personal + group), while TotalPersonalReading/TotalGroupReading
// keep the two visible so the app can show the same stacked breakdown. Summing
// the two scoped totals always equals TotalReading exactly, because both are
// accumulated from raw seconds.
//
// PlanName is the name of the khatam plan that covered the week — the plan with
// the most days inside the week, oldest plan winning a tie — so the app can
// title the recap ("Rekap pekan ini: Khatam Ramadhan"). It is empty when the
// week has no schedule at all.
type WeeklyRecap struct {
	WeekStart            string                   `json:"weekStart"`
	WeekEnd              string                   `json:"weekEnd"`
	WeekLabel            string                   `json:"weekLabel"`
	PlanName             string                   `json:"planName,omitempty"`
	IsEmpty              bool                     `json:"isEmpty"`
	TotalReading         analyticsentity.Duration `json:"totalReading"`
	TotalPersonalReading analyticsentity.Duration `json:"totalPersonalReading"`
	TotalGroupReading    analyticsentity.Duration `json:"totalGroupReading"`
	TotalPagesRead       int                      `json:"totalPagesRead"`
	TotalPersonalPages   int                      `json:"totalPersonalPages"`
	TotalGroupPages      int                      `json:"totalGroupPages"`
	// ActiveDays counts days with ANY reading (even below the threshold), so the
	// "X hari membaca" headline measures engagement. CompletedDays counts days
	// where every scope that saw activity met the threshold.
	ActiveDays     int          `json:"activeDays"`
	CompletedDays  int          `json:"completedDays"`
	TargetMetDays  int          `json:"targetMetDays"`
	MissedDays     int          `json:"missedDays"`
	PausedDays     int          `json:"pausedDays"`
	DailyBreakdown []DailyRecap `json:"dailyBreakdown"`
}
