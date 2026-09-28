package usecase

import (
	"context"

	"qurafy-services/internal/analytics/entity"
	"qurafy-services/internal/analytics/repository"
	redispkg "qurafy-services/pkg/redis"
)

// PauseRangeReader supplies the user's khatam pause windows. The khatam domain owns
// the table; cmd/api adapts it, the same way the quran domain adapts schedules.
type PauseRangeReader interface {
	FindPauseRanges(ctx context.Context, userID string) (entity.PauseRanges, error)
}

type Service struct {
	repo   repository.AnalyticsRepository
	cache  redispkg.Store
	pauses PauseRangeReader
}

func New(repo repository.AnalyticsRepository, cache redispkg.Store) *Service {
	return &Service{
		repo:  repo,
		cache: cache,
	}
}

// WithPauseRangeReader wires pause awareness into the streak and the calendar.
// Without it the analytics behave as if the user never paused.
func (s *Service) WithPauseRangeReader(reader PauseRangeReader) *Service {
	s.pauses = reader

	return s
}

func (s *Service) pauseRanges(ctx context.Context, userID string) entity.PauseRanges {
	if s.pauses == nil {
		return nil
	}

	ranges, err := s.pauses.FindPauseRanges(ctx, userID)
	if err != nil {
		return nil
	}

	return ranges
}
