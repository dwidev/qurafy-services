package health_test

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"qurafy-services/internal/quran/health"
)

// testPool membuka koneksi ke database uji; dilewati kalau DATABASE_URL kosong.
func testPool(t *testing.T) *pgxpool.Pool {
	t.Helper()

	url := os.Getenv("DATABASE_URL")
	if url == "" {
		t.Skip("DATABASE_URL tidak diset; lewati test integrasi")
	}

	pool, err := pgxpool.New(context.Background(), url)
	if err != nil {
		t.Fatalf("koneksi: %v", err)
	}
	t.Cleanup(pool.Close)

	return pool
}

// TestReaderAgainstDatabase memeriksa Reader terhadap qf_raw.sync_run
// sungguhan.
//
// Test ini TIDAK menghapus atau mengubah baris sync_run yang sudah ada. Yang
// dilakukan hanya menyisipkan baris ber-environment 'test_health' dengan
// started_at jauh di masa depan, lalu menghapusnya kembali. Dengan begitu baris
// lama tidak pernah tersentuh meski test gagal di tengah jalan.
func TestReaderAgainstDatabase(t *testing.T) {
	pool := testPool(t)
	ctx := context.Background()

	const testEnvironment = "test_health"

	cleanup := func() {
		if _, err := pool.Exec(context.Background(),
			`DELETE FROM qf_raw.sync_run WHERE environment = $1`, testEnvironment); err != nil {
			t.Logf("bersihkan sync_run: %v", err)
		}
	}
	cleanup()
	t.Cleanup(cleanup)

	// Waktu acuan jauh di masa depan supaya baris uji selalu menjadi "yang
	// terakhir" dan menjadi dasar hitungan umur, tanpa mengganggu data asli.
	now := time.Now().Add(1000 * time.Hour)

	reader := health.NewReader(pool, func() time.Time { return now })

	insert := func(status string, startedAt time.Time, errMsg string) {
		t.Helper()
		var e any
		if errMsg != "" {
			e = errMsg
		}
		if _, err := pool.Exec(ctx, `
			INSERT INTO qf_raw.sync_run (environment, mode, status, started_at, finished_at, error)
			VALUES ($1, 'incremental', $2, $3::timestamptz, $3::timestamptz + interval '5 minutes', $4)
		`, testEnvironment, status, startedAt, e); err != nil {
			t.Fatalf("sisip %s: %v", status, err)
		}
	}

	t.Run("data baru 2 jam lalu dinilai ok", func(t *testing.T) {
		cleanup()
		insert("ok", now.Add(-2*time.Hour), "")

		report, err := reader.Read(ctx)
		if err != nil {
			t.Fatalf("baca: %v", err)
		}
		if report.Severity != health.SeverityOK {
			t.Errorf("severity = %q, mau ok (pesan: %s)", report.Severity, report.Message)
		}
		if report.AgeHours == nil || *report.AgeHours < 1.9 || *report.AgeHours > 2.1 {
			t.Errorf("umur = %v, mau sekitar 2 jam", report.AgeHours)
		}
	})

	t.Run("data 100 jam lalu dinilai warning", func(t *testing.T) {
		cleanup()
		insert("ok", now.Add(-100*time.Hour), "")

		report, err := reader.Read(ctx)
		if err != nil {
			t.Fatalf("baca: %v", err)
		}
		if report.Severity != health.SeverityWarning {
			t.Errorf("severity = %q, mau warning (pesan: %s)", report.Severity, report.Message)
		}
	})

	t.Run("dua kegagalan setelah sukses terakhir dihitung", func(t *testing.T) {
		cleanup()
		insert("ok", now.Add(-96*time.Hour), "")
		insert("failed", now.Add(-3*time.Hour), "token kedaluwarsa")
		insert("failed", now.Add(-2*time.Hour), "token kedaluwarsa")

		report, err := reader.Read(ctx)
		if err != nil {
			t.Fatalf("baca: %v", err)
		}
		if report.ConsecutiveFailures != 2 {
			t.Errorf("gagal berturut = %d, mau 2", report.ConsecutiveFailures)
		}
		if report.LastRun == nil || report.LastRun.Status != "failed" {
			t.Errorf("sync terakhir = %+v, mau status failed", report.LastRun)
		}
	})

	t.Run("sukses terbaru menghapus hitungan kegagalan", func(t *testing.T) {
		cleanup()
		insert("failed", now.Add(-5*time.Hour), "gagal")
		insert("failed", now.Add(-4*time.Hour), "gagal")
		insert("ok", now.Add(-1*time.Hour), "")

		report, err := reader.Read(ctx)
		if err != nil {
			t.Fatalf("baca: %v", err)
		}
		if report.ConsecutiveFailures != 0 {
			t.Errorf("gagal berturut = %d, mau 0 setelah sukses baru", report.ConsecutiveFailures)
		}
		if report.Severity != health.SeverityOK {
			t.Errorf("severity = %q, mau ok", report.Severity)
		}
	})
}
