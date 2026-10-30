package build

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
)

// translationResource adalah metadata atribusi yang wajib tampil di UI.
//
// Resource 33 = Kemenag (Indonesia), 20 = Saheeh International (Inggris).
// Keduanya dipilih karena itu yang dipakai public.verses sekarang
// (translation_id dan translation_en), sehingga peralihan nanti tidak
// mengubah teks yang dilihat pengguna.
var translationResources = []struct {
	ID          int
	Name        string
	Language    string
	Author      string
	Attribution string
}{
	{33, "Kemenag", "id", "Kementerian Agama Republik Indonesia",
		"Terjemahan Kementerian Agama RI, Quran Foundation (resource 33)"},
	{20, "Saheeh International", "en", "Saheeh International",
		"Saheeh International, Quran Foundation (resource 20)"},
}

// translationsUpsertSQL merakit baris quran.translations dari qf_raw.
//
//	$1 = waktu build
//	$2 = daftar verse_key (nil = semua ayat)
//
// Penanda catatan kaki QF ("<sup foot_note=324246>1</sup>") dibuang dari kolom
// text dan isinya disimpan terstruktur di footnotes. Versi lama membuang
// foot_notes sama sekali, sehingga 825 ayat (Indonesia) dan 1613 ayat
// (Inggris) kehilangan catatan kaki tanpa jejak.
//
// PENTING — kenapa "<sup[^>]*>[^<]*</sup>" dan bukan "<sup[^>]*>.*?</sup>":
// PostgreSQL TIDAK punya lazy quantifier. Menulis ".*?" di sana tidak berarti
// "sesedikit mungkin"; tanda ? dibaca sebagai kuantifier opsional atas .*,
// sehingga polanya jadi greedy. Akibatnya penggantian menghapus dari <sup>
// PERTAMA sampai </sup> TERAKHIR — ikut membuang seluruh terjemahan di
// antaranya. Ini bukan teori: dengan pola lama, 311 ayat Inggris terpotong,
// mis. 10:106 dari 140 karakter menjadi "And do not invoke" (17 karakter).
// [^<]* berhenti tepat di batas tag, jadi hanya penandanya yang dibuang.
const translationsUpsertSQL = `
INSERT INTO quran.translations (resource_id, verse_key, text, footnotes, synced_at)
SELECT (data->>'resource_id')::int,
       data->>'verse_key',
       btrim(regexp_replace(data->>'text', '<sup[^>]*>[^<]*</sup>', '', 'g')),
       COALESCE(data->'foot_notes', '[]'::jsonb),
       $1
FROM qf_raw.record
WHERE resource_group = 'translations'
  AND record_type = 'translations'
  AND (data->>'resource_id')::int IN (33, 20)
  AND COALESCE(data->>'verse_key', '') <> ''
  AND ($2::text[] IS NULL OR data->>'verse_key' = ANY($2::text[]))
ON CONFLICT (resource_id, verse_key) DO UPDATE SET
	text      = EXCLUDED.text,
	footnotes = EXCLUDED.footnotes,
	synced_at = EXCLUDED.synced_at
`

// buildTranslationsStep memilih antara build penuh dan delta.
//
// Terjemahan bergantung pada verse_key yang sama dengan ayat: kalau tidak ada
// ayat yang berubah, terjemahannya juga tidak perlu disentuh. Namun resource
// terjemahan bisa berubah tanpa ayatnya berubah, jadi watermark-nya diperiksa
// sendiri, bukan hanya mengikuti daftar ayat.
func (b *Builder) buildTranslationsStep(
	ctx context.Context,
	tx pgx.Tx,
	wm map[string]time.Time,
	changed map[string]struct{},
	startedAt time.Time,
) (int, error) {
	if changed == nil {
		return b.buildTranslations(ctx, tx, startedAt)
	}

	// Ayat yang berubah dan record terjemahan yang berubah digabung.
	sinceTr, adaTr := wm["translations:33"]

	keys := make(map[string]struct{}, len(changed))
	for k := range changed {
		keys[k] = struct{}{}
	}

	if adaTr {
		rows, err := tx.Query(ctx, `
			SELECT DISTINCT data->>'verse_key'
			FROM qf_raw.record
			WHERE resource_group = 'translations'
			  AND (data->>'resource_id')::int IN (33, 20)
			  AND synced_at > $1
			  AND COALESCE(data->>'verse_key', '') <> ''
		`, sinceTr)
		if err != nil {
			return 0, fmt.Errorf("kumpulkan terjemahan berubah: %w", err)
		}
		for rows.Next() {
			var k string
			if err := rows.Scan(&k); err != nil {
				rows.Close()
				return 0, fmt.Errorf("pindai terjemahan berubah: %w", err)
			}
			keys[k] = struct{}{}
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return 0, err
		}
	} else {
		// Belum pernah dibangun: penuh.
		return b.buildTranslations(ctx, tx, startedAt)
	}

	// Tidak ada yang berubah: laporkan jumlah yang tersimpan.
	if len(keys) == 0 {
		return countTranslations(ctx, tx)
	}

	list := make([]string, 0, len(keys))
	for k := range keys {
		list = append(list, k)
	}

	if _, err := tx.Exec(ctx, translationsUpsertSQL, startedAt, list); err != nil {
		return 0, fmt.Errorf("rakit terjemahan (delta): %w", err)
	}

	return countTranslations(ctx, tx)
}

