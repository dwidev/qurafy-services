package build_test

import (
	"context"
	"testing"

	"qurafy-services/internal/quran/build"
)

// QF mengirim sebagian record audio dengan field berisi JSON null, bukan
// menghilangkan key-nya:
//
//	{"file_name": "Dua.mp3", "audio_url": null, "chapter_id": null,
//	 "audio_recitation_id": 3, "record_type": "chapter_audio_file", ...}
//
// Record seperti itu tidak bisa dipetakan ke surah mana pun. Sebelum
// diperbaiki, satu record saja membuat build audio gagal total dengan
// "cannot scan NULL into *int" — 798 baris yang sah ikut batal.
//
// Dua jalur diuji karena keduanya memakai query berbeda di audio.go:
// delta (memakai watermark) dan penuh (watermark dihapus).
func TestBuildIgnoresAudioRecordsWithNullChapter(t *testing.T) {
	cases := []struct {
		name string
		// full menjalankan build penuh dengan menghapus watermark lebih dulu.
		full bool
	}{
		{name: "jalur delta", full: false},
		{name: "jalur penuh", full: true},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			pool := poolTest(t)
			ctx := context.Background()

			// Record disisipkan DAN di-commit: build memakai koneksi lain, jadi
			// data di dalam transaksi yang belum commit tidak akan terlihat.
			// Dihapus kembali lewat t.Cleanup supaya database tidak ditinggalkan
			// berisi data palsu, termasuk kalau test gagal di tengah.
			_, err := pool.Exec(ctx, `
				INSERT INTO qf_raw.record (resource_group, resource_id, record_type, record_key, data, synced_at)
				VALUES (
					'chapter_recitations',
					'*',
					'chapter_audio_file',
					'test-null-chapter',
					'{"audio_recitation_id": 3, "chapter_id": null, "audio_url": null,
					  "file_name": "Dua.mp3", "duration_ms": null}'::jsonb,
					now()
				)
				ON CONFLICT (resource_group, resource_id, record_type, record_key) DO UPDATE
				SET data = EXCLUDED.data, synced_at = EXCLUDED.synced_at
			`)
			if err != nil {
				t.Fatalf("sisip record null: %v", err)
			}
			t.Cleanup(func() {
				_, _ = pool.Exec(context.Background(), `
					DELETE FROM qf_raw.record WHERE record_key = 'test-null-chapter'
				`)
			})

			if c.full {
				// Watermark dihapus supaya build berjalan penuh. Disimpan lebih
				// dulu agar bisa dikembalikan apa pun hasilnya.
				_, err := pool.Exec(ctx, `DELETE FROM quran.build_watermark`)
				if err != nil {
					t.Fatalf("hapus watermark: %v", err)
				}
			}

			b := build.New(pool, namesFake(), testLogger())
			res, err := b.Run(ctx)
			if err != nil {
				t.Fatalf("build gagal hanya karena satu record audio ber-chapter null: %v", err)
			}

			// Pada jalur penuh seluruh audio dirakit ulang, jadi hasil langkah
			// audio harus lengkap sesuai jumlah qari terpetakan. Pada jalur
			// delta hanya pasangan qari/surah yang berubah yang dirakit, tapi
			// tabel akhirnya tetap harus lengkap.
			wantAudio := expectedAudioRows(t, pool)
			if c.full && res.AudioTimings != wantAudio {
				t.Errorf("audio dirakit = %d, mau %d", res.AudioTimings, wantAudio)
			}

			var total int
			if err := pool.QueryRow(ctx, `SELECT count(*) FROM quran.surah_audio_timings`).Scan(&total); err != nil {
				t.Fatalf("hitung audio: %v", err)
			}
			if total != wantAudio {
				t.Errorf("audio tersimpan = %d, mau %d", total, wantAudio)
			}
		})
	}
}
