package usecase_test

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"qurafy-services/internal/quran/entity"
	"qurafy-services/internal/quran/usecase"
	"qurafy-services/pkg/pagination"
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
	}
	svc := usecase.New(repo, cache, nil)

	for range 2 {
		payload, err := svc.VersesByChapter(context.Background(), 2, 2, 20, 7)
		if err != nil {
			t.Fatalf("VersesByChapter() error = %v", err)
		}

		if len(payload) == 0 {
			t.Fatal("VersesByChapter() returned an empty payload")
		}

		var parsed struct {
			Verses []struct {
				VerseKey       string `json:"verseKey"`
				VerseNumber    int    `json:"verseNumber"`
				PageNumber     int    `json:"pageNumber"`
				JuzNumber      int    `json:"juzNumber"`
				TextUthmani    string `json:"textUthmani"`
				QpcUthmaniHafs string `json:"qpcUthmaniHafs"`
				Translations   []struct {
					ResourceId int    `json:"resourceId"`
					Text       string `json:"text"`
				} `json:"translations"`
				Audio struct {
					URL      string `json:"url"`
					AudioURL string `json:"audioUrl"`
				} `json:"audio"`
			} `json:"verses"`
			Pagination pagination.Meta `json:"pagination"`
		}
		if err := json.Unmarshal(payload, &parsed); err != nil {
			t.Fatalf("failed to unmarshal verses payload: %v", err)
		}

		if parsed.Pagination.TotalItems != 25 {
			t.Errorf("totalItems = %d, want 25", parsed.Pagination.TotalItems)
		}
		if parsed.Pagination.TotalPages != 2 {
			t.Errorf("totalPages = %d, want 2", parsed.Pagination.TotalPages)
		}
		if parsed.Pagination.Page != 2 {
			t.Errorf("page = %d, want 2", parsed.Pagination.Page)
		}
		if parsed.Pagination.Limit != 20 {
			t.Errorf("limit = %d, want 20", parsed.Pagination.Limit)
		}
		if parsed.Pagination.HasNextPage {
			t.Errorf("hasNextPage = %v, want false", parsed.Pagination.HasNextPage)
		}
		if len(parsed.Verses) != 5 {
			t.Errorf("page 2 count = %d, want 5", len(parsed.Verses))
		}
		if len(parsed.Verses) > 0 {
			v := parsed.Verses[0]
			if v.PageNumber != 2 || v.JuzNumber != 1 || v.TextUthmani != "الم" || v.QpcUthmaniHafs != "الم" {
				t.Errorf("verse fields mismatch: %+v", v)
			}
			if len(v.Translations) == 0 || v.Translations[0].ResourceId != 33 {
				t.Errorf("translation resourceId mismatch: %+v", v.Translations)
			}
		}
	}

	const wantKey = "quran:chapter:2:page:2:per_page:20:audio:7"
	if repoCallCount != 1 {
		t.Fatalf("Repo calls = %d, want 1", repoCallCount)
	}

	if len(cache.keys) != 2 || cache.keys[0] != wantKey || cache.keys[1] != wantKey {
		t.Fatalf("cache keys = %v, want repeated %q", cache.keys, wantKey)
	}
}

func TestVersesByChapter_RejectsInvalidPagination(t *testing.T) {
	svc := usecase.New(nil, nil, nil)

	if _, err := svc.VersesByChapter(context.Background(), 2, 0, 20, 7); err == nil {
		t.Fatal("expected invalid page error")
	}

	if _, err := svc.VersesByChapter(context.Background(), 2, 1, 51, 7); err == nil {
		t.Fatal("expected invalid per_page error")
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
		getSurahAudioTimingFn: func(_ context.Context, reciterID, surahID int) (entity.SurahAudioTiming, bool, error) {
			return entity.SurahAudioTiming{
				ID:           1,
				ReciterID:    reciterID,
				SurahID:      surahID,
				AudioURL:     "https://example.com/001.mp3",
				DurationMs:   6000,
				VerseTimings: json.RawMessage(`[{"verse_key":"1:1","timestamp_from":100,"timestamp_to":600,"segments":[[1,100,300],[2,300,600]]}]`),
			}, true, nil
		},
	}

	svc := usecase.New(repo, cache, nil)
	payload, err := svc.VersesByChapter(context.Background(), 1, 1, 20, 7)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	var parsed struct {
		Verses []struct {
			VerseKey string `json:"verseKey"`
			Audio    struct {
				AudioURL string  `json:"audioUrl"`
				Segments [][]any `json:"segments"`
			} `json:"audio"`
		} `json:"verses"`
	}

	if err := json.Unmarshal(payload, &parsed); err != nil {
		t.Fatalf("failed to unmarshal: %v", err)
	}

	if len(parsed.Verses) != 1 {
		t.Fatalf("expected 1 verse, got %d", len(parsed.Verses))
	}

	v := parsed.Verses[0]
	if len(v.Audio.Segments) != 2 {
		t.Fatalf("expected 2 segments, got %d", len(v.Audio.Segments))
	}

	// Cek offset relatif (100-100 = 0, 300-100 = 200)
	seg1 := v.Audio.Segments[0]
	if seg1[1] != float64(0) || seg1[2] != float64(200) {
		t.Errorf("expected relative segment [1, 0, 200], got %+v", seg1)
	}
}
