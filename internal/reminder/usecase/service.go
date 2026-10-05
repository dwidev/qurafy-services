package usecase

import (
	"context"
	"time"

	"qurafy-services/internal/reminder/entity"
	"qurafy-services/internal/reminder/repository"
	"qurafy-services/pkg/entitlement"
	redispkg "qurafy-services/pkg/redis"
)

// TierProvider is the entitlement resolver this domain consumes. It is an
// alias for the shared contract in pkg/entitlement. The daily reminder must
// never consult it (MR-7) — only the contextual kinds may.
type TierProvider = entitlement.Provider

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

	// IsBehind reports whether the reader is currently behind: the most recent
	// schedule day before the given date has not been completed. Only the latest
	// past day matters, so a reader who missed days and then resumed is no longer
	// behind — the contextual reminder means "you are behind now", not "you were
	// once behind". A plan with no past schedule day is not behind.
	IsBehind(ctx context.Context, userID string, beforeDate time.Time) (bool, error)
}

// DayReading is the closed set of reading facts a reminder may use. It carries
// nothing personal: no note contents, no reflections, no pause reason.
//
// The day's reading is a range, not a single point: it begins at one position
// and ends at another, and the two often sit in different surahs. Both ends are
// carried so a message can say "dari Al-Baqarah ayat 25 sampai Ali 'Imran ayat
// 2" rather than only naming where the reading starts.
type DayReading struct {
	HasRead bool
	Pages   int

	// StartSurah and StartVerse are where today's reading begins.
	StartSurah string
	StartVerse int

	// EndSurah and EndVerse are where it ends. EndSurah equals StartSurah for
	// the common case of a reading that stays inside one surah.
	EndSurah string
	EndVerse int
}

type Service struct {
	reminders       repository.ReminderRepository
	devices         repository.DeviceRepository
	logs            repository.LogRepository
	cache           redispkg.Store
	plans           PlanStateReader
	reading         ReadingStateReader
	tiers           entitlement.Resolver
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
		tiers:           entitlement.NewResolver(nil),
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
	s.tiers = entitlement.NewResolver(provider)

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
