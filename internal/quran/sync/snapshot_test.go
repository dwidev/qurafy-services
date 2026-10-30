package sync

import (
	"encoding/json"
	"errors"
	"testing"
)

func TestParseSyncPage(t *testing.T) {
	body := []byte(`{
	  "sync": {
	    "has_more": false,
	    "mutations": [
	      {
	        "type": "RESOURCE_CREATE",
	        "sequence": 547627,
	        "resource_group": "quran_core",
	        "resource_id": 1,
	        "snapshot_url": "/api/v4/resources/snapshots/quran_core/1",
	        "record_type": null,
	        "record_key": null,
	        "changed_at": "2026-10-16T05:55:45Z"
	      }
	    ],
	    "next_page_url": null,
	    "next_sync_token": "abc123",
	    "sync_until_sequence": 548738
	  }
	}`)

	page, err := ParseSyncPage(body)
	if err != nil {
		t.Fatal(err)
	}

	if page.NextSyncToken != "abc123" {
		t.Fatalf("token salah: %q", page.NextSyncToken)
	}
	if len(page.Mutations) != 1 {
		t.Fatalf("jumlah mutasi salah: %d", len(page.Mutations))
	}

	m := page.Mutations[0]
	if m.Sequence != 547627 {
		t.Fatalf("sequence salah: %d", m.Sequence)
	}
	// resource_id datang sebagai JSON number, harus dinormalkan ke "1" bukan "1e+06".
	if got := m.resourceIDString(); got != "1" {
		t.Fatalf("resource_id salah: %q", got)
	}
	if m.SnapshotURL == nil || *m.SnapshotURL == "" {
		t.Fatal("snapshot_url tidak terbaca")
	}
}

func TestParseSyncPageRowMutation(t *testing.T) {
	body := []byte(`{
	  "sync": {
	    "has_more": true,
	    "next_page_url": "/api/v4/resources/sync?page=2",
	    "next_sync_token": "tok",
	    "mutations": [
	      {
	        "type": "ROW_UPDATE",
	        "sequence": 10,
	        "resource_group": "translations",
	        "resource_id": 33,
	        "record_type": "translation",
	        "record_key": "1:1",
	        "data": {"id": 181444, "text": "Bismillah"}
	      }
	    ]
	  }
	}`)

	page, err := ParseSyncPage(body)
	if err != nil {
		t.Fatal(err)
	}

	m := page.Mutations[0]
	if !m.isRowMutation() {
		t.Fatal("mutasi ROW_UPDATE harus dikenali sebagai row mutation")
	}
	if m.RecordType == nil || *m.RecordType != "translation" {
		t.Fatalf("record_type salah: %v", m.RecordType)
	}
	if m.RecordKey == nil || *m.RecordKey != "1:1" {
		t.Fatalf("record_key salah: %v", m.RecordKey)
	}

	var data map[string]any
	if err := json.Unmarshal(m.Data, &data); err != nil {
		t.Fatalf("data tidak valid: %v", err)
	}
	if data["text"] != "Bismillah" {
		t.Fatalf("data salah: %v", data)
	}
}

func TestParseSyncPageRejectsGarbage(t *testing.T) {
	if _, err := ParseSyncPage([]byte(`bukan json`)); err == nil {
		t.Fatal("JSON rusak harus gagal")
	}
}

type fakeSource struct {
	bodies map[string][]byte
	err    error
	called *[]string
}

func (f *fakeSource) GetRaw(path string) ([]byte, error) {
	if f.called != nil {
		*f.called = append(*f.called, path)
	}
	if f.err != nil {
		return nil, f.err
	}
	body, ok := f.bodies[path]
	if !ok {
		return nil, errors.New("path tidak dikenal: " + path)
	}

	return body, nil
}

func TestSnapshotResolveURLKeepsEnvironment(t *testing.T) {
	// snapshot_url dari QF adalah path relatif yang sudah memuat /api/v4.
	// Yang dipakai hanya origin, bukan base URL kita yang berakhiran
	// /content/api/v4 — kalau digabung, path jadi berlipat dan 404.
	s := NewSnapshotter(&fakeSource{}, "https://apis.quran.foundation/content/api/v4")

	got := s.ResolveURL("/api/v4/resources/snapshots/quran_core/1")
	want := "https://apis.quran.foundation/content/api/v4/resources/snapshots/quran_core/1"

	if got != want {
		t.Fatalf("URL salah:\n dapat %s\n mau   %s", got, want)
	}
}

