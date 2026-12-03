package sync

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"sort"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"qurafy-services/internal/quran/foundation"
)

// LockKey adalah kunci advisory PostgreSQL untuk sync Quran.
//
// Nilainya sembarang asal unik di antara advisory lock aplikasi lain. Dipilih
// angka yang mudah dikenali di pg_locks saat debugging.
const LockKey int64 = 726_1_726_001

// ErrAlreadyRunning dikembalikan kalau worker lain sedang memegang lock.
var ErrAlreadyRunning = errors.New("sync quran sedang berjalan di proses lain")

// SyncClient adalah bagian klien QF yang dipakai worker.
type SyncClient interface {
	GetRaw(path string) ([]byte, error)
}

// Config mengatur worker.
type Config struct {
	// Environment menandai kredensial/database mana yang dipakai: "production"
	// atau "prelive". Tersimpan di sync_state dan sync_run supaya jelas data
	// dari mana.
	Environment string

	// BaseURL dipakai untuk menurunkan origin snapshot.
	BaseURL string

	// PerPage menentukan ukuran halaman sync. QF membatasi maksimumnya; 100
	// adalah nilai yang dipakai PRD.
	PerPage int
}

// Worker menjalankan satu siklus sync.
type Worker struct {
	pool     *pgxpool.Pool
	client   SyncClient
	states   *StateStore
	runs     *RunStore
	applier  *Applier
	snaps    *Snapshotter
	cfg      Config
	log      *slog.Logger
	nowFunc  func() time.Time
	dryRunFg bool

	// contentVersion dinaikkan setelah build Layer B sukses, supaya cache API
	// yang memuat versi lama tidak lagi dipakai. Boleh nil.
	contentVersion ContentVersionBumper
	// layer dijalankan setelah siklus yang mengubah data. Boleh nil: sync tetap
	// berjalan, hanya read model tidak ikut dirakit.
	layer LayerBuilder
}

// NewWorker membuat worker.
func NewWorker(pool *pgxpool.Pool, client SyncClient, cfg Config, log *slog.Logger) *Worker {
	if cfg.PerPage <= 0 {
		cfg.PerPage = 100
	}
	if log == nil {
		log = slog.Default()
	}

	return &Worker{
		pool:    pool,
		client:  client,
		states:  NewStateStore(pool),
		runs:    NewRunStore(pool),
		applier: NewApplier(),
		snaps:   NewSnapshotter(client, cfg.BaseURL),
		cfg:     cfg,
		log:     log,
		nowFunc: time.Now,
	}
}

// Result merangkum satu siklus sync.
type Result struct {
	RunID          int64
	Mode           string
	PagesFetched   int
	ChangesCount   int
	SnapshotsCount int
	Skipped        bool

	// MissingResources berisi resource langganan yang tidak mengembalikan
	// mutasi apa pun saat bootstrap. Di prelive ini normal (hanya 9 dari 14
	// resource yang ada); di production seharusnya kosong.
	MissingResources []Subscription
}

// subscriptionStrings mengubah daftar langganan menjadi ["group:id", ...] untuk
// log dan kolom teks.
func subscriptionStrings(subs []Subscription) []string {
	out := make([]string, 0, len(subs))
	for _, s := range subs {
		out = append(out, s.ResourceGroup+":"+s.ResourceID)
	}

	return out
}

// Run menjalankan satu siklus sync lengkap.
//
// Kalau worker lain memegang lock, mengembalikan ErrAlreadyRunning tanpa
// melakukan apa pun. Itu bukan kegagalan: jadwal cron bisa tumpang tindih
// dengan sync manual.
func (w *Worker) Run(ctx context.Context) (Result, error) {
	lockConn, err := w.pool.Acquire(ctx)
	if err != nil {
		return Result{}, fmt.Errorf("ambil koneksi untuk lock: %w", err)
	}
	defer lockConn.Release()

	var locked bool
	if err := lockConn.QueryRow(ctx, `SELECT pg_try_advisory_lock($1)`, LockKey).Scan(&locked); err != nil {
		return Result{}, fmt.Errorf("ambil advisory lock: %w", err)
	}
	if !locked {
		return Result{Skipped: true}, ErrAlreadyRunning
	}
	defer func() {
		// Koneksi dikembalikan ke pool; lock harus dilepas eksplisit karena
		// pool tidak menjamin koneksi yang sama dipakai lagi.
		_, _ = lockConn.Exec(context.WithoutCancel(ctx), `SELECT pg_advisory_unlock($1)`, LockKey)
	}()

	return w.runLocked(ctx)
}

