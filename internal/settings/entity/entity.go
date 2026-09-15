package entity

import "time"

type UserSettings struct {
	UserID              string    `json:"userId"`
	Theme               string    `json:"theme"`
	ReaderMode          string    `json:"readerMode"`
	ArabicFontSize      int       `json:"arabicFontSize"`
	ArabicFontFamily    string    `json:"arabicFontFamily"`
	ShowTranslation     bool      `json:"showTranslation"`
	ShowTransliteration bool      `json:"showTransliteration"`
	UpdatedAt           time.Time `json:"updatedAt"`
}

func DefaultSettings(userID string) UserSettings {
	return UserSettings{
		UserID:              userID,
		Theme:               "light",
		ReaderMode:          "verse",
		ArabicFontSize:      36,
		ArabicFontFamily:    "indopak",
		ShowTranslation:     true,
		ShowTransliteration: true,
	}
}
