package repository

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"qurafy-services/db/generated"
	"qurafy-services/internal/savedverse/entity"
)

type savedVerseRepository struct {
	pool *pgxpool.Pool
}

func NewSavedVerseRepository(pool *pgxpool.Pool) SavedVerseRepository {
	return &savedVerseRepository{pool: pool}
}

func (r *savedVerseRepository) FindByID(ctx context.Context, userID, id string) (entity.SavedVerse, bool, error) {
	uid, err := parseUUID(userID)
	if err != nil {
		return entity.SavedVerse{}, false, err
	}
	verseID, err := parseUUID(id)
	if err != nil {
		return entity.SavedVerse{}, false, err
	}

	row, err := generated.New(r.pool).GetSavedVerseByID(ctx, generated.GetSavedVerseByIDParams{
		ID:     verseID,
		UserID: uid,
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return entity.SavedVerse{}, false, nil
		}
		return entity.SavedVerse{}, false, err
	}

	return mapGetSavedVerseByIDRow(row), true, nil
}

func (r *savedVerseRepository) FindByTypeAndVerse(ctx context.Context, userID string, surahNumber, verseNumber int, verseType entity.SavedVerseType) (entity.SavedVerse, bool, error) {
	uid, err := parseUUID(userID)
	if err != nil {
		return entity.SavedVerse{}, false, err
	}

	row, err := generated.New(r.pool).GetSavedVerseByTypeAndVerse(ctx, generated.GetSavedVerseByTypeAndVerseParams{
		UserID:      uid,
		SurahNumber: int32(surahNumber),
		VerseNumber: int32(verseNumber),
		Type:        generated.SavedVerseType(verseType),
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return entity.SavedVerse{}, false, nil
		}
		return entity.SavedVerse{}, false, err
	}

	return mapGetSavedVerseByTypeAndVerseRow(row), true, nil
}

func (r *savedVerseRepository) List(ctx context.Context, userID string, verseType *entity.SavedVerseType, limit, offset int) ([]entity.SavedVerse, error) {
	uid, err := parseUUID(userID)
	if err != nil {
		return nil, err
	}

	var nullType generated.NullSavedVerseType
	if verseType != nil {
		nullType = generated.NullSavedVerseType{
			SavedVerseType: generated.SavedVerseType(*verseType),
			Valid:          true,
		}
	}

	rows, err := generated.New(r.pool).ListSavedVerses(ctx, generated.ListSavedVersesParams{
		UserID: uid,
		Type:   nullType,
		Limit:  int32(limit),
		Offset: int32(offset),
	})
	if err != nil {
		return nil, err
	}

	items := make([]entity.SavedVerse, len(rows))
	for i, row := range rows {
		items[i] = mapListSavedVersesRow(row)
	}
	return items, nil
}

func (r *savedVerseRepository) Count(ctx context.Context, userID string, verseType *entity.SavedVerseType) (int, error) {
	uid, err := parseUUID(userID)
	if err != nil {
		return 0, err
	}

	var nullType generated.NullSavedVerseType
	if verseType != nil {
		nullType = generated.NullSavedVerseType{
			SavedVerseType: generated.SavedVerseType(*verseType),
			Valid:          true,
		}
	}

	count, err := generated.New(r.pool).CountSavedVerses(ctx, generated.CountSavedVersesParams{
		UserID: uid,
		Type:   nullType,
	})
	if err != nil {
		return 0, err
	}
	return int(count), nil
}

func (r *savedVerseRepository) UpsertBookmark(ctx context.Context, verse entity.SavedVerse) (entity.SavedVerse, error) {
	uid, err := parseUUID(verse.UserID)
	if err != nil {
		return entity.SavedVerse{}, err
	}

	var noteText pgtype.Text
	if verse.Note != nil {
		noteText = pgtype.Text{String: *verse.Note, Valid: true}
	}

	// The query joins the written row to its verse text, so the returned row is
	// already complete: no read-back round-trip.
	row, err := generated.New(r.pool).UpsertSavedVerseBookmark(ctx, generated.UpsertSavedVerseBookmarkParams{
		UserID:      uid,
		SurahNumber: int32(verse.SurahNumber),
		VerseNumber: int32(verse.VerseNumber),
		VerseKey:    verse.VerseKey,
		PageNumber:  int32(verse.PageNumber),
		JuzNumber:   int32(verse.JuzNumber),
		SurahName:   verse.SurahName,
		Note:        noteText,
	})
	if err != nil {
		return entity.SavedVerse{}, err
	}

	return savedVerseFromUpsertBookmarkRow(row), nil
}

