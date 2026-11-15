package build_test

import (
	"context"
	"testing"

	"qurafy-services/internal/quran/build"
)

// QF menduplikasi record audio untuk sebagian qari: recitation 11 punya
// sembilan chapter_audio_file untuk surah 9 dengan URL yang sama. Tanpa dedupe,
// INSERT ... ON CONFLICT melihat baris yang sama dua kali dan seluruh build
// batal dengan "cannot affect row a second time".
//
// Test ini menyalin satu berkas dan satu segmen yang sudah ada, lalu memastikan
// build tetap menghasilkan tepat satu baris per (qari, surah) tanpa verseKey
// ganda di verse_timings.
func TestBuildDeduplicatesDuplicateAudioRecords(t *testing.T) {
	pool := poolTest(t)
	ctx := context.Background()

	var recitationID, surahID int
	err := pool.QueryRow(ctx, `
		SELECT (f.data->>'audio_recitation_id')::int, (f.data->>'chapter_id')::int
		FROM qf_raw.record f
		WHERE f.resource_group = 'chapter_recitations'
		  AND f.record_type = 'chapter_audio_file'
		  AND jsonb_typeof(f.data->'audio_recitation_id') = 'number'
		  AND jsonb_typeof(f.data->'chapter_id') = 'number'
		  AND (f.data->>'chapter_id')::int BETWEEN 1 AND 114
		  AND EXISTS (
		      SELECT 1 FROM qf_raw.record seg
		      WHERE seg.resource_group = 'chapter_recitations'
		        AND seg.record_type = 'audio_segment'
		        AND (seg.data->>'audio_recitation_id')::int = (f.data->>'audio_recitation_id')::int
		        AND (seg.data->>'chapter_id')::int = (f.data->>'chapter_id')::int
		  )
		ORDER BY 1, 2
		LIMIT 1
	`).Scan(&recitationID, &surahID)
	if err != nil {
		t.Fatalf("cari pasangan qari/surah: %v", err)
	}

	_, err = pool.Exec(ctx, `
		INSERT INTO qf_raw.record (resource_group, resource_id, record_type, record_key, data, synced_at)
		SELECT resource_group, resource_id, record_type, 'test-dup-file', data, now()
		FROM qf_raw.record
		WHERE resource_group = 'chapter_recitations'
		  AND record_type = 'chapter_audio_file'
		  AND (data->>'audio_recitation_id')::int = $1
		  AND (data->>'chapter_id')::int = $2
		LIMIT 1
		ON CONFLICT (resource_group, resource_id, record_type, record_key) DO UPDATE
		SET data = EXCLUDED.data, synced_at = EXCLUDED.synced_at
	`, recitationID, surahID)
	if err != nil {
		t.Fatalf("sisip berkas duplikat: %v", err)
	}

	_, err = pool.Exec(ctx, `
		INSERT INTO qf_raw.record (resource_group, resource_id, record_type, record_key, data, synced_at)
		SELECT resource_group, resource_id, record_type, 'test-dup-segment', data, now()
		FROM qf_raw.record
		WHERE resource_group = 'chapter_recitations'
		  AND record_type = 'audio_segment'
		  AND (data->>'audio_recitation_id')::int = $1
		  AND (data->>'chapter_id')::int = $2
		LIMIT 1
		ON CONFLICT (resource_group, resource_id, record_type, record_key) DO UPDATE
		SET data = EXCLUDED.data, synced_at = EXCLUDED.synced_at
	`, recitationID, surahID)
	if err != nil {
		t.Fatalf("sisip segmen duplikat: %v", err)
	}
	t.Cleanup(func() {
		_, _ = pool.Exec(context.Background(), `
			DELETE FROM qf_raw.record WHERE record_key IN ('test-dup-file', 'test-dup-segment')
		`)
	})

	b := build.New(pool, namesFake(), testLogger())
	if _, err := b.Run(ctx); err != nil {
		t.Fatalf("build gagal karena record audio duplikat: %v", err)
	}

	wantAudio := expectedAudioRows(t, pool)
	var total int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM quran.surah_audio_timings`).Scan(&total); err != nil {
		t.Fatalf("hitung audio: %v", err)
	}
	if total != wantAudio {
		t.Errorf("audio tersimpan = %d, mau %d (dedupe tidak boleh menghilangkan surah)", total, wantAudio)
	}

	var verseKeyGanda int
	err = pool.QueryRow(ctx, `
		SELECT COALESCE(sum(n - 1), 0)
		FROM (
			SELECT count(*) AS n
			FROM quran.surah_audio_timings t,
			     LATERAL jsonb_array_elements(t.verse_timings) e
			WHERE t.surah_id = $2
			  AND t.reciter_id = (
			      SELECT id FROM public.reciters WHERE qf_chapter_recitation_id = $1
			  )
			GROUP BY e->>'verseKey'
		) c
	`, recitationID, surahID).Scan(&verseKeyGanda)
	if err != nil {
		t.Fatalf("periksa verseKey ganda: %v", err)
	}
	if verseKeyGanda != 0 {
		t.Errorf("verseKey ganda di verse_timings = %d, mau 0", verseKeyGanda)
	}
}
