package usecase

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"

	"qurafy-services/pkg/quran"
)

type TranslatedName struct {
	Name         string `json:"name"`
	LanguageName string `json:"languageName"`
}

type QiratInfo struct {
	Name         string `json:"name"`
	LanguageName string `json:"languageName"`
}

type RecitationItem struct {
	ID             int             `json:"id"`
	ReciterName    string          `json:"reciterName"`
	Style          string          `json:"style"`
	TranslatedName *TranslatedName `json:"translatedName,omitempty"`
	Qirat          *QiratInfo      `json:"qirat,omitempty"`
	SampleAudioURL string          `json:"sampleAudioUrl,omitempty"`
}

type RecitationsResponse struct {
	Recitations []RecitationItem `json:"recitations"`
}

type ChapterAudioFile struct {
	ID           int             `json:"id"`
	ChapterID    int             `json:"chapterId"`
	FileSize     float64         `json:"fileSize"`
	Format       string          `json:"format"`
	AudioURL     string          `json:"audioUrl"`
	Duration     float64         `json:"duration"`
	VerseTimings json.RawMessage `json:"verseTimings,omitempty"`
}

type ChapterAudioResponse struct {
	AudioFile ChapterAudioFile `json:"audioFile"`
}

type AyahAudioItem struct {
	VerseKey string `json:"verseKey"`
	URL      string `json:"url"`
	AudioURL string `json:"audioUrl"`
}

type AyahAudioResponse struct {
	AudioFiles []AyahAudioItem `json:"audioFiles"`
}

func formatAudioURL(rawURL string) string {
	u := strings.TrimSpace(rawURL)
	if u == "" {
		return ""
	}

	if strings.HasPrefix(u, "https://") {
		return u
	}
	if strings.HasPrefix(u, "http://") {
		return "https://" + strings.TrimPrefix(u, "http://")
	}
	if strings.HasPrefix(u, "//") {
		return "https:" + u
	}

	trimmed := strings.TrimPrefix(u, "/")
	if strings.HasPrefix(trimmed, "mirrors.quranicaudio.com/") || strings.HasPrefix(trimmed, "verses.quran.com/") || strings.HasPrefix(trimmed, "download.quranicaudio.com/") {
		return "https://" + trimmed
	}

	return "https://verses.quran.com/" + trimmed
}

func (s *Service) Recitations(ctx context.Context, language string) (json.RawMessage, error) {
	cacheKey := fmt.Sprintf("quran:recitations:lang:%s", language)
	return s.cached(ctx, cacheKey, func() (json.RawMessage, error) {
		if s.repo == nil {
			return nil, fmt.Errorf("quran repository not configured")
		}

		reciters, err := s.repo.ListActiveReciters(ctx)
		if err != nil {
			return nil, fmt.Errorf("list reciters: %w", err)
		}

		items := make([]RecitationItem, len(reciters))
		for i, r := range reciters {
			sampleURL := r.SampleAudioURL
			if sampleURL == "" {
				sampleURL = defaultAyahAudioURL(r.ID, 1, 1)
			}
			items[i] = RecitationItem{
				ID:             r.ID,
				ReciterName:    r.Name,
				Style:          r.Style,
				SampleAudioURL: sampleURL,
			}
		}
		bytes, err := json.Marshal(RecitationsResponse{Recitations: items})
		if err != nil {
			return nil, fmt.Errorf("marshal recitations: %w", err)
		}

		return json.RawMessage(bytes), nil
	})
}

func (s *Service) ChapterRecitation(ctx context.Context, recitationID, chapter int) (json.RawMessage, error) {
	if recitationID <= 0 {
		return nil, fmt.Errorf("recitationId must be a positive integer")
	}

	if chapter < 1 || chapter > 114 {
		return nil, fmt.Errorf("chapter must be between 1 and 114")
	}

	cacheKey := fmt.Sprintf("quran:audio:chapter:%d:recitation:%d", chapter, recitationID)
	return s.cached(ctx, cacheKey, func() (json.RawMessage, error) {
		if s.repo == nil {
			return nil, fmt.Errorf("quran repository not configured")
		}

		timing, found, err := s.repo.GetSurahAudioTiming(ctx, recitationID, chapter)
		if err != nil {
			return nil, fmt.Errorf("get surah audio timing: %w", err)
		}
		if !found {
			return nil, fmt.Errorf("audio timing not found for recitation %d chapter %d", recitationID, chapter)
		}

		response := ChapterAudioResponse{
			AudioFile: ChapterAudioFile{
				ID:           timing.ID,
				ChapterID:    timing.SurahID,
				Format:       "mp3",
				AudioURL:     formatAudioURL(timing.AudioURL),
				Duration:     float64(timing.DurationMs) / 1000.0,
				VerseTimings: timing.VerseTimings,
			},
		}
		bytes, err := json.Marshal(response)
		if err != nil {
			return nil, fmt.Errorf("marshal chapter audio: %w", err)
		}

		return json.RawMessage(bytes), nil
	})
}

func (s *Service) AyahRecitation(ctx context.Context, recitationID int, verseKey string) (json.RawMessage, error) {
	if recitationID <= 0 {
		return nil, fmt.Errorf("recitationId must be a positive integer")
	}

	verseKey = strings.TrimSpace(verseKey)
	parts := strings.Split(verseKey, ":")
	if len(parts) != 2 {
		return nil, fmt.Errorf("verseKey must be in format 'surah:verse'")
	}

	surah, err1 := strconv.Atoi(parts[0])
	verse, err2 := strconv.Atoi(parts[1])
	if err1 != nil || err2 != nil {
		return nil, fmt.Errorf("invalid verseKey format")
	}

	if _, err := quran.GlobalVerseIndex(surah, verse); err != nil {
		return nil, fmt.Errorf("invalid verseKey: %w", err)
	}

	cacheKey := fmt.Sprintf("quran:audio:ayah:%s:recitation:%d", verseKey, recitationID)
	return s.cached(ctx, cacheKey, func() (json.RawMessage, error) {
		audioURL := defaultAyahAudioURL(recitationID, surah, verse)
		response := AyahAudioResponse{
			AudioFiles: []AyahAudioItem{
				{
					VerseKey: verseKey,
					URL:      audioURL,
					AudioURL: audioURL,
				},
			},
		}

		marshaled, err := json.Marshal(response)
		if err != nil {
			return nil, err
		}

		return json.RawMessage(marshaled), nil
	})
}
