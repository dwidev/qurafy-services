package sync

import (
	"net/url"
	"strings"
)

// buildSyncPath menyusun URL /resources/sync.
//
// `resources` HARUS diulang sebagai parameter terpisah:
//
//	?resources=quran_core%3A1&resources=mushafs%3A2
//
// Menggabungkannya dengan koma ("quran_core:1,mushafs:2") ditolak QF dengan
// 422 invalid_resource_id — walaupun tiap resource valid saat dikirim sendiri.
// Ini sudah diuji langsung ke production.
func buildSyncPath(filter Filter, bootstrap bool, syncToken string, perPage int) string {
	params := make([]string, 0, len(filter.Subscriptions)*2+3)
	for _, s := range filter.Subscriptions {
		params = append(params, "resources="+url.QueryEscape(s.ResourceGroup+":"+s.ResourceID))
	}

	params = append(params, "per_page="+itoa(perPage))

	if bootstrap {
		params = append(params, "bootstrap=true")
	} else {
		params = append(params, "sync_token="+url.QueryEscape(syncToken))
	}

	return "/resources/sync?" + strings.Join(params, "&")
}

// itoa menghindari import strconv hanya untuk satu pemakaian kecil.
func itoa(n int) string {
	if n == 0 {
		return "0"
	}

	var buf [20]byte
	i := len(buf)
	for n > 0 {
		i--
		buf[i] = byte('0' + n%10)
		n /= 10
	}

	return string(buf[i:])
}
