package quran

import (
	"fmt"
	"sort"
	"strconv"
)

const DefaultRecitationID = 7

// Surah holds static metadata for one surah of the Quran.
type Surah struct {
	Number    int
	NameAr    string
	NameEn    string
	StartPage int
	EndPage   int
	Verses    int
}

// surahs is the canonical list of 114 surahs with start/end pages (Madani mushaf).
var surahs = [114]Surah{
	{1, "الفاتحة", "Al-Fatihah", 1, 1, 7},
	{2, "البقرة", "Al-Baqarah", 2, 49, 286},
	{3, "آل عمران", "Ali 'Imran", 50, 76, 200},
	{4, "النساء", "An-Nisa", 77, 106, 176},
	{5, "المائدة", "Al-Ma'idah", 106, 127, 120},
	{6, "الأنعام", "Al-An'am", 128, 150, 165},
	{7, "الأعراف", "Al-A'raf", 151, 176, 206},
	{8, "الأنفال", "Al-Anfal", 177, 186, 75},
	{9, "التوبة", "At-Tawbah", 187, 207, 129},
	{10, "يونس", "Yunus", 208, 221, 109},
	{11, "هود", "Hud", 221, 235, 123},
	{12, "يوسف", "Yusuf", 235, 248, 111},
	{13, "الرعد", "Ar-Ra'd", 249, 255, 43},
	{14, "إبراهيم", "Ibrahim", 255, 261, 52},
	{15, "الحجر", "Al-Hijr", 262, 267, 99},
	{16, "النحل", "An-Nahl", 267, 281, 128},
	{17, "الإسراء", "Al-Isra", 282, 293, 111},
	{18, "الكهف", "Al-Kahf", 293, 304, 110},
	{19, "مريم", "Maryam", 305, 312, 98},
	{20, "طه", "Taha", 312, 321, 135},
	{21, "الأنبياء", "Al-Anbiya", 322, 331, 112},
	{22, "الحج", "Al-Hajj", 332, 341, 78},
	{23, "المؤمنون", "Al-Mu'minun", 342, 349, 118},
	{24, "النور", "An-Nur", 350, 359, 64},
	{25, "الفرقان", "Al-Furqan", 359, 366, 77},
	{26, "الشعراء", "Ash-Shu'ara", 367, 376, 227},
	{27, "النمل", "An-Naml", 377, 385, 93},
	{28, "القصص", "Al-Qasas", 385, 396, 88},
	{29, "العنكبوت", "Al-'Ankabut", 396, 404, 69},
	{30, "الروم", "Ar-Rum", 404, 410, 60},
	{31, "لقمان", "Luqman", 411, 414, 34},
	{32, "السجدة", "As-Sajdah", 415, 417, 30},
	{33, "الأحزاب", "Al-Ahzab", 418, 427, 73},
	{34, "سبأ", "Saba", 428, 434, 54},
	{35, "فاطر", "Fatir", 434, 440, 45},
	{36, "يس", "Ya-Sin", 440, 445, 83},
	{37, "الصافات", "As-Saffat", 446, 452, 182},
	{38, "ص", "Sad", 453, 458, 88},
	{39, "الزمر", "Az-Zumar", 458, 467, 75},
	{40, "غافر", "Ghafir", 467, 476, 85},
	{41, "فصلت", "Fussilat", 477, 482, 54},
	{42, "الشورى", "Ash-Shura", 483, 489, 53},
	{43, "الزخرف", "Az-Zukhruf", 489, 495, 89},
	{44, "الدخان", "Ad-Dukhan", 496, 498, 59},
	{45, "الجاثية", "Al-Jathiyah", 499, 502, 37},
	{46, "الأحقاف", "Al-Ahqaf", 502, 506, 35},
	{47, "محمد", "Muhammad", 507, 510, 38},
	{48, "الفتح", "Al-Fath", 511, 515, 29},
	{49, "الحجرات", "Al-Hujurat", 515, 517, 18},
	{50, "ق", "Qaf", 518, 520, 45},
	{51, "الذاريات", "Adh-Dhariyat", 520, 523, 60},
	{52, "الطور", "At-Tur", 523, 525, 49},
	{53, "النجم", "An-Najm", 526, 528, 62},
	{54, "القمر", "Al-Qamar", 528, 531, 55},
	{55, "الرحمن", "Ar-Rahman", 531, 534, 78},
	{56, "الواقعة", "Al-Waqi'ah", 534, 537, 96},
	{57, "الحديد", "Al-Hadid", 537, 541, 29},
	{58, "المجادلة", "Al-Mujadilah", 542, 545, 22},
	{59, "الحشر", "Al-Hashr", 545, 548, 24},
	{60, "الممتحنة", "Al-Mumtahanah", 549, 551, 13},
	{61, "الصف", "As-Saff", 551, 552, 14},
	{62, "الجمعة", "Al-Jumu'ah", 553, 554, 11},
	{63, "المنافقون", "Al-Munafiqun", 554, 555, 11},
	{64, "التغابن", "At-Taghabun", 556, 557, 18},
	{65, "الطلاق", "At-Talaq", 558, 559, 12},
	{66, "التحريم", "At-Tahrim", 560, 561, 12},
	{67, "الملك", "Al-Mulk", 562, 564, 30},
	{68, "القلم", "Al-Qalam", 564, 566, 52},
	{69, "الحاقة", "Al-Haqqah", 566, 568, 52},
	{70, "المعارج", "Al-Ma'arij", 568, 570, 44},
	{71, "نوح", "Nuh", 570, 571, 28},
	{72, "الجن", "Al-Jinn", 572, 573, 28},
	{73, "المزمل", "Al-Muzzammil", 574, 575, 20},
	{74, "المدثر", "Al-Muddaththir", 575, 577, 56},
	{75, "القيامة", "Al-Qiyamah", 577, 578, 40},
	{76, "الإنسان", "Al-Insan", 578, 580, 31},
	{77, "المرسلات", "Al-Mursalat", 580, 581, 50},
	{78, "النبأ", "An-Naba", 582, 583, 40},
	{79, "النازعات", "An-Nazi'at", 583, 584, 46},
	{80, "عبس", "'Abasa", 585, 585, 42},
	{81, "التكوير", "At-Takwir", 586, 586, 29},
	{82, "الانفطار", "Al-Infitar", 587, 587, 19},
	{83, "المطففين", "Al-Mutaffifin", 587, 589, 36},
	{84, "الانشقاق", "Al-Inshiqaq", 589, 589, 25},
	{85, "البروج", "Al-Buruj", 590, 590, 22},
	{86, "الطارق", "At-Tariq", 591, 591, 17},
	{87, "الأعلى", "Al-A'la", 591, 592, 19},
	{88, "الغاشية", "Al-Ghashiyah", 592, 592, 26},
	{89, "الفجر", "Al-Fajr", 593, 594, 30},
	{90, "البلد", "Al-Balad", 594, 594, 20},
	{91, "الشمس", "Ash-Shams", 595, 595, 15},
	{92, "الليل", "Al-Layl", 595, 596, 21},
	{93, "الضحى", "Ad-Duha", 596, 596, 11},
	{94, "الشرح", "Ash-Sharh", 596, 596, 8},
	{95, "التين", "At-Tin", 597, 597, 8},
	{96, "العلق", "Al-'Alaq", 597, 597, 19},
	{97, "القدر", "Al-Qadr", 598, 598, 5},
	{98, "البينة", "Al-Bayyinah", 598, 599, 8},
	{99, "الزلزلة", "Az-Zalzalah", 599, 599, 8},
	{100, "العاديات", "Al-'Adiyat", 599, 600, 11},
	{101, "القارعة", "Al-Qari'ah", 600, 600, 11},
	{102, "التكاثر", "At-Takathur", 600, 600, 8},
	{103, "العصر", "Al-'Asr", 601, 601, 3},
	{104, "الهمزة", "Al-Humazah", 601, 601, 9},
	{105, "الفيل", "Al-Fil", 601, 601, 5},
	{106, "قريش", "Quraysh", 602, 602, 4},
	{107, "الماعون", "Al-Ma'un", 602, 602, 7},
	{108, "الكوثر", "Al-Kawthar", 602, 602, 3},
	{109, "الكافرون", "Al-Kafirun", 603, 603, 6},
	{110, "النصر", "An-Nasr", 603, 603, 3},
	{111, "المسد", "Al-Masad", 603, 603, 5},
	{112, "الإخلاص", "Al-Ikhlas", 604, 604, 4},
	{113, "الفلق", "Al-Falaq", 604, 604, 5},
	{114, "الناس", "An-Nas", 604, 604, 6},
}

