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

	v, _, err := r.FindByID(ctx, verse.UserID, uuid.UUID(row.ID.Bytes).String())
	return v, err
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

	v, _, err := r.FindByID(ctx, verse.UserID, uuid.UUID(row.ID.Bytes).String())
	return v, err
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

	_, err = generated.New(r.pool).UpdateSavedVerseNote(ctx, generated.UpdateSavedVerseNoteParams{
		ID:     verseID,
		UserID: uid,
		Note:   pgtype.Text{String: note, Valid: true},
	})
	if err != nil {
		return entity.SavedVerse{}, err
	}

	v, _, err := r.FindByID(ctx, userID, id)
	return v, err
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

func mapSavedVerse(row generated.UserSavedVerse) entity.SavedVerse {
	var notePtr *string
	if row.Note.Valid {
		n := row.Note.String
		notePtr = &n
	}

	return entity.SavedVerse{
		ID:          uuid.UUID(row.ID.Bytes).String(),
		UserID:      uuid.UUID(row.UserID.Bytes).String(),
		SurahNumber: int(row.SurahNumber),
		VerseNumber: int(row.VerseNumber),
		VerseKey:    row.VerseKey,
		PageNumber:  int(row.PageNumber),
		JuzNumber:   int(row.JuzNumber),
		SurahName:   row.SurahName,
		Type:        entity.SavedVerseType(row.Type),
		Note:        notePtr,
		CreatedAt:   row.CreatedAt.Time,
		UpdatedAt:   row.UpdatedAt.Time,
	}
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
