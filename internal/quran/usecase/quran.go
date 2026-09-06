package usecase

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"qurafy-services/pkg/quran"
	redispkg "qurafy-services/pkg/redis"
)

type Service struct {
	client quran.Client
	cache  redispkg.Store
}

const cacheTTL = 24 * time.Hour

func New(client quran.Client, cache redispkg.Store) *Service {
	return &Service{client: client, cache: cache}
}

func (s *Service) Chapters(ctx context.Context) (json.RawMessage, error) {
	return s.cached(ctx, "quran:chapters", func() (json.RawMessage, error) {
		return s.client.Chapters(ctx)
	})
}

func (s *Service) VersesByChapter(ctx context.Context, chapter int) (json.RawMessage, error) {
	if chapter < 1 || chapter > 114 {
		return nil, fmt.Errorf("chapter must be between 1 and 114")
	}
	return s.cached(ctx, fmt.Sprintf("quran:chapter:%d", chapter), func() (json.RawMessage, error) {
		return s.client.VersesByChapter(ctx, chapter)
	})
}

func (s *Service) VersesByJuz(ctx context.Context, juz int) (json.RawMessage, error) {
	if juz < 1 || juz > 30 {
		return nil, fmt.Errorf("juz must be between 1 and 30")
	}
	return s.cached(ctx, fmt.Sprintf("quran:juz:%d", juz), func() (json.RawMessage, error) {
		return s.client.VersesByJuz(ctx, juz)
	})
}

func (s *Service) VersesByPage(ctx context.Context, page int) (json.RawMessage, error) {
	if page < 1 || page > 604 {
		return nil, fmt.Errorf("page must be between 1 and 604")
	}
	return s.cached(ctx, fmt.Sprintf("quran:page:%d", page), func() (json.RawMessage, error) {
		return s.client.VersesByPage(ctx, page)
	})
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
