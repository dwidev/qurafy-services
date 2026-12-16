package entity

import (
	"time"

	quranpkg "qurafy-services/pkg/quran"
	"qurafy-services/pkg/readingsource"
	"qurafy-services/pkg/timeutil"
)

// ReadingPosition adalah alias dari tipe posisi bersama (quran.Position).
// Seluruh backend memakai satu tipe posisi agar wire shape seragam; alias ini
// dipertahankan sebagai nama domain supaya pemakaian lama tetap terbaca.
//
// BREAKING (belum rilis): field `surahName` digantikan `surahNameId` +
// `surahNameArabic`, dan juz/page kini wajib (int, bukan pointer/nol-implicit).
type ReadingPosition = quranpkg.Position

// ActivePlanLastPage membawa ID rencana khatam aktif dan halaman terakhir yang dibaca.
type ActivePlanLastPage struct {
	PlanID   string `json:"planId"`
	LastPage int    `json:"lastPage"`
}

type PlanStatus string

const (
	PlanStatusActive    PlanStatus = "active"
	PlanStatusUpcoming  PlanStatus = "upcoming"
	PlanStatusCompleted PlanStatus = "completed"
	PlanStatusCancelled PlanStatus = "cancelled"
)

type ScheduleStatus string

const (
	ScheduleStatusMissed    ScheduleStatus = "missed"
	ScheduleStatusToday     ScheduleStatus = "today"
	ScheduleStatusUpComing  ScheduleStatus = "upcoming"
	ScheduleStatusCompleted ScheduleStatus = "completed"
	// ScheduleStatusPaused is derived from a plan pause range and is never persisted:
	// plan_schedules.status only stores completed and missed.
	ScheduleStatusPaused ScheduleStatus = "paused"
	// ScheduleStatusExcluded is derived from an excluded-days range and is never
	// persisted: the day is not owed and does not break the streak.
	ScheduleStatusExcluded ScheduleStatus = "excluded"
)

type StartSource string

const (
	StartSourceManual StartSource = "manual"
	StartSourceScan   StartSource = "scan"
)

// RegenerateOperation distinguishes why a plan schedule was rebuilt. The
// operation is supplied by the client and validated server-side.
type RegenerateOperation string

const (
	RegenerateOperationSmartRecovery RegenerateOperation = "smart_recovery"
	RegenerateOperationTargetChange  RegenerateOperation = "target_change"
)

func IsValidRegenerateOperation(value RegenerateOperation) bool {
	return value == RegenerateOperationSmartRecovery || value == RegenerateOperationTargetChange
}

type KhatamArchiveDetail struct {
	Archive        KhatamArchive        `json:"archive"`
	ReadingHistory KhatamArchiveHistory `json:"readingHistory"`
	// PrayerDistribution breaks the archive's reading time down by prayer
	// window (subuh, dhuha, dzuhur, ashar, maghrib, isya, night). It is keyed by
	// window so the client renders a single object, and is derived in memory
	// from the already-loaded sessions — no extra query per its windows.
	PrayerDistribution map[string]PrayerWindowStat `json:"prayerDistribution"`
	// Totals summarises the archive in one object so a client does not have to
	// fold the day list to show a headline.
	Totals KhatamArchiveTotals `json:"totals"`
}

// PrayerWindowStat is the reading a plan saw inside one prayer window. Both the
// session count and the time are reported so a client can show either.
type PrayerWindowStat struct {
	Key         string `json:"key"`
	Label       string `json:"label"`
	Sessions    int    `json:"sessions"`
	Seconds     int    `json:"seconds"`
	Pages       int    `json:"pages"`
	SessionsPct int    `json:"sessionsPct"`
	SecondsPct  int    `json:"secondsPct"`
}

// KhatamArchiveTotals is the headline summary of a finished plan.
type KhatamArchiveTotals struct {
	Days           int               `json:"days"`
	CompletedDays  int               `json:"completedDays"`
	MissedDays     int               `json:"missedDays"`
	UnrecordedDays int               `json:"unrecordedDays"`
	Sessions       int               `json:"sessions"`
	TotalReading   timeutil.Duration `json:"totalReading"`
	PagesRead      int               `json:"pagesRead"`
	Reflections    int               `json:"reflections"`
	AvgSession     timeutil.Duration `json:"avgSession"`
	LongestSession timeutil.Duration `json:"longestSession"`
	// MostReadWindow is the prayer window with the most seconds, empty when the
	// plan recorded no reading.
	MostReadWindow string `json:"mostReadWindow"`
}

