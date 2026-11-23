package entity

// YearlyMonth adalah satu bucket bulan pada overview tahunan. Bulan yang belum
// berjalan ditandai IsAvailable:false dan metriknya nil, sehingga hari di masa
// depan tidak pernah dihitung sebagai hari terlewat.
type YearlyMonth struct {
	MonthNumber        int       `json:"monthNumber"`
	Month              string    `json:"month"`
	IsAvailable        bool      `json:"isAvailable"`
	TotalDuration      *Duration `json:"totalDuration"`
	TotalPagesRead     *int      `json:"totalPagesRead"`
	TotalSessionsCount *int      `json:"totalSessionsCount"`
	ActiveDays         *int      `json:"activeDays"`
}

type YearlyTotals struct {
	TotalDuration      Duration `json:"totalDuration"`
	TotalPagesRead     int      `json:"totalPagesRead"`
	TotalSessionsCount int      `json:"totalSessionsCount"`
	ActiveDays         int      `json:"activeDays"`
}

// YearlyOverview adalah isi overview.type == "yearly": satu tahun kalender
// sebagai tepat 12 bucket bulan, plus total sepanjang bulan yang sudah berjalan.
type YearlyOverview struct {
	Year   int           `json:"year"`
	Totals YearlyTotals  `json:"totals"`
	Months []YearlyMonth `json:"months"`
}
