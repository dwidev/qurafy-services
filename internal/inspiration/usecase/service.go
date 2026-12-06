package usecase

import (
	"context"
	"fmt"
	"strings"

	"qurafy-services/internal/inspiration/entity"
	"qurafy-services/pkg/apperror"
	"qurafy-services/pkg/i18n"
	quranpkg "qurafy-services/pkg/quran"
)

// VerseReader is the small port the inspiration domain needs from the Quran
// domain. It is implemented by an adapter, so inspiration never imports the
// Quran repository directly.
type VerseReader interface {
	ListVersesByKeys(ctx context.Context, verseKeys []string) ([]entity.VerseRecord, error)
	TranslationResources(ctx context.Context) ([]entity.ResourceRecord, error)
}

// Service serves the static catalog plus resolved verses.
type Service struct {
	categories []entity.Category
	bySlug     map[string]entity.Category
	verses     VerseReader
}

// New builds the service. The catalog is expected to be validated already.
func New(categories []entity.Category, verses VerseReader) *Service {
	bySlug := make(map[string]entity.Category, len(categories))
	for _, category := range categories {
		bySlug[category.Slug] = category
	}

	return &Service{categories: categories, bySlug: bySlug, verses: verses}
}

// Categories returns the 12 category cards in catalog order.
func (s *Service) Categories(locale i18n.Locale) []entity.Summary {
	translation := translationFor(locale)

	summaries := make([]entity.Summary, 0, len(s.categories))
	for _, category := range s.categories {
		summaries = append(summaries, entity.Summary{
			Slug:        category.Slug,
			Title:       translation(category.Title),
			Description: translation(category.Description),
			QuoteCount:  len(category.Verses),
			CoverAsset:  category.Cover,
		})
	}

	return summaries
}

// Category resolves one category's verses from the Quran tables, keeping the
// catalog order. The query returns rows in id order, which is not catalog order.
func (s *Service) Category(ctx context.Context, locale i18n.Locale, slug string) (entity.Detail, error) {
	category, ok := s.bySlug[strings.TrimSpace(slug)]
	if !ok {
		return entity.Detail{}, apperror.ErrInspirationCategoryNotFound
	}

	if s.verses == nil {
		return entity.Detail{}, fmt.Errorf("inspiration: verse reader is not configured")
	}

	records, err := s.verses.ListVersesByKeys(ctx, category.Verses)
	if err != nil {
		return entity.Detail{}, err
	}

	byKey := make(map[string]entity.VerseRecord, len(records))
	for _, record := range records {
		byKey[record.VerseKey] = record
	}

	resourceID, language := translationResource(locale)
	resources, rErr := s.verses.TranslationResources(ctx)
	if rErr != nil {
		return entity.Detail{}, rErr
	}

	translation := translationFor(locale)
	detail := entity.Detail{
		Slug:        category.Slug,
		Title:       translation(category.Title),
		Description: translation(category.Description),
		TranslationResource: entity.TranslationResource{
			ResourceID:  resourceID,
			Language:    language,
			Attribution: attributionFor(resources, resourceID),
		},
		Verses: make([]entity.Verse, 0, len(category.Verses)),
	}

	for _, key := range category.Verses {
		record, found := byKey[key]
		if !found {
			return entity.Detail{}, fmt.Errorf("inspiration: verse %s is missing from quran.verses", key)
		}

		detail.Verses = append(detail.Verses, buildVerse(record, resourceID))
	}

	return detail, nil
}

// ValidateCatalog checks every seed key against the Quran tables. It runs once
// after startup so a content typo fails before the first request.
func (s *Service) ValidateCatalog(ctx context.Context) error {
	if s.verses == nil {
		return fmt.Errorf("inspiration: verse reader is not configured")
	}

	keys := make([]string, 0, len(s.categories)*10)
	for _, category := range s.categories {
		keys = append(keys, category.Verses...)
	}

	records, err := s.verses.ListVersesByKeys(ctx, keys)
	if err != nil {
		return fmt.Errorf("inspiration: validate catalog: %w", err)
	}

	byKey := make(map[string]entity.VerseRecord, len(records))
	for _, record := range records {
		byKey[record.VerseKey] = record
	}

	for _, key := range keys {
		record, found := byKey[key]
		if !found {
			return fmt.Errorf("inspiration: catalog references missing verse %s", key)
		}

		if strings.TrimSpace(record.TranslationID) == "" {
			return fmt.Errorf("inspiration: verse %s has no Indonesian translation", key)
		}

		if strings.TrimSpace(record.TranslationEN) == "" {
			return fmt.Errorf("inspiration: verse %s has no English translation", key)
		}
	}

	return nil
}

func buildVerse(record entity.VerseRecord, resourceID int) entity.Verse {
	surah := quranpkg.SurahByNumber(record.SurahNumber)
	translation := record.TranslationID
	if resourceID == 20 {
		translation = record.TranslationEN
	}

	return entity.Verse{
		VerseKey:        record.VerseKey,
		SurahName:       surah.NameEn,
		SurahNameArabic: surah.NameAr,
		SurahNumber:     record.SurahNumber,
		VerseNumber:     record.VerseNumber,
		PositionLabel:   fmt.Sprintf("%s · %s", surah.NameEn, record.VerseKey),
		TextUthmani:     record.TextUthmani,
		TextImlaei:      record.TextImlaei,
		TextIndopak:     record.TextIndopak,
		Translation:     translation,
		Reference:       fmt.Sprintf("QS. %s %s", surah.NameEn, record.VerseKey),
	}
}

func translationFor(locale i18n.Locale) func(entity.LocalizedText) string {
	if locale == i18n.LocaleEN {
		return func(text entity.LocalizedText) string { return text.EN }
	}

	return func(text entity.LocalizedText) string { return text.ID }
}

// translationResource maps the UI language to the curated translation resource.
func translationResource(locale i18n.Locale) (int, string) {
	if locale == i18n.LocaleEN {
		return 20, string(i18n.LocaleEN)
	}

	return 33, string(i18n.LocaleID)
}

func attributionFor(resources []entity.ResourceRecord, resourceID int) string {
	for _, resource := range resources {
		if resource.ResourceID == resourceID {
			return resource.Attribution
		}
	}

	return ""
}
