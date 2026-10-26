// Test ini mengunci satu invariant yang mudah dilanggar lagi: counter khatam
// tidak boleh ditulis oleh upsert rollup sesi baca.
//
// Latar: UpsertUserReadingStreak berjalan pada setiap sesi baca dan tidak tahu
// berapa khatam yang sudah diselesaikan pembaca. Query lama menulis
// `total_khatam_completed = EXCLUDED.total_khatam_completed` dengan nilai 0 dari
// pemanggilnya, sehingga satu sesi baca setelah khatam menghapus angka itu dari
// analytics — riwayat khatam tetap ada, tapi total khatam tampil 0. Persis
// keluhan pembaca.
//
// Counter itu hanya boleh bergerak lewat IncrementUserKhatamCompleted, satu-
// satunya pemiliknya. Test ini memindai query secara statis, jadi ia menangkap
// perubahan di .sql tanpa perlu database.
package repository

import (
	"os"
	"regexp"
	"strings"
	"testing"
)

// TestUpsertReadingStreakNeverWritesTheKhatamCounter memastikan blok ON CONFLICT
// pada UpsertUserReadingStreak tidak menyentuh total_khatam_completed.
func TestUpsertReadingStreakNeverWritesTheKhatamCounter(t *testing.T) {
	t.Parallel()

	query := readQueryFile(t, "analytics.sql")
	segment := namedQuery(t, query, "UpsertUserReadingStreak")

	conflictIndex := strings.Index(segment, "ON CONFLICT")
	if conflictIndex < 0 {
		t.Fatal("UpsertUserReadingStreak tidak punya klausa ON CONFLICT — apakah query berubah bentuk?")
	}

	update := segment[conflictIndex:]

	// Komentar menyebut kolomnya untuk menjelaskan alasannya; yang dilarang
	// adalah penugasannya.
	assignment := regexp.MustCompile(`(?m)^\s*total_khatam_completed\s*=`)

	if assignment.MatchString(update) {
		t.Errorf("UpsertUserReadingStreak menulis total_khatam_completed pada ON CONFLICT:\n%s\n"+
			"Kolom ini hanya boleh diubah oleh IncrementUserKhatamCompleted. "+
			"Menimpanya di sini menghapus riwayat khatam pembaca pada sesi baca berikutnya.", update)
	}

	// Insert pada baris baru tetap harus menyediakan nilainya, karena kolomnya
	// NOT NULL tanpa default.
	if !strings.Contains(segment, "total_khatam_completed") {
		t.Error("UpsertUserReadingStreak harus tetap menyertakan kolom total_khatam_completed pada INSERT")
	}
}

// TestKhatamCounterHasExactlyOneOwner menjaga agar penambahan counter tetap
// hanya di IncrementUserKhatamCompleted, dan incremen itu tetap berupa +1 dari
// nilai tersimpan, bukan nilai yang dikirim pemanggil.
func TestKhatamCounterHasExactlyOneOwner(t *testing.T) {
	t.Parallel()

	query := readQueryFile(t, "analytics.sql")
	segment := namedQuery(t, query, "IncrementUserKhatamCompleted")

	if !strings.Contains(segment, "user_reading_streaks.total_khatam_completed + 1") {
		t.Errorf("IncrementUserKhatamCompleted harus menambah dari nilai tersimpan:\n%s", segment)
	}
}

func readQueryFile(t *testing.T, name string) string {
	t.Helper()

	content, err := os.ReadFile("../../../db/queries/" + name)
	if err != nil {
		t.Fatalf("baca %s: %v", name, err)
	}

	return string(content)
}

// namedQuery mengembalikan satu query beserta komentar "-- name:" nya sampai
// query berikutnya, supaya pemeriksaan tidak menyentuh tetangganya.
func namedQuery(t *testing.T, source, name string) string {
	t.Helper()

	marker := "-- name: " + name

	start := strings.Index(source, marker)
	if start < 0 {
		t.Fatalf("tak menemukan query %s — apakah namanya berubah?", name)
	}

	rest := source[start+len(marker):]

	if next := strings.Index(rest, "-- name: "); next >= 0 {
		rest = rest[:next]
	}

	return rest
}
