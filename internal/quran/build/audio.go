package build

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
)

// audioUpsertSQL merakit baris quran.surah_audio_timings.
//
//	$1 = waktu build
//	$2 = audio_recitation_id (nil = semua qari)
//	$3 = chapter_id (nil = semua surah)
//
// Satu baris per (qari, surah): URL berkas audio dari chapter_audio_file, dan
// verse_timings dirakit dari audio_segment dalam bentuk yang sama seperti
// public.surah_audio_timings sekarang:
// [{verseKey, timestampFrom, timestampTo}, ...].
//
// Pemetaan qari memakai public.reciters.qf_chapter_recitation_id, BUKAN
// menyamakan ID. Untuk tujuh qari sekarang ID-nya kebetulan sama, tapi itu
// kebetulan yang tidak boleh diandalkan — kalau QF menambah qari di awal
// daftar, semua audio akan menempel ke qari yang salah tanpa error.
const audioUpsertSQL = `
WITH berkas AS (
	-- Satu berkas audio per (recitation, surah).
	--
	-- jsonb_typeof dipakai untuk membuang record yang field-nya berisi JSON
	-- null. QF mengirim setidaknya satu record seperti itu:
	--
	--     {"file_name": "Dua.mp3", "audio_url": null, "chapter_id": null, ...}
	--
	-- Record itu tidak bisa dipetakan ke surah mana pun. Tanpa penyaringan ini
	-- cast menghasilkan SQL NULL, INSERT gagal karena surah_id NOT NULL, dan
	-- seluruh build audio — ratusan baris yang sah — ikut batal hanya karena
	-- satu baris sampah.
	--
	-- DISTINCT ON menutup data QF yang menduplikasi satu surah. Recitation 11
	-- punya sembilan record chapter 9 dengan URL yang sama; tanpa ini ON
	-- CONFLICT melihat baris yang sama dua kali dan seluruh build batal
	-- ("cannot affect row a second time"). URL terpendek dipilih supaya varian
	-- bergaris miring ganda tidak menang.
	SELECT DISTINCT ON (recitation_id, surah_id)
	       recitation_id, surah_id, audio_url, duration_ms
	FROM (
		SELECT (data->>'audio_recitation_id')::int      AS recitation_id,
		       (data->>'chapter_id')::int               AS surah_id,
		       data->>'audio_url'                       AS audio_url,
		       COALESCE((data->>'duration_ms')::int, 0) AS duration_ms
		FROM qf_raw.record
		WHERE resource_group = 'chapter_recitations'
		  AND record_type = 'chapter_audio_file'
		  AND jsonb_typeof(data->'audio_recitation_id') = 'number'
		  AND jsonb_typeof(data->'chapter_id') = 'number'
		  AND ($2::int IS NULL OR (data->>'audio_recitation_id')::int = $2::int)
		  AND ($3::int IS NULL OR (data->>'chapter_id')::int = $3::int)
	) f
	ORDER BY recitation_id, surah_id, length(audio_url), audio_url
),
segmen AS (
	-- DISTINCT ON dengan alasan yang sama: record audio_segment dari surah
	-- yang diduplikasi ikut berlipat. Duplikat punya verse_key dan timestamp
	-- identik, jadi pasangan itulah kuncinya — bukan verse_number, yang bisa
	-- saja tidak ada di record tertentu.
	SELECT recitation_id, surah_id,
	       jsonb_agg(jsonb_build_object(
	           'verseKey',      verse_key,
	           'timestampFrom', timestamp_from,
	           'timestampTo',   timestamp_to,
	           'segments',      segments
	       ) ORDER BY verse_number) AS verse_timings
	FROM (
		SELECT DISTINCT ON (recitation_id, surah_id, verse_key, timestamp_from, timestamp_to)
		       recitation_id, surah_id, verse_number, verse_key,
		       timestamp_from, timestamp_to, segments
		FROM (
			SELECT (data->>'audio_recitation_id')::int AS recitation_id,
			       (data->>'chapter_id')::int          AS surah_id,
			       (data->>'verse_number')::int        AS verse_number,
			       data->>'verse_key'                  AS verse_key,
			       COALESCE((data->>'timestamp_from')::int, 0) AS timestamp_from,
			       COALESCE((data->>'timestamp_to')::int, 0)   AS timestamp_to,
			       COALESCE(data->'segments', '[]'::jsonb)     AS segments
			FROM qf_raw.record
			WHERE resource_group = 'chapter_recitations'
			  AND record_type = 'audio_segment'
			  AND jsonb_typeof(data->'audio_recitation_id') = 'number'
			  AND jsonb_typeof(data->'chapter_id') = 'number'
			  AND ($2::int IS NULL OR (data->>'audio_recitation_id')::int = $2::int)
			  AND ($3::int IS NULL OR (data->>'chapter_id')::int = $3::int)
		) s
		ORDER BY recitation_id, surah_id, verse_key, timestamp_from, timestamp_to
	) d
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
ON CONFLICT (reciter_id, surah_id) DO UPDATE SET
	audio_url     = EXCLUDED.audio_url,
	duration_ms   = EXCLUDED.duration_ms,
	verse_timings = EXCLUDED.verse_timings,
	synced_at     = EXCLUDED.synced_at
`

