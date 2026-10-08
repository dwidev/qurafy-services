// Package repository_test mengunci invariant yang mudah terlewat pada query
// analytics: setiap penulisan ke user_daily_reading_stats WAJIB menyertakan
// scope eksplisit ('personal' atau 'group').
//
// Latar: kolom `scope` punya CHECK (scope IN ('personal','group')). Struct
// params Go memberi nilai nol "" bila lupa diisi, dan Postgres menolaknya.
// Karena rollup berjalan di dalam transaksi sesi baca, kegagalan itu membuat
// transaksi aborted dan permukaan errornya menyesatkan ("commit unexpectedly
// resulted in rollback") — persis bug yang pernah lolos ke produksi.
//
// Test ini bekerja tanpa DB: ia memindai sumber secara statis.

package repository

import (
	"os"
	"strings"
	"testing"
)

// TestDailyStatsWritesAlwaysSetScope memastikan setiap pemanggilan
// UpsertUserDailyReadingStats dan SetDailyTargetMet mengisi field Scope.
func TestDailyStatsWritesAlwaysSetScope(t *testing.T) {
	t.Parallel()

	source := readRepositorySource(t)

	calls := []string{
		"generated.UpsertUserDailyReadingStatsParams{",
		"generated.SetDailyTargetMetParams{",
	}

	for _, call := range calls {
		segments := literalStructLiterals(source, call)
		if len(segments) == 0 {
			t.Fatalf("tak menemukan pemanggilan %s — apakah nama query berubah?", call)
		}

		for _, segment := range segments {
			if !strings.Contains(segment, `Scope:`) {
				t.Errorf("%s tidak mengisi field Scope — akan melanggar CHECK constraint:\n%s", call, segment)
				continue
			}
			if !strings.Contains(segment, `"personal"`) && !strings.Contains(segment, `"group"`) {
				t.Errorf("%s mengisi Scope dengan nilai tak sah (harus \"personal\" atau \"group\"):\n%s", call, segment)
			}
		}
	}
}

// TestPersonalRollupReadsScopedRow memastikan pembacaan baris rollup harian
// personal memakai varian AndScope, bukan query tanpa scope yang bisa menarik
// baris grup ke perhitungan personal.
func TestPersonalRollupReadsScopedRow(t *testing.T) {
	t.Parallel()

	source := readRepositorySource(t)

	// Jalur personal harus memakai FindUserDailyReadingStatsByDateAndScope.
	if !strings.Contains(source, "FindUserDailyReadingStatsByDateAndScope") {
		t.Error("pembacaan rollup tidak memakai varian AndScope")
	}

	// Query tanpa scope hanya boleh muncul untuk stacked chart (DailyStat
	// punya field scope), bukan untuk rollup. Pastikan nama lama tak dipakai
	// di jalur personal.
	if strings.Contains(source, "FindUserDailyReadingStatsByDate(ctx,") {
		t.Error("masih memakai FindUserDailyReadingStatsByDate (tanpa scope) — bisa mengambil baris grup")
	}
}

// readRepositorySource memuat berkas analitik_repository.go.
func readRepositorySource(t *testing.T) string {
	t.Helper()

	path := "analytics_repository.go"
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("gagal membaca %s: %v", path, err)
	}
	return string(data)
}

// literalStructLiterals mengembalikan setiap literal struct yang dibuka oleh
// `open`, sampai kurung kurawal penutupnya seimbang. Dipakai untuk memeriksa
// isi satu literal params tanpa terpengaruh literal lain di berkas.
func literalStructLiterals(source, open string) []string {
	var out []string

	for {
		idx := strings.Index(source, open)
		if idx < 0 {
			return out
		}
		rest := source[idx:]
		out = append(out, balancedBraces(rest))
		source = rest[len(balancedBraces(rest)):]
	}
}

// balancedBraces mengembalikan potongan mulai `{` pertama sampai pasangannya.
func balancedBraces(s string) string {
	depth := 0
	start := -1

	for i, r := range s {
		switch r {
		case '{':
			if start < 0 {
				start = i
			}
			depth++
		case '}':
			depth--
			if depth == 0 && start >= 0 {
				return s[start : i+1]
			}
		}
	}
	return s
}
