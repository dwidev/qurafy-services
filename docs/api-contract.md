# Qurafy API Contract

**Rujukan:** dokumen ini adalah **satu-satunya sumber kebenaran** untuk kontrak API Qurafy — daftar endpoint, request/response shape, dan format error. Dipakai bersama oleh backend (Go) dan repo Flutter.

Jangan ubah shape response atau tambah/hapus endpoint di sini tanpa diskusi — Flutter app sudah dibangun mengasumsikan kontrak ini (lihat `AGENTS.md` §5).

Business rule di balik tiap endpoint (kenapa suatu validasi ada, bagaimana cara enforce-nya di kode) **tidak** didokumentasikan di sini — lihat `docs/backend-requirements.md` §2. Dokumen ini murni bicara _shape_, bukan _logic_.

---

## 0. Global Standards & Headers

1. **Content Headers:**
   - `Content-Type: application/json`
   - `Accept: application/json`
2. **API Security Headers (Client Authentication)** — wajib di semua endpoint:
   - `X-Basic-Auth: Basic <base64>` atau `X-App-Key` + `X-App-Secret` (alternatif)
3. **User Auth Header (Protected Routes):**
   - `Authorization: Bearer <accessToken>`
4. **Client Timezone Header (Opsional, direkomendasikan):**
   - `X-Timezone: <IANA Timezone>` (contoh: `Asia/Jakarta`, `Asia/Makassar`, `Asia/Jayapura`). Default fallback ke `Asia/Jakarta` jika header tidak dikirim. Menentukan batas pergantian hari kalender untuk status schedule (`today`, `missed`, `upcoming`).
5. **JSON Naming Convention:**
   - Semua request body dan response payload **WAJIB** menggunakan `camelCase` (contoh: `startDate`, `targetDate`, `startPosition`, `durationSeconds`, `requestId`), kecuali raw proxy response dari upstream Quran.com API.

Base URL (local dev): `http://localhost:8080` · Android Emulator: `http://10.0.2.2:8080`

---

## 1. Authentication (`/api/v1/auth`)

### 1.1 Google Sign-In with Firebase ID Token

- **Endpoint:** `POST /api/v1/auth/google`
- **Auth:** API Security Headers
- **Description:** Verifikasi Firebase ID token dari Google Sign-In di mobile. Find-or-create user, issue JWT access token + refresh token + user profile.

**Request:**

```json
{ "idToken": "eyJhbGciOiJSUzI1NiIs..." }
```

**Response `200 OK`:**

```json
{
  "data": {
    "accessToken": "eyJhbGciOiJIUzI1NiIs...",
    "refreshToken": "d7a8f9c0...",
    "expiresIn": 900,
    "user": {
      "id": "a3b8c9d0-1234-5678-90ab-cdef12345678",
      "firebaseUid": "firebase_uid_123",
      "name": "Fahmi",
      "email": "fahmi@example.com",
      "image": "https://lh3.googleusercontent.com/..."
    }
  }
}
```

### 1.2 Refresh Access Token

- **Endpoint:** `POST /api/v1/auth/refresh`
- **Auth:** API Security Headers
- **Description:** Rotate refresh token, issue access token baru.

**Request:**

```json
{ "refreshToken": "d7a8f9c0..." }
```

**Response `200 OK`:**

```json
{
  "data": {
    "accessToken": "eyJhbGciOiJIUzI1NiIs...",
    "refreshToken": "e8b9f0a1...",
    "expiresIn": 900
  }
}
```

### 1.3 Logout

- **Endpoint:** `POST /api/v1/auth/logout`
- **Auth:** API Security Headers + Bearer Token
- **Description:** Revoke refresh token, blacklist access token di Redis.

**Request:**

```json
{ "refreshToken": "e8b9f0a1..." }
```

**Response:** `204 No Content`

---

## 2. Quran Proxy & Content (`/api/v1/quran`)

Semua endpoint di bawah ini: **Auth:** API Security Headers. Proxy read-only ke Quran.com API v4 / in-memory metadata, response di-cache di Redis (lihat `docs/backend-requirements.md` §5).

