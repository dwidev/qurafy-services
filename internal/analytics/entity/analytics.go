package entity

import (
	"math"
	"time"

	quranpkg "qurafy-services/pkg/quran"
	"qurafy-services/pkg/timeutil"
)

// ReadingPosition adalah alias dari tipe posisi bersama (quran.Position).
// Dipertahankan sebagai nama domain; wire shape-nya kini seragam dengan
// khatam personal, grup, dan recap.
//
// BREAKING (belum rilis): `surahName` → `surahNameId` + `surahNameArabic`.
type ReadingPosition = quranpkg.Position

// Duration membawa satu durasi dalam tiga satuan sekaligus: detik (sumber
// kebenaran), menit (round ke menit terdekat, minimal 1 — sama dengan
// timeutil.SecondsToMinutes), dan jam (float 1 desimal). Klien menampilkan
// apa pun satuan yang dibutuhkan tanpa kalkulasi ulang.
type Duration struct {
	Seconds int     `json:"seconds"`
	Minutes int     `json:"minutes"`
	Hours   float64 `json:"hours"`
}

// NewDuration membangun Duration dari total detik: minutes = round + minimal 1
// (timeutil.SecondsToMinutes), hours = float 1 desimal. Detik negatif/0 → semua 0.
func NewDuration(seconds int) Duration {
	if seconds <= 0 {
		return Duration{}
	}
	minutes := timeutil.SecondsToMinutes(seconds)
	hours := math.Round(float64(seconds)/3600.0*10) / 10
	return Duration{Seconds: seconds, Minutes: minutes, Hours: hours}
}

type Summary struct {
	TotalReading       Duration `json:"totalReading"`
	TotalPagesRead     int      `json:"totalPagesRead"`
	TotalVersesRead    int      `json:"totalVersesRead"`
	TotalSessionsCount int      `json:"totalSessionsCount"`
	TotalKhatamCompleted int    `json:"totalKhatamCompleted"`
	TotalActiveDays    int      `json:"totalActiveDays"`
	CurrentStreak      int      `json:"currentStreak"`
	LongestStreak      int      `json:"longestStreak"`
	LastActiveDate     *string  `json:"lastActiveDate"`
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
	Duration     Duration `json:"duration"`
	PagesRead    int64    `json:"pagesRead"`
	SessionCount int64    `json:"sessionCount"`
}

type Comparison struct {
	ThisWeek  PeriodStats `json:"thisWeek"`
	LastWeek  PeriodStats `json:"lastWeek"`
	ThisMonth PeriodStats `json:"thisMonth"`
	LastMonth PeriodStats `json:"lastMonth"`
}

type DailyStat struct {
	Date         string   `json:"date"`
	Scope        string   `json:"scope"`
	Duration     Duration `json:"duration"`
	PagesRead    int      `json:"pagesRead"`
	VersesRead   int      `json:"versesRead"`
	SessionCount int      `json:"sessionCount"`
	IsTargetMet  bool     `json:"isTargetMet"`
}

type RecentSession struct {
	ID              string           `json:"id"`
	Scope           string           `json:"scope"`
	PlanID          string           `json:"planId"`
	ScheduleID      string           `json:"scheduleId"`
	Title           string           `json:"title"`
	DayNumber       int              `json:"dayNumber"`
	StartedAt       time.Time        `json:"startedAt"`
	EndedAt         *time.Time       `json:"endedAt"`
	Duration        Duration         `json:"duration"`
	StartPosition   ReadingPosition  `json:"startPosition"`
	EndPosition     *ReadingPosition `json:"endPosition"`
	PagesRead       int              `json:"pagesRead"`
	VersesRead      int              `json:"versesRead"`
	IsCompleted     bool             `json:"isCompleted"`
}

type CompletedPlan struct {
	ID           string    `json:"id"`
	Title        string    `json:"title"`
	TotalDays    int       `json:"totalDays"`
	TotalReading Duration  `json:"totalReading"`
	CompletedAt  time.Time `json:"completedAt"`
}

