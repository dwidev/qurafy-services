package usecase

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"

	"qurafy-services/pkg/quran"
)

const (
	sampleAudioBaseURL = "https://verses.quran.com/"
	sampleVerseKey     = "1:1"
)

type RecitationItem struct {
	ID             int             `json:"id"`
	ReciterName    string          `json:"reciterName"`
	Style          *string         `json:"style,omitempty"`
	TranslatedName *TranslatedName `json:"translatedName,omitempty"`
	Qirat          *QiratInfo      `json:"qirat,omitempty"`
	SampleAudioURL string          `json:"sampleAudioUrl,omitempty"`
}

type TranslatedName struct {
	Name         string `json:"name"`
	LanguageName string `json:"languageName"`
}

type QiratInfo struct {
	Name         string `json:"name"`
	LanguageName string `json:"languageName"`
}

type RecitationsResponse struct {
	Recitations []RecitationItem `json:"recitations"`
}

type ChapterAudioFile struct {
	ID        int     `json:"id,omitempty"`
	ChapterID int     `json:"chapterId"`
	FileSize  float64 `json:"fileSize,omitempty"`
	Format    string  `json:"format,omitempty"`
	AudioURL  string  `json:"audioUrl"`
	Duration  float64 `json:"duration,omitempty"`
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
	if strings.HasPrefix(u, "mirrors.quranicaudio.com") || strings.HasPrefix(u, "download.quranicaudio.com") || strings.HasPrefix(u, "audio.qurancdn.com") || strings.HasPrefix(u, "verses.quran.com") {
		return "https://" + u
	}

	return sampleAudioBaseURL + strings.TrimPrefix(u, "/")
}

