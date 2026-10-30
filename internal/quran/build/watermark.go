package build

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
)

// Watermark menyimpan kapan terakhir sebuah resource group selesai dirakit.
//
// Ini yang membuat build delta mungkin: setelah build sukses, dicatat waktu
// mulainya. Build berikutnya hanya memproses record qf_raw yang synced_at-nya
// lebih baru dari waktu itu.
//
// Kenapa menyimpan waktu MULAI, bukan waktu selesai:
// sync bisa menulis ke qf_raw sementara build sedang berjalan. Kalau watermark
// diisi waktu selesai, record yang masuk di tengah build akan dianggap "sudah
// terpakai" padahal build mungkin membacanya sebelum masuk. Dengan menyimpan
// waktu mulai, record yang masuk di tengah build pasti ikut pada build
// berikutnya — paling buruk memproses ulang beberapa baris, tidak pernah
// melewatkan.
type Watermark struct {
	Group    string
	BuildID  string
	LastRun  time.Time
	RowCount int
}

// Querier adalah bagian pgx yang dibutuhkan pembaca watermark dan pencari
// ayat berubah. Dipenuhi oleh pgx.Tx maupun *pgx.Conn, karena keduanya dipakai
// di tempat berbeda: watermark dibaca di luar transaksi, sedangkan penyimpanan
// terjadi di dalam transaksi langkah build.
type Querier interface {
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

// loadWatermarks membaca seluruh watermark yang tersimpan.
func loadWatermarks(ctx context.Context, q Querier) (map[string]time.Time, error) {
	rows, err := q.Query(ctx, `
		SELECT resource_group || ':' || resource_id, last_built_at
		FROM quran.build_watermark
	`)
	if err != nil {
		return nil, fmt.Errorf("baca watermark: %w", err)
	}
	defer rows.Close()

	out := make(map[string]time.Time)
	for rows.Next() {
		var key string
		var at time.Time
		if err := rows.Scan(&key, &at); err != nil {
			return nil, fmt.Errorf("pindai watermark: %w", err)
		}
		out[key] = at
	}

	return out, rows.Err()
}

// saveWatermark mencatat watermark setelah satu langkah build sukses.
//
// Dijalankan di transaksi yang sama dengan penulisan datanya: kalau build
// di-rollback, watermark-nya juga batal, sehingga record itu akan diproses
// ulang pada percobaan berikutnya.
func saveWatermark(ctx context.Context, tx pgx.Tx, group, id string, startedAt time.Time, rowCount int) error {
	_, err := tx.Exec(ctx, `
		INSERT INTO quran.build_watermark (resource_group, resource_id, last_built_at, row_count)
		VALUES ($1, $2, $3, $4)
		ON CONFLICT (resource_group, resource_id) DO UPDATE
		SET last_built_at = GREATEST(quran.build_watermark.last_built_at, EXCLUDED.last_built_at),
		    row_count     = EXCLUDED.row_count,
		    updated_at    = now()
	`, group, id, startedAt, rowCount)
	if err != nil {
		return fmt.Errorf("simpan watermark %s:%s: %w", group, id, err)
	}

	return nil
}

// changedVerseKeys mengumpulkan verse_key ayat yang sumbernya berubah sejak
// watermark tertentu.
//
// Ayat dibangun dari LIMA sumber, dan hanya satu di antaranya yang bernama
// 'verse'. Kalau hanya verse.synced_at yang diperiksa, perubahan pada
// kata/transliterasi/arti kata/halaman mushaf akan TERLEWAT — ayatnya tidak
// dibangun ulang padahal isinya berubah.
//
// Karena itu setiap sumber dipetakan ke verse_key-nya masing-masing:
//
//	verse                         -> verse_key langsung
//	word                          -> data->>'verse_key'
//	word_by_word_transliterations -> lewat word_id, dicari verse_key-nya di word
//	word_by_word_translations     -> lewat word_id, sama
//	mushaf_page                   -> seluruh ayat dalam rentang first..last_verse_id
//
// Mengembalikan nil berarti TIDAK ADA yang berubah (bukan "semua berubah").
// Membedakan keduanya penting: nil membatalkan pekerjaan, himpunan kosong
// berarti "tetap periksa apakah ada ayat baru".
func changedVerseKeys(ctx context.Context, q Querier, since time.Time) (map[string]struct{}, error) {
	rows, err := q.Query(ctx, `
		WITH word_baru AS (
			-- Kata yang berubah, beserta verse_key dan id-nya. id dipakai untuk
			-- menelusuri transliterasi dan arti kata yang menempel padanya.
			SELECT (data->>'id')::bigint AS word_id, data->>'verse_key' AS verse_key
			FROM qf_raw.record
			WHERE record_type = 'word' AND synced_at > $1
		),
		ayat_baru AS (
			SELECT data->>'verse_key' AS verse_key
			FROM qf_raw.record
			WHERE record_type = 'verse' AND synced_at > $1
			UNION
			SELECT verse_key FROM word_baru
			UNION
			-- Transliterasi dan arti kata tidak menyimpan verse_key sendiri,
			-- hanya word_id. Ditautkan lewat word_baru (kata yang berubah),
			-- karena transliterasi biasanya ikut berubah bersama katanya.
			SELECT w.verse_key
			FROM qf_raw.record t
			JOIN word_baru w ON w.word_id = (t.data->>'word_id')::bigint
			WHERE t.record_type IN ('word_by_word_transliterations', 'word_by_word_translations')
			  AND t.synced_at > $1
			UNION
			-- Halaman mushaf yang berubah memengaruhi SELURUH ayat dalam
			-- rentangnya, karena page_number dihitung dari sana.
			SELECT v.data->>'verse_key'
			FROM qf_raw.record p
			JOIN qf_raw.record v
			  ON v.record_type = 'verse'
			 AND (v.data->>'id')::bigint BETWEEN (p.data->>'first_verse_id')::bigint
			                                AND (p.data->>'last_verse_id')::bigint
			WHERE p.record_type = 'mushaf_page' AND p.synced_at > $1
		)
		SELECT verse_key FROM ayat_baru WHERE verse_key IS NOT NULL
	`, since)
	if err != nil {
		return nil, fmt.Errorf("kumpulkan ayat berubah: %w", err)
	}
	defer rows.Close()

	out := make(map[string]struct{})
	for rows.Next() {
		var k string
		if err := rows.Scan(&k); err != nil {
			return nil, fmt.Errorf("pindai ayat berubah: %w", err)
		}
		out[k] = struct{}{}
	}

	return out, rows.Err()
}
