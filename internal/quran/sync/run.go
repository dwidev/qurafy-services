package sync

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

// Mode siklus sync.
const (
	ModeBootstrap   = "bootstrap"
	ModeIncremental = "incremental"
)

// Status siklus sync.
const (
	StatusRunning = "running"
	StatusOK      = "ok"
	StatusFailed  = "failed"
)

// Run adalah catatan satu putaran sync di qf_raw.sync_run.
type Run struct {
	ID             int64
	Environment    string
	Mode           string
	StartedAt      time.Time
	FinishedAt     *time.Time
	Status         string
	PagesFetched   int
	ChangesCount   int
	SnapshotsCount int
	Error          *string

	// MissingResources berisi resource yang tidak mengembalikan mutasi saat
	// bootstrap. Kosong berarti semua resource tersinkron.
	MissingResources []string
}

// RunStore mencatat riwayat putaran sync.
type RunStore struct {
	pool *pgxpool.Pool
}

// NewRunStore membuat store di atas pool yang diberikan.
func NewRunStore(pool *pgxpool.Pool) *RunStore {
	return &RunStore{pool: pool}
}

// Start membuka baris sync_run dan mengembalikan id-nya.
//
// Sengaja ditulis di koneksi terpisah (bukan dalam transaksi data): baris ini
// harus tetap ada walau transaksi data di-rollback, karena tujuannya justru
// mencatat bahwa ada percobaan yang gagal.
func (s *RunStore) Start(ctx context.Context, environment, mode string) (int64, error) {
	var id int64
	err := s.pool.QueryRow(ctx, `
		INSERT INTO qf_raw.sync_run (environment, mode, status)
		VALUES ($1, $2, $3)
		RETURNING id
	`, environment, mode, StatusRunning).Scan(&id)
	if err != nil {
		return 0, fmt.Errorf("buka sync_run: %w", err)
	}

	return id, nil
}

// RunOutcome adalah hasil akhir satu putaran, ditulis ke sync_run saat ditutup.
//
// Dibungkus struct, bukan parameter berderet: angka-angka ini bertipe sama dan
// rawan tertukar posisi kalau diteruskan sebagai argumen biasa.
type RunOutcome struct {
	Status    string
	Pages     int
	Changes   int
	Snapshots int
	Error     *string

	// Missing berisi resource langganan yang tidak mengembalikan mutasi saat
	// bootstrap. Kosong pada incremental.
	Missing []string
}

// Finish menutup baris sync_run dengan hasil akhirnya.
func (s *RunStore) Finish(ctx context.Context, id int64, o RunOutcome) error {
	_, err := s.pool.Exec(ctx, `
		UPDATE qf_raw.sync_run
		SET status = $2, finished_at = now(),
		    pages_fetched = $3, changes_count = $4, snapshots_count = $5,
		    error = $6, missing_resources = $7
		WHERE id = $1
	`, id, o.Status, o.Pages, o.Changes, o.Snapshots, o.Error, o.Missing)
	if err != nil {
		return fmt.Errorf("tutup sync_run: %w", err)
	}

	return nil
}

// Recent membaca sejumlah putaran terakhir, terbaru dulu.
func (s *RunStore) Recent(ctx context.Context, limit int) ([]Run, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT id, environment, mode, started_at, finished_at, status,
		       pages_fetched, changes_count, snapshots_count, error,
		       COALESCE(missing_resources, '{}')
		FROM qf_raw.sync_run
		ORDER BY id DESC
		LIMIT $1
	`, limit)
	if err != nil {
		return nil, fmt.Errorf("baca sync_run: %w", err)
	}
	defer rows.Close()

	var out []Run
	for rows.Next() {
		var r Run
		if err := rows.Scan(&r.ID, &r.Environment, &r.Mode, &r.StartedAt, &r.FinishedAt,
			&r.Status, &r.PagesFetched, &r.ChangesCount, &r.SnapshotsCount, &r.Error,
			&r.MissingResources); err != nil {
			return nil, fmt.Errorf("scan sync_run: %w", err)
		}
		out = append(out, r)
	}

	return out, rows.Err()
}
