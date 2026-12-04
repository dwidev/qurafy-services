package repository

import (
	"context"

	"qurafy-services/internal/quran/entity"
)

// ReciterFilter menyaring daftar qari di database. Pointer nil berarti
// "tanpa filter"; false bukan berarti "tidak difilter".
type ReciterFilter struct {
	HasAyahAudio    *bool
	HasChapterAudio *bool
	MurattalOnly    bool
}

type QuranRepository interface {
	ListSurahs(ctx context.Context) ([]entity.Surah, error)
	GetSurahByID(ctx context.Context, id int) (entity.Surah, bool, error)
	ListVersesBySurah(ctx context.Context, surahID int) ([]entity.Verse, error)
	ListVersesByJuz(ctx context.Context, juz int) ([]entity.Verse, error)
	ListVersesByPage(ctx context.Context, page int) ([]entity.Verse, error)
	ListVersesByGlobalRange(ctx context.Context, fromID, toID int) ([]entity.Verse, error)
	GetVerseByKey(ctx context.Context, verseKey string) (entity.Verse, bool, error)

	// ListVersesByKeys returns every verse matching the keys in one query. It is
	// the batch form for curated, non-contiguous lists such as inspiration.
	ListVersesByKeys(ctx context.Context, verseKeys []string) ([]entity.Verse, error)
	ListActiveReciters(ctx context.Context, filter ReciterFilter) ([]entity.Reciter, error)
	GetReciterByID(ctx context.Context, id int) (entity.Reciter, bool, error)
	// ListReciterAudioChapters returns every full-surah track of one reciter,
	// ordered by chapter. verseTimings is excluded: a list of 114 tracks does
	// not need it and it would multiply the payload.
	ListReciterAudioChapters(ctx context.Context, reciterID int) ([]entity.AudioTrack, error)
	// GetAudioTrackDetail returns one full-surah track with its verse timings.
	// Returns (zero, false, nil) when that reciter has no audio for the surah.
	GetAudioTrackDetail(ctx context.Context, reciterID, surahID int) (entity.AudioTrackDetail, bool, error)

	// CountHikmahVersePool size the candidate pool a daily verse is drawn from.
	// The pool is bounded by translation length, which is the only proxy the
	// schema offers for "short enough to read at a glance".
	CountHikmahVersePool(ctx context.Context, minChars, maxChars int) (int, error)

	// GetHikmahVersePoolEntry returns the pool entry at a position, ordered by
	// verse id so the ordering is stable across calls.
	GetHikmahVersePoolEntry(ctx context.Context, minChars, maxChars, index int) (entity.HikmahVerse, bool, error)

	// GetMushafPage returns the pre-compiled mushaf page (15 lines) for the
	// given page number. Returns (zero, false, nil) if the page does not exist.
	GetMushafPage(ctx context.Context, page int) (entity.MushafPage, bool, error)

	// ListVerseTranslationsByKeys returns the two reader translations (Kemenag
	// RI id, Saheeh International en) for the given verse keys in one query.
	ListVerseTranslationsByKeys(ctx context.Context, verseKeys []string) ([]entity.VerseTranslation, error)

	// ListTranslationResources returns the enabled translation resources with
	// their attribution, so the response can carry the licence line.
	ListTranslationResources(ctx context.Context) ([]entity.TranslationResource, error)

	// GetTafsirByVerseKey returns the QF tafsir (Ibn Kathir) that covers the
	// verse, resolved to the group start that carries the text.
	GetTafsirByVerseKey(ctx context.Context, verseKey string) (entity.Tafsir, bool, error)
}
