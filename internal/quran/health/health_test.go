package health_test

import (
	"testing"
	"time"

	"qurafy-services/internal/quran/health"
)

// Waktu acuan tetap supaya test tidak bergantung pada jam mesin.
var referenceTime = time.Date(2026, 10, 30, 12, 0, 0, 0, time.UTC)

func hoursAgo(h float64) *time.Time {
	t := referenceTime.Add(-time.Duration(h * float64(time.Hour)))
	return &t
}

func TestEvaluateSeverity(t *testing.T) {
	cases := []struct {
		name                string
		lastSuccessAt       *time.Time
		consecutiveFailures int
		want                health.Severity
	}{
		{
			name:          "data baru 1 jam, tidak ada kegagalan",
			lastSuccessAt: hoursAgo(1),
			want:          health.SeverityOK,
		},
		{
			name:          "tepat di bawah ambang peringatan (71 jam)",
			lastSuccessAt: hoursAgo(71),
			want:          health.SeverityOK,
		},
		{
			name:          "tepat di ambang peringatan (72 jam) sudah memperingatkan",
			lastSuccessAt: hoursAgo(72),
			want:          health.SeverityWarning,
		},
		{
			name:          "di antara peringatan dan kritis (100 jam)",
			lastSuccessAt: hoursAgo(100),
			want:          health.SeverityWarning,
		},
		{
			name:          "tepat di ambang kritis (120 jam)",
			lastSuccessAt: hoursAgo(120),
			want:          health.SeverityCritical,
		},
		{
			name:          "mendekati batas keras QF (160 jam)",
			lastSuccessAt: hoursAgo(160),
			want:          health.SeverityCritical,
		},
		{
			name:                "data masih segar tapi sync gagal 2x berturut",
			lastSuccessAt:       hoursAgo(5),
			consecutiveFailures: 2,
			want:                health.SeverityWarning,
		},
		{
			name:                "gagal 1x saja belum memperingatkan",
			lastSuccessAt:       hoursAgo(5),
			consecutiveFailures: 1,
			want:                health.SeverityOK,
		},
		{
			name:          "belum pernah sync sama sekali",
			lastSuccessAt: nil,
			want:          health.SeverityCritical,
		},
		{
			// Umur data mengalahkan hitungan kegagalan: data yang sudah
			// sangat tua adalah masalah lebih besar.
			name:                "data tua 160 jam dan gagal 5x tetap kritis",
			lastSuccessAt:       hoursAgo(160),
			consecutiveFailures: 5,
			want:                health.SeverityCritical,
		},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			severity, message := health.Evaluate(referenceTime, c.lastSuccessAt, c.consecutiveFailures)
			if severity != c.want {
				t.Errorf("severity = %q, mau %q (pesan: %s)", severity, c.want, message)
			}
			if message == "" {
				t.Error("pesan kosong; laporan harus menjelaskan alasannya")
			}
		})
	}
}

// TestThresholdsBelowQFHartLimit menjaga agar ambang tidak pernah dinaikkan
// sampai menyentuh batas keras QF 7 hari: kalau alarm baru berbunyi di 168 jam,
// tidak ada waktu tersisa untuk memperbaiki apa pun.
func TestThresholdsBelowQFHartLimit(t *testing.T) {
	const qfHardLimit = 168 * time.Hour

	if health.CriticalThreshold >= qfHardLimit {
		t.Fatalf("ambang kritis %v tidak boleh >= batas keras QF %v",
			health.CriticalThreshold, qfHardLimit)
	}
	if health.WarningThreshold >= health.CriticalThreshold {
		t.Fatalf("ambang peringatan %v harus lebih kecil dari ambang kritis %v",
			health.WarningThreshold, health.CriticalThreshold)
	}

	// Sisakan minimal dua hari antara peringatan kritis dan batas keras, supaya
	// masih ada waktu untuk cek token, hubungi QF, dan bootstrap ulang.
	remaining := qfHardLimit - health.CriticalThreshold
	if remaining < 48*time.Hour {
		t.Errorf("jarak ambang kritis ke batas keras QF hanya %v, mau minimal 48 jam", remaining)
	}
}
