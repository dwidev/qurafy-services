package usecase

import (
	"context"
	"strings"
	"time"

	"qurafy-services/internal/notification/entity"
	"qurafy-services/internal/notification/repository"
	"qurafy-services/pkg/entitlement"
	"qurafy-services/pkg/i18n"
	"qurafy-services/pkg/push"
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

// ActivePlanReader resolves the active plan and its progress for milestone detection.
type ActivePlanReader interface {
	ActivePlanLastPageByUserID(ctx context.Context, userID string) (entity.ActivePlanProgress, bool, error)
	ActivePlanLastPagesByUserIDs(ctx context.Context, userIDs []string) (map[string]entity.ActivePlanProgress, error)
}

// RecapReader hands over the weekly recap a message is built from. It is
// implemented by an adapter in cmd/api over the recap domain, so the
// notification domain never reads recap tables. The summary is numbers-only
// (BR-NOTIF-4): the adapter narrows the full recap to the slice copy may use.
type RecapReader interface {
	// WeeklyRecapSummary returns the recap for the week beginning at weekStart
	// (a Monday, in the reader's local date). The bool is false when there is no
	// recap to show, which is what stops an empty week from being announced.
	WeeklyRecapSummary(ctx context.Context, userID string, weekStart time.Time) (entity.WeeklyRecapSummary, bool, error)
}

// TierProvider is the entitlement resolver this domain consumes. It is an alias
// for the shared contract in pkg/entitlement. The recap fan-out is the only
// caller: only Pro readers receive a weekly recap.
type TierProvider = entitlement.Provider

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
	activePlan  ActivePlanReader
	schedule    ScheduleReader
	recap       RecapReader
	tiers       entitlement.Resolver
	now         func() time.Time
	// sender is the FCM transport, used only by the immediate-delivery paths
	// (see deliverImmediate). It is optional: without it those paths settle the
	// row as failed instead of delivering it. The job owns its own sender and
	// still flushes the ordinary queue, so wiring this never takes delivery away
	// from it.
	sender push.Sender
	// languages is the reader's stored language for push copy. Without it the
	// default language is used, which is the behaviour of a background job that
	// has no request.
	languages languageReader
}

// languageReader is the stored-language port: single lookup for one recipient and
// a batch lookup for a group fan-out, so a broadcast does not issue one query per
// member.
type languageReader interface {
	i18n.UserLanguageReader
	UserLanguages(ctx context.Context, userIDs []string) (map[string]string, error)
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
		tiers:       entitlement.NewResolver(nil),
		now:         time.Now,
	}
}

// WithActivePlanReader wires the active plan milestone source.
func (s *Service) WithActivePlanReader(reader ActivePlanReader) *Service {
	if reader != nil {
		s.activePlan = reader
	}

	return s
}

// WithRecapReader wires the weekly recap source. Without it the recap fan-out
// records nothing, which is the correct state for a deployment that has not
// enabled the feature.
func (s *Service) WithRecapReader(reader RecapReader) *Service {
	if reader != nil {
		s.recap = reader
	}

	return s
}

// WithTierProvider swaps the entitlement resolver that gates the Pro-only recap.
// Without it every reader is treated as free, so no recap is ever sent.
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

// WithSender wires the FCM transport used by the immediate-delivery paths
// (currently only the host's "undangan diterima" notice, see RecordInviteAccepted).
// It is optional: with no sender those paths settle the row as failed rather than
// leaving it for the job, so a misconfiguration disables that one notice's push
// without silently rerouting it through the queue.
func (s *Service) WithSender(sender push.Sender) *Service {
	if sender != nil {
		s.sender = sender
	}

	return s
}

// tiersFor resolves a whole batch of readers' tiers in one pass, keyed by
// reader, so a loop over due readers does not issue one tier read per reader.
func (s *Service) tiersFor(ctx context.Context, userIDs []string) (map[string]entitlement.Tier, error) {
	return s.tiers.Tiers(ctx, userIDs)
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

// preferencesOrDefaultsBatch resolves a whole batch of readers' switches in one
// read, keyed by reader, falling back to the documented defaults for readers who
// have no row yet. It is the fan-out counterpart of preferencesOrDefaults: the
// single reader is only used on the request path, the batch is only used where a
// loop would otherwise issue one read per reader.
func (s *Service) preferencesOrDefaultsBatch(ctx context.Context, userIDs []string) (map[string]entity.Preferences, error) {
	preferences := make(map[string]entity.Preferences, len(userIDs))

	for _, userID := range userIDs {
		preferences[userID] = defaultPreferences(userID)
	}

	stored, err := s.preferences.FindMany(ctx, userIDs)
	if err != nil {
		return nil, err
	}

	for userID, pref := range stored {
		preferences[userID] = pref
	}

	return preferences, nil
}

// defaultPreferences is what a reader gets before touching anything.
func defaultPreferences(userID string) entity.Preferences {
	return entity.Preferences{
		UserID:            userID,
		HikmahEnabled:     entity.DefaultHikmahEnabled,
		PencapaianEnabled: entity.DefaultPencapaianEnabled,
		GroupEnabled:      entity.DefaultGroupEnabled,
	}
}

// WithLanguageReader wires the stored language used to render push copy for a
// recipient. A nil reader keeps the default language.
func (s *Service) WithLanguageReader(reader languageReader) *Service {
	s.languages = reader
	return s
}

// localeFor is the push locale of one recipient: user_settings.language, then
// the default. An invalid stored value cannot fail a notification.
func (s *Service) localeFor(ctx context.Context, userID string) i18n.Locale {
	if s.languages == nil {
		return i18n.Default
	}

	language, ok := s.languages.UserLanguage(ctx, userID)
	if !ok {
		return i18n.Default
	}

	return i18n.ResolveForPush(language)
}

// localesFor resolves the push language of many recipients in one query. A
// reader without a settings row is absent from the map and falls back to the
// default at render time.
func (s *Service) localesFor(ctx context.Context, userIDs []string) map[string]i18n.Locale {
	if s.languages == nil || len(userIDs) == 0 {
		return nil
	}

	languages, err := s.languages.UserLanguages(ctx, userIDs)
	if err != nil || len(languages) == 0 {
		return nil
	}

	locales := make(map[string]i18n.Locale, len(languages))
	for userID, language := range languages {
		locales[userID] = i18n.ResolveForPush(language)
	}

	return locales
}

func localeForUser(locales map[string]i18n.Locale, userID string) i18n.Locale {
	if locale, ok := locales[userID]; ok {
		return locale
	}

	return i18n.Default
}