func TestSnapshotResolveURLPrelive(t *testing.T) {
	s := NewSnapshotter(&fakeSource{}, "https://apis-prelive.quran.foundation/content/api/v4")

	got := s.ResolveURL("/api/v4/resources/snapshots/translations/33")
	want := "https://apis-prelive.quran.foundation/content/api/v4/resources/snapshots/translations/33"

	if got != want {
		t.Fatalf("URL prelive salah:\n dapat %s\n mau   %s", got, want)
	}
}

func TestSnapshotResolveURLAbsolutePassesThrough(t *testing.T) {
	s := NewSnapshotter(&fakeSource{}, "https://apis.quran.foundation/content/api/v4")
	absolute := "https://contoh.test/snap"

	if got := s.ResolveURL(absolute); got != absolute {
		t.Fatalf("URL absolut diubah: %s", got)
	}
}

func TestSnapshotFetchUsesIDAsKey(t *testing.T) {
	// Bentuk nyata dari production: record_key null, kunci ada di id.
	body := []byte(`{
	  "records": [
	    {"id": 181444, "record_type": "translation", "text": "Bismillah"},
	    {"id": 181445, "record_type": "translation", "text": "Alhamdulillah"}
	  ]
	}`)

	src := &fakeSource{bodies: map[string][]byte{
		"https://apis.quran.foundation/content/api/v4/resources/snapshots/translations/33": body,
	}}
	s := NewSnapshotter(src, "https://apis.quran.foundation/content/api/v4")

	records, err := s.Fetch("/api/v4/resources/snapshots/translations/33", "translations")
	if err != nil {
		t.Fatal(err)
	}

	if len(records) != 2 {
		t.Fatalf("jumlah record salah: %d", len(records))
	}
	if records[0].RecordKey != "181444" {
		t.Fatalf("record_key salah: %q", records[0].RecordKey)
	}
	if records[0].RecordType != "translation" {
		t.Fatalf("record_type salah: %q", records[0].RecordType)
	}

	var data map[string]any
	if err := json.Unmarshal(records[0].Data, &data); err != nil {
		t.Fatal(err)
	}
	if data["text"] != "Bismillah" {
		t.Fatalf("data tidak tersimpan utuh: %v", data)
	}
}

func TestSnapshotFetchPrefersRecordKey(t *testing.T) {
	body := []byte(`{"records":[{"id": 5, "record_key": "1:1", "record_type": "verse"}]}`)
	src := &fakeSource{bodies: map[string][]byte{
		"https://apis.quran.foundation/content/api/v4/x": body,
	}}
	s := NewSnapshotter(src, "https://apis.quran.foundation/content/api/v4")

	records, err := s.Fetch("/api/v4/x", "translations")
	if err != nil {
		t.Fatal(err)
	}
	if records[0].RecordKey != "1:1" {
		t.Fatalf("record_key harus diutamakan: %q", records[0].RecordKey)
	}
}

func TestSnapshotFetchRejectsRecordWithoutKey(t *testing.T) {
	body := []byte(`{"records":[{"record_type": "verse"}]}`)
	src := &fakeSource{bodies: map[string][]byte{
		"https://apis.quran.foundation/content/api/v4/x": body,
	}}
	s := NewSnapshotter(src, "https://apis.quran.foundation/content/api/v4")

	if _, err := s.Fetch("/api/v4/x", "translations"); err == nil {
		t.Fatal("record tanpa kunci harus gagal, bukan disimpan dengan kunci kosong")
	}
}

func TestSnapshotFetchFallsBackToResourceGroupAsType(t *testing.T) {
	// Snapshot translations/word_by_word_* tidak menyertakan record_type.
	body := []byte(`{"records":[{"id": 181444, "text": "Bismillah"}]}`)
	src := &fakeSource{bodies: map[string][]byte{
		"https://apis.quran.foundation/content/api/v4/x": body,
	}}
	s := NewSnapshotter(src, "https://apis.quran.foundation/content/api/v4")

	records, err := s.Fetch("/api/v4/x", "translations")
	if err != nil {
		t.Fatal(err)
	}
	if records[0].RecordType != "translations" {
		t.Fatalf("record_type = %q, mau \"translations\"", records[0].RecordType)
	}
}

func TestKeyToString(t *testing.T) {
	cases := []struct {
		in   any
		want string
	}{
		{in: nil, want: ""},
		{in: "1:1", want: "1:1"},
		{in: float64(42), want: "42"},
		{in: float64(42.5), want: "42.5"},
	}

	for _, testCase := range cases {
		if got := keyToString(testCase.in); got != testCase.want {
			t.Fatalf("keyToString(%v) = %q, mau %q", testCase.in, got, testCase.want)
		}
	}
}
