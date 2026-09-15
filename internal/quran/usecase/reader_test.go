package usecase_test

import (
	"context"
	"encoding/json"
	"testing"
	"time"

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

func TestVersesByChapter_CachesEachPageSeparately(t *testing.T) {
	cache := &readerCache{values: make(map[string]string)}
	callCount := 0
	client := &mockQuranClient{
		versesByChapterFn: func(_ context.Context, chapter, page, perPage, audioRecitationID int) (json.RawMessage, error) {
			callCount++
			if chapter != 2 || page != 2 || perPage != 20 || audioRecitationID != 7 {
				t.Fatalf("unexpected Quran API request: chapter=%d page=%d perPage=%d audio=%d", chapter, page, perPage, audioRecitationID)
			}

			return json.RawMessage(`{"verses":[{"verse_key":"2:21","audio":{"url":"//mirrors.quranicaudio.com/everyayah/Husary_64kbps/001002.mp3"}}],"pagination":{"current_page":2,"per_page":20}}`), nil
		},
	}
	svc := usecase.New(client, cache, nil)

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
		}
		if err := json.Unmarshal(payload, &parsed); err != nil {
			t.Fatalf("failed to unmarshal verses payload: %v", err)
		}

		wantURL := "https://mirrors.quranicaudio.com/everyayah/Husary_64kbps/001002.mp3"
		if parsed.Verses[0].Audio.URL != wantURL {
			t.Errorf("audio.url = %q, want %q", parsed.Verses[0].Audio.URL, wantURL)
		}
		if parsed.Verses[0].Audio.AudioURL != wantURL {
			t.Errorf("audio.audioUrl = %q, want %q", parsed.Verses[0].Audio.AudioURL, wantURL)
		}
	}

	const wantKey = "quran:chapter:2:page:2:per_page:20:audio:7"
	if callCount != 1 {
		t.Fatalf("Quran API calls = %d, want 1", callCount)
	}

	if len(cache.keys) != 2 || cache.keys[0] != wantKey || cache.keys[1] != wantKey {
		t.Fatalf("cache keys = %v, want repeated %q", cache.keys, wantKey)
	}
}

func TestVersesByChapter_RejectsInvalidPagination(t *testing.T) {
	svc := usecase.New(&mockQuranClient{}, nil, nil)

	if _, err := svc.VersesByChapter(context.Background(), 2, 0, 20, 7); err == nil {
		t.Fatal("expected invalid page error")
	}

	if _, err := svc.VersesByChapter(context.Background(), 2, 1, 51, 7); err == nil {
		t.Fatal("expected invalid per_page error")
	}
}
