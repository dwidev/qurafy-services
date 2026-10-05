package repository

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"qurafy-services/db/generated"
	"qurafy-services/internal/quran/entity"
	quranmeta "qurafy-services/pkg/quran"
)

// verseBismillahPre derives the per-verse bismillah marker from the surah the
// verse belongs to. It is a pure function of (surah, verse number) kept in one
// place so every verse projection agrees.
func verseBismillahPre(surahID, verseNumber int) bool {
	return verseNumber == 1 && quranmeta.HasBismillahPre(surahID)
}

type quranRepository struct {
	pool *pgxpool.Pool
}

func NewQuranRepository(pool *pgxpool.Pool) QuranRepository {
	return &quranRepository{pool: pool}
}

func (r *quranRepository) ListSurahs(ctx context.Context) ([]entity.Surah, error) {
	rows, err := generated.New(r.pool).ListSurahs(ctx)
	if err != nil {
		return nil, err
	}

	result := make([]entity.Surah, len(rows))
	for i, row := range rows {
		result[i] = mapSurah(row)
	}

	return result, nil
}

func (r *quranRepository) GetSurahByID(ctx context.Context, id int) (entity.Surah, bool, error) {
	row, err := generated.New(r.pool).GetSurahByID(ctx, int16(id))
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return entity.Surah{}, false, nil
		}
		return entity.Surah{}, false, err
	}

	return mapSurah(row), true, nil
}

func (r *quranRepository) ListVersesBySurah(ctx context.Context, surahID int) ([]entity.Verse, error) {
	rows, err := generated.New(r.pool).ListVersesBySurah(ctx, int16(surahID))
	if err != nil {
		return nil, err
	}

	result := make([]entity.Verse, len(rows))
	for i, row := range rows {
		result[i] = mapVerseFromSurah(row)
	}

	return result, nil
}

func (r *quranRepository) ListVersesByJuz(ctx context.Context, juz int) ([]entity.Verse, error) {
	rows, err := generated.New(r.pool).ListVersesByJuz(ctx, int16(juz))
	if err != nil {
		return nil, err
	}

	result := make([]entity.Verse, len(rows))
	for i, row := range rows {
		result[i] = mapVerseFromJuz(row)
	}

	return result, nil
}

func (r *quranRepository) ListVersesByPage(ctx context.Context, page int) ([]entity.Verse, error) {
	rows, err := generated.New(r.pool).ListVersesByPage(ctx, int16(page))
	if err != nil {
		return nil, err
	}

	result := make([]entity.Verse, len(rows))
	for i, row := range rows {
		result[i] = mapVerseFromPage(row)
	}

	return result, nil
}

func (r *quranRepository) ListVersesByGlobalRange(ctx context.Context, fromID, toID int) ([]entity.Verse, error) {
	rows, err := generated.New(r.pool).ListVersesByGlobalRange(ctx, generated.ListVersesByGlobalRangeParams{
		ID:   int16(fromID),
		ID_2: int16(toID),
	})
	if err != nil {
		return nil, err
	}

	result := make([]entity.Verse, len(rows))
	for i, row := range rows {
		result[i] = mapVerseFromRange(row)
	}

	return result, nil
}

func (r *quranRepository) GetVerseByKey(ctx context.Context, verseKey string) (entity.Verse, bool, error) {
	row, err := generated.New(r.pool).GetVerseByKey(ctx, verseKey)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return entity.Verse{}, false, nil
		}
		return entity.Verse{}, false, err
	}

	return mapVerseFromKey(row), true, nil
}

func (r *quranRepository) ListActiveReciters(ctx context.Context) ([]entity.Reciter, error) {
	rows, err := generated.New(r.pool).ListActiveReciters(ctx)
	if err != nil {
		return nil, err
	}

	result := make([]entity.Reciter, len(rows))
	for i, row := range rows {
		result[i] = mapReciter(row)
	}

	return result, nil
}

func (r *quranRepository) GetReciterByID(ctx context.Context, id int) (entity.Reciter, bool, error) {
	row, err := generated.New(r.pool).GetReciterByID(ctx, int16(id))
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return entity.Reciter{}, false, nil
		}
		return entity.Reciter{}, false, err
	}

	return mapReciter(row), true, nil
}

func (r *quranRepository) GetSurahAudioTiming(ctx context.Context, reciterID, surahID int) (entity.SurahAudioTiming, bool, error) {
	row, err := generated.New(r.pool).GetSurahAudioTiming(ctx, generated.GetSurahAudioTimingParams{
		ReciterID: int16(reciterID),
		SurahID:   int16(surahID),
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return entity.SurahAudioTiming{}, false, nil
		}
		return entity.SurahAudioTiming{}, false, err
	}

	return entity.SurahAudioTiming{
		ID:           int(row.ID),
		ReciterID:    int(row.ReciterID),
		SurahID:      int(row.SurahID),
		AudioURL:     row.AudioUrl,
		DurationMs:   int(row.DurationMs),
		VerseTimings: row.VerseTimings,
		CreatedAt:    row.CreatedAt.Time,
	}, true, nil
}

