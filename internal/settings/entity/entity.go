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
	MushafTheme         string    `json:"mushafTheme"`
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
		MushafTheme:         MushafThemeClassic,
	}
}

const (
	MushafThemeClassic = "classic"
	MushafThemeZaitun  = "zaitun"
	MushafThemeKrem    = "krem"
	MushafThemeGading  = "gading"
	MushafThemeSutra   = "sutra"
	MushafThemeZamrud  = "zamrud"
	MushafThemeMarun   = "marun"
	MushafThemeNila    = "nila"
)

// IsValidMushafTheme reports whether value is one of the stored mushaf themes.
func IsValidMushafTheme(value string) bool {
	switch value {
	case MushafThemeClassic, MushafThemeZaitun, MushafThemeKrem,
		MushafThemeGading, MushafThemeSutra, MushafThemeZamrud,
		MushafThemeMarun, MushafThemeNila:
		return true
	default:
		return false
	}
}

// IsProMushafTheme reports whether value is gated to Qurafy Pro. The Free
// themes are classic and zaitun (docs/features/mushaf-theme.md §2).
func IsProMushafTheme(value string) bool {
	return value != MushafThemeClassic && value != MushafThemeZaitun
}
