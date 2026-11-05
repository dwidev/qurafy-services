package usecase

import (
	"testing"
	"time"

	"qurafy-services/internal/khatam/entity"
	quranpkg "qurafy-services/pkg/quran"
)

func TestGenerateSchedules_VersePreciseAndLanding(t *testing.T) {
	startDate := time.Date(2026, 9, 1, 0, 0, 0, 0, time.UTC)
	targetDate := time.Date(2026, 9, 30, 0, 0, 0, 0, time.UTC) // 30 days
	startPos := entity.ReadingPosition{Surah: 1, Verse: 1}

	schedules, err := GenerateSchedules(startPos, startDate, targetDate)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if len(schedules) != 30 {
		t.Fatalf("expected 30 schedules, got %d", len(schedules))
	}

	// Verify first schedule starts at 1:1
	first := schedules[0]
	if first.StartPosition.Surah != 1 || first.StartPosition.Verse != 1 {
		t.Errorf("expected first schedule start 1:1, got %d:%d", first.StartPosition.Surah, first.StartPosition.Verse)
	}

	// Verify last schedule ends at 114:6
	last := schedules[len(schedules)-1]
	if last.EndPosition.Surah != 114 || last.EndPosition.Verse != 6 {
		t.Errorf("expected last schedule end 114:6, got %d:%d", last.EndPosition.Surah, last.EndPosition.Verse)
	}

	// Verify no overlap and continuous chain
	for i := 0; i < len(schedules)-1; i++ {
		currEnd, _ := quranpkg.GlobalVerseIndex(schedules[i].EndPosition.Surah, schedules[i].EndPosition.Verse)
		nextStart, _ := quranpkg.GlobalVerseIndex(schedules[i+1].StartPosition.Surah, schedules[i+1].StartPosition.Verse)

		if nextStart != currEnd+1 {
			t.Errorf("overlap or gap between day %d (end: %d) and day %d (start: %d)",
				schedules[i].DayNumber, currEnd, schedules[i+1].DayNumber, nextStart)
		}

		if schedules[i].VerseCount <= 0 {
			t.Errorf("day %d has invalid VerseCount %d", schedules[i].DayNumber, schedules[i].VerseCount)
		}

		if schedules[i].EstimatedReading == "" {
			t.Errorf("day %d has empty EstimatedReading", schedules[i].DayNumber)
		}
	}
}

func TestGenerateSchedules_InvalidDateRange(t *testing.T) {
	startDate := time.Date(2026, 9, 30, 0, 0, 0, 0, time.UTC)
	targetDate := time.Date(2026, 9, 1, 0, 0, 0, 0, time.UTC)
	startPos := entity.ReadingPosition{Surah: 1, Verse: 1}

	_, err := GenerateSchedules(startPos, startDate, targetDate)
	if err == nil {
		t.Error("expected error for targetDate before startDate, got nil")
	}
}

func TestWithinBoundary(t *testing.T) {
	start := entity.ReadingPosition{Surah: 1, Verse: 1}
	end := entity.ReadingPosition{Surah: 2, Verse: 5}

	// Inside
	validPos := entity.ReadingPosition{Surah: 1, Verse: 7}
	inside, err := withinBoundary(validPos, start, end)
	if err != nil || !inside {
		t.Errorf("expected 1:7 to be inside boundary 1:1 - 2:5, got %v, err: %v", inside, err)
	}

	// Outside (before start)
	outsidePos := entity.ReadingPosition{Surah: 2, Verse: 10}
	inside, err = withinBoundary(outsidePos, start, end)
	if err != nil || inside {
		t.Errorf("expected 2:10 to be outside boundary 1:1 - 2:5, got %v, err: %v", inside, err)
	}
}

