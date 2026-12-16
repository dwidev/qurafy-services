package job

import (
	"context"
	"log/slog"
	"time"

	"qurafy-services/internal/haid/entity"
	"qurafy-services/internal/haid/usecase"
)

const (
	defaultInterval = 5 * time.Minute
	minInterval     = time.Second
)

type Options struct {
	Interval time.Duration
}

func (o Options) withDefaults() Options {
	if o.Interval < minInterval {
		o.Interval = defaultInterval
	}
	return o
}

// Job ticks the haid H-day reminder pass on the same process as the API,
// mirroring the reminder and notification jobs.
type Job struct {
	service *usecase.Service
	logger  *slog.Logger
	clock   func() time.Time
	opts    Options
}

func New(service *usecase.Service, logger *slog.Logger, opts Options) *Job {
	if logger == nil {
		logger = slog.Default()
	}
	return &Job{
		service: service,
		logger:  logger.With("component", "haid_job"),
		clock:   time.Now,
		opts:    opts.withDefaults(),
	}
}

func (j *Job) WithClock(now func() time.Time) *Job {
	if now != nil {
		j.clock = now
	}
	return j
}

func (j *Job) Run(ctx context.Context) {
	ticker := time.NewTicker(j.opts.Interval)
	defer ticker.Stop()

	j.logger.Info("haid reminder job started", "interval", j.opts.Interval.String())
	j.safeTick(ctx)

	for {
		select {
		case <-ctx.Done():
			j.logger.Info("haid reminder job stopped")
			return
		case <-ticker.C:
			j.safeTick(ctx)
		}
	}
}

func (j *Job) safeTick(ctx context.Context) {
	defer func() {
		if recovered := recover(); recovered != nil {
			j.logger.Error("haid reminder job tick panicked", "panic", recovered)
		}
	}()

	tickCtx, cancel := context.WithTimeout(ctx, j.opts.Interval)
	defer cancel()

	if _, err := j.RunOnce(tickCtx, j.clock()); err != nil {
		j.logger.Error("haid reminder job tick failed", "error", err)
	}
}

func (j *Job) RunOnce(ctx context.Context, now time.Time) (entity.ReminderSummary, error) {
	summary, err := j.service.RunReminderPass(ctx, now)
	if err != nil {
		return summary, err
	}
	if summary.Due > 0 || summary.Sent > 0 || summary.Failed > 0 {
		j.logger.Info("haid reminder tick", "due", summary.Due, "sent", summary.Sent, "failed", summary.Failed)
	}
	return summary, nil
}
