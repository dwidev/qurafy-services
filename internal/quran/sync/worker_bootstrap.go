package sync

import (
	"context"
	"fmt"
)

// fetchAll mengambil seluruh mutasi untuk satu siklus.
//
// BOOTSTRAP: QF hanya mengembalikan SATU RESOURCE_CREATE per request, yaitu
// resource terakhir dari daftar yang diminta — walaupun `resources` berisi
// banyak dan `has_more` bernilai false. Sudah diverifikasi ke production:
// meminta {quran_core:1, mushafs:2, translations:33} hanya menghasilkan
// translations:33. Karena itu bootstrap dipecah menjadi satu request per
// resource. Tanpa ini hanya satu resource yang pernah tersinkron.
//
// Nilai kembalian ketiga `kosong` hanya terisi pada bootstrap: resource yang
// tidak mengembalikan mutasi apa pun (di prelive memang ada beberapa).
//
// INCREMENTAL: satu request cukup. QF mengembalikan mutasi untuk semua resource
// dalam filter, lengkap dengan next_page_url bila berhalaman. Token yang
// disimpan adalah token halaman TERAKHIR — token halaman awal menunjuk ke
// posisi di tengah siklus, dan menyimpannya berarti melewati sisa halaman.
func (w *Worker) fetchAll(ctx context.Context, filter Filter, state State, bootstrap bool) ([]Mutation, int, string, []Subscription, error) {
	if bootstrap {
		return w.fetchBootstrap(ctx, filter)
	}

	changes, pages, token, err := w.fetchPages(ctx, buildSyncPath(filter, false, derefToken(state.SyncToken), w.cfg.PerPage))

	return changes, pages, token, nil, err
}

// fetchBootstrap mengambil satu resource per request.
//
// Mengembalikan juga daftar resource yang tidak menghasilkan mutasi apa pun.
// Itu BUKAN kegagalan: prelive hanya punya 9 dari 14 resource yang kita
// langganan, sisanya (quran_core:1, translations:20, word_by_word_*) memang
// tidak ada di sana. Worker tetap harus melaporkannya, karena pada production
// daftar yang kosong berarti ada yang salah.
func (w *Worker) fetchBootstrap(ctx context.Context, filter Filter) ([]Mutation, int, string, []Subscription, error) {
	var changes []Mutation
	pages := 0
	var lastToken string
	var kosong []Subscription

	for _, sub := range filter.Subscriptions {
		select {
		case <-ctx.Done():
			return nil, pages, "", nil, ctx.Err()
		default:
		}

		single := BuildFilter([]Subscription{sub})

		mutasi, n, token, err := w.fetchPages(ctx, buildSyncPath(single, true, "", w.cfg.PerPage))
		if err != nil {
			return nil, pages, "", nil, fmt.Errorf("bootstrap %s:%s: %w", sub.ResourceGroup, sub.ResourceID, err)
		}

		pages += n
		changes = append(changes, mutasi...)
		if token != "" {
			lastToken = token
		}

		if len(mutasi) == 0 {
			kosong = append(kosong, sub)
		}
	}

	if lastToken == "" {
		return nil, pages, "", kosong, fmt.Errorf("QF tidak mengembalikan next_sync_token")
	}

	return changes, pages, lastToken, kosong, nil
}

// fetchPages mengikuti satu rantai halaman sampai habis.
func (w *Worker) fetchPages(ctx context.Context, path string) ([]Mutation, int, string, error) {
	var changes []Mutation
	pages := 0
	var lastToken string

	for path != "" {
		select {
		case <-ctx.Done():
			return nil, pages, "", ctx.Err()
		default:
		}

		body, err := w.client.GetRaw(path)
		if err != nil {
			return nil, pages, "", fmt.Errorf("ambil halaman sync: %w", err)
		}

		page, err := ParseSyncPage(body)
		if err != nil {
			return nil, pages, "", err
		}

		pages++
		changes = append(changes, page.Mutations...)

		if page.NextSyncToken != "" {
			lastToken = page.NextSyncToken
		}

		if !page.HasMore || page.NextPageURL == nil || *page.NextPageURL == "" {
			path = ""
			continue
		}

		// next_page_url dari QF berupa path relatif; diikuti apa adanya supaya
		// tetap berada di environment yang sama.
		path = *page.NextPageURL
	}

	return changes, pages, lastToken, nil
}

// derefToken mengembalikan nilai token, atau string kosong bila nil.
func derefToken(token *string) string {
	if token == nil {
		return ""
	}

	return *token
}
