package entity

import "time"

// Progress is the lifetime milestone snapshot returned by GET /milestones.
type Progress struct {
	JuzCompleted       int             `json:"juzCompleted"`
	CompletedJuz       []int           `json:"completedJuz"`
	SchedulesCompleted int             `json:"schedulesCompleted"`
	KhatamCount        int             `json:"khatamCount"`
	LongestStreakDays  int             `json:"longestStreakDays"`
	SpecialUnlocked    []SpecialTrophy `json:"specialUnlocked"`
}

// SpecialTrophy is one permanently unlocked collection badge.
type SpecialTrophy struct {
	Code       string     `json:"code"`
	UnlockedAt *time.Time `json:"unlockedAt,omitempty"`
}

// Overlay is the delta attached to a reading-session response. It only carries
// badges that opened because of that action, plus the current ladder values.
type Overlay struct {
	NewlyUnlocked      []string `json:"newlyUnlocked"`
	JuzCompleted       int      `json:"juzCompleted"`
	SchedulesCompleted int      `json:"schedulesCompleted"`
	KhatamCount        int      `json:"khatamCount"`
	LongestStreakDays  int      `json:"longestStreakDays"`
}

// Rollup is the persisted cache of lifetime personal milestones.
type Rollup struct {
	UserID             string
	CompletedJuz       []int
	SchedulesCompleted int
	KhatamCount        int
	LongestStreakDays  int
	BackfilledAt       *time.Time
}

// ScheduleRange is one completed personal schedule's verse interval.
type ScheduleRange struct {
	PlanID     string
	PlanStatus string
	StartSurah int
	StartVerse int
	EndSurah   int
	EndVerse   int
}

// CompletedPlan is a finished plan and when it was completed. Milestone uses
// it only for the Ramadan khatam window.
type CompletedPlan struct {
	PlanID      string
	CompletedAt time.Time
}

// SessionEvent is emitted after a personal reading session is written.
type SessionEvent struct {
	UserID    string
	StartedAt time.Time
}

// CompletionEvent is emitted after a personal schedule is marked completed.
type CompletionEvent struct {
	UserID          string
	StartedAt       time.Time
	CompletedAt     time.Time
	IsPlanCompleted bool
}
