package usecase

import (
	"context"
	"encoding/json"
	"fmt"

	"qurafy-services/pkg/quran"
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

func (s *Service) VersesByChapter(ctx context.Context, chapter, page, perPage, audioRecitationID int) (json.RawMessage, error) {
	if chapter < 1 || chapter > 114 {
		return nil, fmt.Errorf("chapter must be between 1 and 114")
	}

	if page < defaultVersePage {
		return nil, fmt.Errorf("page must be a positive integer")
	}

	if perPage < 1 || perPage > maxVersePerPage {
		return nil, fmt.Errorf("per_page must be between 1 and %d", maxVersePerPage)
	}

	if audioRecitationID <= 0 {
		audioRecitationID = quran.DefaultRecitationID
	}

	cacheKey := fmt.Sprintf("quran:chapter:%d:page:%d:per_page:%d:audio:%d", chapter, page, perPage, audioRecitationID)
	return s.cached(ctx, cacheKey, func() (json.RawMessage, error) {
		return s.client.VersesByChapter(ctx, chapter, page, perPage, audioRecitationID)
	})
}

func (s *Service) VersesByJuz(ctx context.Context, juz, audioRecitationID int) (json.RawMessage, error) {
	if juz < 1 || juz > 30 {
		return nil, fmt.Errorf("juz must be between 1 and 30")
	}

	if audioRecitationID <= 0 {
		audioRecitationID = quran.DefaultRecitationID
	}

	return s.cached(ctx, fmt.Sprintf("quran:juz:%d:audio:%d", juz, audioRecitationID), func() (json.RawMessage, error) {
		return s.client.VersesByJuz(ctx, juz, audioRecitationID)
	})
}

func (s *Service) VersesByRange(ctx context.Context, fromKey, toKey string, audioRecitationID int) (json.RawMessage, error) {
	if audioRecitationID <= 0 {
		audioRecitationID = quran.DefaultRecitationID
	}

	return s.cachedWithTTL(ctx, fmt.Sprintf("quran:range:%s:%s:audio:%d", fromKey, toKey, audioRecitationID), rangeCacheTTL, func() (json.RawMessage, error) {
		return s.client.VersesByRange(ctx, fromKey, toKey, audioRecitationID)
	})
}
