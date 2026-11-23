package build

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
)

// surahRow adalah bentuk antara saat membaca quran_core chapter.
type surahRow struct {
	ID          int
	NameArabic  string
	NameSimple  string
	NameComplex *string
	Revelation  *string
	RevOrder    *int
	Bismillah   bool
	VersesCount int
}

// buildSurahsStep memutuskan apakah surah perlu dibangun ulang.
//
// Daftar surah hanya 114 baris dan tidak pernah bergantung pada ayat, jadi
// delta-nya sederhana: cukup periksa apakah ada record chapter yang berubah
// sejak watermark. Kalau tidak ada, lewati sepenuhnya.
func (b *Builder) buildSurahsStep(ctx context.Context, tx pgx.Tx, wm map[string]time.Time) (int, error) {
	since, sudah := wm["quran_core:1"]
	// Belum pernah dibangun, atau quran.surahs kosong: bangun penuh.
	if !sudah {
		return b.buildSurahs(ctx, tx)
	}

	var adaBaru bool
	if err := tx.QueryRow(ctx, `
		SELECT EXISTS (
			SELECT 1 FROM qf_raw.record
			WHERE resource_group = 'quran_core' AND resource_id = '1'
			  AND record_type = 'chapter' AND synced_at > $1
		)
	`, since).Scan(&adaBaru); err != nil {
		return 0, fmt.Errorf("periksa perubahan chapter: %w", err)
	}
	if !adaBaru {
		// Tidak berubah: kembalikan jumlah yang sudah ada, bukan 0, supaya
		// ringkasan build tetap menunjukkan keadaan sebenarnya.
		var n int
		if err := tx.QueryRow(ctx, `SELECT count(*) FROM quran.surahs`).Scan(&n); err != nil {
			return 0, fmt.Errorf("hitung surah: %w", err)
		}
		return n, nil
	}

	return b.buildSurahs(ctx, tx)
}

// buildSurahs merakit quran.surahs dari quran_core:1 record_type=chapter.
//
// start_page dan end_page TIDAK diambil dari sini — keduanya dihitung dari
// quran.verses setelah ayat selesai dibangun, karena hanya itu sumber yang
// konsisten. Lihat fillSurahPages.
func (b *Builder) buildSurahs(ctx context.Context, tx pgx.Tx) (int, error) {
	rows, err := tx.Query(ctx, `
		SELECT (data->>'chapter_number')::int,
		       COALESCE(data->>'name_arabic', ''),
		       COALESCE(data->>'name_simple', ''),
		       NULLIF(data->>'name_complex', ''),
		       NULLIF(data->>'revelation_place', ''),
		       NULLIF(data->>'revelation_order', '')::int,
		       COALESCE((data->>'bismillah_pre')::boolean, false),
		       COALESCE((data->>'verses_count')::int, 0)
		FROM qf_raw.record
		WHERE resource_group = 'quran_core'
		  AND resource_id = '1'
		  AND record_type = 'chapter'
		ORDER BY (data->>'chapter_number')::int
	`)
	if err != nil {
		return 0, fmt.Errorf("baca chapter: %w", err)
	}

	surahs, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (surahRow, error) {
		var s surahRow
		err := r.Scan(&s.ID, &s.NameArabic, &s.NameSimple, &s.NameComplex,
			&s.Revelation, &s.RevOrder, &s.Bismillah, &s.VersesCount)
		return s, err
	})
	if err != nil {
		return 0, fmt.Errorf("pindai chapter: %w", err)
	}

	if len(surahs) != 114 {
		return 0, fmt.Errorf("chapter yang terbaca %d, mau 114", len(surahs))
	}

	// Nama terjemahan dari API publik. Kalau pengambilnya tidak tersedia,
	// kolomnya dibiarkan NULL — jangan mengarang nilai.
	var nameEn, nameID map[int]string
	if b.names != nil {
		nameEn, err = b.names.TranslatedNames(ctx, "en")
		if err != nil {
			return 0, fmt.Errorf("ambil name_en: %w", err)
		}
		nameID, err = b.names.TranslatedNames(ctx, "id")
		if err != nil {
			return 0, fmt.Errorf("ambil name_id: %w", err)
		}

		// Cek kelengkapan: nama yang hilang akan tampil kosong di aplikasi,
		// dan itu kegagalan diam yang sulit dilacak nanti.
		for _, s := range surahs {
			if nameEn[s.ID] == "" || nameID[s.ID] == "" {
				return 0, fmt.Errorf("nama terjemahan surah %d tidak lengkap (en=%q id=%q)",
					s.ID, nameEn[s.ID], nameID[s.ID])
			}
		}
	}

	// Rebuild penuh: isi lama dihapus dulu supaya surah yang hilang dari QF
	// tidak tertinggal sebagai baris yatim.
	if _, err := tx.Exec(ctx, `DELETE FROM quran.surahs`); err != nil {
		return 0, fmt.Errorf("kosongkan surahs: %w", err)
	}

	now := time.Now()
	batch := &pgx.Batch{}
	for _, s := range surahs {
		var en, id *string
		if nameEn != nil {
			v := nameEn[s.ID]
			en = &v
		}
		if nameID != nil {
			v := nameID[s.ID]
			id = &v
		}

		batch.Queue(`
			INSERT INTO quran.surahs (
				id, name_arabic, name_simple, name_complex, name_en, name_id,
				revelation_place, revelation_order, bismillah_pre, verses_count, synced_at
			) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11)
		`, s.ID, s.NameArabic, s.NameSimple, s.NameComplex, en, id,
			s.Revelation, s.RevOrder, s.Bismillah, s.VersesCount, now)
	}

	br := tx.SendBatch(ctx, batch)
	for range surahs {
		if _, err := br.Exec(); err != nil {
			_ = br.Close()
			return 0, fmt.Errorf("sisip surah: %w", err)
		}
	}
	if err := br.Close(); err != nil {
		return 0, fmt.Errorf("tutup batch surah: %w", err)
	}

	return len(surahs), nil
}

// fillSurahPages menghitung start_page/end_page setiap surah dari halaman ayat
// pertamanya dan terakhirnya.
//
// Dipanggil setelah ayat dibangun. Ini yang membuat end_page dijamin sama
// dengan halaman ayat terakhir — invarian yang diuji di Gerbang 5.
func fillSurahPages(ctx context.Context, tx pgx.Tx) error {
	_, err := tx.Exec(ctx, `
		UPDATE quran.surahs s
		SET start_page = agg.min_page,
		    end_page   = agg.max_page
		FROM (
			SELECT surah_id, min(page_number) AS min_page, max(page_number) AS max_page
			FROM quran.verses
			WHERE page_number IS NOT NULL
			GROUP BY surah_id
		) agg
		WHERE agg.surah_id = s.id
	`)
	if err != nil {
		return fmt.Errorf("isi halaman surah: %w", err)
	}

	return nil
}
