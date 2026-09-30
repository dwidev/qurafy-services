package usecase

import (
	"context"
	"strings"
	"time"

	"qurafy-services/internal/notification/entity"
	"qurafy-services/internal/notification/repository"
	"qurafy-services/pkg/timeutil"
)

// DeviceRegistry resolves the tokens a push fans out to, and retires the ones
// the provider reports as gone. It is implemented by an adapter in cmd/api over
// the reminder domain's device store, so the notification domain never reads
// another domain's tables.
type DeviceRegistry interface {
	// ActiveTokensForUsers returns the tokens to fan out to, grouped by reader, in
	// one read for a whole batch.
	ActiveTokensForUsers(ctx context.Context, userIDs []string) (map[string][]string, error)
	InvalidateTokens(ctx context.Context, tokens []string) error
}

// ScheduleReader resolves the timezone and quiet window a reader's pushes are
// placed against. It reads the reminder domain's settings through an adapter in
// cmd/api rather than duplicating them here: a quiet window copied into a second
// table is a quiet window guaranteed to drift.
type ScheduleReader interface {
	Schedule(ctx context.Context, userID string) (entity.Schedule, error)

	// Schedules resolves a whole batch at once, keyed by reader, so the flusher
	// does not read one row per item. Readers with no reminder settings row get
	// the same defaults the single reader falls back to.
	Schedules(ctx context.Context, userIDs []string) (map[string]entity.Schedule, error)
}

// ProgressReader answers the milestone questions achievement detection asks.
// Like the plan reader in the reminder domain, it is implemented by an adapter
// in cmd/api over the analytics repository.
type ProgressReader interface {
	// ListMilestoneCandidates returns the readers whose streak or page total
	// may have crossed a threshold on the given local date. A reader with no row
	// yet is simply absent.
	ListMilestoneCandidates(ctx context.Context, localDate time.Time) ([]entity.Progress, error)
}

// Service is the notification centre: the read model the app renders, the
// switches that govern system notifications, and the decisions the background
// job makes.
type Service struct {
	items       repository.ItemRepository
	verses      repository.DailyVerseRepository
	preferences repository.PreferencesRepository
	pool        repository.VersePoolRepository
	devices     DeviceRegistry
	progress    ProgressReader
	schedule    ScheduleReader
	now         func() time.Time
}

// New builds the notification service. The readers are optional so the settings
// and list halves can be exercised without them, matching the nil-dependency
// discipline used elsewhere in the codebase.
func New(
	items repository.ItemRepository,
	verses repository.DailyVerseRepository,
	preferences repository.PreferencesRepository,
	pool repository.VersePoolRepository,
	devices DeviceRegistry,
	progress ProgressReader,
	schedule ScheduleReader,
) *Service {
	return &Service{
		items:       items,
		verses:      verses,
		preferences: preferences,
		pool:        pool,
		devices:     devices,
		progress:    progress,
		schedule:    schedule,
		now:         time.Now,
	}
}

// WithClock swaps the clock. Tests use it to pin "now" without touching the
// wall clock.
func (s *Service) WithClock(now func() time.Time) *Service {
	if now != nil {
		s.now = now
	}

	return s
}

// locationFor resolves a stored timezone. A value that no longer resolves falls
// back to the default rather than failing a read: a wrong timezone is worse than
// an old one, but refusing the request would be worse still.
func locationFor(timezone string) *time.Location {
	trimmed := strings.TrimSpace(timezone)
	if trimmed == "" {
		return timeutil.DefaultLocation()
	}

	loc, err := time.LoadLocation(trimmed)
	if err != nil {
		return timeutil.DefaultLocation()
	}

	return loc
}

// localDateOf returns the calendar date of an instant in the reader's location,
// normalised to midnight UTC so it stores and compares as a plain date.
func localDateOf(value time.Time, loc *time.Location) time.Time {
	local := value.In(loc)
	return time.Date(local.Year(), local.Month(), local.Day(), 0, 0, 0, 0, time.UTC)
}

// preferencesOrDefaults reads the reader's switches, falling back to the
// documented defaults when no row exists yet.
func (s *Service) preferencesOrDefaults(ctx context.Context, userID string) (entity.Preferences, error) {
	stored, found, err := s.preferences.Find(ctx, userID)
	if err != nil {
		return entity.Preferences{}, err
	}

	if found {
		return stored, nil
	}

	return defaultPreferences(userID), nil
}

// defaultPreferences is what a reader gets before touching anything.
func defaultPreferences(userID string) entity.Preferences {
	return entity.Preferences{
		UserID:            userID,
		HikmahEnabled:     entity.DefaultHikmahEnabled,
		PencapaianEnabled: entity.DefaultPencapaianEnabled,
	}
}
