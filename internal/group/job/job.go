package job

import (
	"context"
	"log/slog"
	"strconv"
	"time"

	"qurafy-services/internal/group/repository"
	"qurafy-services/internal/group/usecase"
	"qurafy-services/pkg/timeutil"
)

// GroupReader is the narrow slice of the group repository the job needs: the
// running groups to scan. Defined locally so the job does not depend on the
// whole repository surface and a test can stub just these methods.
type GroupReader interface {
	ListActiveStartedGroups(ctx context.Context, limit int) ([]repository.GroupRecord, error)
}

// MemberReader is the narrow slice of the member repository the job needs: the
// active member IDs of one group, for the relay-opened broadcast.
type MemberReader interface {
	ListActiveUserIDs(ctx context.Context, groupID string) ([]string, error)
}

// RelaySlotReader is the narrow slice of the relay slot repository the job
// needs: the two scans.
type RelaySlotReader interface {
	ListSlotsScheduledOnDate(ctx context.Context, groupID string, onDate time.Time) ([]repository.RelaySlotRecord, error)
	ListOverdueSlotsBefore(ctx context.Context, groupID string, before time.Time) ([]repository.RelaySlotRecord, error)
}

// Locker is the narrow slice of the Redis store the job needs: the atomic
// increment that claims a window bucket.
type Locker interface {
	Incr(ctx context.Context, key string, expiration time.Duration) (int64, error)
}

// Options configures the group notification job.
type Options struct {
	// FlushInterval is how often the job scans for a turn that is due today and
	// for slots that fell overdue. It is the group domain's own cadence and is
	// deliberately slower than the notification job's flush: a group turn is not
	// a real-time promise, and the push itself is flushed by the notification
	// job on its own short interval.
	FlushInterval time.Duration
	// TurnScanBatchSize bounds how many groups the turn-today scan visits.
	TurnScanBatchSize int
	// RelayScanBatchSize bounds how many groups the relay-opened scan visits.
	RelayScanBatchSize int
}

// DefaultOptions are used for any field left at its zero value.
func DefaultOptions() Options {
	return Options{
		FlushInterval:      5 * time.Minute,
		TurnScanBatchSize:  100,
		RelayScanBatchSize: 50,
	}
}

// MinInterval is the floor on the flush interval, mirroring the notification job.
const MinInterval = time.Second

func (o Options) withDefaults() Options {
	defaults := DefaultOptions()

	if o.FlushInterval < MinInterval {
		o.FlushInterval = defaults.FlushInterval
	}

	if o.TurnScanBatchSize <= 0 {
		o.TurnScanBatchSize = defaults.TurnScanBatchSize
	}

	if o.RelayScanBatchSize <= 0 {
		o.RelayScanBatchSize = defaults.RelayScanBatchSize
	}

	return o
}

// Job scans running groups and hands turn-today and relay-opened facts to the
// notification domain via the GroupNotifier port. It never writes
// notification_items itself and never sends a push: both are the notification
// domain's job (group-notifications.md §11).
//
// It follows the notification job's pattern — one goroutine, RunOnce + safeTick,
// a Redis bucket lock — but is a separate job with its own lock key so the two
// do not block each other (§11.3).
type Job struct {
	notifier   usecase.GroupNotifier
	groups     GroupReader
	members    MemberReader
	relaySlots RelaySlotReader
	cache      Locker
	logger     *slog.Logger
	clock      func() time.Time
	opts       Options
}

// New builds the group job. A nil notifier means events are observed but never
// recorded, which is the correct state before the notification domain is wired.
func New(
	notifier usecase.GroupNotifier,
	groups GroupReader,
	members MemberReader,
	relaySlots RelaySlotReader,
	cache Locker,
	logger *slog.Logger,
	opts Options,
) *Job {
	if logger == nil {
		logger = slog.Default()
	}

	logger = logger.With("component", "group_notification_job")

	return &Job{
		notifier:   notifier,
		groups:     groups,
		members:    members,
		relaySlots: relaySlots,
		cache:      cache,
		logger:     logger,
		clock:      time.Now,
		opts:       opts.withDefaults(),
	}
}

// WithClock swaps the clock. Tests pin it so a tick is deterministic.
func (j *Job) WithClock(now func() time.Time) *Job {
	if now != nil {
		j.clock = now
	}

	return j
}

// Run ticks until the context is cancelled.
func (j *Job) Run(ctx context.Context) {
	ticker := time.NewTicker(j.opts.FlushInterval)
	defer ticker.Stop()

	j.logger.Info("group notification job started", "flush_interval", j.opts.FlushInterval.String())

	// Catch up immediately so a restart does not wait a full interval.
	j.safeTick(ctx)

	for {
		select {
		case <-ctx.Done():
			j.logger.Info("group notification job stopped")
			return
		case <-ticker.C:
			j.safeTick(ctx)
		}
	}
}

// safeTick keeps a failed tick from reaching the process.
func (j *Job) safeTick(ctx context.Context) {
	defer func() {
		if recovered := recover(); recovered != nil {
			j.logger.Error("group notification job tick panicked", "panic", recovered)
		}
	}()

	tickCtx, cancel := context.WithTimeout(ctx, j.opts.FlushInterval)
	defer cancel()

	if err := j.RunOnce(tickCtx, j.clock()); err != nil {
		j.logger.Error("group notification job tick failed", "error", err)
	}
}

