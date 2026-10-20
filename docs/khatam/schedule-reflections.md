# Spesifikasi Backend: Schedule Reflections (Sesi Curhat E2E Encrypted)

Dokumen ini mendefinisikan arsitektur, skema database, kontrak API, dan aturan bisnis untuk fitur **Sesi Curhat (Schedule Reflection)** pasca-tilawah pada aplikasi Qurafy.


## 1. Latar Belakang & Prinsip E2E Encryption

Setelah menyelesaikan target tilawah harian (`CompleteSchedule`), user dapat mencatat refleksi / curhatan personal serta memilih emoji perasaan (*mood/feeling*).

Prinsip **End-to-End (E2E) Encryption**:
1. **Client-Side Encryption:** Mobile app mengenkripsi isi curhat (teks refleksi) menggunakan key user di sisi perangkat sebelum dikirim ke backend.
2. **Blind Backend Storage:** Backend **tidak pernah mendekripsi** atau mengetahui plaintext curhatan. Backend hanya menyimpan `encryptedContent` (ciphertext Base64/Hex) dan `encryptionIv` (Initialization Vector/nonce opsional).
3. **Plain Mood Metadata:** `feelingEmoji` dan `feelingLabel` disimpan secara terbuka (plaintext) untuk kebutuhan visualisasi UI dan filter riwayat perasaan.
4. **Trigger Sesi Curhat:** Refleksi dibuat **hanya pada saat `CompleteSchedule`** (1 schedule = maksimal 1 reflection).

---

## 2. Skema Database: Tabel `schedule_reflections`

```sql
CREATE TABLE schedule_reflections (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    schedule_id UUID NOT NULL REFERENCES plan_schedules(id) ON DELETE CASCADE,
    plan_id UUID NOT NULL REFERENCES khatam_plans(id) ON DELETE CASCADE,
    user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    feeling_emoji VARCHAR(32) NOT NULL,
    feeling_label VARCHAR(100) NOT NULL,
    encrypted_content TEXT NOT NULL,
    encryption_iv TEXT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT uq_schedule_reflections_schedule_id UNIQUE (schedule_id)
);

CREATE INDEX idx_schedule_reflections_plan_id ON schedule_reflections(plan_id);
CREATE INDEX idx_schedule_reflections_user_id ON schedule_reflections(user_id);
```

---

## 3. Kontrak API

### 3.1 `POST /api/v1/tracker/khatam/schedules/:id/complete`

Menyimpan penyelesaian tilawah sekaligus data refleksi curhat dalam 1 database transaction.

**Headers:**
- `Authorization: Bearer <token>`
- `X-Timezone: <timezone>` (opsional)

**Request Body:**
```json
{
  "endPosition": {
    "surah": 78,
    "verse": 19
  },
  "endedAt": "2026-09-24T12:00:00Z",
  "durationSeconds": 600,
  "requestId": "550e8400-e29b-41d4-a716-446655440000",
  "reflection": {
    "feelingEmoji": "🤲",
    "feelingLabel": "Tenang & Bersyukur",
    "encryptedContent": "U2FsdGVkX1+vupppZksvRf5pq5g5XjFRIipRkw++0019uqYsXIPL...",
    "encryptionIv": "dGVzdC1pdi12YWx1ZQ=="
  }
}
```
*(Objek `reflection` bersifat opsional. Jika user tidak mengisi curhat, payload `reflection` boleh dihilangkan atau bernilai `null`)*.

**Response `200 OK`:**
```json
{
  "code": "200",
  "message": "success",
  "data": {
    "scheduleId": "d1c2b3a4-5678-90ab-cdef-1234567890ab",
    "status": "completed",
    "isPlanCompleted": false,
    "progress": {
      "dayNumber": 1,
      "totalDays": 30,
      "percentCompleted": 3,
      "daysRemaining": 29,
      "streak": 1,
      "exactDaysDone": 1,
      "hasMissedSchedule": false,
      "missedDaysCount": 0
    },
    "reflection": {
      "id": "ref-1234567-1234-5678-90ab-cdef12345678",
      "scheduleId": "d1c2b3a4-5678-90ab-cdef-1234567890ab",
      "feelingEmoji": "🤲",
      "feelingLabel": "Tenang & Bersyukur",
      "encryptedContent": "U2FsdGVkX1+vupppZksvRf5pq5g5XjFRIipRkw++0019uqYsXIPL...",
      "encryptionIv": "dGVzdC1pdi12YWx1ZQ==",
      "createdAt": "2026-09-24T12:00:00Z"
    }
  }
}
```

---

### 3.2 `GET /api/v1/tracker/khatam/plans/:id/overview`

Menyertakan field `reflection` pada setiap item daftar `schedules[]` dan card `today`:

