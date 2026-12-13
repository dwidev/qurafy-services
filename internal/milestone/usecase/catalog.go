package usecase

import "qurafy-services/internal/milestone/entity"

type badge struct {
	code   string
	family string
	target int
}

// catalog is the server-side copy of the mobile badge ladder. Only code,
// family, and target matter here; title/tier/shape stay in the app. Codes are
// permanent once released.
var catalog = []badge{
	{code: "juz_1", family: "juz", target: 1},
	{code: "juz_5", family: "juz", target: 5},
	{code: "juz_10", family: "juz", target: 10},
	{code: "juz_15", family: "juz", target: 15},
	{code: "juz_20", family: "juz", target: 20},
	{code: "juz_25", family: "juz", target: 25},
	{code: "juz_30", family: "juz", target: 30},

	{code: "activity_1", family: "activity", target: 1},
	{code: "activity_10", family: "activity", target: 10},
	{code: "activity_25", family: "activity", target: 25},
	{code: "activity_50", family: "activity", target: 50},
	{code: "activity_75", family: "activity", target: 75},
	{code: "activity_100", family: "activity", target: 100},
	{code: "activity_150", family: "activity", target: 150},
	{code: "activity_200", family: "activity", target: 200},
	{code: "activity_250", family: "activity", target: 250},
	{code: "activity_300", family: "activity", target: 300},
	{code: "activity_400", family: "activity", target: 400},
	{code: "activity_500", family: "activity", target: 500},
	{code: "activity_600", family: "activity", target: 600},
	{code: "activity_700", family: "activity", target: 700},
	{code: "activity_800", family: "activity", target: 800},
	{code: "activity_900", family: "activity", target: 900},
	{code: "activity_1000", family: "activity", target: 1000},

	{code: "streak_10", family: "streak", target: 10},
	{code: "streak_20", family: "streak", target: 20},
	{code: "streak_30", family: "streak", target: 30},
	{code: "streak_40", family: "streak", target: 40},
	{code: "streak_50", family: "streak", target: 50},
	{code: "streak_75", family: "streak", target: 75},
	{code: "streak_100", family: "streak", target: 100},

	{code: "khatam_1", family: "khatam", target: 1},
	{code: "khatam_2", family: "khatam", target: 2},
	{code: "khatam_3", family: "khatam", target: 3},
	{code: "khatam_5", family: "khatam", target: 5},
	{code: "khatam_7", family: "khatam", target: 7},
	{code: "khatam_8", family: "khatam", target: 8},
	{code: "khatam_10", family: "khatam", target: 10},

	{code: "pioneer_qurafy", family: "special"},
	{code: "ramadan_khatam_2027", family: "special"},
	{code: "dawn_guard", family: "special"},
	{code: "night_guard", family: "special"},
	{code: "ramadan_presence_2027", family: "special"},
	// Awarded by the subscription domain on the first Dukungan Qurafy purchase,
	// not by a reading event. Listed here so applyTrophies accepts the code.
	{code: "supporter_qurafy", family: "special"},
	// Awarded by the subscription domain after the first paid period, not by a
	// reading event. Listed here so applyTrophies accepts and stores the code.
	{code: "first_pro_member", family: "special"},
}

// unlockedBetween returns the regular badges crossed between two snapshots.
// Iterating the catalog keeps the response order stable and lets the client
// animate badges in the same sequence as the shelf.
func unlockedBetween(old, next entity.Rollup) []string {
	unlocked := make([]string, 0, 4)

	for _, item := range catalog {
		if item.family == "special" {
			continue
		}

		var before, after int

		switch item.family {
		case "juz":
			before, after = len(old.CompletedJuz), len(next.CompletedJuz)
		case "activity":
			before, after = old.SchedulesCompleted, next.SchedulesCompleted
		case "streak":
			before, after = old.LongestStreakDays, next.LongestStreakDays
		case "khatam":
			before, after = old.KhatamCount, next.KhatamCount
		}

		if before < item.target && after >= item.target {
			unlocked = append(unlocked, item.code)
		}
	}

	return unlocked
}
