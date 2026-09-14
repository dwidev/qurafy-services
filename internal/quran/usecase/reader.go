package usecase

import (
	"context"
	"encoding/json"
	"fmt"
)

const (
	defaultVersePage    = 1
	defaultVersePerPage = 20
	maxVersePerPage     = 50
)

func (s *Service) Chapters(ctx context.Context) (json.RawMessage, error) {
	return s.cached(ctx, "quran:chapters", func() (json.RawMessage, error) {
		return s.client.Chapters(ctx)
	})
}

func (s *Service) VersesByChapter(ctx context.Context, chapter, page, perPage int) (json.RawMessage, error) {
	if chapter < 1 || chapter > 114 {
		return nil, fmt.Errorf("chapter must be between 1 and 114")
	}

	if page < defaultVersePage {
		return nil, fmt.Errorf("page must be a positive integer")
	}

	if perPage < 1 || perPage > maxVersePerPage {
		return nil, fmt.Errorf("per_page must be between 1 and %d", maxVersePerPage)
	}

	cacheKey := fmt.Sprintf("quran:chapter:%d:page:%d:per_page:%d", chapter, page, perPage)
	return s.cached(ctx, cacheKey, func() (json.RawMessage, error) {
		return s.client.VersesByChapter(ctx, chapter, page, perPage)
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
