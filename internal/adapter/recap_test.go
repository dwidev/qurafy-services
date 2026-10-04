package adapter

import (
	"context"
	"testing"

	quranentity "qurafy-services/internal/quran/entity"
)

// fakeSurahLookup returns a surah whose transliteration and translated meaning
// differ, which is exactly the shape that let the recap regress to "Sapi Betina".
type fakeSurahLookup struct {
	surah quranentity.Surah
}

func (f fakeSurahLookup) GetSurahByID(context.Context, int) (quranentity.Surah, bool, error) {
	return f.surah, true, nil
}

func alBaqarah() quranentity.Surah {
	return quranentity.Surah{
		ID:         2,
		NameArabic: "البقرة",
		NameSimple: "Al-Baqarah",
		NameEn:     "The Cow",
		NameId:     "Sapi Betina",
	}
}

// TestResolveSurahUsesTransliterationNotTranslatedMeaning guards the recap bug
// where the surah was named by its meaning ("Sapi Betina") instead of its name
// ("Al-Baqarah"). The rule is shared with the notification copy; see the note on
// quranentity.Surah.
func TestResolveSurahUsesTransliterationNotTranslatedMeaning(t *testing.T) {
	source := NewRecapScheduleSource(nil, fakeSurahLookup{surah: alBaqarah()})

	_, nameID, nameArabic := source.resolveSurah(context.Background(), 2)

	if nameID != "Al-Baqarah" {
		t.Errorf("surahNameId must be the transliteration, got %q", nameID)
	}
	if nameID == "Sapi Betina" {
		t.Error("surahNameId must never be the translated meaning")
	}
	if nameArabic != "البقرة" {
		t.Errorf("expected Arabic name 'البقرة', got %q", nameArabic)
	}
}

// TestResolveSurahMemoises guards the per-surah cache so a week's repeated surah
// is resolved once, and that the cached value carries the transliteration.
func TestResolveSurahMemoises(t *testing.T) {
	source := NewRecapScheduleSource(nil, fakeSurahLookup{surah: alBaqarah()})
	ctx := context.Background()

	_, first, _ := source.resolveSurah(ctx, 2)
	_, second, _ := source.resolveSurah(ctx, 2)

	if first != second {
		t.Errorf("cached name differs: %q vs %q", first, second)
	}
	if cached, ok := source.cache[2]; !ok || cached.SurahNameID != "Al-Baqarah" {
		t.Errorf("cache must hold the transliteration, got %+v", cached)
	}
}

// TestResolveSurahNonPositive covers the guard for sentinel surah numbers.
func TestResolveSurahNonPositive(t *testing.T) {
	source := NewRecapScheduleSource(nil, fakeSurahLookup{surah: alBaqarah()})

	if _, name, arabic := source.resolveSurah(context.Background(), 0); name != "" || arabic != "" {
		t.Errorf("surah 0 must resolve empty, got %q / %q", name, arabic)
	}
}
