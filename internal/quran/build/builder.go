// Package build merakit read model schema `quran` (Layer B) dari `qf_raw`
// (Layer A).
//
// Prinsip yang dipegang di sini:
//
//  1. Tidak ada data yang ditulis tangan. Semua berasal dari qf_raw, kecuali
//     nama surah terjemahan (name_en/name_id) yang diambil dari /chapters API
//     publik karena Content Sync tidak pernah mengirimnya.
//
//  2. Setiap resource group dirakit penuh dalam satu transaksi. Kalau gagal di
//     tengah, isi lama tetap utuh — lebih baik data lama yang konsisten
//     daripada data baru yang separuh.
//
//  3. Urutan build mengikuti ketergantungan: surah → ayat → terjemahan →
//     audio → view. Ayat butuh surah, terjemahan butuh ayat, view butuh
//     keduanya.
package build

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// ChapterNamer mengambil nama surah terjemahan dari API publik QF.
//
// Dipisah sebagai interface supaya pengujian tidak memanggil jaringan, dan
// supaya jelas bahwa ini satu-satunya data yang datang dari luar qf_raw.
type ChapterNamer interface {
	TranslatedNames(ctx context.Context, language string) (map[int]string, error)
}

// Builder merakit schema quran dari qf_raw.
type Builder struct {
	pool  *pgxpool.Pool
	names ChapterNamer
	log   *slog.Logger
	now   func() time.Time
}

// New membuat Builder. names boleh nil kalau pemanggil memilih tidak mengisi
// name_en/name_id; dalam hal itu kolom dibiarkan NULL dan dicatat di build_log.
func New(pool *pgxpool.Pool, names ChapterNamer, log *slog.Logger) *Builder {
	return &Builder{pool: pool, names: names, log: log, now: time.Now}
}

// Result merangkum hasil satu build.
type Result struct {
	Surahs       int
	Verses       int
	Translations int
	AudioTimings int
	Duration     time.Duration
}

// Run membangun seluruh Layer B.
//
// Urutannya penting dan sengaja tidak paralel: ayat butuh surah lebih dulu, dan
// terjemahan butuh ayat. Membuatnya paralel hanya menghemat beberapa detik
// tetapi membuka kemungkinan data setengah jadi saat terjadi kesalahan.
func (b *Builder) Run(ctx context.Context) (Result, error) {
	start := b.now()
	var res Result

	// Satu koneksi untuk seluruh build, supaya transaksi dan advisory lock
	// berada di sesi yang sama.
	conn, err := b.pool.Acquire(ctx)
	if err != nil {
		return res, fmt.Errorf("ambil koneksi: %w", err)
	}
	defer conn.Release()

	// Kunci supaya dua build tidak berjalan bersamaan. Tanpa ini, dua build
	// yang tumpang tindih bisa saling menimpa dan menghasilkan campuran data
	// dari dua snapshot berbeda.
	var locked bool
	if err := conn.QueryRow(ctx, `SELECT pg_try_advisory_lock($1)`, buildLockKey).Scan(&locked); err != nil {
		return res, fmt.Errorf("ambil advisory lock: %w", err)
	}
	if !locked {
		return res, fmt.Errorf("build lain sedang berjalan")
	}
	defer func() {
		if _, err := conn.Exec(context.Background(), `SELECT pg_advisory_unlock($1)`, buildLockKey); err != nil {
			b.log.Warn("lepas advisory lock gagal", "error", err)
		}
	}()

	steps := []struct {
		group string
		id    string
		run   func(context.Context, pgx.Tx) (int, error)
		count *int
	}{
		{"quran_core", "1", b.buildSurahs, &res.Surahs},
		{"quran_core", "1", b.buildVerses, &res.Verses},
		{"translations", "33", b.buildTranslations, &res.Translations},
		{"chapter_recitations", "*", b.buildAudioTimings, &res.AudioTimings},
	}

	for _, s := range steps {
		n, err := b.inTx(ctx, s.group, s.id, s.run)
		if err != nil {
			return res, err
		}
		*s.count = n
	}

	// View dibuat setelah semua tabel terisi, supaya tidak ada jendela waktu
	// di mana view menunjuk tabel kosong.
	if _, err := b.inTx(ctx, "quran", "v_verses", func(ctx context.Context, tx pgx.Tx) (int, error) {
		return 0, b.ensureView(ctx, tx)
	}); err != nil {
		return res, err
	}

	res.Duration = b.now().Sub(start)

	return res, nil
}

// Build merakit seluruh Layer B. Ini bentuk yang dipakai worker sync lewat
// interface LayerBuilder.
func (b *Builder) Build(ctx context.Context) error {
	res, err := b.Run(ctx)
	if err != nil {
		return err
	}

	// Jumlah baris diperiksa di sini, bukan hanya di perintah CLI: kalau build
	// dijalankan otomatis setelah sync, tidak ada manusia yang membaca log
	// untuk menyadari angkanya kurang.
	if res.Surahs != 114 || res.Verses != 6236 {
		return fmt.Errorf("hasil build tidak lengkap: surah %d/114, ayat %d/6236", res.Surahs, res.Verses)
	}

	return nil
}

// buildLockKey adalah kunci advisory khusus build Layer B. Berbeda dari kunci
// worker sync supaya keduanya bisa berjalan bersamaan: sync menulis qf_raw,
// build hanya membacanya.
const buildLockKey int64 = 7734219001

// inTx menjalankan satu langkah build dalam transaksi dan mencatat hasilnya di
// build_log. Gagal di tengah berarti rollback: isi lama tetap utuh.
func (b *Builder) inTx(
	ctx context.Context,
	group, id string,
	fn func(context.Context, pgx.Tx) (int, error),
) (int, error) {
	start := b.now()

	tx, err := b.pool.Begin(ctx)
	if err != nil {
		return 0, fmt.Errorf("mulai transaksi %s:%s: %w", group, id, err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	n, err := fn(ctx, tx)
	if err != nil {
		// Dicatat di transaksi terpisah supaya kegagalan tetap terekam
		// walaupun transaksi utamanya dibatalkan.
		b.logBuild(group, id, 0, time.Since(start), err)
		return 0, fmt.Errorf("build %s:%s: %w", group, id, err)
	}

	if _, err := tx.Exec(ctx, `
		INSERT INTO quran.build_log (resource_group, resource_id, row_count, duration_ms)
		VALUES ($1, $2, $3, $4)
	`, group, id, n, time.Since(start).Milliseconds()); err != nil {
		return 0, fmt.Errorf("catat build_log %s:%s: %w", group, id, err)
	}

	if err := tx.Commit(ctx); err != nil {
		return 0, fmt.Errorf("commit %s:%s: %w", group, id, err)
	}

	b.log.Info("build selesai", "group", group, "id", id, "baris", n, "durasi", time.Since(start).String())

	return n, nil
}

// logBuild mencatat kegagalan di luar transaksi yang gagal.
func (b *Builder) logBuild(group, id string, n int, d time.Duration, cause error) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	msg := cause.Error()
	if _, err := b.pool.Exec(ctx, `
		INSERT INTO quran.build_log (resource_group, resource_id, row_count, duration_ms, error)
		VALUES ($1, $2, $3, $4, $5)
	`, group, id, n, d.Milliseconds(), msg); err != nil {
		b.log.Error("gagal mencatat build_log", "group", group, "id", id, "error", err)
	}
}
