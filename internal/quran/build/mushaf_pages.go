package build

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
)

// mushafPagesUpsertSQL merakit quran.mushaf_pages dari qf_raw.record.
//
// Mengagregasi 83.665 kata (mushafs:2/mushaf_word) yang di-join dengan
// quran_core/word (teks bacaan) dan quran_core/verse (nomor ayat, juz),
// lalu dikelompokkan per (page_number, line_number) menjadi JSONB lines.
//
// Hasilnya: 604 baris siap saji, query runtime cukup SELECT WHERE page_number.
//
// Tiga jebakan data QF yang ditangani di sini:
//
//  1. position_in_line TIDAK bisa dipercaya untuk urutan. Di 6.259 dari 8.820
//     baris nilainya tidak berurutan 1..n (mis. halaman 3 baris 2: kata ke-10
//     justru bernilai 1). position_in_page konsisten sempurna — 0 dari 8.820
//     baris rusak — jadi urutan memakai kolom itu, dan positionInLine dihitung
//     ulang sebagai nomor urut 1..n per baris.
//
//  2. Teks per kata diambil dari text_imlaei — sumber yang sama dengan
//     quran.verses.words[].textImlaei, jadi reader mushaf dan reader ayat
//     menampilkan teks yang identik. Konsekuensinya ham_wasl tampil sebagai
//     "ا" (bukan "ٱ") dan sukunnya U+06E1; yang dirender mushaf tetap glyph
//     codeV1, jadi ini hanya affecting field text (fallback font biasa).
//
//     Untuk char_type_name='end' text_imlaei berisi angka Arab ("٦") — persis
//     yang dibutuhkan penanda nomor ayat, tanpa cabang tambahan.
//
//  3. textUthmaniTajweed diambil dari quran_core/word text_uthmani_tajweed —
//     sudah PER KATA dengan markup <rule class=ham_wasl>ٱ</rule> (tanpa kutip,
//     tanpa atribut rule; nama hukum ada di class). Bukan dari quran.verses,
//     yang cuma punya agregasi seluruh ayat. Skripnya Uthmani, beda dari text
//     yang Imlaei. Fallback ke text_imlaei kalau kata tak punya tajweed.
//
//  4. Arti per kata memakai sumber yang sama dengan quran.verses.words[].translation:
//     resource 59 (Inggris) dan 100 (Indonesia). Bedanya, di mushaf arti ini
//     menempel langsung di kata halaman, jadi mobile tidak perlu mencocokkan
//     kata mushaf dengan words[] ayat.
//
// $1 = waktu build (disimpan sebagai synced_at)
const mushafPagesUpsertSQL = `
WITH terjemahan_kata AS (
    -- Pivot arti per kata jadi satu baris per word_id, supaya join-nya satu
    -- hash join. Lookup per kata (lateral/subquery) juga lambat: planner salah
    -- menaksir filter qf_raw (3 kolom dianggap saling bebas) sehingga memilih
    -- nested loop untuk 83 ribu kata.
    SELECT (data->>'word_id')::bigint AS word_id,
           max(data->>'text') FILTER (WHERE resource_id = '59')  AS text_en,
           max(data->>'text') FILTER (WHERE resource_id = '100') AS text_id
    FROM qf_raw.record
    WHERE resource_group = 'word_by_word_translations'
      AND resource_id IN ('59', '100')
    GROUP BY 1
),
word_nodes AS (
    SELECT
        (mw.data->>'page_number')::smallint AS page_number,
        (mw.data->>'line_number')::smallint AS line_number,
        (mw.data->>'position_in_page')::int AS position_in_page,
        jsonb_build_object(
            'wordId',         (mw.data->>'word_id')::bigint,
            'codeV1',         mw.data->>'text',
            'text',           COALESCE(w.data->>'text_imlaei', mw.data->>'text'),
            'textUthmaniTajweed', COALESCE(w.data->>'text_uthmani_tajweed', w.data->>'text_imlaei'),
            'verseKey',       v.data->>'verse_key',
            'surahId',        (w.data->>'chapter_id')::smallint,
            'positionInVerse',(mw.data->>'position_in_verse')::smallint,
            'charType',       mw.data->>'char_type_name',
            'pageNumber',     (mw.data->>'page_number')::smallint,
            'lineNumber',     (mw.data->>'line_number')::smallint,
            'translation',    jsonb_build_object(
                'text',   COALESCE(tk.text_en, ''),
                'textId', COALESCE(tk.text_id, '')
            )
        ) || CASE
            WHEN mw.data->>'char_type_name' = 'end'
            THEN jsonb_build_object('ayahNumber', (v.data->>'verse_number')::smallint)
            ELSE '{}'::jsonb
        END AS word_obj,
        (w.data->>'chapter_id')::smallint     AS surah_id,
        (v.data->>'verse_number')::smallint   AS verse_number,
        (v.data->>'juz_number')::smallint     AS juz_number
    FROM qf_raw.record mw
    JOIN qf_raw.record w
      ON w.resource_group = 'quran_core'
     AND w.resource_id = '1'
     AND w.record_type = 'word'
     AND w.record_key = (mw.data->>'word_id')
    JOIN qf_raw.record v
      ON v.resource_group = 'quran_core'
     AND v.resource_id = '1'
     AND v.record_type = 'verse'
     AND v.record_key = (mw.data->>'verse_id')
    LEFT JOIN terjemahan_kata tk
      ON tk.word_id = (w.data->>'id')::bigint
    WHERE mw.resource_group = 'mushafs'
      AND mw.resource_id = '2'
      AND mw.record_type = 'mushaf_word'
),
numbered AS (
    SELECT
        page_number, line_number, surah_id, verse_number, juz_number,
        word_obj || jsonb_build_object(
            'positionInLine',
            row_number() OVER (
                PARTITION BY page_number, line_number
                ORDER BY position_in_page
            )
        ) AS word_obj,
        position_in_page
    FROM word_nodes
),
surah_bounds AS (
    SELECT page_number, surah_id,
        MIN(verse_number) AS start_verse,
        MAX(verse_number) AS end_verse,
        MIN(juz_number)   AS juz_number
    FROM numbered
    GROUP BY page_number, surah_id
),
page_surahs AS (
    SELECT sb.page_number,
        jsonb_agg(jsonb_build_object(
            'id',         s.id,
            'nameSimple', s.name_simple,
            'nameArabic', s.name_arabic,
            'nameId',     s.name_id,
            'startVerse', sb.start_verse,
            'endVerse',   sb.end_verse
        ) ORDER BY s.id ASC) AS surahs_on_page,
        MIN(sb.juz_number) AS juz_number
    FROM surah_bounds sb
    JOIN quran.surahs s ON s.id = sb.surah_id
    GROUP BY sb.page_number
),
lines_grouped AS (
    SELECT page_number, line_number,
        jsonb_build_object(
            'lineNumber', line_number,
            'words', jsonb_agg(word_obj ORDER BY position_in_page ASC)
        ) AS line_obj
    FROM numbered
    GROUP BY page_number, line_number
),
page_lines AS (
    SELECT page_number,
        jsonb_agg(line_obj ORDER BY line_number ASC) AS lines
    FROM lines_grouped
    GROUP BY page_number
)
INSERT INTO quran.mushaf_pages (page_number, juz_number, surahs_on_page, lines, synced_at)
SELECT
    pl.page_number,
    ps.juz_number,
    ps.surahs_on_page,
    pl.lines,
    $1 AS synced_at
FROM page_lines pl
JOIN page_surahs ps ON ps.page_number = pl.page_number
ON CONFLICT (page_number) DO UPDATE SET
    juz_number     = EXCLUDED.juz_number,
    surahs_on_page = EXCLUDED.surahs_on_page,
    lines          = EXCLUDED.lines,
    synced_at      = EXCLUDED.synced_at
`

