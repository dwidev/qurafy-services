package build_test

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"qurafy-services/internal/quran/build"
)

// poolTest membuka koneksi ke database pengujian. Build seluruh Layer B
// mengambil ~30 detik dan membutuhkan qf_raw yang sudah tersinkron, jadi test
// ini dilewati kalau DATABASE_URL tidak diset.
func poolTest(t *testing.T) *pgxpool.Pool {
	t.Helper()

	url := os.Getenv("DATABASE_URL")
	if url == "" {
		t.Skip("DATABASE_URL tidak diset; test build butuh database berisi qf_raw")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	pool, err := pgxpool.New(ctx, url)
	if err != nil {
		t.Fatalf("koneksi: %v", err)
	}
	t.Cleanup(pool.Close)

	var n int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM qf_raw.record WHERE record_type = 'verse'`).Scan(&n); err != nil {
		t.Skipf("qf_raw belum tersedia (%v); jalankan make sync-quran dulu", err)
	}
	if n != 6236 {
		t.Skipf("qf_raw.record ayat = %d, mau 6236; jalankan sync ulang", n)
	}

	return pool
}

func testLogger() *slog.Logger {
	return slog.New(slog.NewTextHandler(io.Discard, nil))
}

// fakeNamer meniru /chapters tanpa memanggil jaringan.
type fakeNamer struct {
	en map[int]string
	id map[int]string
}

func (f *fakeNamer) TranslatedNames(_ context.Context, language string) (map[int]string, error) {
	switch language {
	case "en":
		return f.en, nil
	case "id":
		return f.id, nil
	default:
		return nil, fmt.Errorf("bahasa tidak dikenal: %s", language)
	}
}

func namesFake() *fakeNamer {
	en := make(map[int]string, 114)
	id := make(map[int]string, 114)
	for i := 1; i <= 114; i++ {
		en[i] = fmt.Sprintf("Name EN %d", i)
		id[i] = fmt.Sprintf("Nama ID %d", i)
	}

	return &fakeNamer{en: en, id: id}
}

// TestBuildProducesCompleteLayerB memastikan seluruh Layer B terbentuk dengan
// jumlah baris yang benar. Angka-angka ini yang menjadi Gerbang 5: kalau salah
// satu berkurang, berarti ada join yang kehilangan data.
func TestBuildProducesCompleteLayerB(t *testing.T) {
	pool := poolTest(t)
	ctx := context.Background()

	b := build.New(pool, namesFake(), testLogger())
	res, err := b.Run(ctx)
	if err != nil {
		t.Fatalf("build: %v", err)
	}

	if res.Surahs != 114 {
		t.Errorf("surah = %d, mau 114", res.Surahs)
	}
	if res.Verses != 6236 {
		t.Errorf("ayat = %d, mau 6236", res.Verses)
	}
	if res.Translations != 2*6236 {
		t.Errorf("terjemahan = %d, mau %d", res.Translations, 2*6236)
	}
	if res.AudioTimings != 798 {
		t.Errorf("audio = %d, mau 798 (7 qari x 114 surah)", res.AudioTimings)
	}

	// Invarian yang dijaga Gerbang 5: end_page setiap surah harus sama dengan
	// halaman ayat terakhirnya. Kalau meleset, navigasi per halaman dan
	// perhitungan juz akan melompat tanpa error.
	var salahPage int
	if err := pool.QueryRow(ctx, `
		SELECT count(*) FROM quran.surahs s
		WHERE s.end_page <> (SELECT max(v.page_number) FROM quran.verses v WHERE v.surah_id = s.id)
	`).Scan(&salahPage); err != nil {
		t.Fatalf("periksa end_page: %v", err)
	}
	if salahPage != 0 {
		t.Errorf("%d surah dengan end_page tidak sama dengan halaman ayat terakhir", salahPage)
	}

	// id ayat harus 1..6236 tanpa lubang, karena aplikasi memakai id global
	// untuk menghitung rentang (ve.id - vs.id + 1).
	var minID, maxID, unik int
	if err := pool.QueryRow(ctx, `
		SELECT min(id), max(id), count(DISTINCT id) FROM quran.verses
	`).Scan(&minID, &maxID, &unik); err != nil {
		t.Fatalf("periksa id: %v", err)
	}
	if minID != 1 || maxID != 6236 || unik != 6236 {
		t.Errorf("id ayat = %d..%d (%d unik), mau 1..6236 tanpa lubang", minID, maxID, unik)
	}
}

// TestBuildKeepsVerseFieldsFilled menjaga agar tidak ada ayat yang kehilangan
// teks atau halaman. Kolom kosong di sini berarti join ke word/mushaf_page
// gagal, dan itu akan tampil sebagai ayat kosong di aplikasi.
func TestBuildKeepsVerseFieldsFilled(t *testing.T) {
	pool := poolTest(t)
	ctx := context.Background()

	b := build.New(pool, namesFake(), testLogger())
	if _, err := b.Run(ctx); err != nil {
		t.Fatalf("build: %v", err)
	}

	var kosong int
	if err := pool.QueryRow(ctx, `
		SELECT count(*) FROM quran.verses
		WHERE text_uthmani = ''
		   OR page_number IS NULL
		   OR text_indopak IS NULL
		   OR text_indopak = ''
		   OR transliteration IS NULL
		   OR jsonb_array_length(words) = 0
	`).Scan(&kosong); err != nil {
		t.Fatalf("periksa kelengkapan: %v", err)
	}
	if kosong != 0 {
		t.Errorf("%d ayat kehilangan teks, halaman, atau kata", kosong)
	}
}

// TestBuildStripsFootnoteMarkers memastikan penanda <sup> tidak bocor ke teks
// terjemahan. QF menyisipkannya langsung di dalam teks; kalau tidak dibersihkan
// pengguna akan melihat "<sup foot_note=324246>1</sup>" mentah di layar.
func TestBuildStripsFootnoteMarkers(t *testing.T) {
	pool := poolTest(t)
	ctx := context.Background()

	b := build.New(pool, namesFake(), testLogger())
	if _, err := b.Run(ctx); err != nil {
		t.Fatalf("build: %v", err)
	}

	var bertag int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM quran.translations WHERE text LIKE '%<%'`).Scan(&bertag); err != nil {
		t.Fatalf("periksa tag: %v", err)
	}
	if bertag != 0 {
		t.Errorf("%d terjemahan masih mengandung tag HTML", bertag)
	}

	// Footnote-nya tetap harus tersimpan, hanya dipindah ke kolom sendiri.
	var adaFootnote int
	if err := pool.QueryRow(ctx, `
		SELECT count(*) FROM quran.translations
		WHERE resource_id = 33 AND jsonb_array_length(footnotes) > 0
	`).Scan(&adaFootnote); err != nil {
		t.Fatalf("periksa footnotes: %v", err)
	}
	if adaFootnote == 0 {
		t.Error("tidak ada satu pun footnote tersimpan; seharusnya ada 825 ayat")
	}
}