const (
	// TotalPages is the total number of pages in the Madani mushaf (604 pages).
	TotalPages = 604

	// TotalVerses is the total verse count across the entire Quran (6236 verses).
	TotalVerses = 6236
)

// bismillahPreOverride pins the surahs whose bismillah handling departs from the
// default (every surah opens with it). At-Tawbah is the only surah that does not
// open with the bismillah, and Al-Fatihah carries it as its first numbered
// verse rather than as a separate header, so it must not be prefixed again.
var bismillahPreOverride = map[int]bool{
	1: false,
	9: false,
}

// HasBismillahPre reports whether a surah is opened with the bismillah line
// before its first verse. It mirrors the source `bismillah_pre` flag: true for
// all surahs except At-Tawbah (9) and Al-Fatihah (1).
func HasBismillahPre(surah int) bool {
	if override, ok := bismillahPreOverride[surah]; ok {
		return override
	}
	return surah >= 1 && surah <= 114
}

type juzBoundary struct {
	Surah int
	Ayah  int
}

// juzStart defines the starting (surah, ayah) for each juz (1-30).
var juzStart = [30]juzBoundary{
	{1, 1},   // Juz 1
	{2, 142}, // Juz 2
	{2, 253}, // Juz 3
	{3, 92},  // Juz 4
	{4, 24},  // Juz 5
	{4, 148}, // Juz 6
	{5, 82},  // Juz 7
	{6, 111}, // Juz 8
	{7, 88},  // Juz 9
	{8, 41},  // Juz 10
	{9, 93},  // Juz 11
	{11, 6},  // Juz 12
	{12, 53}, // Juz 13
	{15, 1},  // Juz 14
	{17, 1},  // Juz 15
	{18, 75}, // Juz 16
	{21, 1},  // Juz 17
	{23, 1},  // Juz 18
	{25, 21}, // Juz 19
	{27, 56}, // Juz 20
	{29, 46}, // Juz 21
	{33, 31}, // Juz 22
	{36, 28}, // Juz 23
	{39, 32}, // Juz 24
	{41, 47}, // Juz 25
	{46, 1},  // Juz 26
	{51, 31}, // Juz 27
	{58, 1},  // Juz 28
	{67, 1},  // Juz 29
	{78, 1},  // Juz 30
}