// buildMushafPagesStep memutuskan apakah mushaf_pages perlu dibangun ulang.
//
// Mushaf pages bergantung pada mushafs:2/mushaf_word DAN quran_core/word +
// quran_core/verse. Karena itu delta sederhana: kalau ada record mushaf_word
// yang berubah sejak watermark, rebuild penuh. 604 baris JSONB selalu lebih
// cepat dibangun ulang sekaligus daripada mencari delta per halaman.
func (b *Builder) buildMushafPagesStep(ctx context.Context, tx pgx.Tx, wm map[string]time.Time, startedAt time.Time) (int, error) {
	since, sudah := wm["mushafs:2"]
	if !sudah {
		return b.buildMushafPages(ctx, tx, startedAt)
	}

	var adaBaru bool
	if err := tx.QueryRow(ctx, `
		SELECT EXISTS (
			SELECT 1 FROM qf_raw.record
			WHERE resource_group = 'mushafs'
			  AND resource_id = '2'
			  AND record_type = 'mushaf_word'
			  AND synced_at > $1
		)
	`, since).Scan(&adaBaru); err != nil {
		return 0, fmt.Errorf("periksa perubahan mushaf_word: %w", err)
	}
	if !adaBaru {
		var n int
		if err := tx.QueryRow(ctx, `SELECT count(*) FROM quran.mushaf_pages`).Scan(&n); err != nil {
			return 0, fmt.Errorf("hitung mushaf_pages: %w", err)
		}
		return n, nil
	}

	return b.buildMushafPages(ctx, tx, startedAt)
}

// buildMushafPages merakit seluruh 604 halaman dari qf_raw.record.
func (b *Builder) buildMushafPages(ctx context.Context, tx pgx.Tx, startedAt time.Time) (int, error) {
	// Planner salah menaksir filter qf_raw (resource_group/resource_id/
	// record_type dianggap saling bebas) sehingga memilih nested loop untuk
	// join arti kata: 83 ribu kata x 88 ribu terjemahan, build berjalan
	// belasan menit. Semua join di statement ini besar, hash join selalu lebih
	// baik. SET LOCAL hanya berlaku untuk transaksi langkah ini.
	if _, err := tx.Exec(ctx, `SET LOCAL enable_nestloop = off`); err != nil {
		return 0, fmt.Errorf("matikan nested loop: %w", err)
	}

	if _, err := tx.Exec(ctx, mushafPagesUpsertSQL, startedAt); err != nil {
		return 0, fmt.Errorf("build mushaf_pages: %w", err)
	}

	var n int
	if err := tx.QueryRow(ctx, `SELECT count(*) FROM quran.mushaf_pages`).Scan(&n); err != nil {
		return 0, fmt.Errorf("hitung mushaf_pages setelah build: %w", err)
	}

	return n, nil
}
