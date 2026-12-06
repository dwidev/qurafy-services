package usecase_test

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"qurafy-services/internal/quran/cacheversion"
	"qurafy-services/internal/quran/entity"
	"qurafy-services/internal/quran/usecase"
)

type readerCache struct {
	values map[string]string
	keys   []string
}

func (c *readerCache) Ping(context.Context) error {
	return nil
}

func (c *readerCache) Get(_ context.Context, key string) (string, bool, error) {
	c.keys = append(c.keys, key)
	value, found := c.values[key]
	return value, found, nil
}

func (c *readerCache) Set(_ context.Context, key string, value any, _ time.Duration) error {
	stringValue, ok := value.(string)
	if !ok {
		return nil
	}

	c.values[key] = stringValue
	return nil
}

func (c *readerCache) Exists(_ context.Context, key string) (bool, error) {
	_, found := c.values[key]
	return found, nil
}

func (c *readerCache) Incr(context.Context, string, time.Duration) (int64, error) {
	return 0, nil
}

func TestVersesByChapter_FromRepositoryWithPaginationAndCache(t *testing.T) {
	cache := &readerCache{values: make(map[string]string)}
	repoCallCount := 0
	repo := &mockQuranRepository{
		listVersesBySurahFn: func(_ context.Context, surahID int) ([]entity.Verse, error) {
			repoCallCount++
			verses := make([]entity.Verse, 25)
			for i := 1; i <= 25; i++ {
				verses[i-1] = entity.Verse{
					ID:            i,
					SurahID:       surahID,
					VerseNumber:   i,
					VerseKey:      "2:1",
					JuzNumber:     1,
					PageNumber:    2,
					TextUthmani:   "الم",
					TranslationId: "Alif Lam Mim",
					TranslationEn: "Alif Lam Mim",
				}
			}
			return verses, nil
		},
		listTranslationResourcesFn: func(context.Context) ([]entity.TranslationResource, error) {
			return []entity.TranslationResource{
				{ResourceID: 33, Author: "Kementerian Agama RI", Attribution: "Terjemahan Kemenag"},
				{ResourceID: 20, Author: "Saheeh International", Attribution: "Saheeh International"},
			}, nil
		},
	}
	svc := usecase.New(repo, cache, nil)

	for range 2 {
		payload, meta, err := svc.VersesByChapter(context.Background(), 2, 2, 20, 7)
		if err != nil {
			t.Fatalf("VersesByChapter() error = %v", err)
		}

		if len(payload) == 0 {
			t.Fatal("VersesByChapter() returned an empty payload")
		}

		var verses []struct {
			VerseKey       string `json:"verseKey"`
			VerseNumber    int    `json:"verseNumber"`
			PageNumber     int    `json:"pageNumber"`
			JuzNumber      int    `json:"juzNumber"`
			TextUthmani    string `json:"textUthmani"`
			QpcUthmaniHafs string `json:"qpcUthmaniHafs"`
			Translations   []struct {
				ResourceId  int    `json:"resourceId"`
				Language    string `json:"language"`
				Name        string `json:"name"`
				Author      string `json:"author"`
				Attribution string `json:"attribution"`
				Text        string `json:"text"`
			} `json:"translations"`
			Audio struct {
				URL      string `json:"url"`
				AudioURL string `json:"audioUrl"`
			} `json:"audio"`
		}
		if err := json.Unmarshal(payload, &verses); err != nil {
			t.Fatalf("failed to unmarshal verses payload: %v", err)
		}

		if meta.TotalItems != 25 {
			t.Errorf("totalItems = %d, want 25", meta.TotalItems)
		}
		if meta.TotalPages != 2 {
			t.Errorf("totalPages = %d, want 2", meta.TotalPages)
		}
		if meta.Page != 2 {
			t.Errorf("page = %d, want 2", meta.Page)
		}
		if meta.Limit != 20 {
			t.Errorf("limit = %d, want 20", meta.Limit)
		}
		if meta.HasNextPage {
			t.Errorf("hasNextPage = %v, want false", meta.HasNextPage)
		}
		if len(verses) != 5 {
			t.Errorf("page 2 count = %d, want 5", len(verses))
		}
		if len(verses) > 0 {
			v := verses[0]
			if v.PageNumber != 2 || v.JuzNumber != 1 || v.TextUthmani != "الم" || v.QpcUthmaniHafs != "الم" {
				t.Errorf("verse fields mismatch: %+v", v)
			}
			if len(v.Translations) != 2 {
				t.Fatalf("translations = %+v, want 2", v.Translations)
			}
			if v.Translations[0].ResourceId != 33 || v.Translations[0].Language != "id" {
				t.Errorf("translation mismatch: %+v", v.Translations)
			}
			if v.Translations[0].Author != "Kementerian Agama RI" || v.Translations[0].Attribution != "Terjemahan Kemenag" {
				t.Errorf("resource 33 attribution = %+v", v.Translations[0])
			}
			if v.Translations[1].Author != "Saheeh International" || v.Translations[1].Attribution != "Saheeh International" {
				t.Errorf("resource 20 attribution = %+v", v.Translations[1])
			}
		}
	}

	const versionKey = cacheversion.Key
	const wantKey = "quran:v0:chapter:2:page:2:per_page:20:audio:7"
	if repoCallCount != 1 {
		t.Fatalf("Repo calls = %d, want 1", repoCallCount)
	}

	want := []string{versionKey, wantKey, versionKey, wantKey}
	if len(cache.keys) != len(want) {
		t.Fatalf("cache keys = %v, want %v", cache.keys, want)
	}

	for i := range want {
		if cache.keys[i] != want[i] {
			t.Fatalf("cache keys = %v, want %v", cache.keys, want)
		}
	}
}

