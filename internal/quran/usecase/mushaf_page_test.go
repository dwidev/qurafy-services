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
	PageNumber   int               `json:"pageNumber"`
	TotalPages   int               `json:"totalPages"`
	JuzNumber    int               `json:"juzNumber"`
	SurahsOnPage []json.RawMessage `json:"surahsOnPage"`
	Lines        []mushafLine      `json:"lines"`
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

	raw, err := svc.MushafPage(context.Background(), 3)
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
	if repoCalls != 1 {
		t.Fatalf("repository dipanggil %d kali, mau 1", repoCalls)
	}

	if _, err := svc.MushafPage(context.Background(), 3); err != nil {
		t.Fatalf("MushafPage() kedua error = %v", err)
	}
	if repoCalls != 1 {
		t.Fatalf("repository dipanggil %d kali setelah cache hit, mau tetap 1", repoCalls)
	}
}

func TestMushafPage_RejectsOutOfRange(t *testing.T) {
	for _, page := range []int{0, -1, 605, 1000} {
		svc := usecase.New(&mockQuranRepository{}, nil, nil)

		_, err := svc.MushafPage(context.Background(), page)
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

	_, err := svc.MushafPage(context.Background(), 42)
	if err == nil {
		t.Fatal("mau error, dapat nil")
	}

	var appErr *apperror.Error
	if !errors.As(err, &appErr) || appErr.HTTPStatus != 404 {
		t.Fatalf("error = %v, mau 404", err)
	}
}
