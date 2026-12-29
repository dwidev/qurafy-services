package entity

import "time"

// PlanChoice is the reader's answer when finishing a haid period: keep the
// original target date or shift it by the actual period length.
type PlanChoice string

const (
	PlanChoiceKeep  PlanChoice = "keep"
	PlanChoiceShift PlanChoice = "shift"
)

// ResumeOn is when the reader wants the rebuilt khatam schedule to resume after
// finishing haid: on the ended date itself or the following day.
type ResumeOn string

const (
	ResumeOnToday    ResumeOn = "today"
	ResumeOnTomorrow ResumeOn = "tomorrow"
)

// Period is one recorded menstrual cycle. Only the dates and an optional free
// note are stored; nothing else about the reader's health is derived server-side.
// EndedOn nil means the period is still running. ExpectedEndOn is H, computed
// from the reader's stored period length.
type Period struct {
	ID                string     `json:"id"`
	UserID            string     `json:"-"`
	StartedOn         time.Time  `json:"startedOn"`
	EndedOn           *time.Time `json:"endedOn"`
	Note              *string    `json:"note"`
	ExpectedEndOn     time.Time  `json:"expectedEndOn"`
	PlanChoiceApplied *string    `json:"-"`
	CreatedAt         time.Time  `json:"createdAt"`
	UpdatedAt         time.Time  `json:"updatedAt"`
}

// Summary is the prediction block. Cycle-based fields stay null until at least
// two completed cycles exist; dates are shown as a ±2 day range, never a single
// confident day.
type Summary struct {
	CompletedPeriods    int        `json:"completedPeriods"`
	AverageCycleDays    *int       `json:"averageCycleDays"`
	AveragePeriodDays   *int       `json:"averagePeriodDays"`
	PredictedStartFrom  *time.Time `json:"predictedStartFrom"`
	PredictedStartTo    *time.Time `json:"predictedStartTo"`
	ActivePeriodID      *string    `json:"activePeriodId"`
	PeriodLengthDays    int        `json:"periodLengthDays"`
	ActiveExpectedEndOn *time.Time `json:"activeExpectedEndOn"`
}

// ListView is the GET /me/haid/periods payload: the cycles plus the summary so
// the tracker screen loads in one round trip.
type ListView struct {
	Periods []Period `json:"periods"`
	Summary Summary  `json:"summary"`
}

// ActivePause is the derived khatam haid-pause state while a period is open.
type ActivePause struct {
	PeriodID         string
	StartedOn        time.Time
	ExpectedEndOn    time.Time
	PeriodLengthDays int
}

// ReminderCandidate is one open period joined with the reader's timezone and
// stored haid length, read by the H-day reminder job.
type ReminderCandidate struct {
	PeriodID         string
	UserID           string
	StartedOn        time.Time
	Timezone         string
	PeriodLengthDays int
}

// ReminderSummary reports one reminder pass for logs and tests.
type ReminderSummary struct {
	Due    int
	Sent   int
	Failed int
}
