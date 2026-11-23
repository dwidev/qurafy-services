package usecase

import (
	"time"

	"qurafy-services/internal/analytics/entity"
	"qurafy-services/pkg/timeutil"
)

// computeYearlyOverview merangkum satu tahun kalender menjadi tepat 12 bucket
// bulan. Bulan yang belum berjalan ditandai IsAvailable:false dengan metrik nil,
// sehingga hari di masa depan tidak pernah dihitung sebagai hari terlewat.
//
// Fungsi ini murni: seluruh data harian sudah dimuat pemanggil untuk rentang
// 1 Jan–31 Des, jadi ia tidak melakukan query sendiri. Dengan begitu periode
// "year" memakai jalur ranged-query yang sama dengan periode lain.
func computeYearlyOverview(year int, today time.Time, dailyStats []entity.DailyStat) entity.YearlyOverview {
	result := entity.YearlyOverview{
		Year:   year,
		Months: make([]entity.YearlyMonth, 12),
	}

	type monthBucket struct {
		durationSeconds int
		pagesRead       int
		sessionsCount   int
		activeDays      int
	}
	buckets := make([]monthBucket, 12)

	for _, ds := range dailyStats {
		parsed, pErr := timeutil.ParseDate(ds.Date)
		if pErr != nil || parsed.Year() != year {
			continue
		}
		idx := int(parsed.Month()) - 1
		buckets[idx].durationSeconds += ds.Duration.Seconds
		buckets[idx].pagesRead += ds.PagesRead
		buckets[idx].sessionsCount += ds.SessionCount
		if ds.Duration.Seconds > 0 || ds.PagesRead > 0 {
			buckets[idx].activeDays++
		}
	}

	for month := 1; month <= 12; month++ {
		bucket := buckets[month-1]
		available := year < today.Year() || month <= int(today.Month())

		monthEntity := entity.YearlyMonth{
			MonthNumber: month,
			Month:       indonesianFullMonths[month],
			IsAvailable: available,
		}
		if available {
			duration := entity.NewDuration(bucket.durationSeconds)
			pages := bucket.pagesRead
			sessions := bucket.sessionsCount
			active := bucket.activeDays
			monthEntity.TotalDuration = &duration
			monthEntity.TotalPagesRead = &pages
			monthEntity.TotalSessionsCount = &sessions
			monthEntity.ActiveDays = &active

			result.Totals.TotalDuration = entity.NewDuration(result.Totals.TotalDuration.Seconds + bucket.durationSeconds)
			result.Totals.TotalPagesRead += bucket.pagesRead
			result.Totals.TotalSessionsCount += bucket.sessionsCount
			result.Totals.ActiveDays += bucket.activeDays
		}
		result.Months[month-1] = monthEntity
	}

	return result
}
