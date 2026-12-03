package usecase

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"time"

	"qurafy-services/internal/quran/cacheversion"
	"qurafy-services/internal/quran/entity"
	"qurafy-services/pkg/apperror"
	"qurafy-services/pkg/quran"
)

const (
	mushafTotalPages   = 604
	mushafPageCacheTTL = 7 * 24 * time.Hour
)

// MushafVerseTranslation adalah satu terjemahan ayat, bentuknya sama dengan
// translations[] di verse list.
type MushafVerseTranslation struct {
	ResourceID  int    `json:"resourceId"`
	Language    string `json:"language"`
	Name        string `json:"name"`
	Author      string `json:"author"`
	Attribution string `json:"attribution"`
	Text        string `json:"text"`
}

// MushafVerseAudio adalah audio satu ayat pada halaman mushaf. Bentuknya sama
// dengan audio di verse list: segments adalah [wordPosition, startMs, endMs]
// relatif terhadap awal audio AYAT itu, bukan awal surah.
type MushafVerseAudio struct {
	URL      string  `json:"url"`
	AudioURL string  `json:"audioUrl"`
	Segments [][]any `json:"segments"`
}

// MushafVerse adalah satu ayat yang punya kata di halaman ini, lengkap dengan
// terjemahan dan audio per ayat.
type MushafVerse struct {
	VerseKey     string                   `json:"verseKey"`
	Translations []MushafVerseTranslation `json:"translations"`
	Audio        MushafVerseAudio         `json:"audio"`
}

// MushafPageResponse adalah bentuk response untuk GET /api/v1/quran/pages/{page}.
// Lines dan SurahsOnPage diteruskan apa adanya dari JSONB database.
type MushafPageResponse struct {
	PageNumber   int             `json:"pageNumber"`
	TotalPages   int             `json:"totalPages"`
	JuzNumber    int             `json:"juzNumber"`
	SurahsOnPage json.RawMessage `json:"surahsOnPage"`
	Lines        json.RawMessage `json:"lines"`
	Verses       []MushafVerse   `json:"verses"`
}

// MushafPage mengambil satu halaman mushaf Madinah (15 baris) berdasarkan
// nomor halaman. Data di-cache di Redis selama 7 hari; cache miss fallback ke
// database (query < 0,1ms berkat pra-kompilasi JSONB).
//
// Hasilnya json.RawMessage supaya cache bisa mengembalikan bytes apa adanya
// tanpa marshal/unmarshal ulang, sama seperti Chapters.
func (s *Service) MushafPage(ctx context.Context, page, audioRecitationID int) (json.RawMessage, error) {
	if page < 1 || page > mushafTotalPages {
		return nil, apperror.WithMessage(apperror.ErrInvalidRequest,
			fmt.Sprintf("page must be between 1 and %d", mushafTotalPages))
	}

	if audioRecitationID <= 0 {
		audioRecitationID = quran.DefaultRecitationID
	}

	if s.repo == nil {
		return nil, fmt.Errorf("quran repository not configured")
	}

	version := cacheversion.Current(ctx, s.cache)
	cacheKey := fmt.Sprintf("quran:v%s:mushaf:page:%d:audio:%d", version, page, audioRecitationID)

	// Cache-aside: data mushaf statis (hanya berubah saat Content Sync
	// rebuild), sehingga TTL 7 hari aman.
	return s.cachedWithTTL(ctx, cacheKey, mushafPageCacheTTL, func() (json.RawMessage, error) {
		mp, found, err := s.repo.GetMushafPage(ctx, page)
		if err != nil {
			return nil, fmt.Errorf("get mushaf page: %w", err)
		}
		if !found {
			return nil, apperror.New("MUSHAF_PAGE_NOT_FOUND",
				fmt.Sprintf("mushaf page %d not found", page), 404)
		}

		verses, err := s.mushafVerses(ctx, mp.Lines, audioRecitationID)
		if err != nil {
			return nil, err
		}

		return json.Marshal(MushafPageResponse{
			PageNumber:   mp.PageNumber,
			TotalPages:   mushafTotalPages,
			JuzNumber:    mp.JuzNumber,
			SurahsOnPage: mp.SurahsOnPage,
			Lines:        mp.Lines,
			Verses:       verses,
		})
	})
}

