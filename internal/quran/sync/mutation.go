package sync

import (
	"encoding/json"
	"fmt"
	"strings"
)

// Tipe mutasi yang dikenal QF.
const (
	MutationResourceCreate     = "RESOURCE_CREATE"
	MutationResourceUpdate     = "RESOURCE_UPDATE"
	MutationResourceDelete     = "RESOURCE_DELETE"
	MutationResourceInvalidate = "RESOURCE_INVALIDATE"
	MutationRowCreate          = "ROW_CREATE"
	MutationRowUpdate          = "ROW_UPDATE"
	MutationRowDelete          = "ROW_DELETE"
)

// Mutation adalah satu perubahan dari halaman sync.
//
// Field-nya sengaja longgar (pointer/nullable): QF mengisi hanya sebagian field
// tergantung tipe mutasi. RESOURCE_* membawa snapshot_url dan record_type null;
// ROW_* membawa record_key dan data tanpa snapshot_url.
type Mutation struct {
	Type              string          `json:"type"`
	Sequence          int64           `json:"sequence"`
	ResourceGroup     string          `json:"resource_group"`
	ResourceID        any             `json:"resource_id"`
	ResourceContentID *int            `json:"resource_content_id"`
	RecordType        *string         `json:"record_type"`
	RecordKey         *string         `json:"record_key"`
	SourceRecordID    any             `json:"source_record_id"`
	SnapshotURL       *string         `json:"snapshot_url"`
	ChangedAt         string          `json:"changed_at"`
	UnavailableReason *string         `json:"unavailable_reason"`
	Data              json.RawMessage `json:"data"`
}

// resourceIDString menormalkan resource_id yang bisa berupa angka atau string.
// QF mengirim int untuk resource biasa, tapi skema qf_raw menyimpannya sebagai
// text karena tidak semua group memakai angka.
func (m Mutation) resourceIDString() string {
	switch v := m.ResourceID.(type) {
	case nil:
		return ""
	case string:
		return v
	case float64:
		// JSON number -> float64. Bulatkan supaya 1 menjadi "1", bukan "1e+00".
		if v == float64(int64(v)) {
			return fmt.Sprintf("%d", int64(v))
		}
		return fmt.Sprintf("%v", v)
	default:
		return fmt.Sprintf("%v", v)
	}
}

// SyncPage adalah satu halaman response /resources/sync.
type SyncPage struct {
	HasMore           bool       `json:"has_more"`
	Mutations         []Mutation `json:"mutations"`
	NextPageURL       *string    `json:"next_page_url"`
	NextSyncToken     string     `json:"next_sync_token"`
	SyncUntilSequence int64      `json:"sync_until_sequence"`
}

// syncResponse adalah pembungkus { "sync": { ... } }.
type syncResponse struct {
	Sync SyncPage `json:"sync"`
}

// ParseSyncPage membaca body /resources/sync.
func ParseSyncPage(body []byte) (SyncPage, error) {
	var wrapped syncResponse
	if err := json.Unmarshal(body, &wrapped); err != nil {
		return SyncPage{}, fmt.Errorf("parse sync page: %w", err)
	}

	return wrapped.Sync, nil
}

// isResourceMutation melaporkan apakah mutasi menyentuh level resource.
func (m Mutation) isResourceMutation() bool {
	return strings.HasPrefix(m.Type, "RESOURCE_")
}

// isRowMutation melaporkan apakah mutasi menyentuh satu baris data.
func (m Mutation) isRowMutation() bool {
	return strings.HasPrefix(m.Type, "ROW_")
}
