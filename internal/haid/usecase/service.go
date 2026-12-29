package usecase

import (
	"context"
	"log/slog"
	"strings"
	"time"
	"unicode/utf8"

	"qurafy-services/internal/haid/entity"
	"qurafy-services/internal/haid/repository"
	"qurafy-services/pkg/apperror"
	"qurafy-services/pkg/i18n"
	"qurafy-services/pkg/push"
	"qurafy-services/pkg/timeutil"
)

const (
	defaultPeriodDays = 7
	minPeriodLength   = 3
	maxPeriodLength   = 10
	minCycleDays      = 21
	maxCycleDays      = 40
	maxNoteRunes      = 500
	reminderSendHour  = 8
	reminderDeepLink  = "qurafy://haid/pause"
	reminderPushType  = "haid_pause"
)

// PlanFinisher applies the reader's keep/shift choice to their active khatam
// plan when a haid period finishes.
type PlanFinisher interface {
	FinishHaidPause(ctx context.Context, userID, periodID string, startedOn, endedOn time.Time, choice string, resumeOn string) error
}

// PeriodLengthReader reads the reader's stored haid length (3-10).
type PeriodLengthReader interface {
	PeriodLengthDays(ctx context.Context, userID string) (int, bool, error)
}

// DeviceTokenReader resolves active push tokens and retires stale ones.
type DeviceTokenReader interface {
	ActiveTokensForUsers(ctx context.Context, userIDs []string) (map[string][]string, error)
	InvalidateTokens(ctx context.Context, tokens []string) error
}

type Service struct {
	repo          repository.Repository
	plans         PlanFinisher
	periodLengths PeriodLengthReader
	tokens        DeviceTokenReader
	languages     i18n.UserLanguageReader
	sender        push.Sender
	logger        *slog.Logger
}

func New(repo repository.Repository) *Service {
	return &Service{repo: repo, logger: slog.Default()}
}

func (s *Service) WithPlanFinisher(finisher PlanFinisher) *Service {
	s.plans = finisher
	return s
}

func (s *Service) WithPeriodLengthReader(reader PeriodLengthReader) *Service {
	s.periodLengths = reader
	return s
}

func (s *Service) WithDeviceTokens(reader DeviceTokenReader) *Service {
	s.tokens = reader
	return s
}

func (s *Service) WithLanguageReader(reader i18n.UserLanguageReader) *Service {
	s.languages = reader
	return s
}

func (s *Service) WithSender(sender push.Sender) *Service {
	s.sender = sender
	return s
}

func (s *Service) WithLogger(logger *slog.Logger) *Service {
	if logger != nil {
		s.logger = logger
	}
	return s
}

var (
	errRangeInvalid       = apperror.New("HAID_PERIOD_INVALID", "dates must be valid, not in the future, and endedOn must be on or after startedOn", 400)
	errNoteTooLong        = apperror.New("HAID_NOTE_TOO_LONG", "note must be at most 500 characters", 400)
	errPeriodActive       = apperror.New("HAID_PERIOD_ACTIVE", "another period is still open; finish it first", 409)
	errPeriodExists       = apperror.New("HAID_PERIOD_EXISTS", "a period with this start date already exists", 409)
	errNotFound           = apperror.New("HAID_PERIOD_NOT_FOUND", "period not found", 404)
	errPlanChoiceRequired = apperror.New("HAID_PLAN_CHOICE_REQUIRED", "planChoice is required when finishing a period: keep or shift", 400)
	errPlanChoiceInvalid  = apperror.New("HAID_PLAN_CHOICE_INVALID", "planChoice must be keep or shift", 400)
	errResumeOnInvalid    = apperror.New("HAID_RESUME_ON_INVALID", "resumeOn must be today or tomorrow", 400)
)

type CreateInput struct {
	UserID    string
	StartedOn time.Time
	EndedOn   *time.Time
	Note      *string
}

type UpdateInput struct {
	UserID     string
	ID         string
	StartedOn  *time.Time
	EndedOn    *time.Time
	EndedOnSet bool
	Note       *string
	NoteSet    bool
	PlanChoice *string
	ResumeOn   *string
}

func (s *Service) List(ctx context.Context, userID string) (entity.ListView, error) {
	periods, err := s.list(ctx, userID)
	if err != nil {
		return entity.ListView{}, err
	}

	length := s.effectivePeriodLength(ctx, userID)
	s.decoratePeriods(periods, length)
	summary := Summarize(periods, timeutil.Today(ctx))
	summary.PeriodLengthDays = length
	if summary.ActivePeriodID != nil {
		for i := range periods {
			if periods[i].ID == *summary.ActivePeriodID {
				expected := periods[i].ExpectedEndOn
				summary.ActiveExpectedEndOn = &expected
				break
			}
		}
	}

	return entity.ListView{Periods: periods, Summary: summary}, nil
}