func TestVersesByChapter_RejectsInvalidPagination(t *testing.T) {
	svc := usecase.New(nil, nil, nil)

	if _, _, err := svc.VersesByChapter(context.Background(), 2, 0, 20, 7); err == nil {
		t.Fatal("expected invalid page error")
	}

	if _, _, err := svc.VersesByChapter(context.Background(), 2, 1, 51, 7); err == nil {
		t.Fatal("expected invalid per_page error")
	}
}

// TestVersesByJuz_ExposesBismillahMarker pins the cross-surah contract: a juz
// list spans several surahs, so the client needs to know which verse opens a
// surah that carries a bismillah header.
func TestVersesByJuz_ExposesBismillahMarker(t *testing.T) {
	cache := &readerCache{values: make(map[string]string)}
	repo := &mockQuranRepository{
		listVersesByJuzFn: func(_ context.Context, _ int) ([]entity.Verse, error) {
			return []entity.Verse{
				// Last verse of Al-Fatihah (surah 1) - never a bismillah header.
				{ID: 7, SurahID: 1, VerseNumber: 7, VerseKey: "1:7", BismillahPre: false},
				// First verse of Al-Baqarah (surah 2) - opens with a bismillah.
				{ID: 8, SurahID: 2, VerseNumber: 1, VerseKey: "2:1", BismillahPre: true},
				// Later verse of Al-Baqarah - not a header.
				{ID: 9, SurahID: 2, VerseNumber: 2, VerseKey: "2:2", BismillahPre: false},
			}, nil
		},
	}

	svc := usecase.New(repo, cache, nil)
	payload, err := svc.VersesByJuz(context.Background(), 1, 7)
	if err != nil {
		t.Fatalf("VersesByJuz() error = %v", err)
	}

	var verses []struct {
		VerseKey     string `json:"verseKey"`
		BismillahPre bool   `json:"bismillahPre"`
	}
	if err := json.Unmarshal(payload, &verses); err != nil {
		t.Fatalf("failed to unmarshal verses payload: %v", err)
	}

	if len(verses) != 3 {
		t.Fatalf("verse count = %d, want 3", len(verses))
	}

	want := map[string]bool{"1:7": false, "2:1": true, "2:2": false}
	for _, v := range verses {
		if v.BismillahPre != want[v.VerseKey] {
			t.Errorf("verse %s bismillahPre = %v, want %v", v.VerseKey, v.BismillahPre, want[v.VerseKey])
		}
	}
}

