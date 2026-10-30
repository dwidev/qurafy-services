// Command quran_sync menarik data Quran Foundation Content Sync ke schema
// qf_raw.
//
// Binary terpisah dari cmd/api karena lifecycle-nya berbeda: proses ini selesai
// setelah satu siklus (atau berjalan sebagai cron), sedangkan cmd/api melayani
// HTTP terus-menerus. AGENTS.md §2 menetapkan cmd/api hanya berisi lifecycle.
//
// Pemakaian:
//
//	quran_sync                 # satu siklus sync
//	quran_sync -status         # tampilkan keadaan terakhir, tanpa sync
//	quran_sync -loop 6h        # sync berulang (untuk container tanpa cron)
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/joho/godotenv"

	"qurafy-services/internal/config"
	"qurafy-services/internal/quran/build"
	"qurafy-services/internal/quran/foundation"
	"qurafy-services/internal/quran/sync"
)

func main() {
	_ = godotenv.Load(".env.local", ".env.uat", ".env")

	// Worker MENULIS ke qf_raw, sedangkan appuser hanya boleh membaca schema
	// itu. DATABASE_URL biasa berisi appuser, jadi kalau kredensial penulis
	// tersedia ia yang dipakai. Tanpa ini sync gagal dengan
	// "permission denied for table record" — pesan yang menyesatkan, karena
	// koneksinya sendiri berhasil.
	if migratorURL := os.Getenv("DATABASE_URL_MIGRATOR"); migratorURL != "" {
		if err := os.Setenv("DATABASE_URL", migratorURL); err != nil {
			fmt.Fprintf(os.Stderr, "quran_sync: set DATABASE_URL: %v\n", err)
			os.Exit(1)
		}
	}

	statusOnly := flag.Bool("status", false, "tampilkan keadaan sync terakhir lalu keluar")
	loop := flag.Duration("loop", 0, "ulangi sync setiap durasi ini (0 = sekali jalan)")
	flag.Parse()

	if err := run(*statusOnly, *loop); err != nil {
		fmt.Fprintf(os.Stderr, "quran_sync: %v\n", err)
		os.Exit(1)
	}
}

func run(statusOnly bool, loop time.Duration) error {
	log := slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelInfo}))

	cfg, err := config.Load()
	if err != nil {
		return err
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	pool, err := pgxpool.New(ctx, cfg.DatabaseURL)
	if err != nil {
		return fmt.Errorf("koneksi database: %w", err)
	}
	defer pool.Close()

	if statusOnly {
		return printStatus(ctx, pool)
	}

	if !cfg.QuranDataEnabled {
		return errors.New("QURAN_DATA_ENABLED false; sync dimatikan. Set true dan isi kredensial QF untuk menjalankan worker")
	}

	client, err := foundation.New(foundation.Config{
		ClientID:     cfg.QuranClientID,
		ClientSecret: cfg.QuranClientSecret,
		AuthURL:      cfg.QuranAuthURL,
		BaseURL:      cfg.QuranAPIBaseURL,
		// Jeda kecil antar request: sync menarik puluhan ribu record dalam
		// ratusan halaman, dan QF membatasi laju permintaan.
		MinInterval: 50 * time.Millisecond,
	})
	if err != nil {
		return err
	}

	worker := sync.NewWorker(pool, client, sync.Config{
		Environment: quranEnvironment(cfg.QuranAuthURL),
		BaseURL:     cfg.QuranAPIBaseURL,
		PerPage:     100,
	}, log)

	// Builder dipasang ke worker, tidak dijalankan sebagai perintah terpisah.
	//
	// Data yang masuk ke qf_raw baru berguna setelah dirakit jadi schema quran.
	// Kalau langkah itu harus dijalankan manual, ia mudah terlupa — dan
	// aplikasi akan terus membaca data lama tanpa ada yang menyadarinya.
	// Worker sudah tahu persis kapan datanya berubah, jadi dialah tempat yang
	// tepat memicunya.
	//
	// Kalau pemetaan qari belum lengkap, builder TIDAK dipasang: build akan
	// gagal di langkah audio, dan lebih baik sync tetap berjalan sambil
	// melaporkan bahwa read model belum bisa dirakit.
	mapped, err := build.MappedReciters(ctx, pool)
	if err != nil {
		return err
	}
	if len(mapped) == 7 {
		worker.SetLayerBuilder(build.New(pool, build.NewClientChapterNamer(client), log))
	} else {
		log.Warn("pemetaan qari belum lengkap; build Layer B dimatikan", "terpetakan", len(mapped), "butuh", 7)
	}

	if loop <= 0 {
		_, err := worker.Run(ctx)
		return err
	}

	log.Info("worker sync mulai", "interval", loop)
	ticker := time.NewTicker(loop)
	defer ticker.Stop()

	for {
		if _, err := worker.Run(ctx); err != nil && !errors.Is(err, sync.ErrAlreadyRunning) {
			// Kegagalan satu siklus tidak menghentikan worker: siklus berikutnya
			// mencoba lagi dengan token yang masih menunjuk posisi terakhir yang
			// data-datanya benar.
			log.Error("siklus sync gagal", "error", err)
		}

		select {
		case <-ctx.Done():
			log.Info("worker sync berhenti")
			return nil
		case <-ticker.C:
		}
	}
}