func (s *Service) Summary(ctx context.Context, userID string) (entity.Summary, error) {
	periods, err := s.list(ctx, userID)
	if err != nil {
		return entity.Summary{}, err
	}
	length := s.effectivePeriodLength(ctx, userID)
	s.decoratePeriods(periods, length)
	summary := Summarize(periods, timeutil.Today(ctx))
	summary.PeriodLengthDays = length
	if summary.ActivePeriodID != nil {
		for i := range periods {
			if periods[i].ID == *summary.ActivePeriodID {
				expected := periods[i].ExpectedEndOn
				summary.ActiveExpectedEndOn = &expected
				break
			}
		}
	}
	return summary, nil
}

func (s *Service) list(ctx context.Context, userID string) ([]entity.Period, error) {
	if strings.TrimSpace(userID) == "" {
		return nil, apperror.ErrUnauthorized
	}
	return s.repo.ListPeriods(ctx, userID)
}

// ActivePause returns the reader's open period with its computed H date, used
// by the khatam plan payload while haid pause is active.
func (s *Service) ActivePause(ctx context.Context, userID string) (entity.ActivePause, bool, error) {
	if strings.TrimSpace(userID) == "" {
		return entity.ActivePause{}, false, apperror.ErrUnauthorized
	}
	period, found, err := s.repo.FindOpen(ctx, userID)
	if err != nil || !found {
		return entity.ActivePause{}, false, err
	}
	length := s.effectivePeriodLength(ctx, userID)
	started := timeutil.DateOnly(period.StartedOn)
	return entity.ActivePause{
		PeriodID:         period.ID,
		StartedOn:        started,
		ExpectedEndOn:    expectedEndOn(started, length),
		PeriodLengthDays: length,
	}, true, nil
}

// ClosedPeriods returns only finished periods for consumers outside the haid
// screens (e.g. the khatam consistency calendar's holiday markers).
func (s *Service) ClosedPeriods(ctx context.Context, userID string) ([]entity.Period, error) {
	if strings.TrimSpace(userID) == "" {
		return nil, apperror.ErrUnauthorized
	}
	periods, err := s.repo.ListPeriods(ctx, userID)
	if err != nil {
		return nil, err
	}
	closed := make([]entity.Period, 0, len(periods))
	for _, period := range periods {
		if period.EndedOn != nil {
			closed = append(closed, period)
		}
	}
	return closed, nil
}

func expectedEndOn(startedOn time.Time, length int) time.Time {
	return timeutil.DateOnly(startedOn).AddDate(0, 0, length-1)
}

func (s *Service) decoratePeriods(periods []entity.Period, length int) {
	for i := range periods {
		periods[i].ExpectedEndOn = expectedEndOn(periods[i].StartedOn, length)
	}
}

func (s *Service) decoratePeriod(period entity.Period, length int) entity.Period {
	period.ExpectedEndOn = expectedEndOn(period.StartedOn, length)
	return period
}

func (s *Service) effectivePeriodLength(ctx context.Context, userID string) int {
	if s.periodLengths == nil {
		return defaultPeriodDays
	}
	value, found, err := s.periodLengths.PeriodLengthDays(ctx, userID)
	if err != nil {
		s.logger.WarnContext(ctx, "could not read period length", "user_id", userID, "error", err)
		return defaultPeriodDays
	}
	if !found || value < minPeriodLength || value > maxPeriodLength {
		return defaultPeriodDays
	}
	return value
}

