# Qurafy API Contract

**Rujukan:** dokumen ini adalah **satu-satunya sumber kebenaran** untuk kontrak API Qurafy — daftar endpoint, request/response shape, dan format error. Dipakai bersama oleh backend (Go) dan repo Flutter.

Jangan ubah shape response atau tambah/hapus endpoint di sini tanpa diskusi — Flutter app dibangun mengasumsikan kontrak ini (lihat `AGENTS.md` §5).

Business rule di balik tiap endpoint (kenapa suatu validasi ada, bagaimana cara enforce-nya di kode) **tidak** didokumentasikan di sini — lihat `docs/backend-requirements.md` §2. Dokumen ini murni bicara _shape_, bukan _logic_.

---

## 0. Global Headers Standard

1. **Content Headers:**
   - `Content-Type: application/json`
   - `Accept: application/json`
2. **API Security Headers (Client Authentication)** — wajib di semua endpoint di bawah `/api/v1`:
   - `X-Basic-Auth: Basic <base64>` atau `X-App-Key` + `X-App-Secret` (alternatif)
3. **User Auth Header (Protected Routes):**
   - `Authorization: Bearer <accessToken>`

Base URL (local dev): `http://localhost:8080` · Android Emulator: `http://10.0.2.2:8080`

---

## 1. System Health Check

Endpoint monitoring & container orchestration (tidak memerlukan API Security Headers).

### 1.1 Liveness Probe

- **Endpoint:** `GET /healthz`
- **Auth:** None
- **Response `200 OK`:**

```json
{
  "status": "ok"
}
```

### 1.2 Readiness Probe

- **Endpoint:** `GET /readyz`
- **Auth:** None
- **Description:** Memeriksa konektivitas ke PostgreSQL dan Redis.
- **Response `200 OK`:**

```json
{
  "status": "ready"
}
```

- **Error Response `503 Service Unavailable`:**

```json
{
  "code": "DATABASE_UNAVAILABLE",
  "message": "database service is currently unavailable"
}
```

---

## 2. Authentication (`/api/v1/auth`)

Semua endpoint di bawah ini memerlukan **API Security Headers** dan menerapkan rate limiter.

### 2.1 Google Sign-In with Firebase ID Token

- **Endpoint:** `POST /api/v1/auth/google`
- **Auth:** API Security Headers
- **Rate-limited:** Ya
- **Description:** Verifikasi Firebase ID token dari Google Sign-In di Flutter. Find-or-create user, issue JWT access token + refresh token + profil user.

**Request:**

```json
{
  "idToken": "eyJhbGciOiJSUzI1NiIs..."
}
```

**Response `200 OK`:**

```json
{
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
```

### 2.2 Refresh Access Token

- **Endpoint:** `POST /api/v1/auth/refresh`
- **Auth:** API Security Headers
- **Rate-limited:** Ya
- **Description:** Rotate refresh token, issue access token dan refresh token baru.

**Request:**

```json
{
  "refreshToken": "d7a8f9c0..."
}
```

**Response `200 OK`:**

```json
{
  "accessToken": "eyJhbGciOiJIUzI1NiIs...",
  "refreshToken": "e8b9f0a1...",
  "expiresIn": 900
}
```

### 2.3 Logout

- **Endpoint:** `POST /api/v1/auth/logout`
- **Auth:** API Security Headers + Bearer Token
- **Rate-limited:** Ya
- **Description:** Revoke refresh token di database, blacklist access token di Redis sampai TTL aslinya habis.

**Request:**

```json
{
  "refreshToken": "e8b9f0a1..."
}
```

**Response:** `204 No Content`

---

## 3. Quran Proxy & Content (`/api/v1/quran`)

Proxy read-only ke Quran.com API v4, response di-cache di Redis (TTL 24 jam). Memakai standard response wrapper `{ "code": "200", "message": "success", "data": ... }`.

### 3.1 Get All Chapters (Daftar Surah)

- **Endpoint:** `GET /api/v1/quran/chapters`
- **Auth:** API Security Headers
- **Description:** Mengambil metadata 114 surah (nama arab, transliterasi, arti bahasa Inggris, jumlah ayat, rentang halaman mushaf). Redis key: `quran:chapters`.

**Response `200 OK`:**

```json
{
  "code": "200",
  "message": "success",
  "data": {
    "chapters": [
      {
        "id": 1,
        "revelation_place": "makkah",
        "revelation_order": 5,
        "bismillah_pre": false,
        "name_simple": "Al-Fatihah",
        "name_complex": "Al-Fātiḥah",
        "name_arabic": "الفاتحة",
        "verses_count": 7,
        "pages": [1, 1],
        "translated_name": {
          "language_name": "english",
          "name": "The Opener"
        }
      },
      {
        "id": 2,
        "revelation_place": "madinah",
        "revelation_order": 87,
        "bismillah_pre": true,
        "name_simple": "Al-Baqarah",
        "name_complex": "Al-Baqarah",
        "name_arabic": "البقرة",
        "verses_count": 286,
        "pages": [2, 49],
        "translated_name": {
          "language_name": "english",
          "name": "The Cow"
        }
      }
    ]
  }
}
```

