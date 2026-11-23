package usecase

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"strconv"
	"strings"

	"qurafy-services/internal/quran/entity"
	"qurafy-services/internal/quran/repository"
	"qurafy-services/pkg/apperror"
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
	ID              int             `json:"id"`
	ReciterName     string          `json:"reciterName"`
	Style           string          `json:"style"`
	TranslatedName  *TranslatedName `json:"translatedName,omitempty"`
	Qirat           *QiratInfo      `json:"qirat,omitempty"`
	SampleAudioURL  string          `json:"sampleAudioUrl,omitempty"`
	HasAyahAudio    bool            `json:"hasAyahAudio"`
	HasChapterAudio bool            `json:"hasChapterAudio"`
}

// ReciterFilter adalah filter daftar qari. Pointer nil berarti "tanpa filter";
// false berarti "hanya yang tidak punya audio per ayat", bukan "tanpa filter".
type ReciterFilter struct {
	Language        string
	HasAyahAudio    *bool
	HasChapterAudio *bool
}

func (s *Service) Recitations(ctx context.Context, filter ReciterFilter) (json.RawMessage, error) {
	cacheKey := fmt.Sprintf("quran:recitations:lang:%s:ayah:%s:chapter:%s",
		filter.Language, boolLabel(filter.HasAyahAudio), boolLabel(filter.HasChapterAudio))
	return s.cached(ctx, cacheKey, func() (json.RawMessage, error) {
		if s.repo == nil {
			return nil, fmt.Errorf("quran repository not configured")
		}

		reciters, err := s.repo.ListActiveReciters(ctx, repository.ReciterFilter{
			HasAyahAudio:    filter.HasAyahAudio,
			HasChapterAudio: filter.HasChapterAudio,
			// Qari full-surah saja hanya untuk style Murattal; Mujawwad/Muallim
			// tetap tersedia lewat jalur qari per ayat.
			MurattalOnly: filter.HasAyahAudio != nil && !*filter.HasAyahAudio,
		})
		if err != nil {
			return nil, fmt.Errorf("list reciters: %w", err)
		}

		items := make([]RecitationItem, len(reciters))
		for i, r := range reciters {
			sampleURL := quran.FormatAudioURL(r.SampleAudioURL)
			if sampleURL == "" && r.HasAyahAudio {
				sampleURL = defaultAyahAudioURL(r.ID, 1, 1)
			}
			items[i] = RecitationItem{
				ID:              r.ID,
				ReciterName:     r.Name,
				Style:           r.Style,
				SampleAudioURL:  sampleURL,
				HasAyahAudio:    r.HasAyahAudio,
				HasChapterAudio: r.HasChapterAudio,
			}
		}
		bytes, err := json.Marshal(items)
		if err != nil {
			return nil, fmt.Errorf("marshal recitations: %w", err)
		}

		return json.RawMessage(bytes), nil
	})
}

// boolLabel membuat label cache yang membedakan "tanpa filter" dari "false".
func boolLabel(value *bool) string {
	if value == nil {
		return "any"
	}
	if *value {
		return "true"
	}

	return "false"
}

// ChapterAudioFile adalah response detail satu track. Field modern berasal dari
// entity.AudioTrack; ID dan Duration dipertahankan untuk kompatibilitas dengan
// consumer lama.
type ChapterAudioFile struct {
	entity.AudioTrack
	ID           int             `json:"id"`
	Duration     float64         `json:"duration"`
	VerseTimings json.RawMessage `json:"verseTimings,omitempty"`
}

type AyahAudioItem struct {
	VerseKey string `json:"verseKey"`
	URL      string `json:"url"`
	AudioURL string `json:"audioUrl"`
}