func mapSurah(row generated.Surah) entity.Surah {
	return entity.Surah{
		ID:              int(row.ID),
		NameArabic:      row.NameArabic,
		NameSimple:      row.NameSimple,
		NameEn:          row.NameEn,
		NameId:          row.NameID,
		RevelationPlace: row.RevelationPlace,
		RevelationOrder: int(row.RevelationOrder),
		BismillahPre:    row.BismillahPre,
		VersesCount:     int(row.VersesCount),
		StartPage:       int(row.StartPage),
		EndPage:         int(row.EndPage),
		CreatedAt:       row.CreatedAt.Time,
	}
}

func mapVerse(row generated.Verse) entity.Verse {
	return entity.Verse{
		ID:                 int(row.ID),
		SurahID:            int(row.SurahID),
		VerseNumber:        int(row.VerseNumber),
		VerseKey:           row.VerseKey,
		JuzNumber:          int(row.JuzNumber),
		PageNumber:         int(row.PageNumber),
		BismillahPre:       verseBismillahPre(int(row.SurahID), int(row.VerseNumber)),
		TextUthmani:        row.TextUthmani,
		TextUthmaniSimple:  row.TextUthmaniSimple,
		TextUthmaniTajweed: row.TextUthmaniTajweed,
		TextIndopak:        row.TextIndopak,
		TextImlaei:         row.TextImlaei,
		TextImlaeiSimple:   row.TextImlaeiSimple,
		TextQpcHafs:        row.TextQpcHafs,
		TranslationId:      row.TranslationID,
		TranslationEn:      row.TranslationEn,
		Transliteration:    row.Transliteration,
		Words:              row.Words,
		CreatedAt:          row.CreatedAt.Time,
	}
}

func mapVerseFromSurah(row generated.ListVersesBySurahRow) entity.Verse {
	return entity.Verse{
		ID:                 int(row.ID),
		SurahID:            int(row.SurahID),
		VerseNumber:        int(row.VerseNumber),
		VerseKey:           row.VerseKey,
		JuzNumber:          int(row.JuzNumber),
		PageNumber:         int(row.PageNumber),
		BismillahPre:       verseBismillahPre(int(row.SurahID), int(row.VerseNumber)),
		TextUthmani:        row.TextUthmani,
		TextUthmaniSimple:  row.TextUthmaniSimple,
		TextUthmaniTajweed: row.TextUthmaniTajweed,
		TextIndopak:        row.TextIndopak,
		TextImlaei:         row.TextImlaei,
		TextImlaeiSimple:   row.TextImlaeiSimple,
		TextQpcHafs:        row.TextQpcHafs,
		TranslationId:      row.TranslationID,
		TranslationEn:      row.TranslationEn,
		Transliteration:    row.Transliteration,
		Words:              row.Words,
		CreatedAt:          row.CreatedAt.Time,
	}
}

func mapVerseFromJuz(row generated.ListVersesByJuzRow) entity.Verse {
	return entity.Verse{
		ID:                 int(row.ID),
		SurahID:            int(row.SurahID),
		VerseNumber:        int(row.VerseNumber),
		VerseKey:           row.VerseKey,
		JuzNumber:          int(row.JuzNumber),
		PageNumber:         int(row.PageNumber),
		BismillahPre:       verseBismillahPre(int(row.SurahID), int(row.VerseNumber)),
		TextUthmani:        row.TextUthmani,
		TextUthmaniSimple:  row.TextUthmaniSimple,
		TextUthmaniTajweed: row.TextUthmaniTajweed,
		TextIndopak:        row.TextIndopak,
		TextImlaei:         row.TextImlaei,
		TextImlaeiSimple:   row.TextImlaeiSimple,
		TextQpcHafs:        row.TextQpcHafs,
		TranslationId:      row.TranslationID,
		TranslationEn:      row.TranslationEn,
		Transliteration:    row.Transliteration,
		Words:              row.Words,
		CreatedAt:          row.CreatedAt.Time,
	}
}

