package job

import (
	"context"
	"log/slog"
	"strconv"
	"sync"
	"time"

	"qurafy-services/internal/notification/usecase"
	"qurafy-services/pkg/push"
	redispkg "qurafy-services/pkg/redis"
)

// Options configures the notification job.
type Options struct {
	// FlushInterval is how often the job publishes due verses and delivers
	// whatever is queued. It is short because an achievement should not wait
	// minutes to be celebrated.
	FlushInterval time.Duration
	// ReconcileInterval bounds how often the milestone scan runs. It is nested
	// inside the flush tick rather than given its own ticker, so there is one
	// goroutine and one shutdown path.
	ReconcileInterval time.Duration
	// BatchSize bounds how many rows one phase handles.
	BatchSize int
	// Concurrency bounds how many deliveries run at once.
	Concurrency int
}

// DefaultOptions are used for any field left at its zero value.
func DefaultOptions() Options {
	return Options{
		FlushInterval:     60 * time.Second,
		ReconcileInterval: 5 * time.Minute,
		BatchSize:         200,
		Concurrency:       8,
	}
}

// MinInterval is the floor on the flush interval. The tick body runs
// synchronously and its own deadline is the interval, so a sub-second value
// would both fire continuously and time out before its first query.
const MinInterval = time.Second

func (o Options) withDefaults() Options {
	defaults := DefaultOptions()

	if o.FlushInterval < MinInterval {
		o.FlushInterval = defaults.FlushInterval
	}

	if o.ReconcileInterval < MinInterval {
		o.ReconcileInterval = defaults.ReconcileInterval
	}

	if o.BatchSize <= 0 {
		o.BatchSize = defaults.BatchSize
	}

	if o.Concurrency <= 0 {
		o.Concurrency = defaults.Concurrency
	}

	return o
}

// Job publishes and delivers system notifications on a timer.
//
// It runs inside the api process, alongside the reminder job rather than as part
// of it. The reason is the deadline: the reminder tick wraps its whole pass in a
// timeout equal to its own interval, so appending a verse fan-out over every
// reader to that budget would let a slow fan-out push reminder delivery past its
// deadline and get it skipped as missed_window — on the one path that has a
// real-time promise.
type Job struct {
	notifications *usecase.Service
	sender        push.Sender
	cache         redispkg.Store
	logger        *slog.Logger
	clock         func() time.Time
	opts          Options
}

// New builds the job. A nil sender means nothing can be delivered; a tick then
// does its bookkeeping and sends nothing, which is what keeps a missing Firebase
// credential from taking the API down.
func New(
	notifications *usecase.Service,
	sender push.Sender,
	cache redispkg.Store,
	logger *slog.Logger,
	opts Options,
) *Job {
	if logger == nil {
		logger = slog.Default()
	}

	// Tag every line this job writes with its component, so an operator can pull
	// one job's trace out of the shared api stream without reading message text.
	logger = logger.With("component", "notification_job")

	return &Job{
		notifications: notifications,
		sender:        sender,
		cache:         cache,
		logger:        logger,
		clock:         time.Now,
		opts:          opts.withDefaults(),
	}
}

// WithClock swaps the clock. Tests pin it so a tick is deterministic.
func (j *Job) WithClock(now func() time.Time) *Job {
	if now != nil {
		j.clock = now
	}

	return j
}

// Run ticks until the context is cancelled. It returns on shutdown rather than
// blocking it.
func (j *Job) Run(ctx context.Context) {
	ticker := time.NewTicker(j.opts.FlushInterval)
	defer ticker.Stop()

	j.logger.Info("notification job started", "flush_interval", j.opts.FlushInterval.String())

	// Catch up immediately: a restart must not wait a full interval before
	// noticing a verse that came due while the process was down.
	j.safeTick(ctx)

	for {
		select {
		case <-ctx.Done():
			j.logger.Info("notification job stopped")
			return
		case <-ticker.C:
			j.safeTick(ctx)
		}
	}
}

