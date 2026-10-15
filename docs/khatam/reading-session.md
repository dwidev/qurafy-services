# Spesifikasi Backend: Reading Session Tracking & History

Dokumen ini adalah panduan teknis bagi tim backend untuk mendukung fitur **Reading Session Logging** (pencatatan sesi tilawah parsial dan riwayat sesi harian) pada aplikasi mobile Qurafy.

---

## 1. Latar Belakang & Kebutuhan

User membaca Al-Qur'an secara terputus-putus dalam satu hari (misal: 10 menit setelah Subuh, 8 menit setelah Dzuhur).
Untuk mendukung pengalaman tilawah yang seamless:

1. Mobile perlu mengetahui apakah jadwal hari ini sudah memiliki sesi baca (`sessionCount > 0`).
2. Mobile perlu mengetahui posisi ayat/halaman terakhir yang sudah dibaca (`lastReadPosition`).
3. Mobile perlu menampilkan riwayat detail per sesi (waktu mulai–selesai, durasi, dan rentang ayat yang dibaca).

---

## 2. Skema Database: Tabel `reading_sessions`

Tabel `reading_sessions` menyimpan log riwayat pembacaan individual.

```sql
CREATE TABLE reading_sessions (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    schedule_id UUID NOT NULL REFERENCES plan_schedules(id) ON DELETE CASCADE,
    start_position JSONB NOT NULL,
    end_position JSONB NOT NULL,
    started_at TIMESTAMPTZ NOT NULL,
    ended_at TIMESTAMPTZ NOT NULL,
    duration_seconds INTEGER NOT NULL DEFAULT 0,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- Index untuk pencarian histori cepat berdasarkan schedule
CREATE INDEX idx_reading_sessions_schedule_id ON reading_sessions(schedule_id);
CREATE INDEX idx_reading_sessions_created_at ON reading_sessions(created_at ASC);
```

### Format Nilai `start_position` & `end_position` (JSONB)

```json
{
  "page": 2,
  "surah": 2,
  "verse": 10,
  "juz": 1,
  "surahNameId": "Al-Baqarah",
  "surahNameArabic": "البقرة"
}
```

---

## 3. Penambahan Data pada Endpoint Eksisting

### 3.1 `GET /api/v1/tracker/khatam/plans/active` & `GET /api/v1/tracker/khatam/today`

Tambahkan field `sessionSummary` pada objek `currentSchedule`:

```json
{
  "code": "200",
  "message": "success",
  "data": {
    "plan": { ... },
    "currentSchedule": {
      "id": "s1234567-1234-5678-90ab-cdef12345678",
      "planId": "p1234567-1234-5678-90ab-cdef12345678",
      "dayNumber": 1,
      "scheduledDate": "2026-09-06",
      "startPosition": { "page": 1, "surah": 1, "verse": 1, "juz": 1, "surahNameId": "Al-Fatihah", "surahNameArabic": "الفاتحة" },
      "endPosition": { "page": 8, "surah": 2, "verse": 56, "juz": 1, "surahNameId": "Al-Baqarah", "surahNameArabic": "البقرة" },
      "status": null,
      "sessionSummary": {
        "sessionCount": 2,
        "totalDurationSeconds": 1080,
        "lastReadPosition": {
          "page": 4,
          "surah": 2,
          "verse": 25,
          "juz": 1,
          "surahNameId": "Al-Baqarah",
          "surahNameArabic": "البقرة"
        }
      }
    },
    "progress": { ... }
  }
}
```

- Jika schedule belum pernah dibaca: `sessionSummary` bernilai `null` atau `{"sessionCount": 0, "totalDurationSeconds": 0, "lastReadPosition": null}`.

---

### 3.2 `GET /api/v1/tracker/khatam/plans/:id/overview`

Tambahkan `sessionSummary` pada setiap elemen array `schedules[]`:

```json
{
  "schedules": [
    {
      "id": "s1234567-1234-5678-90ab-cdef12345678",
      "dayNumber": 1,
      "scheduledDate": "2026-09-06",
      "startPosition": {
        "page": 1,
        "surah": 1,
        "verse": 1,
        "juz": 1,
        "surahNameId": "Al-Fatihah",
        "surahNameArabic": "الفاتحة"
      },
      "endPosition": {
        "page": 8,
        "surah": 2,
        "verse": 56,
        "juz": 1,
        "surahNameId": "Al-Baqarah",
        "surahNameArabic": "البقرة"
      },
      "status": "completed",
      "sessionSummary": {
        "sessionCount": 2,
        "totalDurationSeconds": 1080,
        "lastReadPosition": {
          "page": 8,
          "surah": 2,
          "verse": 56,
          "juz": 1,
          "surahNameId": "Al-Baqarah",
          "surahNameArabic": "البقرة"
        }
      }
    }
  ]
}
```

