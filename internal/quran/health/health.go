// Package health melaporkan kesegaran data Content Sync quran.com.
//
// Kenapa perlu: QF membatasi penyimpanan data di luar Content Sync selama 7
// hari, dan data yang berhenti diperbarui tidak menimbulkan error apa pun —
// aplikasi tetap berjalan, hanya menampilkan ayat yang makin usang. Tanpa
// laporan ini, sync yang mati diam-diam baru ketahuan saat sudah terlambat.
//
// Paket ini sengaja tidak menyentuh HTTP. Yang dihitung di sini hanya keadaan
// (umur data, jumlah kegagalan berturut-turut) dan tingkatannya; penyajian ke
// HTTP dilakukan handler supaya ambangnya bisa diuji tanpa server.
package health

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// isNoRows menandai "tidak ada baris", yang di sini bukan kesalahan: database
// yang belum pernah sync memang belum punya baris sync_run.
func isNoRows(err error) bool { return errors.Is(err, pgx.ErrNoRows) }

// Severity adalah tingkat keparahan. Semakin besar, semakin mendesak.
type Severity string

const (
	// SeverityOK berarti data masih segar dan sync terakhir berhasil.
	SeverityOK Severity = "ok"
	// SeverityWarning berarti data mulai menua atau sync gagal berulang.
	SeverityWarning Severity = "warning"
	// SeverityCritical berarti data mendekati batas keras QF.
	SeverityCritical Severity = "critical"
)

// Ambang waktu. Batas keras QF adalah 7 hari (168 jam) untuk data di luar
// Content Sync, jadi alarm harus berbunyi jauh sebelum itu — bukan pas di
// batasnya, karena perbaikan butuh waktu (cek token, bootstrap ulang).
const (
	// WarningThreshold adalah umur data yang mulai perlu diperhatikan.
	WarningThreshold = 72 * time.Hour
	// CriticalThreshold adalah umur data yang sudah harus ditangani hari itu.
	CriticalThreshold = 120 * time.Hour
	// MaxConsecutiveFailures menandai sync yang gagal berkali-kali walau data
	// terakhir masih terlihat segar.
	MaxConsecutiveFailures = 2
)

// RunStatus adalah ringkasan satu putaran sync terakhir.
type RunStatus struct {
	ID         int64      `json:"id"`
	Mode       string     `json:"mode"`
	Status     string     `json:"status"`
	StartedAt  time.Time  `json:"startedAt"`
	FinishedAt *time.Time `json:"finishedAt,omitempty"`
	Error      *string    `json:"error,omitempty"`
}

// Report adalah keluaran yang disajikan endpoint health.
type Report struct {
	Severity Severity `json:"severity"`
	// Message menjelaskan alasan tingkatannya dalam satu kalimat.
	Message string `json:"message"`

	// AgeHours adalah selisih jam antara sekarang dan sync sukses terakhir.
	// Nil berarti belum pernah ada sync sukses.
	AgeHours *float64 `json:"ageHours,omitempty"`
	// LastSuccessAt adalah waktu mulai sync sukses terakhir.
	LastSuccessAt *time.Time `json:"lastSuccessAt,omitempty"`
	// ConsecutiveFailures adalah jumlah sync gagal berturut-turut sejak sukses
	// terakhir.
	ConsecutiveFailures int `json:"consecutiveFailures"`
	// LastRun adalah putaran sync paling baru, apa pun statusnya.
	LastRun *RunStatus `json:"lastRun,omitempty"`
}

// Evaluate menilai kesegaran data berdasarkan umur sync sukses terakhir dan
// jumlah kegagalan berturut-turut.
//
// Urutan pemeriksaan disengaja: umur data lebih dulu, karena data yang sangat
// tua adalah masalah yang lebih besar daripada sync yang baru gagal sekali.
func Evaluate(now time.Time, lastSuccessAt *time.Time, consecutiveFailures int) (Severity, string) {
	if lastSuccessAt == nil {
		return SeverityCritical, "belum pernah ada sync sukses; data quran belum tersedia"
	}

	age := now.Sub(*lastSuccessAt)

	switch {
	case age >= CriticalThreshold:
		return SeverityCritical, fmt.Sprintf(
			"data berumur %.0f jam, melewati batas kritis %.0f jam (batas keras QF 168 jam)",
			age.Hours(), CriticalThreshold.Hours())
	case age >= WarningThreshold:
		return SeverityWarning, fmt.Sprintf(
			"data berumur %.0f jam, melewati batas peringatan %.0f jam",
			age.Hours(), WarningThreshold.Hours())
	case consecutiveFailures >= MaxConsecutiveFailures:
		return SeverityWarning, fmt.Sprintf(
			"sync gagal %d kali berturut-turut; data terakhir berumur %.0f jam",
			consecutiveFailures, age.Hours())
	}

	return SeverityOK, fmt.Sprintf("data berumur %.0f jam", age.Hours())
}

// Reader mengambil status dari database.
type Reader struct {
	pool *pgxpool.Pool
	now  func() time.Time
}

// NewReader membuat Reader. now boleh nil; dalam hal itu time.Now dipakai.
func NewReader(pool *pgxpool.Pool, now func() time.Time) *Reader {
	if now == nil {
		now = time.Now
	}
	return &Reader{pool: pool, now: now}
}

// Read menyusun laporan dari qf_raw.sync_run.
//
// "Sukses terakhir" adalah started_at pada baris berstatus ok dengan id
// terbesar, bukan finished_at: yang ingin diketahui adalah kapan data mulai
// diambil, dan memakai waktu selesai membuat putaran yang sedang berjalan
// terlihat lebih tua daripada kenyataannya.
func (r *Reader) Read(ctx context.Context) (Report, error) {
	var report Report

	var lastSuccess time.Time
	err := r.pool.QueryRow(ctx, `
		SELECT started_at FROM qf_raw.sync_run
		WHERE status = 'ok'
		ORDER BY id DESC
		LIMIT 1
	`).Scan(&lastSuccess)
	switch {
	case err == nil:
		report.LastSuccessAt = &lastSuccess
	case isNoRows(err):
		// Dibiarkan nil: Evaluate akan menandainya kritis.
	default:
		return report, fmt.Errorf("baca sync sukses terakhir: %w", err)
	}

	// Kegagalan berturut-turut: hitung baris gagal setelah sukses terakhir.
	if err := r.pool.QueryRow(ctx, `
		SELECT count(*) FROM qf_raw.sync_run
		WHERE status = 'failed'
		  AND id > COALESCE((SELECT max(id) FROM qf_raw.sync_run WHERE status = 'ok'), 0)
	`).Scan(&report.ConsecutiveFailures); err != nil {
		return report, fmt.Errorf("hitung sync gagal: %w", err)
	}

	var lastRun RunStatus
	err = r.pool.QueryRow(ctx, `
		SELECT id, mode, status, started_at, finished_at, error
		FROM qf_raw.sync_run
		ORDER BY id DESC
		LIMIT 1
	`).Scan(&lastRun.ID, &lastRun.Mode, &lastRun.Status,
		&lastRun.StartedAt, &lastRun.FinishedAt, &lastRun.Error)
	if err == nil {
		report.LastRun = &lastRun
	} else if !isNoRows(err) {
		return report, fmt.Errorf("baca sync terakhir: %w", err)
	}

	report.Severity, report.Message = Evaluate(r.now(), report.LastSuccessAt, report.ConsecutiveFailures)
	if report.LastSuccessAt != nil {
		hours := r.now().Sub(*report.LastSuccessAt).Hours()
		report.AgeHours = &hours
	}

	return report, nil
}
