package entity

import "time"

type SavedVerseType string

const (
	SavedVerseTypeFavorite SavedVerseType = "favorite"
	SavedVerseTypeBookmark SavedVerseType = "bookmark"
)

func (t SavedVerseType) IsValid() bool {
	return t == SavedVerseTypeFavorite || t == SavedVerseTypeBookmark
}

type SavedVerse struct {
	ID                 string         `json:"id"`
	UserID             string         `json:"userId,omitempty"`
	SurahNumber        int            `json:"surahNumber"`
	VerseNumber        int            `json:"verseNumber"`
	VerseKey           string         `json:"verseKey"`
	PageNumber         int            `json:"pageNumber"`
	JuzNumber          int            `json:"juzNumber"`
	SurahName          string         `json:"surahName"`
	Type               SavedVerseType `json:"type"`
	Note               *string        `json:"note"`
	TextUthmani        string         `json:"textUthmani,omitempty"`
	TextIndopak        string         `json:"textIndopak,omitempty"`
	TextImlaei         string         `json:"textImlaei,omitempty"`
	TextUthmaniSimple  string         `json:"textUthmaniSimple,omitempty"`
	TextUthmaniTajweed string         `json:"textUthmaniTajweed,omitempty"`
	TranslationID      string         `json:"translationId,omitempty"`
	TranslationEn      string         `json:"translationEn,omitempty"`
	Transliteration    string         `json:"transliteration,omitempty"`
	CreatedAt          time.Time      `json:"createdAt"`
	UpdatedAt          time.Time      `json:"updatedAt"`
}

type ToggleFavoriteResult struct {
	ID          *string `json:"id"`
	IsFavorite  bool    `json:"isFavorite"`
	SurahNumber int     `json:"surahNumber"`
	VerseNumber int     `json:"verseNumber"`
}

type VerseStatusResult struct {
	SurahNumber int   `json:"surahNumber"`
	Favorites   []int `json:"favorites"`
	Bookmarked  []int `json:"bookmarked"`
}
