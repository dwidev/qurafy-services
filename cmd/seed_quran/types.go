package main

type ApiChapter struct {
	ID              int16    `json:"id"`
	RevelationPlace string   `json:"revelation_place"`
	RevelationOrder int16    `json:"revelation_order"`
	BismillahPre    bool     `json:"bismillah_pre"`
	NameSimple      string   `json:"name_simple"`
	NameArabic      string   `json:"name_arabic"`
	VersesCount     int16    `json:"verses_count"`
	Pages           [2]int16 `json:"pages"`
	TranslatedName  struct {
		Name string `json:"name"`
	} `json:"translated_name"`
}

type ChaptersResponse struct {
	Chapters []ApiChapter `json:"chapters"`
}

type ApiWord struct {
	Position     int    `json:"position"`
	CharTypeName string `json:"char_type_name"`
	TextUthmani  string `json:"text_uthmani"`
	Translation  struct {
		Text string `json:"text"`
	} `json:"translation"`
}

type ApiVerse struct {
	ID                 int16     `json:"id"`
	VerseNumber        int16     `json:"verse_number"`
	VerseKey           string    `json:"verse_key"`
	TextUthmani        string    `json:"text_uthmani"`
	TextUthmaniSimple  string    `json:"text_uthmani_simple"`
	TextUthmaniTajweed string    `json:"text_uthmani_tajweed"`
	TextIndopak        string    `json:"text_indopak"`
	TextImlaei         string    `json:"text_imlaei"`
	TextImlaeiSimple   string    `json:"text_imlaei_simple"`
	TextQpcHafs        string    `json:"text_qpc_hafs"`
	PageNumber         int16     `json:"page_number"`
	JuzNumber          int16     `json:"juz_number"`
	Words              []ApiWord `json:"words"`
	Translations       []struct {
		ResourceID int    `json:"resource_id"`
		Text       string `json:"text"`
	} `json:"translations"`
}

type VersesResponse struct {
	Verses []ApiVerse `json:"verses"`
}

type Reciter struct {
	ID             int16
	Name           string
	Style          string
	SampleAudioURL string
}

type AudioTimingResponse struct {
	AudioFiles []struct {
		AudioURL     string `json:"audio_url"`
		Format       string `json:"format"`
		Duration     int    `json:"duration"`
		VerseTimings []struct {
			VerseKey      string          `json:"verse_key"`
			TimestampFrom int             `json:"timestamp_from"`
			TimestampTo   int             `json:"timestamp_to"`
			Duration      int             `json:"duration"`
			Segments      [][]interface{} `json:"segments"`
		} `json:"verse_timings"`
	} `json:"audio_files"`
}

type SurahRecord struct {
	ID              int16
	NameArabic      string
	NameSimple      string
	NameEn          string
	NameId          string
	RevelationPlace string
	RevelationOrder int16
	BismillahPre    bool
	VersesCount     int16
	StartPage       int16
	EndPage         int16
}

type VerseRecord struct {
	GlobalID           int16
	SurahID            int16
	VerseNumber        int16
	VerseKey           string
	JuzNumber          int16
	PageNumber         int16
	TextUthmani        string
	TextUthmaniSimple  string
	TextUthmaniTajweed string
	TextIndopak        string
	TextImlaei         string
	TextImlaeiSimple   string
	TextQpcHafs        string
	TranslationId      string
	TranslationEn      string
	Transliteration    string
	WordsJSON          []byte
}
