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
	ID            int             `json:"id"`
	SurahID       int             `json:"surahId"`
	VerseNumber   int             `json:"verseNumber"`
	VerseKey      string          `json:"verseKey"`
	JuzNumber     int             `json:"juzNumber"`
	PageNumber    int             `json:"pageNumber"`
	TextUthmani   string          `json:"textUthmani"`
	TranslationId string          `json:"translationId"`
	TranslationEn string          `json:"translationEn"`
	Words         json.RawMessage `json:"words"`
	CreatedAt     time.Time       `json:"createdAt"`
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
