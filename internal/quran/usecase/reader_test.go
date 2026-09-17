package usecase_test

import (
	"context"
	"encoding/json"
	"testing"
	"time"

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
	}
	svc := usecase.New(repo, nil, cache, nil)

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
				VerseKey string `json:"verse_key"`
				Audio    struct {
					URL      string `json:"url"`
					AudioURL string `json:"audioUrl"`
				} `json:"audio"`
			} `json:"verses"`
			Pagination struct {
				CurrentPage  int `json:"current_page"`
				PerPage      int `json:"per_page"`
				TotalRecords int `json:"total_records"`
				TotalPages   int `json:"total_pages"`
			} `json:"pagination"`
		}
		if err := json.Unmarshal(payload, &parsed); err != nil {
			t.Fatalf("failed to unmarshal verses payload: %v", err)
		}

		if parsed.Pagination.TotalRecords != 25 {
			t.Errorf("total_records = %d, want 25", parsed.Pagination.TotalRecords)
		}
		if len(parsed.Verses) != 5 {
			t.Errorf("page 2 count = %d, want 5", len(parsed.Verses))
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
	svc := usecase.New(nil, nil, nil, nil)

	if _, err := svc.VersesByChapter(context.Background(), 2, 0, 20, 7); err == nil {
		t.Fatal("expected invalid page error")
	}

	if _, err := svc.VersesByChapter(context.Background(), 2, 1, 51, 7); err == nil {
		t.Fatal("expected invalid per_page error")
	}
}
