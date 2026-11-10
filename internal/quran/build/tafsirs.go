package build

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
)

// tafsirResources adalah katalog tafsir QF yang dipakai. Sumber Indonesia
// diambil on-demand lewat API dan tidak dirakit di sini.
var tafsirResources = []struct {
	ID          int
	Name        string
	Language    string
	Author      string
	Attribution string
}{
	{169, "Tafsir Ibn Kathir (Abridged)", "en", "Hafiz Ibn Kathir",
		"Tafsir Ibn Kathir (Abridged), Quran Foundation (resource 169)"},
}

const tafsirUpsertSQL = `
INSERT INTO quran.tafsirs
	(resource_id, verse_key, text, group_verse_key_from, group_verse_key_to,
	 group_verses_count, source_updated_at, synced_at)
SELECT (data->>'resource_id')::int,
       data->>'verse_key',
       COALESCE(data->>'text', ''),
       NULLIF(data->>'group_verse_key_from', ''),
       NULLIF(data->>'group_verse_key_to', ''),
       NULLIF(data->>'group_verses_count', '')::smallint,
       NULLIF(data->>'updated_at', '')::timestamptz,
       $1
FROM qf_raw.record
WHERE resource_group = 'tafsirs'
  AND resource_id = '169'
  AND record_type = 'tafsirs'
  AND COALESCE(data->>'verse_key', '') <> ''
`

// buildTafsirsStep merakit tafsir QF. Rebuild penuh setiap kali ada record
// tafsir yang berubah: 6.236 baris terlalu kecil untuk dipecah per ayat, dan
// tafsir bisa dikelompokkan ulang antar ayat sehingga delta per verse_key
// berisiko meninggalkan baris lama.
//
// Sumber yang belum tersinkron (mis. prelive) bukan kegagalan: langkah ini
// dilewati dan jumlahnya nol, sama seperti resource opsional lain.
func (b *Builder) buildTafsirsStep(
	ctx context.Context,
	tx pgx.Tx,
	wm map[string]time.Time,
	startedAt time.Time,
) (int, error) {
	var ada int
	if err := tx.QueryRow(ctx, `
		SELECT count(*) FROM qf_raw.record WHERE resource_group = 'tafsirs'
	`).Scan(&ada); err != nil {
		return 0, fmt.Errorf("hitung record tafsir: %w", err)
	}
	if ada == 0 {
		// Resource tafsir tidak ada (belum pernah sync atau dihapus QF): buang
		// sisa rakitan lama supaya aplikasi tidak menampilkan tafsir yang sudah
		// ditarik sumbernya.
		if _, err := tx.Exec(ctx, `DELETE FROM quran.tafsirs WHERE resource_id = 169`); err != nil {
			return 0, fmt.Errorf("kosongkan tafsir tanpa sumber: %w", err)
		}

		return 0, nil
	}

	// Delta: tidak ada record berubah dan hasil lama masih ada, tidak perlu
	// menyentuh tabel.
	if since, ok := wm["tafsirs:169"]; ok {
		var berubah int
		if err := tx.QueryRow(ctx, `
			SELECT count(*) FROM qf_raw.record
			WHERE resource_group = 'tafsirs' AND synced_at > $1
		`, since).Scan(&berubah); err != nil {
			return 0, fmt.Errorf("hitung tafsir berubah: %w", err)
		}
		if berubah == 0 {
			return countTafsirs(ctx, tx)
		}
	}

	for _, r := range tafsirResources {
		if _, err := tx.Exec(ctx, `
			INSERT INTO quran.tafsir_resources (resource_id, name, language, author, attribution, enabled)
			VALUES ($1, $2, $3, $4, $5, true)
			ON CONFLICT (resource_id) DO UPDATE
			SET name = EXCLUDED.name, language = EXCLUDED.language,
			    author = EXCLUDED.author, attribution = EXCLUDED.attribution
		`, r.ID, r.Name, r.Language, r.Author, r.Attribution); err != nil {
			return 0, fmt.Errorf("daftar resource tafsir %d: %w", r.ID, err)
		}
	}

	if _, err := tx.Exec(ctx, `DELETE FROM quran.tafsirs WHERE resource_id = 169`); err != nil {
		return 0, fmt.Errorf("kosongkan tafsir: %w", err)
	}

	if _, err := tx.Exec(ctx, tafsirUpsertSQL, startedAt); err != nil {
		return 0, fmt.Errorf("rakit tafsir: %w", err)
	}

	return countTafsirs(ctx, tx)
}

func countTafsirs(ctx context.Context, tx pgx.Tx) (int, error) {
	var n int
	if err := tx.QueryRow(ctx, `SELECT count(*) FROM quran.tafsirs`).Scan(&n); err != nil {
		return 0, fmt.Errorf("hitung tafsir: %w", err)
	}

	return n, nil
}