| Endpoint                                     | Deskripsi                      |
| -------------------------------------------- | ------------------------------ |
| `GET /api/v1/quran/metadata`                 | Master data Al-Qur'an (114 Surah, 30 Juz, total ayat/pages) |
| `GET /api/v1/quran/chapters`                 | Daftar semua surah             |
| `GET /api/v1/quran/chapters/:chapter/verses` | Ayat per surah                 |
| `GET /api/v1/quran/juz/:juz/verses`          | Ayat per juz                   |
| `GET /api/v1/quran/schedules/:id/verses`     | List ayat sesuai rentang schedule (Focus/Reader mode) |

`GET /api/v1/read/progress` — generic reader progress (non-khatam), **Auth:** Bearer Token *(Status: Ditunda / Deferred / Nanti Dulu)*.

### 2.1 Quran Metadata (Master Data)

- **Endpoint:** `GET /api/v1/quran/metadata`
- **Auth:** API Security Headers
- **Description:** Mengembalikan seluruh master data Al-Qur'an (Mushaf Madani Standar) mencakup total ayat, total halaman, boundary 30 Juz, dan metadata 114 Surah. Digunakan oleh mobile untuk caching lokal dan kalkulasi preview rencana khatam tanpa latency.

**Response `200 OK`:**

```json
{
  "code": "200",
  "message": "success",
  "data": {
    "totalVerses": 6236,
    "totalPages": 604,
    "totalJuz": 30,
    "totalSurahs": 114,
    "juzList": [
      {
        "juz": 1,
        "surah": 1,
        "verse": 1,
        "surahName": "Al-Fatihah",
        "startPage": 1,
        "globalVerseIndex": 1
      },
      {
        "juz": 2,
        "surah": 2,
        "verse": 142,
        "surahName": "Al-Baqarah",
        "startPage": 22,
        "globalVerseIndex": 149
      }
    ],
    "surahList": [
      {
        "number": 1,
        "nameAr": "الفاتحة",
        "nameEn": "Al-Fatihah",
        "startPage": 1,
        "endPage": 1,
        "totalVerses": 7
      },
      {
        "number": 2,
        "nameAr": "البقرة",
        "nameEn": "Al-Baqarah",
        "startPage": 2,
        "endPage": 49,
        "totalVerses": 286
      }
    ]
  }
}
```

### 2.2 Get Verses by Schedule (Focus / Reader Mode)

- **Endpoint:** `GET /api/v1/quran/schedules/:id/verses`
- **Auth:** API Security Headers + Bearer Token
- **Description:** Mengambil kumpulan ayat sesuai batasan rentang target hari tersebut (`startPosition` s/d `endPosition`). Dilengkapi dengan `nextVerse` (target ayat pertama jadwal berikutnya) untuk ditampilkan di bagian paling bawah reader screen mobile.

**Response `200 OK`:**

```json
{
  "code": "200",
  "message": "success",
  "data": {
    "scheduleId": "s1234567-1234-5678-90ab-cdef12345678",
    "startPosition": {
      "page": 1,
      "surah": 1,
      "verse": 1,
      "juz": 1,
      "surahName": "Al-Fatihah"
    },
    "endPosition": {
      "page": 8,
      "surah": 2,
      "verse": 56,
      "juz": 1,
      "surahName": "Al-Baqarah"
    },
    "nextVerse": {
      "page": 8,
      "surah": 2,
      "verse": 57,
      "juz": 1,
      "surahName": "Al-Baqarah",
      "textUthmani": "وَظَلَّلْنَا عَلَيْكُمُ ٱلْغَمَامَ...",
      "data": {
        "id": 64,
        "verse_number": 57,
        "verse_key": "2:57",
        "text_uthmani": "وَظَلَّلْنَا عَلَيْكُمُ ٱلْغَمَامَ...",
        "page_number": 8,
        "juz_number": 1
      }
    },
    "totalVerses": 63,
    "verses": [
      {
        "id": 1,
        "verse_number": 1,
        "verse_key": "1:1",
        "text_uthmani": "بِسْمِ ٱللَّهِ ٱلرَّحْمَـٰنِ ٱلرَّحِيمِ",
        "page_number": 1,
        "juz_number": 1
      }
    ]
  }
}
```

