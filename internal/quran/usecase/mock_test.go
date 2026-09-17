package usecase_test

import (
	"context"
	"encoding/json"

	"qurafy-services/internal/quran/entity"
	"qurafy-services/internal/quran/repository"
)

type mockQuranRepository struct {
	listSurahsFn              func(ctx context.Context) ([]entity.Surah, error)
	getSurahByIDFn            func(ctx context.Context, id int) (entity.Surah, bool, error)
	listVersesBySurahFn       func(ctx context.Context, surahID int) ([]entity.Verse, error)
	listVersesByJuzFn         func(ctx context.Context, juz int) ([]entity.Verse, error)
	listVersesByPageFn        func(ctx context.Context, page int) ([]entity.Verse, error)
	listVersesByGlobalRangeFn func(ctx context.Context, fromID, toID int) ([]entity.Verse, error)
	getVerseByKeyFn           func(ctx context.Context, verseKey string) (entity.Verse, bool, error)
	listActiveRecitersFn      func(ctx context.Context) ([]entity.Reciter, error)
	getReciterByIDFn          func(ctx context.Context, id int) (entity.Reciter, bool, error)
	getSurahAudioTimingFn     func(ctx context.Context, reciterID, surahID int) (entity.SurahAudioTiming, bool, error)
}

var _ repository.QuranRepository = (*mockQuranRepository)(nil)

func (m *mockQuranRepository) ListSurahs(ctx context.Context) ([]entity.Surah, error) {
	if m.listSurahsFn != nil {
		return m.listSurahsFn(ctx)
	}
	return nil, nil
}

func (m *mockQuranRepository) GetSurahByID(ctx context.Context, id int) (entity.Surah, bool, error) {
	if m.getSurahByIDFn != nil {
		return m.getSurahByIDFn(ctx, id)
	}
	return entity.Surah{}, false, nil
}

func (m *mockQuranRepository) ListVersesBySurah(ctx context.Context, surahID int) ([]entity.Verse, error) {
	if m.listVersesBySurahFn != nil {
		return m.listVersesBySurahFn(ctx, surahID)
	}
	return nil, nil
}

func (m *mockQuranRepository) ListVersesByJuz(ctx context.Context, juz int) ([]entity.Verse, error) {
	if m.listVersesByJuzFn != nil {
		return m.listVersesByJuzFn(ctx, juz)
	}
	return nil, nil
}

func (m *mockQuranRepository) ListVersesByPage(ctx context.Context, page int) ([]entity.Verse, error) {
	if m.listVersesByPageFn != nil {
		return m.listVersesByPageFn(ctx, page)
	}
	return nil, nil
}

func (m *mockQuranRepository) ListVersesByGlobalRange(ctx context.Context, fromID, toID int) ([]entity.Verse, error) {
	if m.listVersesByGlobalRangeFn != nil {
		return m.listVersesByGlobalRangeFn(ctx, fromID, toID)
	}
	return nil, nil
}

func (m *mockQuranRepository) GetVerseByKey(ctx context.Context, verseKey string) (entity.Verse, bool, error) {
	if m.getVerseByKeyFn != nil {
		return m.getVerseByKeyFn(ctx, verseKey)
	}
	return entity.Verse{}, false, nil
}

func (m *mockQuranRepository) ListActiveReciters(ctx context.Context) ([]entity.Reciter, error) {
	if m.listActiveRecitersFn != nil {
		return m.listActiveRecitersFn(ctx)
	}
	return nil, nil
}

func (m *mockQuranRepository) GetReciterByID(ctx context.Context, id int) (entity.Reciter, bool, error) {
	if m.getReciterByIDFn != nil {
		return m.getReciterByIDFn(ctx, id)
	}
	return entity.Reciter{}, false, nil
}

func (m *mockQuranRepository) GetSurahAudioTiming(ctx context.Context, reciterID, surahID int) (entity.SurahAudioTiming, bool, error) {
	if m.getSurahAudioTimingFn != nil {
		return m.getSurahAudioTimingFn(ctx, reciterID, surahID)
	}
	return entity.SurahAudioTiming{}, false, nil
}

type mockQuranClient struct {
	chaptersFn          func(ctx context.Context) (json.RawMessage, error)
	versesByChapterFn   func(ctx context.Context, chapter, page, perPage, audioRecitationID int) (json.RawMessage, error)
	versesByJuzFn       func(ctx context.Context, juz, audioRecitationID int) (json.RawMessage, error)
	versesByRangeFn     func(ctx context.Context, fromKey, toKey string, audioRecitationID int) (json.RawMessage, error)
	recitationsFn       func(ctx context.Context, language string) (json.RawMessage, error)
	chapterRecitationFn func(ctx context.Context, recitationID, chapter int) (json.RawMessage, error)
	ayahRecitationFn    func(ctx context.Context, recitationID int, verseKey string) (json.RawMessage, error)
}

func (m *mockQuranClient) Chapters(ctx context.Context) (json.RawMessage, error) {
	if m.chaptersFn != nil {
		return m.chaptersFn(ctx)
	}
	return nil, nil
}

func (m *mockQuranClient) VersesByChapter(ctx context.Context, chapter, page, perPage, audioRecitationID int) (json.RawMessage, error) {
	if m.versesByChapterFn != nil {
		return m.versesByChapterFn(ctx, chapter, page, perPage, audioRecitationID)
	}
	return nil, nil
}

func (m *mockQuranClient) VersesByJuz(ctx context.Context, juz, audioRecitationID int) (json.RawMessage, error) {
	if m.versesByJuzFn != nil {
		return m.versesByJuzFn(ctx, juz, audioRecitationID)
	}
	return nil, nil
}

func (m *mockQuranClient) VersesByRange(ctx context.Context, fromKey, toKey string, audioRecitationID int) (json.RawMessage, error) {
	if m.versesByRangeFn != nil {
		return m.versesByRangeFn(ctx, fromKey, toKey, audioRecitationID)
	}
	return nil, nil
}

func (m *mockQuranClient) Recitations(ctx context.Context, language string) (json.RawMessage, error) {
	if m.recitationsFn != nil {
		return m.recitationsFn(ctx, language)
	}
	return nil, nil
}

func (m *mockQuranClient) ChapterRecitation(ctx context.Context, recitationID, chapter int) (json.RawMessage, error) {
	if m.chapterRecitationFn != nil {
		return m.chapterRecitationFn(ctx, recitationID, chapter)
	}
	return nil, nil
}

func (m *mockQuranClient) AyahRecitation(ctx context.Context, recitationID int, verseKey string) (json.RawMessage, error) {
	if m.ayahRecitationFn != nil {
		return m.ayahRecitationFn(ctx, recitationID, verseKey)
	}
	return nil, nil
}
