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

type PlanSummary struct {
	ID         string     `json:"id"`
	Name       *string    `json:"name,omitempty"`
	StartDate  time.Time  `json:"startDate"`
	TargetDate time.Time  `json:"targetDate"`
	Status     PlanStatus `json:"status"`
}

type OverviewProgress struct {
	DayNumber        int `json:"dayNumber"`
	TotalDays        int `json:"totalDays"`
	PercentCompleted int `json:"percentCompleted"`
	DaysRemaining    int `json:"daysRemaining"`
	Streak           int `json:"streak"`
	ExactDaysDone    int `json:"exactDaysDone"`
}

type OverviewScheduleItem struct {
	ID            string          `json:"id"`
	DayNumber     int             `json:"dayNumber"`
	ScheduledDate time.Time       `json:"scheduledDate"`
	StartPosition ReadingPosition `json:"startPosition"`
	EndPosition   ReadingPosition `json:"endPosition"`
	VerseCount    int             `json:"verseCount"`
	Status        string          `json:"status"`
}

type TodayOverview struct {
	ID               string          `json:"id"`
	DayNumber        int             `json:"dayNumber"`
	ScheduledDate    time.Time       `json:"scheduledDate"`
	StartPosition    ReadingPosition `json:"startPosition"`
	EndPosition      ReadingPosition `json:"endPosition"`
	EstimatedMinutes int             `json:"estimatedMinutes"`
	Status           string          `json:"status"`
}

type CurrentScheduleOverview struct {
	ID               string          `json:"id"`
	DayNumber        int             `json:"dayNumber"`
	ScheduledDate    time.Time       `json:"scheduledDate"`
	StartPosition    ReadingPosition `json:"startPosition"`
	EndPosition      ReadingPosition `json:"endPosition"`
	VerseCount       int             `json:"verseCount"`
	EstimatedMinutes int             `json:"estimatedMinutes"`
	IsToday          bool            `json:"isToday"`
	Status           string          `json:"status"`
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

type PlanOverview struct {
	Plan        PlanSummary            `json:"plan"`
	Progress    OverviewProgress       `json:"progress"`
	Today       *TodayOverview         `json:"today"`
	Schedules   []OverviewScheduleItem `json:"schedules"`
	Consistency []ConsistencyEntry     `json:"consistency"`
}
