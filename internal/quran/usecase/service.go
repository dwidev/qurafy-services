package usecase

import (
	"context"
	"encoding/json"
	"time"

	"qurafy-services/internal/quran/repository"
	redispkg "qurafy-services/pkg/redis"
)

type ScheduleInfo struct {
	ID         string
	StartPage  int
	EndPage    int
	StartSurah int
	StartVerse int
	EndSurah   int
	EndVerse   int
}

// ScheduleReader resolves a khatam schedule to the narrow boundary data the
// Quran domain needs. The only lookup exposed to client-facing requests is the
// owner-scoped variant; there is no non-owner lookup in this port.
type ScheduleReader interface {
	FindScheduleForUser(ctx context.Context, scheduleID, userID string) (ScheduleInfo, bool, error)
}

type Service struct {
	repo      repository.QuranRepository
	cache     redispkg.Store
	schedules ScheduleReader
}

const (
	defaultCacheTTL = 24 * time.Hour
	rangeCacheTTL   = 6 * time.Hour
)

func New(repo repository.QuranRepository, cache redispkg.Store, schedules ScheduleReader) *Service {
	return &Service{repo: repo, cache: cache, schedules: schedules}
}

func (s *Service) cached(ctx context.Context, key string, load func() (json.RawMessage, error)) (json.RawMessage, error) {
	return s.cachedWithTTL(ctx, key, defaultCacheTTL, load)
}

func (s *Service) cachedWithTTL(ctx context.Context, key string, ttl time.Duration, load func() (json.RawMessage, error)) (json.RawMessage, error) {
	if s.cache != nil {
		if value, found, err := s.cache.Get(ctx, key); err == nil && found {
			return json.RawMessage(value), nil
		}
	}

	payload, err := load()
	if err != nil {
		return nil, err
	}

	if s.cache != nil {
		_ = s.cache.Set(ctx, key, string(payload), ttl)
	}

	return payload, nil
}
