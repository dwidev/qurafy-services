package repository

import (
	"context"
	"time"

	"qurafy-services/internal/notification/entity"
)

// ListFilter narrows a page of the notification list.
type ListFilter struct {
	// Category is nil for "every category".
	Category   *entity.Category
	UnreadOnly bool
	Limit      int
	Offset     int
}

// ItemRepository is the notification list and its delivery state.
type ItemRepository interface {
	// Create inserts one item. The bool is false when the dedup key was already
	// taken, which is the database-level guarantee that an emission happens at
	// most once (BR-NOTIF-7).
	Create(ctx context.Context, item entity.Item) (entity.Item, bool, error)

	List(ctx context.Context, userID string, filter ListFilter) ([]entity.Item, error)
	Count(ctx context.Context, userID string, filter ListFilter) (int, error)

	// MarkRead reports how many rows changed: zero means it was already read, or
	// the id does not belong to this reader.
	MarkRead(ctx context.Context, id string, userID string, at time.Time) (int, error)
	MarkUnread(ctx context.Context, id string, userID string) (int, error)
	MarkAllRead(ctx context.Context, userID string, at time.Time, category *entity.Category) (int, error)

	CountUnread(ctx context.Context, userID string) (int, error)
	CountUnreadByCategory(ctx context.Context, userID string) (map[entity.Category]int, error)

	// ListPendingPush returns rows waiting for delivery, oldest first.
	ListPendingPush(ctx context.Context, limit int) ([]entity.Item, error)

	// CreateDailyVerseRows writes one verse row per reader in a single statement,
	// so the fan-out does not issue one insert per reader. It returns how many
	// rows were newly created; a repeated fan-out conflicts and inserts nothing.
	CreateDailyVerseRows(ctx context.Context, userIDs []string, verse entity.DailyVerse, localDate time.Time, payload map[string]string, dedupKey string) (int, error)

	// CreateGroupTurnRows writes one "giliran hari ini" row per member in a
	// single statement, so a group with several portions due the same day does
	// not issue one insert per member. Unlike the daily verse, each member has
	// their own local date and dedup key, so the rows are passed through as a
	// per-member set rather than as a shared value. It returns how many rows
	// were newly created.
	CreateGroupTurnRows(ctx context.Context, params CreateGroupTurnRowsParams) (int, error)

	// CountSystemPushesByUserAndDate counts, per reader and local date, the pushes
	// of the system class (pencapaian, hikmah, recap) that reached them from the
	// given date onward. Reminder projections are excluded by their push status,
	// and the kelompok category is excluded by category so it has its own
	// allowance (BR-NOTIF-8). It is one query for a whole batch, so the flusher
	// does not count per item.
	CountSystemPushesByUserAndDate(ctx context.Context, userIDs []string, from time.Time) (map[string]map[string]int, error)

	// CountGroupPushesByUserAndDate counts, per reader and local date, the
	// kelompok pushes that reached them from the given date onward. It is the
	// group class's own ceiling, separate from the system class (BR-NOTIF-14).
	CountGroupPushesByUserAndDate(ctx context.Context, userIDs []string, from time.Time) (map[string]map[string]int, error)

	MarkPushed(ctx context.Context, id string, providerMessageID string, deviceCount int, at time.Time) error
	MarkPushFailed(ctx context.Context, id string) error
	MarkPushTerminal(ctx context.Context, id string, status entity.PushStatus) error

	DeleteOlderThan(ctx context.Context, before time.Time, limit int) (int, error)
}

// DailyVerseRepository is the frozen record of which verse was published when.
type DailyVerseRepository interface {
	Find(ctx context.Context, date time.Time) (entity.DailyVerse, bool, error)

	// Claim inserts the day's verse, or reports that one was already published.
	Claim(ctx context.Context, verse entity.DailyVerse) (entity.DailyVerse, bool, error)
}