func mapVerseFromPage(row generated.ListVersesByPageRow) entity.Verse {
	return entity.Verse{
		ID:                 int(row.ID),
		SurahID:            int(row.SurahID),
		VerseNumber:        int(row.VerseNumber),
		VerseKey:           row.VerseKey,
		JuzNumber:          int(row.JuzNumber),
		PageNumber:         int(row.PageNumber),
		BismillahPre:       verseBismillahPre(int(row.SurahID), int(row.VerseNumber)),
		TextUthmani:        row.TextUthmani,
		TextUthmaniSimple:  row.TextUthmaniSimple,
		TextUthmaniTajweed: row.TextUthmaniTajweed,
		TextIndopak:        row.TextIndopak,
		TextImlaei:         row.TextImlaei,
		TextImlaeiSimple:   row.TextImlaeiSimple,
		TextQpcHafs:        row.TextQpcHafs,
		TranslationId:      row.TranslationID,
		TranslationEn:      row.TranslationEn,
		Transliteration:    row.Transliteration,
		Words:              row.Words,
		CreatedAt:          row.CreatedAt.Time,
	}
}

func mapVerseFromRange(row generated.ListVersesByGlobalRangeRow) entity.Verse {
	return entity.Verse{
		ID:                 int(row.ID),
		SurahID:            int(row.SurahID),
		VerseNumber:        int(row.VerseNumber),
		VerseKey:           row.VerseKey,
		JuzNumber:          int(row.JuzNumber),
		PageNumber:         int(row.PageNumber),
		BismillahPre:       verseBismillahPre(int(row.SurahID), int(row.VerseNumber)),
		TextUthmani:        row.TextUthmani,
		TextUthmaniSimple:  row.TextUthmaniSimple,
		TextUthmaniTajweed: row.TextUthmaniTajweed,
		TextIndopak:        row.TextIndopak,
		TextImlaei:         row.TextImlaei,
		TextImlaeiSimple:   row.TextImlaeiSimple,
		TextQpcHafs:        row.TextQpcHafs,
		TranslationId:      row.TranslationID,
		TranslationEn:      row.TranslationEn,
		Transliteration:    row.Transliteration,
		Words:              row.Words,
		CreatedAt:          row.CreatedAt.Time,
	}
}

func mapVerseFromKey(row generated.GetVerseByKeyRow) entity.Verse {
	return entity.Verse{
		ID:                 int(row.ID),
		SurahID:            int(row.SurahID),
		VerseNumber:        int(row.VerseNumber),
		VerseKey:           row.VerseKey,
		JuzNumber:          int(row.JuzNumber),
		PageNumber:         int(row.PageNumber),
		BismillahPre:       verseBismillahPre(int(row.SurahID), int(row.VerseNumber)),
		TextUthmani:        row.TextUthmani,
		TextUthmaniSimple:  row.TextUthmaniSimple,
		TextUthmaniTajweed: row.TextUthmaniTajweed,
		TextIndopak:        row.TextIndopak,
		TextImlaei:         row.TextImlaei,
		TextImlaeiSimple:   row.TextImlaeiSimple,
		TextQpcHafs:        row.TextQpcHafs,
		TranslationId:      row.TranslationID,
		TranslationEn:      row.TranslationEn,
		Transliteration:    row.Transliteration,
		Words:              row.Words,
		CreatedAt:          row.CreatedAt.Time,
	}
}

func mapReciter(row generated.Reciter) entity.Reciter {
	return entity.Reciter{
		ID:             int(row.ID),
		Name:           row.Name,
		Style:          row.Style,
		SampleAudioURL: row.SampleAudioUrl,
		IsActive:       row.IsActive,
		CreatedAt:      row.CreatedAt.Time,
	}
}

func (r *quranRepository) CountHikmahVersePool(ctx context.Context, minChars, maxChars int) (int, error) {
	count, err := generated.New(r.pool).CountHikmahVersePool(ctx, generated.CountHikmahVersePoolParams{
		Column1: int32(minChars),
		Column2: int32(maxChars),
	})
	if err != nil {
		return 0, err
	}

	return int(count), nil
}

func (r *quranRepository) GetHikmahVersePoolEntry(
	ctx context.Context,
	minChars, maxChars, index int,
) (entity.HikmahVerse, bool, error) {
	row, err := generated.New(r.pool).GetHikmahVersePoolEntry(ctx, generated.GetHikmahVersePoolEntryParams{
		Column1: int32(minChars),
		Column2: int32(maxChars),
		Offset:  int32(index),
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return entity.HikmahVerse{}, false, nil
		}

		return entity.HikmahVerse{}, false, err
	}

	return entity.HikmahVerse{
		ID:            int(row.ID),
		VerseKey:      row.VerseKey,
		SurahID:       int(row.SurahID),
		VerseNumber:   int(row.VerseNumber),
		TranslationID: row.TranslationID,
		SurahName:     row.NameSimple,
	}, true, nil
}
