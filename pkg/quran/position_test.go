package quran

import (
	"encoding/json"
	"testing"
)

// TestPositionJSONShape mengunci kontrak wire `Position`: field yang ada, nama
// tag, dan ketiadaan `surahName` lama. Ini pengaman agar rename tak diam-diam
// kembali atau field baru lolos tanpa sengaja.
func TestPositionJSONShape(t *testing.T) {
	t.Parallel()

	raw, err := json.Marshal(Position{
		Page: 5, Surah: 2, Verse: 41, Juz: 1,
		SurahNameID: "Al-Baqarah", SurahNameArabic: "البقرة",
	})
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}

	var got map[string]any
	if err := json.Unmarshal(raw, &got); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}

	want := []string{"page", "surah", "verse", "juz", "surahNameId", "surahNameArabic"}
	for _, key := range want {
		if _, ok := got[key]; !ok {
			t.Errorf("field %q hilang dari JSON: %s", key, raw)
		}
	}

	// `surahName` lama HARUS tidak ada — itu inti perubahan ini.
	if _, ok := got["surahName"]; ok {
		t.Errorf("field lama `surahName` masih muncul: %s", raw)
	}
	if _, ok := got["surahNameAr"]; ok {
		t.Errorf("field lama `surahNameAr` masih muncul: %s", raw)
	}

	if len(got) != len(want) {
		t.Errorf("jumlah field = %d, mau %d: %s", len(got), len(want), raw)
	}
}

// TestPositionNoOmitEmpty memastikan juz/page/nama surah selalu hadir walau
// bernilai nol, supaya klien dapat mengandalkan field-nya ada.
func TestPositionNoOmitEmpty(t *testing.T) {
	t.Parallel()

	raw, err := json.Marshal(Position{})
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}

	var got map[string]any
	if err := json.Unmarshal(raw, &got); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}

	for _, key := range []string{"page", "juz", "surahNameId", "surahNameArabic"} {
		if _, ok := got[key]; !ok {
			t.Errorf("field %q harus tetap muncul saat nol (tanpa omitempty): %s", key, raw)
		}
	}
}

// TestNewPosition melengkapi juz/page/nama dari metadata surah+ayat.
func TestNewPosition(t *testing.T) {
	t.Parallel()

	pos := NewPosition(2, 41)
	if pos.Surah != 2 || pos.Verse != 41 {
		t.Fatalf("surah/verse salah: %+v", pos)
	}
	if pos.SurahNameID != "Al-Baqarah" {
		t.Errorf("SurahNameID = %q, mau Al-Baqarah", pos.SurahNameID)
	}
	if pos.SurahNameArabic != "البقرة" {
		t.Errorf("SurahNameArabic = %q, mau البقرة", pos.SurahNameArabic)
	}
	if pos.Juz != 1 {
		t.Errorf("Juz = %d, mau 1", pos.Juz)
	}
	if pos.Page != 7 {
		t.Errorf("Page = %d, mau 7", pos.Page)
	}
}

// TestNewPositionOutOfRange memastikan input tak valid tidak panic dan tidak
// mengarang juz/page (biarkan nol).
func TestNewPositionOutOfRange(t *testing.T) {
	t.Parallel()

	pos := NewPosition(999, 1)
	if pos.Juz != 0 || pos.Page != 0 || pos.SurahNameID != "" {
		t.Fatalf("input tak valid harus kosong: %+v", pos)
	}
}

// TestWithSurahNames mengisi nama tanpa menyentuh surah/verse/juz/page.
func TestWithSurahNames(t *testing.T) {
	t.Parallel()

	pos := Position{Surah: 114, Verse: 6, Page: 604, Juz: 30}.WithSurahNames()
	if pos.SurahNameID != "An-Nas" || pos.SurahNameArabic != "الناس" {
		t.Fatalf("nama surah salah: %+v", pos)
	}
	if pos.Page != 604 || pos.Juz != 30 {
		t.Fatalf("juz/page tak boleh berubah: %+v", pos)
	}
}
