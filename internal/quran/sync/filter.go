// Package sync menarik data Quran Foundation Content Sync ke schema qf_raw.
//
// Ini Layer A: data mentah, apa adanya, tanpa pembersihan. Tidak ada yang
// membaca schema ini untuk melayani aplikasi — read model ada di schema quran
// (Layer B) yang dibangun ulang dari sini.
//
// Aturan yang menentukan bentuk paket ini (PRD §9.4):
//
//   - Checkpoint HANYA next_sync_token. sync_sequence/sync_until_sequence
//     bergerak maju sendiri dan tidak menyatakan apa yang sudah diterapkan.
//   - Mutasi diterapkan urut `sequence`, bukan urutan kedatangan halaman.
//   - Seluruh siklus dalam satu transaksi. Crash = tidak ada yang tersimpan.
//   - next_page_url dan snapshot_url diikuti ke environment yang sama yang
//     mengembalikannya.
package sync

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"sort"
	"strings"
)

// Subscription adalah satu resource yang ingin disinkronkan.
type Subscription struct {
	ResourceGroup string
	ResourceID    string
}

// Filter adalah daftar resource kanonik beserta hash-nya.
//
// Urutan deterministik penting: filter_hash yang berubah memicu bootstrap ulang,
// jadi urutan yang tidak stabil akan memaksa bootstrap setiap kali worker jalan.
type Filter struct {
	Subscriptions []Subscription
	Hash          string
}

// String menghasilkan parameter `resources` untuk QF, mis. "quran_core:1,mushafs:2".
func (f Filter) String() string {
	parts := make([]string, 0, len(f.Subscriptions))
	for _, s := range f.Subscriptions {
		parts = append(parts, s.ResourceGroup+":"+s.ResourceID)
	}
	return strings.Join(parts, ",")
}

// BuildFilter menyusun filter kanonik dari daftar langganan.
//
// Resource diurutkan berdasarkan (group, id) supaya hash tidak bergantung pada
// urutan baris yang kebetulan dikembalikan database.
func BuildFilter(subscriptions []Subscription) Filter {
	sorted := make([]Subscription, len(subscriptions))
	copy(sorted, subscriptions)

	sort.Slice(sorted, func(i, j int) bool {
		if sorted[i].ResourceGroup != sorted[j].ResourceGroup {
			return sorted[i].ResourceGroup < sorted[j].ResourceGroup
		}
		return sorted[i].ResourceID < sorted[j].ResourceID
	})

	canonical := make([]string, 0, len(sorted))
	for _, s := range sorted {
		canonical = append(canonical, s.ResourceGroup+":"+s.ResourceID)
	}
	joined := strings.Join(canonical, ",")

	sum := sha256.Sum256([]byte(joined))

	return Filter{
		Subscriptions: sorted,
		Hash:          hex.EncodeToString(sum[:]),
	}
}

// ParseSubscription membaca "group:id" menjadi Subscription.
func ParseSubscription(spec string) (Subscription, error) {
	idx := strings.LastIndex(spec, ":")
	if idx <= 0 || idx == len(spec)-1 {
		return Subscription{}, fmt.Errorf("spec resource %q harus berbentuk group:id", spec)
	}

	return Subscription{ResourceGroup: spec[:idx], ResourceID: spec[idx+1:]}, nil
}
