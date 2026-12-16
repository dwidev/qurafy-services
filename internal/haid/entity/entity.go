package entity

import "time"

// Period is one recorded menstrual cycle. Only the dates and an optional free
// note are stored; nothing else about the reader's health is derived server-side.
// EndedOn nil means the period is still running.
type Period struct {
	ID        string     `json:"id"`
	UserID    string     `json:"-"`
	StartedOn time.Time  `json:"startedOn"`
	EndedOn   *time.Time `json:"endedOn"`
	Note      *string    `json:"note"`
	CreatedAt time.Time  `json:"createdAt"`
	UpdatedAt time.Time  `json:"updatedAt"`
}

// Summary is the prediction block. Cycle-based fields stay null until at least
// two completed cycles exist; dates are shown as a ±2 day range, never a single
// confident day.
type Summary struct {
	CompletedPeriods   int        `json:"completedPeriods"`
	AverageCycleDays   *int       `json:"averageCycleDays"`
	AveragePeriodDays  *int       `json:"averagePeriodDays"`
	PredictedStartFrom *time.Time `json:"predictedStartFrom"`
	PredictedStartTo   *time.Time `json:"predictedStartTo"`
	ActivePeriodID     *string    `json:"activePeriodId"`
}

// ListView is the GET /me/haid/periods payload: the cycles plus the summary so
// the tracker screen loads in one round trip.
type ListView struct {
	Periods []Period `json:"periods"`
	Summary Summary  `json:"summary"`
}
