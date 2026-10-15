package repository

import (
	"context"
	"time"

	"qurafy-services/internal/reminder/entity"
)

// ReminderRepository stores the user's reminder switches and the scheduling
// state the background job maintains for them.
type ReminderRepository interface {
	// FindSettingsByUserID returns the user-level settings. The bool is false
	// when the user has no settings row yet, which is the normal state until
	// they touch a reminder for the first time.
	FindSettingsByUserID(ctx context.Context, userID string) (entity.ReminderSharedSettings, bool, error)

	// FindSettingsByUserIDs returns the settings for a whole batch, keyed by user
	// id. Readers with no row yet are simply absent, so one query serves every
	// reader in a batch.
	FindSettingsByUserIDs(ctx context.Context, userIDs []string) (map[string]entity.ReminderSharedSettings, error)

	// UpsertSettings writes the whole user-level settings row.
	UpsertSettings(ctx context.Context, settings entity.ReminderSharedSettings) (entity.ReminderSharedSettings, error)

	// FindByUserID returns every stored kind switch for the user.
	FindByUserID(ctx context.Context, userID string) ([]entity.UserReminder, error)

	// UpsertKind writes one kind switch, creating the row on first use.
	UpsertKind(ctx context.Context, reminder entity.UserReminder) (entity.UserReminder, error)

	// DeactivateKinds switches the named kinds off and clears their schedules.
	// Kinds not named are left untouched, which is what BR-REM-3 requires.
	DeactivateKinds(ctx context.Context, userID string, kinds []entity.ReminderKind) (int, error)

	// UpdateNextSendAt stores the next allowed send instant, or nil to mark the
	// row dormant.
	UpdateNextSendAt(ctx context.Context, id string, nextSendAt *time.Time) error

	// ListDue returns active rows whose send time has arrived, oldest first.
	ListDue(ctx context.Context, now time.Time, limit int) ([]entity.ScheduledReminder, error)

	// ListDormant returns active rows with no send time, least recently
	// reconciled first so the round-robin is fair.
	ListDormant(ctx context.Context, limit int) ([]entity.ScheduledReminder, error)

	// TouchReconciled advances the round-robin cursor on the named rows.
	TouchReconciled(ctx context.Context, ids []string, at time.Time) error
}

// DeviceRepository stores the push tokens a user's reminders are delivered to.
type DeviceRepository interface {
	// Upsert registers or refreshes a token. A token identifies one app
	// installation, so it belongs to exactly one user at a time and moves when
	// the device signs into another account.
	Upsert(ctx context.Context, device entity.UserDevice) (entity.UserDevice, error)

	// Deactivate switches one of the user's tokens off.
	Deactivate(ctx context.Context, userID string, token string) error

	// FindActiveByUserID returns every token delivery should fan out to.
	FindActiveByUserID(ctx context.Context, userID string) ([]entity.UserDevice, error)

	// FindActiveByUserIDs returns the active tokens for a whole batch, grouped by
	// reader, so a fan-out reads them in one query.
	FindActiveByUserIDs(ctx context.Context, userIDs []string) (map[string][]entity.UserDevice, error)

	// MarkInvalid switches tokens off after the provider reported them gone.
	MarkInvalid(ctx context.Context, tokens []string) (int, error)
}

// LogRepository is the durable record of every reminder slot and the source of
// the BR-REM-11 measurement.
type LogRepository interface {
	// ClaimSlot inserts the slot row. The bool is false when the slot was
	// already taken, which is the database-level guarantee that one reminder of
	// a given kind is sent at most once per local day.
	ClaimSlot(ctx context.Context, log entity.ReminderLog) (entity.ReminderLog, bool, error)

	// MarkSent records a successful delivery.
	MarkSent(ctx context.Context, id string, providerMessageID string, deviceCount int, at time.Time) error

	// MarkFailed records an attempted delivery that did not succeed.
	MarkFailed(ctx context.Context, id string) error

	// MarkTerminal records a slot that was deliberately not delivered.
	MarkTerminal(ctx context.Context, id string, status entity.ReminderStatus, reason *entity.SkipReason) error

	// RecordOpen marks the reminder as read. It only changes a row that is
	// still unopened, was actually sent, and was opened inside the window, so
	// the bool reports whether anything changed rather than whether the row
	// exists. Callers must not surface that difference.
	RecordOpen(ctx context.Context, id string, userID string, at time.Time, source entity.OpenSource, window time.Duration) (bool, error)

	// CountSentOnDate counts the reminders that reached the user on a local
	// date. Slots that failed, were skipped, or were cancelled did not reach
	// anyone, and a slot still in flight has not reached anyone yet either, so
	// none of them consume the daily ceiling.
	CountSentOnDate(ctx context.Context, userID string, localDate time.Time) (int, error)

	// HasResumeLogForPause reports whether a comeback message has already been
	// recorded for the pause that ended on the given date.
	HasResumeLogForPause(ctx context.Context, userID string, pauseEndedOn time.Time) (bool, error)

	// ReclaimStalePending fails slots left pending by a process that died.
	ReclaimStalePending(ctx context.Context, olderThan time.Time) (int, error)
}