var (
	surahCumulativeAyah  [115]int // index 1..114: cumulative verse count up to surah i
	juzStartGlobalIndex  [31]int  // index 1..30: global verse index where juz i starts
	pageStartGlobalIndex [605]int // index 1..604: global verse index where page i starts
)

func init() {
	sum := 0
	for i := 1; i <= 114; i++ {
		sum += surahs[i-1].Verses
		surahCumulativeAyah[i] = sum
	}
	if sum != TotalVerses {
		panic(fmt.Sprintf("quran metadata drift: sum of surahs[].Verses = %d, expected %d", sum, TotalVerses))
	}

	for juz := 1; juz <= 30; juz++ {
		b := juzStart[juz-1]
		idx, err := GlobalVerseIndex(b.Surah, b.Ayah)
		if err != nil {
			panic(fmt.Sprintf("quran metadata: invalid juz boundary at juz %d: %v", juz, err))
		}
		juzStartGlobalIndex[juz] = idx
	}

	for page := 1; page <= TotalPages; page++ {
		b := pageStart[page-1]
		idx, err := GlobalVerseIndex(b.Surah, b.Ayah)
		if err != nil {
			panic(fmt.Sprintf("quran metadata: invalid page boundary at page %d: %v", page, err))
		}
		pageStartGlobalIndex[page] = idx
	}
}

// SurahByNumber returns surah metadata by number (1-114).
func SurahByNumber(number int) Surah {
	if number < 1 || number > 114 {
		return Surah{}
	}
	return surahs[number-1]
}

// GlobalVerseIndex converts (surah, ayah) to a global verse index (1..6236).
func GlobalVerseIndex(surah, ayah int) (int, error) {
	if surah < 1 || surah > 114 {
		return 0, fmt.Errorf("quran: invalid surah number %d", surah)
	}

	maxAyah := surahs[surah-1].Verses
	if ayah < 1 || ayah > maxAyah {
		return 0, fmt.Errorf("quran: invalid ayah %d for surah %d (max %d)", ayah, surah, maxAyah)
	}

	return surahCumulativeAyah[surah-1] + ayah, nil
}

// VerseFromGlobalIndex converts a global verse index (1..6236) back to (surah, ayah).
func VerseFromGlobalIndex(globalIndex int) (surah, ayah int, err error) {
	if globalIndex < 1 || globalIndex > TotalVerses {
		return 0, 0, fmt.Errorf("quran: global index out of range: %d", globalIndex)
	}

	surah = sort.Search(114, func(i int) bool {
		return surahCumulativeAyah[i+1] >= globalIndex
	}) + 1
	ayah = globalIndex - surahCumulativeAyah[surah-1]

	return surah, ayah, nil
}

// VersesBetween returns the total verse count between two positions (inclusive).

const DefaultSecondsPerVerse = 15

func EstimatedReadingSeconds(verseCount int) int {
	return verseCount * DefaultSecondsPerVerse
}

func EstimatedReadingMinutes(verseCount int) int {
	seconds := EstimatedReadingSeconds(verseCount)
	minutes := (seconds + 59) / 60
	if minutes == 0 {
		minutes = 1
	}
	return minutes
}

func EstimatedReading(verseCount int) string {
	totalMinutes := EstimatedReadingMinutes(verseCount)

	hours := totalMinutes / 60
	minutes := totalMinutes % 60

	if hours == 0 {
		return strconv.Itoa(minutes) + "m"
	}
	if minutes == 0 {
		return strconv.Itoa(hours) + "j"
	}
	return strconv.Itoa(hours) + "j " + strconv.Itoa(minutes) + "m"
}

