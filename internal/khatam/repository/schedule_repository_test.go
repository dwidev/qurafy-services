package repository

import (
	"testing"
	"time"
)

// Filter `from=today` disimpan sebagai pgtype.Date. Kontrak yang dijaga di sini:
// nil harus jadi Date invalid (tanpa filter), sedangkan tanggal terisi harus
// membawa tanggal itu apa adanya — bukan bergeser karena zona waktu.
func TestOptionalDate(t *testing.T) {
	t.Parallel()

	t.Run("nil berarti tanpa filter", func(t *testing.T) {
		t.Parallel()

		got := optionalDate(nil)
		if got.Valid {
			t.Fatalf("Valid = true, want false: nil harus menonaktifkan filter")
		}
	})

	t.Run("tanggal dipertahankan tanpa pergeseran", func(t *testing.T) {
		t.Parallel()

		// 20 Okt 2026 00:00 di zona +07:00. Dikirim ke Postgres sebagai DATE,
		// jadi nilai kalender harus tetap 20 Okt, bukan 19 Okt.
		location := time.FixedZone("WIB", 7*60*60)
		day := time.Date(2026, 10, 20, 0, 0, 0, 0, location)

		got := optionalDate(&day)
		if !got.Valid {
			t.Fatal("Valid = false, want true")
		}

		if y, m, d := got.Time.Date(); y != 2026 || m != time.October || d != 20 {
			t.Errorf("tanggal = %d-%02d-%02d, want 2026-10-20", y, m, d)
		}
	})

	t.Run("tanggal dengan jam tetap memakai hari yang sama", func(t *testing.T) {
		t.Parallel()

		late := time.Date(2026, 10, 20, 23, 59, 59, 0, time.UTC)

		got := optionalDate(&late)
		if !got.Valid {
			t.Fatal("Valid = false, want true")
		}

		if d := got.Time.Day(); d != 20 {
			t.Errorf("day = %d, want 20", d)
		}
	})
}