type mushafPageWord struct {
	VerseKey string `json:"verseKey"`
	SurahID  int    `json:"surahId"`
}

type mushafPageLine struct {
	Words []mushafPageWord `json:"words"`
}

// mushafVerses merakit satu entri per ayat yang punya kata di halaman ini,
// urut sesuai kemunculan di lines. Timing surah diambil sekali per surah
// (halaman bisa mencakup sampai tiga surah), terjemahan seluruh ayat diambil
// dalam satu query.
//
// Ayat tanpa timing tetap disertakan dengan segments kosong: menghilangkannya
// akan memutus urutan putar di mobile.
func (s *Service) mushafVerses(ctx context.Context, lines json.RawMessage, recitationID int) ([]MushafVerse, error) {
	var parsed []mushafPageLine
	if err := json.Unmarshal(lines, &parsed); err != nil {
		return nil, nil
	}

	type verseRef struct {
		verseKey    string
		surahID     int
		verseNumber int
	}

	seen := make(map[string]struct{})
	refs := make([]verseRef, 0, len(parsed))
	keys := make([]string, 0, len(parsed))

	for _, line := range parsed {
		for _, word := range line.Words {
			if word.VerseKey == "" {
				continue
			}

			if _, duplicate := seen[word.VerseKey]; duplicate {
				continue
			}
			seen[word.VerseKey] = struct{}{}

			verseNumber, ok := verseNumberFromKey(word.VerseKey)
			if !ok {
				continue
			}

			refs = append(refs, verseRef{word.VerseKey, word.SurahID, verseNumber})
			keys = append(keys, word.VerseKey)
		}
	}

	if len(refs) == 0 {
		return []MushafVerse{}, nil
	}

	rows, err := s.repo.ListVerseTranslationsByKeys(ctx, keys)
	if err != nil {
		return nil, fmt.Errorf("list verse translations: %w", err)
	}

	translations := make(map[string]map[int]string, len(rows))
	for _, row := range rows {
		if translations[row.VerseKey] == nil {
			translations[row.VerseKey] = make(map[int]string, 2)
		}
		translations[row.VerseKey][row.ResourceID] = row.Text
	}

	timingCache := make(map[int]map[string][][]any)
	resources := s.translationResources(ctx)
	verses := make([]MushafVerse, len(refs))

	for i, ref := range refs {
		timing, loaded := timingCache[ref.surahID]
		if !loaded {
			timing = s.getSurahTimingMap(ctx, recitationID, ref.surahID)
			timingCache[ref.surahID] = timing
		}

		segments := timing[ref.verseKey]
		if segments == nil {
			segments = [][]any{}
		}

		audioURL := defaultAyahAudioURL(recitationID, ref.surahID, ref.verseNumber)
		texts := translations[ref.verseKey]

		verses[i] = MushafVerse{
			VerseKey: ref.verseKey,
			Translations: []MushafVerseTranslation{
				mushafTranslation(33, "id", "Kemenag RI", texts[33], resources),
				mushafTranslation(20, "en", "Saheeh International", texts[20], resources),
			},
			Audio: MushafVerseAudio{
				URL:      audioURL,
				AudioURL: audioURL,
				Segments: segments,
			},
		}
	}

	return verses, nil
}

func verseNumberFromKey(key string) (int, bool) {
	index := strings.LastIndex(key, ":")
	if index < 0 {
		return 0, false
	}

	number, err := strconv.Atoi(key[index+1:])
	if err != nil || number < 1 {
		return 0, false
	}

	return number, true
}

// mushafTranslation builds one translations[] item with the attribution columns
// from quran.translation_resources. Empty columns stay empty strings.
func mushafTranslation(resourceID int, language, name, text string, resources map[int]entity.TranslationResource) MushafVerseTranslation {
	author := ""
	attribution := ""

	if resource, ok := resources[resourceID]; ok {
		author = resource.Author
		attribution = resource.Attribution
	}

	return MushafVerseTranslation{
		ResourceID:  resourceID,
		Language:    language,
		Name:        name,
		Author:      author,
		Attribution: attribution,
		Text:        text,
	}
}
