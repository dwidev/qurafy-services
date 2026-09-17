package usecase

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"

	"qurafy-services/internal/quran/entity"
	"qurafy-services/pkg/quran"
)

const (
	defaultVersePage    = 1
	defaultVersePerPage = 20
	maxVersePerPage     = 50
)

func (s *Service) Chapters(ctx context.Context) (json.RawMessage, error) {
	return s.cached(ctx, "quran:chapters", func() (json.RawMessage, error) {
		if s.repo != nil {
			surahs, err := s.repo.ListSurahs(ctx)
			if err == nil && len(surahs) > 0 {
				type TranslatedName struct {
					LanguageName string `json:"language_name"`
					Name         string `json:"name"`
				}
				type ChapterItem struct {
					ID              int            `json:"id"`
					RevelationPlace string         `json:"revelation_place"`
					RevelationOrder int            `json:"revelation_order"`
					BismillahPre    bool           `json:"bismillah_pre"`
					NameSimple      string         `json:"name_simple"`
					NameArabic      string         `json:"name_arabic"`
					VersesCount     int            `json:"verses_count"`
					Pages           [2]int         `json:"pages"`
					TranslatedName  TranslatedName `json:"translated_name"`
				}
				type Response struct {
					Chapters []ChapterItem `json:"chapters"`
				}

				items := make([]ChapterItem, len(surahs))
				for i, surah := range surahs {
					items[i] = ChapterItem{
						ID:              surah.ID,
						RevelationPlace: surah.RevelationPlace,
						RevelationOrder: surah.RevelationOrder,
						BismillahPre:    surah.BismillahPre,
						NameSimple:      surah.NameSimple,
						NameArabic:      surah.NameArabic,
						VersesCount:     surah.VersesCount,
						Pages:           [2]int{surah.StartPage, surah.EndPage},
						TranslatedName: TranslatedName{
							LanguageName: "english",
							Name:         surah.NameEn,
						},
					}
				}

				bytes, err := json.Marshal(Response{Chapters: items})
				if err == nil {
					return json.RawMessage(bytes), nil
				}
			}
		}

		if s.client != nil {
			return s.client.Chapters(ctx)
		}

		return nil, fmt.Errorf("quran chapters unavailable")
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
		if s.repo != nil {
			verses, err := s.repo.ListVersesBySurah(ctx, chapter)
			if err == nil && len(verses) > 0 {
				totalRecords := len(verses)
				totalPages := (totalRecords + perPage - 1) / perPage

				startIndex := (page - 1) * perPage
				if startIndex >= totalRecords {
					verses = []entity.Verse{}
				} else {
					endIndex := startIndex + perPage
					if endIndex > totalRecords {
						endIndex = totalRecords
					}
					verses = verses[startIndex:endIndex]
				}

				items := make([]map[string]any, len(verses))
				for i, v := range verses {
					items[i] = formatVerseMap(v, audioRecitationID)
				}

				respMap := map[string]any{
					"verses": items,
					"pagination": map[string]any{
						"current_page":  page,
						"next_page":     nextPage(page, totalPages),
						"prev_page":     prevPage(page),
						"total_pages":   totalPages,
						"total_records": totalRecords,
					},
				}

				bytes, err := json.Marshal(respMap)
				if err == nil {
					return json.RawMessage(bytes), nil
				}
			}
		}

		if s.client != nil {
			raw, err := s.client.VersesByChapter(ctx, chapter, page, perPage, audioRecitationID)
			if err != nil {
				return nil, err
			}
			return normalizeVersesPayload(raw), nil
		}

		return nil, fmt.Errorf("verses for chapter %d unavailable", chapter)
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
		if s.repo != nil {
			verses, err := s.repo.ListVersesByJuz(ctx, juz)
			if err == nil && len(verses) > 0 {
				items := make([]map[string]any, len(verses))
				for i, v := range verses {
					items[i] = formatVerseMap(v, audioRecitationID)
				}

				respMap := map[string]any{
					"verses": items,
				}

				bytes, err := json.Marshal(respMap)
				if err == nil {
					return json.RawMessage(bytes), nil
				}
			}
		}

		if s.client != nil {
			raw, err := s.client.VersesByJuz(ctx, juz, audioRecitationID)
			if err != nil {
				return nil, err
			}
			return normalizeVersesPayload(raw), nil
		}

		return nil, fmt.Errorf("verses for juz %d unavailable", juz)
	})
}

