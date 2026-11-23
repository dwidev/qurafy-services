# Product Requirement Document (PRD) — Analytics & Statistics Feature (Backend & API)

**Dokumen:** Spesifikasi Teknis, Skema Database & API Contract Backend untuk Fitur Statistik Tilawah (Normalized Analytical Model).  
**Target Platform Backend:** Go (Golang) · PostgreSQL · Redis Cache · REST API.  
**Konsumen Utama:** `AnalyticsPage` (`lib/features/analytics/presentation/pages/analytics_page.dart`).

---

## 1. Arsitektur Data: Normalized Analytical Model

Satu endpoint global `GET /api/v1/analytics` melayani **semua** tab. `period` wajib dan menentukan tab sekaligus bentuk `overview` yang dikirim; field yang tidak relevan **tidak dikirim** (bukan `null`). Sesi tilawah sepenuhnya terikat pada jadwal khatam (`plan_schedules`), tidak ada pencatatan baca mandiri di luar khatam.

- **Minggu Ini (`period=week`)**: `overview.type="weekly"` → `overview.weekly.bars` (7 kolom hari, stacked personal + grup). Plus `comparison` (thisWeek vs lastWeek) dan `recentSessions`. Mengikuti `weekOffset` (`1` = minggu lalu).
- **Bulan Ini (`period=month`)**: `overview.type="monthly"` → `overview.monthly` (kalender konsistensi + `weeksBreakdown`). Plus `comparison` (thisMonth vs lastMonth). Mengikuti `month`/`year` untuk bulan lampau.
- **Tahun Ini (`period=year`)**: `overview.type="yearly"` → `overview.yearly.months` (tepat 12 bucket). Menggantikan endpoint lama `GET /api/v1/analytics/yearly` yang **dihapus**. Bulan belum berjalan `isAvailable:false` dengan metrik `null`.
- **Sepanjang Waktu (`period=all`)**: `overview.type="allTime"` → tanpa rincian rentang; memakai `summary` dan `completedPlans`.
- **Global (`speedInsight`)**: `averageMinutesPerPage`, `primeTimeWindow`, dan `timeDistribution` **selalu** dihitung untuk rentang `period` yang diminta — satu query agregat terindex (`FindUserTimeDistributionAggregate`) per request, bukan menarik tiap baris harian. Tidak ada mode gabungan: `period` kosong/tak dikenal dinormalisasi ke `all`.
- **Biaya query per tab**: hanya cabang yang dipilih yang di-query. Tab `week` tidak menghitung 12 bucket tahunan maupun kalender bulanan; tab `year` tidak memuat `comparison`/`recentSessions`/`completedPlans`.

---

## 2. Database Schema (PostgreSQL)

```sql
-- 1. Penyesuaian Tabel khatam_plans (Snapshot Metrik Penyelesaian)
ALTER TABLE khatam_plans
    ADD COLUMN IF NOT EXISTS completed_at TIMESTAMPTZ NULL,
    ADD COLUMN IF NOT EXISTS total_reading_seconds INT NOT NULL DEFAULT 0,
    ADD COLUMN IF NOT EXISTS total_days INT NOT NULL DEFAULT 0;

-- 2. Ringkasan All-Time & Streak Pengguna
CREATE TABLE user_reading_streaks (
    user_id UUID PRIMARY KEY REFERENCES users(id) ON DELETE CASCADE,
    current_streak INT NOT NULL DEFAULT 0,
    longest_streak INT NOT NULL DEFAULT 0,
    total_reading_seconds INT NOT NULL DEFAULT 0,
    total_pages_read INT NOT NULL DEFAULT 0,
    total_verses_read INT NOT NULL DEFAULT 0,
    total_sessions_count INT NOT NULL DEFAULT 0,
    total_khatam_completed INT NOT NULL DEFAULT 0,
    total_active_days INT NOT NULL DEFAULT 0,
    last_active_date DATE NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- 3. Agregat Harian Pengguna (Pre-computed Daily Rollup)
CREATE TABLE user_daily_reading_stats (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    activity_date DATE NOT NULL,
    scope TEXT NOT NULL DEFAULT 'personal' CHECK (scope IN ('personal', 'group')),
    total_duration_seconds INT NOT NULL DEFAULT 0,
    total_pages_read INT NOT NULL DEFAULT 0,
    total_verses_read INT NOT NULL DEFAULT 0,
    session_count INT NOT NULL DEFAULT 0,
    is_target_met BOOLEAN NOT NULL DEFAULT FALSE,
    time_distribution JSONB NOT NULL DEFAULT '{"subuh": 0, "dhuha": 0, "dzuhur": 0, "ashar": 0, "maghrib": 0, "isya": 0, "night": 0}',
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),

    CONSTRAINT uq_user_activity_date_scope UNIQUE (user_id, activity_date, scope)
);

CREATE INDEX idx_user_daily_stats_lookup ON user_daily_reading_stats(user_id, activity_date DESC);
CREATE INDEX idx_user_daily_stats_range ON user_daily_reading_stats(user_id, activity_date);
```

