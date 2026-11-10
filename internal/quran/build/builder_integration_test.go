package build_test

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"qurafy-services/internal/quran/build"
)

// poolTest membuka koneksi ke database pengujian. Build seluruh Layer B
// mengambil ~30 detik dan membutuhkan qf_raw yang sudah tersinkron, jadi test
// ini dilewati kalau DATABASE_URL tidak diset.
//
// Ketujuh test di paket ini memakai namesFake(), yang MENGGANTI name_en/name_id
// surah sungguhan dengan "Name EN 1"/"Nama ID 1". Karena database yang dipakai
// sama dengan aplikasi, nama asli disimpan di sini dan dikembalikan setelah
// tiap test selesai. Tanpa ini `go test` meninggalkan nama palsu di database —
// pernah terjadi dan baru ketahuan saat membandingkan quran.surahs dengan
// public.surahs. Ditaruh di poolTest, bukan di tiap test, supaya tidak ada test
// baru yang lupa memasangnya.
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

	jagaNamaSurah(t, pool)

	return pool
}

// jagaNamaSurah menyimpan name_en dan name_id seluruh surah, lalu
// mengembalikannya saat test selesai.
//
// Hanya dua kolom ini yang perlu dijaga: test memakai namesFake() untuk
// keduanya, sementara kolom lain di quran.surahs berasal dari qf_raw dan tidak
// pernah diubah test.
func jagaNamaSurah(t *testing.T, pool *pgxpool.Pool) {
	t.Helper()

	ctx := context.Background()

	type namaSurah struct {
		id             int16
		nameEn, nameID pgtype.Text
	}

	rows, err := pool.Query(ctx, `SELECT id, name_en, name_id FROM quran.surahs ORDER BY id`)
	if err != nil {
		t.Fatalf("simpan nama surah: %v", err)
	}
	var asli []namaSurah
	for rows.Next() {
		var s namaSurah
		if err := rows.Scan(&s.id, &s.nameEn, &s.nameID); err != nil {
			rows.Close()
			t.Fatalf("simpan nama surah: %v", err)
		}
		asli = append(asli, s)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		t.Fatalf("simpan nama surah: %v", err)
	}

	t.Cleanup(func() {
		for _, s := range asli {
			if _, err := pool.Exec(context.Background(),
				`UPDATE quran.surahs SET name_en = $2, name_id = $3 WHERE id = $1`,
				s.id, s.nameEn, s.nameID); err != nil {
				t.Errorf("pulihkan nama surah %d: %v", s.id, err)
				return
			}
		}
	})
}

func testLogger() *slog.Logger {
	return slog.New(slog.NewTextHandler(io.Discard, nil))
}