func (s *Service) VersesByRange(ctx context.Context, fromKey, toKey string, audioRecitationID int) (json.RawMessage, error) {
	if audioRecitationID <= 0 {
		audioRecitationID = quran.DefaultRecitationID
	}

	return s.cachedWithTTL(ctx, fmt.Sprintf("quran:range:%s:%s:audio:%d", fromKey, toKey, audioRecitationID), rangeCacheTTL, func() (json.RawMessage, error) {
		if s.repo != nil {
			fromIdx, err1 := parseKeyToGlobalIndex(fromKey)
			toIdx, err2 := parseKeyToGlobalIndex(toKey)
			if err1 == nil && err2 == nil {
				verses, err := s.repo.ListVersesByGlobalRange(ctx, fromIdx, toIdx)
				if err == nil && len(verses) > 0 {
					items := make([]map[string]any, len(verses))
					for i, v := range verses {
						items[i] = formatVerseMap(v, audioRecitationID)
					}

					respMap := map[string]any{
						"verses": items,
					}

					bytes, err := json.Marshal(respMap)
					if err == nil {
						return json.RawMessage(bytes), nil
					}
				}
			}
		}

		if s.client != nil {
			raw, err := s.client.VersesByRange(ctx, fromKey, toKey, audioRecitationID)
			if err != nil {
				return nil, err
			}
			return normalizeVersesPayload(raw), nil
		}

		return nil, fmt.Errorf("verses for range %s to %s unavailable", fromKey, toKey)
	})
}

func parseKeyToGlobalIndex(key string) (int, error) {
	parts := strings.Split(strings.TrimSpace(key), ":")
	if len(parts) != 2 {
		return 0, fmt.Errorf("invalid verse key %s", key)
	}
	s, err1 := strconv.Atoi(parts[0])
	v, err2 := strconv.Atoi(parts[1])
	if err1 != nil || err2 != nil {
		return 0, fmt.Errorf("invalid verse key numbers in %s", key)
	}
	return quran.GlobalVerseIndex(s, v)
}

func formatVerseMap(v entity.Verse, recitationID int) map[string]any {
	audioURL := defaultAyahAudioURL(recitationID, v.SurahID, v.VerseNumber)

	var wordsParsed any
	if len(v.Words) > 0 {
		_ = json.Unmarshal(v.Words, &wordsParsed)
	}

	return map[string]any{
		"id":               v.ID,
		"verse_number":     v.VerseNumber,
		"verse_key":        v.VerseKey,
		"chapter_id":       v.SurahID,
		"page_number":      v.PageNumber,
		"juz_number":       v.JuzNumber,
		"text_uthmani":     v.TextUthmani,
		"qpc_uthmani_hafs": v.TextUthmani,
		"words":            wordsParsed,
		"translations": []map[string]any{
			{"resource_id": 33, "text": v.TranslationId},
			{"resource_id": 20, "text": v.TranslationEn},
		},
		"audio": map[string]any{
			"url":      audioURL,
			"audioUrl": audioURL,
		},
	}
}

func defaultAyahAudioURL(recitationID, surah, verse int) string {
	switch recitationID {
	case 7:
		return fmt.Sprintf("https://verses.quran.com/Alafasy/mp3/%03d%03d.mp3", surah, verse)
	case 6:
		return fmt.Sprintf("https://verses.quran.com/Husary/mp3/%03d%03d.mp3", surah, verse)
	case 12:
		return fmt.Sprintf("https://verses.quran.com/Husary/Muallim/mp3/%03d%03d.mp3", surah, verse)
	case 2:
		return fmt.Sprintf("https://verses.quran.com/AbdulBaset/Murattal/mp3/%03d%03d.mp3", surah, verse)
	case 9:
		return fmt.Sprintf("https://verses.quran.com/Minshawy/Murattal/mp3/%03d%03d.mp3", surah, verse)
	case 4:
		return fmt.Sprintf("https://verses.quran.com/Shatri/mp3/%03d%03d.mp3", surah, verse)
	case 3:
		return fmt.Sprintf("https://verses.quran.com/Sudais/mp3/%03d%03d.mp3", surah, verse)
	default:
		return fmt.Sprintf("https://verses.quran.com/Alafasy/mp3/%03d%03d.mp3", surah, verse)
	}
}

func nextPage(current, total int) any {
	if current < total {
		return current + 1
	}
	return nil
}

func prevPage(current int) any {
	if current > 1 {
		return current - 1
	}
	return nil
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
