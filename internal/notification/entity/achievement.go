package entity

import "time"

// The thresholds are deliberately rare. An achievement that arrives often stops
// meaning anything, which is the second risk recorded for this feature.
var (
	// StreakThresholds are consecutive-day counts worth celebrating.
	StreakThresholds = []int{7, 30, 100}
	// JuzThresholds are whole-juz counts worth celebrating.
	JuzThresholds = []int{5, 10, 15}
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
	// count. It is the only fact the copy may use.
	Value int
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

// JuzMilestones returns every juz threshold crossed by the pages read today.
//
// It fires only on the day the boundary is crossed, not every day afterwards,
// by checking the boundary against the interval the day's reading moved the
// total through. The key carries no date because the page total only ever
// grows: crossing five juz happens once and never un-happens.
func JuzMilestones(pagesBefore, pagesAfter int) []Milestone {
	if pagesAfter <= pagesBefore {
		return nil
	}

	milestones := make([]Milestone, 0, len(JuzThresholds))

	for _, juz := range JuzThresholds {
		boundary := JuzBoundaryPages(juz)
		if pagesBefore < boundary && boundary <= pagesAfter {
			milestones = append(milestones, Milestone{
				Kind:     juzKind(juz),
				DedupKey: "achievement:juz_" + itoa(juz),
				Value:    juz,
			})
		}
	}

	return milestones
}

// KhatamCompletedMilestone is emitted once per finished plan.
func KhatamCompletedMilestone(planID string) Milestone {
	return Milestone{
		Kind:     KindKhatamCompleted,
		DedupKey: "achievement:khatam_completed:" + planID,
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
	case KindKhatamCompleted:
		return 4
	case KindStreak100, KindStreak30:
		return 3
	case KindStreak7, KindJuz5, KindJuz10, KindJuz15:
		return 2
	case KindFirstPlan:
		return 1
	default:
		return 0
	}
}

// MaxSystemPushesPerDay is the ceiling on pushes outside the reminder class, on
// one local day (BR-NOTIF-8). It exists because exempting system notifications
// from the reminder quota without a ceiling of their own would let a day hold
// three reminders plus a verse plus an achievement burst — exactly the
// over-notification problem the reminder quota was built to prevent.
const MaxSystemPushesPerDay = 1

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