// expectedAudioRows mengikuti jumlah qari yang dipetakan, supaya menambah qari
// tidak menuntut test ini diubah lagi.
func expectedAudioRows(t *testing.T, pool *pgxpool.Pool) int {
	t.Helper()

	var mapped int
	if err := pool.QueryRow(context.Background(),
		`SELECT count(*) FROM public.reciters WHERE qf_chapter_recitation_id IS NOT NULL`).Scan(&mapped); err != nil {
		t.Fatalf("hitung qari terpetakan: %v", err)
	}

	return mapped * 114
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
	if res.AudioTimings != expectedAudioRows(t, pool) {
		t.Errorf("audio = %d, mau %d", res.AudioTimings, expectedAudioRows(t, pool))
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

	// Arti per kata harus menempel di kata halaman mushaf, dengan sumber yang
	// sama seperti verse list. Join yang gagal tampil sebagai kata tanpa arti.
	var kataTanpaArti int
	if err := pool.QueryRow(ctx, `
		SELECT count(*)
		FROM quran.mushaf_pages mp,
		     LATERAL jsonb_array_elements(mp.lines) l,
		     LATERAL jsonb_array_elements(l->'words') w
		WHERE w->>'charType' = 'word'
		  AND (COALESCE(w->'translation'->>'text', '') = ''
		       OR COALESCE(w->'translation'->>'textId', '') = '')
	`).Scan(&kataTanpaArti); err != nil {
		t.Fatalf("periksa arti kata mushaf: %v", err)
	}
	if kataTanpaArti != 0 {
		t.Errorf("%d kata mushaf tanpa arti", kataTanpaArti)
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

	// Jumlah kata tidak cukup: tiap kata harus benar-benar berisi teks.
	//
	// Teks per kata pernah null untuk SELURUH 77.429 kata, sehingga kata tampil
	// kosong di aplikasi walaupun ayatnya sendiri punya teks. Pemeriksaan di
	// atas lolos karena ia hanya menghitung panjang array words, bukan isi
	// tiap elemennya.
	var kataKosong int
	if err := pool.QueryRow(ctx, `
		SELECT count(*)
		FROM quran.verses, jsonb_array_elements(words) w
		WHERE w->>'textImlaei'  IS NULL
		   OR w->>'textImlaei'  = ''
		   OR w->>'textImlaei'  = 'null'
		   OR w->>'textIndopak' IS NULL
		   OR w->>'textIndopak' = ''
		   OR w->>'textIndopak' = 'null'
	`).Scan(&kataKosong); err != nil {
		t.Fatalf("periksa teks per kata: %v", err)
	}
	if kataKosong != 0 {
		t.Errorf("%d kata tanpa teks (textImlaei atau textIndopak kosong)", kataKosong)
	}

	// textImlaei harus bebas Private Use Area dan U+0615. PUA adalah penanda
	// waqf IndoPak (U+E003..U+E022) yang tidak punya glyph di font Uthmani mana
	// pun, jadi mobile menampilkannya sebagai kotak. U+0615 adalah placeholder
	// KFGQPC yang tampil sebagai bulatan hitam.
	var pua int
	if err := pool.QueryRow(ctx, `
		SELECT count(*)
		FROM quran.verses, jsonb_array_elements(words) w
		WHERE w->>'textImlaei' ~ '[\ue000-\uf8ff]'
		   OR w->>'textImlaei' ~ U&'\0615'
	`).Scan(&pua); err != nil {
		t.Fatalf("periksa PUA: %v", err)
	}
	if pua != 0 {
		t.Errorf("%d kata dengan PUA/U+0615 di textImlaei; font Uthmani akan menampilkan kotak", pua)
	}

	// textIndopak SEBALIKNYA: harus tetap memuat penanda waqf PUA, kalau tidak
	// pengguna preferensi IndoPak kehilangan tanda baca yang memang didukung
	// font Nastaleeq.
	var indopakPUA int
	if err := pool.QueryRow(ctx, `
		SELECT count(*)
		FROM quran.verses, jsonb_array_elements(words) w
		WHERE w->>'textIndopak' ~ '[\ue000-\uf8ff]'
	`).Scan(&indopakPUA); err != nil {
		t.Fatalf("periksa PUA Indopak: %v", err)
	}
	if indopakPUA == 0 {
		t.Error("tidak ada PUA di textIndopak; penanda waqf IndoPak hilang dari sumber")
	}

	// Arti per kata harus tersedia dalam dua bahasa (keputusan D4): Inggris di
	// translation.text (wajib terisi untuk semua kata) dan Indonesia di
	// translation.textId. Sumber Indonesia meninggalkan 1 kata tanpa arti, jadi
	// textId hanya diperiksa keberadaannya, bukan isinya.
	var artiHilang int
	if err := pool.QueryRow(ctx, `
		SELECT count(*)
		FROM quran.verses, jsonb_array_elements(words) w
		WHERE COALESCE(w->'translation'->>'text', '') = ''
		   OR NOT (w->'translation' ? 'textId')
	`).Scan(&artiHilang); err != nil {
		t.Fatalf("periksa arti per kata: %v", err)
	}
	if artiHilang != 0 {
		t.Errorf("%d kata tanpa arti Inggris atau tanpa field translation.textId", artiHilang)
	}
}

// TestBuildStripsFootnoteMarkers memastikan penanda <sup> tidak bocor ke teks
// terjemahan. QF menyisipkannya langsung di dalam teks; kalau tidak dibersihkan
// pengguna akan melihat "<sup foot_note=324246>1</sup>" mentah di layar.
func TestBuildStripsFootnoteMarkers(t *testing.T) {
	pool := poolTest(t)
	ctx := context.Background()

	// Watermark dihapus dulu supaya build ini PASTI penuh. Tanpa ini build
	// berjalan sebagai delta: kalau tidak ada record qf_raw yang berubah,
	// langkah translations dilewati dan tabel tetap berisi hasil build
	// sebelumnya — sehingga kerusakan pada regex tidak akan terlihat, karena
	// yang dibandingkan adalah data lama dengan dirinya sendiri.
	if _, err := pool.Exec(ctx, `DELETE FROM quran.build_watermark`); err != nil {
		t.Fatalf("hapus watermark: %v", err)
	}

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

	// Membuang penanda <sup> tidak boleh ikut membuang teks terjemahan.
	//
	// Ini regresi yang pernah lolos: pola "<sup[^>]*>.*?</sup>" dikira lazy
	// padahal PostgreSQL membacanya greedy, sehingga dari <sup> pertama sampai
	// </sup> terakhir terhapus — 311 ayat Inggris terpotong (10:106 tinggal
	// "And do not invoke"). Test lama hanya memeriksa footnote tersimpan dan
	// tidak adanya tag, jadi tidak menangkapnya. Yang dibandingkan di sini
	// adalah panjang teks: setelah tag dibuang, sisanya harus tetap jauh lebih
	// panjang daripada sekadar potongan sebelum <sup> pertama.
	var terpotong int
	if err := pool.QueryRow(ctx, `
		SELECT count(*)
		FROM quran.translations t
		JOIN (
			SELECT data->>'verse_key' AS verse_key,
			       (data->>'resource_id')::int AS resource_id,
			       -- teks asli tanpa SELURUH penanda <sup>, dihitung per tag
			       btrim(regexp_replace(data->>'text', '<sup[^>]*>[^<]*</sup>', '', 'g')) AS seharusnya
			FROM qf_raw.record
			WHERE resource_group = 'translations' AND record_type = 'translations'
		) r ON r.verse_key = t.verse_key AND r.resource_id = t.resource_id
		WHERE t.text <> r.seharusnya
	`).Scan(&terpotong); err != nil {
		t.Fatalf("periksa keutuhan teks: %v", err)
	}
	if terpotong != 0 {
		t.Errorf("%d terjemahan tidak sama dengan teks asli setelah tag dibuang "+
			"(penanda <sup> mungkin dihapus terlalu banyak)", terpotong)
	}
}

// TestBuildNamesFromNamer memastikan name_en/name_id benar-benar berasal dari
// pengambil nama, bukan tertinggal dari data sebelumnya.
//
// Watermark dihapus dulu supaya build ini pasti penuh: pada build delta,
// langkah surah dilewati kalau record chapter tidak berubah, sehingga nama
// tidak ditimpa dan test akan memeriksa nilai dari build sebelumnya.
//
// Test ini MENGGANTI nama surah sungguhan di quran.surahs dengan nilai palsu.
// Karena database yang dipakai sama dengan aplikasi, nama asli disimpan lebih
// dulu dan dikembalikan di akhir test. Tanpa itu, menjalankan `go test` akan
// meninggalkan "Name EN 1" di database — pernah terjadi dan baru ketahuan saat
// membandingkan quran.surahs dengan public.surahs.
func TestBuildNamesFromNamer(t *testing.T) {
	pool := poolTest(t)
	ctx := context.Background()

	if _, err := pool.Exec(ctx, `DELETE FROM quran.build_watermark`); err != nil {
		t.Fatalf("hapus watermark: %v", err)
	}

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

// TestBuildDeltaOnlyTouchesChangedVerses memastikan build kedua hanya
// menyentuh ayat yang sumbernya berubah.
//
// Ini yang paling penting dari build delta: kalau ketergantungan terlewat,
// hasilnya bukan error, melainkan data basi yang diam-diam tetap di aplikasi.
func TestBuildDeltaOnlyTouchesChangedVerses(t *testing.T) {
	pool := poolTest(t)
	ctx := context.Background()

	b := build.New(pool, namesFake(), testLogger())

	// Build penuh lebih dulu supaya watermark terbentuk.
	if _, err := b.Run(ctx); err != nil {
		t.Fatalf("build penuh: %v", err)
	}

	// Tandai satu ayat, lalu ubah satu katanya di qf_raw — meniru QF yang
	// memperbaiki harakat sebuah kata. verse.synced_at TIDAK ikut berubah,
	// jadi kalau ketergantungan word -> ayat terlewat, ayat ini tidak akan
	// dibangun ulang dan test gagal.
	const verseKey = "1:2"
	if _, err := pool.Exec(ctx, `
		UPDATE qf_raw.record
		SET data = jsonb_set(data, '{text_indopak}', '"KATA-UJI-DELTA"'), synced_at = now()
		WHERE record_type = 'word'
		  AND (data->>'verse_key') = $1
		  AND (data->>'position') = '1'
	`, verseKey); err != nil {
		t.Fatalf("ubah kata: %v", err)
	}
	t.Cleanup(func() {
		// Kembalikan isi qf_raw seperti semula supaya test lain tidak terpengaruh.
		_, _ = pool.Exec(context.Background(), `
			UPDATE qf_raw.record
			SET data = jsonb_set(data, '{text_indopak}', '"بِسْمِ"'), synced_at = now()
			WHERE record_type = 'word'
			  AND (data->>'verse_key') = '1:2'
			  AND (data->>'position') = '1'
		`)
	})

	res, err := b.Run(ctx)
	if err != nil {
		t.Fatalf("build delta: %v", err)
	}

	if res.Mode != "delta" {
		t.Errorf("mode = %q, mau \"delta\"", res.Mode)
	}

	var indopak string
	if err := pool.QueryRow(ctx,
		`SELECT text_indopak FROM quran.verses WHERE verse_key = $1`, verseKey).Scan(&indopak); err != nil {
		t.Fatalf("baca ayat: %v", err)
	}
	if !strings.HasPrefix(indopak, "KATA-UJI-DELTA") {
		t.Errorf("text_indopak = %q, perubahan kata tidak merambat ke ayat", indopak)
	}

	// id ayat tidak boleh bergeser: ini yang membuat group_relay_slots salah
	// menghitung progres kalau row_number() dihitung atas hasil filter.
	var id int
	if err := pool.QueryRow(ctx, `SELECT id FROM quran.verses WHERE verse_key = $1`, verseKey).Scan(&id); err != nil {
		t.Fatalf("baca id: %v", err)
	}
	if id != 2 {
		t.Errorf("id ayat %s = %d, mau 2; id bergeser", verseKey, id)
	}

	// Jumlah tetap utuh.
	if res.Verses != 6236 || res.Translations != 2*6236 {
		t.Errorf("jumlah setelah delta: ayat=%d terjemahan=%d", res.Verses, res.Translations)
	}
}

// TestBuildDeltaIsFast memastikan build tanpa perubahan tidak mengulang
// pekerjaan berat. Batas 5 detik longgar terhadap angka sebenarnya (~150ms),
// cukup untuk menangkap kalau build diam-diam kembali menjadi penuh.
func TestBuildDeltaIsFast(t *testing.T) {
	pool := poolTest(t)
	ctx := context.Background()

	b := build.New(pool, namesFake(), testLogger())
	if _, err := b.Run(ctx); err != nil {
		t.Fatalf("build penuh: %v", err)
	}

	// Tidak ada perubahan: build berikutnya harus nyaris instan.
	res, err := b.Run(ctx)
	if err != nil {
		t.Fatalf("build delta: %v", err)
	}
	if res.Mode != "delta" {
		t.Errorf("mode = %q, mau \"delta\"", res.Mode)
	}
	if res.Duration > 5*time.Second {
		t.Errorf("build tanpa perubahan memakan %s; seharusnya di bawah 1 detik", res.Duration)
	}
}