### 3.2 Get Verses by Chapter (Ayat per Surah)

- **Endpoint:** `GET /api/v1/quran/chapters/:chapter/verses`
- **Auth:** API Security Headers
- **Path Params:**
  - `chapter` (integer, 1–114, required): nomor surah
- **Description:** Mengambil semua ayat dalam surah tertentu beserta potongan kata (word-by-word with transliteration/translation) dan terjemahan Bahasa Indonesia (Kemenag). Backend otomatis melakukan pagination agregasi ke upstream Quran API. Redis key: `quran:chapter:{chapter}`.

**Response `200 OK`:**

```json
{
  "code": "200",
  "message": "success",
  "data": {
    "verses": [
      {
        "id": 1,
        "verse_number": 1,
        "verse_key": "1:1",
        "hizb_number": 1,
        "rub_el_hizb_number": 1,
        "ruku_number": 1,
        "manzil_number": 1,
        "sajdah_number": null,
        "text_uthmani": "بِسْمِ ٱللَّهِ ٱلرَّحْمَـٰنِ ٱلرَّحِيمِ",
        "chapter_id": 1,
        "page_number": 1,
        "juz_number": 1,
        "words": [
          {
            "id": 1,
            "position": 1,
            "audio_url": "wbw/001_001_001.mp3",
            "char_type_name": "word",
            "text_uthmani": "بِسْمِ",
            "text_qpc_hafs": "بِسْمِ",
            "page_number": 1,
            "line_number": 2,
            "translation": {
              "text": "In (the) name",
              "language_name": "english"
            },
            "transliteration": {
              "text": "bis'mi",
              "language_name": "english"
            }
          },
          {
            "id": 2,
            "position": 2,
            "audio_url": "wbw/001_001_002.mp3",
            "char_type_name": "word",
            "text_uthmani": "ٱللَّهِ",
            "text_qpc_hafs": "ٱللَّهِ",
            "page_number": 1,
            "line_number": 2,
            "translation": {
              "text": "(of) Allah",
              "language_name": "english"
            },
            "transliteration": {
              "text": "l-lahi",
              "language_name": "english"
            }
          }
        ],
        "translations": [
          {
            "id": 33,
            "resource_id": 33,
            "text": "Dengan nama Allah Yang Maha Pengasih, Maha Penyayang."
          }
        ]
      }
    ],
    "total_records": 7
  }
}
```

### 3.3 Get Verses by Juz (Ayat per Juz)

- **Endpoint:** `GET /api/v1/quran/juz/:juz/verses`
- **Auth:** API Security Headers
- **Path Params:**
  - `juz` (integer, 1–30, required): nomor juz
- **Description:** Mengambil semua ayat dalam satu juz tertentu (dapat melintasi beberapa surah). Redis key: `quran:juz:{juz}`.

**Response `200 OK`:**

```json
{
  "code": "200",
  "message": "success",
  "data": {
    "verses": [
      {
        "id": 1,
        "verse_number": 1,
        "verse_key": "1:1",
        "hizb_number": 1,
        "rub_el_hizb_number": 1,
        "ruku_number": 1,
        "manzil_number": 1,
        "sajdah_number": null,
        "text_uthmani": "بِسْمِ ٱللَّهِ ٱلرَّحْمَـٰنِ ٱلرَّحِيمِ",
        "chapter_id": 1,
        "page_number": 1,
        "juz_number": 1,
        "words": [ ... ],
        "translations": [
          {
            "id": 33,
            "resource_id": 33,
            "text": "Dengan nama Allah Yang Maha Pengasih, Maha Penyayang."
          }
        ]
      }
    ],
    "total_records": 148
  }
}
```

### 3.4 Get Verses by Schedule Range (Focus / Reader Mode)

- **Endpoint:** `GET /api/v1/quran/schedules/:id/verses`
- **Auth:** API Security Headers + Bearer Token
- **Path Params:**
  - `id` (UUID schedule, required)
