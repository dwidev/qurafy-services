package quran_test

import (
	"testing"

	"qurafy-services/pkg/quran"
)

func TestGlobalVerseIndex(t *testing.T) {
	// First verse: Al-Fatihah 1
	idx, err := quran.GlobalVerseIndex(1, 1)
	if err != nil || idx != 1 {
		t.Errorf("expected 1:1 to be index 1, got %d, err: %v", idx, err)
	}

	// Last verse: An-Nas 6
	idx, err = quran.GlobalVerseIndex(114, 6)
	if err != nil || idx != quran.TotalVerses {
		t.Errorf("expected 114:6 to be index %d, got %d, err: %v", quran.TotalVerses, idx, err)
	}

	// Invalid surah
	_, err = quran.GlobalVerseIndex(0, 1)
	if err == nil {
		t.Error("expected error for surah 0")
	}

	// Invalid verse
	_, err = quran.GlobalVerseIndex(1, 10)
	if err == nil {
		t.Error("expected error for verse 10 in Al-Fatihah")
	}
}

func TestVerseFromGlobalIndex(t *testing.T) {
	// Index 1 -> 1:1
	surah, verse, err := quran.VerseFromGlobalIndex(1)
	if err != nil || surah != 1 || verse != 1 {
		t.Errorf("expected index 1 to be 1:1, got %d:%d, err: %v", surah, verse, err)
	}

	// Index 6236 -> 114:6
	surah, verse, err = quran.VerseFromGlobalIndex(6236)
	if err != nil || surah != 114 || verse != 6 {
		t.Errorf("expected index 6236 to be 114:6, got %d:%d, err: %v", surah, verse, err)
	}

	// Out of range
	_, _, err = quran.VerseFromGlobalIndex(0)
	if err == nil {
		t.Error("expected error for index 0")
	}
	_, _, err = quran.VerseFromGlobalIndex(7000)
	if err == nil {
		t.Error("expected error for index 7000")
	}
}

func TestVersesBetween(t *testing.T) {
	// Al-Fatihah has 7 verses
	count := quran.VersesBetween(1, 1, 1, 7)
	if count != 7 {
		t.Errorf("expected 7 verses between 1:1 and 1:7, got %d", count)
	}
}

func TestJuzForGlobalIndexAndStart(t *testing.T) {
	// Index 1 is Juz 1
	juz := quran.JuzForGlobalIndex(1)
	if juz != 1 {
		t.Errorf("expected index 1 to be juz 1, got %d", juz)
	}

	// Juz 30 start is 78:1
	surah, verse, err := quran.JuzStart(30)
	if err != nil || surah != 78 || verse != 1 {
		t.Errorf("expected Juz 30 start at 78:1, got %d:%d, err: %v", surah, verse, err)
	}
}

func TestSurahByNumber(t *testing.T) {
	meta := quran.SurahByNumber(1)
	if meta.NameEn != "Al-Fatihah" || meta.Verses != 7 {
		t.Errorf("expected Al-Fatihah with 7 verses, got %+v", meta)
	}
}

func TestHasBismillahPre(t *testing.T) {
	tests := []struct {
		surah int
		want  bool
	}{
		{1, false},  // Al-Fatihah carries the bismillah as verse 1, not as a header.
		{2, true},   // Al-Baqarah opens with a bismillah header.
		{9, false},  // At-Tawbah is the sole surah without a bismillah.
		{27, true},  // An-Naml: still opens with a header (Sulayman's letter aside).
		{114, true}, // An-Nas.
		{115, false},
		{0, false},
	}

	for _, tt := range tests {
		if got := quran.HasBismillahPre(tt.surah); got != tt.want {
			t.Errorf("HasBismillahPre(%d) = %v, want %v", tt.surah, got, tt.want)
		}
	}
}

func TestGetMetadata(t *testing.T) {
	meta := quran.GetMetadata()
	if meta.TotalVerses != 6236 {
		t.Errorf("expected 6236 verses, got %d", meta.TotalVerses)
	}
	if meta.TotalPages != 604 {
		t.Errorf("expected 604 pages, got %d", meta.TotalPages)
	}
	if meta.TotalJuz != 30 {
		t.Errorf("expected 30 juz, got %d", meta.TotalJuz)
	}
	if meta.TotalSurahs != 114 {
		t.Errorf("expected 114 surahs, got %d", meta.TotalSurahs)
	}
	if len(meta.JuzList) != 30 {
		t.Errorf("expected 30 juz items, got %d", len(meta.JuzList))
	}
	if len(meta.SurahList) != 114 {
		t.Errorf("expected 114 surah items, got %d", len(meta.SurahList))
	}

	// Check Juz 1
	juz1 := meta.JuzList[0]
	if juz1.Juz != 1 || juz1.Surah != 1 || juz1.Verse != 1 || juz1.StartPage != 1 || juz1.GlobalVerseIndex != 1 {
		t.Errorf("unexpected Juz 1 data: %+v", juz1)
	}

	// Check Juz 30
	juz30 := meta.JuzList[29]
	if juz30.Juz != 30 || juz30.Surah != 78 || juz30.Verse != 1 || juz30.StartPage != 582 || juz30.GlobalVerseIndex != 5673 {
		t.Errorf("unexpected Juz 30 data: %+v", juz30)
	}

	// Check Surah 1
	surah1 := meta.SurahList[0]
	if surah1.Number != 1 || surah1.NameEn != "Al-Fatihah" || surah1.TotalVerses != 7 {
		t.Errorf("unexpected Surah 1 data: %+v", surah1)
	}

	// Check Surah 114
	surah114 := meta.SurahList[113]
	if surah114.Number != 114 || surah114.NameEn != "An-Nas" || surah114.TotalVerses != 6 {
		t.Errorf("unexpected Surah 114 data: %+v", surah114)
	}
}

func TestEstimatedReading(t *testing.T) {
	testCases := []struct {
		verseCount int
		expected   string
	}{
		{verseCount: 4, expected: "1m"},       // 4 * 15s = 60s = 1m
		{verseCount: 200, expected: "50m"},    // 200 * 15s = 3000s = 50m
		{verseCount: 240, expected: "1j"},     // 240 * 15s = 3600s = 60m = 1j
		{verseCount: 300, expected: "1j 15m"}, // 300 * 15s = 4500s = 75m = 1j 15m
	}

	for _, tc := range testCases {
		result := quran.EstimatedReading(tc.verseCount)
		if result != tc.expected {
			t.Errorf("EstimatedReading(%d) = %q, expected %q", tc.verseCount, result, tc.expected)
		}
	}
}
