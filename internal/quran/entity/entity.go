package entity

import (
	"encoding/json"
	"time"
)

type Surah struct {
	ID              int       `json:"id"`
	NameArabic      string    `json:"nameArabic"`
	NameSimple      string    `json:"nameSimple"`
	NameEn          string    `json:"nameEn"`
	NameId          string    `json:"nameId"`
	RevelationPlace string    `json:"revelationPlace"`
	RevelationOrder int       `json:"revelationOrder"`
	BismillahPre    bool      `json:"bismillahPre"`
	VersesCount     int       `json:"versesCount"`
	StartPage       int       `json:"startPage"`
	EndPage         int       `json:"endPage"`
	CreatedAt       time.Time `json:"createdAt"`
}

type Verse struct {
	ID          int    `json:"id"`
	SurahID     int    `json:"surahId"`
	VerseNumber int    `json:"verseNumber"`
	VerseKey    string `json:"verseKey"`
	JuzNumber   int    `json:"juzNumber"`
	PageNumber  int    `json:"pageNumber"`
	// BismillahPre marks the verse that follows a bismillah header, i.e. the
	// first verse of a surah that opens with one. Only verse 1 of those surahs
	// carries it, so a cross-surah list can tell where to print the line.
	BismillahPre       bool            `json:"bismillahPre"`
	TextUthmani        string          `json:"textUthmani"`
	TextUthmaniTajweed string          `json:"textUthmaniTajweed"`
	TextIndopak        string          `json:"textIndopak"`
	TextImlaei         string          `json:"textImlaei"`
	TranslationId      string          `json:"translationId"`
	TranslationEn      string          `json:"translationEn"`
	Transliteration    string          `json:"transliteration"`
	Words              json.RawMessage `json:"words"`
	CreatedAt          time.Time       `json:"createdAt"`
}

type Reciter struct {
	ID              int       `json:"id"`
	Name            string    `json:"name"`
	Style           string    `json:"style"`
	SampleAudioURL  string    `json:"sampleAudioUrl"`
	IsActive        bool      `json:"isActive"`
	HasAyahAudio    bool      `json:"hasAyahAudio"`
	HasChapterAudio bool      `json:"hasChapterAudio"`
	CreatedAt       time.Time `json:"createdAt"`
}

// AudioTrack adalah satu track player: pasangan qari + surah dengan audio
// penuh. VerseTimings sengaja tidak ada di sini karena daftar track tidak
// membutuhkannya; detailnya memakai AudioTrackDetail.
type AudioTrack struct {
	RecitationID      int    `json:"recitationId"`
	ReciterName       string `json:"reciterName"`
	Style             string `json:"style"`
	ChapterID         int    `json:"chapterId"`
	ChapterName       string `json:"chapterName"`
	ChapterNameArabic string `json:"chapterNameArabic"`
	ChapterNameEn     string `json:"chapterNameEn"`
	ChapterNameId     string `json:"chapterNameId"`
	RevelationPlace   string `json:"revelationPlace"`
	VersesCount       int    `json:"versesCount"`
	AudioURL          string `json:"audioUrl"`
	DurationMs        int    `json:"durationMs"`
	Format            string `json:"format"`
	// FileSize is 0 when QF does not expose the size for this row. Clients
	// must treat 0 as unknown, not as an empty file.
	FileSize int64 `json:"fileSize"`
}

type AudioTrackDetail struct {
	AudioTrack
	VerseTimings json.RawMessage `json:"verseTimings"`
}

// HikmahVerse is one entry of the candidate pool the daily verse is drawn from.
// It carries only what a notification message needs, which is why it is a
// separate type from Verse rather than a filtered view of it.
type HikmahVerse struct {
	ID            int
	VerseKey      string
	SurahID       int
	VerseNumber   int
	TranslationID string
	// SurahName is the Latin transliteration the message shows, e.g. "Al-Baqarah".
	// The translated meaning (name_id / name_en) is deliberately not used: a push
	// that says "Sapi Betina" names the surah's meaning, not the surah.
	SurahName string
}

// VerseTranslation adalah satu terjemahan satu ayat. Dipakai halaman mushaf,
// yang butuh terjemahan seluruh ayat di halaman sekaligus dalam satu query.
type VerseTranslation struct {
	VerseKey   string
	ResourceID int
	Text       string
}

// TranslationResource is the attribution metadata for one translation resource.
// It is read from quran.translation_resources so the response never carries a
// stale hardcoded author or licence line.
type TranslationResource struct {
	ResourceID  int
	Name        string
	Language    string
	Author      string
	Attribution string
}

// Tafsir adalah satu tafsir QF untuk sebuah ayat. Ayat yang diminta bisa berada
// di tengah grup, jadi VerseKeyFrom/To menyatakan rentang yang dijelaskan teks
// ini (QF mengelompokkan tafsir beberapa ayat sekaligus).
type Tafsir struct {
	ResourceID   int    `json:"resourceId"`
	Name         string `json:"name"`
	Language     string `json:"language"`
	Author       string `json:"author"`
	Attribution  string `json:"attribution"`
	VerseKeyFrom string `json:"verseKeyFrom"`
	VerseKeyTo   string `json:"verseKeyTo"`
	VersesCount  int    `json:"versesCount"`
	Text         string `json:"text"`
}

// MushafPage adalah satu halaman mushaf Madinah (15 baris) yang sudah
// pra-kompilasi. Lines dan SurahsOnPage disimpan sebagai JSONB di database dan
// diteruskan apa adanya ke response — tidak di-unmarshal di backend karena
// mobile yang merender.
type MushafPage struct {
	PageNumber   int             `json:"pageNumber"`
	JuzNumber    int             `json:"juzNumber"`
	SurahsOnPage json.RawMessage `json:"surahsOnPage"`
	Lines        json.RawMessage `json:"lines"`
}