func TestVersesByChapter_WithAudioSegments(t *testing.T) {
	cache := &readerCache{values: make(map[string]string)}
	repo := &mockQuranRepository{
		listVersesBySurahFn: func(_ context.Context, surahID int) ([]entity.Verse, error) {
			return []entity.Verse{
				{
					ID:            1,
					SurahID:       1,
					VerseNumber:   1,
					VerseKey:      "1:1",
					JuzNumber:     1,
					PageNumber:    1,
					TextUthmani:   "بِسْمِ اللَّهِ الرَّحْمَٰنِ الرَّحِيمِ",
					TranslationId: "Dengan nama Allah",
					TranslationEn: "In the name of Allah",
				},
			}, nil
		},
		getAudioTrackDetailFn: func(_ context.Context, reciterID, surahID int) (entity.AudioTrackDetail, bool, error) {
			return entity.AudioTrackDetail{
				AudioTrack: entity.AudioTrack{
					RecitationID: reciterID,
					ChapterID:    surahID,
					AudioURL:     "https://example.com/001.mp3",
					DurationMs:   6000,
				},
				VerseTimings: json.RawMessage(`[{"verseKey":"1:1","timestampFrom":100,"timestampTo":600,"segments":[[1,100,300],[2,300,600]]}]`),
			}, true, nil
		},
	}

	svc := usecase.New(repo, cache, nil)
	payload, _, err := svc.VersesByChapter(context.Background(), 1, 1, 20, 7)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	var verses []struct {
		VerseKey string `json:"verseKey"`
		Audio    struct {
			AudioURL string  `json:"audioUrl"`
			Segments [][]any `json:"segments"`
		} `json:"audio"`
	}

	if err := json.Unmarshal(payload, &verses); err != nil {
		t.Fatalf("failed to unmarshal: %v", err)
	}

	if len(verses) != 1 {
		t.Fatalf("expected 1 verse, got %d", len(verses))
	}

	v := verses[0]
	if len(v.Audio.Segments) != 2 {
		t.Fatalf("expected 2 segments, got %d", len(v.Audio.Segments))
	}

	// Cek offset relatif (100-100 = 0, 300-100 = 200)
	seg1 := v.Audio.Segments[0]
	if seg1[1] != float64(0) || seg1[2] != float64(200) {
		t.Errorf("expected relative segment [1, 0, 200], got %+v", seg1)
	}
}

func (c *readerCache) Del(_ context.Context, keys ...string) error {
	for _, k := range keys {
		delete(c.values, k)
	}
	return nil
}

func (c *readerCache) DelPattern(_ context.Context, _ string) error {
	return nil
}

// The rebuild version is part of every quran cache key, so a bump after sync
// makes the next read miss exactly once instead of waiting for the TTL.
func TestVersesByChapter_CacheKeyCarriesTheContentVersion(t *testing.T) {
	cache := &readerCache{values: map[string]string{cacheversion.Key: "7"}}
	repo := &mockQuranRepository{
		listVersesBySurahFn: func(context.Context, int) ([]entity.Verse, error) {
			return []entity.Verse{}, nil
		},
	}

	svc := usecase.New(repo, cache, nil)
	if _, _, err := svc.VersesByChapter(context.Background(), 2, 1, 20, 7); err != nil {
		t.Fatalf("VersesByChapter: %v", err)
	}

	for _, key := range cache.keys {
		if strings.HasPrefix(key, "quran:v7:chapter:") {
			return
		}
	}

	t.Fatalf("no cache key carried the version: %v", cache.keys)
}
