package entity

import "time"

type UserSettings struct {
	UserID              string    `json:"userId"`
	Theme               string    `json:"theme"`
	ReaderMode          string    `json:"readerMode"`
	ArabicFontSize      int       `json:"arabicFontSize"`
	ArabicFontFamily    string    `json:"arabicFontFamily"`
	RecitationID        int       `json:"recitationId"`
	ShowTranslation     bool      `json:"showTranslation"`
	ShowTransliteration bool      `json:"showTransliteration"`
	ShowTajweed         bool      `json:"showTajweed"`
	UpdatedAt           time.Time `json:"updatedAt"`
}

func DefaultSettings(userID string) UserSettings {
	return UserSettings{
		UserID:              userID,
		Theme:               "light",
		ReaderMode:          "verse",
		ArabicFontSize:      36,
		ArabicFontFamily:    "indopak",
		RecitationID:        7,
		ShowTranslation:     true,
		ShowTransliteration: true,
		ShowTajweed:         false,
	}
}
