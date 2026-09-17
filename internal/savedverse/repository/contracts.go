package repository

import (
	"context"

	"qurafy-services/internal/savedverse/entity"
)

type SavedVerseRepository interface {
	FindByID(ctx context.Context, userID, id string) (entity.SavedVerse, bool, error)
	FindByTypeAndVerse(ctx context.Context, userID string, surahNumber, verseNumber int, verseType entity.SavedVerseType) (entity.SavedVerse, bool, error)
	List(ctx context.Context, userID string, verseType *entity.SavedVerseType, limit, offset int) ([]entity.SavedVerse, error)
	Count(ctx context.Context, userID string, verseType *entity.SavedVerseType) (int, error)
	UpsertBookmark(ctx context.Context, verse entity.SavedVerse) (entity.SavedVerse, error)
	InsertFavorite(ctx context.Context, verse entity.SavedVerse) (entity.SavedVerse, error)
	DeleteByID(ctx context.Context, userID, id string) error
	DeleteByTypeAndVerse(ctx context.Context, userID string, surahNumber, verseNumber int, verseType entity.SavedVerseType) error
	UpdateNote(ctx context.Context, userID, id, note string) (entity.SavedVerse, error)
	ListStatusBySurah(ctx context.Context, userID string, surahNumber int) (favorites []int, bookmarked []int, err error)
}
