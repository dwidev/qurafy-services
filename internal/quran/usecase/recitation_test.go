package usecase_test

import (
	"context"
	"encoding/json"
	"testing"

	"qurafy-services/internal/quran/entity"
	"qurafy-services/internal/quran/repository"
	"qurafy-services/internal/quran/usecase"
	"qurafy-services/pkg/apperror"
)

func TestRecitations_FromRepositoryWithCache(t *testing.T) {
	cache := &readerCache{values: make(map[string]string)}
	repoCallCount := 0
	repo := &mockQuranRepository{
		listActiveRecitersFn: func(ctx context.Context, _ repository.ReciterFilter) ([]entity.Reciter, error) {
			repoCallCount++
			return []entity.Reciter{
				{ID: 7, Name: "Mishari Rashid al-Afasy", Style: "Murattal", SampleAudioURL: "https://verses.quran.com/Alafasy/mp3/001001.mp3"},
				{ID: 6, Name: "Mahmoud Khalil Al-Husary", Style: "Murattal", SampleAudioURL: "https://verses.quran.com/Husary/mp3/001001.mp3"},
			}, nil
		},
	}

	svc := usecase.New(repo, cache, nil)

	for range 2 {
		payload, err := svc.Recitations(context.Background(), usecase.ReciterFilter{})
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if len(payload) == 0 {
			t.Fatal("expected non-empty payload")
		}

		var parsed []struct {
			ID             int    `json:"id"`
			ReciterName    string `json:"reciterName"`
			SampleAudioURL string `json:"sampleAudioUrl"`
		}
		if err := json.Unmarshal(payload, &parsed); err != nil {
			t.Fatalf("failed to unmarshal recitations payload: %v", err)
		}

		if len(parsed) != 2 {
			t.Fatalf("expected 2 recitations in payload, got %d", len(parsed))
		}

		wantURL1 := "https://verses.quran.com/Alafasy/mp3/001001.mp3"
		if parsed[0].SampleAudioURL != wantURL1 {
			t.Errorf("expected sampleAudioUrl %q, got %q", wantURL1, parsed[0].SampleAudioURL)
		}
	}

	if repoCallCount != 1 {
		t.Fatalf("expected 1 repo call due to caching, got %d", repoCallCount)
	}
}

func TestChapterRecitation_FromRepository(t *testing.T) {
	repo := &mockQuranRepository{
		getAudioTrackDetailFn: func(ctx context.Context, reciterID, surahID int) (entity.AudioTrackDetail, bool, error) {
			return entity.AudioTrackDetail{
				AudioTrack: entity.AudioTrack{
					RecitationID: reciterID,
					ChapterID:    surahID,
					AudioURL:     "https://download.quranicaudio.com/quran/mishaari_raashid_al_3afaasee/001.mp3",
					DurationMs:   60000,
				},
				VerseTimings: json.RawMessage(`[]`),
			}, true, nil
		},
	}

	svc := usecase.New(repo, nil, nil)
	payload, err := svc.ChapterRecitation(context.Background(), 7, 1)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	var parsed usecase.ChapterAudioFile
	if err := json.Unmarshal(payload, &parsed); err != nil {
		t.Fatalf("unmarshal error: %v", err)
	}

	if parsed.ChapterID != 1 {
		t.Errorf("expected chapterId 1, got %d", parsed.ChapterID)
	}
	if parsed.Duration != 60.0 {
		t.Errorf("expected duration 60.0, got %f", parsed.Duration)
	}
}

// Path per ayat untuk tiap qari harus persis sama dengan respons QDC
// `recitations/{id}/by_ayah`; path yang salah 404 dan audio diam.
func TestAyahRecitation_AllReciterAudioPaths(t *testing.T) {
	want := map[int]string{
		1:  "https://verses.quran.com/AbdulBaset/Mujawwad/mp3/001001.mp3",
		2:  "https://verses.quran.com/AbdulBaset/Murattal/mp3/001001.mp3",
		3:  "https://verses.quran.com/Sudais/mp3/001001.mp3",
		4:  "https://verses.quran.com/Shatri/mp3/001001.mp3",
		5:  "https://verses.quran.com/Rifai/mp3/001001.mp3",
		6:  "https://mirrors.quranicaudio.com/everyayah/Husary_64kbps/001001.mp3",
		7:  "https://verses.quran.com/Alafasy/mp3/001001.mp3",
		8:  "https://verses.quran.com/Minshawi/Mujawwad/mp3/001001.mp3",
		9:  "https://verses.quran.com/Minshawi/Murattal/mp3/001001.mp3",
		10: "https://verses.quran.com/Shuraym/mp3/001001.mp3",
		12: "https://mirrors.quranicaudio.com/everyayah/Husary_Muallim_128kbps/001001.mp3",
	}

	svc := usecase.New(ayahAudioRepo(), nil, nil)
	for recitationID, wantURL := range want {
		payload, err := svc.AyahRecitation(context.Background(), recitationID, "1:1")
		if err != nil {
			t.Fatalf("recitation %d: unexpected error: %v", recitationID, err)
		}

		var parsed []usecase.AyahAudioItem
		if err := json.Unmarshal(payload, &parsed); err != nil {
			t.Fatalf("recitation %d: unmarshal error: %v", recitationID, err)
		}
		if len(parsed) != 1 || parsed[0].AudioURL != wantURL {
			t.Errorf("recitation %d: expected %q, got %+v", recitationID, wantURL, parsed)
		}
	}
}

