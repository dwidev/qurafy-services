package repository

import (
	"context"

	"qurafy-services/internal/quran/entity"
)

type QuranRepository interface {
	ListSurahs(ctx context.Context) ([]entity.Surah, error)
	GetSurahByID(ctx context.Context, id int) (entity.Surah, bool, error)
	ListVersesBySurah(ctx context.Context, surahID int) ([]entity.Verse, error)
	ListVersesByJuz(ctx context.Context, juz int) ([]entity.Verse, error)
	ListVersesByPage(ctx context.Context, page int) ([]entity.Verse, error)
	ListVersesByGlobalRange(ctx context.Context, fromID, toID int) ([]entity.Verse, error)
	GetVerseByKey(ctx context.Context, verseKey string) (entity.Verse, bool, error)
	ListActiveReciters(ctx context.Context) ([]entity.Reciter, error)
	GetReciterByID(ctx context.Context, id int) (entity.Reciter, bool, error)
	GetSurahAudioTiming(ctx context.Context, reciterID, surahID int) (entity.SurahAudioTiming, bool, error)
}
