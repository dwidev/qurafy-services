package usecase_test

import (
	"context"
	"encoding/json"
	"testing"

	"qurafy-services/internal/quran/entity"
	"qurafy-services/internal/quran/usecase"
)

func TestRecitations_FromRepositoryWithCache(t *testing.T) {
	cache := &readerCache{values: make(map[string]string)}
	repoCallCount := 0
	repo := &mockQuranRepository{
		listActiveRecitersFn: func(ctx context.Context) ([]entity.Reciter, error) {
			repoCallCount++
			return []entity.Reciter{
				{ID: 7, Name: "Mishari Rashid al-Afasy", Style: "Murattal", SampleAudioURL: "https://verses.quran.com/Alafasy/mp3/001001.mp3"},
				{ID: 6, Name: "Mahmoud Khalil Al-Husary", Style: "Murattal", SampleAudioURL: "https://verses.quran.com/Husary/mp3/001001.mp3"},
			}, nil
		},
	}

	svc := usecase.New(repo, nil, cache, nil)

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
			t.Errorf("expected sampleAudioUrl %q, got %q", wantURL1, parsed.Recitations[0].SampleAudioURL)
		}
	}

	if repoCallCount != 1 {
		t.Fatalf("expected 1 repo call due to caching, got %d", repoCallCount)
	}
}

func TestChapterRecitation_FromRepository(t *testing.T) {
	repo := &mockQuranRepository{
		getSurahAudioTimingFn: func(ctx context.Context, reciterID, surahID int) (entity.SurahAudioTiming, bool, error) {
			return entity.SurahAudioTiming{
				ID:           1,
				ReciterID:    reciterID,
				SurahID:      surahID,
				AudioURL:     "https://download.quranicaudio.com/quran/mishaari_raashid_al_3afaasee/001.mp3",
				DurationMs:   60000,
				VerseTimings: json.RawMessage(`[]`),
			}, true, nil
		},
	}

	svc := usecase.New(repo, nil, nil, nil)
	payload, err := svc.ChapterRecitation(context.Background(), 7, 1)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	var parsed usecase.ChapterAudioResponse
	if err := json.Unmarshal(payload, &parsed); err != nil {
		t.Fatalf("unmarshal error: %v", err)
	}

	if parsed.AudioFile.ChapterID != 1 {
		t.Errorf("expected chapterId 1, got %d", parsed.AudioFile.ChapterID)
	}
	if parsed.AudioFile.Duration != 60.0 {
		t.Errorf("expected duration 60.0, got %f", parsed.AudioFile.Duration)
	}
}

func TestAyahRecitation_Success(t *testing.T) {
	svc := usecase.New(nil, nil, nil, nil)
	payload, err := svc.AyahRecitation(context.Background(), 7, "1:1")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	var parsed usecase.AyahAudioResponse
	if err := json.Unmarshal(payload, &parsed); err != nil {
		t.Fatalf("unmarshal error: %v", err)
	}

	if len(parsed.AudioFiles) != 1 {
		t.Fatalf("expected 1 audio file, got %d", len(parsed.AudioFiles))
	}
	if parsed.AudioFiles[0].VerseKey != "1:1" {
		t.Errorf("expected verseKey '1:1', got %s", parsed.AudioFiles[0].VerseKey)
	}
}
