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
	"qurafy-services/pkg/timeutil"
)

const (
	defaultPeriodDays = 7
	minCycleDays      = 21
	maxCycleDays      = 40
	maxNoteRunes      = 500
)

// PlanExcluder mirrors haid cycles onto the active khatam plan. It is
// best-effort: saving a cycle never fails because the schedule could not move.
type PlanExcluder interface {
	SyncHaidRange(ctx context.Context, userID, cycleID string, start, end time.Time) error
	RemoveHaidRange(ctx context.Context, userID, cycleID string) error
}

type Service struct {
	repo   repository.Repository
	plans  PlanExcluder
	logger *slog.Logger
}

func New(repo repository.Repository) *Service {
	return &Service{repo: repo, logger: slog.Default()}
}

func (s *Service) WithPlanExcluder(excluder PlanExcluder) *Service {
	s.plans = excluder
	return s
}

func (s *Service) WithLogger(logger *slog.Logger) *Service {
	if logger != nil {
		s.logger = logger
	}
	return s
}

var (
	errRangeInvalid = apperror.New("HAID_PERIOD_INVALID", "dates must be valid, not in the future, and endedOn must be on or after startedOn", 400)
	errNoteTooLong  = apperror.New("HAID_NOTE_TOO_LONG", "note must be at most 500 characters", 400)
	errPeriodActive = apperror.New("HAID_PERIOD_ACTIVE", "another period is still open; finish it first", 409)
	errPeriodExists = apperror.New("HAID_PERIOD_EXISTS", "a period with this start date already exists", 409)
	errNotFound     = apperror.New("HAID_PERIOD_NOT_FOUND", "period not found", 404)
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
}

func (s *Service) List(ctx context.Context, userID string) (entity.ListView, error) {
	periods, err := s.list(ctx, userID)
	if err != nil {
		return entity.ListView{}, err
	}

	summary := Summarize(periods, timeutil.Today(ctx))
	return entity.ListView{Periods: periods, Summary: summary}, nil
}

func (s *Service) Summary(ctx context.Context, userID string) (entity.Summary, error) {
	periods, err := s.list(ctx, userID)
	if err != nil {
		return entity.Summary{}, err
	}
	return Summarize(periods, timeutil.Today(ctx)), nil
}

func (s *Service) list(ctx context.Context, userID string) ([]entity.Period, error) {
	if strings.TrimSpace(userID) == "" {
		return nil, apperror.ErrUnauthorized
	}
	return s.repo.ListPeriods(ctx, userID)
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
		return existing, nil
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

	s.syncPlan(ctx, input.UserID, created)
	return created, nil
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

	updated, err := s.repo.Update(ctx, input.ID, input.UserID, start, ended, note)
	if err != nil {
		return entity.Period{}, err
	}

	s.syncPlan(ctx, input.UserID, updated)
	return updated, nil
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
	if _, err := s.repo.Delete(ctx, id, userID); err != nil {
		return err
	}
	if s.plans != nil {
		if syncErr := s.plans.RemoveHaidRange(ctx, userID, id); syncErr != nil {
			s.logger.WarnContext(ctx, "could not remove haid excluded range", "user_id", userID, "error", syncErr)
		}
	}
	return nil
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

// syncPlan mirrors the cycle's date range onto the active plan. The range ends
// at endedOn when known, otherwise at the predicted period length so the plan
// can already move while the period is running.
func (s *Service) syncPlan(ctx context.Context, userID string, period entity.Period) {
	if s.plans == nil {
		return
	}

	end := period.StartedOn
	if period.EndedOn != nil {
		end = *period.EndedOn
	} else {
		periods, err := s.repo.ListPeriods(ctx, userID)
		if err != nil {
			s.logger.WarnContext(ctx, "could not read periods for open haid range", "user_id", userID, "error", err)
		}
		summary := Summarize(periods, timeutil.Today(ctx))
		days := defaultPeriodDays
		if summary.AveragePeriodDays != nil {
			days = *summary.AveragePeriodDays
		}
		if days < 1 {
			days = 1
		}
		if days > 14 {
			days = 14
		}
		end = period.StartedOn.AddDate(0, 0, days-1)
	}

	if err := s.plans.SyncHaidRange(ctx, userID, period.ID, period.StartedOn, end); err != nil {
		s.logger.WarnContext(ctx, "could not sync haid excluded range", "user_id", userID, "error", err)
	}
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
