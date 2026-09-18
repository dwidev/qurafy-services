package entity

import "time"

type ReadingPosition struct {
	Page      int    `json:"page"`
	Surah     int    `json:"surah"`
	Verse     int    `json:"verse"`
	Juz       int    `json:"juz"`
	SurahName string `json:"surahName"`
}

type Summary struct {
	TotalReadingSeconds  int     `json:"totalReadingSeconds"`
	TotalPagesRead       int     `json:"totalPagesRead"`
	TotalVersesRead      int     `json:"totalVersesRead"`
	TotalSessionsCount   int     `json:"totalSessionsCount"`
	TotalKhatamCompleted int     `json:"totalKhatamCompleted"`
	TotalActiveDays      int     `json:"totalActiveDays"`
	CurrentStreak        int     `json:"currentStreak"`
	LongestStreak        int     `json:"longestStreak"`
	LastActiveDate       *string `json:"lastActiveDate"`
}

type TimeDistribution struct {
	Subuh   int `json:"subuh"`
	Dhuha   int `json:"dhuha"`
	Dzuhur  int `json:"dzuhur"`
	Ashar   int `json:"ashar"`
	Maghrib int `json:"maghrib"`
	Isya    int `json:"isya"`
	Night   int `json:"night"`
}

type SpeedInsight struct {
	AverageMinutesPerPage float64          `json:"averageMinutesPerPage"`
	PrimeTimeWindow       string           `json:"primeTimeWindow"`
	TimeDistribution      TimeDistribution `json:"timeDistribution"`
}

type PeriodStats struct {
	DurationSeconds int64 `json:"durationSeconds"`
	PagesRead       int64 `json:"pagesRead"`
	SessionCount    int64 `json:"sessionCount"`
}

type Comparison struct {
	ThisWeek  PeriodStats `json:"thisWeek"`
	LastWeek  PeriodStats `json:"lastWeek"`
	ThisMonth PeriodStats `json:"thisMonth"`
	LastMonth PeriodStats `json:"lastMonth"`
}

type DailyStat struct {
	Date            string `json:"date"`
	DurationSeconds int    `json:"durationSeconds"`
	PagesRead       int    `json:"pagesRead"`
	VersesRead      int    `json:"versesRead"`
	SessionCount    int    `json:"sessionCount"`
	IsTargetMet     bool   `json:"isTargetMet"`
}

type RecentSession struct {
	ID              string           `json:"id"`
	PlanID          string           `json:"planId"`
	ScheduleID      string           `json:"scheduleId"`
	Title           string           `json:"title"`
	DayNumber       int              `json:"dayNumber"`
	StartedAt       time.Time        `json:"startedAt"`
	EndedAt         *time.Time       `json:"endedAt"`
	DurationSeconds int              `json:"durationSeconds"`
	StartPosition   ReadingPosition  `json:"startPosition"`
	EndPosition     *ReadingPosition `json:"endPosition"`
	PagesRead       int              `json:"pagesRead"`
	VersesRead      int              `json:"versesRead"`
	IsCompleted     bool             `json:"isCompleted"`
}

type CompletedPlan struct {
	ID                  string    `json:"id"`
	Title               string    `json:"title"`
	TotalDays           int       `json:"totalDays"`
	TotalReadingMinutes int       `json:"totalReadingMinutes"`
	CompletedAt         time.Time `json:"completedAt"`
}

type AnalyticsData struct {
	Summary        Summary         `json:"summary"`
	SpeedInsight   SpeedInsight    `json:"speedInsight"`
	Comparison     Comparison      `json:"comparison"`
	DailyStats     []DailyStat     `json:"dailyStats"`
	RecentSessions []RecentSession `json:"recentSessions"`
	CompletedPlans []CompletedPlan `json:"completedPlans"`
}
