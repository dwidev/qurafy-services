package adapter

import (
	"context"
	"sync"
	"testing"
	"time"

	khatamentity "qurafy-services/internal/khatam/entity"
	khatamrepo "qurafy-services/internal/khatam/repository"
	quranentity "qurafy-services/internal/quran/entity"
)

// fakeScheduleRepo serves the recap query without a database, so the adapter's
// row-to-entity mapping (including the mood passthrough) is exercised directly.
type fakeScheduleRepo struct {
	khatamrepo.ScheduleRepository
	schedules []khatamentity.RecapScheduleRow
}

func (f fakeScheduleRepo) FindSchedulesForRecap(context.Context, string, time.Time, time.Time) ([]khatamentity.RecapScheduleRow, error) {
	return f.schedules, nil
}

func (f fakeScheduleRepo) FindSessionsForRecap(context.Context, string, time.Time, time.Time) ([]khatamentity.RecapSessionRow, error) {
	return nil, nil
}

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

// TestResolveSurahIsConcurrencySafe guards the memo map, which is a field on a
// singleton adapter and therefore read and written by every recap request at
// once. A bare Go map read racing a write aborts the process with an
// unrecoverable fatal error, so this must fail under -race before the lock was
// added. Many goroutines hit cold surahs so the first access writes while
// others read.
func TestResolveSurahIsConcurrencySafe(t *testing.T) {
	source := NewRecapScheduleSource(nil, fakeSurahLookup{surah: alBaqarah()})
	ctx := context.Background()

	const (
		goroutines = 64
		iterations = 64
	)

	var waitGroup sync.WaitGroup
	start := make(chan struct{})

	for g := 0; g < goroutines; g++ {
		waitGroup.Add(1)

		go func(seed int) {
			defer waitGroup.Done()
			<-start // release every goroutine at once to maximise overlap

			for i := 0; i < iterations; i++ {
				// Vary the surah so the map keeps growing while others read.
				surah := (seed + i) % 8
				if surah == 0 {
					surah = 1
				}

				source.resolveSurah(ctx, surah)
			}
		}(g)
	}

	close(start)
	waitGroup.Wait()
}

// TestFindSchedulesForRecapCarriesFeelingMood guards that the plaintext mood
// survives the row-to-entity mapping. The mood is stored NOT NULL on the
// reflection, so a reflection without it would be a silent data loss.
func TestFindSchedulesForRecapCarriesFeelingMood(t *testing.T) {
	encrypted := "ciphertext-base64"
	iv := "test-iv"
	emoji := "🤲"
	label := "Tenang & Bersyukur"

	source := NewRecapScheduleSource(
		fakeScheduleRepo{schedules: []khatamentity.RecapScheduleRow{
			{
				ScheduleID:       "11111111-1111-1111-1111-111111111111",
				PlanID:           "22222222-2222-2222-2222-222222222222",
				PlanName:         "Khatam Ramadhan",
				DayNumber:        1,
				ScheduledDate:    time.Date(2026, time.September, 21, 0, 0, 0, 0, time.UTC),
				StartPosition:    khatamentity.ReadingPosition{Page: 106, Surah: 5, Verse: 1, Juz: 6},
				EncryptedContent: &encrypted,
				EncryptionIv:     &iv,
				FeelingEmoji:     &emoji,
				FeelingLabel:     &label,
			},
		}},
		fakeSurahLookup{surah: quranentity.Surah{ID: 5, NameSimple: "Al-Ma'idah", NameArabic: "المائدة"}},
	)

	rows, err := source.FindSchedulesForRecap(
		context.Background(), "user-1",
		time.Date(2026, time.September, 21, 0, 0, 0, 0, time.UTC),
		time.Date(2026, time.September, 27, 0, 0, 0, 0, time.UTC),
	)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(rows) != 1 {
		t.Fatalf("expected 1 schedule, got %d", len(rows))
	}

	reflection := rows[0].Reflection
	if reflection == nil {
		t.Fatal("expected a reflection to be carried through")
	}
	if reflection.FeelingEmoji != "🤲" || reflection.FeelingLabel != "Tenang & Bersyukur" {
		t.Errorf("expected mood passthrough, got %q / %q", reflection.FeelingEmoji, reflection.FeelingLabel)
	}
	if reflection.EncryptedContent != "ciphertext-base64" {
		t.Errorf("expected ciphertext passthrough, got %q", reflection.EncryptedContent)
	}
	if reflection.EncryptionIv == nil || *reflection.EncryptionIv != "test-iv" {
		t.Errorf("expected iv passthrough, got %+v", reflection.EncryptionIv)
	}
}