> **Segmen scope (`personal` vs `group`).** Satu hari kini bisa punya **dua baris** rollup: `scope='personal'` (khatam pribadi) dan `scope='group'` (Khatam Bareng, `BR-GROUP-12`). `UNIQUE (user_id, activity_date, scope)` menjaga keduanya berdampingan. **Bar bertumpuk** (`weeklyOverview.bars`, `monthlyOverview.calendar`) memisahkan `durationMinutes`/`pagesRead` (personal) vs `groupDurationMinutes`/`groupPagesRead` (grup). **Total** (`weeklyOverview.totalDuration`, `monthlyOverview.totalDuration`/`totalPagesRead`, `weeksBreakdown`, `summary` total baca, `comparison`, `yearly`) **menjumlahkan kedua scope jadi satu angka**. `isTargetMet` hanya dari segmen personal; **`user_reading_streaks` tidak dipengaruhi bacaan grup** (streak & active days adalah disiplin pribadi). Sesi grup ditulis lewat `POST /khatam/groups/{groupId}/sessions` (api-contract §3.20.20). Migrasi: `0031_group_reading_sessions.sql`, `0032_reading_stats_scope.sql`.

---

## 3. Business Rules & Kalkulasi

1. **Header Timezone & Penentuan Tanggal Aktivitas**:
   - Header request: `X-Timezone` (default: `Asia/Jakarta`).
   - `activity_date` dihitung dari `started_at AT TIME ZONE timezone_user`.
   - Pergantian tanggal (midnight) dievaluasi berbasis waktu lokal user.

2. **Aturan Streak Tilawah (`current_streak`, `longest_streak`)**:
   - Basis streak adalah **hari aktif membaca** (`session_count > 0` pada hari tersebut).
   - Saat sesi baca baru dicatat di hari `today`:
     - Jika `last_active_date == today`: streak tidak bertambah (`current_streak` tetap).
     - Jika `last_active_date == yesterday`: `current_streak += 1`.
     - Jika `last_active_date < yesterday`: `current_streak = 1` (streak terputus dan mulai baru).
     - `longest_streak = GREATEST(longest_streak, current_streak)`.
     - `last_active_date = today`.
   - Saat pembacaan data (`GET /api/v1/analytics`):
     - Jika `last_active_date < yesterday`: laporkan `current_streak = 0` (karena user tidak membaca kemarin dan hari ini belum membaca).
     - Jika `last_active_date == yesterday`: laporkan `current_streak` bernilai aktif (karena hari ini user masih memiliki kesempatan membaca s.d 23:59:59).

3. **Status Ketercapaian Target Harian (`is_target_met`)**:
   - `is_target_met = true` jika schedule pada tanggal tersebut (`plan_schedules.scheduled_date = activity_date`) telah berstatus `completed`.
   - Diperbarui secara atomik saat mutasi `POST /tracker/khatam/schedules/:id/complete` dieksekusi.

4. **Kalkulasi Kecepatan Baca (`averageMinutesPerPage`)**:
   - Rumus: `(totalReadingSeconds / 60.0) / NULLIF(totalPagesRead, 0)`.
   - Dibulatkan 1 desimal (contoh: `3.5`). Fallback: `0.0`.

