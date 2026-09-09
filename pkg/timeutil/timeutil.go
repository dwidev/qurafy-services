package timeutil

import (
	"strings"
	"time"
)

const (
	DateFormat     = "2006-01-02"
	DateTimeFormat = time.RFC3339
)

// DateOnly mengembalikan waktu pada pukul 00:00:00 UTC (menghapus komponen jam, menit, detik).
func DateOnly(t time.Time) time.Time {
	y, m, d := t.UTC().Date()
	return time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
}

// Today mengembalikan tanggal hari ini pada 00:00:00 UTC.
func Today() time.Time {
	return DateOnly(time.Now())
}

// ParseDate mem-parsing string berformat YYYY-MM-DD menjadi time.Time 00:00:00 UTC.
func ParseDate(value string) (time.Time, error) {
	parsed, err := time.Parse(DateFormat, strings.TrimSpace(value))
	if err != nil {
		return time.Time{}, err
	}
	return DateOnly(parsed), nil
}

// ParseDateTime mem-parsing string berformat RFC3339.
func ParseDateTime(value string) (time.Time, error) {
	return time.Parse(DateTimeFormat, strings.TrimSpace(value))
}

// FormatDate mengembalikan string berformat YYYY-MM-DD.
func FormatDate(t time.Time) string {
	return DateOnly(t).Format(DateFormat)
}

// IsToday mengecek apakah tanggal t sama dengan hari ini (perbandingan tanggal saja).
func IsToday(t time.Time) bool {
	return DateOnly(t).Equal(Today())
}

// IsPast mengecek apakah tanggal t sud ah lewat dari hari ini (kemarin atau sebelumnya).
func IsPast(t time.Time) bool {
	return DateOnly(t).Before(Today())
}

// IsFuture mengecek apakah tanggal t berada di masa depan (besok atau setelahnya).
func IsFuture(t time.Time) bool {
	return DateOnly(t).After(Today())
}

// EqualDate membandingkan apakah dua waktu berada di tanggal yang sama.
func EqualDate(a, b time.Time) bool {
	return DateOnly(a).Equal(DateOnly(b))
}

// BeforeDate mengecek apakah tanggal a lebih awal dari tanggal b.
func BeforeDate(a, b time.Time) bool {
	return DateOnly(a).Before(DateOnly(b))
}

// AfterDate mengecek apakah tanggal a lebih akhir dari tanggal b.
func AfterDate(a, b time.Time) bool {
	return DateOnly(a).After(DateOnly(b))
}

// DaysInclusive menghitung jumlah hari dari startDate sampai targetDate (inklusif).
func DaysInclusive(startDate, targetDate time.Time) int {
	start := DateOnly(startDate)
	target := DateOnly(targetDate)

	return int(target.Sub(start).Hours()/24) + 1
}