// ReciterChapters returns every full-surah track of one reciter. An unknown or
// inactive reciter is a 404; a known reciter with no chapter audio is an empty
// list, because the reciter may still serve per-ayah audio.
func (s *Service) ReciterChapters(ctx context.Context, recitationID int) (json.RawMessage, error) {
	if recitationID <= 0 || recitationID > math.MaxInt16 {
		return nil, apperror.WithMessage(apperror.ErrInvalidRequest, "recitationId must be a positive integer")
	}

	cacheKey := fmt.Sprintf("quran:audio:chapters:recitation:%d", recitationID)
	return s.cached(ctx, cacheKey, func() (json.RawMessage, error) {
		if s.repo == nil {
			return nil, apperror.Wrap(apperror.ErrInternal, fmt.Errorf("quran repository not configured"))
		}

		tracks, err := s.repo.ListReciterAudioChapters(ctx, recitationID)
		if err != nil {
			return nil, apperror.Wrap(apperror.ErrInternal, fmt.Errorf("list reciter audio chapters: %w", err))
		}

		if len(tracks) == 0 {
			reciter, found, err := s.repo.GetReciterByID(ctx, recitationID)
			if err != nil {
				return nil, apperror.Wrap(apperror.ErrInternal, fmt.Errorf("get reciter: %w", err))
			}
			if !found || !reciter.IsActive {
				return nil, apperror.ErrReciterNotFound
			}
		}

		for i := range tracks {
			tracks[i].AudioURL = quran.FormatAudioURL(tracks[i].AudioURL)
			tracks[i].Format = "mp3"
		}

		if tracks == nil {
			tracks = []entity.AudioTrack{}
		}

		payload, err := json.Marshal(tracks)
		if err != nil {
			return nil, apperror.Wrap(apperror.ErrInternal, fmt.Errorf("marshal reciter audio chapters: %w", err))
		}

		return json.RawMessage(payload), nil
	})
}

func (s *Service) ChapterRecitation(ctx context.Context, recitationID, chapter int) (json.RawMessage, error) {
	if recitationID <= 0 || recitationID > math.MaxInt16 {
		return nil, apperror.WithMessage(apperror.ErrInvalidRequest, "recitationId must be a positive integer")
	}

	if chapter < 1 || chapter > 114 {
		return nil, apperror.WithMessage(apperror.ErrInvalidRequest, "chapter must be between 1 and 114")
	}

	cacheKey := fmt.Sprintf("quran:audio:chapter:%d:recitation:%d", chapter, recitationID)
	return s.cached(ctx, cacheKey, func() (json.RawMessage, error) {
		if s.repo == nil {
			return nil, apperror.Wrap(apperror.ErrInternal, fmt.Errorf("quran repository not configured"))
		}

		detail, found, err := s.repo.GetAudioTrackDetail(ctx, recitationID, chapter)
		if err != nil {
			return nil, apperror.Wrap(apperror.ErrInternal, fmt.Errorf("get audio track: %w", err))
		}
		if !found {
			return nil, apperror.WithMessage(apperror.ErrAudioTrackNotFound,
				fmt.Sprintf("audio track not found for recitation %d chapter %d", recitationID, chapter))
		}

		detail.AudioURL = quran.FormatAudioURL(detail.AudioURL)
		detail.Format = "mp3"

		response := ChapterAudioFile{
			AudioTrack:   detail.AudioTrack,
			Duration:     float64(detail.DurationMs) / 1000.0,
			VerseTimings: detail.VerseTimings,
		}

		payload, err := json.Marshal(response)
		if err != nil {
			return nil, apperror.Wrap(apperror.ErrInternal, fmt.Errorf("marshal chapter audio: %w", err))
		}

		return json.RawMessage(payload), nil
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
		if s.repo == nil {
			return nil, apperror.Wrap(apperror.ErrInternal, fmt.Errorf("quran repository not configured"))
		}

		reciter, found, err := s.repo.GetReciterByID(ctx, recitationID)
		if err != nil {
			return nil, apperror.Wrap(apperror.ErrInternal, fmt.Errorf("get reciter: %w", err))
		}
		if !found || !reciter.IsActive {
			return nil, apperror.ErrReciterNotFound
		}
		// Qari full-surah tidak punya berkas per ayat. Tanpa penjagaan ini,
		// defaultAyahAudioURL diam-diam mengembalikan suara qari lain.
		if !reciter.HasAyahAudio {
			return nil, apperror.WithMessage(apperror.ErrAyahAudioNotAvailable,
				fmt.Sprintf("reciter %d has no per-ayah audio", recitationID))
		}

		audioURL := defaultAyahAudioURL(recitationID, surah, verse)
		response := []AyahAudioItem{
			{
				VerseKey: verseKey,
				URL:      audioURL,
				AudioURL: audioURL,
			},
		}

		marshaled, err := json.Marshal(response)
		if err != nil {
			return nil, err
		}

		return json.RawMessage(marshaled), nil
	})
}
