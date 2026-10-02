package usecase

import (
	"context"
	"time"

	"qurafy-services/internal/reminder/entity"
	"qurafy-services/internal/reminder/repository"
	"qurafy-services/pkg/entitlement"
	redispkg "qurafy-services/pkg/redis"
)

// TierProvider resolves the package a user is entitled to. The free
// implementation is the default; the Pro one arrives with the subscription
// phase and plugs into the same seam. The daily reminder must never consult it
// (MR-7) — only the contextual kinds may.
type TierProvider interface {
	Tier(ctx context.Context, userID string) (entitlement.Tier, error)
}

// PlanStateReader answers the plan questions a reminder needs without letting
// the reminder domain touch khatam tables. Implemented by an adapter in
// cmd/api.
type PlanStateReader interface {
	// ActivePlanState returns the running plan. The bool is false when the user
	// has no active plan, which is what stops reminders (BR-REM-8).
	ActivePlanState(ctx context.Context, userID string) (PlanState, bool, error)

	// HasAnyPlan reports whether the user has ever created a plan, including
	// ones since completed. It backs the BR-REM-1 offer.
	HasAnyPlan(ctx context.Context, userID string) (bool, error)
}

// PlanState is the slice of plan state a reminder decision depends on.
type PlanState struct {
	PlanID      string
	IsPaused    bool
	PausedUntil *time.Time

	// LastPauseEndedOn is the end date of the plan's most recent pause, set only
	// when the plan is no longer paused. It is what lets the comeback message
	// fire after an explicit resume, not just after a pause runs out on its own.
	LastPauseEndedOn *time.Time
}

// ReadingStateReader answers "has the reader read?" for BR-REM-10, and supplies
// the non-sensitive facts a message may mention.
type ReadingStateReader interface {
	// DayReading describes the plan's schedule for one local date. The bool is
	// false when the plan has no schedule on that date, which is not the same
	// as having read nothing: there was nothing to read.
	DayReading(ctx context.Context, userID string, localDate time.Time) (DayReading, bool, error)

	// CountUnreadPastDays counts schedule days before the given date that hold
	// no completion. It is derived from the schedule rather than read from the
	// stored status, because missed days are only marked when the app reads
	// them, so a reader who never opens the app would otherwise never look
	// behind.
	CountUnreadPastDays(ctx context.Context, userID string, beforeDate time.Time) (int, error)
}

// DayReading is the closed set of reading facts a reminder may use. It carries
// nothing personal: no note contents, no reflections, no pause reason.
type DayReading struct {
	HasRead   bool
	Pages     int
	SurahName string
}

type Service struct {
	reminders       repository.ReminderRepository
	devices         repository.DeviceRepository
	logs            repository.LogRepository
	cache           redispkg.Store
	plans           PlanStateReader
	reading         ReadingStateReader
	tiers           TierProvider
	now             func() time.Time
	defaultSendHour int
}

// New builds the reminder service. The plan and reading readers are optional so
// the settings half can be exercised without them, matching the nil-store
// discipline used elsewhere in the codebase.
func New(
	reminders repository.ReminderRepository,
	devices repository.DeviceRepository,
	logs repository.LogRepository,
	cache redispkg.Store,
	plans PlanStateReader,
	reading ReadingStateReader,
) *Service {
	return &Service{
		reminders:       reminders,
		devices:         devices,
		logs:            logs,
		cache:           cache,
		plans:           plans,
		reading:         reading,
		tiers:           freeTierProvider{},
		now:             time.Now,
		defaultSendHour: entity.DefaultSendHour,
	}
}

// WithDefaultSendHour overrides the server's default send hour. Wiring happens
// in cmd/api from REMINDER_DEFAULT_SEND_HOUR; zero keeps the built-in default.
func (s *Service) WithDefaultSendHour(hour int) *Service {
	if hour >= 0 && hour <= entity.MaxSendHour {
		s.defaultSendHour = hour
	}

	return s
}

// WithTierProvider swaps the entitlement resolver. Wiring happens in cmd/api;
// tests use it to exercise the Pro kinds without a subscription table.
func (s *Service) WithTierProvider(provider TierProvider) *Service {
	if provider != nil {
		s.tiers = provider
	}

	return s
}

// WithClock swaps the clock. Tests use it to pin "now" without touching the
// wall clock.
func (s *Service) WithClock(now func() time.Time) *Service {
	if now != nil {
		s.now = now
	}

	return s
}

type freeTierProvider struct{}

func (freeTierProvider) Tier(context.Context, string) (entitlement.Tier, error) {
	return entitlement.TierFree, nil
}
