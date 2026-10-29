// Package main menjalankan spike paritas identitas ayat (Langkah 2).
//
// BUKAN bagian produk. Tujuan: membuktikan bahwa `quran_core:1` menghasilkan
// pemetaan (surah, nomor ayat) -> id yang identik dengan `public.verses.id`.
//
// Kalau tidak identik, Opsi A (id = indeks global 1..6236) batal dan seluruh
// aritmetika id di pkg/quran, group.sql, dan scripts/refill_user_analytics.sql
// harus diganti ke verse_key.
//
// Cara pakai:
//
//	go run ./cmd/qf-poc parity
//
// Membaca kredensial dari .env.production dan DATABASE_URL dari .env.local.
package main

import (
	"context"
	"fmt"
	"os"
	"sort"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/joho/godotenv"

	"qurafy-services/internal/quran/foundation"
)

// ayatQFLokal adalah satu baris hasil join QF dengan verses lokal.
type ayatQFLokal struct {
	Key        string
	QFID       int
	LokalID    int
	SurahQF    int
	SurahLokal int
	NomorQF    int
	NomorLokal int
}

func runParity(c *foundation.Client) error {
	_ = godotenv.Load(".env.local")

	// --- 1. Snapshot QF -----------------------------------------------------
	fmt.Println("1) mengambil snapshot quran_core:1 ...")
	snap, err := c.FetchSnapshot("quran_core", 1)
	if err != nil {
		return fmt.Errorf("snapshot quran_core:1: %w", err)
	}

	type ayat struct {
		ID    int
		Key   string
		Surah int
		Nomor int
	}

	var qfAyat []ayat
	for _, r := range snap.Records {
		if r.RecordType() != "verse" {
			continue
		}
		id, ok := r.Int("id")
		if !ok {
			continue
		}
		chapter, _ := r.Int("chapter_id")
		number, _ := r.Int("verse_number")
		qfAyat = append(qfAyat, ayat{
			ID:    id,
			Key:   r.String("verse_key"),
			Surah: chapter,
			Nomor: number,
		})
	}

	if len(qfAyat) == 0 {
		return fmt.Errorf("snapshot tidak memuat record verse")
	}

	// Urutkan (surah, nomor) lalu beri nomor 1..N. Ini yang membuktikan
	// id = row_number().
	sort.Slice(qfAyat, func(i, j int) bool {
		if qfAyat[i].Surah != qfAyat[j].Surah {
			return qfAyat[i].Surah < qfAyat[j].Surah
		}
		return qfAyat[i].Nomor < qfAyat[j].Nomor
	})

	fmt.Printf("   %d ayat dari QF\n\n", len(qfAyat))

	// --- 2. Verses lokal ----------------------------------------------------
	fmt.Println("2) membaca public.verses ...")

	databaseURL := os.Getenv("DATABASE_URL_MIGRATOR")
	if databaseURL == "" {
		databaseURL = os.Getenv("DATABASE_URL")
	}
	if databaseURL == "" {
		return fmt.Errorf("DATABASE_URL kosong di .env.local")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	pool, err := pgxpool.New(ctx, databaseURL)
	if err != nil {
		return fmt.Errorf("koneksi database: %w", err)
	}
	defer pool.Close()

	rows, err := pool.Query(ctx, `SELECT id, surah_id, verse_number, verse_key FROM verses ORDER BY id`)
	if err != nil {
		return fmt.Errorf("query verses: %w", err)
	}
	defer rows.Close()

	type lokal struct {
		ID    int
		Surah int
		Nomor int
		Key   string
	}

	var lokalAyat []lokal
	lokalByKey := make(map[string]lokal)
	for rows.Next() {
		var v lokal
		if err := rows.Scan(&v.ID, &v.Surah, &v.Nomor, &v.Key); err != nil {
			return fmt.Errorf("scan verses: %w", err)
		}
		lokalAyat = append(lokalAyat, v)
		lokalByKey[v.Key] = v
	}
	if err := rows.Err(); err != nil {
		return fmt.Errorf("iterasi verses: %w", err)
	}

	fmt.Printf("   %d ayat lokal\n\n", len(lokalAyat))

	// --- 3. Perbandingan ----------------------------------------------------
	fmt.Println("3) membandingkan ...")

	qfByKey := make(map[string]ayat, len(qfAyat))
	for _, v := range qfAyat {
		qfByKey[v.Key] = v
	}

	var (
		bedaID         int
		bedaSurah      int
		bedaNomor      int
		hanyaQF        int
		hanyaLokal     int
		idTidakKontigu int
		contoh         []ayatQFLokal
	)

	for i, v := range qfAyat {
		// id harus sama dengan nomor urut setelah diurutkan (surah, nomor).
		if v.ID != i+1 {
			idTidakKontigu++
		}

		l, ok := lokalByKey[v.Key]
		if !ok {
			hanyaQF++
			if len(contoh) < 5 {
				contoh = append(contoh, ayatQFLokal{Key: v.Key, QFID: v.ID})
			}
			continue
		}

		if v.ID != l.ID {
			bedaID++
		}
		if v.Surah != l.Surah {
			bedaSurah++
		}
		if v.Nomor != l.Nomor {
			bedaNomor++
		}
	}

	for _, l := range lokalAyat {
		if _, ok := qfByKey[l.Key]; !ok {
			hanyaLokal++
		}
	}

	// --- 4. Laporan ---------------------------------------------------------
	fmt.Printf("   %-32s %d\n", "total ayat QF", len(qfAyat))
	fmt.Printf("   %-32s %d\n", "total ayat lokal", len(lokalAyat))
	fmt.Println()

	ok := func(n int) string {
		if n == 0 {
			return "✓"
		}
		return "✗"
	}

	fmt.Printf("   %-32s %-8d %s\n", "beda_id (inti Opsi A)", bedaID, ok(bedaID))
	fmt.Printf("   %-32s %-8d %s\n", "beda_surah", bedaSurah, ok(bedaSurah))
	fmt.Printf("   %-32s %-8d %s\n", "beda_nomor_ayat", bedaNomor, ok(bedaNomor))
	fmt.Printf("   %-32s %-8d %s\n", "ayat QF tak ada di lokal", hanyaQF, ok(hanyaQF))
	fmt.Printf("   %-32s %-8d %s\n", "ayat lokal tak ada di QF", hanyaLokal, ok(hanyaLokal))
	fmt.Printf("   %-32s %-8d %s\n", "id QF tidak kontigu 1..N", idTidakKontigu, ok(idTidakKontigu))
	fmt.Println()

	if len(contoh) > 0 {
		fmt.Println("   contoh ayat QF yang tidak ditemukan lokal:")
		for _, c := range contoh {
			fmt.Printf("     %s (qf id=%d)\n", c.Key, c.QFID)
		}
		fmt.Println()
	}

	// Sampel titik tengah, sama seperti §0.11 supaya bisa dibandingkan langsung.
	fmt.Println("   sampel titik tengah:")
	fmt.Printf("     %-10s %-10s %-10s\n", "VERSE_KEY", "QF id", "LOKAL id")
	for _, key := range []string{"2:255", "18:10", "36:1", "55:1", "114:6"} {
		qfID := "-"
		if v, found := qfByKey[key]; found {
			qfID = fmt.Sprintf("%d", v.ID)
		}
		lokalID := "-"
		if v, found := lokalByKey[key]; found {
			lokalID = fmt.Sprintf("%d", v.ID)
		}
		fmt.Printf("     %-10s %-10s %-10s\n", key, qfID, lokalID)
	}
	fmt.Println()

	selisih := bedaID + bedaSurah + bedaNomor + hanyaQF + hanyaLokal
	if selisih != 0 {
		fmt.Printf("GERBANG 2 GAGAL — selisih %d. Opsi A batal; revisi dokumen ke Opsi B.\n", selisih)
		os.Exit(1)
	}

	fmt.Println("GERBANG 2 LULUS — selisih 0. Opsi A (id = indeks global 1..6236) terbukti.")
	return nil
}
