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
	// DefaultGroupEnabled is on by default for every tier (BR-NOTIF-14). The
	// whole 'kelompok' category turns off together, never per event.
	DefaultGroupEnabled = true
	// HikmahSendHour is the one hour the daily verse goes out at, read in each
	// reader's local timezone. It is not a per-reader setting: the verse is the
	// same for everyone, so there is nothing to personalise. Quiet hours may
	// still shift the actual instant out of the window.
	HikmahSendHour = 5
	// GroupTurnSendHour is the hour a "giliran hari ini" (group_turn_today) push
	// goes out at, read in each reader's local timezone. Only the daily turn is
	// scheduled to this hour: the other group events (relay opened, member
	// joined, completed) stay event-driven and go out as soon as they happen.
	// Like the verse hour it is not a per-reader setting; quiet hours may still
	// shift the actual instant out of the window.
	GroupTurnSendHour = 7
	// DefaultTimezone matches the reminder default, so a reader who has never
	// touched either setting is placed identically by both schedulers.
	DefaultTimezone = "Asia/Jakarta"
)

// Preferences is one reader's switches for the system notification kinds.
type Preferences struct {
	UserID            string
	HikmahEnabled     bool
	PencapaianEnabled bool
	GroupEnabled      bool
	HikmahNextSendAt  *time.Time
	RecapNextSendAt   *time.Time
	LastReconciledAt  *time.Time
}

// Schedule is the slice of reminder settings the notification scheduler reads.
// It is passed in rather than stored here because a quiet window duplicated
// into a second table is a quiet window guaranteed to drift.
type Schedule struct {
	Timezone   string
	QuietHours quiethours.QuietHours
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