type KhatamArchiveHistory struct {
	Days []KhatamArchiveDay `json:"days"`
}

type KhatamArchiveDay struct {
	ScheduleID    string                 `json:"scheduleId"`
	DayNumber     int                    `json:"dayNumber"`
	ScheduledDate string                 `json:"scheduledDate"`
	StartPosition ReadingPosition        `json:"startPosition"`
	EndPosition   ReadingPosition        `json:"endPosition"`
	Status        *ScheduleStatus        `json:"status"`
	Sessions      []KhatamArchiveSession `json:"sessions"`
	// Reflection is the tadabbur for this day, when one exists. Reflections are
	// unique per schedule day, so it belongs to the day rather than to any one
	// session — the client shows it once per day. The archive carries the
	// ciphertext untouched: the server never decrypts.
	Reflection *ScheduleReflection `json:"reflection,omitempty"`
}

type KhatamArchiveSession struct {
	SessionID     string           `json:"sessionId"`
	SessionNumber int              `json:"sessionNumber"`
	StartPosition ReadingPosition  `json:"startPosition"`
	EndPosition   *ReadingPosition `json:"endPosition"`
	StartedAt     time.Time        `json:"startedAt"`
	EndedAt       *time.Time       `json:"endedAt"`
	// Duration is nil when the store never timed the session, so the client can
	// render "tidak tercatat" instead of "0 detik".
	Duration *timeutil.Duration `json:"duration,omitempty"`
	// PrayerWindow is the prayer window the session started in, resolved from
	// StartedAt so the client can show when the reading happened.
	PrayerWindow string `json:"prayerWindow"`
}

type KhatamArchiveExportRow struct {
	Archive KhatamArchive
	Day     *KhatamArchiveDay
	Session *KhatamArchiveSession
}

type KhatamArchive struct {
	PlanID          string            `json:"planId"`
	Title           string            `json:"title"`
	StartPosition   ReadingPosition   `json:"startPosition"`
	StartSource     StartSource       `json:"startSource"`
	StartDate       string            `json:"startDate"`
	CompletedAt     time.Time         `json:"completedAt"`
	TotalDays       int               `json:"totalDays"`
	TotalReading    timeutil.Duration `json:"totalReading"`
	PagesRead       int               `json:"pagesRead"`
	StartingSurah   StartingSurah     `json:"startingSurah"`
	AdjustmentCount *int              `json:"adjustmentCount"`
}

type StartingSurah struct {
	Number int    `json:"number"`
	Name   string `json:"name"`
}

type KhatamArchiveShareSummary struct {
	StartDate     string            `json:"startDate"`
	CompletedAt   time.Time         `json:"completedAt"`
	TotalDays     int               `json:"totalDays"`
	TotalReading  timeutil.Duration `json:"totalReading"`
	PagesRead     int               `json:"pagesRead"`
	StartingSurah StartingSurah     `json:"startingSurah"`
}

type KhatamPlan struct {
	ID                  string          `json:"id"`
	UserID              string          `json:"userId"`
	Name                *string         `json:"name,omitempty"`
	StartPosition       ReadingPosition `json:"startPosition"`
	StartSource         StartSource     `json:"startSource"`
	StartDate           time.Time       `json:"startDate"`
	TargetDate          time.Time       `json:"targetDate"`
	Status              PlanStatus      `json:"status"`
	LastRegeneratedAt   *time.Time      `json:"lastRegeneratedAt,omitempty"`
	IsPaused            bool            `json:"isPaused"`
	PausedUntil         *time.Time      `json:"pausedUntil"`
	SmartRecoveryCount  int             `json:"smartRecoveryCount"`
	LastSmartRecoveryAt *time.Time      `json:"lastSmartRecoveryAt,omitempty"`
	Pauses              []PlanPause     `json:"pauses"`
	IsFullKhatam        bool            `json:"isFullKhatam"`
	// ExcludedDays is the number of excluded days inside the plan; the client
	// paints those neutral dates from ExcludedRanges instead of a schedule row.
	ExcludedDays   int             `json:"excludedDays"`
	ExcludedRanges []ExcludedRange `json:"excludedRanges"`
}

