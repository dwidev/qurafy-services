# Incident & Fix Roadmap: Analytics Date Desync & Weekly Overview Discrepancy

## 1. Problem Statement & Symptoms

- **Gejala:** User menyelesaikan schedule pada hari Kamis (pagi hari / Subuh), namun saat membuka aplikasi di hari Jumat:
  - `recentSessions` menampilkan data sesi membaca dengan benar.
  - `weeklyOverview` (grafik bar mingguan) tidak menampilkan progress pada hari yang bersangkutan atau meleset ke hari sebelumnya (misal hari Rabu).
- **Temuan Data di DB:**
  - Raw value di database (Postgres UTC): `2026-09-23 22:29:42.221594+00`
  - Tampilan di DBeaver (Local Time WIB): `2026-09-24 05:29:42.508 +0700`
  - Waktu yang dikirim mobile: `DateTime.now().toUtc().toIso8601String()` -> `2026-09-23T22:29:42.221Z` (UTC).

---

## 2. Root Cause Analysis (RCA)

### RCA-1: Timezone Date Truncation pada `timeutil.DateOnly()` (Primary Cause)
- Mobile mengirim timestamp pembacaan (`startedAt` dan `endedAt`) dalam format ISO8601 UTC (`...Z`).
- Pada `internal/khatam/usecase/schedule.go` dan `internal/khatam/usecase/session.go`:
  ```go
  activityDate = timeutil.DateOnly(startedAt) // atau input.EndedAt
  ```
- Implementasi `timeutil.DateOnly(t)` saat ini:
  ```go
  func DateOnly(t time.Time) time.Time {
      y, m, d := t.Date() // Mengambil Y/M/D dari objek time apa adanya (UTC)
      return time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
  }
  ```
- **Dampaknya:**
  - Waktu sesi `2026-09-23 22:29:42 UTC` (Pukul 05:29 WIB tgl 24 September) diekstrak menjadi `2026-09-23` (tgl 23).
  - Data agregat di `user_daily_reading_stats` tercatat pada tanggal **23 September (kemarin)**, bukan **24 September (hari H)**.
  - Hal ini terjadi untuk setiap aktivitas sebelum pukul 07:00 WIB (seperti sesi Subuh / Dini Hari).

### RCA-2: Cache Key Redis Kurang Granular (Stale pada Pergantian Hari)
- Format cache key di `internal/analytics/usecase/analytics.go`:
  ```go
  cacheKey := fmt.Sprintf("analytics:global:%s:%d:%d:%d:%d", userID, targetMonth, targetYear, days, recentLimit)
  ```
- **Dampaknya:**
  - Cache key tidak menyertakan tanggal hari ini (`today`).
  - Request analitik yang di-cache Kamis malam (TTL 1 jam) akan tetap dikembalikan pada Jumat dini hari, sehingga `isToday` dan perhitungan minggu berjalan tidak ter-refresh saat pergantian hari.

### RCA-3: Perbedaan Sumber Data `recentSessions` vs `weeklyOverview`
- `recentSessions`: Query langsung ke tabel `reading_sessions` (menampilkan timestamp apa adanya).
- `weeklyOverview`: Query ke tabel agregat `user_daily_reading_stats` berdasarkan filter rentang tanggal `activity_date`.
- Karena `activity_date` tercatat salah akibat RCA-1, data sesi fisik ada di DB tetapi bar mingguan pada hari tersebut kosong/bergeser.

---

## 3. Roadmap Perbaikan

### Phase 1: Code Fix (Timezone-Aware Date Extraction)
- [x] **Fix `timeutil.DateOnly` / Tambah helper timezone-aware**:
  - Konversi waktu ke zona waktu pengguna/WIB (`t.In(loc)`) terlebih dahulu sebelum memanggil `.Date()`.
  - Pastikan `internal/khatam/usecase/schedule.go` dan `session.go` menggunakan context location (Asia/Jakarta) saat menentukan `activityDate`.
- [x] **Fix Redis Cache Key Analytics**:
  - Tambahkan parameter `today.Format("2006-01-02")` ke dalam `analytics:global:...` cache key agar otomatis terisolasi per hari kalender.
- [x] **Unit Tests**:
  - Tambahkan unit test untuk memastikan timestamp UTC jam 22:00-23:59 diekstrak menjadi tanggal hari esoknya di WIB.

### Phase 2: Data Refill / Backfill Migration
- [x] Buat query/script migrasi idempotent (`scripts/refill_user_analytics.sql`) untuk meregenerasi tabel `user_daily_reading_stats` dan `user_reading_streaks` dari data mentah `reading_sessions` menggunakan `(started_at AT TIME ZONE 'Asia/Jakarta')::date`.
- [ ] Invalidasi cache Redis user terkait setelah data selesai di-refill.

### Phase 3: Verifikasi & QA
- [ ] Verifikasi endpoint `GET /api/v1/analytics` untuk memastikan bar hari Kamis terisi durasi dan jumlah halaman yang sesuai.
- [ ] Verifikasi saat user login di hari berikutnya (Jumat), status bar dan streak berjalan sinkron.
