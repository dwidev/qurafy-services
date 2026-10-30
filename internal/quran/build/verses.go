package build

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
)

// buildVerses merakit quran.verses dari quran_core:1 (ayat + kata),
// mushafs:2 (halaman), dan dua resource kata (transliterasi + arti).
//
// Semua penggabungan dilakukan di SQL, bukan di Go. Alasannya bukan gaya:
// menarik 77.429 kata ke memori lalu menyusunnya di Go berarti membangun
// struktur per ayat di heap untuk 6236 ayat, padahal PostgreSQL bisa
// mengagregasinya sambil mengalirkan hasil. Ini juga menjaga agar seluruh
// langkah tetap dalam satu transaksi.
//
// id dihitung row_number() OVER (ORDER BY surah_id, verse_number). Ini bukan
// id QF: id ini harus sama 1..6236 dengan public.verses.id, karena seluruh
// query aplikasi memakai id global — misalnya group_relay_slots menghitung
// "ve.id - vs.id + 1" sebagai jumlah ayat terbaca. Kalau urutannya bergeser,
// angka progres kelompok jadi salah tanpa error apa pun.
func (b *Builder) buildVerses(ctx context.Context, tx pgx.Tx) (int, error) {
	// Kosongkan dulu. CASCADE tidak dipakai: kalau ada yang bergantung pada
	// ayat, kita ingin tahu lewat error, bukan dihapus diam-diam.
	if _, err := tx.Exec(ctx, `DELETE FROM quran.verses`); err != nil {
		return 0, fmt.Errorf("kosongkan verses: %w", err)
	}

	tag, err := tx.Exec(ctx, `
		WITH kata AS (
			SELECT w.data->>'verse_key'          AS verse_key,
			       (w.data->>'position')::int    AS pos,
			       (w.data->>'id')::bigint       AS word_id,
			       w.data->>'text_uthmani'       AS text_uthmani
			FROM qf_raw.record w
			WHERE w.resource_group = 'quran_core'
			  AND w.resource_id = '1'
			  AND w.record_type = 'word'
			  -- char_type_name='end' adalah penanda nomor ayat (mis. "١"), bukan
			  -- bagian teks. Ikut disertakan berarti setiap ayat berakhiran
			  -- angka Arab, yang tidak terjadi di public.verses.
			  AND w.data->>'char_type_name' = 'word'
		),
		teks AS (
			SELECT verse_key,
			       string_agg(data_kata.text_indopak,  ' ' ORDER BY pos) AS text_indopak,
			       string_agg(data_kata.text_imlaei,   ' ' ORDER BY pos) AS text_imlaei,
			       string_agg(data_kata.text_tajweed,  ' ' ORDER BY pos) AS text_tajweed
			FROM (
				SELECT k.verse_key, k.pos,
				       w.data->>'text_indopak'        AS text_indopak,
				       w.data->>'text_imlaei'         AS text_imlaei,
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
			-- ({position, charTypeName, qpcUthmaniHafs, translation:{text}}),
			-- supaya aplikasi tidak perlu diubah. Arti diambil dari resource 59
			-- (english) — sudah dicocokkan kata per kata dengan data lama.
			SELECT k.verse_key,
			       jsonb_agg(jsonb_build_object(
			           'position',         k.pos,
			           'charTypeName',     'word',
			           'qpcUthmaniHafs',   k.text_uthmani,
			           'translation',      jsonb_build_object('text', COALESCE(a.data->>'text', ''))
			       ) ORDER BY k.pos) AS words
			FROM kata k
			LEFT JOIN qf_raw.record a
			  ON a.resource_group = 'word_by_word_translations'
			 AND a.resource_id = '59'
			 AND (a.data->>'word_id')::bigint = k.word_id
			GROUP BY k.verse_key
		),
		halaman AS (
			-- Satu ayat bisa muncul di lebih dari satu mushaf_page kalau
			-- terpotong antar halaman. min() memilih halaman AWAL ayat itu,
			-- sesuai konvensi mushaf cetak.
			SELECT vid, min(page_number) AS page_number FROM (
				SELECT (v.data->>'id')::bigint AS vid,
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
		SELECT (row_number() OVER (ORDER BY v.surah_id, v.verse_number))::smallint,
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
			SELECT (data->>'chapter_id')::smallint   AS surah_id,
			       (data->>'verse_number')::smallint AS verse_number,
			       data->>'verse_key'                AS verse_key,
			       (data->>'juz_number')::smallint   AS juz_number,
			       data->>'text_uthmani'             AS text_uthmani,
			       (data->>'id')::bigint             AS qf_verse_id
			FROM qf_raw.record
			WHERE resource_group = 'quran_core'
			  AND resource_id = '1'
			  AND record_type = 'verse'
		) v
		LEFT JOIN teks    t  ON t.verse_key  = v.verse_key
		LEFT JOIN translit tr ON tr.verse_key = v.verse_key
		LEFT JOIN arti    ar ON ar.verse_key = v.verse_key
		LEFT JOIN halaman h  ON h.vid       = v.qf_verse_id
	`, time.Now())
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
