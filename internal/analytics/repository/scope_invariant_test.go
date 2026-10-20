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

// TestRecentSessionsIncludeGroupScope mengunci bahwa reading history analytics
// memuat sesi grup, bukan hanya personal. Sesi grup tidak terhubung lewat
// schedule_id (kolom itu NULL untuk scope='group'), jadi harus diambil lewat
// group_relay_slots.assignee_id — kalau jalur ini hilang, history grup diam-diam
// kosong tanpa error.
func TestRecentSessionsIncludeGroupScope(t *testing.T) {
	t.Parallel()

	path := "../../../db/queries/analytics.sql"
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("gagal membaca %s: %v", path, err)
	}
	source := string(data)

	idx := strings.Index(source, "FindRecentReadingSessionsByUserID")
	if idx < 0 {
		t.Fatal("query FindRecentReadingSessionsByUserID tidak ditemukan — apakah berganti nama?")
	}
	// Ambil sampai query berikutnya (baris "-- name:").
	rest := source[idx:]
	if next := strings.Index(rest, "-- name:"); next >= 0 {
		rest = rest[:next]
	}

	if !strings.Contains(rest, "'personal'") {
		t.Error("query recent sessions tidak lagi memuat scope 'personal'")
	}
	if !strings.Contains(rest, "'group'") {
		t.Error("query recent sessions tidak memuat scope 'group' — history grup akan kosong")
	}
	if !strings.Contains(rest, "group_relay_slots") {
		t.Error("query recent sessions tidak join group_relay_slots — sesi grup tak bisa diatribusikan")
	}
	if !strings.Contains(rest, "UNION") {
		t.Error("query recent sessions tidak menggabungkan personal + grup (UNION)")
	}
}

// TestComparisonAggregatesSumsBothScopes mengunci bahwa query komparasi
// (thisWeek/lastWeek/thisMonth/lastMonth) menjumlahkan bacaan personal + group,
// konsisten dengan monthlyOverview.totalDuration & yearly.totals.totalDuration.
// Kalau filter `scope = 'personal'` kembali muncul, total komparasi akan lebih
// kecil dari total bulanan/tahunan untuk periode yang sama.
func TestComparisonAggregatesSumsBothScopes(t *testing.T) {
	t.Parallel()

	path := "../../../db/queries/analytics.sql"
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("gagal membaca %s: %v", path, err)
	}
	source := string(data)

	idx := strings.Index(source, "GetDailyStatsComparisonAggregates")
	if idx < 0 {
		t.Fatal("query GetDailyStatsComparisonAggregates tidak ditemukan — apakah berganti nama?")
	}
	rest := source[idx:]
	if next := strings.Index(rest, "-- name:"); next >= 0 {
		rest = rest[:next]
	}

	if strings.Contains(rest, "scope = 'personal'") {
		t.Error("query komparasi masih memfilter scope='personal' — harus menjumlahkan personal + group")
	}
}

// TestSummaryTotalsSumsBothScopes mengunci bahwa total baca summary (durasi/
// halaman/ayat/sesi) dibaca dari user_daily_reading_stats yang menjumlahkan
// personal + group — bukan hanya personal. Kalau filter scope='personal' muncul
// lagi, summary akan lebih kecil dari monthly/yearly/comparison.
func TestSummaryTotalsSumsBothScopes(t *testing.T) {
	t.Parallel()

	path := "../../../db/queries/analytics.sql"
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("gagal membaca %s: %v", path, err)
	}
	source := string(data)

	idx := strings.Index(source, "GetUserDailyStatsTotals")
	if idx < 0 {
		t.Fatal("query GetUserDailyStatsTotals tidak ditemukan — apakah berganti nama?")
	}
	rest := source[idx:]
	if next := strings.Index(rest, "-- name:"); next >= 0 {
		rest = rest[:next]
	}

	if strings.Contains(rest, "scope = 'personal'") {
		t.Error("query total summary masih memfilter scope='personal' — harus menjumlahkan personal + group")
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
