package entity

import "time"

type UserSettings struct {
	UserID              string    `json:"user_id"`
	Theme               string    `json:"theme"`
	ReaderMode          string    `json:"reader_mode"`
	ArabicFontSize      int       `json:"arabic_font_size"`
	ShowTranslation     bool      `json:"show_translation"`
	ShowTransliteration bool      `json:"show_transliteration"`
	UpdatedAt           time.Time `json:"updated_at"`
}

func DefaultSettings(userID string) UserSettings {
	return UserSettings{
		UserID:              userID,
		Theme:               "system",
		ReaderMode:          "verse",
		ArabicFontSize:      4,
		ShowTranslation:     true,
		ShowTransliteration: true,
	}
}