func (r *savedVerseRepository) InsertFavorite(ctx context.Context, verse entity.SavedVerse) (entity.SavedVerse, error) {
	uid, err := parseUUID(verse.UserID)
	if err != nil {
		return entity.SavedVerse{}, err
	}

	row, err := generated.New(r.pool).InsertSavedVerseFavorite(ctx, generated.InsertSavedVerseFavoriteParams{
		UserID:      uid,
		SurahNumber: int32(verse.SurahNumber),
		VerseNumber: int32(verse.VerseNumber),
		VerseKey:    verse.VerseKey,
		PageNumber:  int32(verse.PageNumber),
		JuzNumber:   int32(verse.JuzNumber),
		SurahName:   verse.SurahName,
	})
	if err != nil {
		return entity.SavedVerse{}, err
	}

	return savedVerseFromInsertFavoriteRow(row), nil
}

func (r *savedVerseRepository) DeleteByID(ctx context.Context, userID, id string) error {
	uid, err := parseUUID(userID)
	if err != nil {
		return err
	}
	verseID, err := parseUUID(id)
	if err != nil {
		return err
	}

	return generated.New(r.pool).DeleteSavedVerseByID(ctx, generated.DeleteSavedVerseByIDParams{
		ID:     verseID,
		UserID: uid,
	})
}

func (r *savedVerseRepository) DeleteByVerse(ctx context.Context, userID string, surahNumber, verseNumber int, verseType *entity.SavedVerseType) error {
	uid, err := parseUUID(userID)
	if err != nil {
		return err
	}

	var nullType generated.NullSavedVerseType
	if verseType != nil {
		nullType = generated.NullSavedVerseType{
			SavedVerseType: generated.SavedVerseType(*verseType),
			Valid:          true,
		}
	}

	return generated.New(r.pool).DeleteSavedVerseByVerse(ctx, generated.DeleteSavedVerseByVerseParams{
		UserID:      uid,
		SurahNumber: int32(surahNumber),
		VerseNumber: int32(verseNumber),
		Type:        nullType,
	})
}

func (r *savedVerseRepository) UpdateNote(ctx context.Context, userID, id, note string) (entity.SavedVerse, error) {
	uid, err := parseUUID(userID)
	if err != nil {
		return entity.SavedVerse{}, err
	}
	verseID, err := parseUUID(id)
	if err != nil {
		return entity.SavedVerse{}, err
	}

	// The query joins the updated row to its verse text, so the returned row is
	// already complete: no read-back round-trip. A row that no longer matches is
	// a no-op CTE, which the SELECT reports as no rows.
	row, err := generated.New(r.pool).UpdateSavedVerseNote(ctx, generated.UpdateSavedVerseNoteParams{
		ID:     verseID,
		UserID: uid,
		Note:   pgtype.Text{String: note, Valid: true},
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return entity.SavedVerse{}, nil
		}

		return entity.SavedVerse{}, err
	}

	return savedVerseFromUpdateNoteRow(row), nil
}

func (r *savedVerseRepository) ListStatusBySurah(ctx context.Context, userID string, surahNumber int) (favorites []int, bookmarked []int, err error) {
	uid, err := parseUUID(userID)
	if err != nil {
		return nil, nil, err
	}

	rows, err := generated.New(r.pool).ListSavedVersesStatusBySurah(ctx, generated.ListSavedVersesStatusBySurahParams{
		UserID:      uid,
		SurahNumber: int32(surahNumber),
	})
	if err != nil {
		return nil, nil, err
	}

	favorites = make([]int, 0)
	bookmarked = make([]int, 0)
	for _, row := range rows {
		if row.Type == generated.SavedVerseTypeFavorite {
			favorites = append(favorites, int(row.VerseNumber))
		} else if row.Type == generated.SavedVerseTypeBookmark {
			bookmarked = append(bookmarked, int(row.VerseNumber))
		}
	}
	return favorites, bookmarked, nil
}