// printStatus menampilkan keadaan sync tanpa menyentuh jaringan.
func printStatus(ctx context.Context, pool *pgxpool.Pool) error {
	states := sync.NewStateStore(pool)
	runs := sync.NewRunStore(pool)

	rows, err := pool.Query(ctx, `SELECT environment FROM qf_raw.sync_state ORDER BY 1`)
	if err != nil {
		return fmt.Errorf("baca sync_state: %w", err)
	}
	var environments []string
	for rows.Next() {
		var env string
		if err := rows.Scan(&env); err != nil {
			rows.Close()
			return err
		}
		environments = append(environments, env)
	}
	rows.Close()

	for _, env := range environments {
		st, err := states.Load(ctx, env)
		if err != nil {
			return err
		}
		adaToken := st.SyncToken != nil && *st.SyncToken != ""
		fmt.Printf("environment=%s token=%v last_success=%v last_error=%v\n",
			st.Environment, adaToken, fmtTime(st.LastSuccessAt), derefOr(st.LastError, "-"))
	}

	recent, err := runs.Recent(ctx, 5)
	if err != nil {
		return err
	}
	if len(recent) == 0 {
		fmt.Println("belum ada sync_run")
		return nil
	}

	fmt.Println("\nrun terakhir:")
	fmt.Printf("%-6s %-11s %-11s %-7s %-4s %-5s %-5s %-8s %s\n",
		"id", "environment", "mode", "status", "hal", "ubah", "snap", "hilang", "error")
	for _, r := range recent {
		hilang := "-"
		if len(r.MissingResources) > 0 {
			hilang = fmt.Sprintf("%d", len(r.MissingResources))
		}
		fmt.Printf("%-6d %-11s %-11s %-7s %-4d %-5d %-5d %-8s %s\n",
			r.ID, r.Environment, r.Mode, r.Status, r.PagesFetched, r.ChangesCount,
			r.SnapshotsCount, hilang, derefOr(r.Error, "-"))
	}

	// Resource yang tidak ada di environment ini ditampilkan lengkap: angka
	// saja tidak cukup untuk tahu mana yang perlu dibereskan.
	for _, r := range recent {
		if len(r.MissingResources) == 0 {
			continue
		}
		fmt.Printf("\nrun %d (%s): %d resource tidak ada di QF:\n",
			r.ID, r.Environment, len(r.MissingResources))
		for _, m := range r.MissingResources {
			fmt.Printf("  - %s\n", m)
		}
	}

	return nil
}

func fmtTime(t *time.Time) string {
	if t == nil {
		return "-"
	}

	return t.Format(time.RFC3339)
}

func derefOr(p *string, fallback string) string {
	if p == nil || *p == "" {
		return fallback
	}

	return *p
}

// quranEnvironment menurunkan penanda environment dari URL autentikasi.
//
// Prelive memakai host yang berbeda, jadi host adalah penanda yang paling bisa
// dipercaya. Penanda "prelive" bisa berada di awal host
// (prelive-oauth2.quran.foundation), jadi dicari sebagai substring.
func quranEnvironment(authURL string) string {
	if strings.Contains(authURL, "prelive") {
		return "prelive"
	}

	return "production"
}
