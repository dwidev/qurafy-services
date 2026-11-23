package sync

import (
	"context"
	"testing"
	"time"
)

// TestWorkerCrashLeavesTokenAndRecordsUntouched mensimulasikan proses yang mati
// di tengah siklus: transaksi data tidak pernah commit.
//
// Yang harus benar setelahnya:
//  1. record tidak parsial (tidak ada baris dari siklus yang gagal),
//  2. sync_token TIDAK berubah — masih menunjuk posisi yang datanya lengkap.
func TestWorkerCrashLeavesTokenAndRecordsUntouched(t *testing.T) {
	pool := poolUji(t)
	bersihkan(t, pool)
	t.Cleanup(func() { bersihkan(t, pool) })

	ctx := context.Background()

	if _, err := pool.Exec(ctx, `
		INSERT INTO qf_raw.resource (resource_group, resource_id, status)
		VALUES ($1, $2, 'active')
	`, groupUji, resourceUji); err != nil {
		t.Fatal(err)
	}

	// State awal: token lama yang menunjuk posisi data lengkap.
	tokenLama := "token-lama"
	if _, err := pool.Exec(ctx, `
		INSERT INTO qf_raw.sync_state (environment, filter_hash, sync_token, last_success_at)
		VALUES ('test-crash', 'hash', $1, now())
		ON CONFLICT (environment) DO UPDATE SET sync_token = EXCLUDED.sync_token
	`, tokenLama); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = pool.Exec(context.Background(), `DELETE FROM qf_raw.sync_state WHERE environment = 'test-crash'`)
	})

	runID := int64(0)
	if err := pool.QueryRow(ctx, `
		INSERT INTO qf_raw.sync_run (environment, mode, status) VALUES ('test-crash', 'incremental', 'running')
		RETURNING id
	`).Scan(&runID); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		// change_log merujuk sync_run lewat FK, jadi harus dihapus lebih dulu.
		_, _ = pool.Exec(context.Background(), `DELETE FROM qf_raw.change_log WHERE run_id = $1`, runID)
		_, _ = pool.Exec(context.Background(), `DELETE FROM qf_raw.sync_run WHERE id = $1`, runID)
	})

	// Buka transaksi, terapkan mutasi, lalu berhenti tanpa commit.
	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}

	ap := NewApplier()
	if _, err := ap.Apply(ctx, tx, Mutation{
		Type: MutationRowCreate, Sequence: 1, ResourceGroup: groupUji,
		ResourceID: float64(999999), RecordType: ptr("verse"), RecordKey: ptr("3:1"),
		Data: []byte(`{"text":"tidak boleh tersimpan"}`),
	}, runID); err != nil {
		t.Fatal(err)
	}

	// "proses mati" — transaksi dibatalkan paksa.
	if err := tx.Rollback(ctx); err != nil {
		t.Fatal(err)
	}

	// 1. Tidak ada record parsial.
	var n int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM qf_raw.record WHERE resource_group = $1`, groupUji).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 0 {
		t.Fatalf("crash meninggalkan %d record, seharusnya 0", n)
	}

	// 2. Token lama utuh.
	var token string
	if err := pool.QueryRow(ctx, `
		SELECT sync_token FROM qf_raw.sync_state WHERE environment = 'test-crash'
	`).Scan(&token); err != nil {
		t.Fatal(err)
	}
	if token != tokenLama {
		t.Fatalf("token berubah saat crash: %q, seharusnya %q", token, tokenLama)
	}
}

// TestSaveFailureKeepsToken memastikan pencatatan kegagalan tidak menimpa token.
func TestSaveFailureKeepsToken(t *testing.T) {
	pool := poolUji(t)
	ctx := context.Background()

	tokenLama := "token-posisi-benar"
	if _, err := pool.Exec(ctx, `
		INSERT INTO qf_raw.sync_state (environment, filter_hash, sync_token, last_success_at)
		VALUES ('test-fail', 'hash', $1, now())
		ON CONFLICT (environment) DO UPDATE SET sync_token = EXCLUDED.sync_token
	`, tokenLama); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = pool.Exec(context.Background(), `DELETE FROM qf_raw.sync_state WHERE environment = 'test-fail'`)
	})

	store := NewStateStore(pool)
	if err := store.SaveFailure(ctx, "test-fail", "jaringan putus", time.Now()); err != nil {
		t.Fatal(err)
	}

	st, err := store.Load(ctx, "test-fail")
	if err != nil {
		t.Fatal(err)
	}

	if st.SyncToken == nil || *st.SyncToken != tokenLama {
		t.Fatalf("SaveFailure menimpa token: %v", st.SyncToken)
	}
	if st.LastError == nil || *st.LastError != "jaringan putus" {
		t.Fatalf("pesan error tidak tercatat: %v", st.LastError)
	}
}
