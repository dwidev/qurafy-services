package timeutil

import "math"

// Duration adalah satu-satunya bentuk durasi yang dikirim API. Ia membawa tiga
// satuan sekaligus supaya klien tidak perlu menghitung konversi apa pun:
//
//   - Seconds: sumber kebenaran, tidak pernah dibulatkan. Jumlah Seconds selalu
//     konsisten — total sepekan selalu sama dengan jumlah Seconds tiap harinya.
//   - Minutes: round(Seconds / 60). Tidak memakai aturan "minimum 1 menit":
//     bacaan 6 detik tetap 0 menit dengan Seconds=6, sehingga klien bisa
//     membedakan "tidak ada bacaan" (Seconds == 0) dari "baca sebentar"
//     (Seconds > 0 tapi Minutes == 0).
//   - Hours: round(Minutes / 60) satu desimal. Diturunkan dari Minutes, BUKAN
//     dari Seconds, agar kedua nilai tidak pernah bertentangan (3540 detik tidak
//     boleh tampil "59 menit" sekaligus "1.0 jam").
//
// Satu tipe dan satu konstruktor untuk seluruh aplikasi: analytics personal,
// analytics grup, kalender, dan recap semuanya meng-alias tipe ini. Jangan
// membuat salinan Duration/NewDuration di package lain — perbedaan pembulatan
// antar domain adalah persis bug yang dulu terjadi.
type Duration struct {
	Seconds int     `json:"seconds"`
	Minutes int     `json:"minutes"`
	Hours   float64 `json:"hours"`
}

// NewDuration membangun Duration dari total detik. Detik negatif atau nol
// menghasilkan Duration kosong (semua nol), sehingga pemanggil tidak perlu
// menangani kasus negatif sendiri.
//
// Pembulatan dilakukan dari TOTAL detik, bukan dijumlahkan dari menit yang
// sudah dibulatkan: membulatkan tiap baris lalu menjumlahkan membuat galat
// terakumulasi (30 hari × 29 detik pernah dilaporkan 30 menit, padahal 14).
func NewDuration(seconds int) Duration {
	if seconds <= 0 {
		return Duration{}
	}

	minutes := int(math.Round(float64(seconds) / 60.0))
	hours := math.Round(float64(minutes)/60.0*10) / 10

	return Duration{Seconds: seconds, Minutes: minutes, Hours: hours}
}