// TestFindSchedulesForRecapCarriesPlanFields guards the plan identity the recap
// needs to name the week: the plan name, its total days, and an order key derived
// from the plan's start date (lower = older). A plan row that lost its start date
// must still map — a zero key sorts first rather than panicking.
func TestFindSchedulesForRecapCarriesPlanFields(t *testing.T) {
	older := time.Date(2026, time.September, 1, 0, 0, 0, 0, time.UTC)

	source := NewRecapScheduleSource(
		fakeScheduleRepo{schedules: []khatamentity.RecapScheduleRow{
			{
				PlanName:      "Khatam Syawal",
				PlanTotalDays: 30,
				PlanStartDate: older.AddDate(0, 1, 0),
				DayNumber:     1,
				ScheduledDate: time.Date(2026, time.October, 1, 0, 0, 0, 0, time.UTC),
				StartPosition: khatamentity.ReadingPosition{Page: 1, Surah: 1, Verse: 1, Juz: 1},
			},
			{
				PlanName:      "Khatam Ramadhan",
				PlanTotalDays: 30,
				PlanStartDate: older,
				DayNumber:     5,
				ScheduledDate: time.Date(2026, time.September, 21, 0, 0, 0, 0, time.UTC),
				StartPosition: khatamentity.ReadingPosition{Page: 106, Surah: 5, Verse: 1, Juz: 6},
			},
			{
				PlanName:      "Plan Tanpa Tanggal",
				PlanTotalDays: 7,
				DayNumber:     1,
				ScheduledDate: time.Date(2026, time.September, 22, 0, 0, 0, 0, time.UTC),
				StartPosition: khatamentity.ReadingPosition{Page: 1, Surah: 1, Verse: 1, Juz: 1},
			},
		}},
		fakeSurahLookup{surah: quranentity.Surah{ID: 5, NameSimple: "Al-Ma'idah"}},
	)

	rows, err := source.FindSchedulesForRecap(
		context.Background(), "user-1",
		time.Date(2026, time.September, 21, 0, 0, 0, 0, time.UTC),
		time.Date(2026, time.October, 4, 0, 0, 0, 0, time.UTC),
	)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(rows) != 3 {
		t.Fatalf("expected 3 schedules, got %d", len(rows))
	}

	ramadhan := rows[1]
	if ramadhan.PlanName != "Khatam Ramadhan" {
		t.Errorf("expected plan name passthrough, got %q", ramadhan.PlanName)
	}
	if ramadhan.TotalDays != 30 {
		t.Errorf("expected totalDays 30, got %d", ramadhan.TotalDays)
	}
	if ramadhan.DayNumber != 5 {
		t.Errorf("expected dayNumber 5, got %d", ramadhan.DayNumber)
	}

	syawal := rows[0]
	if syawal.PlanOrder <= ramadhan.PlanOrder {
		t.Errorf("expected the later plan to sort after the older one: %d vs %d", syawal.PlanOrder, ramadhan.PlanOrder)
	}

	if rows[2].PlanOrder != 0 {
		t.Errorf("expected a zero order key for a plan without a start date, got %d", rows[2].PlanOrder)
	}
}

// TestFindSchedulesForRecapOmitsMoodWhenAbsent guards the LEFT JOIN case: a day
// with no reflection must not gain an empty mood object.
func TestFindSchedulesForRecapOmitsMoodWhenAbsent(t *testing.T) {
	source := NewRecapScheduleSource(
		fakeScheduleRepo{schedules: []khatamentity.RecapScheduleRow{
			{
				ScheduleID:    "11111111-1111-1111-1111-111111111111",
				PlanID:        "22222222-2222-2222-2222-222222222222",
				PlanName:      "Khatam Ramadhan",
				DayNumber:     1,
				ScheduledDate: time.Date(2026, time.September, 21, 0, 0, 0, 0, time.UTC),
				StartPosition: khatamentity.ReadingPosition{Page: 106, Surah: 5, Verse: 1, Juz: 6},
			},
		}},
		fakeSurahLookup{surah: quranentity.Surah{ID: 5, NameSimple: "Al-Ma'idah"}},
	)

	rows, err := source.FindSchedulesForRecap(
		context.Background(), "user-1",
		time.Date(2026, time.September, 21, 0, 0, 0, 0, time.UTC),
		time.Date(2026, time.September, 27, 0, 0, 0, 0, time.UTC),
	)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if rows[0].Reflection != nil {
		t.Errorf("expected no reflection for a reflectionless day, got %+v", rows[0].Reflection)
	}
}
