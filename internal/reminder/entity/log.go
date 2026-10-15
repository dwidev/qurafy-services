package entity

import "time"

// OpenWindow is how long after delivery a reminder still counts as useful when
// it is opened (BR-REM-11). The reminder is daily, so the question the metric
// answers is whether that day's nudge worked that day; a longer window would
// blur two days of sends together and make send hours incomparable.
const OpenWindow = 24 * time.Hour

// ResumeWindow is how long after a pause ends the comeback message stays
// relevant (BR-PAUSE-11). Once it has passed, nothing is sent until the plan is
// actually resumed.
const ResumeWindow = 72 * time.Hour

// OpenSource records what told us the reminder was read.
type OpenSource string

const (
	// OpenSourcePushTap means the reader tapped the notification.
	OpenSourcePushTap OpenSource = "push_tap"
	// OpenSourceAppOpen means the app noticed it had been opened while the
	// reminder was still fresh.
	OpenSourceAppOpen OpenSource = "app_open"
)

// IsValidOpenSource reports whether the value is one of the two known sources.
func IsValidOpenSource(value string) bool {
	switch OpenSource(value) {
	case OpenSourcePushTap, OpenSourceAppOpen:
		return true
	default:
		return false
	}
}

// ReminderLog is the durable record of one reminder slot. It holds no tokens,
// no note contents, and no message text: it exists so delivery and usefulness
// can be evaluated without storing anything personal.
type ReminderLog struct {
	ID                string
	UserID            string
	PlanID            *string
	Kind              ReminderKind
	LocalDate         time.Time
	PauseEndedOn      *time.Time
	ScheduledAt       *time.Time
	SentAt            *time.Time
	Status            ReminderStatus
	SkipReason        *SkipReason
	ProviderMessageID *string
	DeviceCount       int
	AttemptCount      int
	OpenedAt          *time.Time
	OpenSource        *OpenSource
}
