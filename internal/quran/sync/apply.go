package sync

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
)

// Applier menerapkan mutasi ke qf_raw di dalam satu transaksi.
//
// Semua method menerima pgx.Tx dari pemanggil: penerapan mutasi, pengambilan
// snapshot, dan penyimpanan token harus berbagi transaksi yang sama supaya crash
// di tengah tidak meninggalkan data parsial.
type Applier struct{}

// NewApplier membuat applier.
func NewApplier() *Applier {
	return &Applier{}
}

// SnapshotRef adalah resource yang perlu diambil ulang snapshot-nya.
type SnapshotRef struct {
	ResourceGroup string
	ResourceID    string
	URL           string
}

// Apply menerapkan satu mutasi dan mengembalikan snapshot yang perlu diambil.
//
// Urutan panggil penting: pemanggil wajib mengurutkan mutasi berdasarkan
// Sequence sebelum memanggil ini. Urutan kedatangan halaman tidak menjamin
// urutan sequence, dan menerapkan ROW_UPDATE sebelum ROW_CREATE menghasilkan
// data yang salah tanpa error.
func (a *Applier) Apply(ctx context.Context, tx pgx.Tx, m Mutation, runID int64) (*SnapshotRef, error) {
	switch m.Type {
	case MutationResourceCreate, MutationResourceInvalidate:
		return a.applyResourceSnapshot(ctx, tx, m, runID)

	case MutationResourceDelete:
		return nil, a.applyResourceDelete(ctx, tx, m, runID)

	case MutationResourceUpdate:
		// Resource masih ada, hanya berubah. Tidak ada data yang perlu diubah;
		// catat kesegarannya saja.
		return nil, a.touchResource(ctx, tx, m, runID)

	case MutationRowCreate, MutationRowUpdate:
		return nil, a.applyRowUpsert(ctx, tx, m, runID)

	case MutationRowDelete:
		return nil, a.applyRowDelete(ctx, tx, m, runID)

	default:
		// Tipe baru dari QF tidak boleh menggagalkan seluruh siklus: datanya
		// akan tertangkap pada snapshot berikutnya. Dicatat supaya terlihat.
		return nil, a.logChange(ctx, tx, runID, "UNKNOWN:"+m.Type, m)
	}
}

// applyResourceSnapshot mendaftarkan resource untuk snapshot dan menandainya aktif.
func (a *Applier) applyResourceSnapshot(ctx context.Context, tx pgx.Tx, m Mutation, runID int64) (*SnapshotRef, error) {
	resourceID := m.resourceIDString()
	if resourceID == "" {
		return nil, fmt.Errorf("mutasi %s tanpa resource_id", m.Type)
	}

	_, err := tx.Exec(ctx, `
		INSERT INTO qf_raw.resource (resource_group, resource_id, status, last_change_at)
		VALUES ($1, $2, 'active', $3)
		ON CONFLICT (resource_group, resource_id) DO UPDATE SET
			status         = 'active',
			last_change_at = EXCLUDED.last_change_at
	`, m.ResourceGroup, resourceID, parseChangedAt(m.ChangedAt))
	if err != nil {
		return nil, fmt.Errorf("upsert resource %s:%s: %w", m.ResourceGroup, resourceID, err)
	}

	if err := a.logChange(ctx, tx, runID, m.Type, m); err != nil {
		return nil, err
	}

	// RESOURCE_UPDATE tidak membawa snapshot_url; kalau tidak ada, tidak ada
	// yang perlu diambil.
	if m.SnapshotURL == nil || *m.SnapshotURL == "" {
		return nil, nil
	}

	return &SnapshotRef{
		ResourceGroup: m.ResourceGroup,
		ResourceID:    resourceID,
		URL:           *m.SnapshotURL,
	}, nil
}

