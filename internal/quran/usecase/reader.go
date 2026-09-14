package usecase

import (
	"context"
	"encoding/json"
	"fmt"
)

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

func (s *Service) VersesByRange(ctx context.Context, fromKey, toKey string) (json.RawMessage, error) {
	return s.cachedWithTTL(ctx, fmt.Sprintf("quran:range:%s:%s", fromKey, toKey), rangeCacheTTL, func() (json.RawMessage, error) {
		return s.client.VersesByRange(ctx, fromKey, toKey)
	})
}
