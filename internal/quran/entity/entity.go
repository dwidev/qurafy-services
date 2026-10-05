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
	ID                 int             `json:"id"`
	SurahID            int             `json:"surahId"`
	VerseNumber        int             `json:"verseNumber"`
	VerseKey           string          `json:"verseKey"`
	JuzNumber          int             `json:"juzNumber"`
	PageNumber         int             `json:"pageNumber"`
	// BismillahPre marks the verse that follows a bismillah header, i.e. the
	// first verse of a surah that opens with one. Only verse 1 of those surahs
	// carries it, so a cross-surah list can tell where to print the line.
	BismillahPre       bool            `json:"bismillahPre"`
	TextUthmani        string          `json:"textUthmani"`
	TextUthmaniSimple  string          `json:"textUthmaniSimple"`
	TextUthmaniTajweed string          `json:"textUthmaniTajweed"`
	TextIndopak        string          `json:"textIndopak"`
	TextImlaei         string          `json:"textImlaei"`
	TextImlaeiSimple   string          `json:"textImlaeiSimple"`
	TextQpcHafs        string          `json:"textQpcHafs"`
	TranslationId      string          `json:"translationId"`
	TranslationEn      string          `json:"translationEn"`
	Transliteration    string          `json:"transliteration"`
	Words              json.RawMessage `json:"words"`
	CreatedAt          time.Time       `json:"createdAt"`
}

type Reciter struct {
	ID             int       `json:"id"`
	Name           string    `json:"name"`
	Style          string    `json:"style"`
	SampleAudioURL string    `json:"sampleAudioUrl"`
	IsActive       bool      `json:"isActive"`
	CreatedAt      time.Time `json:"createdAt"`
}

type SurahAudioTiming struct {
	ID           int             `json:"id"`
	ReciterID    int             `json:"reciterId"`
	SurahID      int             `json:"surahId"`
	AudioURL     string          `json:"audioUrl"`
	DurationMs   int             `json:"durationMs"`
	VerseTimings json.RawMessage `json:"verseTimings"`
	CreatedAt    time.Time       `json:"createdAt"`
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
