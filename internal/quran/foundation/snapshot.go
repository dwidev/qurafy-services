package foundation

import (
	"encoding/json"
	"fmt"
)

// Record adalah satu record dari snapshot QF. Field bervariasi per
// record_type, jadi disimpan sebagai map mentah.
type Record map[string]any

// RecordType mengembalikan record_type dari record.
func (r Record) RecordType() string {
	s, _ := r["record_type"].(string)
	return s
}

// Int mengambil nilai int dari record. JSON number di-decode sebagai float64.
func (r Record) Int(key string) (int, bool) {
	v, ok := r[key]
	if !ok {
		return 0, false
	}
	switch n := v.(type) {
	case float64:
		return int(n), true
	case int:
		return n, true
	case json.Number:
		i, err := n.Int64()
		if err != nil {
			return 0, false
		}
		return int(i), true
	}
	return 0, false
}

// String mengambil nilai string dari record.
func (r Record) String(key string) string {
	s, _ := r[key].(string)
	return s
}

// Snapshot adalah hasil GET /resources/snapshots/{group}/{id}.
type Snapshot struct {
	ResourceGroup string   `json:"resource_group"`
	ResourceID    int      `json:"resource_id"`
	SchemaVersion int      `json:"schema_version"`
	SyncSequence  int      `json:"sync_sequence"`
	Records       []Record `json:"records"`
}

// CountByType menghitung jumlah record per record_type.
func (s *Snapshot) CountByType() map[string]int {
	out := make(map[string]int, 8)
	for _, r := range s.Records {
		out[r.RecordType()]++
	}
	return out
}

// FirstByType mengembalikan record pertama untuk tiap record_type.
func (s *Snapshot) FirstByType() map[string]Record {
	out := make(map[string]Record, 8)
	for _, r := range s.Records {
		t := r.RecordType()
		if _, ok := out[t]; !ok {
			out[t] = r
		}
	}
	return out
}

// FetchSnapshot mengambil snapshot satu resource.
func (c *Client) FetchSnapshot(group string, id int) (*Snapshot, error) {
	path := fmt.Sprintf("/resources/snapshots/%s/%d", group, id)
	var snap Snapshot
	if err := c.GetJSON(path, &snap); err != nil {
		return nil, err
	}
	return &snap, nil
}
