package build

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
)

// versesUpsertSQL merakit baris quran.verses dari qf_raw.
//
// Dipakai dua jalur dengan query yang sama:
//
//	$1 = waktu build (disimpan sebagai synced_at)
//	$2 = daftar verse_key (nil = build penuh, semua ayat diambil)
//
// Memakai satu query untuk keduanya disengaja. Kalau ada dua salinan SQL,
// cepat atau lambat keduanya akan berbeda dan hanya salah satunya diperbaiki.
//
// Semua penggabungan dilakukan di SQL, bukan di Go. Alasannya bukan gaya:
// menarik 77.429 kata ke memori lalu menyusunnya di Go berarti membangun
// struktur per ayat di heap untuk 6236 ayat, padahal PostgreSQL bisa
// mengagregasinya sambil mengalirkan hasil.
//
// id dihitung row_number() OVER (ORDER BY surah_id, verse_number). Ini bukan
// id QF: id ini harus sama 1..6236 dengan public.verses.id, karena seluruh
// query aplikasi memakai id global — misalnya group_relay_slots menghitung
// "ve.id - vs.id + 1" sebagai jumlah ayat terbaca. Kalau urutannya bergeser,
// angka progres kelompok jadi salah tanpa error apa pun.
//
// Dua catatan tentang isi kolom words:
//
//  1. char_type_name='end' adalah penanda nomor ayat (mis. "١"), bukan bagian
//     teks. Ikut disertakan berarti setiap ayat berakhiran angka Arab.
//
//  2. Content Sync QF tidak mengirim text_uthmani pada record_type='word'
//     (0 dari 77.429 record punya field itu), sehingga qpcUthmaniHafs keluar
//     null untuk semua kata dan teks per kata tampil kosong di aplikasi.
//     text_indopak dipakai sebagai gantinya: satu-satunya varian per kata yang
//     berharakat lengkap dan bentuk hurufnya paling dekat dengan Uthmani.
//     text_imlaei menghilangkan harakat, text_uthmani_tajweed masih bertanda
//     <rule> sehingga belum siap dirender.
const versesUpsertSQL = `
WITH kata AS (
	SELECT w.data->>'verse_key'       AS verse_key,
	       (w.data->>'position')::int AS pos,
	       (w.data->>'id')::bigint    AS word_id,
	       w.data->>'text_indopak'    AS text_kata
	FROM qf_raw.record w
	WHERE w.resource_group = 'quran_core'
	  AND w.resource_id = '1'
	  AND w.record_type = 'word'
	  AND w.data->>'char_type_name' = 'word'
),
teks AS (
	SELECT verse_key,
	       string_agg(text_indopak, ' ' ORDER BY pos) AS text_indopak,
	       string_agg(text_imlaei,  ' ' ORDER BY pos) AS text_imlaei,
	       string_agg(text_tajweed, ' ' ORDER BY pos) AS text_tajweed
	FROM (
		SELECT k.verse_key, k.pos,
		       w.data->>'text_indopak'         AS text_indopak,
		       w.data->>'text_imlaei'          AS text_imlaei,
		       w.data->>'text_uthmani_tajweed' AS text_tajweed
		FROM kata k
		JOIN qf_raw.record w
		  ON w.record_type = 'word' AND (w.data->>'id')::bigint = k.word_id
	) data_kata
	GROUP BY verse_key
),
translit AS (
	SELECT k.verse_key,
	       string_agg(t.data->>'text', ' ' ORDER BY k.pos) AS transliteration
	FROM kata k
	JOIN qf_raw.record t
	  ON t.resource_group = 'word_by_word_transliterations'
	 AND (t.data->>'word_id')::bigint = k.word_id
	GROUP BY k.verse_key
),
arti AS (
	-- Bentuk kolom words mengikuti public.verses apa adanya
	-- ({position, charTypeName, qpcUthmaniHafs, translation:{text}}), supaya
	-- aplikasi tidak perlu diubah. Arti diambil dari resource 59 (english) —
	-- sudah dicocokkan kata per kata dengan data lama.
	SELECT k.verse_key,
	       jsonb_agg(jsonb_build_object(
	           'position',       k.pos,
	           'charTypeName',   'word',
	           'qpcUthmaniHafs', k.text_kata,
	           'translation',    jsonb_build_object('text', COALESCE(a.data->>'text', ''))
	       ) ORDER BY k.pos) AS words
	FROM kata k
	LEFT JOIN qf_raw.record a
	  ON a.resource_group = 'word_by_word_translations'
	 AND a.resource_id = '59'
	 AND (a.data->>'word_id')::bigint = k.word_id
	GROUP BY k.verse_key
),
halaman AS (
	-- Satu ayat bisa muncul di lebih dari satu mushaf_page kalau terpotong
	-- antar halaman. min() memilih halaman AWAL ayat itu, sesuai konvensi
	-- mushaf cetak.
	SELECT vid, min(page_number) AS page_number FROM (
		SELECT (v.data->>'id')::bigint     AS vid,
		       (p.data->>'page_number')::int AS page_number
		FROM qf_raw.record p
		JOIN qf_raw.record v
		  ON v.record_type = 'verse'
		 AND (v.data->>'id')::bigint BETWEEN (p.data->>'first_verse_id')::bigint
		                                AND (p.data->>'last_verse_id')::bigint
		WHERE p.resource_group = 'mushafs'
		  AND p.resource_id = '2'
		  AND p.record_type = 'mushaf_page'
	) x
	GROUP BY vid
)
INSERT INTO quran.verses (
	id, surah_id, verse_number, verse_key, juz_number, page_number,
	text_uthmani, text_uthmani_tajweed, text_indopak, text_imlaei,
	transliteration, words, synced_at
)
SELECT v.urut::smallint,
       v.surah_id,
       v.verse_number,
       v.verse_key,
       v.juz_number,
       h.page_number,
       v.text_uthmani,
       t.text_tajweed,
       t.text_indopak,
       t.text_imlaei,
       tr.transliteration,
       COALESCE(ar.words, '[]'::jsonb),
       $1
FROM (
	-- row_number() HARUS dihitung atas SELURUH 6236 ayat, bukan hanya yang
	-- lolos filter $2. Kalau dihitung atas hasil filter, id-nya bergeser:
	-- build delta untuk 1:2 akan memberinya id=1 dan bentrok dengan 1:1.
	-- Karena itu filter diterapkan SETELAH nomor urut dihitung.
	SELECT * FROM (
		SELECT (data->>'chapter_id')::smallint   AS surah_id,
		       (data->>'verse_number')::smallint AS verse_number,
		       data->>'verse_key'                AS verse_key,
		       (data->>'juz_number')::smallint   AS juz_number,
		       data->>'text_uthmani'             AS text_uthmani,
		       (data->>'id')::bigint             AS qf_verse_id,
		       row_number() OVER (
		           ORDER BY (data->>'chapter_id')::smallint,
		                    (data->>'verse_number')::smallint
		       ) AS urut
		FROM qf_raw.record
		WHERE resource_group = 'quran_core'
		  AND resource_id = '1'
		  AND record_type = 'verse'
	) semua_ayat
	WHERE $2::text[] IS NULL OR verse_key = ANY($2::text[])
) v
LEFT JOIN teks    t  ON t.verse_key  = v.verse_key
LEFT JOIN translit tr ON tr.verse_key = v.verse_key
LEFT JOIN arti    ar ON ar.verse_key = v.verse_key
LEFT JOIN halaman h  ON h.vid        = v.qf_verse_id
ORDER BY v.surah_id, v.verse_number
-- Idempoten: build delta dan build penuh memakai query yang sama. ON CONFLICT
-- membuat jalur delta cukup mengirim daftar verse_key tanpa DELETE lebih dulu.
ON CONFLICT (id) DO UPDATE SET
	surah_id             = EXCLUDED.surah_id,
	verse_number         = EXCLUDED.verse_number,
	verse_key            = EXCLUDED.verse_key,
	juz_number           = EXCLUDED.juz_number,
	page_number          = EXCLUDED.page_number,
	text_uthmani         = EXCLUDED.text_uthmani,
	text_uthmani_tajweed = EXCLUDED.text_uthmani_tajweed,
	text_indopak         = EXCLUDED.text_indopak,
	text_imlaei          = EXCLUDED.text_imlaei,
	transliteration      = EXCLUDED.transliteration,
	words                = EXCLUDED.words,
	synced_at            = EXCLUDED.synced_at
`

