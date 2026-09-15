package usecase

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"

	"qurafy-services/pkg/quran"
)

func (s *Service) Recitations(ctx context.Context, language string) (json.RawMessage, error) {
	cacheKey := "quran:resources:recitations"
	if strings.TrimSpace(language) != "" {
		cacheKey = fmt.Sprintf("quran:resources:recitations:lang:%s", strings.TrimSpace(language))
	}

	return s.cached(ctx, cacheKey, func() (json.RawMessage, error) {
		return s.client.Recitations(ctx, language)
	})
}

func (s *Service) ChapterRecitation(ctx context.Context, recitationID, chapter int) (json.RawMessage, error) {
	if recitationID <= 0 {
		return nil, fmt.Errorf("recitation_id must be a positive integer")
	}

	if chapter < 1 || chapter > 114 {
		return nil, fmt.Errorf("chapter must be between 1 and 114")
	}

	cacheKey := fmt.Sprintf("quran:audio:chapter:%d:recitation:%d", chapter, recitationID)
	return s.cached(ctx, cacheKey, func() (json.RawMessage, error) {
		return s.client.ChapterRecitation(ctx, recitationID, chapter)
	})
}

func (s *Service) AyahRecitation(ctx context.Context, recitationID int, verseKey string) (json.RawMessage, error) {
	if recitationID <= 0 {
		return nil, fmt.Errorf("recitation_id must be a positive integer")
	}

	verseKey = strings.TrimSpace(verseKey)
	parts := strings.Split(verseKey, ":")
	if len(parts) != 2 {
		return nil, fmt.Errorf("verse_key must be in format 'surah:verse'")
	}

	surah, err1 := strconv.Atoi(parts[0])
	verse, err2 := strconv.Atoi(parts[1])
	if err1 != nil || err2 != nil {
		return nil, fmt.Errorf("invalid verse_key format")
	}

	if _, err := quran.GlobalVerseIndex(surah, verse); err != nil {
		return nil, fmt.Errorf("invalid verse_key: %w", err)
	}

	cacheKey := fmt.Sprintf("quran:audio:ayah:%s:recitation:%d", verseKey, recitationID)
	return s.cached(ctx, cacheKey, func() (json.RawMessage, error) {
		return s.client.AyahRecitation(ctx, recitationID, verseKey)
	})
}
