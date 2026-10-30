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

// buildTranslations merakit quran.translation_resources dan quran.translations.
//
// Footnote QF dikirim sebagai array terstruktur di foot_notes, bukan tag <sup>
// di dalam teks. Versi lama membuangnya lewat cleanTranslation, sehingga
// catatan kaki 825 ayat hilang tanpa jejak. Di sini footnote disimpan di kolom
// sendiri dan teksnya dibersihkan untuk tampilan.
func (b *Builder) buildTranslations(ctx context.Context, tx pgx.Tx) (int, error) {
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

	tag, err := tx.Exec(ctx, `
		INSERT INTO quran.translations (resource_id, verse_key, text, footnotes, synced_at)
		SELECT (data->>'resource_id')::int,
		       data->>'verse_key',
		       -- QF menyisipkan penanda catatan kaki langsung di dalam teks
		       -- ("... melalaikan kamu,<sup foot_note=324246>1</sup>"). Penanda
		       -- itu dibuang dari kolom text supaya yang dilihat pengguna bersih,
		       -- sedangkan isi catatan kakinya sudah tersedia terstruktur di
		       -- foot_notes dan disimpan di kolom sendiri.
		       --
		       -- Versi lama membuang foot_notes sama sekali, sehingga 825 ayat
		       -- (Indonesia) dan 1613 ayat (Inggris) kehilangan catatan kaki
		       -- tanpa jejak. Di sini keduanya disimpan, hanya tidak lagi
		       -- bercampur dengan teks terjemahan.
		       btrim(regexp_replace(data->>'text', '<sup[^>]*>.*?</sup>', '', 'g')),
		       COALESCE(data->'foot_notes', '[]'::jsonb),
		       $1
		FROM qf_raw.record
		WHERE resource_group = 'translations'
		  AND record_type = 'translations'
		  AND (data->>'resource_id')::int IN (33, 20)
		  AND COALESCE(data->>'verse_key', '') <> ''
	`, time.Now())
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
