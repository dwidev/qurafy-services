package entity

// LocalizedText holds one field in both supported languages.
type LocalizedText struct {
	ID string `json:"id"`
	EN string `json:"en"`
}

// Category is one entry of the embedded inspiration catalog. It carries only
// references; the verse text is resolved from the Quran tables at request time.
type Category struct {
	Slug        string        `json:"slug"`
	Title       LocalizedText `json:"title"`
	Description LocalizedText `json:"description"`
	Cover       string        `json:"cover"`
	Verses      []string      `json:"verses"`
}

// Summary is one row of GET /inspiration/categories.
type Summary struct {
	Slug        string `json:"slug"`
	Title       string `json:"title"`
	Description string `json:"description"`
	QuoteCount  int    `json:"quoteCount"`
	CoverAsset  string `json:"coverAsset"`
}

// TranslationResource is the attribution block sent once per detail response.
type TranslationResource struct {
	ResourceID  int    `json:"resourceId"`
	Language    string `json:"language"`
	Attribution string `json:"attribution"`
}

// Verse is one resolved verse of a category detail.
type Verse struct {
	VerseKey        string `json:"verseKey"`
	SurahName       string `json:"surahName"`
	SurahNameArabic string `json:"surahNameArabic"`
	SurahNumber     int    `json:"surahNumber"`
	VerseNumber     int    `json:"verseNumber"`
	PositionLabel   string `json:"positionLabel"`
	TextUthmani     string `json:"textUthmani"`
	TextImlaei      string `json:"textImlaei"`
	TextIndopak     string `json:"textIndopak"`
	Translation     string `json:"translation"`
	Reference       string `json:"reference"`
}

// Detail is GET /inspiration/categories/{slug}.
type Detail struct {
	Slug                string              `json:"slug"`
	Title               string              `json:"title"`
	Description         string              `json:"description"`
	TranslationResource TranslationResource `json:"translationResource"`
	Verses              []Verse             `json:"verses"`
}

// VerseRecord is what the Quran port returns for one verse key.
type VerseRecord struct {
	VerseKey      string
	SurahNumber   int
	VerseNumber   int
	TextUthmani   string
	TextImlaei    string
	TextIndopak   string
	TranslationID string
	TranslationEN string
}

// ResourceRecord is one enabled translation resource with its attribution.
type ResourceRecord struct {
	ResourceID  int
	Language    string
	Attribution string
}
