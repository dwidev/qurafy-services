package usecase

import (
	"sort"
	"time"

	"qurafy-services/internal/milestone/entity"
	quranpkg "qurafy-services/pkg/quran"
)

type verseInterval struct {
	start int
	end   int
}

// completedJuz returns the juz whose entire verse range is covered by at least
// one completed personal schedule. Coverage is merged first, so overlapping
// plans do not double-count and a juz split across two plans still counts.
func completedJuz(ranges []entity.ScheduleRange) []int {
	intervals := make([]verseInterval, 0, len(ranges))

	for _, r := range ranges {
		start, err := quranpkg.GlobalVerseIndex(r.StartSurah, r.StartVerse)
		if err != nil {
			continue
		}

		end, err := quranpkg.GlobalVerseIndex(r.EndSurah, r.EndVerse)
		if err != nil || end < start {
			continue
		}

		intervals = append(intervals, verseInterval{start: start, end: end})
	}

	if len(intervals) == 0 {
		return []int{}
	}

	sort.Slice(intervals, func(i, j int) bool {
		return intervals[i].start < intervals[j].start
	})

	merged := make([]verseInterval, 0, len(intervals))
	for _, current := range intervals {
		if len(merged) == 0 {
			merged = append(merged, current)
			continue
		}

		last := &merged[len(merged)-1]
		if current.start <= last.end+1 {
			if current.end > last.end {
				last.end = current.end
			}
			continue
		}

		merged = append(merged, current)
	}

	completed := make([]int, 0, 30)

	for juz := 1; juz <= 30; juz++ {
		start, ok := juzStartIndex(juz)
		if !ok {
			continue
		}

		end := quranpkg.TotalVerses
		if juz < 30 {
			next, nextOK := juzStartIndex(juz + 1)
			if !nextOK {
				continue
			}
			end = next - 1
		}

		if covered(merged, start, end) {
			completed = append(completed, juz)
		}
	}

	return completed
}

// fullKhatamPlans returns the plans whose own completed schedules cover all
// 30 juz. A plan that only reads Juz 20–An-Nas is not a full khatam, even
// though its juz still count toward the lifetime shelf.
func fullKhatamPlans(ranges []entity.ScheduleRange) map[string]bool {
	byPlan := make(map[string][]entity.ScheduleRange)

	for _, r := range ranges {
		byPlan[r.PlanID] = append(byPlan[r.PlanID], r)
	}

	full := make(map[string]bool, len(byPlan))

	for planID, planRanges := range byPlan {
		// A cancelled plan can keep fully-read schedules; it must still not
		// count as a khatam.
		if planRanges[0].PlanStatus != "completed" {
			continue
		}

		if len(completedJuz(planRanges)) == 30 {
			full[planID] = true
		}
	}

	return full
}

func fullKhatamCount(ranges []entity.ScheduleRange) int {
	return len(fullKhatamPlans(ranges))
}

func juzStartIndex(juz int) (int, bool) {
	surah, verse, err := quranpkg.JuzStart(juz)
	if err != nil {
		return 0, false
	}

	index, err := quranpkg.GlobalVerseIndex(surah, verse)
	if err != nil {
		return 0, false
	}

	return index, true
}

func covered(intervals []verseInterval, start, end int) bool {
	cursor := start

	for _, item := range intervals {
		if item.end < cursor {
			continue
		}

		if item.start > cursor {
			return false
		}

		if item.end >= end {
			return true
		}

		cursor = item.end + 1
	}

	return false
}

// timeBadges returns the time-window collection badges opened by a session.
func timeBadges(startedAt time.Time, loc *time.Location) []string {
	if startedAt.IsZero() {
		return nil
	}

	minutes := minutesOfDay(startedAt, loc)
	codes := make([]string, 0, 2)

	if minutes >= 270 && minutes < 390 { // 04:30–06:30
		codes = append(codes, "dawn_guard")
	}

	if minutes >= 90 && minutes < 270 { // 01:30–04:30, sepertiga malam terakhir
		codes = append(codes, "night_guard")
	}

	if inRamadan(startedAt, loc) {
		codes = append(codes, "ramadan_presence_2027")
	}

	return codes
}

func minutesOfDay(t time.Time, loc *time.Location) int {
	if loc != nil {
		t = t.In(loc)
	}

	return t.Hour()*60 + t.Minute()
}

const (
	ramadanStartYear = 2027
	ramadanStartDay  = 8
	ramadanEndDay    = 9
)

// inRamadan uses the agreed 1448 H window: 8 Feb 2027 00:00 through
// 9 Mar 2027 23:59:59 in the reader's local zone.
func inRamadan(t time.Time, loc *time.Location) bool {
	if t.IsZero() {
		return false
	}

	if loc != nil {
		t = t.In(loc)
	}

	start := time.Date(ramadanStartYear, time.February, ramadanStartDay, 0, 0, 0, 0, t.Location())
	end := time.Date(ramadanStartYear, time.March, ramadanEndDay+1, 0, 0, 0, 0, t.Location())

	return !t.Before(start) && t.Before(end)
}

// pioneerReleaseYear is Qurafy's release year, the only eligibility gate for
// Perintis Qurafy. Move it here if the release date changes.
const pioneerReleaseYear = 2026

func pioneerCode(createdAt time.Time) string {
	if createdAt.UTC().Year() == pioneerReleaseYear {
		return "pioneer_qurafy"
	}

	return ""
}