// safeTick keeps a failed tick from reaching the process. The job shares a
// process with the HTTP server, so a panic here must not take the API down.
func (j *Job) safeTick(ctx context.Context) {
	defer func() {
		if recovered := recover(); recovered != nil {
			j.logger.Error("notification job tick panicked", "panic", recovered)
		}
	}()

	tickCtx, cancel := context.WithTimeout(ctx, j.opts.FlushInterval)
	defer cancel()

	if err := j.RunOnce(tickCtx, j.clock()); err != nil {
		j.logger.Error("notification job tick failed", "error", err)
	}
}

// RunOnce performs one pass. It is exported so the pass can be triggered
// directly, with a pinned clock and a fake sender, without a ticker.
func (j *Job) RunOnce(ctx context.Context, now time.Time) error {
	if !j.acquireLock(ctx, "flush", j.opts.FlushInterval, now) {
		return nil
	}

	revived, err := j.notifications.ReconcileHikmahDormant(ctx, now, j.opts.BatchSize)
	if err != nil {
		return err
	}

	if revived > 0 {
		j.logger.Info("hikmah rows revived", "count", revived)
	}

	fanOut, err := j.notifications.FanOutHikmah(ctx, now, j.opts.BatchSize)
	if err != nil {
		return err
	}

	// The milestone scan is expensive and has no deadline, so it runs on its own
	// bucket even though it shares the tick.
	if j.acquireLock(ctx, "reconcile", j.opts.ReconcileInterval, now) {
		backfilled, err := j.notifications.ReconcileHikmahPreferences(ctx, j.opts.BatchSize)
		if err != nil {
			return err
		}

		if backfilled > 0 {
			j.logger.Info("hikmah preferences backfilled", "count", backfilled)
		}

		// The recap's dormant pass shares the reconcile bucket: both give a send
		// time back to a row that lost one, and neither has a deadline.
		revivedRecap, err := j.notifications.ReconcileRecapDormant(ctx, now, j.opts.BatchSize)
		if err != nil {
			return err
		}

		if revivedRecap > 0 {
			j.logger.Info("recap rows revived", "count", revivedRecap)
		}

		recorded, err := j.notifications.ReconcileAchievements(ctx, now, j.opts.BatchSize)
		if err != nil {
			return err
		}

		if recorded > 0 {
			j.logger.Info("achievements recorded", "count", recorded)
		}
	}

	recapFanOut, err := j.notifications.FanOutWeeklyRecap(ctx, now, j.opts.BatchSize)
	if err != nil {
		return err
	}

	if recapFanOut.Sent > 0 {
		j.logger.Info("weekly recaps published", "due", recapFanOut.Due, "sent", recapFanOut.Sent)
	}

	// Retention runs at most once a day, on its own day-long bucket.
	if j.acquireLock(ctx, "prune:"+now.UTC().Format("2006-01-02"), 24*time.Hour, now) {
		pruned, err := j.notifications.Prune(ctx, now, j.opts.BatchSize)
		if err != nil {
			return err
		}

		if pruned > 0 {
			j.logger.Info("notification rows pruned", "count", pruned)
		}
	}

	dispatches, summary, err := j.notifications.PreparePushBatch(ctx, now, j.opts.BatchSize)
	if err != nil {
		return err
	}

	j.logger.Info("notification tick",
		"pending", summary.Pending,
		"dispatched", summary.Dispatched,
		"suppressed", summary.Suppressed,
		"skipped", summary.Skipped,
		"failed", summary.Failed,
		"verses", fanOut.Verses,
	)

	j.deliverAll(ctx, dispatches)

	return nil
}

