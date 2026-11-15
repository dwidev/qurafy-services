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

// ayahAudioRepo melayani qari yang punya audio per ayat, supaya test path audio
// hanya menguji pemetaan URL, bukan isi tabel reciters.
func ayahAudioRepo() *mockQuranRepository {
	return &mockQuranRepository{
		getReciterByIDFn: func(_ context.Context, id int) (entity.Reciter, bool, error) {
			return entity.Reciter{ID: id, IsActive: true, HasAyahAudio: true}, true, nil
		},
	}
}

func TestRecitations_FilterApplied(t *testing.T) {
	var got repository.ReciterFilter
	repo := &mockQuranRepository{
		listActiveRecitersFn: func(_ context.Context, filter repository.ReciterFilter) ([]entity.Reciter, error) {
			got = filter
			return []entity.Reciter{
				{ID: 13, Name: "Sa`d al-Ghamidi", Style: "Murattal", HasAyahAudio: false, HasChapterAudio: true},
			}, nil
		},
	}

	hasAyah := false
	payload, err := usecase.New(repo, nil, nil).Recitations(context.Background(), usecase.ReciterFilter{
		HasAyahAudio: &hasAyah,
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if got.HasAyahAudio == nil || *got.HasAyahAudio {
		t.Fatalf("repo filter hasAyahAudio = %v, want false", got.HasAyahAudio)
	}
	// Qari tanpa audio per ayat hanya boleh style Murattal.
	if !got.MurattalOnly {
		t.Fatal("murattalOnly = false, want true when hasAyahAudio=false")
	}

	var parsed []struct {
		HasAyahAudio    bool `json:"hasAyahAudio"`
		HasChapterAudio bool `json:"hasChapterAudio"`
	}
	if err := json.Unmarshal(payload, &parsed); err != nil {
		t.Fatalf("unmarshal error: %v", err)
	}
	if len(parsed) != 1 || parsed[0].HasAyahAudio || !parsed[0].HasChapterAudio {
		t.Fatalf("payload = %+v, want hasAyahAudio=false hasChapterAudio=true", parsed)
	}
}

func TestRecitations_NoFilterKeepsMurattalOff(t *testing.T) {
	var got repository.ReciterFilter
	repo := &mockQuranRepository{
		listActiveRecitersFn: func(_ context.Context, filter repository.ReciterFilter) ([]entity.Reciter, error) {
			got = filter
			return nil, nil
		},
	}

	if _, err := usecase.New(repo, nil, nil).Recitations(context.Background(), usecase.ReciterFilter{}); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if got.HasAyahAudio != nil || got.HasChapterAudio != nil {
		t.Fatalf("filter = %+v, want both nil when not provided", got)
	}
	if got.MurattalOnly {
		t.Fatal("murattalOnly = true, want false when hasAyahAudio is not filtered")
	}
}

// Cache key tanpa label filter akan membuat payload satu filter dipakai untuk
// filter lain. Tiga permintaan berbeda harus memanggil repository tiga kali.
func TestRecitations_CacheKeySeparatesFilters(t *testing.T) {
	calls := 0
	repo := &mockQuranRepository{
		listActiveRecitersFn: func(context.Context, repository.ReciterFilter) ([]entity.Reciter, error) {
			calls++
			return nil, nil
		},
	}
	cache := &readerCache{values: make(map[string]string)}
	svc := usecase.New(repo, cache, nil)

	yes, no := true, false
	filters := []usecase.ReciterFilter{
		{},
		{HasAyahAudio: &yes},
		{HasAyahAudio: &no},
	}
	for _, filter := range filters {
		if _, err := svc.Recitations(context.Background(), filter); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
	}

	if calls != len(filters) {
		t.Fatalf("repo calls = %d, want %d (cache key must include filters)", calls, len(filters))
	}
}

func TestAyahRecitation_ChapterOnlyReciter(t *testing.T) {
	repo := &mockQuranRepository{
		getReciterByIDFn: func(_ context.Context, id int) (entity.Reciter, bool, error) {
			return entity.Reciter{ID: id, IsActive: true, HasAyahAudio: false}, true, nil
		},
	}

	_, err := usecase.New(repo, nil, nil).AyahRecitation(context.Background(), 13, "1:1")
	if err == nil {
		t.Fatal("expected an error")
	}

	appErr, ok := err.(*apperror.Error)
	if !ok || appErr.Code != "AYAH_AUDIO_NOT_AVAILABLE" {
		t.Fatalf("error = %v, want AYAH_AUDIO_NOT_AVAILABLE", err)
	}
}

func TestAyahRecitation_UnknownReciter(t *testing.T) {
	repo := &mockQuranRepository{
		getReciterByIDFn: func(context.Context, int) (entity.Reciter, bool, error) {
			return entity.Reciter{}, false, nil
		},
	}

	_, err := usecase.New(repo, nil, nil).AyahRecitation(context.Background(), 99, "1:1")
	if err == nil {
		t.Fatal("expected an error")
	}

	appErr, ok := err.(*apperror.Error)
	if !ok || appErr.Code != "RECITER_NOT_FOUND" {
		t.Fatalf("error = %v, want RECITER_NOT_FOUND", err)
	}
}