// Notification is the server-authored text of a moment the reader is told about
// while they are in the app. The first plan is the only one so far: the reader
// has just created it, so nothing is pushed, and the app renders this text as a
// local notification. The wording comes from the notification domain and is
// never composed by the app.
type Notification struct {
	NotificationID string `json:"notificationId"`
	Category       string `json:"category"`
	Kind           string `json:"kind"`
	Title          string `json:"title"`
	Body           string `json:"body"`
}

// PauseReason is the short, fixed reason a user picks when pausing. Kept as a
// closed set so the pause history stays aggregatable and the free-text note
// stays optional. The values mirror the reason chips in the app one to one.
type PauseReason string

const (
	PauseReasonSick PauseReason = "sick"
	// PauseReasonTravel is the "Safar & perjalanan" chip.
	PauseReasonTravel PauseReason = "travel"
	// PauseReasonWork is the "Pekerjaan padat" chip.
	PauseReasonWork PauseReason = "work"
	// PauseReasonMenstruation is the "Haid" chip.
	PauseReasonMenstruation PauseReason = "menstruation"
	// PauseReasonFamily is the "Urusan keluarga" chip.
	PauseReasonFamily PauseReason = "family"
	// PauseReasonRest is the "Butuh istirahat" chip.
	PauseReasonRest PauseReason = "rest"
	// PauseReasonOther backs the "Lainnya" chip, which pairs with a free-text note.
	PauseReasonOther PauseReason = "other"
	// PauseReasonPostpartum has no chip yet. It is accepted so the nifas case from
	// the product document can be added without a further schema change.
	PauseReasonPostpartum PauseReason = "postpartum"
)

// MaxPauseReasonNoteLength bounds the optional free-text note. The note is stored
// as plain text and must never be logged.
const MaxPauseReasonNoteLength = 280

func IsValidPauseReason(value PauseReason) bool {
	switch value {
	case PauseReasonSick,
		PauseReasonTravel,
		PauseReasonWork,
		PauseReasonMenstruation,
		PauseReasonFamily,
		PauseReasonRest,
		PauseReasonOther,
		PauseReasonPostpartum:
		return true
	default:
		return false
	}
}

// PlanPause is one pause event. Rows are append-only: an early resume truncates
// end_date and fills shift_days, it never deletes the row.
type PlanPause struct {
	ID         string       `json:"id"`
	PlanID     string       `json:"planId"`
	Sequence   int          `json:"sequence"`
	StartDate  time.Time    `json:"startDate"`
	EndDate    time.Time    `json:"endDate"`
	ShiftDays  int          `json:"shiftDays"`
	ReasonCode *PauseReason `json:"reasonCode"`
	ReasonNote *string      `json:"reasonNote"`
}

// PauseRange is an inclusive pause coverage window, used to freeze streaks and
// to exempt paused days from being marked missed.
type PauseRange struct {
	StartDate time.Time `json:"startDate"`
	EndDate   time.Time `json:"endDate"`
}

// ExcludedRange is one inclusive window of days the plan does not owe.
type ExcludedRange struct {
	ID        string    `json:"id"`
	PlanID    string    `json:"planId,omitempty"`
	StartDate time.Time `json:"startDate"`
	EndDate   time.Time `json:"endDate"`
	// HaidCycleID links a range created by the haid tracker so it can be moved or
	// removed with the cycle. It is never serialized: the plan payload must not
	// reveal that a neutral "excluded" range is a menstrual period.
	HaidCycleID *string `json:"-"`
}

type PauseProjection struct {
	ProjectedTargetDate time.Time `json:"projectedTargetDate"`
	ShiftDays           int       `json:"shiftDays"`
}

type PauseResult struct {
	Plan       KhatamPlan      `json:"plan"`
	Projection PauseProjection `json:"projection"`
}

type ResumeShift struct {
	OldTargetDate time.Time       `json:"oldTargetDate"`
	NewTargetDate time.Time       `json:"newTargetDate"`
	ShiftDays     int             `json:"shiftDays"`
	ResumedFrom   ReadingPosition `json:"resumedFrom"`
}

type ResumeResult struct {
	Plan      KhatamPlan     `json:"plan"`
	Shift     ResumeShift    `json:"shift"`
	Schedules []PlanSchedule `json:"schedules"`
}

