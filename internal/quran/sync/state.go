package sync

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// State adalah checkpoint sync untuk satu environment.
type State struct {
	Environment   string
	FilterHash    string
	SyncToken     *string
	LastSuccessAt *time.Time
	LastAttemptAt *time.Time
	LastError     *string
}

// StateStore membaca dan menulis qf_raw.sync_state.
type StateStore struct {
	pool *pgxpool.Pool
}

// NewStateStore membuat store di atas pool yang diberikan.
func NewStateStore(pool *pgxpool.Pool) *StateStore {
	return &StateStore{pool: pool}
}

// Load membaca state satu environment. Mengembalikan State kosong (bukan error)
// kalau belum pernah sync — itu kondisi normal pada putaran pertama.
func (s *StateStore) Load(ctx context.Context, environment string) (State, error) {
	var st State
	err := s.pool.QueryRow(ctx, `
		SELECT environment, filter_hash, sync_token, last_success_at, last_attempt_at, last_error
		FROM qf_raw.sync_state
		WHERE environment = $1
	`, environment).Scan(
		&st.Environment, &st.FilterHash, &st.SyncToken,
		&st.LastSuccessAt, &st.LastAttemptAt, &st.LastError,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return State{Environment: environment}, nil
	}
	if err != nil {
		return State{}, fmt.Errorf("baca sync_state: %w", err)
	}

	return st, nil
}

// LoadSubscriptions membaca resource yang aktif dari qf_raw.sync_subscription.
func (s *StateStore) LoadSubscriptions(ctx context.Context) ([]Subscription, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT resource_group, resource_id
		FROM qf_raw.sync_subscription
		WHERE enabled
		ORDER BY resource_group, resource_id
	`)
	if err != nil {
		return nil, fmt.Errorf("baca sync_subscription: %w", err)
	}
	defer rows.Close()

	var out []Subscription
	for rows.Next() {
		var sub Subscription
		if err := rows.Scan(&sub.ResourceGroup, &sub.ResourceID); err != nil {
			return nil, fmt.Errorf("scan sync_subscription: %w", err)
		}
		out = append(out, sub)
	}

	return out, rows.Err()
}

// NeedsBootstrap melaporkan apakah siklus ini harus bootstrap penuh.
//
// Dua sebabnya: belum pernah sync sama sekali, atau daftar resource berubah.
// Kalau filter berubah tanpa bootstrap, baris milik resource yang dihapus tidak
// akan pernah diformalkan lewat perubahan inkremental — mereka hanya akan
// tertinggal sebagai data basi.
func NeedsBootstrap(state State, filter Filter) bool {
	if state.SyncToken == nil || *state.SyncToken == "" {
		return true
	}

	return state.FilterHash != filter.Hash
}

// SaveSuccess menyimpan checkpoint setelah siklus berhasil.
//
// Dipanggil di dalam transaksi yang sama dengan penerapan mutasi, jadi token
// hanya tersimpan kalau datanya juga tersimpan.
func (s *StateStore) SaveSuccess(ctx context.Context, tx pgx.Tx, environment, filterHash, token string, at time.Time) error {
	_, err := tx.Exec(ctx, `
		INSERT INTO qf_raw.sync_state
			(environment, filter_hash, sync_token, last_success_at, last_attempt_at, last_error)
		VALUES ($1, $2, $3, $4, $4, NULL)
		ON CONFLICT (environment) DO UPDATE SET
			filter_hash     = EXCLUDED.filter_hash,
			sync_token      = EXCLUDED.sync_token,
			last_success_at = EXCLUDED.last_success_at,
			last_attempt_at = EXCLUDED.last_attempt_at,
			last_error      = NULL
	`, environment, filterHash, token, at)
	if err != nil {
		return fmt.Errorf("simpan sync_state: %w", err)
	}

	return nil
}

// SaveFailure mencatat kegagalan TANPA menyentuh sync_token.
//
// Token lama adalah posisi terakhir yang datanya benar-benar diterapkan.
// Menimpanya dengan token dari percobaan yang gagal akan melewati mutasi yang
// belum sempat disimpan.
func (s *StateStore) SaveFailure(ctx context.Context, environment, message string, at time.Time) error {
	_, err := s.pool.Exec(ctx, `
		INSERT INTO qf_raw.sync_state
			(environment, filter_hash, last_attempt_at, last_error)
		VALUES ($1, '', $2, $3)
		ON CONFLICT (environment) DO UPDATE SET
			last_attempt_at = EXCLUDED.last_attempt_at,
			last_error      = EXCLUDED.last_error
	`, environment, at, message)
	if err != nil {
		return fmt.Errorf("catat kegagalan sync_state: %w", err)
	}

	return nil
}
