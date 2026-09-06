package entity

import "time"

type ReadingPosition struct {
	Page      int    `json:"page"`
	Surah     int    `json:"surah"`
	Verse     int    `json:"verse"`
	Juz       int    `json:"juz"`
	SurahName string `json:"surah_name,omitempty"`
}

type PlanStatus string

const (
	PlanStatusActive    PlanStatus = "active"
	PlanStatusCompleted PlanStatus = "completed"
	PlanStatusCancelled PlanStatus = "cancelled"
)

type ScheduleStatus string

const (
	ScheduleStatusCompleted ScheduleStatus = "completed"
	ScheduleStatusMissed    ScheduleStatus = "missed"
)

type StartSource string

const (
	StartSourceManual StartSource = "manual"
	StartSourceScan   StartSource = "scan"
)

type KhatamPlan struct {
	ID            string
	UserID        string
	Name          *string
	StartPosition ReadingPosition
	StartSource   StartSource
	StartDate     time.Time
	TargetDate    time.Time
	Status        PlanStatus
}

type PlanSchedule struct {
	ID            string
	PlanID        string
	DayNumber     int
	ScheduledDate time.Time
	StartPosition ReadingPosition
	EndPosition   ReadingPosition
	Status        *ScheduleStatus
}

type ReadingSession struct {
	ID              string
	ScheduleID      string
	StartPosition   ReadingPosition
	EndPosition     *ReadingPosition
	StartedAt       time.Time
	EndedAt         *time.Time
	DurationSeconds *int
	RequestID       *string
}
