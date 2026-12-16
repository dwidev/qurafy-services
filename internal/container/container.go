package container

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	appconfig "qurafy-services/internal/config"
	groupjob "qurafy-services/internal/group/job"
	haidjob "qurafy-services/internal/haid/job"
	notificationjob "qurafy-services/internal/notification/job"
	reminderjob "qurafy-services/internal/reminder/job"
	"qurafy-services/pkg/push"
	redispkg "qurafy-services/pkg/redis"

	"github.com/jackc/pgx/v5/pgxpool"
)

// Container holds the fully wired application graph. main opens it, asks it for
// a router and jobs, and closes it on shutdown.
type Container struct {
	DB    *pgxpool.Pool
	Redis *redispkg.Client

	// Server describes the HTTP listener and its timeouts, so main does not
	// need to reach into the whole configuration to start a server.
	Server ServerSettings

	// ReminderEnabled and NotificationEnabled say whether each job participates
	// in this process. They are read by main to decide what to launch.
	ReminderEnabled     bool
	NotificationEnabled bool
	GroupJobEnabled     bool

	cfg           appconfig.Config
	svc           *services
	handlers      *handlers
	jobs          *jobs
	sender        push.Sender
	logger        *slog.Logger
	authReadyFlag bool
}

// ServerSettings is the slice of configuration the HTTP server needs.
type ServerSettings struct {
	Port            string
	Version         string
	ShutdownTimeout time.Duration
}

// New builds a Container from configuration. It opens infrastructure, pings it,
// and wires every repository, use case, adapter, handler, and job.
//
// A constructor that panics (a type assertion in a domain, a nil map write) is
// turned into an error here rather than a stack trace out of main: the wiring
// runs once at startup, so a panic is a configuration fault, not a runtime one.
func New(ctx context.Context, cfg appconfig.Config, logger *slog.Logger) (app *Container, err error) {
	defer func() {
		if recovered := recover(); recovered != nil {
			app = nil
			err = fmt.Errorf("wire application: panic: %v", recovered)
		}
	}()

	infra, err := openInfra(ctx, cfg)
	if err != nil {
		return nil, fmt.Errorf("open infrastructure: %w", err)
	}

	// The FCM sender is built before the services so the notification service can
	// hold it for its immediate-delivery paths (the host's invite-accepted push).
	// The job still receives the same sender for the ordinary queue.
	sender := buildFCMSender(ctx, infra.firebaseApp, logger)

	svc, svcErr := buildServices(ctx, cfg, infra, logger, sender)
	if svcErr != nil {
		infra.close()
		return nil, fmt.Errorf("build services: %w", svcErr)
	}

	return &Container{
		DB:    infra.dbPool,
		Redis: infra.redis,
		Server: ServerSettings{
			Port:            cfg.Port,
			Version:         cfg.AppVersion,
			ShutdownTimeout: cfg.ShutdownTimeout,
		},
		ReminderEnabled:     cfg.ReminderEnabled,
		NotificationEnabled: cfg.NotificationEnabled,
		GroupJobEnabled:     cfg.GroupJobEnabled,
		cfg:                 cfg,
		svc:                 svc,
		handlers:            buildHandlers(svc, buildIAPVerifier(cfg), logger),
		jobs:                buildJobs(svc, cfg, infra.redis, logger),
		sender:              sender,
		logger:              logger,
		authReadyFlag:       true,
	}, nil
}

// Close releases infrastructure resources. Errors are logged rather than
// returned: Close runs on the shutdown path, where there is no caller left to
// act on a failure, but a silent one would hide a leaked connection.
func (c *Container) Close() {
	if c.Redis != nil {
		if err := c.Redis.Close(); err != nil {
			c.logger.Error("close redis", "error", err)
		}
	}

	if c.DB != nil {
		c.DB.Close()
	}
}

// ReminderJob returns the assembled reminder job using the shared FCM sender.
func (c *Container) ReminderJob() *reminderjob.Job {
	return c.jobs.reminderFn(c.sender)
}

// NotificationJob returns the assembled notification job using the shared FCM sender.
func (c *Container) NotificationJob() *notificationjob.Job {
	return c.jobs.notificationFn(c.sender)
}

// GroupJob returns the assembled group notification job. It has no FCM sender of
// its own: it only records facts, and the notification job flushes the push.
func (c *Container) GroupJob() *groupjob.Job {
	return c.jobs.groupFn()
}

// HaidJob returns the assembled haid H-day reminder job.
func (c *Container) HaidJob() *haidjob.Job {
	return c.jobs.haidFn()
}

// authReady reports whether Firebase Auth was built. New only returns a
// container once the verifier exists, so this is a readiness signal, not a
// health probe against Firebase itself.
func (c *Container) authReady() error {
	if !c.authReadyFlag {
		return fmt.Errorf("firebase auth client is not available")
	}

	return nil
}