func TestResolveStartPosition(t *testing.T) {
	// Surah + Verse
	surah, ayah, err := resolveStartPosition(entity.ReadingPosition{Surah: 2, Verse: 255})
	if err != nil || surah != 2 || ayah != 255 {
		t.Errorf("expected 2:255, got %d:%d, err: %v", surah, ayah, err)
	}

	// Juz
	surah, ayah, err = resolveStartPosition(entity.ReadingPosition{Juz: 30})
	if err != nil || surah != 78 || ayah != 1 {
		t.Errorf("expected Juz 30 to start at 78:1, got %d:%d, err: %v", surah, ayah, err)
	}

	// Page
	surah, ayah, err = resolveStartPosition(entity.ReadingPosition{Page: 1})
	if err != nil || surah != 1 || ayah != 1 {
		t.Errorf("expected Page 1 to start at 1:1, got %d:%d, err: %v", surah, ayah, err)
	}

	// Empty defaults to 1:1 (Al-Fatihah 1:1)
	surah, ayah, err = resolveStartPosition(entity.ReadingPosition{})
	if err != nil || surah != 1 || ayah != 1 {
		t.Errorf("expected empty position to default to 1:1, got %d:%d, err: %v", surah, ayah, err)
	}

	// Matching Surah+Verse with Page and Juz
	surah, ayah, err = resolveStartPosition(entity.ReadingPosition{Surah: 1, Verse: 1, Page: 1, Juz: 1})
	if err != nil || surah != 1 || ayah != 1 {
		t.Errorf("expected matching position 1:1, got %d:%d, err: %v", surah, ayah, err)
	}

	// Conflicting Surah+Verse and Page
	_, _, err = resolveStartPosition(entity.ReadingPosition{Surah: 1, Verse: 1, Page: 10})
	if err == nil {
		t.Error("expected error for conflicting Page and Surah:Verse, got nil")
	}

	// Conflicting Surah+Verse and Juz
	_, _, err = resolveStartPosition(entity.ReadingPosition{Surah: 1, Verse: 1, Juz: 30})
	if err == nil {
		t.Error("expected error for conflicting Juz and Surah:Verse, got nil")
	}

	// Conflicting Page and Juz
	_, _, err = resolveStartPosition(entity.ReadingPosition{Page: 10, Juz: 30})
	if err == nil {
		t.Error("expected error for providing both Page and Juz, got nil")
	}

	// Partial Surah without Verse
	_, _, err = resolveStartPosition(entity.ReadingPosition{Surah: 2})
	if err == nil {
		t.Error("expected error for partial surah without verse, got nil")
	}

	// Partial Verse without Surah
	_, _, err = resolveStartPosition(entity.ReadingPosition{Verse: 5})
	if err == nil {
		t.Error("expected error for partial verse without surah, got nil")
	}

	// Invalid Surah
	_, _, err = resolveStartPosition(entity.ReadingPosition{Surah: 150, Verse: 1})
	if err == nil {
		t.Error("expected error for surah 150, got nil")
	}

	// Invalid Verse for Surah
	_, _, err = resolveStartPosition(entity.ReadingPosition{Surah: 1, Verse: 10})
	if err == nil {
		t.Error("expected error for Al-Fatihah verse 10, got nil")
	}

	// Invalid Page
	_, _, err = resolveStartPosition(entity.ReadingPosition{Page: 700})
	if err == nil {
		t.Error("expected error for page 700, got nil")
	}

	// Invalid Juz
	_, _, err = resolveStartPosition(entity.ReadingPosition{Juz: 35})
	if err == nil {
		t.Error("expected error for juz 35, got nil")
	}
}

func TestEnrichPosition_OverwritesClientSuppliedNames(t *testing.T) {
	// Klien boleh mengirim nama kosong atau salah: server selalu menimpanya
	// dari metadata surah, jadi apa pun yang masuk ke DB selalu terisi.
	cases := []struct {
		name string
		pos  entity.ReadingPosition
	}{
		{"kosong", entity.ReadingPosition{Surah: 2, Verse: 255}},
		{"nama latin salah", entity.ReadingPosition{Surah: 2, Verse: 255, SurahNameID: "Salah"}},
		{"nama arab salah", entity.ReadingPosition{Surah: 2, Verse: 255, SurahNameArabic: "خطأ"}},
		{"keduanya nama lama", entity.ReadingPosition{Surah: 2, Verse: 255, SurahNameID: "Old", SurahNameArabic: "Old"}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := EnrichPosition(tc.pos)
			if got.SurahNameID != "Al-Baqarah" {
				t.Errorf("surahNameId = %q, mau Al-Baqarah", got.SurahNameID)
			}
			if got.SurahNameArabic != "البقرة" {
				t.Errorf("surahNameArabic = %q, mau البقرة", got.SurahNameArabic)
			}
			if got.Juz == 0 || got.Page == 0 {
				t.Errorf("juz/page tidak terisi: %+v", got)
			}
		})
	}
}