5. **Kalkulasi Waktu Favorit & Distribusi Sholat (`primeTimeWindow` & `timeDistribution`)**:
   - Interval waktu tetap berbasis jam lokal (`started_at` sesi):
     - `04:30 - 06:30` → `"subuh"` (`"Ba'da Subuh"`)
     - `06:30 - 11:30` → `"dhuha"` (`"Dhuha / Pagi"`)
     - `11:30 - 15:00` → `"dzuhur"` (`"Dzuhur / Siang"`)
     - `15:00 - 17:30` → `"ashar"` (`"Ashar / Sore"`)
     - `17:30 - 19:30` → `"maghrib"` (`"Maghrib"`)
     - `19:30 - 22:30` → `"isya"` (`"Isya / Malam"`)
     - `22:30 - 04:30` → `"night"` (`"Dini Hari / Tahajjud"`)
   - Penugasan interval dihitung berdasarkan waktu mulai sesi (`started_at`).
   - `time_distribution` di tabel `user_daily_reading_stats` mencatat jumlah durasi detik per interval.
   - `speedInsight.timeDistribution` pada API response mengembalikan **persentase integer (0–100%)** dari total durasi membaca, dengan total kumulatif 100%. Fallback semua 0 jika belum ada durasi.
   - **Rentang mengikuti query param `period`** (`week` | `month` | `year` | `all`): `week` = minggu aktif (mengikuti `weekOffset`, jadi `weekOffset=1` → minggu lalu), `month` = bulan `month`/`year`, `year` = tahun `year`, `all` = seluruh sesi. Dihitung dengan satu query agregat terindex (`FindUserTimeDistributionAggregate`, `jsonb_each_text` + `SUM`), bukan menarik tiap baris harian. Bentuk respons tidak berubah.
   - **`period` wajib dikirim untuk scoping.** Tanpa `period` (atau nilai tak dikenal) berlaku perilaku lama: insight mem-folding seluruh jendela `dailyStats` (gabungan bulan berjalan + minggu lalu + minggu terpilih), sehingga distribusi tetap terisi walau minggu yang dipilih kosong. Kirim `period` agar distribusi benar-benar mencerminkan rentang itu.
   - `primeTimeWindow` mengembalikan label deskriptif interval dengan durasi/frekuensi tertinggi (contoh: `"Ba'da Subuh"`) untuk rentang yang sama dengan `timeDistribution`. Bila rentang tidak punya bacaan (`sumSeconds == 0`), `primeTimeWindow` dikembalikan **string kosong** dan `timeDistribution` semua 0 — bukan label default yang menyesatkan.

6. **Agregat Komparasi (`comparison`)**:
   - `thisWeek`: Akumulasi Senin s.d hari ini minggu berjalan.
   - `lastWeek`: Akumulasi 7 hari penuh minggu lalu (Senin s.d Minggu).
   - `thisMonth`: Akumulasi tanggal 1 s.d hari ini bulan berjalan.
   - `lastMonth`: Akumulasi bulan lalu penuh (1 s.d hari terakhir bulan lalu).
   - *Catatan Frontend:* Pada awal minggu/bulan, `thisWeek`/`thisMonth` merepresentasikan data parsial berjalan.

7. **Transaksi & Atomisitas**:
   - Setiap pencatatan sesi (`POST /tracker/khatam/schedules/:id/sessions`) dan penyelesaian schedule (`POST /tracker/khatam/schedules/:id/complete`) wajib melakukan rollup ke `user_daily_reading_stats` dan `user_reading_streaks` dalam satu transaksi database menggunakan `ON CONFLICT (user_id, activity_date) DO UPDATE`.

---

## 4. API Contract

### Global Analytics Endpoint

- **Endpoint:** `GET /api/v1/analytics`
- **Auth:** Bearer Token
- **Headers:** `X-Timezone: Asia/Jakarta` (opsional, default: `Asia/Jakarta`)

#### Query Parameters

