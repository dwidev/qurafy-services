package handler_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"qurafy-services/internal/quran/health"
	"qurafy-services/internal/quran/health/handler"
)

// fakeReader menggantikan pembacaan database supaya pemetaan kode HTTP bisa
// diuji tanpa menyentuh database.
type fakeReader struct {
	report health.Report
	err    error
}

func (f fakeReader) Read(context.Context) (health.Report, error) {
	return f.report, f.err
}

func TestStatusMapsHTTPCode(t *testing.T) {
	cases := []struct {
		name   string
		want   int
		report health.Report
	}{
		{
			name:   "data segar dijawab 200",
			report: health.Report{Severity: health.SeverityOK, Message: "data berumur 2 jam"},
			want:   http.StatusOK,
		},
		{
			name:   "data menua dijawab 429 supaya alarm bisa dipicu dari kode status",
			report: health.Report{Severity: health.SeverityWarning, Message: "data berumur 80 jam"},
			want:   http.StatusTooManyRequests,
		},
		{
			name:   "data kritis dijawab 503",
			report: health.Report{Severity: health.SeverityCritical, Message: "data berumur 130 jam"},
			want:   http.StatusServiceUnavailable,
		},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			h := handler.New(fakeReader{report: c.report})

			recorder := httptest.NewRecorder()
			h.Status(recorder, httptest.NewRequest(http.MethodGet, "/healthz/quran", nil))

			if recorder.Code != c.want {
				t.Errorf("kode = %d, mau %d", recorder.Code, c.want)
			}

			// Badan respons harus tetap memuat alasan dan pesan, bukan hanya kode
			// status: yang membaca ini manusia saat alarm berbunyi. Laporan
			// berada di dalam envelope {code, message, data} milik httpresponse.
			var envelope struct {
				Data health.Report `json:"data"`
			}
			if err := json.Unmarshal(recorder.Body.Bytes(), &envelope); err != nil {
				t.Fatalf("urai badan respons: %v (isi: %s)", err, recorder.Body.String())
			}
			if envelope.Data.Severity != c.report.Severity {
				t.Errorf("severity di badan = %q, mau %q", envelope.Data.Severity, c.report.Severity)
			}
			if envelope.Data.Message != c.report.Message {
				t.Errorf("pesan di badan = %q, mau %q", envelope.Data.Message, c.report.Message)
			}
		})
	}
}

// TestStatusWhenDatabaseFails memastikan kegagalan database tidak dilaporkan
// sebagai "ok". Kalau ini bocor, alarm tidak akan pernah berbunyi justru saat
// sesuatu benar-benar rusak.
func TestStatusWhenDatabaseFails(t *testing.T) {
	h := handler.New(fakeReader{err: errors.New("koneksi putus")})

	recorder := httptest.NewRecorder()
	h.Status(recorder, httptest.NewRequest(http.MethodGet, "/healthz/quran", nil))

	if recorder.Code != http.StatusInternalServerError {
		t.Errorf("kode = %d, mau 500", recorder.Code)
	}
}
