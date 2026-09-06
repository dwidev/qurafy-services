package entity

import "time"

type ReadingPosition struct {
	Page      int    `json:"page"`
	Surah     int    `json:"surah"`
	Verse     int    `json:"verse"`
	Juz       int    `json:"juz"`
	SurahName string `json:"surahName,omitempty"`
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
	ID            string          `json:"id"`
	UserID        string          `json:"userId"`
	Name          *string         `json:"name,omitempty"`
	StartPosition ReadingPosition `json:"startPosition"`
	StartSource   StartSource     `json:"startSource"`
	StartDate     time.Time       `json:"startDate"`
	TargetDate    time.Time       `json:"targetDate"`
	Status        PlanStatus      `json:"status"`
}

type PlanSchedule struct {
	ID            string          `json:"id"`
	PlanID        string          `json:"planId"`
	DayNumber     int             `json:"dayNumber"`
	ScheduledDate time.Time       `json:"scheduledDate"`
	StartPosition ReadingPosition `json:"startPosition"`
	EndPosition   ReadingPosition `json:"endPosition"`
	Status        *ScheduleStatus `json:"status"`
}

type ReadingSession struct {
	ID              string           `json:"id"`
	ScheduleID      string           `json:"scheduleId"`
	StartPosition   ReadingPosition  `json:"startPosition"`
	EndPosition     *ReadingPosition `json:"endPosition,omitempty"`
	StartedAt       time.Time        `json:"startedAt"`
	EndedAt         *time.Time       `json:"endedAt,omitempty"`
	DurationSeconds *int             `json:"durationSeconds,omitempty"`
	RequestID       *string          `json:"requestId,omitempty"`
}