func TestAyahRecitation_Success(t *testing.T) {
	svc := usecase.New(ayahAudioRepo(), nil, nil)
	payload, err := svc.AyahRecitation(context.Background(), 7, "1:1")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	var parsed []usecase.AyahAudioItem
	if err := json.Unmarshal(payload, &parsed); err != nil {
		t.Fatalf("unmarshal error: %v", err)
	}

	if len(parsed) != 1 {
		t.Fatalf("expected 1 audio file, got %d", len(parsed))
	}
	if parsed[0].VerseKey != "1:1" {
		t.Errorf("expected verseKey '1:1', got %s", parsed[0].VerseKey)
	}
}

func TestReciterChapters_ListsTracks(t *testing.T) {
	repo := &mockQuranRepository{
		listReciterAudioChaptersFn: func(context.Context, int) ([]entity.AudioTrack, error) {
			return []entity.AudioTrack{
				{
					RecitationID:      7,
					ReciterName:       "Mishari Rashid al-Afasy",
					ChapterID:         1,
					ChapterName:       "Al-Fatihah",
					ChapterNameArabic: "الفاتحة",
					VersesCount:       7,
					AudioURL:          "//download.quranicaudio.com/quran/001.mp3",
					DurationMs:        35000,
				},
				{
					RecitationID: 7,
					ChapterID:    2,
					ChapterName:  "Al-Baqarah",
					VersesCount:  286,
					AudioURL:     "https://download.quranicaudio.com/quran/002.mp3",
					DurationMs:   7265000,
				},
			}, nil
		},
	}

	payload, err := usecase.New(repo, nil, nil).ReciterChapters(context.Background(), 7)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	var parsed []entity.AudioTrack
	if err := json.Unmarshal(payload, &parsed); err != nil {
		t.Fatalf("unmarshal error: %v", err)
	}

	if len(parsed) != 2 {
		t.Fatalf("tracks = %d, want 2", len(parsed))
	}

	if parsed[0].AudioURL != "https://download.quranicaudio.com/quran/001.mp3" {
		t.Errorf("audioUrl = %q, want normalized https URL", parsed[0].AudioURL)
	}

	if parsed[0].Format != "mp3" {
		t.Errorf("format = %q, want mp3", parsed[0].Format)
	}

	if parsed[1].ChapterID != 2 || parsed[1].DurationMs != 7265000 {
		t.Errorf("second track = %+v, want chapter 2 with duration", parsed[1])
	}
}

func TestReciterChapters_KnownReciterWithoutAudio(t *testing.T) {
	repo := &mockQuranRepository{
		getReciterByIDFn: func(context.Context, int) (entity.Reciter, bool, error) {
			return entity.Reciter{ID: 7, IsActive: true}, true, nil
		},
	}

	payload, err := usecase.New(repo, nil, nil).ReciterChapters(context.Background(), 7)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if string(payload) != "[]" {
		t.Fatalf("payload = %s, want empty array", payload)
	}
}

func TestReciterChapters_UnknownReciter(t *testing.T) {
	repo := &mockQuranRepository{
		getReciterByIDFn: func(context.Context, int) (entity.Reciter, bool, error) {
			return entity.Reciter{}, false, nil
		},
	}

	_, err := usecase.New(repo, nil, nil).ReciterChapters(context.Background(), 99)
	if err == nil {
		t.Fatal("expected an error")
	}

	appErr, ok := err.(*apperror.Error)
	if !ok || appErr.Code != "RECITER_NOT_FOUND" {
		t.Fatalf("error = %v, want RECITER_NOT_FOUND", err)
	}
}

func TestChapterRecitation_DetailFields(t *testing.T) {
	repo := &mockQuranRepository{
		getAudioTrackDetailFn: func(context.Context, int, int) (entity.AudioTrackDetail, bool, error) {
			return entity.AudioTrackDetail{
				AudioTrack: entity.AudioTrack{
					RecitationID:      7,
					ReciterName:       "Mishari Rashid al-Afasy",
					Style:             "Murattal",
					ChapterID:         1,
					ChapterName:       "Al-Fatihah",
					ChapterNameArabic: "الفاتحة",
					ChapterNameEn:     "The Opening",
					ChapterNameId:     "Pembukaan",
					RevelationPlace:   "makkah",
					VersesCount:       7,
					AudioURL:          "download.quranicaudio.com/quran/001.mp3",
					DurationMs:        35000,
				},
				VerseTimings: json.RawMessage(`[{"verseKey":"1:1","timestampFrom":0,"timestampTo":4500,"segments":[]}]`),
			}, true, nil
		},
	}

	payload, err := usecase.New(repo, nil, nil).ChapterRecitation(context.Background(), 7, 1)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	var parsed usecase.ChapterAudioFile
	if err := json.Unmarshal(payload, &parsed); err != nil {
		t.Fatalf("unmarshal error: %v", err)
	}

	if parsed.ReciterName != "Mishari Rashid al-Afasy" || parsed.ChapterName != "Al-Fatihah" {
		t.Errorf("metadata = %q/%q, want reciter and chapter names", parsed.ReciterName, parsed.ChapterName)
	}

	if parsed.DurationMs != 35000 {
		t.Errorf("durationMs = %d, want 35000", parsed.DurationMs)
	}

	if parsed.Duration != 35.0 {
		t.Errorf("legacy duration = %f, want 35.0", parsed.Duration)
	}

	if parsed.AudioURL != "https://download.quranicaudio.com/quran/001.mp3" {
		t.Errorf("audioUrl = %q, want normalized https URL", parsed.AudioURL)
	}
}
