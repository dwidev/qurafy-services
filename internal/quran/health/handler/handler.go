// Package handler menyajikan laporan kesegaran data quran lewat HTTP.
package handler

import (
	"context"
	"net/http"

	"qurafy-services/internal/quran/health"
	"qurafy-services/pkg/httpresponse"
)

// Reader adalah sumber laporan. Dibuat sebagai antarmuka supaya handler bisa
// diuji tanpa database; health.Reader memenuhinya.
type Reader interface {
	Read(ctx context.Context) (health.Report, error)
}

// Handler menyajikan status Content Sync quran.
type Handler struct {
	reader Reader
}

// New membuat Handler.
func New(reader Reader) *Handler {
	return &Handler{reader: reader}
}

// Status menulis laporan kesegaran data.
//
// Kode HTTP dipilih supaya sistem monitoring luar bisa memicu alarm hanya dari
// kode status, tanpa perlu mengurai badan respons:
//
//	200 — data segar
//	429 — data mulai menua (peringatan). Dipakai agar tidak bentrok dengan 5xx
//	      yang berarti aplikasi sendiri bermasalah.
//	503 — data kritis atau belum pernah sync: aplikasi masih melayani, tetapi
//	      datanya sudah tidak layak dipercaya
//
// Kalau pembacaan gagal, kode dari galat itu yang dipakai (umumnya 500): itu
// masalah database, bukan masalah kesegaran data.
func (h *Handler) Status(w http.ResponseWriter, r *http.Request) {
	report, err := h.reader.Read(r.Context())
	httpresponse.Respond(w, statusCode(report.Severity), report, err, r.Context())
}

// statusCode memetakan tingkat keparahan ke kode HTTP.
func statusCode(s health.Severity) int {
	switch s {
	case health.SeverityCritical:
		return http.StatusServiceUnavailable
	case health.SeverityWarning:
		return http.StatusTooManyRequests
	default:
		return http.StatusOK
	}
}