---

## 3. Khatam Plan Tracker (`/api/v1/tracker/khatam`)

**Auth (semua endpoint di section ini):** API Security Headers + Bearer Token, kecuali disebutkan lain.

### 3.1 `ReadingPosition` Value Object

Semua field posisi (start/end plan, schedule, session) memakai struktur sama:

```json
{ "page": 1, "surah": 1, "verse": 1, "juz": 1, "surahName": "Al-Fatihah" }
```

### 3.2 Create Khatam Plan

- **Endpoint:** `POST /api/v1/tracker/khatam/plans`
- **Description:** Buat plan aktif baru, generate daily schedule otomatis. `409 Conflict` kalau sudah ada plan aktif.
- **Date Parameters:**
  - `startDate`: Opsional (`YYYY-MM-DD`). Default: Hari ini (`Today`). Klien dapat mengirim tanggal masa depan jika rencana khatam dimulai nanti.
  - `targetDate`: Wajib (`YYYY-MM-DD`). Harus sama dengan atau setelah `startDate`.
- **Starting Position Options (`startPosition`):** User dapat memilih salah satu mode awal bacaan:
  1. **By Page:** `{ "page": 10 }` (otomatis resolve surah/ayat awal halaman 10)
  2. **By Surah & Verse:** `{ "surah": 2, "verse": 142 }` (paling presisi)
  3. **By Juz:** `{ "juz": 30 }` (otomatis resolve surah/ayat awal juz 30)
  4. **Default / Dari Awal:** `{}` atau omit (default ke Al-Fatihah 1:1)

**Request Example (by Surah & Verse):**

```json
{
  "name": "Khatam Ramadhan",
  "startDate": "2026-09-06",
  "targetDate": "2026-10-06",
  "startPosition": {
    "surah": 2,
    "verse": 142
  },
  "startSource": "manual"
}
```

**Response `201 Created`:**

```json
{
  "data": {
    "plan": {
      "id": "f8c3b2a1-1234-5678-90ab-cdef12345678",
      "userId": "a3b8c9d0-1234-5678-90ab-cdef12345678",
      "name": "Khatam Ramadhan",
      "startPosition": {
        "page": 1,
        "surah": 1,
        "verse": 1,
        "juz": 1,
        "surahName": "Al-Fatihah"
      },
      "startSource": "manual",
      "startDate": "2026-09-06T00:00:00Z",
      "targetDate": "2026-10-06T00:00:00Z",
      "status": "active"
    },
    "schedules": [
      {
        "id": "s1234567-1234-5678-90ab-cdef12345678",
        "planId": "f8c3b2a1-1234-5678-90ab-cdef12345678",
        "dayNumber": 1,
        "scheduledDate": "2026-09-06T00:00:00Z",
        "startPosition": {
          "page": 1,
          "surah": 1,
          "verse": 1,
          "juz": 1,
          "surahName": "Al-Fatihah"
        },
        "endPosition": {
          "page": 21,
          "surah": 2,
          "verse": 1,
          "juz": 2,
          "surahName": "Al-Baqarah"
        },
        "status": null
      }
    ]
  }
}
```

### 3.3 Get Active Khatam Plan (Home Dashboard)

- **Endpoint:** `GET /api/v1/tracker/khatam/plans/active`
- **Description:** Endpoint utama dashboard home. Mengembalikan data plan aktif, target bacaan saat ini (`currentSchedule`: jadwal hari ini jika belum selesai, atau jadwal berikutnya jika hari ini sudah beres), dan metrik progres (`progress`).

**Response `200 OK`:**