// RunOnce performs one pass: the turn-today scan and the relay-opened scan. It
// is exported so the pass can be triggered directly with a pinned clock.
func (j *Job) RunOnce(ctx context.Context, now time.Time) error {
	if !j.acquireLock(ctx, "scan", j.opts.FlushInterval, now) {
		return nil
	}

	// Turn-today scan (§10.1).
	groups, err := j.groups.ListActiveStartedGroups(ctx, j.opts.TurnScanBatchSize)
	if err != nil {
		return err
	}

	turns := 0
	for _, group := range groups {
		turns += j.scanTurnToday(ctx, group, now)
	}

	if turns > 0 {
		j.logger.Info("group turns recorded", "count", turns)
	}

	// Relay-opened scan (§10.2). It shares the same lock bucket because both
	// scans are cheap relative to the notification job's flush, and running them
	// on one cadence keeps a single goroutine and a single shutdown path.
	relays, err := j.groups.ListActiveStartedGroups(ctx, j.opts.RelayScanBatchSize)
	if err != nil {
		return err
	}

	relayed := 0
	for _, group := range relays {
		relayed += j.scanRelayOpened(ctx, group, now)
	}

	if relayed > 0 {
		j.logger.Info("group relay-opened recorded", "count", relayed)
	}

	return nil
}

// scanTurnToday finds the slots of one group that fall on today's date in the
// host's timezone and hands each holder a "giliran hari ini" fact.
//
// Two zones in one pass and deliberately not swapped (§10.1): the slot is chosen
// by the HOST's date — a slot scheduled "today" for the group — while the
// notification row is stamped by the MEMBER's date inside the notification
// domain (via localDateFor). The group job only resolves the host side.
func (j *Job) scanTurnToday(ctx context.Context, group repository.GroupRecord, now time.Time) int {
	if j.notifier == nil {
		return 0
	}

	loc := loadTimezone(group.HostTimezone)
	today := timeutil.DateOnly(now.In(loc))

	slots, err := j.relaySlots.ListSlotsScheduledOnDate(ctx, group.ID, today)
	if err != nil {
		j.logger.Warn("turn-today scan failed", "groupID", group.ID, "error", err)
		return 0
	}

	// Collect the distinct holders whose slot falls today, then hand the whole
	// group over in one batch. The notification domain resolves each member's
	// switch and local date and writes one statement, instead of one insert per
	// slot.
	userIDs := make([]string, 0, len(slots))

	for _, slot := range slots {
		if slot.AssigneeID == nil {
			continue
		}

		userIDs = append(userIDs, *slot.AssigneeID)
	}

	if len(userIDs) == 0 {
		return 0
	}

	recorded, err := j.notifier.RecordGroupTurns(ctx, group.ID, group.Name, userIDs)
	if err != nil {
		j.logger.Warn("record group turns failed", "groupID", group.ID, "error", err)
		return 0
	}

	return recorded
}

// scanRelayOpened finds the slots of one group that have fallen overdue and
// broadcasts a "porsi dibuka untuk relay" fact to every member. The dedup key in
// the notification domain prevents the same slot being announced twice.
func (j *Job) scanRelayOpened(ctx context.Context, group repository.GroupRecord, now time.Time) int {
	if j.notifier == nil {
		return 0
	}

	loc := loadTimezone(group.HostTimezone)
	today := timeutil.DateOnly(now.In(loc))

	slots, err := j.relaySlots.ListOverdueSlotsBefore(ctx, group.ID, today)
	if err != nil {
		j.logger.Warn("relay-opened scan failed", "groupID", group.ID, "error", err)
		return 0
	}

	if len(slots) == 0 {
		return 0
	}

	// The broadcast reaches every active member, so the member list is fetched
	// once per group rather than once per slot.
	memberIDs, err := j.members.ListActiveUserIDs(ctx, group.ID)
	if err != nil {
		j.logger.Warn("list members for relay-opened failed", "groupID", group.ID, "error", err)
		return 0
	}

	if len(memberIDs) == 0 {
		return 0
	}

	// Satu notif per anggota ("N porsi terbuka"), bukan satu notif per slot:
	// bila banyak porsi lewat tenggat sekaligus, cukup satu notif dengan count.
	created, err := j.notifier.RecordRelayOpened(ctx, group.ID, group.Name, len(slots), memberIDs)
	if err != nil {
		j.logger.Warn("record relay opened failed",
			"groupID", group.ID, "openedCount", len(slots), "error", err)
		return 0
	}

	return created
}

// acquireLock claims a window bucket so two ticks cannot overlap and a second
// replica cannot run the same pass. The key namespace is separate from the
// notification job's, so the two jobs never block each other (§11.3).
//
// Failing open is deliberate: a Redis problem should not stop group
// notifications, and the notification domain's dedup keys still prevent
// duplicate rows.
func (j *Job) acquireLock(ctx context.Context, name string, window time.Duration, now time.Time) bool {
	if j.cache == nil {
		return true
	}

	seconds := max(int64(window.Seconds()), 1)
	bucket := now.Unix() / seconds
	key := "group:notification:" + name + ":" + strconv.FormatInt(bucket, 10)

	count, err := j.cache.Incr(ctx, key, window)
	if err != nil {
		j.logger.Warn("group notification tick lock unavailable", "name", name, "error", err)
		return true
	}

	return count == 1
}

// loadTimezone resolves an IANA name, falling back to UTC when unknown. Kept
// local to the job so the job does not reach into the usecase's unexported
// helper.
func loadTimezone(name string) *time.Location {
	if name == "" {
		return time.UTC
	}

	loc, err := time.LoadLocation(name)
	if err != nil {
		return time.UTC
	}

	return loc
}