- **Description:** Mengambil potongan ayat spesifik yang sesuai dengan target rentang bacaan jadwal hari ini (`startPosition` s/d `endPosition`). Backend secara otomatis mem-filter dan menyatukan ayat lintas surah bila diperlukan.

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
      "page": 21,
      "surah": 2,
      "verse": 141,
      "juz": 1,
      "surahName": "Al-Baqarah"
    },
    "totalVerses": 148,
    "verses": [
      {
        "id": 1,
        "verse_number": 1,
        "verse_key": "1:1",
        "hizb_number": 1,
        "rub_el_hizb_number": 1,
        "ruku_number": 1,
        "manzil_number": 1,
        "sajdah_number": null,
        "text_uthmani": "بِسْمِ ٱللَّهِ ٱلرَّحْمَـٰنِ ٱلرَّحِيمِ",
        "chapter_id": 1,
        "page_number": 1,
        "juz_number": 1,
        "words": [ ... ],
        "translations": [ ... ]
      }
    ]
  }
}
```

> **Catatan:** `GET /api/v1/read/progress` — generic reader progress non-khatam *(Status: Ditunda / Deferred / Nanti Dulu)*.

---

## 4. Khatam Plan Tracker (`/api/v1/tracker/khatam`)

**Auth (semua endpoint di section ini):** API Security Headers + Bearer Token.

### 4.1 `ReadingPosition` Value Object

Semua field posisi bacaan memakai struktur seragam:

```json
{
  "page": 1,
  "surah": 1,
  "verse": 1,
  "juz": 1,
  "surahName": "Al-Fatihah"
}
```

### 4.2 Create Khatam Plan

- **Endpoint:** `POST /api/v1/tracker/khatam/plans`
- **Description:** Buat plan aktif baru dan generate daily schedule otomatis. Mengembalikan `409 Conflict` jika user sudah memiliki plan aktif.

**Request:**

```json
{
  "name": "Khatam Ramadhan",
  "start_date": "2026-09-06",
  "target_date": "2026-10-06",
  "start_position": {
    "page": 1,
    "surah": 1,
    "verse": 1
  },
  "start_source": "manual"
}
```

**Response `201 Created`:**

```json
{
  "code": "201",
  "message": "success",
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
          "verse": 141,
          "juz": 1,
          "surahName": "Al-Baqarah"
        },
        "status": null
      }
    ]
  }
}
```

### 4.3 Get Active Khatam Plan (Home Dashboard)

- **Endpoint:** `GET /api/v1/tracker/khatam/plans/active`
- **Description:** Endpoint utama dashboard home. Mengembalikan data plan aktif, target bacaan aktif (`currentSchedule`: jadwal hari ini atau jadwal terdekat berikutnya), dan metrik progres (`progress`).

**Response `200 OK`:**

```json
{
  "code": "200",
  "message": "success",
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
        "verse": 141,
        "juz": 1,
        "surahName": "Al-Baqarah"
      },
      "verseCount": 148,
      "estimatedReading": "37m",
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

### 4.4 Get Plan by ID (Detail Histori Plan)

- **Endpoint:** `GET /api/v1/tracker/khatam/plans/:id`
- **Description:** Mengambil detail entitas plan berdasarkan ID (termasuk plan status `completed` atau `cancelled`).

**Response `200 OK`:**

```json
{
  "code": "200",
  "message": "success",
  "data": {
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
  }
}
```

### 4.5 Get Plan Overview (Detail Screen)

- **Endpoint:** `GET /api/v1/tracker/khatam/plans/:id/overview`
- **Description:** Komposisi agregat untuk halaman Plan Detail di mobile (progress card, today card, ringkasan journey schedules, dan consistency calendar).

**Response `200 OK`:**

```json
{
  "code": "200",
  "message": "success",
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
        "verse": 141,
        "juz": 1,
        "surahName": "Al-Baqarah"
      },
      "verseCount": 148,
      "estimatedReading": "37m",
      "status": "today"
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
          "verse": 141,
          "juz": 1,
          "surahName": "Al-Baqarah"
        },
        "verseCount": 148,
        "estimatedReading": "37m",
        "status": "today"
      }
    ],
    "consistency": [
      { "date": "2026-09-06", "status": "today" },
      { "date": "2026-09-07", "status": "upcoming" }
    ]
  }
}
```

### 4.6 Regenerate Plan (Pace Adjustment)

- **Endpoint:** `POST /api/v1/tracker/khatam/plans/:id/regenerate`
- **Description:** Menghitung ulang jadwal bacaan dari hari ini sampai `targetDate` baru. Tidak mengubah histori jadwal/session yang sudah lewat.

**Request:**

```json
{
  "target_date": "2026-11-15"
}
```

**Response `200 OK`:**

```json
{
  "code": "200",
  "message": "success",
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
      "targetDate": "2026-11-15T00:00:00Z",
      "status": "active"
    },
    "schedules": [ ... ]
  }
}
```

### 4.7 Cancel Plan

- **Endpoint:** `POST /api/v1/tracker/khatam/plans/:id/cancel`
- **Description:** Mengubah status plan aktif menjadi `cancelled`.

**Response `200 OK`:**

```json
{
  "code": "200",
  "message": "Success cancel the plan"
}
```

