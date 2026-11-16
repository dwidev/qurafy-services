package usecase

import (
	"testing"
	"time"

	"qurafy-services/internal/milestone/entity"
	quranpkg "qurafy-services/pkg/quran"
)

func TestCompletedJuzRequiresEveryVerse(t *testing.T) {
	startSurah, startVerse, err := quranpkg.JuzStart(1)
	if err != nil {
		t.Fatalf("JuzStart(1): %v", err)
	}

	nextSurah, nextVerse, err := quranpkg.JuzStart(2)
	if err != nil {
		t.Fatalf("JuzStart(2): %v", err)
	}

	full := entity.ScheduleRange{
		StartSurah: startSurah,
		StartVerse: startVerse,
		EndSurah:   nextSurah,
		EndVerse:   nextVerse - 1,
	}

	if got := completedJuz([]entity.ScheduleRange{full}); len(got) != 1 || got[0] != 1 {
		t.Fatalf("full juz = %v, want [1]", got)
	}

	partial := full
	partial.EndVerse = nextVerse - 2

	if got := completedJuz([]entity.ScheduleRange{partial}); len(got) != 0 {
		t.Fatalf("partial juz = %v, want none", got)
	}

	// Two plans that split the same juz still complete it once.
	startIndex, _ := quranpkg.GlobalVerseIndex(startSurah, startVerse)
	endIndex, _ := quranpkg.GlobalVerseIndex(nextSurah, nextVerse-1)
	split := (startIndex + endIndex) / 2
	splitSurah, splitVerse, _ := quranpkg.VerseFromGlobalIndex(split)
	afterSurah, afterVerse, _ := quranpkg.VerseFromGlobalIndex(split + 1)

	first := entity.ScheduleRange{StartSurah: startSurah, StartVerse: startVerse, EndSurah: splitSurah, EndVerse: splitVerse}
	second := entity.ScheduleRange{StartSurah: afterSurah, StartVerse: afterVerse, EndSurah: nextSurah, EndVerse: nextVerse - 1}

	if got := completedJuz([]entity.ScheduleRange{first, second}); len(got) != 1 || got[0] != 1 {
		t.Fatalf("split juz = %v, want [1]", got)
	}
}

func TestUnlockedBetweenUsesCatalogOrder(t *testing.T) {
	old := entity.Rollup{}
	next := entity.Rollup{
		CompletedJuz:       []int{1, 2, 3, 4, 5},
		SchedulesCompleted: 12,
		KhatamCount:        1,
		LongestStreakDays:  10,
	}

	got := unlockedBetween(old, next)
	want := []string{"juz_1", "juz_5", "activity_1", "activity_10", "streak_10", "khatam_1"}

	if len(got) != len(want) {
		t.Fatalf("unlocked = %v, want %v", got, want)
	}

	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("unlocked[%d] = %q, want %q", i, got[i], want[i])
		}
	}
}

func TestTimeBadgesWindows(t *testing.T) {
	loc := time.FixedZone("WIB", 7*3600)

	cases := []struct {
		name string
		hour int
		min  int
		want []string
	}{
		{name: "dawn", hour: 5, min: 0, want: []string{"dawn_guard"}},
		{name: "last third", hour: 2, min: 0, want: []string{"night_guard"}},
		{name: "outside", hour: 12, min: 0, want: nil},
	}

	for _, c := range cases {
		got := timeBadges(time.Date(2026, 1, 1, c.hour, c.min, 0, 0, loc), loc)
		if len(got) != len(c.want) {
			t.Fatalf("%s: got %v, want %v", c.name, got, c.want)
		}

		for i := range c.want {
			if got[i] != c.want[i] {
				t.Fatalf("%s[%d]: got %q, want %q", c.name, i, got[i], c.want[i])
			}
		}
	}
}

func TestRamadanWindow(t *testing.T) {
	loc := time.FixedZone("WIB", 7*3600)

	if !inRamadan(time.Date(2027, 2, 8, 0, 0, 0, 0, loc), loc) {
		t.Fatal("start of Ramadan should count")
	}

	if !inRamadan(time.Date(2027, 3, 9, 23, 59, 0, 0, loc), loc) {
		t.Fatal("end of Ramadan should count")
	}

	if inRamadan(time.Date(2027, 3, 10, 0, 0, 0, 0, loc), loc) {
		t.Fatal("day after Ramadan should not count")
	}
}
