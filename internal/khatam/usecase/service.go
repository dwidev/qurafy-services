package usecase

import (
	"context"
	"log/slog"

	"qurafy-services/internal/khatam/entity"
	"qurafy-services/internal/khatam/repository"
	"qurafy-services/pkg/database"
	"qurafy-services/pkg/entitlement"
	redispkg "qurafy-services/pkg/redis"
)

// TierProvider is the entitlement resolver this domain consumes. It is an
// alias for the shared contract in pkg/entitlement so callers and tests keep
// the local name while the plumbing lives in one place.
type TierProvider = entitlement.Provider

// AnalyticsCacheInvalidator drops the analytics read model for a user, so a
// pause or resume is not hidden by a cached response.
type AnalyticsCacheInvalidator interface {
	InvalidateAnalytics(ctx context.Context, userID string) error
}

// MilestoneRecorder evaluates lifetime trophies inside the reading
// transaction. Failure is fatal there: an overlay that disagrees with the
// committed session is worse than a retry.
type MilestoneRecorder interface {
	// Prepare backfills the ladder before the event writes, so Evaluate* can
	// compare against the pre-event snapshot instead of the event itself.
	Prepare(ctx context.Context, tx database.Tx, userID string) error
	EvaluateSession(ctx context.Context, tx database.Tx, event entity.MilestoneSessionEvent) (entity.MilestoneOverlay, error)
	EvaluateCompletion(ctx context.Context, tx database.Tx, event entity.MilestoneCompletionEvent) (entity.MilestoneOverlay, error)
	// Progress is the read-only fallback for idempotent replays, where no new
	// trophy may be emitted.
	Progress(ctx context.Context, userID string) (entity.MilestoneOverlay, error)
}

// AchievementRecorder records a moment worth celebrating in the notification
// centre's list.
//
// It is called after the transaction has committed, never inside it, and its
// failure is never fatal. A push can never be sent from inside the khatam
// transaction, and a notification that could not be written must not undo a
// completion: the achievement is a side effect, not part of the work.
type AchievementRecorder interface {
	// RecordKhatamCompleted records the finished-plan celebration. start is the
	// plan's starting position: the notification domain derives from it whether
	// the reader covered the whole Quran or began partway, without the plan
	// carrying a second, drift-prone field for it.
	RecordKhatamCompleted(ctx context.Context, userID string, planID string, start entity.ReadingPosition) error
	// RecordFirstPlan records the first-plan celebration and returns its
	// server-authored text, or nil when this was not the reader's first plan.
	RecordFirstPlan(ctx context.Context, userID string) (*entity.Notification, error)
}

type Service struct {
	plans          repository.PlanRepository
	schedules      repository.ScheduleRepository
	sessions       repository.SessionRepository
	tx             database.TxBeginner
	newTx          func(database.Tx) repository.KhatamTx
	cache          redispkg.Store
	tiers          entitlement.Resolver
	analyticsCache AnalyticsCacheInvalidator
	achievements   AchievementRecorder
	milestones     MilestoneRecorder
	haid           HaidStateReader
	logger         *slog.Logger
}

func New(
	plans repository.PlanRepository,
	schedules repository.ScheduleRepository,
	sessions repository.SessionRepository,
	tx database.TxBeginner,
	cache redispkg.Store,
) *Service {
	return &Service{
		plans:     plans,
		schedules: schedules,
		sessions:  sessions,
		tx:        tx,
		newTx: func(txn database.Tx) repository.KhatamTx {
			if txn == nil {
				return nil
			}
			return repository.NewKhatamTx(txn.PgxTx())
		},
		cache:  cache,
		tiers:  entitlement.NewResolver(nil),
		logger: slog.Default(),
	}
}

// WithTierProvider swaps the entitlement resolver. Wiring happens in cmd/api;
// tests use it to exercise the Pro limits without a subscription table.
func (s *Service) WithTierProvider(provider TierProvider) *Service {
	s.tiers = entitlement.NewResolver(provider)

	return s
}

// WithAnalyticsCache wires the analytics cache invalidation used after pause and resume.
func (s *Service) WithAnalyticsCache(invalidator AnalyticsCacheInvalidator) *Service {
	s.analyticsCache = invalidator

	return s
}

// WithAchievementRecorder wires the notification centre's achievement list. It
// is optional: with no recorder wired, completions behave exactly as before.
func (s *Service) WithAchievementRecorder(recorder AchievementRecorder) *Service {
	s.achievements = recorder

	return s
}

// WithMilestoneRecorder wires the lifetime trophy ladder. It is optional so
// existing usecase tests and deployments without milestones keep working.
func (s *Service) WithMilestoneRecorder(recorder MilestoneRecorder) *Service {
	s.milestones = recorder

	return s
}

// WithHaidState wires the haid tracker's open-period state into plan payloads.
func (s *Service) WithHaidState(reader HaidStateReader) *Service {
	s.haid = reader

	return s
}

// WithLogger swaps the logger used for side effects whose failure is
// deliberately not fatal. The default is the process logger, so a swallowed
// achievement or analytics write is not silent.
func (s *Service) WithLogger(logger *slog.Logger) *Service {
	if logger != nil {
		s.logger = logger
	}

	return s
}

// recordKhatamCompleted emits the celebration, swallowing failure.
//
// Swallowing is deliberate and matches the error discipline already used for
// RecordTargetMet and CompletePlanWithStats: the completion is the work, and a
// missing list row must not turn a finished khatam into a failed request.
func (s *Service) recordKhatamCompleted(ctx context.Context, userID string, planID string, start entity.ReadingPosition) {
	if s.achievements == nil || userID == "" || planID == "" {
		return
	}

	if err := s.achievements.RecordKhatamCompleted(ctx, userID, planID, start); err != nil {
		s.logger.ErrorContext(ctx, "record khatam completion failed",
			"user_id", userID,
			"plan_id", planID,
			"error", err,
		)
	}
}

// milestoneProgress is the read-only path used by idempotent replays. It never
// runs inside a transaction, and a failure must not turn a successful replay
// into an error; the next GET /milestones will still be correct.
func (s *Service) milestoneProgress(ctx context.Context, userID string) *entity.MilestoneOverlay {
	if s.milestones == nil || userID == "" {
		return nil
	}

	overlay, err := s.milestones.Progress(ctx, userID)
	if err != nil {
		s.logger.ErrorContext(ctx, "read milestone progress failed",
			"user_id", userID,
			"error", err,
		)
		return nil
	}

	return &overlay
}

// recordFirstPlan emits the welcome celebration for a reader's first plan,
// swallowing failure for the same reason. It returns the server-authored text so
// the caller can hand it to the app, or nil when there is nothing to show.
func (s *Service) recordFirstPlan(ctx context.Context, userID string) *entity.Notification {
	if s.achievements == nil || userID == "" {
		return nil
	}

	celebration, err := s.achievements.RecordFirstPlan(ctx, userID)
	if err != nil {
		s.logger.ErrorContext(ctx, "record first plan celebration failed",
			"user_id", userID,
			"error", err,
		)
		return nil
	}

	return celebration
}