```json
{
  "data": {
    "plan": {
      "id": "f8c3b2a1-1234-5678-90ab-cdef12345678",
      "userId": "a3b8c9d0-1234-5678-90ab-cdef12345678",
      "name": "Khatam Ramadhan",
      "startPosition": {
        "page": 1,
        "surah": 1,
        "verse": 1,
        "juz": 1,
        "surahName": "Al-Fatihah"
      },
      "startSource": "manual",
      "startDate": "2026-09-06T00:00:00Z",
      "targetDate": "2026-10-06T00:00:00Z",
      "status": "active"
    },
    "currentSchedule": {
      "id": "s1234567-1234-5678-90ab-cdef12345678",
      "dayNumber": 1,
      "scheduledDate": "2026-09-06T00:00:00Z",
      "startPosition": {
        "page": 1,
        "surah": 1,
        "verse": 1,
        "juz": 1,
        "surahName": "Al-Fatihah"
      },
      "endPosition": {
        "page": 21,
        "surah": 2,
        "verse": 1,
        "juz": 2,
        "surahName": "Al-Baqarah"
      },
      "verseCount": 208,
      "estimatedReading": "52m",
      "isToday": true,
      "status": "today"
    },
    "progress": {
      "dayNumber": 1,
      "totalDays": 30,
      "percentCompleted": 0,
      "daysRemaining": 29,
      "streak": 0,
      "exactDaysDone": 0
    }
  }
}
```

### 3.4 Get Plan by ID

- **Endpoint:** `GET /api/v1/tracker/khatam/plans/:id`
- **Response shape:** sama seperti §3.3, untuk plan tertentu (bukan hanya yang aktif — termasuk plan `completed`/`cancelled` untuk histori).

### 3.5 Get Plan Overview (Detail Screen)

- **Endpoint:** `GET /api/v1/tracker/khatam/plans/:id/overview`
- **Description:** Aggregate read model khusus untuk screen Plan Detail Flutter (progress card, today card, full journey list, consistency calendar). Murni komposisi dari data yang sama dengan §3.3/§3.9/§3.10 — tidak ada business rule baru. Lihat `docs/backend-requirements.md` §2.8 untuk catatan implementasi.

**Response `200 OK`:**

```json
{
  "data": {
    "plan": {
      "id": "f8c3b2a1-1234-5678-90ab-cdef12345678",
      "name": "Khatam Ramadhan",
      "startDate": "2026-09-06T00:00:00Z",
      "targetDate": "2026-10-06T00:00:00Z",
      "status": "active"
    },
    "progress": {
      "dayNumber": 1,
      "totalDays": 30,
      "percentCompleted": 0,
      "daysRemaining": 29,
      "streak": 0,
      "exactDaysDone": 0
    },
    "today": {
      "id": "s1234567-1234-5678-90ab-cdef12345678",
      "dayNumber": 1,
      "scheduledDate": "2026-09-06T00:00:00Z",
      "startPosition": {
        "page": 1,
        "surah": 1,
        "verse": 1,
        "juz": 1,
        "surahName": "Al-Fatihah"
      },
      "endPosition": {
        "page": 21,
        "surah": 2,
        "verse": 1,
        "juz": 2,
        "surahName": "Al-Baqarah"
      },
      "estimatedReading": "52m",
      "status": "pending"
    },
    "schedules": [
      {
        "id": "s1234567-1234-5678-90ab-cdef12345678",
        "dayNumber": 1,
        "scheduledDate": "2026-09-06T00:00:00Z",
        "startPosition": {
          "page": 1,
          "surah": 1,
          "verse": 1,
          "juz": 1,
          "surahName": "Al-Fatihah"
        },
        "endPosition": {
          "page": 21,
          "surah": 2,
          "verse": 1,
          "juz": 2,
          "surahName": "Al-Baqarah"
        },
        "verseCount": 208,
        "status": "pending"
      }
    ],
    "consistency": [
      { "date": "2026-09-06", "status": "pending" },
      { "date": "2026-09-07", "status": "upcoming" }
    ]
  }
}
```

**Catatan field:**