// Posisi dengan surah/ayat di luar rentang valid tak bisa diperkaya: guard
// mengembalikannya apa adanya, tanpa panic. Jalur tulis tetap menolak posisi
// seperti ini sebelum sampai ke DB (lihat validasi surah/verse > 0).
func TestEnrichPosition_InvalidVerseLeftUntouched(t *testing.T) {
	got := EnrichPosition(entity.ReadingPosition{Surah: 0, Verse: 1, SurahNameID: ""})
	if got.SurahNameID != "" || got.SurahNameArabic != "" {
		t.Errorf("posisi invalid tak boleh diisi nama: %+v", got)
	}
}

func TestNextPosition(t *testing.T) {
	pos := entity.ReadingPosition{Surah: 1, Verse: 7}
	next := nextPosition(pos)

	if next.Surah != 2 || next.Verse != 1 {
		t.Errorf("expected next of 1:7 to be 2:1, got %d:%d", next.Surah, next.Verse)
	}
}

func TestIsFinalKhatamVerse(t *testing.T) {
	if !isFinalKhatamVerse(entity.ReadingPosition{Surah: 114, Verse: 6}) {
		t.Error("expected 114:6 to be final khatam verse")
	}

	if isFinalKhatamVerse(entity.ReadingPosition{Surah: 114, Verse: 5}) {
		t.Error("expected 114:5 to NOT be final khatam verse")
	}
}

func TestComputeSessionSummary_ResumePosition(t *testing.T) {
	duration := 600

	t.Run("mengikuti ujung terjauh, bukan sesi terakhir di slice", func(t *testing.T) {
		sessions := []entity.ReadingSession{
			{EndPosition: &entity.ReadingPosition{Surah: 2, Verse: 141}, DurationSeconds: &duration},
			{EndPosition: &entity.ReadingPosition{Surah: 2, Verse: 140}, DurationSeconds: &duration},
		}

		summary := ComputeSessionSummary(sessions)
		if summary == nil {
			t.Fatal("summary nil, mau terisi")
		}
		if summary.LastReadPosition == nil || summary.LastReadPosition.Verse != 140 {
			t.Fatalf("lastReadPosition = %+v, mau 2:140 (sesi terakhir)", summary.LastReadPosition)
		}
		if summary.ResumePosition == nil {
			t.Fatal("resumePosition nil, mau 2:142")
		}
		if summary.ResumePosition.Surah != 2 || summary.ResumePosition.Verse != 142 {
			t.Fatalf("resumePosition = %d:%d, mau 2:142", summary.ResumePosition.Surah, summary.ResumePosition.Verse)
		}
		if summary.ResumePosition.Juz != 2 || summary.ResumePosition.Page == 0 {
			t.Fatalf("resumePosition juz/page tidak diisi: %+v", summary.ResumePosition)
		}
	})

	t.Run("nil bila tidak ada sesi yang punya endPosition", func(t *testing.T) {
		summary := ComputeSessionSummary([]entity.ReadingSession{{DurationSeconds: &duration}})
		if summary == nil || summary.ResumePosition != nil {
			t.Fatalf("resumePosition = %+v, mau nil", summary)
		}
	})

	t.Run("nil di ayat terakhir Al-Qur'an", func(t *testing.T) {
		summary := ComputeSessionSummary([]entity.ReadingSession{
			{EndPosition: &entity.ReadingPosition{Surah: 114, Verse: 6}},
		})
		if summary == nil || summary.ResumePosition != nil {
			t.Fatalf("resumePosition = %+v, mau nil di 114:6", summary)
		}
	})
}

func TestEstimatedReading(t *testing.T) {
	tests := []struct {
		verseCount int
		expected   string
	}{
		{verseCount: 4, expected: "1m"},       // 4 * 15s = 60s = 1m
		{verseCount: 200, expected: "50m"},    // 200 * 15s = 3000s = 50m
		{verseCount: 240, expected: "1j"},     // 240 * 15s = 3600s = 60m = 1j
		{verseCount: 300, expected: "1j 15m"}, // 300 * 15s = 4500s = 75m = 1j 15m
	}

	for _, tc := range tests {
		result := quranpkg.EstimatedReading(tc.verseCount)
		if result != tc.expected {
			t.Errorf("EstimatedReading(%d) = %q, expected %q", tc.verseCount, result, tc.expected)
		}
	}
}
