package usecase_test

import (
	"context"
	"errors"
	"testing"

	"qurafy-services/internal/inspiration/entity"
	"qurafy-services/internal/inspiration/usecase"
	"qurafy-services/pkg/apperror"
	"qurafy-services/pkg/i18n"
)

type fakeReader struct {
	records   []entity.VerseRecord
	resources []entity.ResourceRecord
	err       error
}

func (f *fakeReader) ListVersesByKeys(context.Context, []string) ([]entity.VerseRecord, error) {
	return f.records, f.err
}

func (f *fakeReader) TranslationResources(context.Context) ([]entity.ResourceRecord, error) {
	return f.resources, nil
}

func testService(reader *fakeReader) *usecase.Service {
	categories := []entity.Category{
		{
			Slug:        "patience",
			Title:       entity.LocalizedText{ID: "Sabar", EN: "Patience"},
			Description: entity.LocalizedText{ID: "Deskripsi ID", EN: "Description EN"},
			Cover:       "patience",
			Verses:      []string{"2:45", "2:153"},
		},
	}

	return usecase.New(categories, reader)
}

func records() []entity.VerseRecord {
	return []entity.VerseRecord{
		{
			VerseKey:      "2:153",
			SurahNumber:   2,
			VerseNumber:   153,
			TextUthmani:   "uthmani-153",
			TextImlaei:    "imlaei-153",
			TextIndopak:   "indopak-153",
			TranslationID: "terjemahan-153",
			TranslationEN: "translation-153",
		},
		{
			VerseKey:      "2:45",
			SurahNumber:   2,
			VerseNumber:   45,
			TextUthmani:   "uthmani-45",
			TextImlaei:    "imlaei-45",
			TextIndopak:   "indopak-45",
			TranslationID: "terjemahan-45",
			TranslationEN: "translation-45",
		},
	}
}

func resources() []entity.ResourceRecord {
	return []entity.ResourceRecord{
		{ResourceID: 33, Language: "id", Attribution: "Kemenag attribution"},
		{ResourceID: 20, Language: "en", Attribution: "Saheeh attribution"},
	}
}

func TestCategories_UseTheRequestedLanguage(t *testing.T) {
	service := testService(&fakeReader{})

	id := service.Categories(i18n.LocaleID)
	if len(id) != 1 || id[0].Title != "Sabar" || id[0].QuoteCount != 2 || id[0].CoverAsset != "patience" {
		t.Fatalf("id summaries = %+v", id)
	}

	en := service.Categories(i18n.LocaleEN)
	if en[0].Title != "Patience" || en[0].Description != "Description EN" {
		t.Fatalf("en summary = %+v", en[0])
	}
}

func TestCategory_KeepsSeedOrderAndPicksTheLanguage(t *testing.T) {
	service := testService(&fakeReader{records: records(), resources: resources()})

	detail, err := service.Category(context.Background(), i18n.LocaleEN, "patience")
	if err != nil {
		t.Fatalf("Category: %v", err)
	}

	if len(detail.Verses) != 2 || detail.Verses[0].VerseKey != "2:45" || detail.Verses[1].VerseKey != "2:153" {
		t.Fatalf("verse order = %+v, want the seed order", detail.Verses)
	}

	if detail.Verses[0].Translation != "translation-45" {
		t.Errorf("en translation = %q", detail.Verses[0].Translation)
	}

	if detail.Verses[0].TextUthmani != "uthmani-45" ||
		detail.Verses[0].TextImlaei != "imlaei-45" ||
		detail.Verses[0].TextIndopak != "indopak-45" {
		t.Errorf("text variants = %+v", detail.Verses[0])
	}

	if detail.Verses[0].SurahName != "Al-Baqarah" || detail.Verses[0].SurahNameArabic != "البقرة" {
		t.Errorf("surah names = %+v", detail.Verses[0])
	}

	if detail.Verses[0].PositionLabel != "Al-Baqarah · 2:45" {
		t.Errorf("positionLabel = %q", detail.Verses[0].PositionLabel)
	}

	if detail.Verses[0].Reference != "QS. Al-Baqarah 2:45" {
		t.Errorf("reference = %q", detail.Verses[0].Reference)
	}

	if detail.TranslationResource.ResourceID != 20 || detail.TranslationResource.Attribution != "Saheeh attribution" {
		t.Errorf("resource = %+v", detail.TranslationResource)
	}

	indonesian, err := service.Category(context.Background(), i18n.LocaleID, "patience")
	if err != nil {
		t.Fatalf("Category id: %v", err)
	}

	if indonesian.Verses[0].Translation != "terjemahan-45" {
		t.Errorf("id translation = %q", indonesian.Verses[0].Translation)
	}

	if indonesian.TranslationResource.ResourceID != 33 || indonesian.TranslationResource.Attribution != "Kemenag attribution" {
		t.Errorf("id resource = %+v", indonesian.TranslationResource)
	}
}

func TestCategory_UnknownSlugIsNotFound(t *testing.T) {
	service := testService(&fakeReader{records: records(), resources: resources()})

	_, err := service.Category(context.Background(), i18n.LocaleID, "nope")
	if !errors.Is(err, apperror.ErrInspirationCategoryNotFound) {
		t.Fatalf("error = %v, want INSPIRATION_CATEGORY_NOT_FOUND", err)
	}
}

func TestCategory_MissingVerseFails(t *testing.T) {
	service := testService(&fakeReader{
		records:   []entity.VerseRecord{records()[1]},
		resources: resources(),
	})

	_, err := service.Category(context.Background(), i18n.LocaleID, "patience")
	if err == nil {
		t.Fatal("expected a missing verse to fail")
	}
}

func TestValidateCatalog(t *testing.T) {
	valid := testService(&fakeReader{records: records(), resources: resources()})
	if err := valid.ValidateCatalog(context.Background()); err != nil {
		t.Fatalf("valid catalog: %v", err)
	}

	missing := testService(&fakeReader{records: records()[:1], resources: resources()})
	if err := missing.ValidateCatalog(context.Background()); err == nil {
		t.Fatal("expected a missing verse to fail validation")
	}

	noEnglish := records()
	noEnglish[0].TranslationEN = ""
	withoutEnglish := testService(&fakeReader{records: noEnglish, resources: resources()})
	if err := withoutEnglish.ValidateCatalog(context.Background()); err == nil {
		t.Fatal("expected a missing English translation to fail validation")
	}
}
