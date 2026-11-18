// Package readingsource memuat enum sumber pencatatan sesi baca (BR-CORE-10).
// Nilainya hanya penanda: tidak mengubah validasi, agregasi, atau progres.
package readingsource

import "strings"

type Source string

const (
	// App berarti bacaan dicatat dari dalam aplikasi.
	App Source = "app"
	// Physical berarti bacaan dari Quran fisik yang dicatat lewat timer.
	Physical Source = "physical"
	// Unknown hanya dipakai baris historis yang sumbernya tidak pernah
	// tercatat. Klien tidak boleh mengirim nilai ini.
	Unknown Source = "unknown"
)

// ParseClient menerima nilai yang boleh dikirim klien: hanya app dan physical.
func ParseClient(raw string) (Source, bool) {
	switch Source(strings.TrimSpace(raw)) {
	case App:
		return App, true
	case Physical:
		return Physical, true
	}

	return "", false
}
