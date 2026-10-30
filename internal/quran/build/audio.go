package build

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
)

// buildAudioTimings merakit quran.surah_audio_timings dari chapter_recitations.
//
// Satu baris per (qari, surah): URL berkas audio dari chapter_audio_file, dan
// verse_timings dirakit dari audio_segment dalam bentuk yang sama seperti
// public.surah_audio_timings sekarang: [{verseKey, timestampFrom, timestampTo}, ...].
//
// Pemetaan qari memakai public.reciters.qf_chapter_recitation_id, BUKAN
// menyamakan ID. Untuk tujuh qari sekarang ID-nya kebetulan sama, tapi itu
// kebetulan yang tidak boleh diandalkan — kalau QF menambah qari di awal
// daftar, semua audio akan menempel ke qari yang salah tanpa error.
func (b *Builder) buildAudioTimings(ctx context.Context, tx pgx.Tx) (int, error) {
	if _, err := tx.Exec(ctx, `DELETE FROM quran.surah_audio_timings`); err != nil {
		return 0, fmt.Errorf("kosongkan audio timings: %w", err)
	}

	tag, err := tx.Exec(ctx, `
		WITH berkas AS (
			-- Satu berkas audio per (recitation, surah).
			SELECT (data->>'audio_recitation_id')::int           AS recitation_id,
			       (data->>'chapter_id')::int                    AS surah_id,
			       data->>'audio_url'                            AS audio_url,
			       COALESCE((data->>'duration_ms')::int, 0)      AS duration_ms
			FROM qf_raw.record
			WHERE resource_group = 'chapter_recitations'
			  AND record_type = 'chapter_audio_file'
		),
		segmen AS (
			SELECT (data->>'audio_recitation_id')::int AS recitation_id,
			       (data->>'chapter_id')::int          AS surah_id,
			       jsonb_agg(jsonb_build_object(
			           'verseKey',      data->>'verse_key',
			           'timestampFrom', COALESCE((data->>'timestamp_from')::int, 0),
			           'timestampTo',   COALESCE((data->>'timestamp_to')::int, 0)
			       ) ORDER BY (data->>'verse_number')::int) AS verse_timings
			FROM qf_raw.record
			WHERE resource_group = 'chapter_recitations'
			  AND record_type = 'audio_segment'
			GROUP BY 1, 2
		)
		INSERT INTO quran.surah_audio_timings (
			reciter_id, surah_id, audio_url, duration_ms, verse_timings, synced_at
		)
		SELECT r.id,
		       b.surah_id,
		       b.audio_url,
		       b.duration_ms,
		       COALESCE(s.verse_timings, '[]'::jsonb),
		       $1
		FROM berkas b
		JOIN public.reciters r ON r.qf_chapter_recitation_id = b.recitation_id
		LEFT JOIN segmen s ON s.recitation_id = b.recitation_id AND s.surah_id = b.surah_id
		WHERE b.surah_id BETWEEN 1 AND 114
	`, time.Now())
	if err != nil {
		return 0, fmt.Errorf("rakit audio timings: %w", err)
	}

	n := int(tag.RowsAffected())

	// Tujuh qari x 114 surah = 798. Lebih sedikit berarti pemetaan qari belum
	// lengkap — dan itu kegagalan diam yang mudah terlewat, karena aplikasi
	// hanya akan menampilkan pemutar audio tanpa hasil.
	if n != 798 {
		var terpetakan int
		_ = tx.QueryRow(ctx, `SELECT count(*) FROM public.reciters WHERE qf_chapter_recitation_id IS NOT NULL`).Scan(&terpetakan)
		return 0, fmt.Errorf("audio timings yang dirakit %d, mau 798 "+
			"(reciter dengan qf_chapter_recitation_id: %d, seharusnya 7)", n, terpetakan)
	}

	return n, nil
}

// ensureView membuat ulang quran.v_verses.
//
// Dikerjakan di akhir build, setelah semua tabel terisi, supaya tidak ada
// jendela waktu ketika view sudah ada tapi tabelnya masih kosong.
func (b *Builder) ensureView(ctx context.Context, tx pgx.Tx) error {
	_, err := tx.Exec(ctx, `
		CREATE OR REPLACE VIEW quran.v_verses AS
		SELECT v.id,
		       v.surah_id,
		       v.verse_number,
		       v.verse_key,
		       v.juz_number,
		       v.page_number,
		       v.text_uthmani,
		       v.text_uthmani_tajweed,
		       v.text_indopak,
		       v.text_imlaei,
		       tid.text AS translation_id,
		       ten.text AS translation_en,
		       v.transliteration,
		       v.words,
		       v.synced_at AS created_at
		FROM quran.verses v
		LEFT JOIN quran.translations tid ON tid.verse_key = v.verse_key AND tid.resource_id = 33
		LEFT JOIN quran.translations ten ON ten.verse_key = v.verse_key AND ten.resource_id = 20
	`)
	if err != nil {
		return fmt.Errorf("buat view v_verses: %w", err)
	}

	return nil
}