func (s *Service) Create(ctx context.Context, input CreateInput) (entity.Period, error) {
	if strings.TrimSpace(input.UserID) == "" {
		return entity.Period{}, apperror.ErrUnauthorized
	}
	today := timeutil.Today(ctx)
	start := timeutil.DateOnly(input.StartedOn)
	if input.StartedOn.IsZero() || timeutil.AfterDate(start, today) {
		return entity.Period{}, errRangeInvalid
	}

	var ended *time.Time
	if input.EndedOn != nil {
		value := timeutil.DateOnly(*input.EndedOn)
		if timeutil.AfterDate(value, today) || timeutil.BeforeDate(value, start) {
			return entity.Period{}, errRangeInvalid
		}
		ended = &value
	}

	note, err := normalizeNote(input.Note)
	if err != nil {
		return entity.Period{}, err
	}

	// A retried "start" lands on the same date; return the stored row instead of
	// creating a second one.
	if existing, found, lookupErr := s.repo.FindByStartedOn(ctx, input.UserID, start); lookupErr != nil {
		return entity.Period{}, lookupErr
	} else if found {
		return s.decoratePeriod(existing, s.effectivePeriodLength(ctx, input.UserID)), nil
	}

	if ended == nil {
		if open, found, openErr := s.repo.FindOpen(ctx, input.UserID); openErr != nil {
			return entity.Period{}, openErr
		} else if found && !timeutil.EqualDate(open.StartedOn, start) {
			return entity.Period{}, errPeriodActive
		}
	}

	created, err := s.repo.Create(ctx, input.UserID, start, ended, note)
	if err != nil {
		return entity.Period{}, err
	}

	return s.decoratePeriod(created, s.effectivePeriodLength(ctx, input.UserID)), nil
}

func (s *Service) Update(ctx context.Context, input UpdateInput) (entity.Period, error) {
	if strings.TrimSpace(input.UserID) == "" {
		return entity.Period{}, apperror.ErrUnauthorized
	}
	current, found, err := s.repo.FindByIDForUser(ctx, input.ID, input.UserID)
	if err != nil {
		return entity.Period{}, err
	}
	if !found {
		return entity.Period{}, errNotFound
	}

	today := timeutil.Today(ctx)
	start := current.StartedOn
	if input.StartedOn != nil {
		start = timeutil.DateOnly(*input.StartedOn)
	}
	if timeutil.AfterDate(start, today) {
		return entity.Period{}, errRangeInvalid
	}

	ended := current.EndedOn
	if input.EndedOnSet {
		ended = nil
		if input.EndedOn != nil {
			value := timeutil.DateOnly(*input.EndedOn)
			ended = &value
		}
	}
	if ended != nil && (timeutil.AfterDate(*ended, today) || timeutil.BeforeDate(*ended, start)) {
		return entity.Period{}, errRangeInvalid
	}

	note := current.Note
	if input.NoteSet {
		note, err = normalizeNote(input.Note)
		if err != nil {
			return entity.Period{}, err
		}
	}

	if !timeutil.EqualDate(start, current.StartedOn) {
		if other, exists, lookupErr := s.repo.FindByStartedOn(ctx, input.UserID, start); lookupErr != nil {
			return entity.Period{}, lookupErr
		} else if exists && other.ID != current.ID {
			return entity.Period{}, errPeriodExists
		}
	}
	if ended == nil {
		if open, hasOpen, openErr := s.repo.FindOpen(ctx, input.UserID); openErr != nil {
			return entity.Period{}, openErr
		} else if hasOpen && open.ID != current.ID {
			return entity.Period{}, errPeriodActive
		}
	}

	length := s.effectivePeriodLength(ctx, input.UserID)

	// Finishing an open period requires the keep/shift choice and applies it to
	// the active plan exactly once.
	if input.EndedOnSet && current.EndedOn == nil && ended != nil {
		choice, choiceErr := normalizePlanChoice(input.PlanChoice)
		if choiceErr != nil {
			return entity.Period{}, choiceErr
		}
		resumeOn, resumeErr := normalizeResumeOn(input.ResumeOn)
		if resumeErr != nil {
			return entity.Period{}, resumeErr
		}
		if current.PlanChoiceApplied == nil {
			finished, claimed, finishErr := s.repo.Finish(ctx, input.ID, input.UserID, start, *ended, note, string(choice))
			if finishErr != nil {
				return entity.Period{}, finishErr
			}
			if claimed {
				s.finishPlan(ctx, input.UserID, finished, choice, resumeOn)
				return s.decoratePeriod(finished, length), nil
			}
			existing, exists, lookupErr := s.repo.FindByIDForUser(ctx, input.ID, input.UserID)
			if lookupErr != nil {
				return entity.Period{}, lookupErr
			}
			if !exists {
				return entity.Period{}, errNotFound
			}
			return s.decoratePeriod(existing, length), nil
		}
		// A reopened period that already applied its plan choice closes without
		// shifting the plan a second time.
		closed, closeErr := s.repo.Update(ctx, input.ID, input.UserID, start, ended, note)
		if closeErr != nil {
			return entity.Period{}, closeErr
		}
		return s.decoratePeriod(closed, length), nil
	}

	updated, err := s.repo.Update(ctx, input.ID, input.UserID, start, ended, note)
	if err != nil {
		return entity.Period{}, err
	}

	return s.decoratePeriod(updated, length), nil
}

