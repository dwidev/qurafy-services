package health_test

import (
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"qurafy-services/internal/quran/health"
	"qurafy-services/internal/quran/health/handler"
)

// TestLiveEndpoint menjalankan handler lewat database sungguhan dan mencetak
// jawabannya, supaya bentuk JSON serta kode statusnya bisa dilihat apa adanya.
//
// Dijalankan hanya bila QURAN_HEALTH_SHOW=1, karena tujuannya menampilkan
// keluaran untuk diperiksa manusia, bukan menegaskan sesuatu secara otomatis.
func TestLiveEndpoint(t *testing.T) {
	if os.Getenv("QURAN_HEALTH_SHOW") != "1" {
		t.Skip("set QURAN_HEALTH_SHOW=1 untuk menampilkan jawaban endpoint")
	}

	url := os.Getenv("DATABASE_URL")
	if url == "" {
		t.Skip("DATABASE_URL tidak diset")
	}

	pool, err := pgxpool.New(t.Context(), url)
	if err != nil {
		t.Fatalf("koneksi: %v", err)
	}
	defer pool.Close()

	h := handler.New(health.NewReader(pool, func() time.Time { return time.Now() }))

	recorder := httptest.NewRecorder()
	h.Status(recorder, httptest.NewRequest(http.MethodGet, "/healthz/quran", nil))

	t.Logf("kode status: %d", recorder.Code)
	t.Logf("badan: %s", recorder.Body.String())
}
