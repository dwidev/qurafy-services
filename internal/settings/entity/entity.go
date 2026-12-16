package entity

import "time"

type UserSettings struct {
	UserID              string `json:"userId"`
	Theme               string `json:"theme"`
	ReaderMode          string `json:"readerMode"`
	ArabicFontSize      int    `json:"arabicFontSize"`
	ArabicFontFamily    string `json:"arabicFontFamily"`
	RecitationID        int    `json:"recitationId"`
	ShowTranslation     bool   `json:"showTranslation"`
	ShowTransliteration bool   `json:"showTransliteration"`
	ShowTajweed         bool   `json:"showTajweed"`
	MushafTheme         string `json:"mushafTheme"`
	Language            string `json:"language"`
	// Gender is "male", "female", or nil when the reader skipped the question.
	Gender *string `json:"gender"`
	// DailyTargetMinutes is the analytics target in minutes; nil keeps the
	// default of 20 so old rows need no backfill.
	DailyTargetMinutes *int `json:"dailyTargetMinutes"`
	// HaidEnabled is the reader's tracker toggle; HaidQuranNotice is the soft
	// reading notice consent. Both are preferences only, never health data.
	HaidEnabled bool `json:"haidEnabled"`
	// PeriodLengthDays is the reader's usual haid length (3-10); nil falls back
	// to 7 days when the server computes H.
	HaidQuranNotice  bool `json:"haidQuranNotice"`
	PeriodLengthDays *int `json:"periodLengthDays"`
	// ProfileOnboardingCompleted is stored per account so a second account on
	// the same device still gets its own onboarding; default false.
	ProfileOnboardingCompleted bool      `json:"profileOnboardingCompleted"`
	UpdatedAt                  time.Time `json:"updatedAt"`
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
		Language:            LanguageIndonesian,
		HaidQuranNotice:     true,
	}
}

const (
	LanguageIndonesian = "id"
	LanguageEnglish    = "en"
)

const (
	GenderMale                = "male"
	GenderFemale              = "female"
	DefaultDailyTargetMinutes = 20
	MinDailyTargetMinutes     = 5
	MaxDailyTargetMinutes     = 240
	DefaultPeriodLengthDays   = 7
	MinPeriodLengthDays       = 3
	MaxPeriodLengthDays       = 10
)

// IsValidGender reports whether value is one of the stored profile genders.
func IsValidGender(value string) bool {
	return value == GenderMale || value == GenderFemale
}

// IsValidDailyTargetMinutes reports whether value is inside the accepted range.
func IsValidDailyTargetMinutes(value int) bool {
	return value >= MinDailyTargetMinutes && value <= MaxDailyTargetMinutes
}

// IsValidPeriodLengthDays reports whether value is inside the accepted range.
func IsValidPeriodLengthDays(value int) bool {
	return value >= MinPeriodLengthDays && value <= MaxPeriodLengthDays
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

// IsValidLanguage reports whether value is a language the app can display.
func IsValidLanguage(value string) bool {
	return value == LanguageIndonesian || value == LanguageEnglish
}