// TestBuildNamesFromNamer memastikan name_en/name_id benar-benar berasal dari
// pengambil nama, bukan tertinggal dari data sebelumnya.
func TestBuildNamesFromNamer(t *testing.T) {
	pool := poolTest(t)
	ctx := context.Background()

	b := build.New(pool, namesFake(), testLogger())
	if _, err := b.Run(ctx); err != nil {
		t.Fatalf("build: %v", err)
	}

	var en, id string
	if err := pool.QueryRow(ctx, `SELECT name_en, name_id FROM quran.surahs WHERE id = 1`).Scan(&en, &id); err != nil {
		t.Fatalf("baca nama: %v", err)
	}
	if en != "Name EN 1" || id != "Nama ID 1" {
		t.Errorf("name_en=%q name_id=%q, mau nilai dari namer", en, id)
	}
}

// TestBuildIsIdempotent menjaga agar build berulang menghasilkan isi identik.
// Kalau berubah, artinya ada bagian yang bergantung pada waktu atau urutan
// pengambilan — dan selisihnya akan sulit dilacak saat membandingkan snapshot.
func TestBuildIsIdempotent(t *testing.T) {
	pool := poolTest(t)
	ctx := context.Background()

	b := build.New(pool, namesFake(), testLogger())

	hash := func() string {
		var h string
		if err := pool.QueryRow(ctx, `
			SELECT md5(string_agg(id||verse_key||text_uthmani, '|' ORDER BY id)) FROM quran.verses
		`).Scan(&h); err != nil {
			t.Fatalf("hitung hash: %v", err)
		}
		return h
	}

	if _, err := b.Run(ctx); err != nil {
		t.Fatalf("build pertama: %v", err)
	}
	h1 := hash()

	if _, err := b.Run(ctx); err != nil {
		t.Fatalf("build kedua: %v", err)
	}
	h2 := hash()

	if h1 != h2 {
		t.Errorf("isi berubah antar build:\n  %s\n  %s", h1, h2)
	}
}