// applyResourceDelete menandai resource terhapus dan membuang barisnya.
func (a *Applier) applyResourceDelete(ctx context.Context, tx pgx.Tx, m Mutation, runID int64) error {
	resourceID := m.resourceIDString()

	_, err := tx.Exec(ctx, `
		UPDATE qf_raw.resource
		SET status = 'deleted', record_count = 0, last_change_at = $3
		WHERE resource_group = $1 AND resource_id = $2
	`, m.ResourceGroup, resourceID, parseChangedAt(m.ChangedAt))
	if err != nil {
		return fmt.Errorf("tandai resource terhapus %s:%s: %w", m.ResourceGroup, resourceID, err)
	}

	_, err = tx.Exec(ctx, `
		DELETE FROM qf_raw.record WHERE resource_group = $1 AND resource_id = $2
	`, m.ResourceGroup, resourceID)
	if err != nil {
		return fmt.Errorf("hapus record %s:%s: %w", m.ResourceGroup, resourceID, err)
	}

	return a.logChange(ctx, tx, runID, m.Type, m)
}

// touchResource mencatat bahwa resource berubah tanpa menyentuh datanya.
func (a *Applier) touchResource(ctx context.Context, tx pgx.Tx, m Mutation, runID int64) error {
	resourceID := m.resourceIDString()

	_, err := tx.Exec(ctx, `
		INSERT INTO qf_raw.resource (resource_group, resource_id, status, last_change_at)
		VALUES ($1, $2, 'active', $3)
		ON CONFLICT (resource_group, resource_id) DO UPDATE SET
			last_change_at = EXCLUDED.last_change_at
	`, m.ResourceGroup, resourceID, parseChangedAt(m.ChangedAt))
	if err != nil {
		return fmt.Errorf("sentuh resource %s:%s: %w", m.ResourceGroup, resourceID, err)
	}

	return a.logChange(ctx, tx, runID, m.Type, m)
}

// applyRowUpsert menulis satu baris record.
func (a *Applier) applyRowUpsert(ctx context.Context, tx pgx.Tx, m Mutation, runID int64) error {
	resourceID := m.resourceIDString()
	if m.RecordType == nil || m.RecordKey == nil {
		return fmt.Errorf("mutasi %s tanpa record_type/record_key", m.Type)
	}

	data := m.Data
	if len(data) == 0 || string(data) == "null" {
		// Tanpa data tidak ada yang bisa disimpan. Baris akan lengkap pada
		// snapshot berikutnya; mencatatnya lebih berguna daripada gagal.
		return a.logChange(ctx, tx, runID, m.Type+":NO_DATA", m)
	}

	_, err := tx.Exec(ctx, `
		INSERT INTO qf_raw.record (resource_group, resource_id, record_type, record_key, data, synced_at)
		VALUES ($1, $2, $3, $4, $5, now())
		ON CONFLICT (resource_group, resource_id, record_type, record_key) DO UPDATE SET
			data      = EXCLUDED.data,
			synced_at = EXCLUDED.synced_at
	`, m.ResourceGroup, resourceID, *m.RecordType, *m.RecordKey, data)
	if err != nil {
		return fmt.Errorf("upsert record %s:%s %s/%s: %w",
			m.ResourceGroup, resourceID, *m.RecordType, *m.RecordKey, err)
	}

	// record_count di qf_raw.resource sengaja tidak diperbarui di sini.
	// Menghitung ulang per baris berarti satu COUNT per mutasi; snapshot yang
	// menetapkan angka finalnya.
	return a.logChange(ctx, tx, runID, m.Type, m)
}

// applyRowDelete menghapus satu baris record.
func (a *Applier) applyRowDelete(ctx context.Context, tx pgx.Tx, m Mutation, runID int64) error {
	resourceID := m.resourceIDString()
	if m.RecordType == nil || m.RecordKey == nil {
		return fmt.Errorf("mutasi ROW_DELETE tanpa record_type/record_key")
	}

	_, err := tx.Exec(ctx, `
		DELETE FROM qf_raw.record
		WHERE resource_group = $1 AND resource_id = $2 AND record_type = $3 AND record_key = $4
	`, m.ResourceGroup, resourceID, *m.RecordType, *m.RecordKey)
	if err != nil {
		return fmt.Errorf("hapus record %s:%s %s/%s: %w",
			m.ResourceGroup, resourceID, *m.RecordType, *m.RecordKey, err)
	}

	return a.logChange(ctx, tx, runID, m.Type, m)
}