// runLocked menjalankan siklus setelah lock dipegang.
func (w *Worker) runLocked(ctx context.Context) (Result, error) {
	subs, err := w.states.LoadSubscriptions(ctx)
	if err != nil {
		return Result{}, err
	}
	if len(subs) == 0 {
		return Result{}, fmt.Errorf("tidak ada resource aktif di qf_raw.sync_subscription")
	}

	filter := BuildFilter(subs)

	state, err := w.states.Load(ctx, w.cfg.Environment)
	if err != nil {
		return Result{}, err
	}

	bootstrap := NeedsBootstrap(state, filter)

	res, err := w.cycle(ctx, filter, state, bootstrap)
	if err != nil && !bootstrap && isResyncRequired(err) {
		// QF membalas 410 resync_required kalau token tidak lagi dikenali: token
		// terlalu lama, atau diterbitkan untuk filter berbeda. Itu bukan
		// kegagalan permanen — satu-satunya jalan keluar adalah bootstrap ulang.
		// Dicoba sekali, supaya token yang benar-benar rusak tidak berputar
		// tanpa akhir.
		w.log.Warn("token sync ditolak QF, bootstrap ulang", "environment", w.cfg.Environment)

		res, err = w.cycle(ctx, filter, state, true)
	}
	if err != nil {
		return res, err
	}

	// Data berubah, jadi read model harus ikut dirakit. Kegagalan build
	// dikembalikan sebagai error, tapi sync-nya sendiri sudah selesai dan token
	// sudah tersimpan — siklus berikutnya tidak akan mengulanginya.
	if buildErr := w.buildLayer(ctx, res); buildErr != nil {
		return res, buildErr
	}

	return res, nil
}

// isResyncRequired melaporkan apakah error berasal dari 410 QF.
func isResyncRequired(err error) bool {
	var statusErr *foundation.HTTPStatusError
	if errors.As(err, &statusErr) {
		// QF memakai 410 Gone untuk resync_required, tapi 400 juga muncul saat
		// token diganti filter. Keduanya berarti "mulai ulang dari bootstrap".
		return statusErr.Status == 410 || statusErr.Status == 400
	}

	return false
}

