package adapter

import (
	"testing"
	"time"
)

// TestPauseEndDate mengunci pemilihan ujung jeda: dijepit kuota paket, tidak
// pernah di belakang hari ini, dan memakai tanggal target bila masih di dalam
// batas (atau paket unmetered).
func TestPauseEndDate(t *testing.T) {
	day := func(s string) time.Time {
		parsed, err := time.Parse("2006-01-02", s)
		if err != nil {
			t.Fatalf("parse %q: %v", s, err)
		}

		return parsed
	}

	tests := []struct {
		name    string
		today   string
		target  string
		maxDays int
		want    string
	}{
		{
			name:  "free: target jauh dijepit 5 hari inklusif",
			today: "2026-09-10", target: "2026-10-06", maxDays: 5,
			want: "2026-09-14",
		},
		{
			name:  "free: target di dalam batas dipakai apa adanya",
			today: "2026-09-10", target: "2026-09-12", maxDays: 5,
			want: "2026-09-12",
		},
		{
			name:  "free: target tepat di ujung batas",
			today: "2026-09-10", target: "2026-09-14", maxDays: 5,
			want: "2026-09-14",
		},
		{
			name:  "pro: unmetered, target jauh dipakai apa adanya",
			today: "2026-09-10", target: "2026-11-30", maxDays: 0,
			want: "2026-11-30",
		},
		{
			name:  "target sudah lewat dijepit ke hari ini",
			today: "2026-09-10", target: "2026-09-01", maxDays: 5,
			want: "2026-09-10",
		},
		{
			name:  "pro: target sudah lewat tetap dijepit ke hari ini",
			today: "2026-09-10", target: "2026-09-01", maxDays: 0,
			want: "2026-09-10",
		},
		{
			name:  "free: target sama dengan hari ini",
			today: "2026-09-10", target: "2026-09-10", maxDays: 5,
			want: "2026-09-10",
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			got := pauseEndDate(day(test.today), day(test.target), test.maxDays)
			if !got.Equal(day(test.want)) {
				t.Fatalf("pauseEndDate = %s, mau %s", got.Format("2006-01-02"), test.want)
			}
		})
	}
}
