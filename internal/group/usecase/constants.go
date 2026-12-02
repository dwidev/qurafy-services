package usecase

import (
	"crypto/sha256"
	"encoding/hex"
	"time"
)

const (
	// joinWindowDays adalah berapa hari pertama sejak start_date undangan masih
	// menerima anggota (§10 butir 8). Setelahnya komposisi terkunci.
	joinWindowDays = 7

	// groupIdleArchiveDays adalah berapa hari tanpa kegiatan sebelum grup
	// diarsipkan otomatis (BR-GROUP-9, §10 butir 6).
	groupIdleArchiveDays = 90

	// inviteLinkBase adalah awalan tautan undangan yang di-QR-kan (§6.7).
	inviteLinkBase = "https://qurafy.site/join/"
)

// hashToken menyimpan token sebagai hash; token mentah tidak pernah disimpan
// (§10 butir 4). SHA-256 cukup karena token 32-byte acak tidak bisa ditebak.
func hashToken(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

// dateString merender tanggal sebagai "YYYY-MM-DD".
func dateString(value time.Time) string {
	return value.Format("2006-01-02")
}
