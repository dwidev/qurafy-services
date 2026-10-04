package entity

import "time"

// DailyStat captures the per-date aggregate stats needed to build a weekly recap.
// Deliberately contains only numbers and flags — no reflection, note, or pauseReason
// (MR-21 allowlist).
type DailyStat struct {
	Date            time.Time
	DurationSeconds int
	PagesRead       int
	VersesRead      int
	SessionCount    int
	IsTargetMet     bool
}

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
type DailyRecap struct {
	Date            string             `json:"date"`
	DayName         string             `json:"dayName"`
	Status          string             `json:"status"` // "completed" | "paused" | "missed" | "today" | "upcoming"
	DurationMinutes int                `json:"durationMinutes"`
	PagesRead       int                `json:"pagesRead"`
	IsTargetMet     bool               `json:"isTargetMet"`
	PlanName        string             `json:"planName,omitempty"`
	SurahNameID     string             `json:"surahNameId,omitempty"`
	SurahNameArabic string             `json:"surahNameArabic,omitempty"`
	StartPosition   *RecapPosition     `json:"startPosition,omitempty"`
	EndPosition     *RecapPosition     `json:"endPosition,omitempty"`
	Sessions        []RecapSession     `json:"sessions,omitempty"`
	Reflection      *ReflectionPayload `json:"reflection,omitempty"`
}

// RecapPosition is a reading position as the recap exposes it. SurahName is the
// Indonesian name and SurahNameAr the Arabic one; both may be empty when the
// surah is unknown. All fields are pointers so a missing value stays absent
// rather than collapsing to zero.
type RecapPosition struct {
	Page        *int   `json:"page,omitempty"`
	Surah       *int   `json:"surah,omitempty"`
	Verse       *int   `json:"verse,omitempty"`
	Juz         *int   `json:"juz,omitempty"`
	SurahName   string `json:"surahName,omitempty"`
	SurahNameAr string `json:"surahNameAr,omitempty"`
}

// RecapSession is one reading session on a recap day. Reported only when the
// reader ran one or more sessions that day.
type RecapSession struct {
	StartPosition   *RecapPosition `json:"startPosition,omitempty"`
	EndPosition     *RecapPosition `json:"endPosition,omitempty"`
	DurationSeconds *int           `json:"durationSeconds,omitempty"`
	StartedAt       *time.Time     `json:"startedAt,omitempty"`
	EndedAt         *time.Time     `json:"endedAt,omitempty"`
}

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
// plan the day belonged to, the surah it covered, the reflection when one exists
// (plaintext mood plus ciphertext body), and the day's actual reading positions
// and sessions. Deliberately narrow — no ids, no status.
type RecapSchedule struct {
	Date            time.Time
	DayNumber       int
	PlanName        string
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
type WeeklyRecap struct {
	WeekStart            string       `json:"weekStart"`
	WeekEnd              string       `json:"weekEnd"`
	WeekLabel            string       `json:"weekLabel"`
	IsEmpty              bool         `json:"isEmpty"`
	TotalDurationMinutes int          `json:"totalDurationMinutes"`
	TotalPagesRead       int          `json:"totalPagesRead"`
	ActiveDays           int          `json:"activeDays"`
	TargetMetDays        int          `json:"targetMetDays"`
	MissedDays           int          `json:"missedDays"`
	PausedDays           int          `json:"pausedDays"`
	DailyBreakdown       []DailyRecap `json:"dailyBreakdown"`
}
