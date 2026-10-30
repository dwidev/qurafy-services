package sync

import (
	"encoding/json"
	"fmt"
	"strings"
)

// SnapshotSource mengambil isi snapshot dari QF.
type SnapshotSource interface {
	GetRaw(path string) ([]byte, error)
}

// Snapshotter mengambil dan membaca snapshot.
type Snapshotter struct {
	client SnapshotSource
	origin string
}

// NewSnapshotter membuat pengambil snapshot.
//
// origin adalah skema+host dari base URL environment yang dipakai, mis.
// "https://apis.quran.foundation". snapshot_url dari QF berupa path relatif
// ("/api/v4/resources/snapshots/quran_core/1") dan harus ditempel ke host yang
// SAMA yang mengembalikannya — bukan ke base URL kita yang sudah memuat
// /content/api/v4. Kesalahan ini pernah membuat semua snapshot production
// tampak 404.
func NewSnapshotter(client SnapshotSource, baseURL string) *Snapshotter {
	return &Snapshotter{client: client, origin: originOf(baseURL)}
}

// originOf mengambil "scheme://host" dari sebuah URL.
func originOf(raw string) string {
	idx := strings.Index(raw, "://")
	if idx < 0 {
		return ""
	}
	rest := raw[idx+3:]
	if slash := strings.IndexByte(rest, '/'); slash >= 0 {
		return raw[:idx+3+slash]
	}

	return raw
}

// ResolveURL mengubah snapshot_url dari QF menjadi URL absolut.
func (s *Snapshotter) ResolveURL(snapshotURL string) string {
	if strings.HasPrefix(snapshotURL, "http") {
		return snapshotURL
	}

	// Path dari QF sudah memuat /api/v4, sedangkan konten dilayani di bawah
	// /content. Origin saja, tanpa base URL kita.
	path := snapshotURL
	if !strings.HasPrefix(path, "/content/") {
		path = "/content" + path
	}

	return s.origin + path
}

// Fetch mengambil satu snapshot dan mengembalikan baris-barisnya.
//
// Bentuk baris snapshot TIDAK seragam, sudah diverifikasi ke production:
//
//	quran_core:1                   -> punya record_type ("verse", "word", ...)
//	mushafs:2                      -> punya record_type ("mushaf_page", ...)
//	chapter_recitations:2          -> punya record_type ("chapter_audio_file")
//	translations:33                -> TIDAK punya record_type
//	word_by_word_transliterations  -> TIDAK punya record_type
//
// Untuk yang tidak punya, nama resource group dipakai sebagai record_type.
// `record_key` juga tidak pernah diisi pada snapshot — kunci diambil dari `id`.
func (s *Snapshotter) Fetch(snapshotURL, resourceGroup string) ([]SnapshotRecord, error) {
	body, err := s.client.GetRaw(s.ResolveURL(snapshotURL))
	if err != nil {
		return nil, fmt.Errorf("ambil snapshot %s: %w", snapshotURL, err)
	}

	var snap struct {
		Records []json.RawMessage `json:"records"`
	}
	if err := json.Unmarshal(body, &snap); err != nil {
		return nil, fmt.Errorf("parse snapshot %s: %w", snapshotURL, err)
	}

	out := make([]SnapshotRecord, 0, len(snap.Records))
	for i, raw := range snap.Records {
		var meta struct {
			RecordType string `json:"record_type"`
			RecordKey  any    `json:"record_key"`
			ID         any    `json:"id"`
		}
		if err := json.Unmarshal(raw, &meta); err != nil {
			return nil, fmt.Errorf("snapshot %s: record ke-%d: %w", snapshotURL, i, err)
		}

		// record_key diutamakan kalau ada; kalau null (kondisi normal), pakai id.
		key := keyToString(meta.RecordKey)
		if key == "" {
			key = keyToString(meta.ID)
		}
		if key == "" {
			return nil, fmt.Errorf("snapshot %s: record ke-%d tanpa record_key maupun id", snapshotURL, i)
		}

		// Sebagian resource tidak menyertakan record_type per baris; di situ
		// seluruh isi snapshot adalah satu tipe data.
		tipe := meta.RecordType
		if tipe == "" {
			tipe = resourceGroup
		}

		out = append(out, SnapshotRecord{
			RecordType: tipe,
			RecordKey:  key,
			Data:       raw,
		})
	}

	return out, nil
}

// keyToString menormalkan record_key yang bisa berupa angka atau string.
func keyToString(v any) string {
	switch k := v.(type) {
	case nil:
		return ""
	case string:
		return k
	case float64:
		if k == float64(int64(k)) {
			return fmt.Sprintf("%d", int64(k))
		}
		return fmt.Sprintf("%v", k)
	case bool:
		return fmt.Sprintf("%v", k)
	default:
		return fmt.Sprintf("%v", k)
	}
}