type SessionSummary struct {
	SessionCount     int               `json:"sessionCount"`
	TotalDuration    timeutil.Duration `json:"totalDuration"`
	LastReadPosition *ReadingPosition  `json:"lastReadPosition"`
	// ResumePosition adalah ayat berikutnya setelah posisi akhir terjauh —
	// posisi yang harus dibaca untuk melanjutkan. null bila belum ada sesi
	// berakhir atau bila bacaan sudah sampai ayat terakhir Al-Qur'an.
	ResumePosition *ReadingPosition `json:"resumePosition"`
}

type PlanSchedule struct {
	ID               string              `json:"id"`
	PlanID           string              `json:"planId"`
	DayNumber        int                 `json:"dayNumber"`
	ScheduledDate    time.Time           `json:"scheduledDate"`
	StartPosition    ReadingPosition     `json:"startPosition"`
	EndPosition      ReadingPosition     `json:"endPosition"`
	VerseCount       int                 `json:"verseCount"`
	EstimatedReading string              `json:"estimatedReading"`
	Status           *ScheduleStatus     `json:"status"`
	IsPaused         bool                `json:"isPaused"`
	PausedUntil      *time.Time          `json:"pausedUntil,omitempty"`
	Reflection       *ScheduleReflection `json:"reflection,omitempty"`
	SessionSummary   *SessionSummary     `json:"sessionSummary,omitempty"`
}

type ReadingSession struct {
	ID              string           `json:"id"`
	ScheduleID      string           `json:"scheduleId"`
	StartPosition   ReadingPosition  `json:"startPosition"`
	EndPosition     *ReadingPosition `json:"endPosition,omitempty"`
	StartedAt       time.Time        `json:"startedAt"`
	EndedAt         *time.Time       `json:"endedAt,omitempty"`
	DurationSeconds *int             `json:"durationSeconds,omitempty"`
	// ReadingSource menandai asal bacaan (BR-CORE-10), bukan input agregasi.
	ReadingSource readingsource.Source `json:"readingSource"`
	RequestID     *string              `json:"requestId,omitempty"`
	CreatedAt     time.Time            `json:"createdAt"`
}

type CreateSessionResult struct {
	SessionID      string            `json:"sessionId"`
	ScheduleID     string            `json:"scheduleId"`
	SessionNumber  int               `json:"sessionNumber"`
	StartPosition  ReadingPosition   `json:"startPosition"`
	EndPosition    *ReadingPosition  `json:"endPosition,omitempty"`
	Duration       timeutil.Duration `json:"duration"`
	CreatedAt      time.Time         `json:"createdAt"`
	SessionSummary *SessionSummary   `json:"sessionSummary"`
	// Milestone hanya terisi bila domain milestone terpasang. Memuat lencana
	// yang baru terbuka pada aksi ini, bukan snapshot penuh.
	Milestone *MilestoneOverlay `json:"milestone,omitempty"`
}

type SessionHistoryItem struct {
	ID            string               `json:"id"`
	SessionNumber int                  `json:"sessionNumber"`
	StartPosition ReadingPosition      `json:"startPosition"`
	EndPosition   *ReadingPosition     `json:"endPosition,omitempty"`
	StartedAt     time.Time            `json:"startedAt"`
	EndedAt       *time.Time           `json:"endedAt,omitempty"`
	Duration      timeutil.Duration    `json:"duration"`
	ReadingSource readingsource.Source `json:"readingSource"`
}

type ScheduleSessionHistory struct {
	ScheduleID     string               `json:"scheduleId"`
	TotalSessions  int                  `json:"totalSessions"`
	TotalDuration  timeutil.Duration    `json:"totalDuration"`
	SessionSummary *SessionSummary      `json:"sessionSummary"`
	Sessions       []SessionHistoryItem `json:"sessions"`
}