---

## 4. Endpoint Spesifik Reading Sessions

### 4.1 Tambah Sesi Bacaan Baru (Create Session)

- **Endpoint:** `POST /api/v1/tracker/khatam/schedules/:id/sessions`
- **Auth:** Bearer Token
- **Headers:** `X-Request-ID` (Opsional untuk idempotency)

**Request Body:**

```json
{
  "startPosition": {
    "page": 1,
    "surah": 1,
    "verse": 1,
    "juz": 1,
    "surahNameId": "Al-Fatihah",
    "surahNameArabic": "الفاتحة"
  },
  "endPosition": {
    "page": 4,
    "surah": 2,
    "verse": 25,
    "juz": 1,
    "surahNameId": "Al-Baqarah",
    "surahNameArabic": "البقرة"
  },
  "startedAt": "2026-09-06T08:30:00Z",
  "endedAt": "2026-09-06T08:40:00Z",
  "durationSeconds": 600
}
```

**Response `201 Created`:**

```json
{
  "code": "201",
  "message": "success",
  "data": {
    "sessionId": "ses-1234567-1234-5678-90ab-cdef12345678",
    "scheduleId": "s1234567-1234-5678-90ab-cdef12345678",
    "sessionNumber": 1,
    "startPosition": {
      "page": 1,
      "surah": 1,
      "verse": 1,
      "juz": 1,
      "surahNameId": "Al-Fatihah",
      "surahNameArabic": "الفاتحة"
    },
    "endPosition": {
      "page": 4,
      "surah": 2,
      "verse": 25,
      "juz": 1,
      "surahNameId": "Al-Baqarah",
      "surahNameArabic": "البقرة"
    },
    "durationSeconds": 600,
    "createdAt": "2026-09-06T08:40:05Z"
  }
}
```

---

### 4.2 Ambil Riwayat Sesi per Schedule (Get Session History)

- **Endpoint:** `GET /api/v1/tracker/khatam/schedules/:id/sessions`
- **Auth:** Bearer Token
- **Description:** Mengambil seluruh daftar sesi membaca untuk schedule tertentu (digunakan saat modal riwayat sesi dibuka di mobile).

**Response `200 OK`:**

```json
{
  "code": "200",
  "message": "success",
  "data": {
    "scheduleId": "s1234567-1234-5678-90ab-cdef12345678",
    "totalSessions": 2,
    "totalDurationSeconds": 1080,
    "sessions": [
      {
        "id": "ses-1",
        "sessionNumber": 1,
        "startPosition": {
          "page": 1,
          "surah": 1,
          "verse": 1,
          "juz": 1,
          "surahNameId": "Al-Fatihah",
          "surahNameArabic": "الفاتحة"
        },
        "endPosition": {
          "page": 2,
          "surah": 2,
          "verse": 10,
          "juz": 1,
          "surahNameId": "Al-Baqarah",
          "surahNameArabic": "البقرة"
        },
        "startedAt": "2026-09-06T08:30:00Z",
        "endedAt": "2026-09-06T08:40:00Z",
        "durationSeconds": 600
      },
      {
        "id": "ses-2",
        "sessionNumber": 2,
        "startPosition": {
          "page": 3,
          "surah": 2,
          "verse": 11,
          "juz": 1,
          "surahNameId": "Al-Baqarah",
          "surahNameArabic": "البقرة"
        },
        "endPosition": {
          "page": 4,
          "surah": 2,
          "verse": 25,
          "juz": 1,
          "surahNameId": "Al-Baqarah",
          "surahNameArabic": "البقرة"
        },
        "startedAt": "2026-09-06T12:15:00Z",
        "endedAt": "2026-09-06T12:23:00Z",
        "durationSeconds": 480
      }
    ]
  }
}
```

---

## 5. Business Rules & Validations

1. **Hard Boundary Validation:**
   - `startPosition` dan `endPosition` sesi membaca harus berada di dalam batas `startPosition` s/d `endPosition` dari `plan_schedules`.
2. **Posisi Berkelanjutan:**
   - Jika `sessionCount > 0`, `startPosition` sesi berikutnya idealnya melanjutkan ayat setelah `endPosition` dari sesi sebelumnya.
3. **Regenerate Plan (PRD §7):**
   - Saat plan diregenerate, `reading_sessions` lama **TIDAK BOLEH DIHAPUS**.
   - Posisi awal kalkulasi ulang schedule baru diambil dari `MAX(end_position)` pada tabel `reading_sessions` milik user tersebut.
4. **Complete Schedule Atomicity:**
   - Ketika user menekan "Mark as complete" (`POST .../complete`), backend membuat 1 sesi penutup jika ada sisa rentang yang belum tersimpan, lalu meng-update `plan_schedules.status = 'completed'` dalam satu transaksi DB.
