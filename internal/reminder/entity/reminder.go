package entity

import (
	"time"

	"qurafy-services/pkg/quiethours"
)

// ReminderKind identifies which reminder a row governs. Only toggleable kinds
// get a settings row: the resume kind is issued by the system when a pause ends
// and can never be switched on or off.
type ReminderKind string

const (
	// ReminderKindDaily is the single free daily reminder (MR-7).
	ReminderKindDaily ReminderKind = "daily"
	// ReminderKindWeekend is the Pro contextual reminder sent on the day before
	// the weekend.
	ReminderKindWeekend ReminderKind = "weekend"
	// ReminderKindBehind is the Pro contextual reminder sent when the reader has
	// past days left unread.
	ReminderKindBehind ReminderKind = "behind"
	// ReminderKindResume is the single comeback message sent when a pause ends
	// (BR-PAUSE-11). It has no settings row and cannot be disabled.
	ReminderKindResume ReminderKind = "resume"
)

// ToggleableKinds lists every kind a user may switch on, in the order the app
// presents them. Selection order when several are due is a separate concern:
// see Priority.
func ToggleableKinds() []ReminderKind {
	return []ReminderKind{ReminderKindDaily, ReminderKindWeekend, ReminderKindBehind}
}

// IsValidReminderKind reports whether the value is one of the four known kinds.
func IsValidReminderKind(kind ReminderKind) bool {
	switch kind {
	case ReminderKindDaily, ReminderKindWeekend, ReminderKindBehind, ReminderKindResume:
		return true
	default:
		return false
	}
}

// IsToggleableKind reports whether the kind can be switched on by a user.
func IsToggleableKind(kind ReminderKind) bool {
	switch kind {
	case ReminderKindDaily, ReminderKindWeekend, ReminderKindBehind:
		return true
	default:
		return false
	}
}

// IsProKind reports whether the kind requires Qurafy Pro. The daily reminder is
// deliberately excluded: it is free for good (MR-7), so no capability check may
// gate it.
func IsProKind(kind ReminderKind) bool {
	switch kind {
	case ReminderKindWeekend, ReminderKindBehind:
		return true
	default:
		return false
	}
}

// Priority orders kinds when more than one is due on the same local day. Only
// one reminder is sent per day, so the highest priority wins. A comeback
// message outranks everything, and a contextual reminder outranks the generic
// daily one because it carries more information.
func Priority(kind ReminderKind) int {
	switch kind {
	case ReminderKindResume:
		return 4
	case ReminderKindBehind:
		return 3
	case ReminderKindWeekend:
		return 2
	case ReminderKindDaily:
		return 1
	default:
		return 0
	}
}

// ReminderStatus is the persisted state of one reminder slot.
type ReminderStatus string

const (
	// ReminderStatusPending means the slot is claimed and delivery is in flight.
	ReminderStatusPending ReminderStatus = "pending"
	// ReminderStatusSent means at least one device accepted the push.
	ReminderStatusSent ReminderStatus = "sent"
	// ReminderStatusFailed means delivery was attempted and did not succeed. It
	// is not retried: a daily nudge that reappears at a random hour would break
	// the spirit of BR-REM-4 and BR-REM-10.
	ReminderStatusFailed ReminderStatus = "failed"
	// ReminderStatusCancelled means the reminder was dropped because no send
	// time remained allowed, which is what BR-REM-4 asks for.
	ReminderStatusCancelled ReminderStatus = "cancelled"
	// ReminderStatusSkipped means every other deliberate suppression.
	ReminderStatusSkipped ReminderStatus = "skipped"
)

// SkipReason records why a slot was recorded without a delivery.
type SkipReason string

const (
	// SkipQuietHours is kept for completeness; a reminder landing in quiet hours
	// is normally shifted rather than skipped, so this is only used when the
	// window was changed after the send time had already passed.
	SkipQuietHours SkipReason = "quiet_hours"
	// SkipNoValidSlot means no allowed send time remained within the shift
	// budget, so the reminder was cancelled.
	SkipNoValidSlot SkipReason = "no_valid_slot"
	// SkipAlreadyRead means the reader had already completed the day.
	SkipAlreadyRead SkipReason = "already_read"
	// SkipTierLimit means the package's daily ceiling was already spent.
	SkipTierLimit SkipReason = "tier_limit"
	// SkipHigherPrioritySent means another kind was sent that day instead.
	SkipHigherPrioritySent SkipReason = "higher_priority_sent"
	// SkipMissedWindow means the send time was so far in the past that sending
	// it late would be worse than not sending it at all.
	SkipMissedWindow SkipReason = "missed_window"
)

// ReminderDefaults are applied when a user has no settings row yet.
const (
	DefaultTimezone          = "Asia/Jakarta"
	DefaultSendHour          = 18
	DefaultQuietHoursEnabled = true
	DefaultQuietStartMinutes = 22 * 60
	DefaultQuietEndMinutes   = 4*60 + 30
)

// ResumeSendHour is the hour the comeback message goes out (BR-PAUSE-11). A
// pause ends on a date boundary, so the row is due at local midnight; held to
// this hour instead, the message reads as an invitation to start again rather
// than as a push that wakes the reader.
const ResumeSendHour = 4

// MaxSendHour bounds the chosen send hour, mirroring the database constraint.
// The remaining bounds live in pkg/quiethours because the window arithmetic
// that enforces them is shared with the notification scheduler.
const MaxSendHour = 23

// DefaultBehindSendHourOffset is how many hours after the daily send hour the
// behind reminder fires when the user has not chosen a separate behind hour.
// The offset keeps the safety-net nudge a comfortable while after the daily one.
const DefaultBehindSendHourOffset = 2

// WeekendEveWeekday is the local weekday the weekend reminder fires on, being
// the day before the weekend the product document describes (Saturday and
// Sunday).
const WeekendEveWeekday = time.Friday

// UserReminder is one user's switch for one kind, plus the scheduling state the
// background job maintains for it.
type UserReminder struct {
	ID               string
	UserID           string
	Kind             ReminderKind
	IsActive         bool
	NextSendAt       *time.Time
	LastReconciledAt *time.Time
}

// ReminderSharedSettings holds the user-level half of the reminder settings.
// It lives apart from UserReminder so a single value never has to be kept in
// step across several rows.
type ReminderSharedSettings struct {
	UserID         string
	Timezone       string
	SendHour       int
	BehindSendHour *int
	QuietHours     quiethours.QuietHours
}

// ReminderSettings pairs the shared settings with the per-kind switches, which
// is the shape every read of the reminder settings needs.
type ReminderSettings struct {
	Shared ReminderSharedSettings
	Kinds  []UserReminder
}

// ScheduledReminder is one reminder row joined with the user-level settings the
// scheduler needs in order to decide what to do with it.
type ScheduledReminder struct {
	Reminder UserReminder
	Shared   ReminderSharedSettings
}

// Local day bounds, SameLocalDay, and the whole quiet-hours arithmetic live in
// pkg/quiethours, which the notification scheduler shares.
