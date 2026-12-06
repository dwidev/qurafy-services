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
//	quran_sync -at 00:00       # sync tiap hari pukul 00:00 WIB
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
	"qurafy-services/internal/quran/cacheversion"
	"qurafy-services/internal/quran/foundation"
	"qurafy-services/internal/quran/sync"
	redispkg "qurafy-services/pkg/redis"
)

// WIBTimeZone adalah zona acuan untuk jadwal -at.
//
// Dipatok tetap UTC+7, bukan dimuat dari tzdata: WIB tidak pernah memakai
// daylight saving, jadi offset-nya konstan sepanjang tahun. Memuat zona dari
// tzdata akan membuat perilaku bergantung pada isi image, dan kesalahan tzdata
// di container akan menggeser jam sync tanpa terlihat.
var WIBTimeZone = time.FixedZone("WIB", 7*60*60)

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
	at := flag.String("at", "", "jalankan sync tiap hari pada jam ini, format HH:MM waktu WIB (mis. 00:00)")
	buildOnly := flag.Bool("build", false, "rakit ulang Layer B dari qf_raw tanpa menarik data dari QF, lalu keluar")
	flag.Parse()

	dailyAt, hasDailyAt, err := parseDailyAt(*at)
	if err != nil {
		fmt.Fprintf(os.Stderr, "quran_sync: %v\n", err)
		os.Exit(2)
	}

	if err := run(runOptions{
		statusOnly: *statusOnly,
		buildOnly:  *buildOnly,
		dailyAt:    dailyAt,
		hasDailyAt: hasDailyAt,
	}); err != nil {
		fmt.Fprintf(os.Stderr, "quran_sync: %v\n", err)
		os.Exit(1)
	}
}

// runOptions mengumpulkan flag supaya signature run() tidak membengkak setiap
// kali ada mode baru.
type runOptions struct {
	statusOnly bool
	buildOnly  bool
	dailyAt    time.Duration
	hasDailyAt bool
}

func rebuildLayerB(ctx context.Context, pool *pgxpool.Pool, cfg config.SyncConfig, log *slog.Logger, bumper sync.ContentVersionBumper) error {
	client, err := foundation.New(foundation.Config{
		ClientID:     cfg.QuranClientID,
		ClientSecret: cfg.QuranClientSecret,
		AuthURL:      cfg.QuranAuthURL,
		BaseURL:      cfg.QuranAPIBaseURL,
		MinInterval:  50 * time.Millisecond,
	})
	if err != nil {
		return err
	}

	mapped, err := build.MappedReciters(ctx, pool)
	if err != nil {
		return err
	}
	if len(mapped) == 0 {
		return fmt.Errorf("belum ada qari yang dipetakan ke chapter_recitations; build Layer B tidak dijalankan")
	}

	b := build.New(pool, build.NewClientChapterNamer(client), log)

	log.Info("mulai rakit ulang Layer B dari qf_raw")
	start := time.Now()

	res, err := b.Run(ctx)
	if err == nil && bumper != nil {
		if bumpErr := bumper.BumpContentVersion(context.WithoutCancel(ctx)); bumpErr != nil {
			log.Error("gagal menaikkan versi cache quran", "error", bumpErr)
		}
	}

	log.Info("rakit ulang Layer B selesai",
		"mode", res.Mode,
		"surah", res.Surahs,
		"ayat", res.Verses,
		"terjemahan", res.Translations,
		"audio", res.AudioTimings,
		"durasi", time.Since(start).String(),
	)

	return err
}

// String kosong berarti tidak memakai jadwal harian: worker menjalankan satu
// siklus lalu keluar. Jam 00:00 sengaja DITERIMA — tengah malam adalah jadwal
// yang diinginkan, dan menolaknya sebagai "kosong" akan membuat fitur ini tidak
// bisa dipakai untuk tujuan utamanya.
func parseDailyAt(at string) (time.Duration, bool, error) {
	if at == "" {
		return 0, false, nil
	}

	hour, minute, err := parseHHMM(at)
	if err != nil {
		return 0, false, err
	}

	return time.Duration(hour)*time.Hour + time.Duration(minute)*time.Minute, true, nil
}

// parseHHMM memecah "HH:MM" menjadi jam dan menit, dengan validasi ketat.
//
// time.Parse("15:04") dipakai karena ia menolak nilai di luar rentang (25:00,
// 00:99) tanpa perlu pemeriksaan manual.
func parseHHMM(at string) (int, int, error) {
	t, err := time.Parse("15:04", at)
	if err != nil {
		return 0, 0, fmt.Errorf("format -at harus HH:MM (mis. 00:00), diterima %q", at)
	}

	return t.Hour(), t.Minute(), nil
}

func run(opts runOptions) error {
	log := slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelInfo}))

	cfg, err := config.LoadSync()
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

	if opts.statusOnly {
		return printStatus(ctx, pool)
	}

	bumper, closeRedis := newContentVersionBumper(ctx, cfg.RedisURL, log)
	defer closeRedis()

	if opts.buildOnly {
		return rebuildLayerB(ctx, pool, cfg, log, bumper)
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
	if len(mapped) > 0 {
		worker.SetLayerBuilder(build.New(pool, build.NewClientChapterNamer(client), log))
		worker.SetContentVersionBumper(bumper)
	} else {
		log.Warn("belum ada qari yang dipetakan; build Layer B dimatikan")
	}

	if opts.hasDailyAt {
		return runDaily(ctx, worker, log, opts.dailyAt)
	}

	// Tanpa -at: satu siklus lalu keluar. Ini jalur untuk dijalankan manual,
	// misalnya saat perlu sync sekarang juga tanpa menunggu tengah malam.
	_, err = worker.Run(ctx)
	return err
}