func normalizePlanChoice(raw *string) (entity.PlanChoice, error) {
	if raw == nil || strings.TrimSpace(*raw) == "" {
		return "", errPlanChoiceRequired
	}
	switch entity.PlanChoice(strings.TrimSpace(*raw)) {
	case entity.PlanChoiceKeep:
		return entity.PlanChoiceKeep, nil
	case entity.PlanChoiceShift:
		return entity.PlanChoiceShift, nil
	default:
		return "", errPlanChoiceInvalid
	}
}

func normalizeResumeOn(raw *string) (entity.ResumeOn, error) {
	if raw == nil || strings.TrimSpace(*raw) == "" {
		return entity.ResumeOnTomorrow, nil
	}
	switch entity.ResumeOn(strings.TrimSpace(*raw)) {
	case entity.ResumeOnToday:
		return entity.ResumeOnToday, nil
	case entity.ResumeOnTomorrow:
		return entity.ResumeOnTomorrow, nil
	default:
		return "", errResumeOnInvalid
	}
}

func (s *Service) finishPlan(ctx context.Context, userID string, period entity.Period, choice entity.PlanChoice, resumeOn entity.ResumeOn) {
	if s.plans == nil || period.EndedOn == nil {
		return
	}
	if err := s.plans.FinishHaidPause(ctx, userID, period.ID, timeutil.DateOnly(period.StartedOn), timeutil.DateOnly(*period.EndedOn), string(choice), string(resumeOn)); err != nil {
		s.logger.WarnContext(ctx, "could not apply haid finish to khatam plan", "user_id", userID, "period_id", period.ID, "error", err)
	}
}

func (s *Service) Delete(ctx context.Context, id, userID string) error {
	if strings.TrimSpace(userID) == "" {
		return apperror.ErrUnauthorized
	}
	_, found, err := s.repo.FindByIDForUser(ctx, id, userID)
	if err != nil {
		return err
	}
	if !found {
		return errNotFound
	}
	_, err = s.repo.Delete(ctx, id, userID)
	return err
}

func normalizeNote(note *string) (*string, error) {
	if note == nil {
		return nil, nil
	}
	value := strings.TrimSpace(*note)
	if value == "" {
		return nil, nil
	}
	if utf8.RuneCountInString(value) > maxNoteRunes {
		return nil, errNoteTooLong
	}
	return &value, nil
}

// RunReminderPass sends the one-shot H-day 08:00 push for open periods whose
// local day is H and whose local hour is at or past 08:00. The atomically
// claimed h_reminder_sent_at column makes the send idempotent across ticks and
// replicas; a period finished before H is never listed, and a day already past
// H is skipped rather than sent late.
func (s *Service) RunReminderPass(ctx context.Context, now time.Time) (entity.ReminderSummary, error) {
	var summary entity.ReminderSummary
	if s.repo == nil {
		return summary, nil
	}
	candidates, err := s.repo.ListOpenForReminder(ctx)
	if err != nil {
		return summary, err
	}

	due := make([]entity.ReminderCandidate, 0, len(candidates))
	for _, candidate := range candidates {
		loc := timeutil.DefaultLocation()
		if loaded, loadErr := time.LoadLocation(strings.TrimSpace(candidate.Timezone)); loadErr == nil && loaded != nil {
			loc = loaded
		}
		localNow := now.In(loc)
		if localNow.Hour() < reminderSendHour {
			continue
		}
		year, month, day := localNow.Date()
		localToday := time.Date(year, month, day, 0, 0, 0, 0, time.UTC)
		length := candidate.PeriodLengthDays
		if length < minPeriodLength || length > maxPeriodLength {
			length = defaultPeriodDays
		}
		if !localToday.Equal(expectedEndOn(candidate.StartedOn, length)) {
			continue
		}
		due = append(due, candidate)
	}
	summary.Due = len(due)
	if len(due) == 0 {
		return summary, nil
	}
	if s.sender == nil {
		s.logger.WarnContext(ctx, "haid reminder sender is not configured")
		return summary, nil
	}

	tokensByUser := map[string][]string{}
	if s.tokens != nil {
		userIDs := make([]string, 0, len(due))
		seen := make(map[string]struct{}, len(due))
		for _, candidate := range due {
			if _, ok := seen[candidate.UserID]; ok {
				continue
			}
			seen[candidate.UserID] = struct{}{}
			userIDs = append(userIDs, candidate.UserID)
		}
		fetched, tokenErr := s.tokens.ActiveTokensForUsers(ctx, userIDs)
		if tokenErr != nil {
			return summary, tokenErr
		}
		tokensByUser = fetched
	}

	for _, candidate := range due {
		tokens := tokensByUser[candidate.UserID]
		if len(tokens) == 0 {
			continue
		}
		claimed, claimErr := s.repo.ClaimReminder(ctx, candidate.PeriodID)
		if claimErr != nil {
			s.logger.ErrorContext(ctx, "claim haid reminder failed", "error", claimErr)
			summary.Failed++
			continue
		}
		if !claimed {
			continue
		}

		locale := i18n.Default
		if s.languages != nil {
			if language, ok := s.languages.UserLanguage(ctx, candidate.UserID); ok {
				locale = i18n.ResolveForPush(language)
			}
		}

		result, sendErr := s.sender.Send(ctx, push.Message{
			Title: i18n.T(locale, "haid.pause.reminder.title"),
			Body:  i18n.T(locale, "haid.pause.reminder.body"),
			Data: map[string]string{
				"type":     reminderPushType,
				"periodId": candidate.PeriodID,
				"deepLink": reminderDeepLink,
			},
			Tokens:    tokens,
			ChannelID: push.ChannelReminders,
		})
		if sendErr != nil {
			s.logger.ErrorContext(ctx, "haid reminder delivery failed")
			summary.Failed++
			continue
		}
		if result.SuccessCount == 0 {
			summary.Failed++
		} else {
			summary.Sent++
		}
		if len(result.StaleTokens) > 0 && s.tokens != nil {
			if invalidateErr := s.tokens.InvalidateTokens(ctx, result.StaleTokens); invalidateErr != nil {
				s.logger.ErrorContext(ctx, "invalidate stale haid tokens failed", "error", invalidateErr)
			}
		}
	}

	return summary, nil
}

