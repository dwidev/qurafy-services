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
	TotalReading         Duration `json:"totalReading"`
	TotalPagesRead       int      `json:"totalPagesRead"`
	TotalVersesRead      int      `json:"totalVersesRead"`
	TotalSessionsCount   int      `json:"totalSessionsCount"`
	TotalKhatamCompleted int      `json:"totalKhatamCompleted"`
	TotalActiveDays      int      `json:"totalActiveDays"`
	CurrentStreak        int      `json:"currentStreak"`
	LongestStreak        int      `json:"longestStreak"`
	LastActiveDate       *string  `json:"lastActiveDate"`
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

// TimeDistributionAggregate is the folded rollup of a date range: how many
// seconds and pages were read, and how those seconds split across the prayer
// windows. It backs the period-scoped speed insight so a week/month/year/all
// view only reads its own range.
type TimeDistributionAggregate struct {
	TotalSeconds int
	TotalPages   int
	Distribution TimeDistribution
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
	ID            string           `json:"id"`
	Scope         string           `json:"scope"`
	PlanID        string           `json:"planId"`
	ScheduleID    string           `json:"scheduleId"`
	Title         string           `json:"title"`
	DayNumber     int              `json:"dayNumber"`
	StartedAt     time.Time        `json:"startedAt"`
	EndedAt       *time.Time       `json:"endedAt"`
	Duration      Duration         `json:"duration"`
	StartPosition ReadingPosition  `json:"startPosition"`
	EndPosition   *ReadingPosition `json:"endPosition"`
	PagesRead     int              `json:"pagesRead"`
	VersesRead    int              `json:"versesRead"`
	IsCompleted   bool             `json:"isCompleted"`
}

type CompletedPlan struct {
	ID           string    `json:"id"`
	Title        string    `json:"title"`
	TotalDays    int       `json:"totalDays"`
	TotalReading Duration  `json:"totalReading"`
	CompletedAt  time.Time `json:"completedAt"`
}

// WeeklyBar adalah satu kolom hari pada grafik mingguan. Bar ditampilkan
// bertumpuk (stacked): Duration & PagesRead = segmen PERSONAL, GroupDuration &
// GroupPagesRead = segmen Khatam Bareng. Total gabungan ada di WeeklyOverview.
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
	TotalPagesRead     int         `json:"totalPagesRead"`
	DailyTargetMinutes int         `json:"dailyTargetMinutes"`
	Bars               []WeeklyBar `json:"bars"`
}

type MonthlyWeekBreakdown struct {
	WeekNumber int      `json:"weekNumber"`
	Label      string   `json:"label"`
	PagesRead  int      `json:"pagesRead"`
	Duration   Duration `json:"duration"`
	ActiveDays int      `json:"activeDays"`
}

// MonthlyCalendarDay adalah satu sel grid kalender bulanan. Sel ditampilkan
// bertumpuk: Duration & PagesRead = segmen PERSONAL, GroupDuration &
// GroupPagesRead = segmen Khatam Bareng.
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

// OverviewType menandai bentuk AnalyticsOverview yang dikirim. Klien memilih
// decoder berdasarkan nilai ini, sehingga satu endpoint dapat melayani tab
// minggu, bulan, tahun, dan sepanjang waktu tanpa field null yang menumpuk.
type OverviewType string

const (
	// OverviewWeekly membawa tujuh kolom hari (WeeklyOverview).
	OverviewWeekly OverviewType = "weekly"
	// OverviewMonthly membawa satu bulan kalender (MonthlyOverview).
	OverviewMonthly OverviewType = "monthly"
	// OverviewYearly membawa 12 bucket bulan kalender (YearlyOverview).
	OverviewYearly OverviewType = "yearly"
	// OverviewAllTime membawa akumulasi seluruh waktu; rangkuman sudah ada di
	// Summary, jadi overview ini hanya menandai tidak ada rincian rentang.
	OverviewAllTime OverviewType = "allTime"
)

// AnalyticsOverview adalah satu-satunya objek yang bentuknya berbeda per tab.
// Hanya satu field yang terisi, sesuai OverviewType; sisanya dibiarkan nil dan
// dihilangkan dari JSON lewat omitempty. Dengan begitu sebuah request tab
// minggu tidak ikut membawa 12 bucket bulanan atau kalender 31 sel.
type AnalyticsOverview struct {
	Type    OverviewType     `json:"type"`
	Weekly  *WeeklyOverview  `json:"weekly,omitempty"`
	Monthly *MonthlyOverview `json:"monthly,omitempty"`
	Yearly  *YearlyOverview  `json:"yearly,omitempty"`
}

// AnalyticsData adalah payload tunggal GET /api/v1/analytics. Field yang tidak
// relevan untuk periode yang diminta tidak dikirim sama sekali (omitempty),
// bukan disetel null: klien hanya perlu men-decode apa yang benar-benar ada,
// dan server tidak membayar query/komputasi untuk cabang yang tidak dipakai.
type AnalyticsData struct {
	// Period adalah periode efektif yang dilayani ("week", "month", "year",
	// "all"), sudah dinormalisasi dari query string.
	Period string `json:"period"`
	// Range adalah rentang tanggal yang diwakili payload ini.
	Range Range `json:"range"`

	Summary      Summary           `json:"summary"`
	SpeedInsight SpeedInsight      `json:"speedInsight"`
	Overview     AnalyticsOverview `json:"overview"`

	// Comparison hanya dikirim untuk periode week dan month, karena hanya kedua
	// tab itu yang menampilkan delta terhadap periode sebelumnya.
	Comparison *Comparison `json:"comparison,omitempty"`
	// RecentSessions hanya dikirim pada periode week (daftar sesi terakhir).
	RecentSessions []RecentSession `json:"recentSessions,omitempty"`
	// CompletedPlans hanya dikirim pada periode all (riwayat khatam selesai).
	CompletedPlans []CompletedPlan `json:"completedPlans,omitempty"`
}

// Range adalah rentang tanggal inklusif yang dicakup sebuah payload analitik,
// sehingga klien tidak perlu menyimpulkan sendiri batas periode dari period.
type Range struct {
	Start string `json:"start"`
	End   string `json:"end"`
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
