package adapter

import (
	"context"

	inspirationentity "qurafy-services/internal/inspiration/entity"
	inspirationusecase "qurafy-services/internal/inspiration/usecase"
	quranrepo "qurafy-services/internal/quran/repository"
)

// InspirationVerseReader bridges the inspiration domain to the Quran repository.
type InspirationVerseReader struct {
	quran quranrepo.QuranRepository
}

// NewInspirationVerseReader builds the adapter.
func NewInspirationVerseReader(quran quranrepo.QuranRepository) *InspirationVerseReader {
	return &InspirationVerseReader{quran: quran}
}

var _ inspirationusecase.VerseReader = (*InspirationVerseReader)(nil)

func (a *InspirationVerseReader) ListVersesByKeys(ctx context.Context, verseKeys []string) ([]inspirationentity.VerseRecord, error) {
	verses, err := a.quran.ListVersesByKeys(ctx, verseKeys)
	if err != nil {
		return nil, err
	}

	records := make([]inspirationentity.VerseRecord, len(verses))
	for i, verse := range verses {
		records[i] = inspirationentity.VerseRecord{
			VerseKey:      verse.VerseKey,
			SurahNumber:   verse.SurahID,
			VerseNumber:   verse.VerseNumber,
			TextUthmani:   verse.TextUthmani,
			TextImlaei:    verse.TextImlaei,
			TextIndopak:   verse.TextIndopak,
			TranslationID: verse.TranslationId,
			TranslationEN: verse.TranslationEn,
		}
	}

	return records, nil
}

func (a *InspirationVerseReader) TranslationResources(ctx context.Context) ([]inspirationentity.ResourceRecord, error) {
	resources, err := a.quran.ListTranslationResources(ctx)
	if err != nil {
		return nil, err
	}

	records := make([]inspirationentity.ResourceRecord, len(resources))
	for i, resource := range resources {
		records[i] = inspirationentity.ResourceRecord{
			ResourceID:  resource.ResourceID,
			Language:    resource.Language,
			Attribution: resource.Attribution,
		}
	}

	return records, nil
}