- `progress.*` dan `consistency[].status` dihitung on-the-fly, bukan dibaca langsung dari kolom `status` di `plan_schedules` (nullable — lihat `docs/backend-requirements.md` §2.3).
- `schedules[]` di endpoint overview dibatasi maksimal 10 data schedule untuk ringkasan journey. Untuk list lengkap/berikutnya, gunakan `GET /api/v1/tracker/khatam/plans/:id/schedules` (paginated).
- `today.status` / `schedules[].status` di response ini computed (`pending`/`completed`/`missed`), berbeda dari nilai mentah kolom DB yang hanya `completed`/`missed`/`NULL`.
- `today.estimatedReading` opsional — omit kalau logic estimasi durasi belum ada.

### 3.6 Regenerate / Update Plan Target Date

- **Endpoint:** `POST /api/v1/tracker/khatam/plans/:id/regenerate`

**Request:**

```json
{ "targetDate": "2026-10-20" }
```

**Response shape:** sama seperti §3.2 (`plan` + `schedules` baru dari hari ini/besok ke depan — histori lama tidak berubah).

### 3.7 Cancel Plan

- **Endpoint:** `POST /api/v1/tracker/khatam/plans/:id/cancel`
- **Response `200 OK`:**

```json
{
  "code": "200",
  "message": "Success cancel the plan"
}
```

### 3.8 Get Today's Schedule (Focus Screen)

- **Endpoint:** `GET /api/v1/tracker/khatam/today`
- **Description:** Primary query home screen. Auto-mark past schedule jadi `missed`, return schedule hari ini.

**Response `200 OK`:**

```json
{
  "data": {
    "id": "s1234567-1234-5678-90ab-cdef12345678",
    "planId": "f8c3b2a1-1234-5678-90ab-cdef12345678",
    "dayNumber": 1,
    "scheduledDate": "2026-09-06T00:00:00Z",
    "startPosition": {
      "page": 1,
      "surah": 1,
      "verse": 1,
      "juz": 1,
      "surahName": "Al-Fatihah"
    },
    "endPosition": {
      "page": 21,
      "surah": 2,
      "verse": 1,
      "juz": 2,
      "surahName": "Al-Baqarah"
    },
    "status": null
  }
}
```

### 3.9 Get Schedules for Plan (Full Journey / Paginated)

- **Endpoint:** `GET /api/v1/tracker/khatam/plans/:id/schedules`
- **Query Params:**
  - `page` (optional, default: `1`, min: `1`)
  - `limit` (optional, default: `10`, max: `50`)
- **Response `200 OK`:**

```json
{
  "code": "200",
  "message": "success",
  "data": {
    "items": [
      {
        "id": "s1234567-1234-5678-90ab-cdef12345678",
        "planId": "f8c3b2a1-1234-5678-90ab-cdef12345678",
        "dayNumber": 1,
        "scheduledDate": "2026-09-06T00:00:00Z",
        "startPosition": {
          "page": 1,
          "surah": 1,
          "verse": 1,
          "juz": 1,
          "surahName": "Al-Fatihah"
        },
        "endPosition": {
          "page": 21,
          "surah": 2,
          "verse": 1,
          "juz": 2,
          "surahName": "Al-Baqarah"
        },
        "status": null
      }
    ],
    "pagination": {
      "page": 1,
      "limit": 10,
      "totalItems": 30,
      "totalPages": 3,
      "hasNextPage": true
    }
  }
}
```

### 3.10 Create/Start Reading Session

- **Endpoint:** `POST /api/v1/tracker/khatam/schedules/:id/sessions`
- **Description:** Mulai/tambah reading session untuk schedule tertentu. `requestId` opsional — di-generate otomatis oleh backend jika tidak dikirim oleh client.

**Request:**

```json
{
  "startPosition": { "page": 1, "surah": 1, "verse": 1 },
  "endPosition": { "page": 2, "surah": 2, "verse": 5 },
  "startedAt": "2026-09-07T12:00:00Z",
  "endedAt": "2026-09-07T12:15:00Z",
  "durationSeconds": 900
}
```

**Response `201 Created`:**

```json
{
  "code": "201",
  "message": "Success create reading session"
}
```

### 3.11 Complete Schedule (Mark Today Finished)

