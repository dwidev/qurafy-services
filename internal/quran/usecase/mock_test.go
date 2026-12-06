package usecase_test

import (
	"context"

	"qurafy-services/internal/quran/entity"
	"qurafy-services/internal/quran/repository"
)

type mockQuranRepository struct {
	listSurahsFn                  func(ctx context.Context) ([]entity.Surah, error)
	getSurahByIDFn                func(ctx context.Context, id int) (entity.Surah, bool, error)
	listVersesBySurahFn           func(ctx context.Context, surahID int) ([]entity.Verse, error)
	listVersesByJuzFn             func(ctx context.Context, juz int) ([]entity.Verse, error)
	listVersesByPageFn            func(ctx context.Context, page int) ([]entity.Verse, error)
	listVersesByGlobalRangeFn     func(ctx context.Context, fromID, toID int) ([]entity.Verse, error)
	getVerseByKeyFn               func(ctx context.Context, verseKey string) (entity.Verse, bool, error)
	listActiveRecitersFn          func(ctx context.Context, filter repository.ReciterFilter) ([]entity.Reciter, error)
	getReciterByIDFn              func(ctx context.Context, id int) (entity.Reciter, bool, error)
	getAudioTrackDetailFn         func(ctx context.Context, reciterID, surahID int) (entity.AudioTrackDetail, bool, error)
	listReciterAudioChaptersFn    func(ctx context.Context, reciterID int) ([]entity.AudioTrack, error)
	getMushafPageFn               func(ctx context.Context, page int) (entity.MushafPage, bool, error)
	listVerseTranslationsByKeysFn func(ctx context.Context, verseKeys []string) ([]entity.VerseTranslation, error)
	listTranslationResourcesFn    func(ctx context.Context) ([]entity.TranslationResource, error)
	getTafsirByVerseKeyFn         func(ctx context.Context, verseKey string) (entity.Tafsir, bool, error)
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

func (m *mockQuranRepository) ListVersesByKeys(context.Context, []string) ([]entity.Verse, error) {
	return nil, nil
}

func (m *mockQuranRepository) GetVerseByKey(ctx context.Context, verseKey string) (entity.Verse, bool, error) {
	if m.getVerseByKeyFn != nil {
		return m.getVerseByKeyFn(ctx, verseKey)
	}
	return entity.Verse{}, false, nil
}

func (m *mockQuranRepository) ListActiveReciters(ctx context.Context, filter repository.ReciterFilter) ([]entity.Reciter, error) {
	if m.listActiveRecitersFn != nil {
		return m.listActiveRecitersFn(ctx, filter)
	}
	return nil, nil
}

func (m *mockQuranRepository) GetReciterByID(ctx context.Context, id int) (entity.Reciter, bool, error) {
	if m.getReciterByIDFn != nil {
		return m.getReciterByIDFn(ctx, id)
	}
	return entity.Reciter{}, false, nil
}

func (m *mockQuranRepository) GetAudioTrackDetail(ctx context.Context, reciterID, surahID int) (entity.AudioTrackDetail, bool, error) {
	if m.getAudioTrackDetailFn != nil {
		return m.getAudioTrackDetailFn(ctx, reciterID, surahID)
	}
	return entity.AudioTrackDetail{}, false, nil
}

func (m *mockQuranRepository) ListReciterAudioChapters(ctx context.Context, reciterID int) ([]entity.AudioTrack, error) {
	if m.listReciterAudioChaptersFn != nil {
		return m.listReciterAudioChaptersFn(ctx, reciterID)
	}
	return nil, nil
}

func (m *mockQuranRepository) CountHikmahVersePool(ctx context.Context, minChars, maxChars int) (int, error) {
	return 0, nil
}

func (m *mockQuranRepository) GetHikmahVersePoolEntry(
	ctx context.Context,
	minChars, maxChars, index int,
) (entity.HikmahVerse, bool, error) {
	return entity.HikmahVerse{}, false, nil
}

func (m *mockQuranRepository) GetMushafPage(ctx context.Context, page int) (entity.MushafPage, bool, error) {
	if m.getMushafPageFn != nil {
		return m.getMushafPageFn(ctx, page)
	}
	return entity.MushafPage{}, false, nil
}

func (m *mockQuranRepository) ListVerseTranslationsByKeys(ctx context.Context, verseKeys []string) ([]entity.VerseTranslation, error) {
	if m.listVerseTranslationsByKeysFn != nil {
		return m.listVerseTranslationsByKeysFn(ctx, verseKeys)
	}
	return nil, nil
}

func (m *mockQuranRepository) GetTafsirByVerseKey(ctx context.Context, verseKey string) (entity.Tafsir, bool, error) {
	if m.getTafsirByVerseKeyFn != nil {
		return m.getTafsirByVerseKeyFn(ctx, verseKey)
	}
	return entity.Tafsir{}, false, nil
}

func (m *mockQuranRepository) ListTranslationResources(ctx context.Context) ([]entity.TranslationResource, error) {
	if m.listTranslationResourcesFn != nil {
		return m.listTranslationResourcesFn(ctx)
	}
	return nil, nil
}
