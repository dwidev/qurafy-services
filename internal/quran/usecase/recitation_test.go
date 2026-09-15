package usecase_test

import (
	"context"
	"encoding/json"
	"testing"

	"qurafy-services/internal/quran/usecase"
)

func TestRecitations_SuccessAndCacheWithSampleAudio(t *testing.T) {
	cache := &readerCache{values: make(map[string]string)}
	callCount := 0
	client := &mockQuranClient{
		recitationsFn: func(_ context.Context, language string) (json.RawMessage, error) {
			callCount++
			return json.RawMessage(`{"recitations":[{"id":7,"reciter_name":"Mishari Rashid al-Afasy"},{"id":8,"reciter_name":"Mahmoud Khalil Al-Husary"}]}`), nil
		},
		ayahRecitationFn: func(_ context.Context, recitationID int, verseKey string) (json.RawMessage, error) {
			if recitationID == 7 {
				return json.RawMessage(`{"audio_files":[{"verse_key":"1:1","url":"Alafasy/mp3/001001.mp3"}]}`), nil
			}
			return json.RawMessage(`{"audio_files":[{"verse_key":"1:1","url":"//mirrors.quranicaudio.com/everyayah/Husary_64kbps/001001.mp3"}]}`), nil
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

		var parsed struct {
			Recitations []struct {
				ID             int    `json:"id"`
				ReciterName    string `json:"reciterName"`
				SampleAudioURL string `json:"sampleAudioUrl"`
			} `json:"recitations"`
		}
		if err := json.Unmarshal(payload, &parsed); err != nil {
			t.Fatalf("failed to unmarshal recitations payload: %v", err)
		}

		if len(parsed.Recitations) != 2 {
			t.Fatalf("expected 2 recitations in payload, got %d", len(parsed.Recitations))
		}

		wantURL1 := "https://verses.quran.com/Alafasy/mp3/001001.mp3"
		if parsed.Recitations[0].SampleAudioURL != wantURL1 {
			t.Errorf("sampleAudioUrl[0] = %q, want %q", parsed.Recitations[0].SampleAudioURL, wantURL1)
		}

		wantURL2 := "https://mirrors.quranicaudio.com/everyayah/Husary_64kbps/001001.mp3"
		if parsed.Recitations[1].SampleAudioURL != wantURL2 {
			t.Errorf("sampleAudioUrl[1] = %q, want %q", parsed.Recitations[1].SampleAudioURL, wantURL2)
		}
	}

	if callCount != 1 {
		t.Fatalf("expected 1 API call due to cache, got %d", callCount)
	}

	const wantKey = "quran:resources:recitations"
	if len(cache.keys) < 2 || cache.keys[0] != wantKey || cache.keys[len(cache.keys)-1] != wantKey {
		t.Fatalf("unexpected cache keys: %v", cache.keys)
	}
}

func TestChapterRecitation_ValidatesAndCaches(t *testing.T) {
	cache := &readerCache{values: make(map[string]string)}
	callCount := 0
	client := &mockQuranClient{
		chapterRecitationFn: func(_ context.Context, recitationID, chapter int) (json.RawMessage, error) {
			callCount++
			return json.RawMessage(`{"audio_file":{"chapter_id":1,"audio_url":"//mirrors.quranicaudio.com/001.mp3"}}`), nil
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

		var parsed struct {
			AudioFile struct {
				ChapterID int    `json:"chapterId"`
				AudioURL  string `json:"audioUrl"`
			} `json:"audioFile"`
		}
		if err := json.Unmarshal(payload, &parsed); err != nil {
			t.Fatalf("failed to unmarshal chapter recitation: %v", err)
		}
		if parsed.AudioFile.ChapterID != 1 || parsed.AudioFile.AudioURL != "https://mirrors.quranicaudio.com/001.mp3" {
			t.Errorf("unexpected parsed audioFile: %+v", parsed.AudioFile)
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
			return json.RawMessage(`{"audio_files":[{"verse_key":"1:1","url":"//mirrors.quranicaudio.com/everyayah/Husary_64kbps/001001.mp3"}]}`), nil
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

		var parsed struct {
			AudioFiles []struct {
				VerseKey string `json:"verseKey"`
				URL      string `json:"url"`
				AudioURL string `json:"audioUrl"`
			} `json:"audioFiles"`
		}
		if err := json.Unmarshal(payload, &parsed); err != nil {
			t.Fatalf("failed to unmarshal ayah recitation: %v", err)
		}
		if len(parsed.AudioFiles) != 1 || parsed.AudioFiles[0].VerseKey != "1:1" || parsed.AudioFiles[0].AudioURL != "https://mirrors.quranicaudio.com/everyayah/Husary_64kbps/001001.mp3" {
			t.Errorf("unexpected parsed audioFiles: %+v", parsed.AudioFiles)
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