| Parameter     | Tipe    | Wajib | Keterangan                                                                                     |
| :------------ | :------ | :---- | :--------------------------------------------------------------------------------------------- |
| `month`       | integer | Tidak | Bulan yang ditampilkan pada `monthlyOverview` & `comparison.thisMonth/lastMonth` (1–12, default: bulan berjalan). |
| `year`        | integer | Tidak | Tahun untuk `month` (default: tahun berjalan).                                                 |
| `weekOffset`  | integer | Tidak | Geser tampilan mingguan ke belakang: `0` = minggu ini (default), `1` = minggu lalu, `2` = dua minggu lalu, dst. Menentukan `weeklyOverview` & `comparison.thisWeek/lastWeek`. Nilai negatif di-clamp ke `0`. |
| `days`        | integer | Tidak | Rentang riwayat harian (default: 35 hari, min: 7, max: 90).                                    |
| `recentLimit` | integer | Tidak | Jumlah riwayat sesi terbaru (default: 5, max: 20).                                             |

##### Navigasi Backdate

- **Minggu lampau:** kirim `weekOffset` (mis. `?weekOffset=1` untuk minggu lalu). Range yang dikembalikan adalah Senin–Minggu **penuh** dari minggu tersebut, dan `comparison.thisWeek`/`lastWeek` ikut bergeser ke minggu itu vs minggu sebelumnya.
- **Bulan lampau:** kirim `month` + `year` (mis. `?month=3&year=2025`). `monthlyOverview` dan `comparison.thisMonth`/`lastMonth` dirender sebagai **bulan penuh**; `comparison.lastMonth` memakai bulan penuh sebelumnya.
- Kedua parameter bersifat independen dan boleh digabung, mis. `?month=3&year=2025&weekOffset=1`.
- Saat `weekOffset=0` (default) perilaku lama dipertahankan: minggu berjalan dipotong sampai hari ini, dan bila `month`/`year` menunjuk bulan berjalan, `thisMonth` tetap "tanggal 1 s.d hari ini".

##### Contoh

```
GET /api/v1/analytics?weekOffset=2
GET /api/v1/analytics?month=3&year=2025
GET /api/v1/analytics?month=3&year=2025&weekOffset=1&days=60
```


#### Response `200 OK`

