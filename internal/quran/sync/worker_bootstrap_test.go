package sync

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"net/url"
	"strings"
	"testing"
)

// testLogger mengembalikan logger yang membuang output, supaya test tidak
// berisik tanpa perlu nil-check di setiap pemanggilan.
func testLogger() *slog.Logger {
	return slog.New(slog.NewTextHandler(io.Discard, nil))
}

// fakeSyncServer meniru perilaku QF yang sebenarnya: bootstrap hanya
// mengembalikan SATU RESOURCE_CREATE per request, yaitu resource terakhir yang
// diminta. Ini meniru production, bukan perilaku ideal.
type fakeSyncServer struct {
	calls []string

	// absen berisi resource yang TIDAK ada di server ini. Meniru prelive, yang
	// hanya punya 9 dari 14 resource langganan.
	absen map[string]bool
}

func (f *fakeSyncServer) GetRaw(path string) ([]byte, error) {
	f.calls = append(f.calls, path)

	// Ambil resource terakhir dari parameter resources, seperti QF: hanya
	// resource itu yang dikembalikan pada bootstrap.
	idx := strings.Index(path, "?")
	values, err := url.ParseQuery(path[idx+1:])
	if err != nil {
		return nil, err
	}
	resources := values["resources"]
	if len(resources) == 0 {
		return nil, fmt.Errorf("request tanpa resources: %s", path)
	}

	group, id, _ := strings.Cut(resources[len(resources)-1], ":")

	if f.absen[group+":"+id] {
		// Resource tidak ada: QF membalas 200 dengan mutations kosong, bukan error.
		return []byte(`{"sync":{"has_more":false,"mutations":[],"next_page_url":null,"next_sync_token":"tok-absen"}}`), nil
	}

	return fmt.Appendf(nil, `{
	  "sync": {
	    "has_more": false,
	    "mutations": [{
	      "type": "RESOURCE_CREATE",
	      "sequence": 1,
	      "resource_group": %q,
	      "resource_id": %q,
	      "snapshot_url": "/api/v4/resources/snapshots/%s/%s"
	    }],
	    "next_page_url": null,
	    "next_sync_token": "tok-%s",
	    "sync_until_sequence": 1
	  }
	}`, group, id, group, id, id), nil
}

// TestFetchBootstrapRequestsEachResourceSeparately menjaga bug yang pernah
// terjadi: meminta 14 resource dalam satu request hanya menyinkronkan 1
// resource, tanpa error apa pun. Kegagalannya diam — data resource lain tidak
// pernah masuk dan tidak ada yang menyadarinya.
func TestFetchBootstrapRequestsEachResourceSeparately(t *testing.T) {
	srv := &fakeSyncServer{}

	w := &Worker{client: srv, cfg: Config{PerPage: 100}, log: testLogger()}

	filter := BuildFilter([]Subscription{
		{ResourceGroup: "quran_core", ResourceID: "1"},
		{ResourceGroup: "mushafs", ResourceID: "2"},
		{ResourceGroup: "translations", ResourceID: "33"},
	})

	changes, pages, token, kosong, err := w.fetchAll(context.Background(), filter, State{}, true)
	if err != nil {
		t.Fatal(err)
	}

	if len(srv.calls) != 3 {
		t.Fatalf("bootstrap mengirim %d request, mau 3 (satu per resource):\n%s",
			len(srv.calls), strings.Join(srv.calls, "\n"))
	}

	if len(changes) != 3 {
		t.Fatalf("menerima %d mutasi, mau 3", len(changes))
	}

	// Semua resource di sini menjawab, jadi tidak ada yang dilaporkan hilang.
	if len(kosong) != 0 {
		t.Fatalf("melaporkan %d resource hilang, mau 0: %v", len(kosong), subscriptionStrings(kosong))
	}

	groups := map[string]bool{}
	for _, m := range changes {
		groups[m.ResourceGroup] = true
	}
	for _, want := range []string{"quran_core", "mushafs", "translations"} {
		if !groups[want] {
			t.Fatalf("resource %s tidak ikut tersinkron; yang dapat: %v", want, groups)
		}
	}

	if pages != 3 {
		t.Fatalf("pages = %d, mau 3", pages)
	}
	if token == "" {
		t.Fatal("token tidak tersimpan")
	}
}