// buildVersesStep memilih antara build penuh dan delta.
//
// changed bernilai nil berarti build penuh: bangun semuanya, itu jalur
// bootstrap. Selain itu hanya ayat yang sumbernya berubah yang disentuh.
func (b *Builder) buildVersesStep(
	ctx context.Context,
	tx pgx.Tx,
	wm map[string]time.Time,
	changed map[string]struct{},
	startedAt time.Time,
) (int, error) {
	if changed == nil {
		return b.buildVerses(ctx, tx, startedAt)
	}

	// Tidak ada ayat berubah. Tetap laporkan jumlah yang tersimpan supaya
	// ringkasan build tidak menyesatkan (0 bisa dibaca sebagai "data hilang").
	if len(changed) == 0 {
		return countVerses(ctx, tx)
	}

	keys := make([]string, 0, len(changed))
	for k := range changed {
		keys = append(keys, k)
	}

	if _, err := tx.Exec(ctx, versesUpsertSQL, startedAt, keys); err != nil {
		return 0, fmt.Errorf("rakit ayat (delta): %w", err)
	}

	// Halaman surah dihitung ulang: ayat yang berubah bisa berpindah halaman,
	// dan itu memengaruhi end_page surahnya.
	if err := fillSurahPages(ctx, tx); err != nil {
		return 0, err
	}

	// Kembalikan total, bukan jumlah yang diubah: kolom ini dibaca sebagai
	// "berapa ayat yang ada sekarang", dan angka kecil di sini akan terlihat
	// seperti kehilangan data.
	return countVerses(ctx, tx)
}