**Response `200 OK`:**
```json
{
  "code": "200",
  "message": "success",
  "data": {
    "plan": {
      "id": "p1234567-1234-5678-90ab-cdef12345678",
      "name": "Khatam Ramadhan",
      "startDate": "2026-09-24T00:00:00Z",
      "targetDate": "2026-10-24T00:00:00Z",
      "status": "active"
    },
    "progress": { ... },
    "schedulesSummary": { ... },
    "today": {
      "id": "s1234567-1234-5678-90ab-cdef12345678",
      "dayNumber": 1,
      "scheduledDate": "2026-09-24T00:00:00Z",
      "startPosition": { "surah": 78, "verse": 1, "page": 582, "juz": 30 },
      "endPosition": { "surah": 78, "verse": 19, "page": 582, "juz": 30 },
      "verseCount": 19,
      "estimatedReading": "4 menit",
      "status": "completed",
      "isLocked": false,
      "lockReason": null,
      "sessionSummary": { ... },
      "reflection": {
        "id": "ref-1234567-1234-5678-90ab-cdef12345678",
        "scheduleId": "s1234567-1234-5678-90ab-cdef12345678",
        "feelingEmoji": "🤲",
        "feelingLabel": "Tenang & Bersyukur",
        "encryptedContent": "U2FsdGVkX1+vupppZksvRf5pq5g5XjFRIipRkw++0019uqYsXIPL...",
        "encryptionIv": "dGVzdC1pdi12YWx1ZQ==",
        "createdAt": "2026-09-24T12:00:00Z"
      }
    },
    "schedules": [
      {
        "id": "s1234567-1234-5678-90ab-cdef12345678",
        "dayNumber": 1,
        "scheduledDate": "2026-09-24T00:00:00Z",
        "startPosition": { "surah": 78, "verse": 1, "page": 582, "juz": 30 },
        "endPosition": { "surah": 78, "verse": 19, "page": 582, "juz": 30 },
        "verseCount": 19,
        "estimatedReading": "4 menit",
        "status": "completed",
        "isLocked": false,
        "lockReason": null,
        "sessionSummary": { ... },
        "reflection": {
          "id": "ref-1234567-1234-5678-90ab-cdef12345678",
          "scheduleId": "s1234567-1234-5678-90ab-cdef12345678",
          "feelingEmoji": "🤲",
          "feelingLabel": "Tenang & Bersyukur",
          "encryptedContent": "U2FsdGVkX1+vupppZksvRf5pq5g5XjFRIipRkw++0019uqYsXIPL...",
          "encryptionIv": "dGVzdC1pdi12YWx1ZQ==",
          "createdAt": "2026-09-24T12:00:00Z"
        }
      }
    ],
    "consistency": [ ... ]
  }
}
```

---

### 3.3 `GET /api/v1/tracker/khatam/plans/:id/schedules`

Endpoint daftar schedule berpaginasi juga menyertakan field `reflection` pada masing-masing objek `PlanSchedule`.

---

### 3.4 `GET /api/v1/tracker/khatam/plans/active`

Endpoint dashboard active plan menyertakan field `reflection` pada objek `currentSchedule`.

---

### 3.5 `GET /api/v1/recaps/weekly`

Weekly recap meng-echo refleksi sebagai ciphertext pada setiap item `dailyBreakdown`, berdampingan dengan `planName`, `surahNameId`, `surahNameArabic`, serta `startPosition`/`endPosition` dan `sessions` dari sesi baca aktual hari itu:

```json
{
  "date": "2026-09-28",
  "dayName": "Sen",
  "status": "completed",
  "planName": "Khatam Ramadhan #1",
  "surahNameId": "Al-Ma'idah",
  "surahNameArabic": "المائدة",
  "startPosition": { "page": 106, "surah": 5, "verse": 1, "juz": 6, "surahNameId": "Al-Ma'idah", "surahNameArabic": "المائدة" },
  "endPosition": { "page": 112, "surah": 5, "verse": 40, "juz": 6, "surahNameId": "Al-Ma'idah", "surahNameArabic": "المائدة" },
  "sessions": [
    {
      "startPosition": { "page": 106, "surah": 5, "verse": 1, "juz": 6, "surahNameId": "Al-Ma'idah", "surahNameArabic": "المائدة" },
      "endPosition": { "page": 109, "surah": 5, "verse": 20, "juz": 6, "surahNameId": "Al-Ma'idah", "surahNameArabic": "المائدة" },
      "durationSeconds": 600,
      "startedAt": "2026-09-28T05:10:00+07:00",
      "endedAt": "2026-09-28T05:20:00+07:00"
    }
  ],
  "reflection": {
    "encryptedContent": "U2FsdGVkX1+vupppZksvRf5pq5g5XjFRIipRkw++0019uqYsXIPL...",
    "encryptionIv": "dGVzdC1pdi12YWx1ZQ=="
  }
}
```

Backend tetap **buta**: hanya meneruskan `encrypted_content` dan `encryption_iv` apa adanya, tanpa dekripsi. Recap **tidak** menyertakan `feelingEmoji`/`feelingLabel`. Field `planName`/`surahName*`/`reflection` hanya muncul untuk hari yang punya jadwal khatam; `startPosition`/`endPosition`/`sessions` hanya muncul untuk hari yang punya sesi baca aktual.

---

## 4. Business Rules & Validation

1. **Transaction Atomicity:**
   - Pembuatan record di `schedule_reflections`, `reading_sessions` penutup, dan update status `plan_schedules.status = 'completed'` dijalankan dalam satu DB Transaction (`BeginTx` / `Commit`). Jika salah satu gagal, seluruh operasi di-rollback.
2. **Idempotency Support:**
   - Jika `requestId` yang sama dikirim ulang, data yang sudah tersimpan (termasuk reflection) dikembalikan secara konsisten tanpa duplicate insert (`ON CONFLICT (schedule_id) DO UPDATE` / idempotency cache).
3. **Content Validation:**
   - `encryptedContent` wajib diisi jika object `reflection` dikirim.
   - `feelingEmoji` dan `feelingLabel` wajib diisi jika object `reflection` dikirim.
4. **Preservasi Data saat Regenerate:**
   - Sesuai PRD §7, data schedule masa lalu yang `completed` beserta record `schedule_reflections` **TIDAK DIHAPUS** saat plan di-regenerate.
