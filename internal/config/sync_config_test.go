package config

import (
	"strings"
	"testing"
)

// Worker quran_sync adalah proses terpisah yang hanya butuh database dan
// kredensial QF. Memakai Load() membuatnya menuntut PORT, JWT_SECRET, dan
// belasan variabel API lain — kegagalan yang pesannya menyebut hal-hal yang
// tidak berhubungan dengan sync sama sekali.
//
// Test ini mengunci hal itu: LoadSync harus jalan dengan variabel worker saja.
func TestLoadSyncNeedsOnlyWorkerVariables(t *testing.T) {
	// t.Setenv otomatis mengembalikan nilai lama setelah test selesai.
	t.Setenv("DATABASE_URL", "postgresql://u:p@localhost:5432/db?sslmode=disable")
	t.Setenv("QURAN_DATA_ENABLED", "false")

	// Variabel API sengaja dikosongkan: kalau LoadSync mulai menuntutnya lagi,
	// test ini gagal dan penyebabnya langsung terlihat.
	for _, key := range []string{
		"PORT", "APP_VERSION", "JWT_SECRET", "REDIS_URL",
		"FIREBASE_PROJECT_ID", "BASIC_AUTH_USER", "BASIC_AUTH_PASSWORD",
		"SHUTDOWN_TIMEOUT", "ACCESS_TOKEN_TTL_SECONDS", "REFRESH_TOKEN_TTL_SECONDS",
		"REMINDER_ENABLED", "REMINDER_TICK_SECONDS", "REMINDER_CATCHUP_WINDOW_SECONDS",
		"REMINDER_DELIVERY_CONCURRENCY",
		"NOTIFICATION_ENABLED", "NOTIFICATION_FLUSH_SECONDS",
		"NOTIFICATION_RECONCILE_SECONDS", "NOTIFICATION_DELIVERY_CONCURRENCY",
	} {
		t.Setenv(key, "")
	}

	cfg, err := LoadSync()
	if err != nil {
		t.Fatalf("LoadSync menuntut variabel di luar kebutuhan worker: %v", err)
	}

	if cfg.DatabaseURL == "" {
		t.Error("DatabaseURL kosong padahal DATABASE_URL diisi")
	}
	if cfg.QuranDataEnabled {
		t.Error("QuranDataEnabled true padahal QURAN_DATA_ENABLED=false")
	}
}

// Tanpa database worker tidak bisa berbuat apa pun, jadi harus gagal di sini —
// bukan nanti dengan pesan koneksi yang tidak menyebut variabelnya.
func TestLoadSyncRequiresDatabaseURL(t *testing.T) {
	t.Setenv("DATABASE_URL", "")
	t.Setenv("QURAN_DATA_ENABLED", "false")

	_, err := LoadSync()
	if err == nil {
		t.Fatal("LoadSync seharusnya gagal tanpa DATABASE_URL")
	}
	if !strings.Contains(err.Error(), "DATABASE_URL") {
		t.Errorf("pesan galat tidak menyebut DATABASE_URL: %v", err)
	}
}

// Kredensial QF hanya dituntut saat sync diaktifkan. Saat dimatikan, worker
// tetap harus bisa melayani -status yang tidak menyentuh jaringan.
func TestLoadSyncRequiresCredentialsOnlyWhenEnabled(t *testing.T) {
	t.Setenv("DATABASE_URL", "postgresql://u:p@localhost:5432/db?sslmode=disable")

	t.Run("dimatikan: kredensial boleh kosong", func(t *testing.T) {
		t.Setenv("QURAN_DATA_ENABLED", "false")
		t.Setenv("QURAN_CLIENT_ID", "")
		t.Setenv("QURAN_CLIENT_SECRET", "")

		if _, err := LoadSync(); err != nil {
			t.Fatalf("LoadSync gagal padahal sync dimatikan: %v", err)
		}
	})

	t.Run("diaktifkan: kredensial wajib", func(t *testing.T) {
		t.Setenv("QURAN_DATA_ENABLED", "true")
		t.Setenv("QURAN_CLIENT_ID", "")
		t.Setenv("QURAN_CLIENT_SECRET", "")
		t.Setenv("QURAN_API_BASE_URL", "")
		t.Setenv("QURAN_API_AUTH_URL", "")

		_, err := LoadSync()
		if err == nil {
			t.Fatal("LoadSync seharusnya gagal saat sync aktif tanpa kredensial")
		}

		// Semua yang kurang disebut sekaligus, supaya satu putaran cukup untuk
		// memperbaiki environment.
		for _, key := range []string{
			"QURAN_API_BASE_URL", "QURAN_API_AUTH_URL",
			"QURAN_CLIENT_ID", "QURAN_CLIENT_SECRET",
		} {
			if !strings.Contains(err.Error(), key) {
				t.Errorf("pesan galat tidak menyebut %s: %v", key, err)
			}
		}
	})
}

// Endpoint yang mencampur production dan prelive harus ditolak saat start,
// bukan gagal sebagai 401 yang terlihat seperti kredensial salah.
func TestLoadSyncRejectsMixedEnvironments(t *testing.T) {
	t.Setenv("DATABASE_URL", "postgresql://u:p@localhost:5432/db?sslmode=disable")
	t.Setenv("QURAN_DATA_ENABLED", "true")
	t.Setenv("QURAN_CLIENT_ID", "id")
	t.Setenv("QURAN_CLIENT_SECRET", "secret")
	t.Setenv("QURAN_API_BASE_URL", "https://apis.quran.foundation/content/api/v4")
	t.Setenv("QURAN_API_AUTH_URL", "https://prelive-oauth2.quran.foundation/oauth2/token")

	_, err := LoadSync()
	if err == nil {
		t.Fatal("LoadSync seharusnya menolak pasangan endpoint berbeda environment")
	}
	if !strings.Contains(err.Error(), "different environments") {
		t.Errorf("pesan galat tidak menjelaskan beda environment: %v", err)
	}
}