### 4.8 Get Today's Schedule

- **Endpoint:** `GET /api/v1/tracker/khatam/today`
- **Description:** Mengambil single schedule record untuk hari ini dari plan aktif user.

**Response `200 OK`:**

```json
{
  "code": "200",
  "message": "success",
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
      "verse": 141,
      "juz": 1,
      "surahName": "Al-Baqarah"
    },
    "status": null
  }
}
```

### 4.9 Get Schedules for Plan (Paginated)

- **Endpoint:** `GET /api/v1/tracker/khatam/plans/:id/schedules`
- **Query Params:**
  - `page` (optional, default: `1`, min: `1`)
  - `limit` (optional, default: `10`, max: `50`)

**Response `200 OK`:**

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
          "verse": 141,
          "juz": 1,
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

### 4.10 Create Reading Session

- **Endpoint:** `POST /api/v1/tracker/khatam/schedules/:id/sessions`
- **Description:** Mencatat sesi bacaan untuk schedule tertentu. Idempotent via `request_id`.

**Request:**

```json
{
  "start_position": {
    "page": 1,
    "surah": 1,
    "verse": 1
  },
  "end_position": {
    "page": 2,
    "surah": 2,
    "verse": 5
  },
  "started_at": "2026-09-07T12:00:00Z",
  "ended_at": "2026-09-07T12:15:00Z",
  "duration_seconds": 900,
  "request_id": "9b1deb4d-3b7d-4bad-9bdd-2b0d7b3dcb6d"
}
```

**Response `201 Created`:**

```json
{
  "code": "201",
  "message": "Success create reading session"
}
```

### 4.11 Complete Schedule (Tandai Selesai Target Hari Ini)

- **Endpoint:** `POST /api/v1/tracker/khatam/schedules/:id/complete`
- **Rate-limited:** Ya
- **Description:** Validasi reading position terhadap schedule boundary, buat reading session, update status schedule menjadi `completed` dalam 1 DB transaction. Idempotent via `request_id`.

**Request:**

```json
{
  "end_position": {
    "page": 21,
    "surah": 2,
    "verse": 141
  },
  "ended_at": "2026-09-07T12:30:00Z",
  "duration_seconds": 1200,
  "request_id": "9b1deb4d-3b7d-4bad-9bdd-2b0d7b3dcb6d"
}
```

**Response `200 OK`:**

```json
{
  "code": "200",
  "message": "Success complete reading schedule"
}
```

---

## 5. User Settings (`/api/v1/settings`)

**Auth:** API Security Headers + Bearer Token.

### 5.1 Get User Settings

- **Endpoint:** `GET /api/v1/settings`

**Response `200 OK`:**

```json
{
  "code": "200",
  "message": "success",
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

### 5.2 Update User Settings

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

## 6. Endpoint Summary

```http
# System
GET  /healthz
GET  /readyz

# Auth
POST /api/v1/auth/google
POST /api/v1/auth/refresh
POST /api/v1/auth/logout

# Quran (proxy + cache)
GET  /api/v1/quran/chapters
GET  /api/v1/quran/chapters/:chapter/verses
GET  /api/v1/quran/juz/:juz/verses
GET  /api/v1/quran/schedules/:id/verses

# Reading (generic reader progress, non-khatam - deferred)
GET  /api/v1/read/progress

# Khatam Plan
POST /api/v1/tracker/khatam/plans
GET  /api/v1/tracker/khatam/plans/active
GET  /api/v1/tracker/khatam/plans/:id
GET  /api/v1/tracker/khatam/plans/:id/overview
POST /api/v1/tracker/khatam/plans/:id/regenerate
POST /api/v1/tracker/khatam/plans/:id/cancel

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

## 7. Standard Error Format

Format error seragam di seluruh API:

```json
{
  "code": "INVALID_REQUEST",
  "message": "startDate must be YYYY-MM-DD"
}
```

| HTTP Status | Code Example | Description |
| ----------- | ------------ | ----------- |
| `400` | `INVALID_REQUEST` | Validation failure / invalid JSON / bad date format / missing params |
| `401` | `UNAUTHORIZED` | Missing/invalid API security credentials atau Bearer token |
| `404` | `KHATAM_NO_ACTIVE_PLAN`, `SCHEDULE_NOT_FOUND` | Resource tidak ditemukan |
| `409` | `KHATAM_PLAN_ALREADY_ACTIVE` | User sudah memiliki khatam plan yang aktif |
| `429` | `TOO_MANY_REQUESTS` | Rate limit exceeded |
| `500` | `INTERNAL_SERVER_ERROR` | Internal server error |
| `503` | `DATABASE_UNAVAILABLE`, `REDIS_UNAVAILABLE` | Dependency service down (healthcheck) |
