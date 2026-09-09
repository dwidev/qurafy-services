package usecase

import (
	"context"
	"encoding/json"
	"time"

	"qurafy-services/pkg/quran"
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

type ScheduleReader interface {
	FindSchedule(ctx context.Context, scheduleID string) (ScheduleInfo, bool, error)
}

type Service struct {
	client    quran.Client
	cache     redispkg.Store
	schedules ScheduleReader
}

const cacheTTL = 24 * time.Hour

func New(client quran.Client, cache redispkg.Store, schedules ScheduleReader) *Service {
	return &Service{client: client, cache: cache, schedules: schedules}
}

func (s *Service) cached(ctx context.Context, key string, load func() (json.RawMessage, error)) (json.RawMessage, error) {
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
		_ = s.cache.Set(ctx, key, string(payload), cacheTTL)
	}

	return payload, nil
}