// deliverAll sends the dispatches with a bounded worker pool. One reader's
// devices go out in a single send.
func (j *Job) deliverAll(ctx context.Context, dispatches []usecase.Dispatch) {
	if len(dispatches) == 0 {
		return
	}

	var waitGroup sync.WaitGroup

	slots := make(chan struct{}, j.opts.Concurrency)

	for _, dispatch := range dispatches {
		if ctx.Err() != nil {
			break
		}

		waitGroup.Add(1)
		slots <- struct{}{}

		go func(dispatch usecase.Dispatch) {
			defer waitGroup.Done()
			defer func() { <-slots }()

			// A panic while sending or recording one notification must not reach
			// the process. This goroutine is detached from safeTick's recover, so
			// it needs its own: the job shares a process with the HTTP server.
			defer func() {
				if recovered := recover(); recovered != nil {
					j.logger.Error("notification delivery panicked",
						"item_id", dispatch.ItemID,
						"panic", recovered,
					)
				}
			}()

			j.deliver(ctx, dispatch)
		}(dispatch)
	}

	waitGroup.Wait()
}

// deliver sends one notification and records the outcome. A failed send is not
// retried: a push reappearing at a random later hour would break the quiet hours
// rule, and the provider already retries transient transport failures itself.
func (j *Job) deliver(ctx context.Context, dispatch usecase.Dispatch) {
	if j.sender == nil {
		j.logger.Warn("notification sender is not configured", "kind", dispatch.Kind)
		return
	}

	result, err := j.sender.Send(ctx, push.Message{
		Title:     dispatch.Title,
		Body:      dispatch.Body,
		Data:      dispatch.Payload,
		Tokens:    dispatch.Tokens,
		ChannelID: push.ChannelNotifications,
	})
	if err != nil {
		// The provider's error text can echo the token, so only the shape of the
		// failure is logged.
		j.logger.Error("notification delivery failed",
			"kind", dispatch.Kind,
			"item_id", dispatch.ItemID,
		)

		if markErr := j.notifications.MarkPushFailed(ctx, dispatch.ItemID, nil); markErr != nil {
			j.logger.Error("record notification failure", "item_id", dispatch.ItemID, "error", markErr)
		}

		return
	}

	if result.SuccessCount == 0 {
		if markErr := j.notifications.MarkPushFailed(ctx, dispatch.ItemID, result.StaleTokens); markErr != nil {
			j.logger.Error("record notification failure", "item_id", dispatch.ItemID, "error", markErr)
		}

		return
	}

	if err := j.notifications.MarkPushed(
		ctx,
		dispatch.ItemID,
		result.MessageID,
		result.SuccessCount,
		j.clock(),
	); err != nil {
		j.logger.Error("record notification delivery", "item_id", dispatch.ItemID, "error", err)
		return
	}

	if len(result.StaleTokens) > 0 {
		// The delivery still counts; only the dead tokens need retiring. This
		// must not go through the failure path, which would overwrite a
		// successful send.
		if err := j.notifications.InvalidateTokens(ctx, result.StaleTokens); err != nil {
			j.logger.Error("invalidate stale tokens", "item_id", dispatch.ItemID, "error", err)
		}
	}
}

// acquireLock claims a window bucket so two ticks cannot overlap, and so a
// second replica cannot run the same pass. Incr is the atomic primitive: the
// first caller receives 1 and owns the bucket, and the key expires on its own so
// a lost expiry cannot wedge the job.
//
// Failing open is deliberate: a Redis problem should not stop notifications, and
// the database dedup keys still prevent duplicate rows.
func (j *Job) acquireLock(ctx context.Context, name string, window time.Duration, now time.Time) bool {
	if j.cache == nil {
		return true
	}

	seconds := max(int64(window.Seconds()), 1)
	bucket := now.Unix() / seconds
	key := "notification:" + name + ":" + strconv.FormatInt(bucket, 10)

	count, err := j.cache.Incr(ctx, key, window)
	if err != nil {
		j.logger.Warn("notification tick lock unavailable", "name", name, "error", err)
		return true
	}

	return count == 1
}
