package entity

import (
	"time"

	"qurafy-services/pkg/quiethours"
)

// Defaults applied when a reader has no preferences row yet.
//
// HikmahEnabled defaults to true, which is the deliberate exception recorded as
// BR-NOTIF-10: the daily verse is on without being asked for. The three
// conditions that make the exception defensible are enforced elsewhere — it
// obeys quiet hours, it counts against the system push ceiling, and it can be
// switched off in one step from inside its own notification.
const (
	DefaultHikmahEnabled     = true
	DefaultPencapaianEnabled = true
	DefaultHikmahSendHour    = 5
	MaxSendHour              = 23
	// DefaultTimezone matches the reminder default, so a reader who has never
	// touched either setting is placed identically by both schedulers.
	DefaultTimezone = "Asia/Jakarta"
)

// Preferences is one reader's switches for the system notification kinds.
type Preferences struct {
	UserID            string
	HikmahEnabled     bool
	PencapaianEnabled bool
	// HikmahSendHour overrides the global hour when set. Nil means "use the
	// reminder send hour", so the global setting can change without a migration.
	HikmahSendHour   *int
	HikmahNextSendAt *time.Time
	LastReconciledAt *time.Time
}

// EffectiveSendHour resolves the hour the daily verse goes out at.
func (p Preferences) EffectiveSendHour(fallback int) int {
	if p.HikmahSendHour != nil {
		return *p.HikmahSendHour
	}

	return fallback
}

// Schedule is the slice of reminder settings the notification scheduler reads.
// It is passed in rather than stored here because a quiet window duplicated
// into a second table is a quiet window guaranteed to drift.
type Schedule struct {
	Timezone         string
	QuietHours       quiethours.QuietHours
	ReminderSendHour int
}

// ScheduledPreference pairs one reader's switches with the schedule they are
// placed against, which is the shape every delivery decision needs.
type ScheduledPreference struct {
	Preferences Preferences
	Schedule    Schedule
}

// ReminderKindView is what the reminder domain hands over when a reminder has
// been delivered and needs a list row.
type ReminderKindView struct {
	UserID        string
	ReminderLogID string
	PlanID        *string
	Kind          Kind
	Title         string
	Body          string
	LocalDate     time.Time
}

// Progress is the slice of reading state achievement detection depends on.
type Progress struct {
	UserID          string
	CurrentStreak   int
	LongestStreak   int
	TotalPagesRead  int
	PagesReadToday  int
	LastActiveDate  *time.Time
	TotalKhatamDone int
}