// WeeklyBar adalah satu kolom hari pada grafik mingguan. DurationMinutes &
// PagesRead adalah segmen PERSONAL; GroupDurationMinutes & GroupPagesRead
// adalah segmen KHATAM BARENG. Klien menumpuk (stack) kedua segmen agar
// bacaan pribadi dan bacaan kelompok terlihat terpisah pada hari yang sama.
type WeeklyBar struct {
	Day            string   `json:"day"`
	Date           string   `json:"date"`
	Duration       Duration `json:"duration"`
	GroupDuration  Duration `json:"groupDuration"`
	PagesRead      int      `json:"pagesRead"`
	GroupPagesRead int      `json:"groupPagesRead"`
	IsTargetMet    bool     `json:"isTargetMet"`
	IsToday        bool     `json:"isToday"`
}

type WeeklyOverview struct {
	WeekRange          string      `json:"weekRange"`
	TotalDuration      Duration    `json:"totalDuration"`
	TotalGroupDuration Duration    `json:"totalGroupDuration"`
	TotalPagesRead     int         `json:"totalPagesRead"`
	TotalGroupPagesRead int        `json:"totalGroupPagesRead"`
	DailyTargetMinutes int         `json:"dailyTargetMinutes"`
	Bars               []WeeklyBar `json:"bars"`
}

type MonthlyWeekBreakdown struct {
	WeekNumber     int      `json:"weekNumber"`
	Label          string   `json:"label"`
	PagesRead      int      `json:"pagesRead"`
	GroupPagesRead int      `json:"groupPagesRead"`
	Duration       Duration `json:"duration"`
	GroupDuration  Duration `json:"groupDuration"`
	ActiveDays     int      `json:"activeDays"`
}

type MonthlyCalendarDay struct {
	Date           string   `json:"date"`
	DayNumber      int      `json:"dayNumber"`
	Status         string   `json:"status"`
	Duration       Duration `json:"duration"`
	GroupDuration  Duration `json:"groupDuration"`
	PagesRead      int      `json:"pagesRead"`
	GroupPagesRead int      `json:"groupPagesRead"`
}

type MonthlyOverview struct {
	Month                string                 `json:"month"`
	Year                 int                    `json:"year"`
	MonthLabel           string                 `json:"monthLabel"`
	TotalDuration        Duration               `json:"totalDuration"`
	TotalPagesRead       int                    `json:"totalPagesRead"`
	TotalVersesRead      int                    `json:"totalVersesRead"`
	JuzEstimate          float64                `json:"juzEstimate"`
	CompletionPercentage int                    `json:"completionPercentage"`
	WeeksBreakdown       []MonthlyWeekBreakdown `json:"weeksBreakdown"`
	Calendar             []MonthlyCalendarDay   `json:"calendar"`
}

type AnalyticsData struct {
	Summary         Summary         `json:"summary"`
	WeeklyOverview  WeeklyOverview  `json:"weeklyOverview"`
	MonthlyOverview MonthlyOverview `json:"monthlyOverview"`
	SpeedInsight    SpeedInsight    `json:"speedInsight"`
	Comparison      Comparison      `json:"comparison"`
	RecentSessions  []RecentSession `json:"recentSessions"`
	CompletedPlans  []CompletedPlan `json:"completedPlans"`
}

// MilestoneCandidate is the slice of reading state achievement detection reads.
// It is deliberately a separate type: the notification domain asks a narrow
// question, and handing it the whole analytics read model would invite it to
// depend on fields that have nothing to do with milestones.
type MilestoneCandidate struct {
	UserID          string
	CurrentStreak   int
	LongestStreak   int
	TotalPagesRead  int
	PagesReadToday  int
	TotalKhatamDone int
	LastActiveDate  time.Time
}

// LastActiveOn is the local date the streak belongs to. It is carried per row
// rather than assumed from the caller's date, because the stored date is the
// reader's local one.
func (c MilestoneCandidate) LastActiveOn() time.Time {
	return c.LastActiveDate
}
