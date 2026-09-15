package usecase_test

import (
	"context"
	"encoding/json"
	"testing"

	"qurafy-services/internal/quran/usecase"
)

func TestRecitations_SuccessAndCache(t *testing.T) {
	cache := &readerCache{values: make(map[string]string)}
	callCount := 0
	client := &mockQuranClient{
		recitationsFn: func(_ context.Context, language string) (json.RawMessage, error) {
			callCount++
			return json.RawMessage(`{"recitations":[{"id":7,"reciter_name":"Mishari Rashid al-Afasy"}]}`), nil
		},
	}

	svc := usecase.New(client, cache, nil)

	for range 2 {
		payload, err := svc.Recitations(context.Background(), "")
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if len(payload) == 0 {
			t.Fatal("expected non-empty payload")
		}
	}

	if callCount != 1 {
		t.Fatalf("expected 1 API call due to cache, got %d", callCount)
	}

	const wantKey = "quran:resources:recitations"
	if len(cache.keys) != 2 || cache.keys[0] != wantKey {
		t.Fatalf("unexpected cache key: %v", cache.keys)
	}
}

func TestChapterRecitation_ValidatesAndCaches(t *testing.T) {
	cache := &readerCache{values: make(map[string]string)}
	callCount := 0
	client := &mockQuranClient{
		chapterRecitationFn: func(_ context.Context, recitationID, chapter int) (json.RawMessage, error) {
			callCount++
			return json.RawMessage(`{"audio_file":{"chapter_id":1,"audio_url":"https://example.com/001.mp3"}}`), nil
		},
	}

	svc := usecase.New(client, cache, nil)

	// Valid call
	for range 2 {
		payload, err := svc.ChapterRecitation(context.Background(), 7, 1)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if len(payload) == 0 {
			t.Fatal("expected non-empty payload")
		}
	}

	if callCount != 1 {
		t.Fatalf("expected 1 API call due to cache, got %d", callCount)
	}

	// Invalid recitation ID
	if _, err := svc.ChapterRecitation(context.Background(), 0, 1); err == nil {
		t.Error("expected error for recitation_id 0, got nil")
	}

	// Invalid chapter
	if _, err := svc.ChapterRecitation(context.Background(), 7, 0); err == nil {
		t.Error("expected error for chapter 0, got nil")
	}
	if _, err := svc.ChapterRecitation(context.Background(), 7, 115); err == nil {
		t.Error("expected error for chapter 115, got nil")
	}
}

func TestAyahRecitation_ValidatesAndCaches(t *testing.T) {
	cache := &readerCache{values: make(map[string]string)}
	callCount := 0
	client := &mockQuranClient{
		ayahRecitationFn: func(_ context.Context, recitationID int, verseKey string) (json.RawMessage, error) {
			callCount++
			return json.RawMessage(`{"audio_files":[{"verse_key":"1:1","url":"001001.mp3"}]}`), nil
		},
	}

	svc := usecase.New(client, cache, nil)

	// Valid call
	for range 2 {
		payload, err := svc.AyahRecitation(context.Background(), 7, "1:1")
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if len(payload) == 0 {
			t.Fatal("expected non-empty payload")
		}
	}

	if callCount != 1 {
		t.Fatalf("expected 1 API call due to cache, got %d", callCount)
	}

	// Invalid verse keys
	if _, err := svc.AyahRecitation(context.Background(), 7, "invalid"); err == nil {
		t.Error("expected error for invalid verse key format")
	}
	if _, err := svc.AyahRecitation(context.Background(), 7, "1:10"); err == nil {
		t.Error("expected error for out of range verse key 1:10")
	}
	if _, err := svc.AyahRecitation(context.Background(), 0, "1:1"); err == nil {
		t.Error("expected error for recitation ID 0")
	}
}