func (s *Service) Recitations(ctx context.Context, language string) (json.RawMessage, error) {
	cacheKey := "quran:resources:recitations"
	if strings.TrimSpace(language) != "" {
		cacheKey = fmt.Sprintf("quran:resources:recitations:lang:%s", strings.TrimSpace(language))
	}

	return s.cached(ctx, cacheKey, func() (json.RawMessage, error) {
		raw, err := s.client.Recitations(ctx, language)
		if err != nil {
			return nil, err
		}

		var rawEnvelope struct {
			Recitations []struct {
				ID             int     `json:"id"`
				ReciterName    string  `json:"reciter_name"`
				ReciterNameAlt string  `json:"reciterName"`
				Style          *string `json:"style"`
				TranslatedName *struct {
					Name         string `json:"name"`
					LanguageName string `json:"language_name"`
					LangNameAlt  string `json:"languageName"`
				} `json:"translated_name"`
				TranslatedNameAlt *struct {
					Name         string `json:"name"`
					LanguageName string `json:"languageName"`
				} `json:"translatedName"`
				Qirat *struct {
					Name         string `json:"name"`
					LanguageName string `json:"language_name"`
					LangNameAlt  string `json:"languageName"`
				} `json:"qirat"`
			} `json:"recitations"`
		}

		if err := json.Unmarshal(raw, &rawEnvelope); err != nil {
			return raw, nil
		}

		recitations := make([]RecitationItem, 0, len(rawEnvelope.Recitations))

		for _, item := range rawEnvelope.Recitations {
			reciterName := item.ReciterName
			if reciterName == "" {
				reciterName = item.ReciterNameAlt
			}

			var translatedName *TranslatedName
			if item.TranslatedName != nil {
				lang := item.TranslatedName.LanguageName
				if lang == "" {
					lang = item.TranslatedName.LangNameAlt
				}
				translatedName = &TranslatedName{
					Name:         item.TranslatedName.Name,
					LanguageName: lang,
				}
			} else if item.TranslatedNameAlt != nil {
				translatedName = &TranslatedName{
					Name:         item.TranslatedNameAlt.Name,
					LanguageName: item.TranslatedNameAlt.LanguageName,
				}
			}

			var qirat *QiratInfo
			if item.Qirat != nil {
				lang := item.Qirat.LanguageName
				if lang == "" {
					lang = item.Qirat.LangNameAlt
				}
				qirat = &QiratInfo{
					Name:         item.Qirat.Name,
					LanguageName: lang,
				}
			}

			var sampleAudioURL string
			if item.ID > 0 {
				audioRaw, err := s.AyahRecitation(ctx, item.ID, sampleVerseKey)
				if err == nil {
					var audioResp AyahAudioResponse
					if json.Unmarshal(audioRaw, &audioResp) == nil && len(audioResp.AudioFiles) > 0 {
						sampleAudioURL = audioResp.AudioFiles[0].AudioURL
					}
				}
			}

			recitations = append(recitations, RecitationItem{
				ID:             item.ID,
				ReciterName:    reciterName,
				Style:          item.Style,
				TranslatedName: translatedName,
				Qirat:          qirat,
				SampleAudioURL: sampleAudioURL,
			})
		}

		marshaled, err := json.Marshal(RecitationsResponse{Recitations: recitations})
		if err != nil {
			return raw, nil
		}

		return json.RawMessage(marshaled), nil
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
		raw, err := s.client.ChapterRecitation(ctx, recitationID, chapter)
		if err != nil {
			return nil, err
		}

		var rawEnvelope struct {
			AudioFile struct {
				ID         int     `json:"id"`
				ChapterID  int     `json:"chapter_id"`
				ChapterAlt int     `json:"chapterId"`
				FileSize   float64 `json:"file_size"`
				Format     string  `json:"format"`
				AudioURL   string  `json:"audio_url"`
				AudioAlt   string  `json:"audioUrl"`
				Duration   float64 `json:"duration"`
			} `json:"audio_file"`
			AudioFileAlt struct {
				ID        int     `json:"id"`
				ChapterID int     `json:"chapterId"`
				FileSize  float64 `json:"fileSize"`
				Format    string  `json:"format"`
				AudioURL  string  `json:"audioUrl"`
				Duration  float64 `json:"duration"`
			} `json:"audioFile"`
		}

		if err := json.Unmarshal(raw, &rawEnvelope); err != nil {
			return raw, nil
		}

		chapterNum := rawEnvelope.AudioFile.ChapterID
		if chapterNum <= 0 {
			chapterNum = rawEnvelope.AudioFile.ChapterAlt
		}
		if chapterNum <= 0 {
			chapterNum = rawEnvelope.AudioFileAlt.ChapterID
		}
		if chapterNum <= 0 {
			chapterNum = chapter
		}

		audioURL := rawEnvelope.AudioFile.AudioURL
		if audioURL == "" {
			audioURL = rawEnvelope.AudioFile.AudioAlt
		}
		if audioURL == "" {
			audioURL = rawEnvelope.AudioFileAlt.AudioURL
		}

		id := rawEnvelope.AudioFile.ID
		if id <= 0 {
			id = rawEnvelope.AudioFileAlt.ID
		}

		fileSize := rawEnvelope.AudioFile.FileSize
		if fileSize <= 0 {
			fileSize = rawEnvelope.AudioFileAlt.FileSize
		}

		format := rawEnvelope.AudioFile.Format
		if format == "" {
			format = rawEnvelope.AudioFileAlt.Format
		}

		duration := rawEnvelope.AudioFile.Duration
		if duration <= 0 {
			duration = rawEnvelope.AudioFileAlt.Duration
		}

		response := ChapterAudioResponse{
			AudioFile: ChapterAudioFile{
				ID:        id,
				ChapterID: chapterNum,
				FileSize:  fileSize,
				Format:    format,
				AudioURL:  formatAudioURL(audioURL),
				Duration:  duration,
			},
		}

		marshaled, err := json.Marshal(response)
		if err != nil {
			return raw, nil
		}

		return json.RawMessage(marshaled), nil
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
		raw, err := s.client.AyahRecitation(ctx, recitationID, verseKey)
		if err != nil {
			return nil, err
		}

		var rawEnvelope struct {
			AudioFiles []struct {
				VerseKey    string `json:"verse_key"`
				VerseKeyAlt string `json:"verseKey"`
				URL         string `json:"url"`
				AudioURL    string `json:"audio_url"`
				AudioAlt    string `json:"audioUrl"`
			} `json:"audio_files"`
			AudioFilesAlt []struct {
				VerseKey string `json:"verseKey"`
				URL      string `json:"url"`
				AudioURL string `json:"audioUrl"`
			} `json:"audioFiles"`
		}

		if err := json.Unmarshal(raw, &rawEnvelope); err != nil {
			return raw, nil
		}

		items := make([]AyahAudioItem, 0)
		for _, item := range rawEnvelope.AudioFiles {
			vk := item.VerseKey
			if vk == "" {
				vk = item.VerseKeyAlt
			}
			if vk == "" {
				vk = verseKey
			}

			u := item.URL
			if u == "" {
				u = item.AudioURL
			}
			if u == "" {
				u = item.AudioAlt
			}

			items = append(items, AyahAudioItem{
				VerseKey: vk,
				URL:      u,
				AudioURL: formatAudioURL(u),
			})
		}

		if len(items) == 0 {
			for _, item := range rawEnvelope.AudioFilesAlt {
				vk := item.VerseKey
				if vk == "" {
					vk = verseKey
				}
				u := item.URL
				if u == "" {
					u = item.AudioURL
				}
				items = append(items, AyahAudioItem{
					VerseKey: vk,
					URL:      u,
					AudioURL: formatAudioURL(u),
				})
			}
		}

		response := AyahAudioResponse{
			AudioFiles: items,
		}

		marshaled, err := json.Marshal(response)
		if err != nil {
			return raw, nil
		}

		return json.RawMessage(marshaled), nil
	})
}
