package handler_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/go-chi/chi/v5"

	inspirationentity "qurafy-services/internal/inspiration/entity"
	inspirationhandler "qurafy-services/internal/inspiration/handler"
	inspirationusecase "qurafy-services/internal/inspiration/usecase"
)

type fakeReader struct{}

func (fakeReader) ListVersesByKeys(context.Context, []string) ([]inspirationentity.VerseRecord, error) {
	return []inspirationentity.VerseRecord{
		{VerseKey: "2:45", SurahNumber: 2, VerseNumber: 45, TextUthmani: "arabic", TextImlaei: "imlaei", TextIndopak: "indopak", TranslationID: "indo", TranslationEN: "english"},
	}, nil
}

func (fakeReader) TranslationResources(context.Context) ([]inspirationentity.ResourceRecord, error) {
	return []inspirationentity.ResourceRecord{{ResourceID: 33, Language: "id", Attribution: "attribution"}}, nil
}

func testRouter() http.Handler {
	categories := []inspirationentity.Category{
		{
			Slug:        "patience",
			Title:       inspirationentity.LocalizedText{ID: "Sabar", EN: "Patience"},
			Description: inspirationentity.LocalizedText{ID: "Deskripsi", EN: "Description"},
			Cover:       "patience",
			Verses:      []string{"2:45"},
		},
	}

	handler := inspirationhandler.New(inspirationusecase.New(categories, fakeReader{}))
	router := chi.NewRouter()
	router.Get("/categories", handler.Categories)
	router.Get("/categories/{slug}", handler.Category)

	return router
}

func TestCategoriesHandler_RejectsUnknownLanguage(t *testing.T) {
	recorder := httptest.NewRecorder()
	testRouter().ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/categories?lang=fr", nil))

	if recorder.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400", recorder.Code)
	}

	var body struct {
		Code string `json:"code"`
	}
	_ = json.Unmarshal(recorder.Body.Bytes(), &body)
	if body.Code != "INVALID_REQUEST" {
		t.Errorf("code = %q, want INVALID_REQUEST", body.Code)
	}
}

func TestCategoriesHandler_DefaultsToIndonesian(t *testing.T) {
	recorder := httptest.NewRecorder()
	testRouter().ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/categories", nil))

	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", recorder.Code)
	}

	var body struct {
		Data []struct {
			Title string `json:"title"`
		} `json:"data"`
	}
	_ = json.Unmarshal(recorder.Body.Bytes(), &body)
	if len(body.Data) != 1 || body.Data[0].Title != "Sabar" {
		t.Fatalf("data = %+v", body.Data)
	}
}

func TestCategoryHandler_ReturnsDetail(t *testing.T) {
	recorder := httptest.NewRecorder()
	testRouter().ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/categories/patience?lang=en", nil))

	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", recorder.Code)
	}

	var body struct {
		Data struct {
			Slug                string `json:"slug"`
			TranslationResource struct {
				ResourceID  int    `json:"resourceId"`
				Language    string `json:"language"`
				Attribution string `json:"attribution"`
			} `json:"translationResource"`
			Verses []struct {
				VerseKey    string `json:"verseKey"`
				Translation string `json:"translation"`
			} `json:"verses"`
		} `json:"data"`
	}
	_ = json.Unmarshal(recorder.Body.Bytes(), &body)

	if body.Data.Slug != "patience" || body.Data.Verses[0].Translation != "english" {
		t.Fatalf("detail = %+v", body.Data)
	}

	if body.Data.TranslationResource.ResourceID != 20 || body.Data.TranslationResource.Language != "en" {
		t.Fatalf("resource = %+v", body.Data.TranslationResource)
	}
}

func TestCategoryHandler_UnknownSlugIs404(t *testing.T) {
	recorder := httptest.NewRecorder()
	testRouter().ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/categories/nope", nil))

	if recorder.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want 404", recorder.Code)
	}

	var body struct {
		Code string `json:"code"`
	}
	_ = json.Unmarshal(recorder.Body.Bytes(), &body)
	if body.Code != "INSPIRATION_CATEGORY_NOT_FOUND" {
		t.Errorf("code = %q", body.Code)
	}
}
