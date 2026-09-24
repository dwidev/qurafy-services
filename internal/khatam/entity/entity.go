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
	ScheduleStatusMissed    ScheduleStatus = "missed"
	ScheduleStatusToday     ScheduleStatus = "today"
	ScheduleStatusUpComing  ScheduleStatus = "upcoming"
	ScheduleStatusCompleted ScheduleStatus = "completed"
)

type StartSource string

const (
	StartSourceManual StartSource = "manual"
	StartSourceScan   StartSource = "scan"
)

type KhatamPlan struct {
	ID                string          `json:"id"`
	UserID            string          `json:"userId"`
	Name              *string         `json:"name,omitempty"`
	StartPosition     ReadingPosition `json:"startPosition"`
	StartSource       StartSource     `json:"startSource"`
	StartDate         time.Time       `json:"startDate"`
	TargetDate        time.Time       `json:"targetDate"`
	Status            PlanStatus      `json:"status"`
	LastRegeneratedAt *time.Time      `json:"lastRegeneratedAt,omitempty"`
}

type SessionSummary struct {
	SessionCount         int              `json:"sessionCount"`
	TotalDurationSeconds int              `json:"totalDurationSeconds"`
	LastReadPosition     *ReadingPosition `json:"lastReadPosition"`
}

type PlanSchedule struct {
	ID               string              `json:"id"`
	PlanID           string              `json:"planId"`
	DayNumber        int                 `json:"dayNumber"`
	ScheduledDate    time.Time           `json:"scheduledDate"`
	StartPosition    ReadingPosition     `json:"startPosition"`
	EndPosition      ReadingPosition     `json:"endPosition"`
	VerseCount       int                 `json:"verseCount"`
	EstimatedReading string              `json:"estimatedReading"`
	Status           *ScheduleStatus     `json:"status"`
	Reflection       *ScheduleReflection `json:"reflection,omitempty"`
	SessionSummary   *SessionSummary     `json:"sessionSummary,omitempty"`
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
	CreatedAt       time.Time        `json:"createdAt"`
}

type CreateSessionResult struct {
	SessionID       string           `json:"sessionId"`
	ScheduleID      string           `json:"scheduleId"`
	SessionNumber   int              `json:"sessionNumber"`
	StartPosition   ReadingPosition  `json:"startPosition"`
	EndPosition     *ReadingPosition `json:"endPosition,omitempty"`
	DurationSeconds int              `json:"durationSeconds"`
	CreatedAt       time.Time        `json:"createdAt"`
}

type SessionHistoryItem struct {
	ID              string           `json:"id"`
	SessionNumber   int              `json:"sessionNumber"`
	StartPosition   ReadingPosition  `json:"startPosition"`
	EndPosition     *ReadingPosition `json:"endPosition,omitempty"`
	StartedAt       time.Time        `json:"startedAt"`
	EndedAt         *time.Time       `json:"endedAt,omitempty"`
	DurationSeconds int              `json:"durationSeconds"`
}

type ScheduleSessionHistory struct {
	ScheduleID           string               `json:"scheduleId"`
	TotalSessions        int                  `json:"totalSessions"`
	TotalDurationSeconds int                  `json:"totalDurationSeconds"`
	Sessions             []SessionHistoryItem `json:"sessions"`
}

type PlanSummary struct {
	ID         string     `json:"id"`
	Name       *string    `json:"name,omitempty"`
	StartDate  time.Time  `json:"startDate"`
	TargetDate time.Time  `json:"targetDate"`
	Status     PlanStatus `json:"status"`
}

type CompleteScheduleResult struct {
	ScheduleID      string              `json:"scheduleId"`
	Status          string              `json:"status"`
	IsPlanCompleted bool                `json:"isPlanCompleted"`
	Progress        OverviewProgress    `json:"progress"`
	Reflection      *ScheduleReflection `json:"reflection,omitempty"`
}

type OverviewProgress struct {
	DayNumber         int  `json:"dayNumber"`
	TotalDays         int  `json:"totalDays"`
	PercentCompleted  int  `json:"percentCompleted"`
	DaysRemaining     int  `json:"daysRemaining"`
	Streak            int  `json:"streak"`
	ExactDaysDone     int  `json:"exactDaysDone"`
	HasMissedSchedule bool `json:"hasMissedSchedule"`
	MissedDaysCount   int  `json:"missedDaysCount"`
}

type OverviewScheduleItem struct {
	ID               string              `json:"id"`
	DayNumber        int                 `json:"dayNumber"`
	ScheduledDate    time.Time           `json:"scheduledDate"`
	StartPosition    ReadingPosition     `json:"startPosition"`
	EndPosition      ReadingPosition     `json:"endPosition"`
	VerseCount       int                 `json:"verseCount"`
	EstimatedReading string              `json:"estimatedReading"`
	Status           string              `json:"status"`
	IsLocked         bool                `json:"isLocked"`
	LockReason       *string             `json:"lockReason,omitempty"`
	Reflection       *ScheduleReflection `json:"reflection,omitempty"`
	SessionSummary   *SessionSummary     `json:"sessionSummary"`
}

type CurrentScheduleOverview struct {
	ID               string              `json:"id"`
	DayNumber        int                 `json:"dayNumber"`
	ScheduledDate    time.Time           `json:"scheduledDate"`
	StartPosition    ReadingPosition     `json:"startPosition"`
	EndPosition      ReadingPosition     `json:"endPosition"`
	VerseCount       int                 `json:"verseCount"`
	EstimatedReading string              `json:"estimatedReading"`
	IsToday          bool                `json:"isToday"`
	Status           string              `json:"status"`
	IsLocked         bool                `json:"isLocked"`
	LockReason       *string             `json:"lockReason,omitempty"`
	Reflection       *ScheduleReflection `json:"reflection,omitempty"`
	SessionSummary   *SessionSummary     `json:"sessionSummary"`
}

type ActivePlanDashboard struct {
	Plan            KhatamPlan               `json:"plan"`
	CurrentSchedule *CurrentScheduleOverview `json:"currentSchedule"`
	Progress        OverviewProgress         `json:"progress"`
}

type ConsistencyEntry struct {
	Date   string `json:"date"`
	Status string `json:"status"`
}

type ScheduleConsistency struct {
	DayNumber     int             `json:"dayNumber"`
	ScheduledDate time.Time       `json:"scheduledDate"`
	Status        *ScheduleStatus `json:"status"`
}

type PlanSchedulesSummary struct {
	Total     int `json:"total"`
	Upcoming  int `json:"upcoming"`
	Completed int `json:"completed"`
}

type PlanOverview struct {
	Plan             PlanSummary            `json:"plan"`
	Progress         OverviewProgress       `json:"progress"`
	SchedulesSummary PlanSchedulesSummary   `json:"schedulesSummary"`
	Today            *OverviewScheduleItem  `json:"today"`
	Schedules        []OverviewScheduleItem `json:"schedules"`
	Consistency      []ConsistencyEntry     `json:"consistency"`
}
