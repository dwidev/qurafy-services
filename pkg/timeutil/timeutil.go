package timeutil

import (
	"context"
	"math"
	"strings"
	"time"
	_ "time/tzdata"
)

const (
	DateFormat     = "2006-01-02"
	DateTimeFormat = time.RFC3339
)

type contextKey struct{}

var defaultLocation *time.Location

func init() {
	loc, err := time.LoadLocation("Asia/Jakarta")
	if err != nil {
		loc = time.FixedZone("WIB", 7*3600)
	}
	defaultLocation = loc
}

// DefaultLocation mengembalikan lokasi zona waktu default (Asia/Jakarta).
func DefaultLocation() *time.Location {
	return defaultLocation
}

// WithLocation menyimpan lokasi zona waktu ke dalam context.
func WithLocation(ctx context.Context, loc *time.Location) context.Context {
	if loc == nil || ctx == nil {
		return ctx
	}
	return context.WithValue(ctx, contextKey{}, loc)
}

// LocationFromContext mengambil lokasi zona waktu dari context, fallback ke Asia/Jakarta.
func LocationFromContext(ctx context.Context) *time.Location {
	if ctx != nil {
		if loc, ok := ctx.Value(contextKey{}).(*time.Location); ok && loc != nil {
			return loc
		}
	}
	return defaultLocation
}

// DateOnly mengembalikan waktu pada pukul 00:00:00 UTC berdasarkan tanggal lokal t (default Asia/Jakarta).
func DateOnly(t time.Time, ctx ...context.Context) time.Time {
	loc := defaultLocation
	if len(ctx) > 0 && ctx[0] != nil {
		loc = LocationFromContext(ctx[0])
	}
	tInLoc := t.In(loc)
	y, m, d := tInLoc.Date()
	return time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
}

// Today mengembalikan tanggal hari ini pada 00:00:00 UTC berdasarkan timezone pada context (atau default Asia/Jakarta).
func Today(ctx ...context.Context) time.Time {
	loc := defaultLocation
	if len(ctx) > 0 && ctx[0] != nil {
		loc = LocationFromContext(ctx[0])
	}
	now := time.Now().In(loc)
	y, m, d := now.Date()
	return time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
}

