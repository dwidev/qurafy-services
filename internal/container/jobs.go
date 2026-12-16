package container

import (
	"log/slog"

	"qurafy-services/internal/adapter"
	appconfig "qurafy-services/internal/config"
	groupjob "qurafy-services/internal/group/job"
	haidjob "qurafy-services/internal/haid/job"
	notificationjob "qurafy-services/internal/notification/job"
	reminderjob "qurafy-services/internal/reminder/job"
	"qurafy-services/pkg/push"
	redispkg "qurafy-services/pkg/redis"
)

type jobs struct {
	reminderFn     func(sender push.Sender) *reminderjob.Job
	notificationFn func(sender push.Sender) *notificationjob.Job
	groupFn        func() *groupjob.Job
	haidFn         func() *haidjob.Job
}

func buildJobs(
	svc *services,
	cfg appconfig.Config,
	redis redispkg.Store,
	logger *slog.Logger,
) *jobs {
	return &jobs{
		reminderFn: func(sender push.Sender) *reminderjob.Job {
			return reminderjob.New(svc.reminder, sender, redis, logger, reminderjob.Options{
				Interval:      cfg.ReminderTickInterval,
				CatchUpWindow: cfg.ReminderCatchUp,
				Concurrency:   cfg.ReminderConcurrency,
			}).
				WithProjector(adapter.NewNotificationReminderProjection(svc.notification)).
				WithLanguageReader(svc.settings)
		},
		notificationFn: func(sender push.Sender) *notificationjob.Job {
			return notificationjob.New(svc.notification, sender, redis, logger, notificationjob.Options{
				FlushInterval:     cfg.NotificationFlushInterval,
				ReconcileInterval: cfg.NotificationReconcileInterval,
				Concurrency:       cfg.NotificationConcurrency,
			})
		},
		groupFn: func() *groupjob.Job {
			return groupjob.New(
				adapter.NewNotificationGroup(svc.notification),
				svc.groupRepo,
				svc.groupMemberRepo,
				svc.groupRelaySlotRepo,
				redis,
				logger,
				groupjob.Options{FlushInterval: cfg.GroupJobFlushInterval},
			)
		},
		haidFn: func() *haidjob.Job {
			return haidjob.New(svc.haid, logger, haidjob.Options{})
		},
	}
}
