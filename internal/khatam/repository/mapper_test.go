package repository

import (
	"strings"
	"testing"
	"time"

	quranpkg "qurafy-services/pkg/quran"
)

// TestUnmarshalPosition_LegacyFallback melindungi data historis (termasuk khatam
// UAT yang sudah tersimpan sebelum rename) yang masih memakai key `surahName`.
// Tanpa fallback, nama surah akan hilang diam-diam pada posisi lama.
func TestUnmarshalPosition_LegacyFallback(t *testing.T) {
	t.Parallel()

	t.Run("bentuk lama surahName", func(t *testing.T) {
		raw := []byte(`{"page":5,"surah":2,"verse":41,"juz":1,"surahName":"Al-Baqarah"}`)
		got := unmarshalPosition(raw)

		if got.SurahNameID != "Al-Baqarah" {
			t.Errorf("SurahNameID = %q, mau Al-Baqarah (fallback dari surahName)", got.SurahNameID)
		}
		// Nama Arab tak ada di data lama → dihitung ulang dari metadata.
		if got.SurahNameArabic != "البقرة" {
			t.Errorf("SurahNameArabic = %q, mau البقرة (dari metadata)", got.SurahNameArabic)
		}
		if got.Surah != 2 || got.Verse != 41 || got.Juz != 1 || got.Page != 5 {
			t.Errorf("field inti berubah: %+v", got)
		}
	})

	t.Run("bentuk baru tidak tersentuh fallback", func(t *testing.T) {
		raw := []byte(`{"page":5,"surah":2,"verse":41,"juz":1,"surahNameId":"Al-Baqarah","surahNameArabic":"البقرة"}`)
		got := unmarshalPosition(raw)

		if got.SurahNameID != "Al-Baqarah" || got.SurahNameArabic != "البقرة" {
			t.Errorf("bentuk baru salah: %+v", got)
		}
	})

	// Nama Arab eksplisit tak boleh ditimpa oleh metadata.
	t.Run("nama arab eksplisit dipertahankan", func(t *testing.T) {
		raw := []byte(`{"surah":2,"verse":41,"surahNameId":"Al-Baqarah","surahNameArabic":"NamaKustom"}`)
		got := unmarshalPosition(raw)
		if got.SurahNameArabic != "NamaKustom" {
			t.Errorf("SurahNameArabic = %q, mau dipertahankan NamaKustom", got.SurahNameArabic)
		}
	})

	t.Run("json kosong tidak panic", func(t *testing.T) {
		got := unmarshalPosition([]byte(`{}`))
		if got != (quranpkg.Position{}) {
			t.Errorf("posisi kosong = %+v, mau zero value", got)
		}
	})
}

// TestMarshalPosition_NewShape mengunci bahwa posisi yang ditulis memakai bentuk
// baru (tanpa `surahName`), supaya data baru tak balik ke bentuk lama.
func TestMarshalPosition_NewShape(t *testing.T) {
	t.Parallel()

	raw := string(marshalPosition(quranpkg.Position{
		Page: 5, Surah: 2, Verse: 41, Juz: 1,
		SurahNameID: "Al-Baqarah", SurahNameArabic: "البقرة",
	}))

	if !strings.Contains(raw, "surahNameId") || !strings.Contains(raw, "surahNameArabic") ||
		!strings.Contains(raw, `"page"`) || !strings.Contains(raw, `"juz"`) {
		t.Errorf("bentuk baru tak lengkap: %s", raw)
	}
	if strings.Contains(raw, `"surahName"`) {
		t.Errorf("bentuk lama `surahName` masih ditulis: %s", raw)
	}
}

func TestWithinActiveHaid_IncludesOpenPeriodStartOnwards(t *testing.T) {
	start := time.Date(2026, 12, 12, 0, 0, 0, 0, time.UTC)
	if withinActiveHaid(start.AddDate(0, 0, -1), &start) {
		t.Error("day before haid start must not be paused")
	}
	if !withinActiveHaid(start, &start) || !withinActiveHaid(start.AddDate(0, 0, 5), &start) {
		t.Error("days from haid start onwards must derive paused")
	}
	if withinActiveHaid(start, nil) {
		t.Error("nil haid start must not pause")
	}
}
