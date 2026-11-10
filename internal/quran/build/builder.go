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
	"errors"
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
	// Mode bernilai "penuh" atau "delta".
	Mode         string
	Surahs       int
	Verses       int
	Translations int
	AudioTimings int
	MushafPages  int
	Tafsirs      int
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

	// Waktu mulai dicatat SEBELUM apa pun dibaca. Ini yang disimpan sebagai
	// watermark: record yang masuk ke qf_raw selama build berjalan akan
	// diproses pada build berikutnya, sehingga tidak ada yang terlewat.
	startedAt := b.now()

	// Watermark menentukan apakah build ini penuh atau delta. Tanpa watermark
	// (pertama kali, atau setelah reset), semuanya dibangun penuh.
	wm, err := loadWatermarks(ctx, conn.Conn())
	if err != nil {
		return res, err
	}

	// Ayat dihitung lebih dulu karena hampir semua langkah lain bergantung
	// padanya: terjemahan hanya perlu diisi untuk ayat yang ada.
	changed, err := b.changedVerses(ctx, conn.Conn(), wm)
	if err != nil {
		return res, err
	}

	res.Mode = "delta"
	if changed == nil {
		res.Mode = "penuh"
	}

	steps := []struct {
		group string
		id    string
		run   func(context.Context, pgx.Tx) (int, error)
		count *int
	}{
		{"quran_core", "1", func(ctx context.Context, tx pgx.Tx) (int, error) {
			return b.buildSurahsStep(ctx, tx, wm)
		}, &res.Surahs},
		{"quran_core", "1", func(ctx context.Context, tx pgx.Tx) (int, error) {
			return b.buildVersesStep(ctx, tx, wm, changed, startedAt)
		}, &res.Verses},
		{"translations", "33", func(ctx context.Context, tx pgx.Tx) (int, error) {
			return b.buildTranslationsStep(ctx, tx, wm, changed, startedAt)
		}, &res.Translations},
		{"chapter_recitations", "*", func(ctx context.Context, tx pgx.Tx) (int, error) {
			return b.buildAudioStep(ctx, tx, wm, startedAt)
		}, &res.AudioTimings},
		{"mushafs", "2", func(ctx context.Context, tx pgx.Tx) (int, error) {
			return b.buildMushafPagesStep(ctx, tx, wm, startedAt)
		}, &res.MushafPages},
		{"tafsirs", "169", func(ctx context.Context, tx pgx.Tx) (int, error) {
			return b.buildTafsirsStep(ctx, tx, wm, startedAt)
		}, &res.Tafsirs},
	}

	// Langkah yang tidak punya perubahan sama sekali dilewati tanpa transaksi:
	// membuka transaksi dan DELETE untuk nol baris hanya membuang waktu dan
	// mengunci tabel.
	//
	// Kegagalan satu langkah TIDAK menghentikan langkah lain. Tiap langkah
	// memakai transaksinya sendiri, jadi kegagalan sudah terisolasi di level
	// data — meneruskannya ke langkah berikutnya hanya memperbesar kerusakan:
	// satu record audio cacat dari QF pernah membuat terjemahan dan view tidak
	// pernah dibangun, padahal keduanya tidak ada hubungannya.
	//
	// Semua kegagalan dikumpulkan dan dikembalikan bersama, supaya pemanggil
	// tetap tahu jumlah langkah yang gagal.
	var failures []error
	for _, s := range steps {
		n, err := b.inTx(ctx, s.group, s.id, startedAt, s.run)
		if err != nil {
			failures = append(failures, err)
			continue
		}
		*s.count = n
	}

	// View dibuat ulang setiap kali: ini murah (beberapa milidetik) dan
	// menjaga agar definisinya selalu mengikuti kode terbaru.
	//
	// Dibuat walau ada langkah yang gagal: view hanya membaca tabel, dan
	// aplikasi lebih baik mendapat data sebagian daripada endpoint error
	// total. Definisinya juga tidak bergantung pada isi tabel.
	if _, err := b.inTx(ctx, "quran", "v_verses", startedAt, func(ctx context.Context, tx pgx.Tx) (int, error) {
		return 0, b.ensureView(ctx, tx)
	}); err != nil {
		failures = append(failures, err)
	}

	if len(failures) > 0 {
		return res, errors.Join(failures...)
	}

	res.Duration = b.now().Sub(start)

	return res, nil
}

// changedVerses mengembalikan verse_key yang perlu dibangun ulang, atau nil
// bila build harus penuh.
//
// Build penuh dipilih kalau:
//   - belum ada watermark sama sekali (pertama kali / setelah reset), atau
//   - tabel quran.verses kosong, atau
//   - query mengembalikan ayat yang belum ada di quran.verses jumlahnya besar
//     (mis. setelah reset qf_raw tetapi quran.verses masih ada).
func (b *Builder) changedVerses(ctx context.Context, conn *pgx.Conn, wm map[string]time.Time) (map[string]struct{}, error) {
	// Belum pernah dibangun: tidak ada pembanding, harus penuh.
	if _, ok := wm["quran_core:1"]; !ok {
		return nil, nil
	}

	var total int
	if err := conn.QueryRow(ctx, `SELECT count(*) FROM quran.verses`).Scan(&total); err != nil {
		return nil, fmt.Errorf("hitung ayat tersimpan: %w", err)
	}
	if total == 0 {
		return nil, nil
	}

	since := wm["quran_core:1"]
	if since.Before(time.Now().AddDate(-10, 0, 0)) {
		// Watermark yang sangat lama berarti jam server bermasalah atau data
		// uji. Menjalankan delta dengan patokan seperti ini tidak berguna;
		// build penuh jauh lebih aman.
		return nil, nil
	}

	keys, err := changedVerseKeys(ctx, conn, since)
	if err != nil {
		return nil, err
	}

	// Jaring pengaman: kalau ternyata mayoritas ayat harus dibangun ulang,
	// melakukannya satu per satu lebih lambat daripada sekalian. Ambang 30%
	// dipilih supaya bootstrap-ulang (mis. setelah resync_required) tetap
	// cepat, bukan 6236 kali UPDATE.
	if len(keys) > 6236*3/10 {
		return nil, nil
	}

	return keys, nil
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
	startedAt time.Time,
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

	// Watermark disimpan di transaksi yang sama dengan datanya. Kalau langkah
	// ini di-rollback, watermark ikut batal dan record yang sama akan diproses
	// lagi pada build berikutnya — lebih baik mengulang daripada melewatkan.
	if err := saveWatermark(ctx, tx, group, id, startedAt, n); err != nil {
		return 0, err
	}

	if err := tx.Commit(ctx); err != nil {
		return 0, fmt.Errorf("commit %s:%s: %w", group, id, err)
	}

	b.log.Info("build selesai", "group", group, "id", id, "baris", n, "durasi", time.Since(start).String())

	return n, nil
}

// logBuild mencatat kegagalan di luar transaksi yang gagal.
func (b *Builder) logBuild(group, id string, n int, d time.Duration, cause error) {
	// Dicetak juga ke stdout, bukan hanya disimpan ke tabel.
	//
	// Tanpa ini, build yang gagal hanya meninggalkan baris di quran.build_log
	// dan log proses berhenti begitu saja setelah langkah terakhir yang
	// berhasil. Saat dijalankan manual lewat `docker exec`, gejalanya persis
	// seperti "build berhenti tanpa alasan" — penyebabnya harus dicari dengan
	// query SQL ke tabel yang bahkan tidak diketahui keberadaannya.
	b.log.Error("build gagal", "group", group, "id", id, "durasi", d.String(), "error", cause)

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
