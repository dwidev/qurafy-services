package job

import (
	"context"
	"log/slog"
	"strconv"
	"sync"
	"time"

	"qurafy-services/internal/reminder/usecase"
	"qurafy-services/pkg/i18n"
	"qurafy-services/pkg/push"
	redispkg "qurafy-services/pkg/redis"
)

// Options configures the reminder job.
type Options struct {
	// Interval is how often the job looks for due reminders.
	Interval time.Duration
	// BatchSize bounds how many due rows one tick handles.
	BatchSize int
	// Concurrency bounds how many deliveries run at once.
	Concurrency int
	// CatchUpWindow bounds how stale a due reminder may be before it is
	// recorded as missed instead of delivered late.
	CatchUpWindow time.Duration
}

// DefaultOptions are used for any field left at its zero value.
func DefaultOptions() Options {
	return Options{
		Interval:      5 * time.Minute,
		BatchSize:     200,
		Concurrency:   8,
		CatchUpWindow: 2 * time.Hour,
	}
}

// MinInterval is the floor on the tick interval. It exists so a misconfigured
// duration cannot turn the loop into a spin: the tick body runs synchronously,
// and its own deadline is the interval, so a sub-second value would both fire
// continuously and time out before its first query.
const MinInterval = time.Second

func (o Options) withDefaults() Options {
	defaults := DefaultOptions()

	if o.Interval < MinInterval {
		o.Interval = defaults.Interval
	}

	if o.BatchSize <= 0 {
		o.BatchSize = defaults.BatchSize
	}

	if o.Concurrency <= 0 {
		o.Concurrency = defaults.Concurrency
	}

	if o.CatchUpWindow <= 0 {
		o.CatchUpWindow = defaults.CatchUpWindow
	}

	return o
}

// Job delivers reminders on a timer. It runs inside the api process rather than
// as its own binary: the deployment needs no extra container, shutdown comes
// from the same context as the server, and one replica means the tick lock is a
// safeguard rather than a correctness requirement. The moment there is a second
// replica, this package moves to its own binary and the lock becomes load
// bearing.
type Job struct {
	reminders *usecase.Service
	sender    push.Sender
	projector ListProjector
	cache     redispkg.Store
	logger    *slog.Logger
	clock     func() time.Time
	opts      Options
	// languages reads the recipient's stored language for push copy. Nil keeps
	// the default, which is the behaviour of a job without the setting wired.
	languages i18n.UserLanguageReader
}

// New builds the job. A nil sender means nothing can be delivered; a tick then
// does its bookkeeping and sends nothing, which is what keeps a missing Firebase
// credential from taking the API down.
func New(
	reminders *usecase.Service,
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
	logger = logger.With("component", "reminder_job")

	return &Job{
		reminders: reminders,
		sender:    sender,
		cache:     cache,
		logger:    logger,
		clock:     time.Now,
		opts:      opts.withDefaults(),
	}
}

// WithLanguageReader wires the recipient's stored language for reminder copy.
func (j *Job) WithLanguageReader(reader i18n.UserLanguageReader) *Job {
	j.languages = reader
	return j
}

// WithClock swaps the clock. Tests pin it so a tick is deterministic.
func (j *Job) WithClock(now func() time.Time) *Job {
	if now != nil {
		j.clock = now
	}

	return j
}

// Run ticks until the context is cancelled. It returns on shutdown rather than
// blocking it, and any slot left pending by a cancelled delivery is reclaimed on
// the next start.
func (j *Job) Run(ctx context.Context) {
	ticker := time.NewTicker(j.opts.Interval)
	defer ticker.Stop()

	j.logger.Info("reminder job started", "interval", j.opts.Interval.String())

	// Catch up immediately: a restart must not wait a full interval before
	// noticing reminders that came due while the process was down.
	j.safeTick(ctx)

	for {
		select {
		case <-ctx.Done():
			j.logger.Info("reminder job stopped")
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
			j.logger.Error("reminder job tick panicked", "panic", recovered)
		}
	}()

	tickCtx, cancel := context.WithTimeout(ctx, j.opts.Interval)
	defer cancel()

	if _, err := j.RunOnce(tickCtx, j.clock()); err != nil {
		j.logger.Error("reminder job tick failed", "error", err)
	}
}

