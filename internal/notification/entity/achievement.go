package entity

import "time"

// The thresholds are deliberately rare. An achievement that arrives often stops
// meaning anything, which is the second risk recorded for this feature.
var (
	// StreakThresholds are consecutive-day counts worth celebrating.
	StreakThresholds = []int{7, 30, 100}
	// JuzThresholds are whole-juz counts worth celebrating. 29 is the peak milestone.
	JuzThresholds = []int{5, 10, 15, 20, 25, 29}
)

// PagesInKhatam is the length of one full reading, used to convert a page count
// into a juz estimate.
const PagesInKhatam = 604

// JuzBoundaryPages returns the page count at which N juz are complete, rounded
// up so the boundary falls on the first page that crosses it.
func JuzBoundaryPages(juz int) int {
	return (juz*PagesInKhatam + 29) / 30
}

// Milestone is one achievement that has been reached and should be recorded.
type Milestone struct {
	Kind     Kind
	DedupKey string
	// Value is the number the message states: the streak length or the juz
	// count. It is the only numeric fact the copy may use.
	Value int
	// Khatam carries the starting point of a finished plan, so the wording can
	// tell a whole-Quran khatam apart from one that began mid-Quran. It is set
	// only for KindKhatamCompleted; every other kind leaves it nil.
	Khatam *KhatamFact
}

// KhatamFact is what the khatam wording needs to know about where a plan began.
// It is derived from the plan's stored start position rather than stored again:
// a boolean column copied from start_position is a fact guaranteed to drift.
type KhatamFact struct {
	// IsFull is true when the plan began at Al-Fatihah 1:1, which is the only
	// start that means the reader covered the whole Quran.
	IsFull bool
	// StartingSurah is the Indonesian name of the surah the plan began at. It may
	// be empty on rows written before the name was enriched; the wording falls
	// back to a general sentence in that case.
	StartingSurah string
}

// KhatamStart is the notification domain's own view of a plan's starting point,
// expressed in the coordinates it needs rather than in the khatam domain's full
// ReadingPosition. The adapter maps between them, so neither domain has to know
// the other's type.
type KhatamStart struct {
	Surah     int
	Verse     int
	SurahName string
}

// Fact reduces a start position to the wording's fact. A whole-Quran khatam is
// the single point Al-Fatihah 1:1; every other start, including a later ayah of
// Al-Fatihah, is a plan the reader began partway through.
func (s KhatamStart) Fact() KhatamFact {
	return KhatamFact{
		IsFull:        s.Surah == 1 && s.Verse == 1,
		StartingSurah: s.SurahName,
	}
}

// StreakMilestones returns every streak threshold the current run has reached.
//
// A threshold is included when the streak is at or past it, not only when it is
// exactly equal, so a reconcile pass that missed a day still catches up. Repeat
// emissions are absorbed by the dedup key rather than by the condition.
//
// The key carries the run's start date, which is what makes the milestone fire
// once per run rather than once per day: start = lastActive - (streak - 1). A
// reader who loses a streak and rebuilds it to seven gets a second, deserved
// notification, while a reader who simply holds a streak does not get one every
// morning.
func StreakMilestones(streak int, lastActiveDate time.Time) []Milestone {
	if streak <= 0 || lastActiveDate.IsZero() {
		return nil
	}

	runStart := lastActiveDate.AddDate(0, 0, -(streak - 1))
	key := runStart.Format("2006-01-02")

	milestones := make([]Milestone, 0, len(StreakThresholds))

	for _, threshold := range StreakThresholds {
		if streak < threshold {
			continue
		}

		milestones = append(milestones, Milestone{
			Kind:     streakKind(threshold),
			DedupKey: "achievement:streak_" + itoa(threshold) + ":" + key,
			Value:    threshold,
		})
	}

	return milestones
}

// ActivePlanProgress represents the active plan's ID and highest page read.
type ActivePlanProgress struct {
	PlanID   string
	LastPage int
}

// JuzMilestones returns every juz threshold reached by the active plan's last page.
//
// A threshold is included when lastPage is at or past it. Repeat emissions
// are absorbed by the dedup key ("achievement:juz_N:<planID>"), which ensures
// each milestone is celebrated once per plan.
func JuzMilestones(lastPage int, planID string) []Milestone {
	if lastPage <= 0 || planID == "" {
		return nil
	}

	milestones := make([]Milestone, 0, len(JuzThresholds))

	for _, juz := range JuzThresholds {
		boundary := JuzBoundaryPages(juz)
		if lastPage < boundary {
			continue
		}

		milestones = append(milestones, Milestone{
			Kind:     juzKind(juz),
			DedupKey: "achievement:juz_" + itoa(juz) + ":" + planID,
			Value:    juz,
		})
	}

	return milestones
}

// KhatamCompletedMilestone is emitted once per finished plan. The fact carries
// where the plan began, so the wording can differ, but it never enters the dedup
// key: a plan is celebrated once regardless of where it started.
func KhatamCompletedMilestone(planID string, fact KhatamFact) Milestone {
	return Milestone{
		Kind:     KindKhatamCompleted,
		DedupKey: "achievement:khatam_completed:" + planID,
		Khatam:   &fact,
	}
}

// FirstPlanMilestone is emitted once per reader, ever. It carries no
// discriminator at all, so the unique index expresses "once" as a database
// constraint rather than as a count query.
func FirstPlanMilestone() Milestone {
	return Milestone{
		Kind:     KindFirstPlan,
		DedupKey: "achievement:first_plan",
	}
}

// Priority orders the system kinds when several land on the same day and only
// one push fits inside the daily ceiling.
//
// The daily verse outranks every achievement, which is the opposite of what
// urgency alone would suggest. The reason is time: a verse has a "today"
// identity, so a push deferred to tomorrow would show yesterday's verse as
// today's, while an achievement is equally true tomorrow and still reaches the
// reader through the list in the meantime. Giving the slot to the achievement
// would lose the verse and gain nothing.
func Priority(kind Kind) int {
	switch kind {
	case KindDailyVerse:
		return 5
	case KindKhatamCompleted, KindJuz29:
		return 4
	case KindStreak100, KindStreak30:
		return 3
	case KindStreak7, KindJuz5, KindJuz10, KindJuz15, KindJuz20, KindJuz25:
		return 2
	case KindFirstPlan:
		return 1
	default:
		return 0
	}
}

func streakKind(threshold int) Kind {
	switch threshold {
	case 7:
		return KindStreak7
	case 30:
		return KindStreak30
	case 100:
		return KindStreak100
	default:
		return KindStreak7
	}
}

func juzKind(juz int) Kind {
	switch juz {
	case 5:
		return KindJuz5
	case 10:
		return KindJuz10
	case 15:
		return KindJuz15
	case 20:
		return KindJuz20
	case 25:
		return KindJuz25
	case 29:
		return KindJuz29
	default:
		return KindJuz5
	}
}

// itoa avoids pulling strconv in for three call sites.
func itoa(value int) string {
	if value == 0 {
		return "0"
	}

	digits := make([]byte, 0, 4)

	for value > 0 {
		digits = append([]byte{byte('0' + value%10)}, digits...)
		value /= 10
	}

	return string(digits)
}

// AchievementKinds is every kind the catalogue can render, for the wording lint.
func AchievementKinds() []Kind {
	return []Kind{
		KindFirstPlan,
		KindKhatamCompleted,
		KindStreak7,
		KindStreak30,
		KindStreak100,
		KindJuz5,
		KindJuz10,
		KindJuz15,
		KindJuz20,
		KindJuz25,
		KindJuz29,
	}
}