// TestFetchAllIncrementalUsesSingleRequest memastikan jalur incremental tidak
// ikut dipecah per resource — itu akan membuat N request untuk data yang sama.
func TestFetchAllIncrementalUsesSingleRequest(t *testing.T) {
	srv := &fakeSyncServer{}

	w := &Worker{client: srv, cfg: Config{PerPage: 100}, log: testLogger()}

	filter := BuildFilter([]Subscription{
		{ResourceGroup: "quran_core", ResourceID: "1"},
		{ResourceGroup: "mushafs", ResourceID: "2"},
	})

	token := "token-lama"
	if _, _, _, _, err := w.fetchAll(context.Background(), filter, State{SyncToken: &token}, false); err != nil {
		t.Fatal(err)
	}

	if len(srv.calls) != 1 {
		t.Fatalf("incremental mengirim %d request, mau 1", len(srv.calls))
	}
	if !strings.Contains(srv.calls[0], "sync_token=token-lama") {
		t.Fatalf("incremental tidak memakai sync_token: %s", srv.calls[0])
	}
}

// TestFetchBootstrapReportsMissingResources menjaga kasus prelive: 5 dari 14
// resource memang tidak ada di sana. Worker harus tetap jalan (bukan gagal),
// tapi melaporkan mana yang tidak tersinkron — kalau tidak, run terlihat
// berhasil penuh padahal datanya tidak lengkap.
func TestFetchBootstrapReportsMissingResources(t *testing.T) {
	srv := &fakeSyncServer{absen: map[string]bool{
		"quran_core:1":                     true,
		"translations:20":                  true,
		"word_by_word_translations:100":    true,
		"word_by_word_translations:59":     true,
		"word_by_word_transliterations:60": true,
	}}

	w := &Worker{client: srv, cfg: Config{PerPage: 100}, log: testLogger()}

	filter := BuildFilter([]Subscription{
		{ResourceGroup: "chapter_recitations", ResourceID: "2"},
		{ResourceGroup: "mushafs", ResourceID: "2"},
		{ResourceGroup: "quran_core", ResourceID: "1"},
		{ResourceGroup: "translations", ResourceID: "20"},
		{ResourceGroup: "translations", ResourceID: "33"},
		{ResourceGroup: "word_by_word_translations", ResourceID: "59"},
		{ResourceGroup: "word_by_word_translations", ResourceID: "100"},
		{ResourceGroup: "word_by_word_transliterations", ResourceID: "60"},
	})

	changes, pages, token, kosong, err := w.fetchAll(context.Background(), filter, State{}, true)
	if err != nil {
		t.Fatalf("bootstrap tidak boleh gagal hanya karena resource tidak ada: %v", err)
	}

	if pages != 8 {
		t.Fatalf("request = %d, mau 8 (satu per resource)", pages)
	}
	if len(changes) != 3 {
		t.Fatalf("mutasi = %d, mau 3 (hanya resource yang ada)", len(changes))
	}
	if token == "" {
		t.Fatal("token tidak tersimpan")
	}

	got := subscriptionStrings(kosong)
	want := map[string]bool{
		"quran_core:1":                     true,
		"translations:20":                  true,
		"word_by_word_translations:100":    true,
		"word_by_word_translations:59":     true,
		"word_by_word_transliterations:60": true,
	}
	if len(got) != len(want) {
		t.Fatalf("resource hilang = %d, mau %d: %v", len(got), len(want), got)
	}
	for _, g := range got {
		if !want[g] {
			t.Fatalf("resource %q tidak seharusnya dilaporkan hilang", g)
		}
	}
}