// ScheduleShareSummary adalah payload aman untuk share card satu jadwal: konteks
// jadwal yang dibutuhkan kartu plus ringkasan sesinya. Tidak memuat refleksi,
// catatan tadabbur, maupun daftar sesi mentah.
type ScheduleShareSummary struct {
	ScheduleID string `json:"scheduleId"`
	PlanID     string `json:"planId"`
	// PlanName adalah nama plan pilihan pembaca; null bila plan tidak diberi nama.
	PlanName       *string         `json:"planName"`
	DayNumber      int             `json:"dayNumber"`
	ScheduledDate  time.Time       `json:"scheduledDate"`
	StartPosition  ReadingPosition `json:"startPosition"`
	EndPosition    ReadingPosition `json:"endPosition"`
	VerseCount     int             `json:"verseCount"`
	Status         *ScheduleStatus `json:"status"`
	IsPaused       bool            `json:"isPaused"`
	SessionSummary *SessionSummary `json:"sessionSummary"`
}

type PlanSummary struct {
	ID          string      `json:"id"`
	Name        *string     `json:"name,omitempty"`
	StartDate   time.Time   `json:"startDate"`
	TargetDate  time.Time   `json:"targetDate"`
	Status      PlanStatus  `json:"status"`
	IsPaused    bool        `json:"isPaused"`
	PausedUntil *time.Time  `json:"pausedUntil"`
	Pauses      []PlanPause `json:"pauses"`
	// ExcludedDays / ExcludedRanges describe days the plan does not owe, e.g.
	// a menstrual period. They are hints for the calendar, never an entitlement.
	ExcludedDays   int             `json:"excludedDays"`
	ExcludedRanges []ExcludedRange `json:"excludedRanges"`
	// IsFullKhatam menandakan khatam penuh (mulai dari Al-Fatihah ayat 1);
	// selain itu berarti lanjut dari surah/ayat tertentu.
	IsFullKhatam bool `json:"isFullKhatam"`
}

type CompleteScheduleResult struct {
	ScheduleID      string              `json:"scheduleId"`
	Status          string              `json:"status"`
	IsPlanCompleted bool                `json:"isPlanCompleted"`
	Progress        OverviewProgress    `json:"progress"`
	Reflection      *ScheduleReflection `json:"reflection,omitempty"`
	Milestone       *MilestoneOverlay   `json:"milestone,omitempty"`
}

// MilestoneSessionEvent is the smallest fact the milestone domain needs after
// a personal session is written.
type MilestoneSessionEvent struct {
	UserID    string
	StartedAt time.Time
}

// MilestoneCompletionEvent is emitted once a personal schedule is completed.
type MilestoneCompletionEvent struct {
	UserID          string
	StartedAt       time.Time
	CompletedAt     time.Time
	IsPlanCompleted bool
}

// MilestoneOverlay is the delta the mobile app uses to show a trophy overlay.
type MilestoneOverlay struct {
	NewlyUnlocked      []string `json:"newlyUnlocked"`
	JuzCompleted       int      `json:"juzCompleted"`
	SchedulesCompleted int      `json:"schedulesCompleted"`
	KhatamCount        int      `json:"khatamCount"`
	LongestStreakDays  int      `json:"longestStreakDays"`
}

type OverviewProgress struct {
	DayNumber         int  `json:"dayNumber"`
	TotalDays         int  `json:"totalDays"`
	PercentCompleted  int  `json:"percentCompleted"`
	DaysRemaining     int  `json:"daysRemaining"`
	Streak            int  `json:"streak"`
	ExactDaysDone     int  `json:"exactDaysDone"`
	HasMissedSchedule bool `json:"hasMissedSchedule"`
	MissedDaysCount   int  `json:"missedDaysCount"`
}

type OverviewScheduleItem struct {
	ID               string              `json:"id"`
	DayNumber        int                 `json:"dayNumber"`
	ScheduledDate    time.Time           `json:"scheduledDate"`
	StartPosition    ReadingPosition     `json:"startPosition"`
	EndPosition      ReadingPosition     `json:"endPosition"`
	VerseCount       int                 `json:"verseCount"`
	EstimatedReading string              `json:"estimatedReading"`
	Status           string              `json:"status"`
	IsLocked         bool                `json:"isLocked"`
	LockReason       *string             `json:"lockReason,omitempty"`
	Reflection       *ScheduleReflection `json:"reflection,omitempty"`
	SessionSummary   *SessionSummary     `json:"sessionSummary"`
}