// buildAudioStep memilih antara build penuh dan delta.
//
// Audio adalah langkah termahal (29 dari 31 detik pada build penuh) karena
// mengagregasi 43.652 audio_segment. Delta di sini yang paling berdampak:
// perubahan pada terjemahan tidak akan menyentuhnya sama sekali.
//
// Delta memakai pasangan (audio_recitation_id, chapter_id) yang record-nya
// berubah, bukan verse_key — audio tidak dibangun per ayat.
func (b *Builder) buildAudioStep(ctx context.Context, tx pgx.Tx, wm map[string]time.Time, startedAt time.Time) (int, error) {
	since, sudah := wm["chapter_recitations:*"]
	if !sudah {
		return b.buildAudioTimings(ctx, tx, startedAt)
	}

	// Pasangan qari/surah yang salah satu record-nya berubah.
	//
	// `data ? 'chapter_id'` hanya memeriksa KEY-nya ada, bukan nilainya terisi.
	// QF mengirim sebagian record dengan nilai JSON `null`:
	//
	//     {"audio_recitation_id": 12, "chapter_id": null}
	//
	// Cast `(data->>'chapter_id')::int` atas nilai itu menghasilkan SQL NULL,
	// dan rows.Scan ke int gagal dengan "cannot scan NULL into *int" — build
	// audio berhenti total hanya karena satu record dari 44.451. Baris seperti
	// ini tidak bisa dipasangkan ke surah mana pun, jadi disaring di SQL,
	// bukan di Go: menyaring di Go setelah scan tidak mungkin, karena
	// kegagalannya justru terjadi saat scan.
	rows, err := tx.Query(ctx, `
		SELECT DISTINCT (data->>'audio_recitation_id')::int, (data->>'chapter_id')::int
		FROM qf_raw.record
		WHERE resource_group = 'chapter_recitations'
		  AND record_type IN ('chapter_audio_file', 'audio_segment')
		  AND synced_at > $1
		  AND data ? 'audio_recitation_id' AND data ? 'chapter_id'
		  AND jsonb_typeof(data->'audio_recitation_id') = 'number'
		  AND jsonb_typeof(data->'chapter_id') = 'number'
	`, since)
	if err != nil {
		return 0, fmt.Errorf("kumpulkan audio berubah: %w", err)
	}

	type pasangan struct {
		recitation int
		surah      int
	}
	var ubah []pasangan
	for rows.Next() {
		var p pasangan
		if err := rows.Scan(&p.recitation, &p.surah); err != nil {
			rows.Close()
			return 0, fmt.Errorf("pindai audio berubah: %w", err)
		}
		ubah = append(ubah, p)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return 0, err
	}

	// Tidak ada perubahan audio: laporkan jumlah yang tersimpan.
	if len(ubah) == 0 {
		return countAudio(ctx, tx)
	}

	for _, p := range ubah {
		if _, err := tx.Exec(ctx, audioUpsertSQL, startedAt, p.recitation, p.surah); err != nil {
			return 0, fmt.Errorf("rakit audio %d/%d: %w", p.recitation, p.surah, err)
		}
	}

	return countAudio(ctx, tx)
}

// countAudio mengembalikan jumlah baris audio sekarang.
func countAudio(ctx context.Context, tx pgx.Tx) (int, error) {
	var n int
	if err := tx.QueryRow(ctx, `SELECT count(*) FROM quran.surah_audio_timings`).Scan(&n); err != nil {
		return 0, fmt.Errorf("hitung audio: %w", err)
	}

	return n, nil
}

// buildAudioTimings merakit seluruh audio. Jalur bootstrap.
func (b *Builder) buildAudioTimings(ctx context.Context, tx pgx.Tx, startedAt time.Time) (int, error) {
	if _, err := tx.Exec(ctx, `DELETE FROM quran.surah_audio_timings`); err != nil {
		return 0, fmt.Errorf("kosongkan audio timings: %w", err)
	}

	tag, err := tx.Exec(ctx, audioUpsertSQL, startedAt, nil, nil)
	if err != nil {
		return 0, fmt.Errorf("rakit audio timings: %w", err)
	}

	n := int(tag.RowsAffected())

	// Satu qari x 114 surah. Jumlah qari mengikuti pemetaan di public.reciters,
	// bukan angka tetap: menambah qari berarti menambah baris yang diharapkan.
	// Selisihnya adalah kegagalan diam yang mudah terlewat, karena aplikasi
	// hanya akan menampilkan pemutar audio tanpa hasil.
	var terpetakan int
	if err := tx.QueryRow(ctx, `SELECT count(*) FROM public.reciters WHERE qf_chapter_recitation_id IS NOT NULL`).Scan(&terpetakan); err != nil {
		return 0, fmt.Errorf("hitung qari terpetakan: %w", err)
	}

	expected := terpetakan * 114
	if n != expected {
		return 0, fmt.Errorf("audio timings yang dirakit %d, mau %d "+
			"(%d qari x 114 surah)", n, expected, terpetakan)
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