func parseUUID(value string) (pgtype.UUID, error) {
	id, err := uuid.Parse(value)
	if err != nil {
		return pgtype.UUID{}, err
	}
	return pgtype.UUID{Bytes: id, Valid: true}, nil
}

func mapGetSavedVerseByIDRow(row generated.GetSavedVerseByIDRow) entity.SavedVerse {
	var notePtr *string
	if row.Note.Valid {
		n := row.Note.String
		notePtr = &n
	}

	return entity.SavedVerse{
		ID:                 uuid.UUID(row.ID.Bytes).String(),
		UserID:             uuid.UUID(row.UserID.Bytes).String(),
		SurahNumber:        int(row.SurahNumber),
		VerseNumber:        int(row.VerseNumber),
		VerseKey:           row.VerseKey,
		PageNumber:         int(row.PageNumber),
		JuzNumber:          int(row.JuzNumber),
		SurahName:          row.SurahName,
		Type:               entity.SavedVerseType(row.Type),
		Note:               notePtr,
		TextUthmani:        row.TextUthmani.String,
		TextIndopak:        row.TextIndopak.String,
		TextImlaei:         row.TextImlaei.String,
		TextUthmaniSimple:  row.TextUthmaniSimple.String,
		TextUthmaniTajweed: row.TextUthmaniTajweed.String,
		TranslationID:      row.TranslationID.String,
		TranslationEn:      row.TranslationEn.String,
		Transliteration:    row.Transliteration.String,
		CreatedAt:          row.CreatedAt.Time,
		UpdatedAt:          row.UpdatedAt.Time,
	}
}

func mapGetSavedVerseByTypeAndVerseRow(row generated.GetSavedVerseByTypeAndVerseRow) entity.SavedVerse {
	var notePtr *string
	if row.Note.Valid {
		n := row.Note.String
		notePtr = &n
	}

	return entity.SavedVerse{
		ID:                 uuid.UUID(row.ID.Bytes).String(),
		UserID:             uuid.UUID(row.UserID.Bytes).String(),
		SurahNumber:        int(row.SurahNumber),
		VerseNumber:        int(row.VerseNumber),
		VerseKey:           row.VerseKey,
		PageNumber:         int(row.PageNumber),
		JuzNumber:          int(row.JuzNumber),
		SurahName:          row.SurahName,
		Type:               entity.SavedVerseType(row.Type),
		Note:               notePtr,
		TextUthmani:        row.TextUthmani.String,
		TextIndopak:        row.TextIndopak.String,
		TextImlaei:         row.TextImlaei.String,
		TextUthmaniSimple:  row.TextUthmaniSimple.String,
		TextUthmaniTajweed: row.TextUthmaniTajweed.String,
		TranslationID:      row.TranslationID.String,
		TranslationEn:      row.TranslationEn.String,
		Transliteration:    row.Transliteration.String,
		CreatedAt:          row.CreatedAt.Time,
		UpdatedAt:          row.UpdatedAt.Time,
	}
}

func mapListSavedVersesRow(row generated.ListSavedVersesRow) entity.SavedVerse {
	var notePtr *string
	if row.Note.Valid {
		n := row.Note.String
		notePtr = &n
	}

	return entity.SavedVerse{
		ID:                 uuid.UUID(row.ID.Bytes).String(),
		UserID:             uuid.UUID(row.UserID.Bytes).String(),
		SurahNumber:        int(row.SurahNumber),
		VerseNumber:        int(row.VerseNumber),
		VerseKey:           row.VerseKey,
		PageNumber:         int(row.PageNumber),
		JuzNumber:          int(row.JuzNumber),
		SurahName:          row.SurahName,
		Type:               entity.SavedVerseType(row.Type),
		Note:               notePtr,
		TextUthmani:        row.TextUthmani.String,
		TextIndopak:        row.TextIndopak.String,
		TextImlaei:         row.TextImlaei.String,
		TextUthmaniSimple:  row.TextUthmaniSimple.String,
		TextUthmaniTajweed: row.TextUthmaniTajweed.String,
		TranslationID:      row.TranslationID.String,
		TranslationEn:      row.TranslationEn.String,
		Transliteration:    row.Transliteration.String,
		CreatedAt:          row.CreatedAt.Time,
		UpdatedAt:          row.UpdatedAt.Time,
	}
}