type CurrentScheduleOverview struct {
	ID               string              `json:"id"`
	DayNumber        int                 `json:"dayNumber"`
	ScheduledDate    time.Time           `json:"scheduledDate"`
	StartPosition    ReadingPosition     `json:"startPosition"`
	EndPosition      ReadingPosition     `json:"endPosition"`
	VerseCount       int                 `json:"verseCount"`
	EstimatedReading string              `json:"estimatedReading"`
	IsToday          bool                `json:"isToday"`
	Status           string              `json:"status"`
	IsLocked         bool                `json:"isLocked"`
	LockReason       *string             `json:"lockReason,omitempty"`
	Reflection       *ScheduleReflection `json:"reflection,omitempty"`
	SessionSummary   *SessionSummary     `json:"sessionSummary"`
}

type ActivePlanDashboard struct {
	Plan            KhatamPlan               `json:"plan"`
	CurrentSchedule *CurrentScheduleOverview `json:"currentSchedule"`
	Progress        OverviewProgress         `json:"progress"`
}

type ConsistencyEntry struct {
	Date   string `json:"date"`
	Status string `json:"status"`
}

type ScheduleConsistency struct {
	DayNumber     int             `json:"dayNumber"`
	ScheduledDate time.Time       `json:"scheduledDate"`
	Status        *ScheduleStatus `json:"status"`
}

type PlanSchedulesSummary struct {
	Total     int `json:"total"`
	Upcoming  int `json:"upcoming"`
	Completed int `json:"completed"`
	// Remaining counts the days from today onwards, unlike Total which covers
	// the whole plan including days already behind the reader. HasNext is true
	// while the overview's schedules[] does not yet hold every remaining day, so
	// the client can drive pagination without recomputing anything.
	Remaining int  `json:"remaining"`
	HasNext   bool `json:"hasNext"`
}

// RecapScheduleRow is the narrow slice of a schedule the weekly recap needs:
// which plan the day belonged to (name, total days, and the plan's start date —
// the last one only so the recap can tell which overlapping plan is older), the
// surah it covered, and — when present — the reflection's plaintext mood plus its
// ciphertext. The mood (feeling_emoji, feeling_label) is deliberately plaintext,
// per docs/khatam/schedule-reflections.md §1: the app visualises and filters by
// it, so it is not part of the encrypted payload. Only the reflection body stays
// ciphertext, never decrypted here.
type RecapScheduleRow struct {
	ScheduleID       string
	PlanID           string
	PlanName         string
	PlanTotalDays    int
	PlanStartDate    time.Time
	DayNumber        int
	ScheduledDate    time.Time
	StartPosition    ReadingPosition
	EncryptedContent *string
	EncryptionIv     *string
	FeelingEmoji     *string
	FeelingLabel     *string
}

// RecapSessionRow is one reading session on a recap day, used to build the
// per-day start/end positions and the session list. EndPosition may be nil for
// a session that was never closed.
//
// Scope separates what the reader did alone ("personal") from their share of a
// group relay ("group"). The two are distinct rows in reading_sessions and are
// never merged; a day can carry both.
type RecapSessionRow struct {
	SessionID string
	// Scope is "personal" or "group", mirroring reading_sessions.scope.
	Scope           string
	ScheduledDate   time.Time
	StartPosition   ReadingPosition
	EndPosition     *ReadingPosition
	StartedAt       time.Time
	EndedAt         *time.Time
	DurationSeconds *int

	// Schedule identity, so sessions can be folded into per-schedule summaries
	// instead of being listed raw.
	//
	// ScheduleID is the plan schedule for a personal session; for a group
	// session it is the relay slot id (group rows never reference plan_schedules,
	// the scope CHECK constraint forbids it).
	ScheduleID        string
	ScheduleDayNumber int
	// GroupName is only set for group sessions — a relay slot always belongs to
	// a group, while a personal schedule has no group.
	GroupName string
	// Slot range comes from group_relay_slots and is only set for group
	// sessions; a personal session's range lives in StartPosition/EndPosition.
	SlotStartSurah *int
	SlotStartAyah  *int
	SlotEndSurah   *int
	SlotEndAyah    *int
}

type PlanOverview struct {
	Plan             PlanSummary            `json:"plan"`
	Progress         OverviewProgress       `json:"progress"`
	SchedulesSummary PlanSchedulesSummary   `json:"schedulesSummary"`
	Today            *OverviewScheduleItem  `json:"today"`
	Schedules        []OverviewScheduleItem `json:"schedules"`
	Consistency      []ConsistencyEntry     `json:"consistency"`
}
