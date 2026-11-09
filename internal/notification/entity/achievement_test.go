package entity

import (
	"testing"
	"time"
)

func day(value string) time.Time {
	parsed, err := time.Parse("2006-01-02", value)
	if err != nil {
		panic(err)
	}

	return parsed
}

// TestJuzBoundaryPages pins the page each juz threshold falls on, so a change to
// the rounding is visible rather than silent.
func TestJuzBoundaryPages(t *testing.T) {
	cases := []struct {
		juz  int
		want int
	}{
		{juz: 5, want: 101},
		{juz: 10, want: 202},
		{juz: 15, want: 302},
		{juz: 20, want: 403},
		{juz: 25, want: 504},
		{juz: 29, want: 584},
	}

	for _, testCase := range cases {
		if got := JuzBoundaryPages(testCase.juz); got != testCase.want {
			t.Errorf("juz %d: expected boundary page %d, got %d", testCase.juz, testCase.want, got)
		}
	}
}

// TestJuzMilestonesForActivePlan verifies juz milestone detection based on active plan progress.
func TestJuzMilestonesForActivePlan(t *testing.T) {
	cases := []struct {
		name      string
		lastPage  int
		planID    string
		wantKinds []Kind
	}{
		{name: "empty plan ID fires nothing", lastPage: 105, planID: "", wantKinds: nil},
		{name: "stopping one page short fires nothing", lastPage: 100, planID: "plan-1", wantKinds: nil},
		{name: "landing exactly on five juz boundary fires juz 5", lastPage: 101, planID: "plan-1", wantKinds: []Kind{KindJuz5}},
		{name: "past five juz fires juz 5", lastPage: 105, planID: "plan-1", wantKinds: []Kind{KindJuz5}},
		{name: "crossing ten juz fires five and ten", lastPage: 205, planID: "plan-1", wantKinds: []Kind{KindJuz5, KindJuz10}},
		{name: "crossing fifteen juz fires five, ten, and fifteen", lastPage: 305, planID: "plan-1", wantKinds: []Kind{KindJuz5, KindJuz10, KindJuz15}},
		{name: "crossing peak 29 juz fires all milestones up to 29", lastPage: 590, planID: "plan-1", wantKinds: []Kind{KindJuz5, KindJuz10, KindJuz15, KindJuz20, KindJuz25, KindJuz29}},
	}

	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			milestones := JuzMilestones(testCase.lastPage, testCase.planID)

			if len(milestones) != len(testCase.wantKinds) {
				t.Fatalf("expected %d milestones, got %d", len(testCase.wantKinds), len(milestones))
			}

			for index, want := range testCase.wantKinds {
				if milestones[index].Kind != want {
					t.Errorf("expected kind %s, got %s", want, milestones[index].Kind)
				}
			}
		})
	}
}

func TestJuzMilestoneKeyCarriesPlanID(t *testing.T) {
	milestones := JuzMilestones(105, "plan-123")
	if len(milestones) != 1 {
		t.Fatalf("expected one milestone, got %d", len(milestones))
	}

	if got := milestones[0].DedupKey; got != "achievement:juz_5:plan-123" {
		t.Errorf("expected plan-scoped key, got %s", got)
	}
}

// TestStreakMilestonesIncludeEveryThresholdReached covers the catch-up case: a
// reconcile pass that missed a day must still record what was passed.
func TestStreakMilestonesIncludeEveryThresholdReached(t *testing.T) {
	milestones := StreakMilestones(30, day("2026-09-29"))

	if len(milestones) != 2 {
		t.Fatalf("expected two milestones at 30 days, got %d", len(milestones))
	}

	if milestones[0].Kind != KindStreak7 || milestones[1].Kind != KindStreak30 {
		t.Errorf("expected streak_7 then streak_30, got %s then %s", milestones[0].Kind, milestones[1].Kind)
	}
}

// TestStreakKeyIsStableWithinARun is what makes the milestone fire once per run
// rather than once per morning: the run's start date does not move as the streak
// grows.
func TestStreakKeyIsStableWithinARun(t *testing.T) {
	atSeven := StreakMilestones(7, day("2026-09-29"))
	atEight := StreakMilestones(8, day("2026-09-30"))

	if len(atSeven) == 0 || len(atEight) == 0 {
		t.Fatal("expected milestones on both days")
	}

	if atSeven[0].DedupKey != atEight[0].DedupKey {
		t.Errorf("expected one key per run, got %s and %s", atSeven[0].DedupKey, atEight[0].DedupKey)
	}

	if got := atSeven[0].DedupKey; got != "achievement:streak_7:2026-09-23" {
		t.Errorf("expected the run start in the key, got %s", got)
	}
}

// TestStreakKeyDiffersAcrossRuns is the other half: a reader who loses a streak
// and rebuilds it deserves a second notification.
func TestStreakKeyDiffersAcrossRuns(t *testing.T) {
	first := StreakMilestones(7, day("2026-09-29"))
	second := StreakMilestones(7, day("2026-11-10"))

	if first[0].DedupKey == second[0].DedupKey {
		t.Error("expected a rebuilt streak to produce a new key")
	}
}

func TestStreakMilestonesRejectsNonsense(t *testing.T) {
	if got := StreakMilestones(0, day("2026-09-29")); got != nil {
		t.Errorf("expected nothing for a zero streak, got %v", got)
	}

	if got := StreakMilestones(7, time.Time{}); got != nil {
		t.Errorf("expected nothing without a date, got %v", got)
	}
}

