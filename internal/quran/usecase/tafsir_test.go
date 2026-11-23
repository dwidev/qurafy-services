package usecase_test

import (
	"context"
	"errors"
	"testing"

	"qurafy-services/internal/quran/entity"
	"qurafy-services/internal/quran/usecase"
	"qurafy-services/pkg/apperror"
)

type fakeTafsirFetcher struct {
	calls []int
	err   error
}

func (f *fakeTafsirFetcher) FetchSurah(_ context.Context, _, _ string, surah int) (map[string]string, error) {
	f.calls = append(f.calls, surah)
	if f.err != nil {
		return nil, f.err
	}

	return map[string]string{
		"100:1": "tafsir satu",
		"100:5": "tafsir lima",
	}, nil
}

func TestTafsirQFUsesGroupStart(t *testing.T) {
	repo := &mockQuranRepository{
		getTafsirByVerseKeyFn: func(_ context.Context, verseKey string) (entity.Tafsir, bool, error) {
			return entity.Tafsir{
				ResourceID:   169,
				Name:         "Ibn Kathir",
				Language:     "en",
				VerseKeyFrom: "100:1",
				VerseKeyTo:   "100:11",
				VersesCount:  11,
				Text:         "tafsir grup",
			}, true, nil
		},
	}

	service := usecase.New(repo, nil, nil)

	items, err := service.Tafsir(context.Background(), "100:5", "qf")
	if err != nil {
		t.Fatalf("Tafsir: %v", err)
	}
	if len(items) != 1 || items[0].VerseKeyFrom != "100:1" || items[0].VerseKey != "100:5" {
		t.Fatalf("tafsir QF tidak memakai awal grup: %#v", items)
	}
}

func TestTafsirExternalFetchesSurah(t *testing.T) {
	fetcher := &fakeTafsirFetcher{}
	service := usecase.New(&mockQuranRepository{}, nil, nil).WithTafsirFetcher(fetcher)

	items, err := service.Tafsir(context.Background(), "100:5", "kemenag")
	if err != nil {
		t.Fatalf("Tafsir: %v", err)
	}
	if len(items) != 1 || items[0].Text != "tafsir lima" {
		t.Fatalf("tafsir non-QF tidak sesuai: %#v", items)
	}
	if len(fetcher.calls) != 1 || fetcher.calls[0] != 100 {
		t.Fatalf("surah yang diambil salah: %#v", fetcher.calls)
	}
}

func TestTafsirAllSkipsFailingSource(t *testing.T) {
	repo := &mockQuranRepository{
		getTafsirByVerseKeyFn: func(context.Context, string) (entity.Tafsir, bool, error) {
			return entity.Tafsir{Name: "Ibn Kathir", Text: "ada"}, true, nil
		},
	}
	fetcher := &fakeTafsirFetcher{err: errors.New("sumber mati")}
	service := usecase.New(repo, nil, nil).WithTafsirFetcher(fetcher)

	items, err := service.Tafsir(context.Background(), "1:1", "")
	if err != nil {
		t.Fatalf("Tafsir: %v", err)
	}
	if len(items) != 1 || items[0].Source != "qf" {
		t.Fatalf("sumber gagal harus dilewati: %#v", items)
	}
}

func TestTafsirRejectsUnknownSource(t *testing.T) {
	service := usecase.New(&mockQuranRepository{}, nil, nil)

	_, err := service.Tafsir(context.Background(), "1:1", "ngawur")

	var appErr *apperror.Error
	if !errors.As(err, &appErr) || appErr.Code != apperror.ErrTafsirSourceInvalid.Code {
		t.Fatalf("error salah: %v", err)
	}
}