```json
{
  "code": "200",
  "message": "success",
  "data": {
    "summary": {
      "totalReadingSeconds": 259200,
      "totalPagesRead": 1812,
      "totalVersesRead": 15400,
      "totalSessionsCount": 148,
      "totalKhatamCompleted": 3,
      "totalActiveDays": 104,
      "currentStreak": 7,
      "longestStreak": 14,
      "lastActiveDate": "2026-09-18"
    },
    "speedInsight": {
      "averageMinutesPerPage": 3.5,
      "primeTimeWindow": "Ba'da Subuh",
      "timeDistribution": {
        "subuh": 40,
        "dhuha": 15,
        "dzuhur": 10,
        "ashar": 5,
        "maghrib": 15,
        "isya": 10,
        "night": 5
      }
    },
    "comparison": {
      "thisWeek": {
        "durationSeconds": 15480,
        "pagesRead": 70,
        "sessionCount": 9
      },
      "lastWeek": {
        "durationSeconds": 13320,
        "pagesRead": 60,
        "sessionCount": 7
      },
      "thisMonth": {
        "durationSeconds": 66600,
        "pagesRead": 255,
        "sessionCount": 38
      },
      "lastMonth": {
        "durationSeconds": 54720,
        "pagesRead": 210,
        "sessionCount": 31
      }
    },
    "dailyStats": [
      {
        "date": "2026-09-18",
        "durationSeconds": 2700,
        "pagesRead": 10,
        "versesRead": 55,
        "sessionCount": 2,
        "isTargetMet": true
      },
      {
        "date": "2026-09-17",
        "durationSeconds": 2100,
        "pagesRead": 8,
        "versesRead": 42,
        "sessionCount": 1,
        "isTargetMet": true
      },
      {
        "date": "2026-09-16",
        "durationSeconds": 900,
        "pagesRead": 4,
        "versesRead": 20,
        "sessionCount": 1,
        "isTargetMet": true
      }
    ],
    "recentSessions": [
      {
        "id": "c1f729b8-18e9-4e5a-9092-75d3154be201",
        "scope": "personal",
        "planId": "e44d3209-4081-424b-b27b-fb3eefcf2301",
        "scheduleId": "s1234567-1234-5678-90ab-cdef12345678",
        "title": "Target Khatam Ramadhan #1",
        "dayNumber": 12,
        "startedAt": "2026-09-18T06:15:00+07:00",
        "endedAt": "2026-09-18T07:00:00+07:00",
        "durationSeconds": 2700,
        "startPosition": {
          "page": 120,
          "surah": 5,
          "verse": 82,
          "juz": 7,
          "surahNameId": "Al-Ma'idah",
          "surahNameArabic": "المائدة"
        },
        "endPosition": {
          "page": 130,
          "surah": 6,
          "verse": 35,
          "juz": 7,
          "surahNameId": "Al-An'am",
          "surahNameArabic": "الأنعام"
        },
        "pagesRead": 10,
        "versesRead": 55,
        "isCompleted": true
      },
      {
        "id": "e033a39e-971c-43f1-b9a3-5c317b6a9088",
        "planId": "e44d3209-4081-424b-b27b-fb3eefcf2301",
        "scheduleId": "s1234567-1234-5678-90ab-cdef12345679",
        "title": "Target Khatam Ramadhan #1",
        "dayNumber": 11,
        "startedAt": "2026-09-16T05:45:00+07:00",
        "endedAt": "2026-09-16T06:20:00+07:00",
        "durationSeconds": 2100,
        "startPosition": {
          "page": 110,
          "surah": 5,
          "verse": 20,
          "juz": 6,
          "surahNameId": "Al-Ma'idah",
          "surahNameArabic": "المائدة"
        },
        "endPosition": {
          "page": 120,
          "surah": 5,
          "verse": 81,
          "juz": 7,
          "surahNameId": "Al-Ma'idah",
          "surahNameArabic": "المائدة"
        },
        "pagesRead": 10,
        "versesRead": 61,
        "isCompleted": true
      }
    ],
    "completedPlans": [
      {
        "id": "e44d3209-4081-424b-b27b-fb3eefcf2301",
        "title": "Target Khatam Ramadhan 1447H",
        "totalDays": 30,
        "totalReadingMinutes": 840,
        "completedAt": "2026-03-28T18:00:00+07:00"
      },
      {
        "id": "8f8b7245-091a-4d14-8f19-33887ba943a2",
        "title": "Target Khatam Syawal 1447H",
        "totalDays": 60,
        "totalReadingMinutes": 960,
        "completedAt": "2026-05-27T19:00:00+07:00"
      }
    ]
  }
}
```

---

## 5. Strategi Caching (Redis)

- **Key:** `analytics:global:{userId}:{today}:{month}:{year}:{weekOffset}:{days}:{recentLimit}`
- **TTL:** 1 Jam
- **Invalidation Triggers:**
  - Sesi baca baru dicatat (`POST /api/v1/tracker/khatam/schedules/:id/sessions`).
  - Target schedule selesai (`POST /api/v1/tracker/khatam/schedules/:id/complete`).
  - Plan khatam selesai atau diregenerasi.
- **Pola Invalidation:** `DEL analytics:global:{userId}:*` menggunakan Redis SCAN / key pattern del.

---

## 6. Checklist Implementasi Backend

- [ ] Jalankan migrasi tabel `user_reading_streaks`, `user_daily_reading_stats`, dan penambahan kolom pada `khatam_plans`.
- [ ] Implementasikan rollup query atomik pada repository session dan schedule completion.
- [ ] Implementasikan endpoint `GET /api/v1/analytics`.
- [ ] Implementasikan helper kalkulasi `averageMinutesPerPage`, `primeTimeWindow`, dan persentase `timeDistribution`.
- [ ] Implementasikan aggregation query untuk objek `comparison` (minggu ini vs minggu lalu, bulan ini vs bulan lalu).
- [ ] Tambahkan Redis caching & auto-invalidation.