// RunOnce performs one pass. It is exported so the pass can be triggered
// directly, with a pinned clock and a fake sender, without a ticker.
func (j *Job) RunOnce(ctx context.Context, now time.Time) (usecase.TickSummary, error) {
	var summary usecase.TickSummary

	if !j.acquireTickLock(ctx, now) {
		return summary, nil
	}

	revived, err := j.reminders.ReconcileDormant(ctx, now, j.opts.BatchSize)
	if err != nil {
		return summary, err
	}

	if revived > 0 {
		j.logger.Info("reminder rows revived", "count", revived)
	}

	dispatches, summary, err := j.reminders.ProcessDue(ctx, now, j.opts.BatchSize, j.opts.CatchUpWindow)
	if err != nil {
		return summary, err
	}

	j.logger.Info("reminder tick",
		"due", summary.Due,
		"dispatched", summary.Dispatched,
		"skipped", summary.Skipped,
		"cancelled", summary.Cancelled,
		"dormant", summary.Dormant,
		"reclaimed", summary.Reclaimed,
		"failed", summary.Failed,
		"undeliverable", summary.Undeliverable,
	)

	j.deliverAll(ctx, dispatches)

	return summary, nil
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

			// A panic while sending or recording one reminder must not reach the
			// process. This goroutine is detached from safeTick's recover, so it
			// needs its own: the job shares a process with the HTTP server.
			defer func() {
				if recovered := recover(); recovered != nil {
					j.logger.Error("reminder delivery panicked",
						"log_id", dispatch.LogID,
						"panic", recovered,
					)
				}
			}()

			j.deliver(ctx, dispatch)
		}(dispatch)
	}

	waitGroup.Wait()
}

// deliver sends one reminder and records the outcome. A failed send is not
// retried: a daily nudge reappearing at a random later hour would break the
// spirit of the quiet hours rule, and the provider already retries transient
// transport failures itself.
func (j *Job) deliver(ctx context.Context, dispatch usecase.Dispatch) {
	// A missing sender is not an error worth shouting about on every tick; the
	// slot stays pending and is reclaimed as failed.
	if j.sender == nil {
		j.logger.Warn("reminder sender is not configured", "kind", dispatch.Kind)
		return
	}

	locale := i18n.Default
	if j.languages != nil {
		if language, ok := j.languages.UserLanguage(ctx, dispatch.UserID); ok {
			locale = i18n.ResolveForPush(language)
		}
	}

	message := Render(locale, dispatch.Kind, dispatch.Facts)

	result, err := j.sender.Send(ctx, push.Message{
		Title: message.Title,
		Body:  message.Body,
		Data: map[string]string{
			"kind":          string(dispatch.Kind),
			"reminderLogId": dispatch.LogID,
		},
		Tokens:    dispatch.Tokens,
		ChannelID: push.ChannelReminders,
	})
	if err != nil {
		// The provider's error text can echo the token, so only the shape of the
		// failure is logged.
		j.logger.Error("reminder delivery failed",
			"kind", dispatch.Kind,
			"log_id", dispatch.LogID,
		)

		if markErr := j.reminders.MarkDispatchFailed(ctx, dispatch.LogID, nil); markErr != nil {
			j.logger.Error("record reminder failure", "log_id", dispatch.LogID, "error", markErr)
		}

		return
	}

	if result.SuccessCount == 0 {
		if markErr := j.reminders.MarkDispatchFailed(ctx, dispatch.LogID, result.StaleTokens); markErr != nil {
			j.logger.Error("record reminder failure", "log_id", dispatch.LogID, "error", markErr)
		}

		return
	}

	if err := j.reminders.MarkDispatched(
		ctx,
		dispatch.LogID,
		result.MessageID,
		result.SuccessCount,
		j.clock(),
	); err != nil {
		j.logger.Error("record reminder delivery", "log_id", dispatch.LogID, "error", err)
		return
	}

	// Only reminders that actually reached the reader get a list row. One
	// skipped for quiet hours, the package ceiling, or an already-read day never
	// arrived and must not appear in the notification centre.
	j.project(ctx, Projection{
		UserID:        dispatch.UserID,
		ReminderLogID: dispatch.LogID,
		Kind:          string(dispatch.Kind),
		Title:         message.Title,
		Body:          message.Body,
		LocalDate:     dispatch.Facts.LocalDate,
	})

	if len(result.StaleTokens) > 0 {
		// The delivery still counts; only the dead tokens need retiring. This
		// must not go through the failure path, which would overwrite a
		// successful send.
		if err := j.reminders.InvalidateTokens(ctx, result.StaleTokens); err != nil {
			j.logger.Error("invalidate stale tokens", "log_id", dispatch.LogID, "error", err)
		}
	}
}

// acquireTickLock claims the current interval bucket so two ticks cannot
// overlap, and so a second replica cannot send the same reminder. Incr is the
// atomic primitive: the first caller receives 1 and owns the bucket, and the
// key expires on its own so a lost expiry cannot wedge the job.
func (j *Job) acquireTickLock(ctx context.Context, now time.Time) bool {
	if j.cache == nil {
		return true
	}

	// Guard the bucket arithmetic: a sub-second interval would divide by zero.
	seconds := max(int64(j.opts.Interval.Seconds()), 1)

	bucket := now.Unix() / seconds
	key := "reminder:tick:" + strconv.FormatInt(bucket, 10)

	count, err := j.cache.Incr(ctx, key, j.opts.Interval)
	if err != nil {
		// Failing open is the right call here: a Redis problem should not stop
		// reminders, and the database slot claim still prevents duplicates.
		j.logger.Warn("reminder tick lock unavailable", "error", err)
		return true
	}

	return count == 1
}