// Summarize computes cycle averages and the predicted next window from the
// recorded periods. Predictions need at least two completed cycles and stay a
// ±2 day range; before that the prediction fields are nil.
func Summarize(periods []entity.Period, today time.Time) entity.Summary {
	summary := entity.Summary{}
	completed := make([]entity.Period, 0, len(periods))
	periodDaySum := 0
	var latestStart *time.Time

	for i := range periods {
		start := timeutil.DateOnly(periods[i].StartedOn)
		if latestStart == nil || timeutil.AfterDate(start, *latestStart) {
			value := start
			latestStart = &value
		}
		if periods[i].EndedOn == nil {
			id := periods[i].ID
			summary.ActivePeriodID = &id
			continue
		}
		completed = append(completed, periods[i])
		periodDaySum += timeutil.DaysInclusive(start, timeutil.DateOnly(*periods[i].EndedOn))
	}

	summary.CompletedPeriods = len(completed)
	if len(completed) > 0 {
		avgPeriod := (periodDaySum + len(completed)/2) / len(completed)
		summary.AveragePeriodDays = &avgPeriod
	}

	if len(completed) < 2 {
		return summary
	}

	// Sort completed cycles by start date ascending to measure the gaps.
	for i := 1; i < len(completed); i++ {
		for j := i; j > 0 && timeutil.BeforeDate(timeutil.DateOnly(completed[j].StartedOn), timeutil.DateOnly(completed[j-1].StartedOn)); j-- {
			completed[j], completed[j-1] = completed[j-1], completed[j]
		}
	}
	gapSum := 0
	for i := 1; i < len(completed); i++ {
		gapSum += timeutil.DaysInclusive(timeutil.DateOnly(completed[i-1].StartedOn), timeutil.DateOnly(completed[i].StartedOn)) - 1
	}
	avgCycle := (gapSum + (len(completed)-1)/2) / (len(completed) - 1)
	if avgCycle < minCycleDays {
		avgCycle = minCycleDays
	}
	if avgCycle > maxCycleDays {
		avgCycle = maxCycleDays
	}
	summary.AverageCycleDays = &avgCycle

	base := *latestStart
	if summary.ActivePeriodID != nil {
		for i := range periods {
			if periods[i].ID == *summary.ActivePeriodID {
				base = timeutil.DateOnly(periods[i].StartedOn)
				break
			}
		}
	}
	predicted := base.AddDate(0, 0, avgCycle)
	from := predicted.AddDate(0, 0, -2)
	to := predicted.AddDate(0, 0, 2)
	summary.PredictedStartFrom = &from
	summary.PredictedStartTo = &to
	_ = today

	return summary
}