// The three write queries return the saved row joined with its verse text,
// identical in shape to GetSavedVerseByIDRow. They funnel into one assembler so
// the verse columns are mapped in one place.
func savedVerseFromUpsertBookmarkRow(row generated.UpsertSavedVerseBookmarkRow) entity.SavedVerse {
	return assembleSavedVerse(
		row.ID, row.UserID, row.SurahNumber, row.VerseNumber, row.VerseKey,
		row.PageNumber, row.JuzNumber, row.SurahName, row.Type, row.Note,
		row.CreatedAt, row.UpdatedAt,
		row.TextUthmani, row.TextIndopak, row.TextImlaei, row.TextUthmaniSimple,
		row.TextUthmaniTajweed, row.TranslationID, row.TranslationEn, row.Transliteration,
	)
}

func savedVerseFromInsertFavoriteRow(row generated.InsertSavedVerseFavoriteRow) entity.SavedVerse {
	return assembleSavedVerse(
		row.ID, row.UserID, row.SurahNumber, row.VerseNumber, row.VerseKey,
		row.PageNumber, row.JuzNumber, row.SurahName, row.Type, row.Note,
		row.CreatedAt, row.UpdatedAt,
		row.TextUthmani, row.TextIndopak, row.TextImlaei, row.TextUthmaniSimple,
		row.TextUthmaniTajweed, row.TranslationID, row.TranslationEn, row.Transliteration,
	)
}

func savedVerseFromUpdateNoteRow(row generated.UpdateSavedVerseNoteRow) entity.SavedVerse {
	return assembleSavedVerse(
		row.ID, row.UserID, row.SurahNumber, row.VerseNumber, row.VerseKey,
		row.PageNumber, row.JuzNumber, row.SurahName, row.Type, row.Note,
		row.CreatedAt, row.UpdatedAt,
		row.TextUthmani, row.TextIndopak, row.TextImlaei, row.TextUthmaniSimple,
		row.TextUthmaniTajweed, row.TranslationID, row.TranslationEn, row.Transliteration,
	)
}

func assembleSavedVerse(
	id, userID pgtype.UUID,
	surahNumber, verseNumber int32,
	verseKey string,
	pageNumber, juzNumber int32,
	surahName string,
	verseType generated.SavedVerseType,
	note pgtype.Text,
	createdAt, updatedAt pgtype.Timestamptz,
	textUthmani, textIndopak, textImlaei, textUthmaniSimple, textUthmaniTajweed pgtype.Text,
	translationID, translationEn, transliteration pgtype.Text,
) entity.SavedVerse {
	var notePtr *string
	if note.Valid {
		n := note.String
		notePtr = &n
	}

	return entity.SavedVerse{
		ID:                 uuid.UUID(id.Bytes).String(),
		UserID:             uuid.UUID(userID.Bytes).String(),
		SurahNumber:        int(surahNumber),
		VerseNumber:        int(verseNumber),
		VerseKey:           verseKey,
		PageNumber:         int(pageNumber),
		JuzNumber:          int(juzNumber),
		SurahName:          surahName,
		Type:               entity.SavedVerseType(verseType),
		Note:               notePtr,
		TextUthmani:        textUthmani.String,
		TextIndopak:        textIndopak.String,
		TextImlaei:         textImlaei.String,
		TextUthmaniSimple:  textUthmaniSimple.String,
		TextUthmaniTajweed: textUthmaniTajweed.String,
		TranslationID:      translationID.String,
		TranslationEn:      translationEn.String,
		Transliteration:    transliteration.String,
		CreatedAt:          createdAt.Time,
		UpdatedAt:          updatedAt.Time,
	}
}