func VersesBetween(startSurah, startAyah, endSurah, endAyah int) int {
	startIdx, err1 := GlobalVerseIndex(startSurah, startAyah)
	endIdx, err2 := GlobalVerseIndex(endSurah, endAyah)
	if err1 != nil || err2 != nil || endIdx < startIdx {
		return 0
	}
	return endIdx - startIdx + 1
}

// JuzForGlobalIndex returns the juz number (1-30) for a global verse index (1..6236).
func JuzForGlobalIndex(globalIndex int) int {
	if globalIndex < 1 || globalIndex > TotalVerses {
		return 0
	}

	return sort.Search(30, func(j int) bool {
		return juzStartGlobalIndex[j+1] > globalIndex
	})
}

// JuzStart returns the starting (surah, ayah) for a given juz (1-30).
func JuzStart(juz int) (surah, ayah int, err error) {
	if juz < 1 || juz > 30 {
		return 0, 0, fmt.Errorf("quran: invalid juz number %d", juz)
	}

	b := juzStart[juz-1]
	return b.Surah, b.Ayah, nil
}

// JuzForVerse returns the juz number (1-30) that contains the given verse.
// Berbeda dari JuzStart yang menandai awal juz, fungsi ini menjawab "ayat ini
// ada di juz berapa" untuk ayat mana pun, tidak harus ayat pertama sebuah juz.
func JuzForVerse(surah, ayah int) (int, error) {
	index, err := GlobalVerseIndex(surah, ayah)
	if err != nil {
		return 0, err
	}

	juz := JuzForGlobalIndex(index)
	if juz < 1 {
		return 0, fmt.Errorf("quran: no juz found for %d:%d", surah, ayah)
	}

	return juz, nil
}

// PageForGlobalIndex returns the mushaf page (1-604) for a global verse index (1..6236).
func PageForGlobalIndex(globalIndex int) int {
	if globalIndex < 1 || globalIndex > TotalVerses {
		return 0
	}

	return sort.Search(TotalPages, func(p int) bool {
		return pageStartGlobalIndex[p+1] > globalIndex
	})
}

// ApproxVerseForPage returns the starting (surah, ayah) for a given mushaf page (1-604).
func ApproxVerseForPage(page int) (surah, ayah int, err error) {
	if page < 1 || page > TotalPages {
		return 0, 0, fmt.Errorf("quran: invalid page %d", page)
	}

	b := pageStart[page-1]
	return b.Surah, b.Ayah, nil
}

type SurahMetadata struct {
	Number      int    `json:"number"`
	NameAr      string `json:"nameAr"`
	NameEn      string `json:"nameEn"`
	StartPage   int    `json:"startPage"`
	EndPage     int    `json:"endPage"`
	TotalVerses int    `json:"totalVerses"`
}

type JuzMetadata struct {
	Juz              int    `json:"juz"`
	Surah            int    `json:"surah"`
	Verse            int    `json:"verse"`
	SurahName        string `json:"surahName"`
	StartPage        int    `json:"startPage"`
	GlobalVerseIndex int    `json:"globalVerseIndex"`
}

type MetadataResponse struct {
	TotalVerses int             `json:"totalVerses"`
	TotalPages  int             `json:"totalPages"`
	TotalJuz    int             `json:"totalJuz"`
	TotalSurahs int             `json:"totalSurahs"`
	JuzList     []JuzMetadata   `json:"juzList"`
	SurahList   []SurahMetadata `json:"surahList"`
}

func GetMetadata() MetadataResponse {
	surahList := make([]SurahMetadata, 114)
	for i := 0; i < 114; i++ {
		s := surahs[i]
		surahList[i] = SurahMetadata{
			Number:      s.Number,
			NameAr:      s.NameAr,
			NameEn:      s.NameEn,
			StartPage:   s.StartPage,
			EndPage:     s.EndPage,
			TotalVerses: s.Verses,
		}
	}

	juzList := make([]JuzMetadata, 30)
	for j := 1; j <= 30; j++ {
		b := juzStart[j-1]
		idx := juzStartGlobalIndex[j]
		page := PageForGlobalIndex(idx)
		name := SurahByNumber(b.Surah).NameEn

		juzList[j-1] = JuzMetadata{
			Juz:              j,
			Surah:            b.Surah,
			Verse:            b.Ayah,
			SurahName:        name,
			StartPage:        page,
			GlobalVerseIndex: idx,
		}
	}

	return MetadataResponse{
		TotalVerses: TotalVerses,
		TotalPages:  TotalPages,
		TotalJuz:    30,
		TotalSurahs: 114,
		JuzList:     juzList,
		SurahList:   surahList,
	}
}