// countTranslations mengembalikan jumlah baris terjemahan sekarang.
func countTranslations(ctx context.Context, tx pgx.Tx) (int, error) {
	var n int
	if err := tx.QueryRow(ctx, `SELECT count(*) FROM quran.translations`).Scan(&n); err != nil {
		return 0, fmt.Errorf("hitung terjemahan: %w", err)
	}

	return n, nil
}

// buildTranslations merakit seluruh terjemahan. Jalur bootstrap.
func (b *Builder) buildTranslations(ctx context.Context, tx pgx.Tx, startedAt time.Time) (int, error) {
	for _, r := range translationResources {
		if _, err := tx.Exec(ctx, `
			INSERT INTO quran.translation_resources (resource_id, name, language, author, attribution, enabled)
			VALUES ($1, $2, $3, $4, $5, true)
			ON CONFLICT (resource_id) DO UPDATE
			SET name = EXCLUDED.name, language = EXCLUDED.language,
			    author = EXCLUDED.author, attribution = EXCLUDED.attribution
		`, r.ID, r.Name, r.Language, r.Author, r.Attribution); err != nil {
			return 0, fmt.Errorf("daftar resource terjemahan %d: %w", r.ID, err)
		}
	}

	if _, err := tx.Exec(ctx, `DELETE FROM quran.translations`); err != nil {
		return 0, fmt.Errorf("kosongkan translations: %w", err)
	}

	tag, err := tx.Exec(ctx, translationsUpsertSQL, startedAt, nil)
	if err != nil {
		return 0, fmt.Errorf("rakit terjemahan: %w", err)
	}

	n := int(tag.RowsAffected())

	// Tidak boleh ada sisa tag di teks. Kalau ada, berarti bentuk penandanya
	// berbeda dari yang diperkirakan dan akan tampil sebagai teks mentah di UI.
	var sisaTag int
	if err := tx.QueryRow(ctx, `
		SELECT count(*) FROM quran.translations WHERE text LIKE '%<%'
	`).Scan(&sisaTag); err != nil {
		return 0, fmt.Errorf("periksa sisa tag: %w", err)
	}
	if sisaTag > 0 {
		return 0, fmt.Errorf("%d terjemahan masih mengandung tag HTML", sisaTag)
	}

	// Dua resource x 6236 ayat. Kurang dari itu berarti ada resource yang
	// tidak tersinkron, dan itu harus ketahuan di sini — bukan nanti saat
	// aplikasi menampilkan terjemahan kosong.
	const want = 2 * 6236
	if n != want {
		return 0, fmt.Errorf("terjemahan yang dirakit %d, mau %d", n, want)
	}

	// Setiap ayat harus punya kedua terjemahan, karena view v_verses
	// mengandalkan keduanya untuk mengembalikan bentuk public.verses.
	var kurang int
	if err := tx.QueryRow(ctx, `
		SELECT count(*) FROM quran.verses v
		WHERE NOT EXISTS (SELECT 1 FROM quran.translations t WHERE t.verse_key = v.verse_key AND t.resource_id = 33)
		   OR NOT EXISTS (SELECT 1 FROM quran.translations t WHERE t.verse_key = v.verse_key AND t.resource_id = 20)
	`).Scan(&kurang); err != nil {
		return 0, fmt.Errorf("periksa kelengkapan terjemahan: %w", err)
	}
	if kurang > 0 {
		return 0, fmt.Errorf("%d ayat tidak punya terjemahan lengkap", kurang)
	}

	return n, nil
}
