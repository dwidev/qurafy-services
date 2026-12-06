package repository

import (
	"context"
	"encoding/json"
	"errors"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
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
		result[i] = mapSurahFromQuran(row)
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

	return mapSurahFromQuranOne(row), true, nil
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
	rows, err := generated.New(r.pool).ListVersesByJuz(ctx, pgtype.Int2{Int16: int16(juz), Valid: true})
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
	rows, err := generated.New(r.pool).ListVersesByPage(ctx, pgtype.Int2{Int16: int16(page), Valid: true})
	if err != nil {
		return nil, err
	}

	result := make([]entity.Verse, len(rows))
	for i, row := range rows {
		result[i] = mapVerseFromPage(row)
	}

	return result, nil
}

func (r *quranRepository) ListVersesByKeys(ctx context.Context, verseKeys []string) ([]entity.Verse, error) {
	rows, err := generated.New(r.pool).ListVersesByKeys(ctx, verseKeys)
	if err != nil {
		return nil, err
	}

	result := make([]entity.Verse, len(rows))
	for i, row := range rows {
		result[i] = mapVerseFromSurah(row)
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

func (r *quranRepository) ListActiveReciters(ctx context.Context, filter ReciterFilter) ([]entity.Reciter, error) {
	rows, err := generated.New(r.pool).ListActiveReciters(ctx, generated.ListActiveRecitersParams{
		HasAyahAudio:    nullableBool(filter.HasAyahAudio),
		HasChapterAudio: nullableBool(filter.HasChapterAudio),
		MurattalOnly:    nullableBool(&filter.MurattalOnly),
	})
	if err != nil {
		return nil, err
	}

	result := make([]entity.Reciter, len(rows))
	for i, row := range rows {
		result[i] = mapListActiveRecitersRow(row)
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

func (r *quranRepository) ListReciterAudioChapters(ctx context.Context, reciterID int) ([]entity.AudioTrack, error) {
	rows, err := generated.New(r.pool).ListReciterAudioChapters(ctx, int16(reciterID))
	if err != nil {
		return nil, err
	}

	tracks := make([]entity.AudioTrack, len(rows))
	for i, row := range rows {
		tracks[i] = entity.AudioTrack{
			RecitationID:      int(row.ReciterID),
			ReciterName:       row.ReciterName,
			Style:             row.Style,
			ChapterID:         int(row.SurahID),
			ChapterName:       row.ChapterName,
			ChapterNameArabic: row.ChapterNameArabic,
			ChapterNameEn:     row.ChapterNameEn,
			ChapterNameId:     row.ChapterNameID,
			RevelationPlace:   row.RevelationPlace,
			VersesCount:       int(row.VersesCount),
			AudioURL:          row.AudioUrl,
			DurationMs:        int(row.DurationMs),
			Format:            "mp3",
		}
	}

	return tracks, nil
}

func (r *quranRepository) GetAudioTrackDetail(ctx context.Context, reciterID, surahID int) (entity.AudioTrackDetail, bool, error) {
	row, err := generated.New(r.pool).GetAudioTrackDetail(ctx, generated.GetAudioTrackDetailParams{
		ReciterID: int16(reciterID),
		SurahID:   int16(surahID),
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return entity.AudioTrackDetail{}, false, nil
		}
		return entity.AudioTrackDetail{}, false, err
	}

	verseTimings := json.RawMessage(row.VerseTimings)
	if len(verseTimings) == 0 {
		verseTimings = json.RawMessage("[]")
	}

	return entity.AudioTrackDetail{
		AudioTrack: entity.AudioTrack{
			RecitationID:      int(row.ReciterID),
			ReciterName:       row.ReciterName,
			Style:             row.Style,
			ChapterID:         int(row.SurahID),
			ChapterName:       row.ChapterName,
			ChapterNameArabic: row.ChapterNameArabic,
			ChapterNameEn:     row.ChapterNameEn,
			ChapterNameId:     row.ChapterNameID,
			RevelationPlace:   row.RevelationPlace,
			VersesCount:       int(row.VersesCount),
			AudioURL:          row.AudioUrl,
			DurationMs:        int(row.DurationMs),
			Format:            "mp3",
		},
		VerseTimings: verseTimings,
	}, true, nil
}

// mapSurahFromQuran memetakan baris quran.surahs. Bentuk kolomnya sebagian
// nullable (name_en, name_id, revelation_place, revelation_order, start_page,
// end_page) karena disinkronkan dari sumber luar, jadi nil diperlakukan
// sebagai nilai kosong/0 — sama seperti tampilan sebelumnya.
func mapSurahFromQuran(row generated.ListSurahsRow) entity.Surah {
	return entity.Surah{
		ID:              int(row.ID),
		NameArabic:      row.NameArabic,
		NameSimple:      row.NameSimple,
		NameEn:          derefString(row.NameEn),
		NameId:          derefString(row.NameID),
		RevelationPlace: derefString(row.RevelationPlace),
		RevelationOrder: derefInt2(row.RevelationOrder),
		BismillahPre:    row.BismillahPre,
		VersesCount:     int(row.VersesCount),
		StartPage:       derefInt2(row.StartPage),
		EndPage:         derefInt2(row.EndPage),
		CreatedAt:       row.CreatedAt.Time,
	}
}

// mapSurahFromQuranOne sama dengan mapSurahFromQuran, untuk GetSurahByID yang
// menghasilkan tipe row tersendiri meski kolomnya identik.
func mapSurahFromQuranOne(row generated.GetSurahByIDRow) entity.Surah {
	return entity.Surah{
		ID:              int(row.ID),
		NameArabic:      row.NameArabic,
		NameSimple:      row.NameSimple,
		NameEn:          derefString(row.NameEn),
		NameId:          derefString(row.NameID),
		RevelationPlace: derefString(row.RevelationPlace),
		RevelationOrder: derefInt2(row.RevelationOrder),
		BismillahPre:    row.BismillahPre,
		VersesCount:     int(row.VersesCount),
		StartPage:       derefInt2(row.StartPage),
		EndPage:         derefInt2(row.EndPage),
		CreatedAt:       row.CreatedAt.Time,
	}
}

// derefString mengubah kolom nullable hasil generate sqlc menjadi string biasa.
// Nil diperlakukan sebagai string kosong, sama seperti perilaku kolom lama di
// public.verses yang NOT NULL DEFAULT ”.
func derefString(s pgtype.Text) string {
	if !s.Valid {
		return ""
	}
	return s.String
}

// derefInt2 mengubah kolom smallint nullable menjadi int, dengan 0 untuk NULL.
func derefInt2(n pgtype.Int2) int {
	if !n.Valid {
		return 0
	}
	return int(n.Int16)
}

func mapVerseFromSurah(row generated.QuranVVerse) entity.Verse {
	return entity.Verse{
		ID:                 int(row.ID),
		SurahID:            int(row.SurahID),
		VerseNumber:        int(row.VerseNumber),
		VerseKey:           row.VerseKey,
		JuzNumber:          derefInt2(row.JuzNumber),
		PageNumber:         derefInt2(row.PageNumber),
		BismillahPre:       verseBismillahPre(int(row.SurahID), int(row.VerseNumber)),
		TextUthmani:        row.TextUthmani,
		TextUthmaniTajweed: derefString(row.TextUthmaniTajweed),
		TextIndopak:        derefString(row.TextIndopak),
		TextImlaei:         derefString(row.TextImlaei),
		TranslationId:      derefString(row.TranslationID),
		TranslationEn:      derefString(row.TranslationEn),
		Transliteration:    derefString(row.Transliteration),
		Words:              row.Words,
		CreatedAt:          row.CreatedAt.Time,
	}
}

func mapVerseFromJuz(row generated.QuranVVerse) entity.Verse {
	return entity.Verse{
		ID:                 int(row.ID),
		SurahID:            int(row.SurahID),
		VerseNumber:        int(row.VerseNumber),
		VerseKey:           row.VerseKey,
		JuzNumber:          derefInt2(row.JuzNumber),
		PageNumber:         derefInt2(row.PageNumber),
		BismillahPre:       verseBismillahPre(int(row.SurahID), int(row.VerseNumber)),
		TextUthmani:        row.TextUthmani,
		TextUthmaniTajweed: derefString(row.TextUthmaniTajweed),
		TextIndopak:        derefString(row.TextIndopak),
		TextImlaei:         derefString(row.TextImlaei),
		TranslationId:      derefString(row.TranslationID),
		TranslationEn:      derefString(row.TranslationEn),
		Transliteration:    derefString(row.Transliteration),
		Words:              row.Words,
		CreatedAt:          row.CreatedAt.Time,
	}
}

func mapVerseFromPage(row generated.QuranVVerse) entity.Verse {
	return entity.Verse{
		ID:                 int(row.ID),
		SurahID:            int(row.SurahID),
		VerseNumber:        int(row.VerseNumber),
		VerseKey:           row.VerseKey,
		JuzNumber:          derefInt2(row.JuzNumber),
		PageNumber:         derefInt2(row.PageNumber),
		BismillahPre:       verseBismillahPre(int(row.SurahID), int(row.VerseNumber)),
		TextUthmani:        row.TextUthmani,
		TextUthmaniTajweed: derefString(row.TextUthmaniTajweed),
		TextIndopak:        derefString(row.TextIndopak),
		TextImlaei:         derefString(row.TextImlaei),
		TranslationId:      derefString(row.TranslationID),
		TranslationEn:      derefString(row.TranslationEn),
		Transliteration:    derefString(row.Transliteration),
		Words:              row.Words,
		CreatedAt:          row.CreatedAt.Time,
	}
}

func mapVerseFromRange(row generated.QuranVVerse) entity.Verse {
	return entity.Verse{
		ID:                 int(row.ID),
		SurahID:            int(row.SurahID),
		VerseNumber:        int(row.VerseNumber),
		VerseKey:           row.VerseKey,
		JuzNumber:          derefInt2(row.JuzNumber),
		PageNumber:         derefInt2(row.PageNumber),
		BismillahPre:       verseBismillahPre(int(row.SurahID), int(row.VerseNumber)),
		TextUthmani:        row.TextUthmani,
		TextUthmaniTajweed: derefString(row.TextUthmaniTajweed),
		TextIndopak:        derefString(row.TextIndopak),
		TextImlaei:         derefString(row.TextImlaei),
		TranslationId:      derefString(row.TranslationID),
		TranslationEn:      derefString(row.TranslationEn),
		Transliteration:    derefString(row.Transliteration),
		Words:              row.Words,
		CreatedAt:          row.CreatedAt.Time,
	}
}

func mapVerseFromKey(row generated.QuranVVerse) entity.Verse {
	return entity.Verse{
		ID:                 int(row.ID),
		SurahID:            int(row.SurahID),
		VerseNumber:        int(row.VerseNumber),
		VerseKey:           row.VerseKey,
		JuzNumber:          derefInt2(row.JuzNumber),
		PageNumber:         derefInt2(row.PageNumber),
		BismillahPre:       verseBismillahPre(int(row.SurahID), int(row.VerseNumber)),
		TextUthmani:        row.TextUthmani,
		TextUthmaniTajweed: derefString(row.TextUthmaniTajweed),
		TextIndopak:        derefString(row.TextIndopak),
		TextImlaei:         derefString(row.TextImlaei),
		TranslationId:      derefString(row.TranslationID),
		TranslationEn:      derefString(row.TranslationEn),
		Transliteration:    derefString(row.Transliteration),
		Words:              row.Words,
		CreatedAt:          row.CreatedAt.Time,
	}
}

// nullableBool menerjemahkan pointer filter menjadi argumen SQL opsional.
func nullableBool(value *bool) pgtype.Bool {
	if value == nil {
		return pgtype.Bool{}
	}

	return pgtype.Bool{Bool: *value, Valid: true}
}

func mapReciter(row generated.GetReciterByIDRow) entity.Reciter {
	return entity.Reciter{
		ID:             int(row.ID),
		Name:           row.Name,
		Style:          row.Style,
		SampleAudioURL: row.SampleAudioUrl,
		IsActive:       row.IsActive,
		HasAyahAudio:   row.HasAyahAudio,
		CreatedAt:      row.CreatedAt.Time,
	}
}

func mapListActiveRecitersRow(row generated.ListActiveRecitersRow) entity.Reciter {
	return entity.Reciter{
		ID:              int(row.ID),
		Name:            row.Name,
		Style:           row.Style,
		SampleAudioURL:  row.SampleAudioUrl,
		IsActive:        row.IsActive,
		HasAyahAudio:    row.HasAyahAudio,
		HasChapterAudio: row.HasChapterAudio,
		CreatedAt:       row.CreatedAt.Time,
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
		TranslationID: derefString(row.TranslationID),
		SurahName:     row.NameSimple,
	}, true, nil
}

func (r *quranRepository) GetMushafPage(ctx context.Context, page int) (entity.MushafPage, bool, error) {
	row, err := generated.New(r.pool).GetMushafPage(ctx, int16(page))
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return entity.MushafPage{}, false, nil
		}
		return entity.MushafPage{}, false, err
	}

	return entity.MushafPage{
		PageNumber:   int(row.PageNumber),
		JuzNumber:    int(row.JuzNumber),
		SurahsOnPage: row.SurahsOnPage,
		Lines:        row.Lines,
	}, true, nil
}

func (r *quranRepository) ListVerseTranslationsByKeys(ctx context.Context, verseKeys []string) ([]entity.VerseTranslation, error) {
	rows, err := generated.New(r.pool).ListVerseTranslationsByKeys(ctx, verseKeys)
	if err != nil {
		return nil, err
	}

	result := make([]entity.VerseTranslation, len(rows))
	for i, row := range rows {
		result[i] = entity.VerseTranslation{
			VerseKey:   row.VerseKey,
			ResourceID: int(row.ResourceID),
			Text:       row.Text,
		}
	}

	return result, nil
}

func (r *quranRepository) ListTranslationResources(ctx context.Context) ([]entity.TranslationResource, error) {
	rows, err := generated.New(r.pool).ListTranslationResources(ctx)
	if err != nil {
		return nil, err
	}

	resources := make([]entity.TranslationResource, len(rows))
	for i, row := range rows {
		resources[i] = entity.TranslationResource{
			ResourceID:  int(row.ResourceID),
			Name:        row.Name,
			Language:    derefString(row.Language),
			Author:      row.Author,
			Attribution: row.Attribution,
		}
	}

	return resources, nil
}

func (r *quranRepository) GetTafsirByVerseKey(ctx context.Context, verseKey string) (entity.Tafsir, bool, error) {
	row, err := generated.New(r.pool).GetTafsirByVerseKey(ctx, verseKey)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return entity.Tafsir{}, false, nil
		}
		return entity.Tafsir{}, false, err
	}

	from := verseKey
	if row.GroupVerseKeyFrom.Valid {
		from = row.GroupVerseKeyFrom.String
	}
	to := from
	if row.GroupVerseKeyTo.Valid {
		to = row.GroupVerseKeyTo.String
	}

	return entity.Tafsir{
		ResourceID:   int(row.ResourceID),
		Name:         row.Name,
		Language:     row.Language,
		Author:       row.Author,
		Attribution:  row.Attribution,
		VerseKeyFrom: from,
		VerseKeyTo:   to,
		VersesCount:  int(row.GroupVersesCount),
		Text:         row.Text,
	}, true, nil
}
