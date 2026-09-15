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
		raw, err := s.client.VersesByChapter(ctx, chapter, page, perPage, audioRecitationID)
		if err != nil {
			return nil, err
		}
		return normalizeVersesPayload(raw), nil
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
		raw, err := s.client.VersesByJuz(ctx, juz, audioRecitationID)
		if err != nil {
			return nil, err
		}
		return normalizeVersesPayload(raw), nil
	})
}

func (s *Service) VersesByRange(ctx context.Context, fromKey, toKey string, audioRecitationID int) (json.RawMessage, error) {
	if audioRecitationID <= 0 {
		audioRecitationID = quran.DefaultRecitationID
	}

	return s.cachedWithTTL(ctx, fmt.Sprintf("quran:range:%s:%s:audio:%d", fromKey, toKey, audioRecitationID), rangeCacheTTL, func() (json.RawMessage, error) {
		raw, err := s.client.VersesByRange(ctx, fromKey, toKey, audioRecitationID)
		if err != nil {
			return nil, err
		}
		return normalizeVersesPayload(raw), nil
	})
}

func normalizeVersesPayload(raw json.RawMessage) json.RawMessage {
	if len(raw) == 0 {
		return raw
	}

	var data map[string]any
	if err := json.Unmarshal(raw, &data); err == nil {
		if versesRaw, ok := data["verses"]; ok {
			if verses, ok := versesRaw.([]any); ok {
				for _, v := range verses {
					normalizeSingleVerseMap(v)
				}
				if marshaled, err := json.Marshal(data); err == nil {
					return json.RawMessage(marshaled)
				}
			}
		}
		return raw
	}

	var arr []any
	if err := json.Unmarshal(raw, &arr); err == nil {
		for _, v := range arr {
			normalizeSingleVerseMap(v)
		}
		if marshaled, err := json.Marshal(arr); err == nil {
			return json.RawMessage(marshaled)
		}
	}

	return raw
}

func normalizeSingleVerseMap(v any) {
	vMap, ok := v.(map[string]any)
	if !ok {
		return
	}
	if audioRaw, ok := vMap["audio"]; ok {
		if audioMap, ok := audioRaw.(map[string]any); ok {
			if urlRaw, ok := audioMap["url"]; ok {
				if urlStr, ok := urlRaw.(string); ok && urlStr != "" {
					fullURL := formatAudioURL(urlStr)
					audioMap["url"] = fullURL
					audioMap["audioUrl"] = fullURL
				}
			}
		}
	}
}
