package timeutil

import (
	"context"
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

// DateOnly mengembalikan waktu pada pukul 00:00:00 UTC (mempertahankan tanggal tahun/bulan/hari dari t).
func DateOnly(t time.Time) time.Time {
	y, m, d := t.Date()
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