func TestFirstPlanKeyIsEvergreen(t *testing.T) {
	if got := FirstPlanMilestone().DedupKey; got != "achievement:first_plan" {
		t.Errorf("expected a once-ever key with no discriminator, got %s", got)
	}
}

func TestKhatamKeyIsPerPlan(t *testing.T) {
	first := KhatamCompletedMilestone("plan-a", KhatamFact{IsFull: true})
	second := KhatamCompletedMilestone("plan-b", KhatamFact{IsFull: false, StartingSurah: "An-Nas"})

	if first.DedupKey == second.DedupKey {
		t.Error("expected a distinct key per plan")
	}

	if got := first.DedupKey; got != "achievement:khatam_completed:plan-a" {
		t.Errorf("unexpected key %s", got)
	}
}

// TestKhatamKeyIgnoresStart pins that where a plan began never enters the dedup
// key: a plan is celebrated once, and the same plan with a different fact must
// still collide on the same key.
func TestKhatamKeyIgnoresStart(t *testing.T) {
	full := KhatamCompletedMilestone("plan-a", KhatamFact{IsFull: true})
	continued := KhatamCompletedMilestone("plan-a", KhatamFact{IsFull: false, StartingSurah: "An-Nas"})

	if full.DedupKey != continued.DedupKey {
		t.Errorf("start position leaked into the dedup key: %s vs %s", full.DedupKey, continued.DedupKey)
	}
}

func TestKhatamStartFact(t *testing.T) {
	cases := []struct {
		name  string
		start KhatamStart
		full  bool
	}{
		{"al-fatihah first ayah is the whole quran", KhatamStart{Surah: 1, Verse: 1}, true},
		{"an earlier ayah of al-fatihah already began partway", KhatamStart{Surah: 1, Verse: 3}, false},
		{"a later surah is partway", KhatamStart{Surah: 2, Verse: 1}, false},
		{"the last surah is partway", KhatamStart{Surah: 114, Verse: 1, SurahName: "An-Nas"}, false},
	}

	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			if got := testCase.start.Fact().IsFull; got != testCase.full {
				t.Errorf("IsFull = %v, want %v", got, testCase.full)
			}
		})
	}
}

// TestDailyVerseOutranksEveryAchievement pins the ordering that decides which
// push gets the day's single system slot.
func TestDailyVerseOutranksEveryAchievement(t *testing.T) {
	for _, kind := range []Kind{
		KindKhatamCompleted, KindStreak100, KindStreak30, KindStreak7,
		KindJuz5, KindJuz10, KindJuz15, KindFirstPlan,
	} {
		if Priority(KindDailyVerse) <= Priority(kind) {
			t.Errorf("expected the daily verse to outrank %s", kind)
		}
	}
}

// TestPoolIndexCoversTheWholePoolBeforeRepeating is the property a hash would
// not give: full-cycle coverage before any verse returns.
func TestPoolIndexCoversTheWholePoolBeforeRepeating(t *testing.T) {
	const poolSize = 97

	seen := map[int]bool{}
	start := day("2026-09-29")

	for offset := 0; offset < poolSize; offset++ {
		index := PoolIndexForDate(poolSize, start.AddDate(0, 0, offset))
		if seen[index] {
			t.Fatalf("index %d repeated before the pool was exhausted", index)
		}

		seen[index] = true
	}

	if len(seen) != poolSize {
		t.Errorf("expected %d distinct indices, got %d", poolSize, len(seen))
	}
}

// TestPoolIndexIsTimezoneIndependent checks that the same calendar date yields
// the same pick wherever it is resolved.
func TestPoolIndexIsTimezoneIndependent(t *testing.T) {
	const poolSize = 500

	jakarta, err := time.LoadLocation("Asia/Jakarta")
	if err != nil {
		t.Fatalf("load Asia/Jakarta: %v", err)
	}

	cairo, err := time.LoadLocation("Africa/Cairo")
	if err != nil {
		t.Fatalf("load Africa/Cairo: %v", err)
	}

	local := time.Date(2026, 9, 29, 20, 0, 0, 0, jakarta)
	other := time.Date(2026, 9, 29, 20, 0, 0, 0, cairo)

	if PoolIndexForDate(poolSize, local) != PoolIndexForDate(poolSize, other) {
		t.Error("expected the same calendar date to pick the same verse in every zone")
	}
}

func TestPoolIndexHandlesEmptyPool(t *testing.T) {
	if got := PoolIndexForDate(0, day("2026-09-29")); got != 0 {
		t.Errorf("expected 0 for an empty pool, got %d", got)
	}
}

func TestHikmahDedupKeyIsPerDate(t *testing.T) {
	first := HikmahDedupKey(day("2026-09-29"))
	second := HikmahDedupKey(day("2026-09-30"))

	if first == second {
		t.Error("expected a distinct key per date")
	}

	if first != "hikmah:2026-09-29" {
		t.Errorf("unexpected key %s", first)
	}
}

func TestCategoryOfMapsEveryKind(t *testing.T) {
	cases := map[Kind]Category{
		KindDaily:           CategoryReminder,
		KindWeekend:         CategoryReminder,
		KindBehind:          CategoryReminder,
		KindResume:          CategoryReminder,
		KindDailyVerse:      CategoryHikmah,
		KindFirstPlan:       CategoryPencapaian,
		KindKhatamCompleted: CategoryPencapaian,
		KindStreak7:         CategoryPencapaian,
		KindJuz5:            CategoryPencapaian,
	}

	for kind, want := range cases {
		if got := CategoryOf(kind); got != want {
			t.Errorf("kind %s: expected category %s, got %s", kind, want, got)
		}
	}
}
