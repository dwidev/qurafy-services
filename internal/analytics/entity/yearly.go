package entity

type YearlyMonth struct {
	MonthNumber          int    `json:"monthNumber"`
	Month                string `json:"month"`
	IsAvailable          bool   `json:"isAvailable"`
	TotalDurationSeconds *int   `json:"totalDurationSeconds"`
	TotalPagesRead       *int   `json:"totalPagesRead"`
	TotalSessionsCount   *int   `json:"totalSessionsCount"`
	ActiveDays           *int   `json:"activeDays"`
}

type YearlyTotals struct {
	TotalDurationSeconds int `json:"totalDurationSeconds"`
	TotalPagesRead       int `json:"totalPagesRead"`
	TotalSessionsCount   int `json:"totalSessionsCount"`
	ActiveDays           int `json:"activeDays"`
}

type YearlyAnalytics struct {
	Year   int           `json:"year"`
	Totals YearlyTotals  `json:"totals"`
	Months []YearlyMonth `json:"months"`
}
