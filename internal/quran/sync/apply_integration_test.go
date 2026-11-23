package sync

import (
	"context"
	"os"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
)

// poolUji membuka koneksi ke database uji. Test ini dilewati kalau
// DATABASE_URL tidak diset, supaya `go test ./...` tetap jalan tanpa database.
func poolUji(t *testing.T) *pgxpool.Pool {
	t.Helper()

	url := os.Getenv("DATABASE_URL")
	if url == "" {
		t.Skip("DATABASE_URL tidak diset; lewati test integrasi")
	}

	pool, err := pgxpool.New(context.Background(), url)
	if err != nil {
		t.Fatalf("koneksi: %v", err)
	}
	t.Cleanup(pool.Close)

	return pool
}

// resourceUji memakai id resource yang tidak dipakai data sungguhan supaya test
// tidak menyentuh baris hasil sync nyata.
const resourceUji = "999999"

const groupUji = "_test_sync"

// bersihkan menghapus sisa data test.
func bersihkan(t *testing.T, pool *pgxpool.Pool) {
	t.Helper()

	ctx := context.Background()
	for _, q := range []string{
		`DELETE FROM qf_raw.record WHERE resource_group = '` + groupUji + `'`,
		`DELETE FROM qf_raw.change_log WHERE resource_group = '` + groupUji + `'`,
		`DELETE FROM qf_raw.resource WHERE resource_group = '` + groupUji + `'`,
	} {
		if _, err := pool.Exec(ctx, q); err != nil {
			t.Fatalf("bersihkan: %v", err)
		}
	}
}

func TestApplyRowMutationsInSequenceOrder(t *testing.T) {
	pool := poolUji(t)
	bersihkan(t, pool)
	t.Cleanup(func() { bersihkan(t, pool) })

	ctx := context.Background()

	// Urutan kedatangan sengaja diacak: DELETE lalu CREATE dengan kunci sama.
	// Kalau diterapkan sesuai urutan arrival, barisnya hilang; kalau sesuai
	// sequence, barisnya ada dengan data terbaru.
	mutasi := []Mutation{
		{
			Type: MutationRowDelete, Sequence: 20, ResourceGroup: groupUji,
			ResourceID: float64(999999), RecordType: ptr("verse"), RecordKey: ptr("1:1"),
		},
		{
			Type: MutationRowCreate, Sequence: 10, ResourceGroup: groupUji,
			ResourceID: float64(999999), RecordType: ptr("verse"), RecordKey: ptr("1:1"),
			Data: []byte(`{"text":"lama"}`),
		},
		{
			Type: MutationRowUpdate, Sequence: 30, ResourceGroup: groupUji,
			ResourceID: float64(999999), RecordType: ptr("verse"), RecordKey: ptr("1:1"),
			Data: []byte(`{"text":"baru"}`),
		},
	}

	// Resource harus ada lebih dulu karena record tidak punya FK ke resource,
	// tapi record_count di resource diharapkan konsisten.
	if _, err := pool.Exec(ctx, `
		INSERT INTO qf_raw.resource (resource_group, resource_id, status)
		VALUES ($1, $2, 'active')
	`, groupUji, resourceUji); err != nil {
		t.Fatal(err)
	}

	// Urutkan seperti worker melakukannya.
	urut := make([]Mutation, len(mutasi))
	copy(urut, mutasi)
	sortMutations(urut)

	runID := int64(0)
	if err := pool.QueryRow(ctx, `
		INSERT INTO qf_raw.sync_run (environment, mode, status) VALUES ('test', 'incremental', 'running')
		RETURNING id
	`).Scan(&runID); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		// change_log merujuk sync_run lewat FK, jadi harus dihapus lebih dulu.
		_, _ = pool.Exec(context.Background(), `DELETE FROM qf_raw.change_log WHERE run_id = $1`, runID)
		_, _ = pool.Exec(context.Background(), `DELETE FROM qf_raw.sync_run WHERE id = $1`, runID)
	})

	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	ap := NewApplier()
	for _, m := range urut {
		if _, err := ap.Apply(ctx, tx, m, runID); err != nil {
			t.Fatalf("apply %s: %v", m.Type, err)
		}
	}
	if err := tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}

	var data string
	if err := pool.QueryRow(ctx, `
		SELECT data->>'text' FROM qf_raw.record
		WHERE resource_group = $1 AND resource_id = $2 AND record_type = 'verse' AND record_key = '1:1'
	`, groupUji, resourceUji).Scan(&data); err != nil {
		t.Fatalf("baris tidak ditemukan: %v", err)
	}

	if data != "baru" {
		t.Fatalf("data = %q, mau \"baru\" (mutasi harus diterapkan urut sequence)", data)
	}
}

func TestApplyRollbackLeavesNoRows(t *testing.T) {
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

	runID := int64(0)
	if err := pool.QueryRow(ctx, `
		INSERT INTO qf_raw.sync_run (environment, mode, status) VALUES ('test', 'incremental', 'running')
		RETURNING id
	`).Scan(&runID); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		// change_log merujuk sync_run lewat FK, jadi harus dihapus lebih dulu.
		_, _ = pool.Exec(context.Background(), `DELETE FROM qf_raw.change_log WHERE run_id = $1`, runID)
		_, _ = pool.Exec(context.Background(), `DELETE FROM qf_raw.sync_run WHERE id = $1`, runID)
	})

	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}

	ap := NewApplier()
	_, err = ap.Apply(ctx, tx, Mutation{
		Type: MutationRowCreate, Sequence: 1, ResourceGroup: groupUji,
		ResourceID: float64(999999), RecordType: ptr("verse"), RecordKey: ptr("2:1"),
		Data: []byte(`{"text":"akan dibatalkan"}`),
	}, runID)
	if err != nil {
		t.Fatal(err)
	}

	// Simulasikan crash di tengah sync.
	if err := tx.Rollback(ctx); err != nil {
		t.Fatal(err)
	}

	var n int
	if err := pool.QueryRow(ctx, `
		SELECT count(*) FROM qf_raw.record WHERE resource_group = $1
	`, groupUji).Scan(&n); err != nil {
		t.Fatal(err)
	}

	if n != 0 {
		t.Fatalf("rollback meninggalkan %d baris, seharusnya 0", n)
	}
}

func TestApplyRejectsRowWithoutKey(t *testing.T) {
	pool := poolUji(t)
	ctx := context.Background()

	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	ap := NewApplier()
	_, err = ap.Apply(ctx, tx, Mutation{
		Type: MutationRowCreate, Sequence: 1, ResourceGroup: groupUji,
		ResourceID: float64(999999),
	}, 0)

	if err == nil {
		t.Fatal("ROW_CREATE tanpa record_type/record_key harus gagal")
	}
}

// sortMutations mengurutkan mutasi berdasarkan sequence, seperti worker.
func sortMutations(ms []Mutation) {
	for i := 1; i < len(ms); i++ {
		for j := i; j > 0 && ms[j].Sequence < ms[j-1].Sequence; j-- {
			ms[j], ms[j-1] = ms[j-1], ms[j]
		}
	}
}