- **Endpoint:** `POST /api/v1/tracker/khatam/schedules/:id/complete`
- **Rate-limited:** Ya (60 req/min)
- **Description:** Validasi reading position terhadap schedule boundary, buat reading session, update schedule status — 1 DB transaction. `requestId` opsional — di-generate otomatis oleh backend jika tidak dikirim oleh client.

**Request:**

```json
{
  "endPosition": { "page": 21, "surah": 2, "verse": 141 },
  "endedAt": "2026-09-06T12:30:00Z",
  "durationSeconds": 1200
}
```

**Response `200 OK`:**

```json
{
  "code": "200",
  "message": "Success complete reading schedule",
  "data": {
    "scheduleId": "s1234567-1234-5678-90ab-cdef12345678",
    "status": "completed",
    "isPlanCompleted": false,
    "progress": {
      "dayNumber": 1,
      "totalDays": 30,
      "percentCompleted": 3,
      "daysRemaining": 29,
      "streak": 1,
      "exactDaysDone": 1
    }
  }
}
```

---

## 4. User Settings (`/api/v1/settings`)

**Auth:** API Security Headers + Bearer Token.

### 4.1 Get User Settings

- **Endpoint:** `GET /api/v1/settings`

**Response `200 OK`:**

```json
{
  "data": {
    "userId": "a3b8c9d0-1234-5678-90ab-cdef12345678",
    "theme": "system",
    "readerMode": "verse",
    "arabicFontSize": 4,
    "showTranslation": true,
    "showTransliteration": true,
    "updatedAt": "2026-09-06T15:00:00Z"
  }
}
```

### 4.2 Update User Settings

- **Endpoint:** `PATCH /api/v1/settings`

**Request:**

```json
{
  "theme": "dark",
  "readerMode": "mushaf",
  "arabicFontSize": 5,
  "showTranslation": true,
  "showTransliteration": false
}
```

**Response `200 OK`:**

```json
{
  "code": "200",
  "message": "Success update user settings"
}
```

---

## 5. Endpoint Summary

```http
# Auth
POST /api/v1/auth/google
POST /api/v1/auth/refresh
POST /api/v1/auth/logout

# Quran (proxy + cache)
GET /api/v1/quran/metadata
GET /api/v1/quran/chapters
GET /api/v1/quran/chapters/:chapter/verses
GET /api/v1/quran/juz/:juz/verses
GET /api/v1/quran/schedules/:id/verses

# Reading (generic reader progress, non-khatam)
GET /api/v1/read/progress

# Khatam Plan
POST   /api/v1/tracker/khatam/plans
GET    /api/v1/tracker/khatam/plans/active
GET    /api/v1/tracker/khatam/plans/:id
GET    /api/v1/tracker/khatam/plans/:id/overview
POST   /api/v1/tracker/khatam/plans/:id/regenerate
POST   /api/v1/tracker/khatam/plans/:id/cancel

# Daily Schedule & Reading Session
GET  /api/v1/tracker/khatam/today
GET  /api/v1/tracker/khatam/plans/:id/schedules
POST /api/v1/tracker/khatam/schedules/:id/sessions
POST /api/v1/tracker/khatam/schedules/:id/complete

# User Settings
GET   /api/v1/settings
PATCH /api/v1/settings
```

---

## 6. Standard Error Format

```json
{
  "code": "KHATAM_PLAN_ALREADY_ACTIVE",
  "message": "user already has an active khatam plan"
}
```

| HTTP Status | Code Example                 | Description                                                |
| ----------- | ---------------------------- | ---------------------------------------------------------- |
| `400`       | `INVALID_REQUEST`            | Validation failure / invalid JSON / bad date format        |
| `401`       | `UNAUTHORIZED`               | Missing/invalid API security headers atau JWT access token |
| `404`       | `KHATAM_NO_ACTIVE_PLAN`      | Resource not found                                         |
| `409`       | `KHATAM_PLAN_ALREADY_ACTIVE` | Active plan conflict                                       |
| `422`       | —                            | Semantic validation error                                  |
| `429`       | `TOO_MANY_REQUESTS`          | Rate limit exceeded                                        |
| `500`       | `INTERNAL_SERVER_ERROR`      | Internal server error                                      |