// buildVerses merakit seluruh quran.verses dari qf_raw. Jalur bootstrap.
func (b *Builder) buildVerses(ctx context.Context, tx pgx.Tx, startedAt time.Time) (int, error) {
	// Kosongkan dulu. CASCADE tidak dipakai: kalau ada yang bergantung pada
	// ayat, kita ingin tahu lewat error, bukan dihapus diam-diam.
	if _, err := tx.Exec(ctx, `DELETE FROM quran.verses`); err != nil {
		return 0, fmt.Errorf("kosongkan verses: %w", err)
	}

	tag, err := tx.Exec(ctx, versesUpsertSQL, startedAt, nil)
	if err != nil {
		return 0, fmt.Errorf("rakit ayat: %w", err)
	}

	n := int(tag.RowsAffected())
	if n != 6236 {
		return 0, fmt.Errorf("ayat yang dirakit %d, mau 6236", n)
	}

	// Halaman surah dihitung dari ayat yang baru saja masuk, bukan dari tabel
	// lain, supaya end_page dijamin sama dengan halaman ayat terakhirnya.
	if err := fillSurahPages(ctx, tx); err != nil {
		return 0, err
	}

	// Kelengkapan diperiksa agar join yang hilang tidak berakhir jadi data
	// kosong yang lolos ke aplikasi.
	var kosong int
	if err := tx.QueryRow(ctx, `
		SELECT count(*) FROM quran.verses
		WHERE text_uthmani = ''
		   OR page_number IS NULL
		   OR text_indopak IS NULL
		   OR transliteration IS NULL
		   OR jsonb_array_length(words) = 0
	`).Scan(&kosong); err != nil {
		return 0, fmt.Errorf("periksa kelengkapan ayat: %w", err)
	}
	if kosong > 0 {
		return 0, fmt.Errorf("%d ayat kehilangan teks, halaman, atau kata", kosong)
	}

	return n, nil
}

// countVerses mengembalikan jumlah ayat yang tersimpan sekarang.
func countVerses(ctx context.Context, tx pgx.Tx) (int, error) {
	var n int
	if err := tx.QueryRow(ctx, `SELECT count(*) FROM quran.verses`).Scan(&n); err != nil {
		return 0, fmt.Errorf("hitung ayat: %w", err)
	}

	return n, nil
}