// TodayIn mengembalikan tanggal hari ini pada 00:00:00 UTC pada lokasi zona waktu tertentu.
func TodayIn(loc *time.Location) time.Time {
	if loc == nil {
		loc = defaultLocation
	}
	now := time.Now().In(loc)
	y, m, d := now.Date()
	return time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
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

// IsToday mengecek apakah tanggal t sama dengan hari ini dalam context zona waktu.
func IsToday(t time.Time, ctx ...context.Context) bool {
	return DateOnly(t).Equal(Today(ctx...))
}

// IsPast mengecek apakah tanggal t sudah lewat dari hari ini dalam context zona waktu.
func IsPast(t time.Time, ctx ...context.Context) bool {
	return DateOnly(t).Before(Today(ctx...))
}

// IsFuture mengecek apakah tanggal t berada di masa depan dalam context zona waktu.
func IsFuture(t time.Time, ctx ...context.Context) bool {
	return DateOnly(t).After(Today(ctx...))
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

// PrayerWindowKey mengembalikan key interval sholat berdasarkan waktu lokal t.
func PrayerWindowKey(t time.Time, loc *time.Location) string {
	if loc != nil {
		t = t.In(loc)
	}
	minutes := t.Hour()*60 + t.Minute()

	switch {
	case minutes >= 270 && minutes < 390: // 04:30 - 06:30
		return "subuh"
	case minutes >= 390 && minutes < 690: // 06:30 - 11:30
		return "dhuha"
	case minutes >= 690 && minutes < 900: // 11:30 - 15:00
		return "dzuhur"
	case minutes >= 900 && minutes < 1050: // 15:00 - 17:30
		return "ashar"
	case minutes >= 1050 && minutes < 1170: // 17:30 - 19:30
		return "maghrib"
	case minutes >= 1170 && minutes < 1350: // 19:30 - 22:30
		return "isya"
	default: // 22:30 - 04:30
		return "night"
	}
}

// PrayerWindowLabel mengembalikan label teks dari key interval sholat.
func PrayerWindowLabel(key string) string {
	switch key {
	case "subuh":
		return "Ba'da Subuh"
	case "dhuha":
		return "Dhuha / Pagi"
	case "dzuhur":
		return "Dzuhur / Siang"
	case "ashar":
		return "Ashar / Sore"
	case "maghrib":
		return "Maghrib"
	case "isya":
		return "Isya / Malam"
	default:
		return "Dini Hari / Tahajjud"
	}
}

// ThisWeekRange mengembalikan awal minggu berjalan (Senin) sampai hari ini.
func ThisWeekRange(today time.Time) (time.Time, time.Time) {
	today = DateOnly(today)
	offset := (int(today.Weekday()) + 6) % 7
	start := today.AddDate(0, 0, -offset)
	return start, today
}

// LastWeekRange mengembalikan Senin sampai Minggu minggu lalu.
func LastWeekRange(today time.Time) (time.Time, time.Time) {
	today = DateOnly(today)
	offset := (int(today.Weekday()) + 6) % 7
	thisWeekStart := today.AddDate(0, 0, -offset)
	lastWeekStart := thisWeekStart.AddDate(0, 0, -7)
	lastWeekEnd := thisWeekStart.AddDate(0, 0, -1)
	return lastWeekStart, lastWeekEnd
}

// WeekRangeFor mengembalikan Senin sampai Minggu dari minggu yang memuat ref.
// Berbeda dengan ThisWeekRange, ujung minggu selalu hari Minggu penuh — dipakai
// untuk menavigasi minggu lampau (mis. weekOffset > 0) yang bukan minggu berjalan.
func WeekRangeFor(ref time.Time) (time.Time, time.Time) {
	ref = DateOnly(ref)
	offset := (int(ref.Weekday()) + 6) % 7
	start := ref.AddDate(0, 0, -offset)
	return start, start.AddDate(0, 0, 6)
}

// WeekRangeOffset mengembalikan Senin sampai Minggu untuk minggu yang tergeser
// weeksAgo minggu ke belakang dari minggu yang memuat today. weeksAgo = 0 adalah
// minggu berjalan (dengan ujung Minggu penuh), 1 adalah minggu lalu, dan seterusnya.
func WeekRangeOffset(today time.Time, weeksAgo int) (time.Time, time.Time) {
	if weeksAgo < 0 {
		weeksAgo = 0
	}
	return WeekRangeFor(DateOnly(today).AddDate(0, 0, -7*weeksAgo))
}

// MonthRange mengembalikan tanggal 1 sampai hari terakhir bulan penuh untuk
// tahun/bulan yang diberikan (tanpa memotong di hari ini).
func MonthRange(year int, month time.Month) (time.Time, time.Time) {
	start := time.Date(year, month, 1, 0, 0, 0, 0, time.UTC)
	return start, start.AddDate(0, 1, -1)
}

// ThisMonthRange mengembalikan tanggal 1 bulan berjalan sampai hari ini.
func ThisMonthRange(today time.Time) (time.Time, time.Time) {
	today = DateOnly(today)
	start := time.Date(today.Year(), today.Month(), 1, 0, 0, 0, 0, time.UTC)
	return start, today
}

// LastMonthRange mengembalikan tanggal 1 sampai akhir bulan lalu penuh.
func LastMonthRange(today time.Time) (time.Time, time.Time) {
	today = DateOnly(today)
	thisMonthStart := time.Date(today.Year(), today.Month(), 1, 0, 0, 0, 0, time.UTC)
	lastMonthEnd := thisMonthStart.AddDate(0, 0, -1)
	lastMonthStart := time.Date(lastMonthEnd.Year(), lastMonthEnd.Month(), 1, 0, 0, 0, 0, time.UTC)
	return lastMonthStart, lastMonthEnd
}

// / parse second to minutes
func SecondsToMinutes(seconds int) int {
	if seconds <= 0 {
		return 0
	}
	m := int(math.Round(float64(seconds) / 60.0))
	if m == 0 {
		return 1
	}
	return m
}