// NextSendAt is one reader's next verse send instant. A nil instant marks the
// row dormant, the same as the single-reader update.
type NextSendAt struct {
	UserID     string
	NextSendAt *time.Time
}

// GroupTurnRow is one member's "giliran hari ini" fact, already stamped with the
// member's own local date and dedup key. The shared fields (category, kind,
// title, body, payload, source) live on CreateGroupTurnRowsParams because they
// are identical across the whole group.
type GroupTurnRow struct {
	UserID    string
	LocalDate time.Time
	DedupKey  string
}

// CreateGroupTurnRowsParams carries one group's batch of turn rows plus the
// fields every row shares.
type CreateGroupTurnRowsParams struct {
	Rows     []GroupTurnRow
	Category entity.Category
	Kind     entity.Kind
	Title    string
	Body     string
	Payload  map[string]string
	SourceID string
}

// PreferencesRepository stores the system notification switches and the
// scheduling state the job maintains for them.
type PreferencesRepository interface {
	// Find returns the reader's switches. The bool is false when no row exists
	// yet, which is the normal state until they touch the panel or the backfill
	// reaches them.
	Find(ctx context.Context, userID string) (entity.Preferences, bool, error)

	// FindMany resolves a whole batch of readers' switches in one statement,
	// keyed by reader, so a fan-out does not read one row per reader. Readers
	// with no row yet are simply absent from the map, matching the single
	// reader's "found=false" state.
	FindMany(ctx context.Context, userIDs []string) (map[string]entity.Preferences, error)

	// BackfillMissing creates the default row for readers who do not have one
	// yet, so the daily verse can be scheduled for them. It returns how many
	// rows it created.
	BackfillMissing(ctx context.Context, limit int) (int, error)

	Upsert(ctx context.Context, preferences entity.Preferences) (entity.Preferences, error)

	// ListDue returns enabled rows whose send time has arrived, oldest first.
	ListDue(ctx context.Context, now time.Time, limit int) ([]entity.ScheduledPreference, error)

	// ListDormant returns enabled rows with no send time, least recently
	// reconciled first so the round-robin stays fair.
	ListDormant(ctx context.Context, limit int) ([]entity.ScheduledPreference, error)

	// UpdateNextSendAt stores the next send instant, or nil to mark the row
	// dormant.
	UpdateNextSendAt(ctx context.Context, userID string, nextSendAt *time.Time) error

	// UpdateNextSendAtBatch stores many readers' next send instants in one
	// statement, so the fan-out does not update one row per reader.
	UpdateNextSendAtBatch(ctx context.Context, values []NextSendAt) error

	// TouchReconciled advances the round-robin cursor on the named rows.
	TouchReconciled(ctx context.Context, userIDs []string, at time.Time) error

	// ListDueRecap returns enabled rows whose recap send time has arrived,
	// oldest first. The recap shares the pencapaian switch rather than owning a
	// third one.
	ListDueRecap(ctx context.Context, now time.Time, limit int) ([]entity.ScheduledPreference, error)

	// ListDormantRecap returns enabled rows with no recap send time, least
	// recently reconciled first so the round-robin stays fair.
	ListDormantRecap(ctx context.Context, limit int) ([]entity.ScheduledPreference, error)

	// UpdateRecapNextSendAt stores the next recap send instant, or nil to mark
	// the cursor dormant.
	UpdateRecapNextSendAt(ctx context.Context, userID string, nextSendAt *time.Time) error

	// UpdateRecapNextSendAtBatch stores many readers' next recap instants in one
	// statement.
	UpdateRecapNextSendAtBatch(ctx context.Context, values []NextSendAt) error
}

// VersePoolRepository is the candidate set the daily verse is drawn from. It is
// declared here but implemented over the Quran domain's storage by an adapter in
// cmd/api, so the notification domain never reads the verses table directly.
type VersePoolRepository interface {
	PoolSize(ctx context.Context) (int, error)
	PoolEntry(ctx context.Context, index int) (entity.HikmahVerse, bool, error)
}
