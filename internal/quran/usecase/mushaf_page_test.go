package usecase_test

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	"qurafy-services/internal/quran/entity"
	"qurafy-services/internal/quran/usecase"
	"qurafy-services/pkg/apperror"
)

type mushafEnvelope struct {
	PageNumber   int                   `json:"pageNumber"`
	TotalPages   int                   `json:"totalPages"`
	JuzNumber    int                   `json:"juzNumber"`
	SurahsOnPage []json.RawMessage     `json:"surahsOnPage"`
	Lines        []mushafLine          `json:"lines"`
	Verses       []usecase.MushafVerse `json:"verses"`
}

type mushafLine struct {
	LineNumber int               `json:"lineNumber"`
	Words      []json.RawMessage `json:"words"`
}

func TestMushafPage_FromRepositoryAndCached(t *testing.T) {
	cache := &readerCache{values: make(map[string]string)}
	repoCalls := 0
	repo := &mockQuranRepository{
		getMushafPageFn: func(_ context.Context, page int) (entity.MushafPage, bool, error) {
			repoCalls++
			return entity.MushafPage{
				PageNumber:   page,
				JuzNumber:    1,
				SurahsOnPage: json.RawMessage(`[{"id":2,"nameSimple":"Al-Baqarah"}]`),
				Lines:        json.RawMessage(`[{"lineNumber":1,"words":[]}]`),
			}, true, nil
		},
	}

	svc := usecase.New(repo, cache, nil)

	raw, err := svc.MushafPage(context.Background(), 3, 0)
	if err != nil {
		t.Fatalf("MushafPage() error = %v", err)
	}

	var first mushafEnvelope
	if err := json.Unmarshal(raw, &first); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if first.PageNumber != 3 || first.JuzNumber != 1 {
		t.Fatalf("pageNumber/juzNumber = %d/%d, mau 3/1", first.PageNumber, first.JuzNumber)
	}
	if first.TotalPages != 604 {
		t.Fatalf("totalPages = %d, mau 604", first.TotalPages)
	}
	if len(first.Lines) != 1 {
		t.Fatalf("lines = %d, mau 1", len(first.Lines))
	}
	if first.Verses == nil || len(first.Verses) != 0 {
		t.Fatalf("verses harus array kosong, dapat %+v", first.Verses)
	}
	if repoCalls != 1 {
		t.Fatalf("repository dipanggil %d kali, mau 1", repoCalls)
	}

	if _, err := svc.MushafPage(context.Background(), 3, 0); err != nil {
		t.Fatalf("MushafPage() kedua error = %v", err)
	}
	if repoCalls != 1 {
		t.Fatalf("repository dipanggil %d kali setelah cache hit, mau tetap 1", repoCalls)
	}

	// Qari berbeda adalah konten berbeda: cache harus miss lagi.
	if _, err := svc.MushafPage(context.Background(), 3, 2); err != nil {
		t.Fatalf("MushafPage() audio=2 error = %v", err)
	}
	if repoCalls != 2 {
		t.Fatalf("repository dipanggil %d kali setelah ganti qari, mau 2", repoCalls)
	}
}

