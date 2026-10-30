package build

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
)

// Querier adalah bagian pgx yang dibutuhkan pembaca watermark dan pencari
// ayat berubah. Dipenuhi oleh pgx.Tx maupun *pgx.Conn, karena keduanya dipakai
// di tempat berbeda: watermark dibaca di luar transaksi, sedangkan penyimpanan
// terjadi di dalam transaksi langkah build.
type Querier interface {
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

// watermarkKey menyusun kunci peta watermark dari grup dan id resource.
func watermarkKey(group, id string) string {
	return group + ":" + id
}

// loadWatermarks membaca seluruh watermark yang tersimpan.
//
// Watermark mencatat kapan terakhir sebuah langkah build dimulai. Nilai inilah
// yang dibandingkan dengan qf_raw.record.synced_at untuk menentukan record mana
// yang perlu diproses ulang.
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
// ulang pada percobaan berikutnya. Tidak mungkin ada keadaan "watermark sudah
// maju tapi datanya tidak masuk".
//
// Mengapa startedAt (waktu MULAI), bukan waktu selesai:
//
//	09:00:00  build mulai            <- startedAt
//	09:00:05  sync menulis record X  <- synced_at
//	09:00:30  build selesai
//
// Kalau watermark diisi 09:00:30, record X yang masuk pukul 09:00:05 dianggap
// "sudah terpakai" padahal build mungkin membacanya sebelum X ada. X tidak
// akan pernah terproses — hilang selamanya. Dengan 09:00:00, X pasti ikut pada
// build berikutnya.
//
// Nilai tidak pernah diturunkan: kalau jam server mundur, watermark lama
// dipertahankan dan selisihnya dicatat sebagai peringatan. Tanpa peringatan,
// jam mundur akan tampak seperti "tidak ada perubahan" — kegagalan diam yang
// persis ingin dihindari.
func saveWatermark(ctx context.Context, tx pgx.Tx, group, id string, startedAt time.Time, rowCount int) error {
	var sebelumnya *time.Time
	err := tx.QueryRow(ctx, `
		SELECT last_built_at FROM quran.build_watermark
		WHERE resource_group = $1 AND resource_id = $2
	`, group, id).Scan(&sebelumnya)
	if err != nil && err != pgx.ErrNoRows {
		return fmt.Errorf("baca watermark lama %s:%s: %w", group, id, err)
	}

	// Jam mundur: nilai baru lebih kecil dari yang tersimpan. Watermark
	// dipertahankan supaya record yang sudah lewat tidak diproses ulang, tapi
	// peringatannya harus terlihat — ini bisa berarti ada record yang terlewat.
	if sebelumnya != nil && startedAt.Before(*sebelumnya) {
		if _, err := tx.Exec(ctx, `
			INSERT INTO quran.build_log (resource_group, resource_id, row_count, duration_ms, error)
			VALUES ($1, $2, 0, 0, $3)
		`, group, id, fmt.Sprintf(
			"watermark tidak dimundurkan: build mulai %s, tersimpan %s. "+
				"Record qf_raw dengan synced_at di antara keduanya mungkin terlewat; "+
				"hapus baris watermark untuk memaksa build penuh",
			startedAt.UTC().Format(time.RFC3339), sebelumnya.UTC().Format(time.RFC3339))); err != nil {
			return fmt.Errorf("catat peringatan watermark: %w", err)
		}
		return nil
	}

	_, err = tx.Exec(ctx, `
		INSERT INTO quran.build_watermark (resource_group, resource_id, last_built_at, row_count)
		VALUES ($1, $2, $3, $4)
		ON CONFLICT (resource_group, resource_id) DO UPDATE
		SET last_built_at = EXCLUDED.last_built_at,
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
// PRINSIP: apa pun yang berubah di QF harus tertangkap. Karena itu setiap
// sumber di qf_raw yang ikut membentuk quran.verses dipetakan ke verse_key-nya:
//
//	verse                         -> verse_key langsung
//	word                          -> data->>'verse_key'
//	word_by_word_transliterations -> lewat word_id, dicari di record word
//	word_by_word_translations     -> lewat word_id, sama
//	mushaf_page                   -> seluruh ayat dalam rentang first..last_verse_id
//
// PENTING untuk transliterasi dan arti kata: relasi word_id -> verse_key
// dicari TANPA syarat "word-nya juga berubah". Asumsi bahwa keduanya selalu
// berubah bersamaan tidak boleh dipakai — kalau QF memperbaiki satu
// transliterasi saja, record word tidak tersentuh, dan dengan asumsi itu
// perubahannya akan terlewat. Didukung index qf_raw.record_word_id_idx supaya
// pencarian ini tidak memindai seluruh tabel.
func changedVerseKeys(ctx context.Context, q Querier, since time.Time) (map[string]struct{}, error) {
	rows, err := q.Query(ctx, `
		WITH kata_berubah AS (
			SELECT (data->>'id')::bigint AS word_id, data->>'verse_key' AS verse_key
			FROM qf_raw.record
			WHERE record_type = 'word' AND synced_at > $1
		),
		-- Kata yang transliterasi atau artinya berubah, meskipun record word-nya
		-- sendiri tidak berubah. Dicari lewat word_id, lalu verse_key diambil
		-- dari record word apa adanya (tanpa filter synced_at).
		kata_terdampak AS (
			SELECT w.data->>'verse_key' AS verse_key
			FROM (
				SELECT DISTINCT (data->>'word_id')::bigint AS word_id
				FROM qf_raw.record
				WHERE record_type IN ('word_by_word_transliterations', 'word_by_word_translations')
				  AND synced_at > $1
			) t
			JOIN qf_raw.record w
			  ON w.record_type = 'word'
			 AND (w.data->>'id')::bigint = t.word_id
		),
		ayat_baru AS (
			SELECT data->>'verse_key' AS verse_key
			FROM qf_raw.record
			WHERE record_type = 'verse' AND synced_at > $1
			UNION
			SELECT verse_key FROM kata_berubah
			UNION
			SELECT verse_key FROM kata_terdampak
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