// runDaily menjalankan sync sekali sehari pada jam tertentu waktu WIB.
//
// Siklus PERTAMA sengaja menunggu jadwal, tidak langsung jalan. Alasannya: kalau
// container di-restart pukul 15:00, sync langsung di pukul 15:00 lalu juga pukul
// 00:00 keesokan harinya — selang 9 jam, bukan 24. Akibatnya jadwal bergeser
// setiap kali deploy, dan tujuan "selalu tengah malam" tidak tercapai.
//
// Data yang sudah ada tetap dipakai aplikasi selama menunggu, jadi menunggu
// tidak membuat aplikasi kosong. Kalau memang perlu sync sekarang juga, jalankan
// `./qurafy-quran-sync` tanpa flag — itu satu siklus lalu keluar.
//
// Sesi menunggu dipotong per menit supaya SIGTERM tidak tertahan sampai
// tengah malam, dan supaya jam sistem yang berubah (NTP) cepat terdeteksi.
func runDaily(ctx context.Context, worker *sync.Worker, log *slog.Logger, dailyAt time.Duration) error {
	for {
		now := time.Now().In(WIBTimeZone)
		next := nextDailyRun(now, dailyAt)
		wait := next.Sub(now)

		log.Info("sync harian dijadwalkan",
			"berikutnya", next.Format(time.RFC3339),
			"menunggu", wait.Round(time.Minute).String())

		if !sleepUntil(ctx, next) {
			log.Info("worker sync berhenti")
			return nil
		}

		if _, err := worker.Run(ctx); err != nil && !errors.Is(err, sync.ErrAlreadyRunning) {
			log.Error("siklus sync gagal", "error", err)
		}

		// Jeda kecil setelah sync selesai. Tanpa ini, kalau sync selesai tepat
		// sebelum jam jadwal (mis. mulai 23:59:58 dan selesai 00:00:03), putaran
		// berikutnya akan menghitung "jadwal hari ini" sebagai sudah lewat dan
		// menjadwalkan besok — benar. Tapi kalau selisihnya hanya beberapa
		// milidetik, ia bisa menghitung mundur ke detik yang sama dan sync dua
		// kali berturut-turut. Jeda ini menutup kemungkinan itu.
		select {
		case <-ctx.Done():
			log.Info("worker sync berhenti")
			return nil
		case <-time.After(time.Minute):
		}
	}
}

// nextDailyRun mengembalikan titik waktu berikutnya pada dailyAt WIB.
//
// Kalau jam jadwal hari ini belum lewat, ia mengembalikan hari ini. Kalau sudah
// lewat (atau tepat sama), ia mengembalikan besok.
func nextDailyRun(now time.Time, dailyAt time.Duration) time.Time {
	hour, minute := int(dailyAt.Hours()), int(dailyAt.Minutes())%60

	target := time.Date(now.Year(), now.Month(), now.Day(),
		hour, minute, 0, 0, now.Location())

	if !target.After(now) {
		// AddDate, bukan Add(24*time.Hour): panjang hari bisa 23 atau 25 jam
		// pada zona ber-DST, dan menambah 24 jam akan menggeser jam jadwal.
		// WIB tidak ber-DST, tapi aturan ini tetap dipakai supaya kodenya benar
		// kalau zona acuannya kelak berubah.
		target = target.AddDate(0, 0, 1)
	}

	return target
}

// sleepUntil menunggu sampai target, mengembalikan false kalau context selesai.
func sleepUntil(ctx context.Context, target time.Time) bool {
	for {
		remaining := time.Until(target)
		if remaining <= 0 {
			return true
		}

		step := remaining
		if step > time.Minute {
			step = time.Minute
		}

		select {
		case <-ctx.Done():
			return false
		case <-time.After(step):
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

// redisContentVersionBumper menaikkan quran:content_version lewat client Redis
// yang sama dengan konfigurasi API. Tanpa Redis, sync tetap jalan dan cache
// menunggu TTL.
type redisContentVersionBumper struct {
	store redispkg.Store
	log   *slog.Logger
}

func (b *redisContentVersionBumper) BumpContentVersion(ctx context.Context) error {
	if err := cacheversion.Bump(ctx, b.store); err != nil {
		return err
	}

	b.log.Info("versi cache quran dinaikkan")

	return nil
}

func newContentVersionBumper(ctx context.Context, redisURL string, log *slog.Logger) (sync.ContentVersionBumper, func()) {
	noop := func() {}

	if strings.TrimSpace(redisURL) == "" {
		log.Warn("REDIS_URL kosong; cache quran tidak akan diinvalidasi setelah sync")
		return nil, noop
	}

	client, err := redispkg.NewClient(redisURL)
	if err != nil {
		log.Warn("gagal membuat client redis; cache quran tidak akan diinvalidasi setelah sync", "error", err)
		return nil, noop
	}

	// Ping sekali supaya salah konfigurasi terlihat di log, bukan baru saat
	// build selesai.
	if err := client.Ping(ctx); err != nil {
		_ = client.Close()
		log.Warn("redis tidak dapat dijangkau; cache quran tidak akan diinvalidasi setelah sync", "error", err)
		return nil, noop
	}

	return &redisContentVersionBumper{store: client, log: log}, func() { _ = client.Close() }
}