func TestMushafPage_VersesPerAyahWithTranslationAndAudio(t *testing.T) {
	timingCalls := 0
	translationCalls := 0
	var requestedKeys []string

	repo := &mockQuranRepository{
		getMushafPageFn: func(_ context.Context, page int) (entity.MushafPage, bool, error) {
			return entity.MushafPage{
				PageNumber: page,
				JuzNumber:  1,
				Lines: json.RawMessage(`[{"lineNumber":1,"words":[
					{"verseKey":"2:6","surahId":2},
					{"verseKey":"2:6","surahId":2},
					{"verseKey":"2:7","surahId":2}
				]}]`),
			}, true, nil
		},
		listVerseTranslationsByKeysFn: func(_ context.Context, verseKeys []string) ([]entity.VerseTranslation, error) {
			translationCalls++
			requestedKeys = verseKeys
			return []entity.VerseTranslation{
				{VerseKey: "2:6", ResourceID: 33, Text: "Terjemahan Indonesia 2:6"},
				{VerseKey: "2:6", ResourceID: 20, Text: "English 2:6"},
				{VerseKey: "2:7", ResourceID: 33, Text: "Terjemahan Indonesia 2:7"},
			}, nil
		},
		listTranslationResourcesFn: func(context.Context) ([]entity.TranslationResource, error) {
			return []entity.TranslationResource{
				{ResourceID: 33, Author: "Kementerian Agama RI", Attribution: "Terjemahan Kemenag"},
				{ResourceID: 20, Author: "Saheeh International", Attribution: "Saheeh International"},
			}, nil
		},
		getAudioTrackDetailFn: func(_ context.Context, reciterID, surahID int) (entity.AudioTrackDetail, bool, error) {
			timingCalls++
			return entity.AudioTrackDetail{
				VerseTimings: json.RawMessage(`[
					{"verseKey":"2:6","timestampFrom":1000,"timestampTo":4000,
					 "segments":[[1,1000,2000],[2,2000,4000]]},
					{"verseKey":"2:7","timestampFrom":4000,"timestampTo":6000,
					 "segments":[]}
				]`),
			}, true, nil
		},
	}

	svc := usecase.New(repo, nil, nil)

	raw, err := svc.MushafPage(context.Background(), 3, 7)
	if err != nil {
		t.Fatalf("MushafPage() error = %v", err)
	}

	var envelope mushafEnvelope
	if err := json.Unmarshal(raw, &envelope); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}

	if len(envelope.Verses) != 2 {
		t.Fatalf("verses = %d, mau 2 (ayat duplikat harus dedupe)", len(envelope.Verses))
	}
	if timingCalls != 1 {
		t.Fatalf("timing surah diambil %d kali, mau sekali", timingCalls)
	}
	if translationCalls != 1 {
		t.Fatalf("terjemahan diambil %d kali, mau sekali untuk semua ayat", translationCalls)
	}
	if len(requestedKeys) != 2 || requestedKeys[0] != "2:6" || requestedKeys[1] != "2:7" {
		t.Fatalf("verse key yang diminta = %v, mau [2:6 2:7]", requestedKeys)
	}

	first := envelope.Verses[0]
	if first.VerseKey != "2:6" {
		t.Fatalf("verses[0].verseKey = %q, mau 2:6", first.VerseKey)
	}
	if first.Audio.AudioURL != "https://verses.quran.com/Alafasy/mp3/002006.mp3" {
		t.Fatalf("verses[0].audio.audioUrl = %q", first.Audio.AudioURL)
	}
	if len(first.Audio.Segments) != 2 {
		t.Fatalf("segments = %d, mau 2", len(first.Audio.Segments))
	}
	if got := first.Audio.Segments[1]; got[0] != float64(2) || got[1] != float64(1000) || got[2] != float64(3000) {
		t.Fatalf("segmen relatif = %+v, mau [2 1000 3000]", got)
	}
	if len(first.Translations) != 2 {
		t.Fatalf("translations = %d, mau 2", len(first.Translations))
	}
	if first.Translations[0].ResourceID != 33 || first.Translations[0].Language != "id" ||
		first.Translations[0].Text != "Terjemahan Indonesia 2:6" {
		t.Fatalf("terjemahan id salah: %+v", first.Translations[0])
	}
	if first.Translations[0].Author != "Kementerian Agama RI" || first.Translations[0].Attribution != "Terjemahan Kemenag" {
		t.Fatalf("atribusi id salah: %+v", first.Translations[0])
	}
	if first.Translations[1].Author != "Saheeh International" || first.Translations[1].Attribution != "Saheeh International" {
		t.Fatalf("atribusi en salah: %+v", first.Translations[1])
	}
	if first.Translations[1].ResourceID != 20 || first.Translations[1].Language != "en" ||
		first.Translations[1].Text != "English 2:6" {
		t.Fatalf("terjemahan en salah: %+v", first.Translations[1])
	}

	second := envelope.Verses[1]
	if second.VerseKey != "2:7" {
		t.Fatalf("verses[1].verseKey = %q, mau 2:7", second.VerseKey)
	}
	if second.Audio.Segments == nil || len(second.Audio.Segments) != 0 {
		t.Fatalf("ayat tanpa timing harus segments kosong, dapat %+v", second.Audio.Segments)
	}
	// Terjemahan Inggris 2:7 tidak ada di DB: entri tetap dikirim dengan text kosong.
	if len(second.Translations) != 2 || second.Translations[1].Text != "" {
		t.Fatalf("terjemahan yang hilang harus tetap dikirim kosong: %+v", second.Translations)
	}
}

func TestMushafPage_RejectsOutOfRange(t *testing.T) {
	for _, page := range []int{0, -1, 605, 1000} {
		svc := usecase.New(&mockQuranRepository{}, nil, nil)

		_, err := svc.MushafPage(context.Background(), page, 0)
		if err == nil {
			t.Fatalf("page %d: mau error, dapat nil", page)
		}

		var appErr *apperror.Error
		if !errors.As(err, &appErr) || appErr.Code != apperror.ErrInvalidRequest.Code {
			t.Fatalf("page %d: error = %v, mau INVALID_REQUEST", page, err)
		}
	}
}

func TestMushafPage_NotFoundWhenPageMissing(t *testing.T) {
	svc := usecase.New(&mockQuranRepository{
		getMushafPageFn: func(context.Context, int) (entity.MushafPage, bool, error) {
			return entity.MushafPage{}, false, nil
		},
	}, nil, nil)

	_, err := svc.MushafPage(context.Background(), 42, 0)
	if err == nil {
		t.Fatal("mau error, dapat nil")
	}

	var appErr *apperror.Error
	if !errors.As(err, &appErr) || appErr.HTTPStatus != 404 {
		t.Fatalf("error = %v, mau 404", err)
	}
}