// logChange menulis satu baris change_log.
func (a *Applier) logChange(ctx context.Context, tx pgx.Tx, runID int64, changeType string, m Mutation) error {
	var recordType, recordKey *string
	recordType = m.RecordType
	recordKey = m.RecordKey

	_, err := tx.Exec(ctx, `
		INSERT INTO qf_raw.change_log
			(run_id, change_type, resource_group, resource_id, record_type, record_key, sequence)
		VALUES ($1, $2, $3, $4, $5, $6, $7)
	`, runID, changeType, m.ResourceGroup, m.resourceIDString(), recordType, recordKey, m.Sequence)
	if err != nil {
		return fmt.Errorf("catat change_log: %w", err)
	}

	return nil
}

// parseChangedAt membaca timestamp QF. Nilai yang tidak bisa dibaca menjadi
// waktu sekarang: kolomnya hanya penanda kesegaran, bukan data yang dipakai
// untuk keputusan.
func parseChangedAt(raw string) time.Time {
	if raw == "" {
		return time.Now()
	}
	for _, layout := range []string{time.RFC3339Nano, time.RFC3339, "2006-01-02T15:04:05Z"} {
		if t, err := time.Parse(layout, raw); err == nil {
			return t
		}
	}

	return time.Now()
}

// ApplySnapshot mengganti seluruh isi satu resource dengan snapshot QF.
//
// Snapshot adalah kondisi terkini saat diambil, bukan kondisi pada sequence
// tertentu. Karena itu seluruh baris lama diganti, bukan digabung: baris yang
// dihapus di QF tidak akan pernah muncul sebagai ROW_DELETE kalau kita hanya
// menempelkan hasil.
func (a *Applier) ApplySnapshot(ctx context.Context, tx pgx.Tx, ref SnapshotRef, records []SnapshotRecord, fetchedAt time.Time) error {
	if _, err := tx.Exec(ctx, `
		DELETE FROM qf_raw.record WHERE resource_group = $1 AND resource_id = $2
	`, ref.ResourceGroup, ref.ResourceID); err != nil {
		return fmt.Errorf("kosongkan record %s:%s: %w", ref.ResourceGroup, ref.ResourceID, err)
	}

	if len(records) > 0 {
		rows := make([][]any, 0, len(records))
		for _, r := range records {
			rows = append(rows, []any{ref.ResourceGroup, ref.ResourceID, r.RecordType, r.RecordKey, r.Data})
		}

		if _, err := tx.CopyFrom(ctx,
			pgx.Identifier{"qf_raw", "record"},
			[]string{"resource_group", "resource_id", "record_type", "record_key", "data"},
			&copyRows{rows: rows},
		); err != nil {
			return fmt.Errorf("isi record %s:%s: %w", ref.ResourceGroup, ref.ResourceID, err)
		}
	}

	_, err := tx.Exec(ctx, `
		UPDATE qf_raw.resource
		SET snapshot_at = $3, record_count = $4, status = 'active'
		WHERE resource_group = $1 AND resource_id = $2
	`, ref.ResourceGroup, ref.ResourceID, fetchedAt, len(records))
	if err != nil {
		return fmt.Errorf("perbarui resource %s:%s: %w", ref.ResourceGroup, ref.ResourceID, err)
	}

	return nil
}

// SnapshotRecord adalah satu baris dari response snapshot QF.
type SnapshotRecord struct {
	RecordType string
	RecordKey  string
	Data       []byte
}

// copyRows mengadaptasi [][]any ke antarmuka CopyFromSource.
type copyRows struct {
	rows [][]any
	idx  int
}

func (c *copyRows) Next() bool {
	c.idx++
	return c.idx <= len(c.rows)
}

func (c *copyRows) Values() ([]any, error) {
	return c.rows[c.idx-1], nil
}

func (c *copyRows) Err() error { return nil }