// cycle menjalankan satu putaran penuh: ambil halaman, terapkan, simpan token.
func (w *Worker) cycle(ctx context.Context, filter Filter, state State, bootstrap bool) (Result, error) {
	mode := ModeIncremental
	if bootstrap {
		mode = ModeBootstrap
	}

	runID, err := w.runs.Start(ctx, w.cfg.Environment, mode)
	if err != nil {
		return Result{}, err
	}

	res := Result{RunID: runID, Mode: mode}

	// Siklus berjalan dalam satu transaksi. Ada dua pengecualian yang disengaja:
	// pengambilan halaman sync dan snapshot dilakukan di luar transaksi supaya
	// tidak menahan koneksi selama panggilan HTTP; penerapannya tetap di dalam.
	changes, pages, token, kosong, err := w.fetchAll(ctx, filter, state, bootstrap)
	if err != nil {
		w.fail(ctx, runID, err)
		return res, err
	}
	res.PagesFetched = pages
	res.ChangesCount = len(changes)
	res.MissingResources = kosong

	// Resource yang tidak mengembalikan mutasi saat bootstrap dilaporkan, tapi
	// tidak menggagalkan siklus. Di prelive hanya 9 dari 14 resource yang ada,
	// dan itu kondisi normal: yang tidak ada memang tidak ada. Kalau digagalkan,
	// prelive tidak akan pernah bisa sync sama sekali.
	//
	// Pada production daftar ini seharusnya kosong. Kalau tidak, penyebabnya
	// akan terlihat di log dan di kolom missing_resources pada sync_run.
	if len(kosong) > 0 {
		w.log.Warn("bootstrap: sebagian resource tidak ada di QF",
			"environment", w.cfg.Environment,
			"jumlah", len(kosong), "dari", len(filter.Subscriptions),
			"resource", subscriptionStrings(kosong))
	}

	// Terapkan urut sequence. Halaman datang berurutan, tapi QF tidak menjamin
	// itu — dan urutan yang salah menghasilkan data salah tanpa error.
	sort.SliceStable(changes, func(i, j int) bool { return changes[i].Sequence < changes[j].Sequence })

	tx, err := w.pool.Begin(ctx)
	if err != nil {
		w.fail(ctx, runID, err)
		return res, fmt.Errorf("mulai transaksi: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var snapshotRefs []SnapshotRef
	seenSnapshot := map[string]bool{}
	for _, m := range changes {
		ref, err := w.applier.Apply(ctx, tx, m, runID)
		if err != nil {
			w.fail(ctx, runID, err)
			return res, err
		}
		if ref == nil {
			continue
		}
		id := ref.ResourceGroup + ":" + ref.ResourceID
		if seenSnapshot[id] {
			// Beberapa mutasi bisa menunjuk resource yang sama dalam satu
			// halaman. Cukup satu snapshot: isinya kondisi terkini, bukan
			// kondisi per sequence.
			continue
		}
		seenSnapshot[id] = true
		snapshotRefs = append(snapshotRefs, *ref)
	}

	for _, ref := range snapshotRefs {
		records, err := w.snaps.Fetch(ref.URL, ref.ResourceGroup)
		if err != nil {
			w.fail(ctx, runID, err)
			return res, err
		}
		if err := w.applier.ApplySnapshot(ctx, tx, ref, records, w.nowFunc()); err != nil {
			w.fail(ctx, runID, err)
			return res, err
		}
	}
	res.SnapshotsCount = len(snapshotRefs)

	// Token disimpan PALING AKHIR, di transaksi yang sama. Kalau penyimpanan ini
	// yang gagal, seluruh penerapan di atas ikut di-rollback sehingga token
	// lama tetap menunjuk ke posisi yang datanya benar-benar ada.
	if err := w.states.SaveSuccess(ctx, tx, w.cfg.Environment, filter.Hash, token, w.nowFunc()); err != nil {
		w.fail(ctx, runID, err)
		return res, err
	}

	if err := tx.Commit(ctx); err != nil {
		w.fail(ctx, runID, err)
		return res, fmt.Errorf("commit: %w", err)
	}

	if err := w.runs.Finish(ctx, runID, RunOutcome{
		Status:    StatusOK,
		Pages:     res.PagesFetched,
		Changes:   res.ChangesCount,
		Snapshots: res.SnapshotsCount,
		Missing:   subscriptionStrings(res.MissingResources),
	}); err != nil {
		// Data sudah tersimpan; gagal menutup catatan run tidak membatalkannya.
		w.log.Error("sync berhasil tapi gagal menutup sync_run", "run_id", runID, "error", err)
	}

	w.log.Info("sync selesai",
		"run_id", runID, "mode", mode, "halaman", res.PagesFetched,
		"perubahan", res.ChangesCount, "snapshot", res.SnapshotsCount)

	return res, nil
}

// LayerBuilder merakit read model schema quran dari qf_raw.
//
// Dipisah sebagai interface karena build bergantung pada sync (membaca
// qf_raw), jadi memanggilnya langsung dari paket ini akan membuat impor
// melingkar. Worker hanya perlu tahu "ada yang harus dijalankan setelah data
// berubah".
type LayerBuilder interface {
	Build(ctx context.Context) error
}

// SetLayerBuilder memasang perakit Layer B yang dijalankan setelah sync.
//
// Kenapa build dipanggil dari sini, bukan sebagai perintah terpisah:
//
//   - Data yang berubah di qf_raw baru berguna setelah dirakit. Kalau langkah
//     itu manual, mudah terlupa, dan aplikasi tetap membaca data lama tanpa ada
//     yang menyadarinya.
//   - Worker sudah tahu persis kapan datanya berubah: siklus yang membawa
//     perubahan atau snapshot.
//
// Build TIDAK dijalankan kalau siklus tidak membawa perubahan. Incremental
// yang bersih (perubahan=0, snapshot=0) berarti isi qf_raw sama persis, jadi
// merakit ulang hanya membuang waktu dan mengunci tabel tanpa manfaat.
func (w *Worker) SetLayerBuilder(b LayerBuilder) {
	w.layer = b
}

// ContentVersionBumper menaikkan versi konten yang dipakai key cache API.
type ContentVersionBumper interface {
	BumpContentVersion(ctx context.Context) error
}

// SetContentVersionBumper memasang peningkat versi cache. Tanpa ini build tetap
// berjalan, tetapi cache API menunggu TTL sebelum melihat data baru.
func (w *Worker) SetContentVersionBumper(bumper ContentVersionBumper) {
	w.contentVersion = bumper
}

// buildLayer menjalankan perakit Layer B bila siklus ini mengubah data.
func (w *Worker) buildLayer(ctx context.Context, res Result) error {
	if w.layer == nil {
		return nil
	}

	// Tidak ada yang berubah, tidak ada yang perlu dirakit ulang.
	if res.ChangesCount == 0 && res.SnapshotsCount == 0 {
		w.log.Info("tidak ada perubahan; build Layer B dilewati", "run_id", res.RunID)
		return nil
	}

	w.log.Info("mulai build Layer B", "run_id", res.RunID, "perubahan", res.ChangesCount, "snapshot", res.SnapshotsCount)

	if err := w.layer.Build(ctx); err != nil {
		// Sync-nya sendiri sudah berhasil dan token sudah tersimpan. Gagal
		// build berarti read model tertinggal, bukan datanya rusak. Dicatat
		// sebagai error supaya terlihat, tapi tidak membatalkan siklus —
		// kalau dibatalkan, token akan dianggap belum maju padahal sudah.
		w.log.Error("build Layer B gagal; read model tertinggal dari qf_raw", "run_id", res.RunID, "error", err)
		return fmt.Errorf("build Layer B: %w", err)
	}

	if w.contentVersion != nil {
		if err := w.contentVersion.BumpContentVersion(context.WithoutCancel(ctx)); err != nil {
			// Build sudah menulis read model, jadi kegagalan bump tidak boleh
			// membatalkan siklus; cukup dicatat supaya terlihat.
			w.log.Error("gagal menaikkan versi cache quran", "run_id", res.RunID, "error", err)
		}
	}

	w.log.Info("build Layer B selesai", "run_id", res.RunID)

	return nil
}

// fail mencatat kegagalan ke sync_state dan sync_run.
//
// sync_token sengaja tidak disentuh: posisi terakhir yang datanya benar tetap
// dipertahankan supaya siklus berikutnya mengambil aliran yang sama.
func (w *Worker) fail(ctx context.Context, runID int64, cause error) {
	bg := context.WithoutCancel(ctx)
	msg := cause.Error()

	if err := w.states.SaveFailure(bg, w.cfg.Environment, msg, w.nowFunc()); err != nil {
		w.log.Error("gagal mencatat kegagalan ke sync_state", "error", err)
	}
	if err := w.runs.Finish(bg, runID, RunOutcome{Status: StatusFailed, Error: &msg}); err != nil {
		w.log.Error("gagal menutup sync_run", "error", err)
	}

	w.log.Error("sync gagal", "run_id", runID, "error", cause)
}

// RunInTx menjalankan fn di dalam satu transaksi. Dipakai test.
func RunInTx(ctx context.Context, pool *pgxpool.Pool, fn func(pgx.Tx) error) error {
	tx, err := pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	if err := fn(tx); err != nil {
		return err
	}

	return tx.Commit(ctx)
}
