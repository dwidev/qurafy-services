# Qurafy API Contract

**Rujukan:** dokumen ini adalah **satu-satunya sumber kebenaran** untuk kontrak API Qurafy — daftar endpoint, request/response shape, dan format error. Dipakai bersama oleh backend (Go) dan repo Flutter.

Jangan ubah shape response atau tambah/hapus endpoint di sini tanpa diskusi — Flutter app sudah dibangun mengasumsikan kontrak ini (lihat `AGENTS.md` §5).

Business rule di balik tiap endpoint (kenapa suatu validasi ada, bagaimana cara enforce-nya di kode) **tidak** didokumentasikan di sini — lihat `docs/core/backend-requirements.md` §2. Dokumen ini murni bicara _shape_, bukan _logic_.

---

## Daftar Isi

> Klik untuk melompat. Nomor di judul = urutan §, bukan halaman.

- [0. Global Standards & Headers](#0-global-standards--headers)
- [1. Authentication (`/api/v1/auth`)](#1-authentication-apiv1auth)
  - [1.1 Google Sign-In with Firebase ID Token](#11-google-sign-in-with-firebase-id-token)
  - [1.2 Refresh Access Token](#12-refresh-access-token)
  - [1.3 Logout](#13-logout)
- [2. Quran Proxy & Content (`/api/v1/quran`)](#2-quran-proxy--content-apiv1quran)
  - [2.1 Quran Metadata (Master Data)](#21-quran-metadata-master-data)
  - [2.2 Chapters (List All Surahs)](#22-chapters-list-all-surahs)
  - [2.3 Verses by Chapter](#23-verses-by-chapter)
  - [2.4 Verses by Juz](#24-verses-by-juz)
  - [2.5 Verses by Schedule (Focus Mode / Reader)](#25-verses-by-schedule-focus-mode--reader)
  - [2.6 List Recitations (Qari Murottal)](#26-list-recitations-qari-murottal)
  - [2.7 Chapter Recitation Audio](#27-chapter-recitation-audio)
  - [2.8 Ayah Recitation Audio](#28-ayah-recitation-audio)
  - [2.9 Verses by Relay Slot (Khatam Bareng / Reader Grup)](#29-verses-by-relay-slot-khatam-bareng--reader-grup)
  - [2.10 Mushaf Page (Madani 15 Lines Layout)](#210-mushaf-page-madani-15-lines-layout)
  - [2.11 Tafsir Ayat](#211-tafsir-ayat)
  - [2.12 Daftar Track per Qari](#212-daftar-track-per-qari)
- [3. Khatam Tracker (`/api/v1/tracker/khatam`)](#3-khatam-tracker-apiv1trackerkhatam)
  - [3.1 `ReadingPosition` Value Object](#31-readingposition-value-object)
  - [3.2 Create Khatam Plan](#32-create-khatam-plan)
  - [3.3 Get Active Khatam Plan (Home Dashboard)](#33-get-active-khatam-plan-home-dashboard)
  - [3.4 Get Plan by ID](#34-get-plan-by-id)
  - [3.5 Get Plan Overview (Detail Screen)](#35-get-plan-overview-detail-screen)
  - [3.6 Regenerate / Update Plan Target Date](#36-regenerate--update-plan-target-date)
  - [3.7 Cancel Plan](#37-cancel-plan)
  - [3.8 Get Today's Schedule (Focus Screen)](#38-get-todays-schedule-focus-screen)
  - [3.9 Get Schedules for Plan (Full Journey / Paginated)](#39-get-schedules-for-plan-full-journey--paginated)
  - [3.10 Create Reading Session](#310-create-reading-session)
  - [3.11 Get Reading Session History](#311-get-reading-session-history)
  - [3.12 Complete Schedule (Mark Today Finished)](#312-complete-schedule-mark-today-finished)
  - [3.13 Pause Plan (Mode Jeda)](#313-pause-plan-mode-jeda)
  - [3.14 Resume Plan](#314-resume-plan)
  - [3.15 List Completed Khatam Archives](#315-list-completed-khatam-archives)
  - [3.16 Get Completed Khatam Archive](#316-get-completed-khatam-archive)
  - [3.17 Export Khatam Archive](#317-export-khatam-archive)
  - [3.18 Get Pro Khatam Share Summary](#318-get-pro-khatam-share-summary)
  - [3.19 Get Schedule Share Summary (Personal)](#319-get-schedule-share-summary-personal)
- [3.20 Khatam Bareng / Group Khatam](#320-khatam-bareng--group-khatam-apiv1khatamgroups)
  - [3.20.0 Model data (kamus field)](#3200-model-data-kamus-field)
  - [3.20.1 `GET /groups/me` — Grup Milikku](#3201-get-groupsme--grup-milikku)
  - [3.20.2 `POST /groups` — Buat Grup](#3202-post-groups--buat-grup)
  - [3.20.3 `GET /groups/{groupId}` — Detail Grup](#3203-get-groupsgroupid--detail-grup)
  - [3.20.4 `GET /groups/{groupId}/relay-slots` — Papan Giliran Penuh (berpaginasi)](#3204-get-groupsgroupidrelay-slots--papan-giliran-penuh-berpaginasi)
  - [3.20.5 `POST /groups/{groupId}/start` — Mulai Grup](#3205-post-groupsgroupidstart--mulai-grup-host-dari-lobby)
  - [3.20.6 `POST /groups/{groupId}/relay-slots/{slotId}/take` — Ambil Porsi](#3206-post-groupsgroupidrelay-slotsslotidtake--ambil-porsi)
  - [3.20.6b `POST /groups/{groupId}/relay-slots/regenerate` — Bangun ulang papan giliran (host)](#3206b-post-groupsgroupidrelay-slotsregenerate--bangun-ulang-papan-giliran-host)
  - [3.20.7 Kelola undangan (host)](#3207-kelola-undangan-host)
  - [3.20.8 `POST /groups/join` — Gabung via Kode/Tautan](#3208-post-groupsjoin--gabung-via-kodetautan)
  - [3.20.9 `PATCH /groups/{groupId}` — Pengaturan grup (host)](#3209-patch-groupsgroupid--pengaturan-grup-host)
  - [3.20.10 `PUT /groups/{groupId}/privacy` — Privasi (consent)](#32010-put-groupsgroupidprivacy--privasi-consent)
  - [3.20.11 `DELETE /groups/{groupId}/membership` — Keluar grup](#32011-delete-groupsgroupidmembership--keluar-grup)
  - [3.20.12 `POST /groups/{groupId}/restore` — Pulihkan grup arsip](#32012-post-groupsgroupidrestore--pulihkan-grup-arsip)
  - [3.20.13 `GET /groups/user-search` — Cari pengguna](#32013-get-groupsuser-search--cari-pengguna-undang-manual)
  - [3.20.14 `GET /groups/{groupId}/analytics` — Analitik grup](#32014-get-groupsgroupidanalytics--analitik-grup)
  - [3.20.15 `GET /groups/history` — Riwayat grup (daftar)](#32015-get-groupshistory--riwayat-grup-daftar)
  - [3.20.16 `GET /groups/history/{groupId}` — Detail riwayat grup](#32016-get-groupshistorygroupid--detail-riwayat-grup)
  - [3.20.17 `DELETE /groups/{groupId}` — Hapus grup permanen](#32017-delete-groupsgroupid--hapus-grup-permanen-hard-delete)
  - [3.20.18 Error register (Khatam Bareng)](#32018-error-register-khatam-bareng)
  - [3.20.19 Undangan pending (diundang → Terima/Tolak)](#32019-undangan-pending-diundang--terimatolak)
  - [3.20.20 `POST /groups/{groupId}/sessions` — Catat sesi baca grup](#3220-post-groupsgroupidsessions--catat-sesi-baca-grup)
  - [3.20.22 `GET /groups/{groupId}/relay-slots/{slotId}/sessions` — Riwayat sesi satu porsi](#3222-get-groupsgroupidrelay-slotsslotidsessions--riwayat-sesi-satu-porsi)
  - [3.20.23 `GET /groups/{groupId}/relay-slots/{slotId}/share` — Share summary satu porsi](#32023-get-groupsgroupidrelay-slotsslotidshare--share-summary-satu-porsi)
- [4. Reminders (`/api/v1/reminders`)](#4-reminders-apiv1reminders)
  - [4.1 Get Reminders](#41-get-reminders)
  - [4.2 Update Reminders](#42-update-reminders)
  - [4.3 Disable Reminders (One Step)](#43-disable-reminders-one-step)
  - [4.4 Register Device](#44-register-device)
  - [4.5 Unregister Device](#45-unregister-device)
  - [4.6 Record Reminder Opened](#46-record-reminder-opened)
  - [4.7 Push Payload Reference](#47-push-payload-reference)
- [5. Notifications (`/api/v1/notifications`)](#5-notifications-apiv1notifications)
  - [5.1 Get Notifications](#51-get-notifications)
  - [5.2 Update Notification](#52-update-notification)
  - [5.3 Mark All Read](#53-mark-all-read)
  - [5.4 Unread Count](#54-unread-count)
  - [5.5 Get Notification Preferences](#55-get-notification-preferences)
  - [5.6 Update Notification Preferences](#56-update-notification-preferences)
  - [5.7 Push Payload Reference](#57-push-payload-reference)
- [6. User Settings (`/api/v1/settings`)](#6-user-settings-apiv1settings)
  - [6.1 Get User Settings](#61-get-user-settings)
  - [6.2 Update User Settings](#62-update-user-settings)
  - [6.3 User Timezone (`/api/v1/me/timezone`)](#63-user-timezone-apiv1metimezone)
  - [6.4 `DELETE /api/v1/me` — Hapus akun permanen](#64-delete-apiv1me--hapus-akun-permanen)
- [7. Saved Verses & Bookmarks (`/api/v1/saved-verses`)](#7-saved-verses--bookmarks-apiv1saved-verses)
  - [7.1 List Saved Verses (Favorites & Bookmarks)](#71-list-saved-verses-favorites--bookmarks)
  - [7.2 Toggle Favorite Verse (Quick Love)](#72-toggle-favorite-verse-quick-love)
  - [7.3 Create / Upsert Bookmark & Catatan Tadabbur](#73-create--upsert-bookmark--catatan-tadabbur)
  - [7.4 Update Catatan Tadabbur](#74-update-catatan-tadabbur)
  - [7.5 Delete Saved Verse (Favorite / Bookmark)](#75-delete-saved-verse-favorite--bookmark)
  - [7.6 Batch Verse Status Check](#76-batch-verse-status-check)
- [8. Analytics (`/api/v1/analytics`)](#8-analytics-apiv1analytics)
  - [8.1 Get Global Analytics](#81-get-global-analytics)
  - [8.2 Analytics Tahunan (`overview.type = "yearly"`)](#82-analytics-tahunan-overviewtype--yearly)
  - [8.3 Get Weekly Recap](#83-get-weekly-recap)
- [13. Milestones (`/api/v1/milestones`)](#13-milestones-apiv1milestones)
- [14. Inspiration (`/api/v1/inspiration`)](#14-inspiration-apiv1inspiration)
  - [13.1 Katalog lencana](#131-katalog-lencana)
  - [13.2 `GET /api/v1/milestones`](#132-get-apiv1milestones)
  - [13.3 Blok `milestone` pada response sesi](#133-blok-milestone-pada-response-sesi)
- [11. Calendar (`/api/v1/calendar`)](#11-calendar-apiv1calendar)
  - [11.0 Aturan data bersama](#110-aturan-data-bersama)
  - [11.1 `GET /api/v1/calendar` — Kalender Bulanan](#111-get-apiv1calendar--kalender-bulanan)
  - [11.2 `GET /api/v1/calendar/week` — Strip Mingguan](#112-get-apiv1calendarweek--strip-mingguan)
  - [11.3 `GET /api/v1/calendar/day` — Agenda Harian](#113-get-apiv1calendarday--agenda-harian)
- [12. Habit Tracker (`/api/v1/habits`)](#12-habit-tracker-apiv1habits)
  - [12.1 `GET /api/v1/habits` — Daftar habit + checklist sholat hari ini](#121-get-apiv1habits--daftar-habit--checklist-sholat-hari-ini)
  - [12.2 `POST /api/v1/habits` — Buat habit](#122-post-apiv1habits--buat-habit)
  - [12.3 `PATCH /api/v1/habits/:id` — Ubah / arsipkan habit](#123-patch-apiv1habitsid--ubah--arsipkan-habit)
  - [12.4 `PUT /api/v1/habits/:id/entries/:date` — Set progres absolut](#124-put-apiv1habitsidentriesdate--set-progres-absolut)
  - [12.5 `GET /api/v1/habits/:id/entries` — Riwayat per habit (berpaginasi)](#125-get-apiv1habitsidentries--riwayat-per-habit-berpaginasi)
  - [12.6 `GET /api/v1/habits/prayers` — Checklist sholat 5 waktu](#126-get-apiv1habitprayers--checklist-sholat-5-waktu)
  - [12.7 `PUT /api/v1/habits/prayers/:prayerKey/entries/:date` — Tandai/batalkan sholat](#127-put-apiv1habitprayersprayerkeyentriesdate--tandaibatalkan-sholat)
  - [12.8 `DELETE /api/v1/habits/:id` — Hapus permanen habit](#128-delete-apiv1habitsid--hapus-permanen-habit)
- [9. Endpoint Summary](#9-endpoint-summary)
  - [9.1 Subscription Endpoints (detail)](#91-subscription-endpoints-detail)
- [10. Standard Error Format](#10-standard-error-format)

> **Cari cepat:** pakai `Ctrl/Cmd+F` untuk nama endpoint (`/groups/join`) atau kode error (`GROUP_MEMBERS_PENDING`). Tabel ringkas semua endpoint ada di [§9](#9-endpoint-summary); semua kode error di [§10](#10-standard-error-format).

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
   - Semua request body dan response payload **WAJIB** menggunakan `camelCase` (contoh: `startDate`, `targetDate`, `startPosition`, `durationSeconds`, `requestId`).
6. **Standard Response Structure:**
   - **Non-paginated:** `{"code": "200", "message": "success", "data": <Object | Array>}`. Jika data usecase bertipe array/slice, array tersebut langsung menjadi value dari `data` tanpa dibungkus key object tambahan.
   - **Paginated:** `{"code": "200", "message": "success", "data": [...], "pagination": {"page": 1, "limit": 20, "totalItems": 286, "totalPages": 15, "hasNextPage": true}}`.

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
  "code": "200",
  "message": "success",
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
  "code": "200",
  "message": "success",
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

Semua endpoint di bawah ini: **Auth:** API Security Headers. Proxy read-only ke Quran.com API v4 / in-memory metadata, response di-cache di Redis (lihat `docs/core/backend-requirements.md` §5).

| Endpoint                                                        | Deskripsi                                                   |
| --------------------------------------------------------------- | ----------------------------------------------------------- |
| `GET /api/v1/quran/metadata`                                    | Master data Al-Qur'an (114 Surah, 30 Juz, total ayat/pages) |
| `GET /api/v1/quran/chapters`                                    | Daftar semua surah                                          |
| `GET /api/v1/quran/chapters/:chapter/verses`                    | Ayat per surah                                              |
| `GET /api/v1/quran/juz/:juz/verses`                             | Ayat per juz                                                |
| `GET /api/v1/quran/schedules/:id/verses`                        | List ayat sesuai rentang schedule (Focus/Reader mode)       |
| `GET /api/v1/quran/groups/:groupId/relay-slots/:slotId/verses`  | List ayat sesuai rentang porsi grup (Khatam Bareng)         |
| `GET /api/v1/quran/recitations`                                 | Daftar qari murottal + `hasChapterAudio`                    |
| `GET /api/v1/quran/recitations/:recitationId/chapters`          | Daftar track audio full-surah satu qari                     |
| `GET /api/v1/quran/recitations/:recitationId/chapters/:chapter` | Detail track audio full-surah + `verseTimings`              |
| `GET /api/v1/quran/recitations/:recitationId/verses/:verseKey`  | Audio per ayat untuk reader                                 |
| `GET /api/v1/quran/tafsirs/:verseKey`                           | Tafsir ayat (QF + sumber Indonesia on-demand)               |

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

### 2.2 Chapters (List All Surahs)

- **Endpoint:** `GET /api/v1/quran/chapters`
- **Auth:** API Security Headers

**Response `200 OK`:**

```json
{
  "code": "200",
  "message": "success",
  "data": [
    {
      "id": 1,
      "nameArabic": "الفاتحة",
      "nameSimple": "Al-Fatihah",
      "nameEn": "The Opener",
      "nameId": "Pembukaan",
      "revelationPlace": "makkah",
      "revelationOrder": 5,
      "bismillahPre": false,
      "versesCount": 7,
      "pages": [1, 1],
      "translatedName": {
        "en": "The Opener",
        "id": "Pembukaan"
      }
    }
  ]
}
```

### 2.3 Verses by Chapter

- **Endpoint:** `GET /api/v1/quran/chapters/:chapter/verses`
- **Auth:** API Security Headers
- **Query Params:**
  - `page` (optional int, default: 1)
  - `per_page` (optional int, default: 20, max: 50)
  - `audio` (optional int, default: 7 - recitation ID)

**Response `200 OK`:**

```json
{
  "code": "200",
  "message": "success",
  "data": [
    {
      "id": 1,
      "verseNumber": 1,
      "verseKey": "1:1",
      "chapterId": 1,
      "pageNumber": 1,
      "juzNumber": 1,
      "bismillahPre": false,
      "textUthmani": "بِسْمِ ٱللَّهِ ٱلرَّحْمَـٰنِ ٱلرَّحِيمِ",
      "textUthmaniSimple": "بسم الله الرحمن الرحيم",
      "textUthmaniTajweed": "بِسْمِ ٱللَّهِ ٱلرَّحْمَـٰنِ ٱلرَّحِيمِ",
      "textIndopak": "بِسْمِ اللهِ الرَّحْمٰنِ الرَّحِيْمِ",
      "textImlaei": "بِسْمِ اللَّهِ الرَّحْمَٰنِ الرَّحِيمِ",
      "textImlaeiSimple": "بسم الله الرحمن الرحيم",
      "qpcUthmaniHafs": "بِسْمِ ٱللَّهِ ٱلرَّحْمَـٰنِ ٱلرَّحِيمِ",
      "transliteration": "Bismillāhir-raḥmānir-raḥīm",
      "translations": [
        {
          "resourceId": 33,
          "language": "id",
          "name": "Kemenag RI",
          "author": "Kementerian Agama Republik Indonesia",
          "attribution": "Terjemahan Kementerian Agama RI, Quran Foundation (resource 33)",
          "text": "Dengan nama Allah Yang Maha Pengasih, Maha Penyayang."
        },
        {
          "resourceId": 20,
          "language": "en",
          "name": "Saheeh International",
          "author": "Saheeh International",
          "attribution": "Saheeh International, Quran Foundation (resource 20)",
          "text": "In the name of Allah, the Entirely Merciful, the Especially Merciful."
        }
      ],
      "audio": {
        "url": "https://verses.quran.com/Alafasy/mp3/001001.mp3",
        "audioUrl": "https://verses.quran.com/Alafasy/mp3/001001.mp3",
        "segments": [
          [1, 0, 750],
          [2, 750, 2100],
          [3, 2100, 4200],
          [4, 4200, 6050]
        ]
      },
      "words": [
        {
          "position": 1,
          "charTypeName": "word",
          "textImlaei": "بِسْمِ",
          "textIndopak": "بِسۡمِ",
          "translation": {
            "text": "In (the) name",
            "textId": "dengan nama"
          }
        }
      ]
    }
  ],
  "pagination": {
    "page": 1,
    "limit": 20,
    "totalItems": 7,
    "totalPages": 1,
    "hasNextPage": false
  }
}
```

**`translations[]` — dua entri tetap, kini dengan atribusi.** Urutan dan bentuk array tidak berubah: `resourceId` 33 (Kemenag, `id`) lalu 20 (Saheeh International, `en`). Setiap entri membawa `author` dan `attribution` dari `quran.translation_resources`; kolom yang kosong dikirim sebagai string kosong, bukan `null`. `text` tetap string kosong bila resource tidak punya ayat itu.

**`words[]` — dua varian teks per kata.** Setiap kata membawa teksnya sendiri
dalam dua gaya, sehingga mobile cukup memilih field sesuai preferensi font
pengguna. Backend tidak perlu tahu font yang dipakai.

| Field         | Isi                                                        | Aman untuk font             | Jumlah kata terdampak |
| ------------- | ---------------------------------------------------------- | --------------------------- | --------------------- |
| `textImlaei`  | `text_imlaei`, tanpa PUA, tanpa `U+0615`                   | KFGQPC, Amiri, Scheherazade | 77.429                |
| `textIndopak` | `text_indopak` apa adanya, **mengandung** PUA penanda waqf | IndoPak Nastaleeq saja      | 1.363 memuat PUA      |

Nama field sengaja sama persis dengan nama sumbernya di Content Sync
(`text_imlaei`, `text_indopak`), jadi tidak ada penerjemahan nama antara
`qf_raw` dan API.

**`words[].translation` — arti per kata, dua bahasa.** Setiap kata membawa arti
Inggris dan Indonesia dari resource `word_by_word_translations` QF (59 dan 100).

| Field    | Isi                       | Sumber | Catatan                              |
| -------- | ------------------------- | ------ | ------------------------------------ |
| `text`   | Arti bahasa **Inggris**   | 59     | Selalu terisi                        |
| `textId` | Arti bahasa **Indonesia** | 100    | Bisa kosong untuk 1 kata (sumber QF) |

`text` dipertahankan sebagai nama lama supaya klien yang sudah membacanya tidak
rusak. Aplikasi berbahasa Indonesia sebaiknya memakai `textId` dan jatuh ke
`text` bila `textId` kosong.

#### Pemetaan `arabicFontFamily` → font → field

Nilai preferensi disimpan di `user_settings.arabic_font_family` (kolom
`NOT NULL DEFAULT 'indopak'`, `CHECK` membatasi ke empat nilai — lihat migrasi
`0006`) dan dikirim kembali ke klien sebagai `arabicFontFamily`. BE memvalidasi
nilai yang masuk (`PATCH /settings` menolak selain empat ini dengan
`INVALID_REQUEST`), jadi tidak ada nilai tak dikenal yang bisa tersimpan.

| `arabicFontFamily`  | Nama family di `pubspec.yaml` | Asset font                                             | Field yang dirender |
| ------------------- | ----------------------------- | ------------------------------------------------------ | ------------------- |
| `indopak` (default) | `IndoPak Nastaleeq`           | `indopak_nastaleeq.ttf`                                | **`textIndopak`**   |
| `uthmanic`          | `KFGQPC Uthmanic Hafs`        | `kfgqpc_uthmanic_hafs_regular.otf`                     | **`textImlaei`**    |
| `amiri`             | `Amiri Quran`                 | `Amiri-Regular.ttf` (+ Bold/Italic)                    | **`textImlaei`**    |
| `scheherazade`      | `Scheherazade New`            | `ScheherazadeNew-Regular.ttf` (+ Medium/SemiBold/Bold) | **`textImlaei`**    |

Aturan pemilihan sederhana: **hanya `indopak` yang memakai `textIndopak`**,
tiga sisanya memakai `textImlaei`.

```dart
final text = arabicFontFamily == 'indopak'
    ? word.textIndopak   // mengandung PUA — butuh font Nastaleeq
    : word.textImlaei;   // bebas PUA — aman untuk font Uthmani/Naskh
```

Alasan pembagian itu: `textIndopak` memuat penanda waqf di Private Use Area
(U+E003, U+E01A–U+E01C, U+E01E, U+E01F, U+E021, U+E022). Hanya
`IndoPak Nastaleeq` yang punya glyph-nya; `KFGQPC`, `Amiri`, dan `Scheherazade`
tidak, sehingga karakter itu tampil sebagai kotak. `textImlaei` tidak memuat
PUA sama sekali.

**Fallback chain.** Setiap preferensi punya rantai fallback di
`QurafyTypography.getArabicTextStyle` (`lib/core/design_system/typography.dart`):

| `arabicFontFamily` | Urutan fallback                                                                                       |
| ------------------ | ----------------------------------------------------------------------------------------------------- |
| `indopak`          | IndoPak Nastaleeq → KFGQPC Uthmanic Hafs → Amiri Quran → Scheherazade New → Noto Naskh Arabic → serif |
| `uthmanic`         | KFGQPC Uthmanic Hafs → IndoPak Nastaleeq → Amiri Quran → Scheherazade New → Noto Naskh Arabic → serif |
| `amiri`            | Amiri Quran → IndoPak Nastaleeq → Scheherazade New → KFGQPC Uthmanic Hafs → Noto Naskh Arabic → serif |
| `scheherazade`     | Scheherazade New → IndoPak Nastaleeq → KFGQPC Uthmanic Hafs → Amiri Quran → Noto Naskh Arabic → serif |

`textImlaei` sudah bebas PUA dan `U+0615`, jadi `normalizeArabicTextForFont`
tidak lagi diperlukan untuk field itu. Untuk `textIndopak` fungsi itu juga tidak
perlu dipanggil — teksnya dipakai apa adanya oleh font Nastaleeq.

> **Kenapa `textImlaei`, bukan `textUthmani`.** Content Sync tidak menyimpan
> `text_uthmani` pada level kata (0 dari 77.429 record). Mengambilnya dari API
> publik lalu menyimpannya permanen melanggar ketentuan QF — konten di luar
> Content Sync tidak boleh disimpan lebih dari 7 hari. Jadi yang dipakai adalah
> `textImlaei`, varian yang memang tersedia lewat Content Sync dan bebas PUA.
> Konsekuensinya harakat lebih sedikit daripada Uthmani asli; bentuk huruf dan
> seluruh tanda baca tetap benar.

#### Varian teks yang tersedia dari QF Content Sync

Untuk konteks saat memilih field mana yang dipakai. Sumber: `quran_core:1`.

| Varian                   | Level `verse` | Level `word`    | PUA                                           |
| ------------------------ | ------------- | --------------- | --------------------------------------------- |
| `text_uthmani`           | ✓             | **✗ tidak ada** | —                                             |
| `text_indopak`           | ✗             | ✓               | 8 codepoint (U+E003–U+E022) — penanda waqf    |
| `text_indopak_nastaleeq` | ✗             | ✓               | 26 codepoint (U+F500–U+F697) — ligatur + waqf |
| `text_imlaei`            | ✗             | ✓               | **0 — bersih**                                |
| `text_uthmani_tajweed`   | ✓             | ✓               | 0, tapi bertanda `<rule class=...>`           |

Karena `text_uthmani` tidak ada di level kata, satu-satunya varian per kata yang
bebas PUA dan bisa dirender font apa pun adalah `text_imlaei`. Itu sebabnya
`words[].textImlaei` memakai sumber tersebut.

> **⚠️ BREAKING — `words[].qpcUthmaniHafs` dihapus.**
> Sebelumnya field itu berisi `text_indopak`: nama "Uthmani" tapi isinya IndoPak,
> lengkap dengan PUA penanda waqf. Sekarang diganti dua field yang jujur soal
> isinya. Klien yang masih membaca `qpcUthmaniHafs` di dalam `words[]` akan
> mendapat `null`/kosong dan harus beralih ke `textIndopak` atau `textImlaei`.
>
> | Sebelum                                 | Sesudah                                |
> | --------------------------------------- | -------------------------------------- |
> | `words[].qpcUthmaniHafs` (isi: IndoPak) | `words[].textIndopak` (isi sama)       |
> | —                                       | `words[].textImlaei` (baru, bebas PUA) |
>
> Field `qpcUthmaniHafs` di **level ayat** (bukan di dalam `words[]`) tidak
> berubah dan tetap dikirim.

### 2.4 Verses by Juz

- **Endpoint:** `GET /api/v1/quran/juz/:juz/verses`
- **Auth:** API Security Headers
- **Query Params:**
  - `audio` (optional int, default: 7 - recitation ID)

**Response `200 OK`:**

```json
{
  "code": "200",
  "message": "success",
  "data": [
    {
      "id": 1,
      "verseNumber": 1,
      "verseKey": "1:1",
      "chapterId": 1,
      "pageNumber": 1,
      "juzNumber": 1,
      "bismillahPre": false,
      "textUthmani": "بِسْمِ ٱللَّهِ ٱلرَّحْمَـٰنِ ٱلرَّحِيمِ",
      "textUthmaniSimple": "بسم الله الرحمن الرحيم",
      "textUthmaniTajweed": "بِسْمِ ٱللَّهِ ٱلرَّحْمَـٰنِ ٱلرَّحِيمِ",
      "textIndopak": "بِسْمِ اللهِ الرَّحْمٰنِ الرَّحِيْمِ",
      "textImlaei": "بِسْمِ اللَّهِ الرَّحْمَٰنِ الرَّحِيمِ",
      "textImlaeiSimple": "بسم الله الرحمن الرحيم",
      "qpcUthmaniHafs": "بِسْمِ ٱللَّهِ ٱلرَّحْمَـٰنِ ٱلرَّحِيمِ",
      "transliteration": "Bismillāhir-raḥmānir-raḥīm",
      "translations": [
        {
          "resourceId": 33,
          "language": "id",
          "name": "Kemenag RI",
          "author": "Kementerian Agama Republik Indonesia",
          "attribution": "Terjemahan Kementerian Agama RI, Quran Foundation (resource 33)",
          "text": "Dengan nama Allah Yang Maha Pengasih, Maha Penyayang."
        },
        {
          "resourceId": 20,
          "language": "en",
          "name": "Saheeh International",
          "author": "Saheeh International",
          "attribution": "Saheeh International, Quran Foundation (resource 20)",
          "text": "In the name of Allah, the Entirely Merciful, the Especially Merciful."
        }
      ],
      "audio": {
        "url": "https://verses.quran.com/Alafasy/mp3/001001.mp3",
        "audioUrl": "https://verses.quran.com/Alafasy/mp3/001001.mp3",
        "segments": [
          [1, 0, 750],
          [2, 750, 2100],
          [3, 2100, 4200],
          [4, 4200, 6050]
        ]
      },
      "words": [ ... ]
    }
  ]
}
```

### 2.5 Verses by Schedule (Focus Mode / Reader)

- **Endpoint:** `GET /api/v1/quran/schedules/:id/verses`
- **Auth:** API Security Headers + Bearer Token
- **Query Params:**
  - `page` (optional int, default `1`)
  - `per_page` (optional int, default `20`, max `50`)
  - `audio` (optional int, default: 7 - recitation ID)
- **Description:** Mengembalikan ayat-ayat yang masuk ke dalam rentang `startPosition` s/d `endPosition` dari sebuah `PlanSchedule`. Digunakan oleh screen Focus / Reader saat user membaca tilawah harian. Setiap ayat membawa `surahName` dan `surahNameArabic` miliknya sendiri, karena satu rentang dapat melintasi lebih dari dua surah — `startPosition`/`endPosition` hanya menunjukkan ujung rentang, bukan seluruh surah yang tercakup.
- **Catatan:** jalur grup memakai endpoint terpisah §2.9 dengan bentuk `data` yang sama; `scheduleId` hanya dikirim di jalur ini.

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
      "surahNameId": "Al-Fatihah",
      "surahNameArabic": "الفاتحة"
    },
    "endPosition": {
      "page": 21,
      "surah": 2,
      "verse": 141,
      "juz": 1,
      "surahNameId": "Al-Baqarah",
      "surahNameArabic": "البقرة"
    },
    "totalVerses": 148,
    "verses": [
      {
        "id": 1,
        "verseNumber": 1,
        "verseKey": "1:1",
        "chapterId": 1,
        "surahName": "Al-Fatihah",
        "surahNameArabic": "الفاتحة",
        "pageNumber": 1,
        "juzNumber": 1,
        "bismillahPre": false,
        "textUthmani": "بِسْمِ ٱللَّهِ ٱلرَّحْمَـٰنِ ٱلرَّحِيمِ",
        "qpcUthmaniHafs": "بِسْمِ ٱللَّهِ ٱلرَّحْمَـٰنِ ٱلرَّحِيمِ",
        "translations": [
          {
            "resourceId": 33,
            "language": "id",
            "name": "Kemenag RI",
            "author": "Kementerian Agama Republik Indonesia",
            "attribution": "Terjemahan Kementerian Agama RI, Quran Foundation (resource 33)",
            "text": "Dengan nama Allah Yang Maha Pengasih, Maha Penyayang."
          },
          {
            "resourceId": 20,
            "language": "en",
            "name": "Saheeh International",
            "author": "Saheeh International",
            "attribution": "Saheeh International, Quran Foundation (resource 20)",
            "text": "In the name of Allah, the Entirely Merciful, the Especially Merciful."
          }
        ],
        "audio": {
          "url": "https://verses.quran.com/Alafasy/mp3/001001.mp3",
          "audioUrl": "https://verses.quran.com/Alafasy/mp3/001001.mp3",
          "segments": [
            [1, 0, 750],
            [2, 750, 2100],
            [3, 2100, 4200],
            [4, 4200, 6050]
          ]
        },
        "words": [ ... ]
      }
    ],
    "nextVerse": {
      "id": 149,
      "verseNumber": 142,
      "verseKey": "2:142",
      "chapterId": 2,
      "surahName": "Al-Baqarah",
      "surahNameArabic": "البقرة",
      "pageNumber": 22,
      "juzNumber": 2,
      "bismillahPre": false,
      "textUthmani": "۞ سَيَقُولُ ٱلسُّفَهَآءُ مِنَ ٱلنَّاسِ ...",
      "translations": [ ... ],
      "audio": { ... }
    }
  }
}
```

---

### 2.6 List Recitations (Qari Murottal)

- **Endpoint:** `GET /api/v1/quran/recitations`
- **Query Params:**
  - `language` (optional string, e.g. `id`, `en`)
  - `hasAyahAudio` (optional boolean) — `true` hanya qari yang punya audio per ayat (dipakai picker bacaan); `false` hanya qari full-surah tanpa audio per ayat, dibatasi style `Murattal`. Tidak dikirim = tanpa filter.
  - `hasChapterAudio` (optional boolean) — `true` hanya qari yang punya track full-surah (dipakai picker media player). Tidak dikirim = tanpa filter.
- **Description:** Mengembalikan daftar qari/reciter murottal beserta URL contoh audio `sampleAudioUrl` (Surah Al-Fatihah ayat 1:1). Diurutkan berdasarkan popularitas (`popularity_rank`, kecil = populer), lalu `id` sebagai pemecah seri; qari baru yang belum dinilai berada di akhir.

Nilai boolean selain `true`/`false` ditolak dengan `400 INVALID_REQUEST`. Kedua filter bisa digabung (AND).

**Response `200 OK`:**

```json
{
  "code": "200",
  "message": "success",
  "data": [
    {
      "id": 7,
      "reciterName": "Mishari Rashid al-`Afasy",
      "style": "Murattal",
      "translatedName": {
        "name": "Mishari Rashid al-`Afasy",
        "languageName": "indonesian"
      },
      "hasAyahAudio": true,
      "hasChapterAudio": true,
      "sampleAudioUrl": "https://verses.quran.com/Alafasy/mp3/001001.mp3"
    }
  ]
}
```

`hasChapterAudio` menandai qari yang punya audio full-surah. Qari dengan nilai `false` tetap tampil
(apabila masih tersedia untuk audio per ayat), tetapi client tidak boleh membuka halaman album. Detail
kontrak player: `docs/features/audio-player.md`.

### 2.7 Chapter Recitation Audio

- **Endpoint:** `GET /api/v1/quran/recitations/:recitationId/chapters/:chapter`
- **Auth:** API Security Headers
- **Description:** Detail satu track player: audio full-surah untuk qari tertentu, lengkap dengan metadata surah dan `verseTimings` untuk highlight ayat. Audio **tidak** diproksikan; client streaming langsung ke CDN.

**Response `200 OK`:**

```json
{
  "code": "200",
  "message": "success",
  "data": {
    "recitationId": 7,
    "reciterName": "Mishari Rashid al-`Afasy",
    "style": "Murattal",
    "chapterId": 1,
    "chapterName": "Al-Fatihah",
    "chapterNameArabic": "الفاتحة",
    "chapterNameEn": "The Opening",
    "chapterNameId": "Pembukaan",
    "revelationPlace": "makkah",
    "versesCount": 7,
    "audioUrl": "https://download.quranicaudio.com/quran/mishaari_raashid_al_3afaasee/001.mp3",
    "durationMs": 35000,
    "format": "mp3",
    "fileSize": 141979,
    "id": 0,
    "duration": 35,
    "verseTimings": [
      {
        "verseKey": "1:1",
        "timestampFrom": 0,
        "timestampTo": 4500,
        "segments": [[0, 4500]]
      }
    ]
  }
}
```

- `durationMs` adalah sumber kebenaran durasi. `duration` (detik) dan `id` dipertahankan hanya
  untuk kompatibilitas dan **deprecated**.
- `fileSize` bernilai `0` bila QF tidak menyediakan ukuran; client harus memperlakukannya sebagai
  "tidak diketahui", bukan file kosong.
- `verseTimings` hanya untuk highlight ayat. Pemutaran tetap satu file per surah.

**Error:**

| HTTP  | Code                    | Kapan                                    |
| ----- | ----------------------- | ---------------------------------------- |
| `400` | `INVALID_REQUEST`       | `recitationId`/`chapter` di luar rentang |
| `404` | `AUDIO_TRACK_NOT_FOUND` | Qari tidak punya audio untuk surah itu   |

### 2.8 Ayah Recitation Audio

- **Endpoint:** `GET /api/v1/quran/recitations/:recitationId/verses/:verseKey`
- **Description:** Mengembalikan audio file per ayat (e.g. `1:1`) untuk qari tertentu. Hanya tersedia untuk qari yang punya audio per ayat; qari full-surah saja ditolak.

**Error:**

| HTTP  | Code                       | Kapan                                             |
| ----- | -------------------------- | ------------------------------------------------- |
| `404` | `RECITER_NOT_FOUND`        | `recitationId` tidak dikenal atau tidak aktif     |
| `404` | `AYAH_AUDIO_NOT_AVAILABLE` | Qari dikenal, tetapi hanya punya audio full-surah |

**Response `200 OK`:**

```json
{
  "code": "200",
  "message": "success",
  "data": [
    {
      "verseKey": "1:1",
      "url": "Alafasy/mp3/001001.mp3",
      "audioUrl": "https://verses.quran.com/Alafasy/mp3/001001.mp3"
    }
  ]
}
```

---

### 2.9 Verses by Relay Slot (Khatam Bareng / Reader Grup)

- **Endpoint:** `GET /api/v1/quran/groups/:groupId/relay-slots/:slotId/verses`
- **Auth:** API Security Headers + Bearer Token
- **Query Params:**
  - `audio` (optional int, default: 7 - recitation ID)
- **Description:** Versi grup dari §2.5. Mengembalikan ayat-ayat yang masuk ke dalam rentang `startPosition` s/d `endPosition` sebuah porsi estafet (`group_relay_slots`). Bentuk `data` **identik** dengan §2.5 — hanya identitasnya yang berbeda: `groupId` + `slotId` menggantikan `scheduleId`. Klien dapat memakai satu parser untuk kedua jalur.
- **Otorisasi:** porsi hanya terbaca bila pemanggil **anggota aktif** grup itu. Bukan anggota — atau porsi milik grup lain — dijawab `404 RELAY_SLOT_NOT_FOUND`, jadi keberadaan grup tidak bocor lewat status code.

**Response `200 OK`:**

```json
{
  "code": "200",
  "message": "success",
  "data": {
    "groupId": "grp-1a2b3c4d-...",
    "slotId": "slot-3e4f5a6b-...",
    "startPosition": {
      "page": 604,
      "surah": 112,
      "verse": 1,
      "juz": 30,
      "surahNameId": "Al-Ikhlas",
      "surahNameArabic": "الإخلاص"
    },
    "endPosition": {
      "page": 604,
      "surah": 114,
      "verse": 6,
      "juz": 30,
      "surahNameId": "An-Nas",
      "surahNameArabic": "الناس"
    },
    "totalVerses": 15,
    "verses": [ ... ],
    "nextVerse": { ... }
  }
}
```

> `scheduleId` **tidak muncul** pada jalur grup (dan `groupId`/`slotId` tidak muncul pada jalur personal) — masing-masing dikirim hanya saat relevan. `verses` dan `nextVerse` berbentuk sama persis dengan §2.5.

**Error:**

| HTTP | Code                           | Kapan                                                                               |
| ---- | ------------------------------ | ----------------------------------------------------------------------------------- |
| 400  | `INVALID_REQUEST`              | `groupId` atau `slotId` kosong                                                      |
| 401  | `UNAUTHORIZED`                 | Tak ada Bearer token                                                                |
| 404  | `RELAY_SLOT_NOT_FOUND`         | Pemanggil bukan anggota aktif, atau porsi tidak ada / bukan milik grup itu          |
| 409  | `RELAY_SLOT_RANGE_UNAVAILABLE` | Porsi ada & boleh dibaca, tapi rentang ayatnya belum terisi (mis. grup belum mulai) |

### 2.10 Mushaf Page (Madani 15 Lines Layout)

Mengembalikan data satu halaman Al-Qur'an (halaman 1–604) berformat 15 baris mushaf Madinah fisik (cetakan Kompleks Raja Fahd / KFGQPC) berisi hierarki baris dan kata per baris.

- **Endpoint:** `GET /api/v1/quran/pages/{page}`
- **Auth:** API Security Headers
- **Cache-Control:** `public, max-age=604800, immutable`

**Path Parameters:**

| Parameter | Type    | Keterangan                               |
| --------- | ------- | ---------------------------------------- |
| `page`    | integer | Nomor halaman Al-Qur'an (`1` s.d. `604`) |

**Query Parameters:**

| Parameter | Type    | Default       | Keterangan                                                               |
| --------- | ------- | ------------- | ------------------------------------------------------------------------ |
| `audio`   | integer | `7` (Alafasy) | ID qari untuk mengisi `audioVerses`. Nilai tidak valid jatuh ke default. |

**Response `200 OK`:**

```json
{
  "code": "200",
  "message": "success",
  "data": {
    "pageNumber": 3,
    "totalPages": 604,
    "juzNumber": 1,
    "surahsOnPage": [
      {
        "id": 2,
        "nameSimple": "Al-Baqarah",
        "nameArabic": "البقرة",
        "nameId": "Sapi Betina",
        "startVerse": 6,
        "endVerse": 16
      }
    ],
    "lines": [
      {
        "lineNumber": 1,
        "words": [
          {
            "wordId": 6905,
            "codeV1": "ﭑ",
            "text": "إِنَّ",
            "textUthmaniTajweed": "إِ<rule class=ghunnah>نّ</rule>َ",
            "verseKey": "2:6",
            "surahId": 2,
            "positionInLine": 1,
            "positionInVerse": 1,
            "charType": "word",
            "pageNumber": 3,
            "lineNumber": 1,
            "translation": {
              "text": "Indeed",
              "textId": "sesungguhnya"
            }
          },
          {
            "wordId": 6916,
            "codeV1": "ﭜ",
            "text": "٦",
            "textUthmaniTajweed": "٦",
            "verseKey": "2:6",
            "surahId": 2,
            "positionInLine": 3,
            "positionInVerse": 12,
            "charType": "end",
            "ayahNumber": 6,
            "pageNumber": 3,
            "lineNumber": 2,
            "translation": {
              "text": "(6)",
              "textId": "(6)"
            }
          }
        ]
      }
    ],
    "verses": [
      {
        "verseKey": "2:6",
        "translations": [
          {
            "resourceId": 33,
            "language": "id",
            "name": "Kemenag RI",
            "author": "Kementerian Agama Republik Indonesia",
            "attribution": "Terjemahan Kementerian Agama RI, Quran Foundation (resource 33)",
            "text": "Sesungguhnya orang-orang kafir ..."
          },
          {
            "resourceId": 20,
            "language": "en",
            "name": "Saheeh International",
            "author": "Saheeh International",
            "attribution": "Saheeh International, Quran Foundation (resource 20)",
            "text": "Indeed, those who disbelieve ..."
          }
        ],
        "audio": {
          "url": "https://verses.quran.com/Alafasy/mp3/002006.mp3",
          "audioUrl": "https://verses.quran.com/Alafasy/mp3/002006.mp3",
          "segments": [
            [1, 0, 420],
            [2, 420, 900]
          ]
        }
      }
    ]
  }
}
```

**Keterangan `verses[]`:**

- Berisi satu entri per ayat yang punya kata di halaman ini, urut sesuai kemunculan di `lines`. Satu halaman bisa mencakup sampai tiga surah.
- `translations[]` memakai bentuk yang sama dengan verse list (§2.3): selalu dua entri (`resourceId` 33 Kemenag RI / `id`, dan 20 Saheeh International / `en`). Bila terjemahan tidak tersedia, entri tetap dikirim dengan `text` kosong. Setiap entri kini juga membawa `author` dan `attribution` dari `quran.translation_resources`; bila kolomnya kosong, nilainya string kosong, bukan `null`.
- `audio` memakai bentuk yang sama dengan `audio` di verse list (§2.3): `segments` adalah `[wordPosition, startMs, endMs]` **relatif terhadap awal audio ayat itu**. `wordPosition` cocok dengan `words[].positionInVerse`. Ayat tanpa timing tetap disertakan dengan `segments: []` supaya urutan putar di mobile tidak bolong.
- Terjemahan berlaku untuk ayat utuh. Bila ayat terpotong di batas halaman, mobile tetap menerima terjemahan lengkapnya.

**Keterangan field kata (`words[]`):**

- `codeV1`: Glyph kode QCF V1 (U+FB50+) untuk font ligatur mushaf Madinah. **Ini yang dirender di mode mushaf.**
- `text`: Teks Arab per kata dari `text_imlaei` — sama persis dengan `quran.verses.words[].textImlaei`, jadi reader mushaf dan reader ayat menampilkan teks identik. Dipakai sebagai fallback bila font QCF belum termuat. Konsekuensi: ham wasl tampil `ا` (bukan `ٱ`) dan harakat lebih sedikit daripada varian Uthmani.
- `textUthmaniTajweed`: Teks Arab **per kata** dalam skrip **Uthmani** dengan markup tajwid inline, bentuknya `<rule class=ham_wasl>ٱ</rule>` — nama hukum ada di atribut `class` (**tanpa kutip**, **tanpa atribut `rule`**). Ditambahkan saat Content Sync (Layer B), bukan saat request, jadi tidak ada overhead runtime. Selalu terisi (fallback ke `text` bila sumber tajwid kosong). Tiga hal yang wajib diperhatikan mobile:
  - **Ini pengganti penuh `text`, bukan pelengkap.** Skripnya Uthmani, jadi karakter-per-karakternya **tidak identik** dengan `text` (Imlaei) — mis. `text` = `فَاسْتَجَابَ` sedangkan `textUthmaniTajweed` = `فَ<rule class=ham_wasl>ٱ</rule>سۡتَجَابَ`. Jangan merender keduanya bersebelahan.
  - **Tidak setiap kata memuat tag.** Kata tanpa hukum tajwid hanya berisi teksnya, mis. `"لَهُمۡ"`. Untuk `charType:"end"`, isinya angka Arab penanda ayat tanpa markup (`"٦"`).
  - **Nama `class` tidak berdaftar tetap.** Contoh terverifikasi dari data riil: `ham_wasl`, `ghunnah`, `madda_normal`, `madda_obligatory_monfasel`, `madda_obligatory_mottasel`, `madda_permissible`, `idgham_ghunnah`, `idgham_shafawi`, `ikhafa`, `iqlab`, `qalaqah`, `slnt`, `laam_shamsiyah`. Mobile sebaiknya memetakan CSS per `class` dari nilai yang benar-benar muncul, bukan dari daftar statis.
- `charType`: `"word"` (kata ayat) atau `"end"` (nomor/lingkaran penutup ayat). Untuk `"end"`, `text` sudah berisi angka Arab (`"٦"`).
- `translation`: Arti per kata, bentuknya sama dengan `words[].translation` di verse list (§2.3): `text` = Inggris (resource 59), `textId` = Indonesia (resource 100). Sumbernya identik dengan `quran.verses.words[].translation`, jadi arti kata di reader mushaf dan reader ayat sama persis. Untuk `charType:"end"` isinya penanda dari sumber QF (mis. `"(10)"`), bukan arti kata — jangan dirender. Field selalu ada; bila sumber kosong nilainya `""`.
- `ayahNumber`: Nomor ayat sebagai integer Latin (`6`), terpisah dari `text` yang berisi angka Arab. Hanya ada bila `charType == "end"`.
- `positionInLine`: Nomor urut kata dalam baris, **selalu 1..n berurutan** (dihitung ulang saat build, bukan nilai mentah QF).
- `positionInVerse`: Posisi kata dalam ayatnya (1..n).

**Error:**

| HTTP | Code                    | Kapan                                                        |
| ---- | ----------------------- | ------------------------------------------------------------ |
| 400  | `INVALID_REQUEST`       | `page` bukan integer valid atau di luar rentang 1–604        |
| 404  | `MUSHAF_PAGE_NOT_FOUND` | Halaman valid tapi belum ada di database (build belum jalan) |

---

### 2.11 Tafsir Ayat

Mengembalikan tafsir untuk satu ayat. Tafsir QF (Ibn Kathir) dibaca dari hasil Content Sync; tiga sumber Indonesia diambil on-demand dari sumber masing-masing dan di-cache per ayat selama 24 jam.

- **Endpoint:** `GET /api/v1/quran/tafsirs/{verseKey}`
- **Auth:** API Security Headers
- **Cache-Control:** `public, max-age=86400`

**Path Parameters:**

| Parameter  | Type   | Keterangan                                     |
| ---------- | ------ | ---------------------------------------------- |
| `verseKey` | string | Kunci ayat, format `surah:ayah` (mis. `2:255`) |

**Query Parameters:**

| Parameter | Type   | Default | Keterangan                                                               |
| --------- | ------ | ------- | ------------------------------------------------------------------------ |
| `source`  | string | semua   | `qf`, `kemenag`, `mukhtasar`, atau `saadi`. Kosong berarti semua sumber. |

**Response `200 OK`:**

```json
{
  "code": "200",
  "message": "success",
  "data": [
    {
      "source": "qf",
      "name": "Ibn Kathir (Abridged)",
      "language": "en",
      "author": "Hafiz Ibn Kathir",
      "attribution": "Tafsir Ibn Kathir (Abridged), Quran Foundation (resource 169)",
      "verseKey": "100:5",
      "verseKeyFrom": "100:1",
      "verseKeyTo": "100:11",
      "versesCount": 11,
      "text": "<h2>...</h2><p>...</p>"
    }
  ]
}
```

**Keterangan:**

- Tafsir QF dikelompokkan per rentang ayat: `verseKeyFrom`/`verseKeyTo` menunjukkan ayat yang dijelaskan `text`, sementara `verseKey` tetap ayat yang diminta.
- `data` selalu berupa array, walau `source` hanya satu. Sumber yang tidak punya tafsir untuk ayat itu tidak disertakan.
- `text` QF berupa HTML dari sumbernya; mobile yang merender.
- Atribusi wajib ditampilkan di UI.

**Error:**

| HTTP | Code                    | Kapan                                                         |
| ---- | ----------------------- | ------------------------------------------------------------- |
| 400  | `INVALID_REQUEST`       | `verseKey` bukan format `surah:ayah` atau surah di luar 1–114 |
| 400  | `TAFSIR_SOURCE_INVALID` | `source` tidak dikenal                                        |
| 404  | `TAFSIR_NOT_FOUND`      | Tidak ada sumber yang menyediakan tafsir untuk ayat itu       |

### 2.12 Daftar Track per Qari

- **Endpoint:** `GET /api/v1/quran/recitations/:recitationId/chapters`
- **Auth:** API Security Headers
- **Description:** Semua track audio full-surah milik satu qari, urut `chapterId` naik. Tidak memuat `verseTimings` — daftar 114 track tidak membutuhkannya. Dipakai halaman album/artist di player.

**Response `200 OK`:**

```json
{
  "code": "200",
  "message": "success",
  "data": [
    {
      "recitationId": 7,
      "reciterName": "Mishari Rashid al-`Afasy",
      "style": "Murattal",
      "chapterId": 1,
      "chapterName": "Al-Fatihah",
      "chapterNameArabic": "الفاتحة",
      "chapterNameEn": "The Opening",
      "chapterNameId": "Pembukaan",
      "revelationPlace": "makkah",
      "versesCount": 7,
      "audioUrl": "https://download.quranicaudio.com/quran/mishaari_raashid_al_3afaasee/001.mp3",
      "durationMs": 35000,
      "format": "mp3",
      "fileSize": 141979
    }
  ]
}
```

**Perilaku:**

- `data` bisa `[]` bila qari dikenal tetapi tidak punya audio full-surah.
- Di-cache Redis 24 jam dengan key `quran:audio:chapters:recitation:{recitationId}`.

**Error:**

| HTTP | Code                | Kapan                                 |
| ---- | ------------------- | ------------------------------------- |
| 400  | `INVALID_REQUEST`   | `recitationId` bukan bilangan positif |
| 404  | `RECITER_NOT_FOUND` | Qari tidak ada atau tidak aktif       |

---

## 3. Khatam Tracker (`/api/v1/tracker/khatam`)

Semua endpoint di bawah ini: **Auth:** API Security Headers + Bearer Token.

> **Khatam Bareng (grup estafet)** ada di **§3.20** — path-nya berbeda (`/api/v1/khatam/groups`, bukan `/api/v1/tracker/khatam`) tetapi masih satu domain Khatam. Lihat §3.20 untuk wire shape lengkapnya.

### 3.1 `ReadingPosition` Value Object

Semua field posisi (start/end plan, schedule, session) memakai struktur sama:

```json
{
  "page": 1,
  "surah": 1,
  "verse": 1,
  "juz": 1,
  "surahNameId": "Al-Fatihah",
  "surahNameArabic": "الفاتحة"
}
```

> **`isFullKhatam` (boolean):** Setiap objek plan (create §3.2, active §3.3, detail §3.4, overview §3.5) membawa flag `isFullKhatam`. Bernilai `true` bila plan dimulai dari **Al-Fatihah ayat 1** (`startPosition.surah == 1 && verse == 1`) — artinya khatam penuh 30 juz. Bernilai `false` bila plan **lanjut dari surah/ayat tertentu** (mis. `{"surah": 2, "verse": 142}`). Flag ini diturunkan server dari `startPosition`, bukan input/kolom tersendiri, sehingga klien cukup membacanya tanpa menghitung sendiri.

### 3.2 Create Khatam Plan

- **Endpoint:** `POST /api/v1/tracker/khatam/plans`
- **Description:** Buat plan baru. Menghitung jadwal harian (schedules) sekaligus dalam 1 DB transaction. Gagal `409` jika user sudah punya active plan.
- **Rules Input `startPosition`:** Klien dapat mengirim start position dalam salah satu dari 3 format:
  1. `{"surah": 2, "verse": 142}` (paling presisi)
  2. `{"juz": 2}`
  3. `{"page": 22}`

**Request Body:**

```json
{
  "name": "Khatam Ramadhan",
  "startDate": "2026-09-06",
  "targetDate": "2026-10-06",
  "startPosition": {
    "page": 1,
    "surah": 1,
    "verse": 1,
    "juz": 1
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
        "surahNameId": "Al-Fatihah",
        "surahNameArabic": "الفاتحة"
      },
      "startSource": "manual",
      "startDate": "2026-09-06T00:00:00Z",
      "targetDate": "2026-10-06T00:00:00Z",
      "status": "active",
      "isPaused": false,
      "pausedUntil": null,
      "pauses": [],
      "haidPause": null,
      "isFullKhatam": true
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
          "surahNameId": "Al-Fatihah",
          "surahNameArabic": "الفاتحة"
        },
        "endPosition": {
          "page": 21,
          "surah": 2,
          "verse": 141,
          "juz": 1,
          "surahNameId": "Al-Baqarah",
          "surahNameArabic": "البقرة"
        },
        "verseCount": 148,
        "estimatedReading": "37m",
        "status": null
      }
    ],
    "notification": {
      "notificationId": "a74e1b30-1234-5678-90ab-cdef12345678",
      "category": "pencapaian",
      "kind": "first_plan",
      "title": "🌱 Langkah pertamamu dimulai",
      "body": "Rencana khatammu sudah siap. Hari ini halaman pertama perjalananmu — jalani dengan tenang, sedikit demi sedikit, dan nikmati setiap bagiannya."
    }
  }
}
```

_(Catatan: `notification` hanya terisi ketika ini adalah **plan pertama** pengguna, dan `null` untuk plan berikutnya. Teksnya disusun server (kategori `pencapaian`, jenis `first_plan`) dan aplikasi menampilkannya sebagai **notifikasi lokal**, bukan push — karena pembaca sedang di dalam aplikasi saat membuat plan. Aplikasi tidak boleh menyusun ulang kalimatnya (`BR-NOTIF-3`); `notification` adalah satu-satunya sumber teksnya. `notificationId` dipakai untuk menautkan momen itu ke baris di daftar pemberitahuan.)_

_(Catatan: `plan.status` pada response create mengikuti aturan status turunan yang sama dengan endpoint plan lainnya — lihat **Catatan status plan** di bawah. Saat `startDate` lebih besar dari hari ini, `plan.status` bernilai `"upcoming"`, bukan `"active"`.)_

**Catatan status plan:** `upcoming` adalah status **turunan** — tidak pernah disimpan di `khatam_plans.status`. Plan dengan `startDate` lebih besar dari hari ini dilaporkan sebagai `upcoming`; setelah tanggalnya tiba, status otomatis terbaca `active` tanpa job transisi. Nilai persisted tetap `active | completed | cancelled`. Status turunan ini berlaku di **semua** response yang membawa objek plan: create (§3.2), active (§3.3), detail (§3.4), overview (§3.5), serta pause/resume (§3.13–§3.14). Filter `GET /plans/active` tetap memperlakukan plan `upcoming` sebagai plan yang menempati slot aktif, sehingga pengguna tetap tidak bisa membuat plan baru saat plan lamanya belum dimulai (`409 KHATAM_PLAN_ALREADY_ACTIVE`). Karena plan `upcoming` belum berjalan, aksi yang mensyaratkan plan aktif — seperti **pause** (§3.13) — ditolak.

### 3.3 Get Active Khatam Plan (Home Dashboard)

- **Endpoint:** `GET /api/v1/tracker/khatam/plans/active`
- **Description:** Endpoint utama dashboard home. Mengembalikan data plan aktif, target bacaan saat ini (`currentSchedule`), dan metrik progres (`progress`). `currentSchedule.sessionSummary` berisi ringkasan sesi bacaan hari ini. `plan.status` mengikuti aturan status turunan: `upcoming` saat `startDate` masih di masa depan (lihat **Catatan status plan** di §3.2).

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
        "surahNameId": "Al-Fatihah",
        "surahNameArabic": "الفاتحة"
      },
      "startSource": "manual",
      "startDate": "2026-09-06T00:00:00Z",
      "targetDate": "2026-10-06T00:00:00Z",
      "status": "active",
      "isPaused": false,
      "pausedUntil": null,
      "pauses": [],
      "haidPause": null,
      "isFullKhatam": true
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
        "surahNameId": "Al-Fatihah",
        "surahNameArabic": "الفاتحة"
      },
      "endPosition": {
        "page": 21,
        "surah": 2,
        "verse": 1,
        "juz": 2,
        "surahNameId": "Al-Baqarah",
        "surahNameArabic": "البقرة"
      },
      "verseCount": 208,
      "estimatedReading": "52m",
      "isToday": true,
      "status": "today",
      "isLocked": false,
      "lockReason": null,
      "sessionSummary": {
        "sessionCount": 2,
        "totalDuration": {
          "seconds": 1080,
          "minutes": 18,
          "hours": 0.3
        },
        "lastReadPosition": {
          "page": 4,
          "surah": 2,
          "verse": 25,
          "juz": 1,
          "surahNameId": "Al-Baqarah",
          "surahNameArabic": "البقرة"
        },
        "resumePosition": {
          "page": 4,
          "surah": 2,
          "verse": 26,
          "juz": 1,
          "surahNameId": "Al-Baqarah",
          "surahNameArabic": "البقرة"
        }
      }
    },
    "progress": {
      "dayNumber": 1,
      "totalDays": 30,
      "percentCompleted": 0,
      "daysRemaining": 29,
      "streak": 0,
      "exactDaysDone": 0,
      "hasMissedSchedule": false,
      "missedDaysCount": 0
    }
  }
}
```

### 3.4 Get Plan by ID

- **Endpoint:** `GET /api/v1/tracker/khatam/plans/:id`
- **Response shape:** sama seperti §3.3, untuk plan tertentu (bukan hanya yang aktif — termasuk plan `completed`/`cancelled` untuk histori). `plan.status` mengikuti aturan status turunan: `upcoming` saat `startDate` masih di masa depan (lihat **Catatan status plan** di §3.2).

### 3.5 Get Plan Overview (Detail Screen)

- **Endpoint:** `GET /api/v1/tracker/khatam/plans/:id/overview`
- **Description:** Aggregate read model khusus untuk screen Plan Detail Flutter (progress card, today card, full journey list, consistency calendar). Mencakup `sessionSummary` pada objek `today` dan elemen `schedules[]`. `plan.status` pada response ini mengikuti aturan status turunan yang sama dengan §3.3–§3.4: `upcoming` saat `startDate` masih di masa depan (lihat **Catatan status plan** di §3.2).

**Catatan `schedules[]` (sejak filter `from=today`):** `schedules[]` memuat maksimal **10 hari mulai hari ini** (`scheduled_date >= today`), bukan 10 hari pertama plan. Hari yang sudah lewat — termasuk yang berstatus `missed` — tidak dikirim, sehingga baris pertama selalu hari ini atau hari terjadwal berikutnya. Konsekuensinya:

- Untuk plan yang baru dimulai, `schedules[]` setara dengan hari 1..10.
- Untuk plan yang sudah berjalan lebih dari 10 hari, `schedules[]` **hanya berisi 10 hari ke depan**. Sisa perjalanan diambil lewat §3.9 dengan filter yang sama.
- Pagination klien **wajib** memakai `from=today` di §3.9 agar offset sejajar dengan himpunan yang sama. Memanggil §3.9 tanpa `from` akan menghitung offset terhadap seluruh plan, sehingga barisnya bergeser.
- `progress.totalDays`, `schedulesSummary`, dan `consistency` tetap dihitung atas **seluruh** plan, bukan hanya 10 baris yang dikirim.

**Field `schedulesSummary.remaining` dan `schedulesSummary.hasNext`:** dua field ini yang dipakai untuk mengemudikan pagination mode "hari ini" — nilai tidak perlu dihitung sendiri oleh client.

| Field       | Arti                                                                                              |
| ----------- | ------------------------------------------------------------------------------------------------- |
| `total`     | jumlah seluruh hari plan, **termasuk** hari yang sudah lewat                                      |
| `upcoming`  | hari yang belum `completed`, atas seluruh plan                                                    |
| `completed` | hari yang sudah `completed`                                                                       |
| `remaining` | jumlah hari **mulai hari ini** sampai `targetDate` — inilah batas atas pagination mode "hari ini" |
| `hasNext`   | `true` bila `schedules[]` belum memuat seluruh `remaining`, artinya masih ada halaman berikutnya  |

`hasNext` bernilai `false` ketika `remaining <= 10` (seluruh sisa hari sudah dikirim pada `schedules[]`). Mobile dapat berhenti memanggil §3.9 selama `hasNext` masih `true`, dengan `from=today` dan `limit` yang sama seperti `schedules[]`.

> Contoh di bawah memakai plan yang baru dimulai (`startDate` = hari ini), sehingga `schedules[]` kebetulan sama dengan hari 1..10. **Jangan** mengandalkan itu: untuk plan yang sudah berjalan, `dayNumber` baris pertama bisa jauh lebih besar dari 1. Saat plan sedang dijeda, tidak ada baris untuk tanggal-tanggal di dalam rentang jeda, sehingga baris pertama bisa bertanggal setelah hari ini.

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
      "status": "active",
      "isPaused": false,
      "pausedUntil": null,
      "pauses": [],
      "haidPause": null,
      "isFullKhatam": true
    },
    "progress": {
      "dayNumber": 1,
      "totalDays": 30,
      "percentCompleted": 0,
      "daysRemaining": 29,
      "streak": 0,
      "exactDaysDone": 0,
      "hasMissedSchedule": false,
      "missedDaysCount": 0
    },
    "schedulesSummary": {
      "total": 30,
      "upcoming": 29,
      "completed": 1,
      "remaining": 29,
      "hasNext": true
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
        "surahNameId": "Al-Fatihah",
        "surahNameArabic": "الفاتحة"
      },
      "endPosition": {
        "page": 21,
        "surah": 2,
        "verse": 1,
        "juz": 2,
        "surahNameId": "Al-Baqarah",
        "surahNameArabic": "البقرة"
      },
      "estimatedReading": "52m",
      "status": "pending",
      "isLocked": false,
      "lockReason": null,
      "sessionSummary": {
        "sessionCount": 2,
        "totalDuration": {
          "seconds": 1080,
          "minutes": 18,
          "hours": 0.3
        },
        "lastReadPosition": {
          "page": 4,
          "surah": 2,
          "verse": 25,
          "juz": 1,
          "surahNameId": "Al-Baqarah",
          "surahNameArabic": "البقرة"
        },
        "resumePosition": {
          "page": 4,
          "surah": 2,
          "verse": 26,
          "juz": 1,
          "surahNameId": "Al-Baqarah",
          "surahNameArabic": "البقرة"
        }
      }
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
          "surahNameId": "Al-Fatihah",
          "surahNameArabic": "الفاتحة"
        },
        "endPosition": {
          "page": 21,
          "surah": 2,
          "verse": 1,
          "juz": 2,
          "surahNameId": "Al-Baqarah",
          "surahNameArabic": "البقرة"
        },
        "verseCount": 208,
        "estimatedReading": "52m",
        "status": "completed",
        "reflection": {
          "id": "ref-1234567-1234-5678-90ab-cdef12345678",
          "scheduleId": "s1234567-1234-5678-90ab-cdef12345678",
          "feelingEmoji": "🤲",
          "feelingLabel": "Tenang & Bersyukur",
          "encryptedContent": "U2FsdGVkX1+vupppZksvRf5pq5g5XjFRIipRkw++0019uqYsXIPL...",
          "encryptionIv": "dGVzdC1pdi12YWx1ZQ==",
          "createdAt": "2026-09-06T12:30:00Z"
        },
        "sessionSummary": {
          "sessionCount": 2,
          "totalDuration": {
            "seconds": 1080,
            "minutes": 18,
            "hours": 0.3
          },
          "lastReadPosition": {
            "page": 21,
            "surah": 2,
            "verse": 1,
            "juz": 2,
            "surahNameId": "Al-Baqarah",
            "surahNameArabic": "البقرة"
          },
          "resumePosition": {
            "page": 21,
            "surah": 2,
            "verse": 2,
            "juz": 2,
            "surahNameId": "Al-Baqarah",
            "surahNameArabic": "البقرة"
          }
        }
      }
    ],
    "consistency": [
      { "date": "2026-09-06", "status": "pending" },
      { "date": "2026-09-07", "status": "upcoming" },
      { "date": "2026-09-08", "status": "paused" }
    ]
  }
}
```

**Catatan status konsistensi:** `paused` adalah status **turunan** — tidak pernah disimpan di database. Hari yang berada di dalam rentang jeda (`pauses[]`) dilaporkan sebagai `paused`, bukan `missed`, dan tidak memutus `progress.streak`. Status persisted pada `plan_schedules` tetap hanya `completed` dan `missed` (§3.13). Setelah periode haid selesai (`endedOn` terisi), tanggal-tanggal haid di dalam rentang `startDate..targetDate` yang tidak punya baris jadwal (mis. setelah `keep`/`shift` menghapus jadwal belum tersentuh) disuntikkan ke `consistency[]` dengan status turunan `"haid"`; tanggal yang sudah punya baris jadwal tidak diduplikasi, dan `progress`/`streak` tidak berubah karena hari haid dianggap libur.

**Haid Pause:** selama periode haid terbuka (`GET/POST/PATCH /api/v1/me/haid`), plan aktif membawa `haidPause: { "periodId", "startedOn", "expectedEndOn" }` (null bila tidak ada periode terbuka) pada `GET /api/v1/tracker/khatam/plans/active`, `GET /plans/{id}`, dan `plan.haidPause` di `GET /plans/{id}/overview`. Selama `haidPause` non-null, tanggal jadwal mulai `startedOn` dilaporkan berstatus turunan `paused`, tidak ada hari yang ditandai `missed`, dan `targetDate` tidak bergeser; aplikasi mengganti Khatam Planner dengan halaman Haid Pause. Saat user menyelesaikan haid lewat `PATCH /api/v1/me/haid/periods/{id}` dengan `planChoice` (`keep`|`shift`) (§6.4), backend menerapkan penyesuaian ke rencana aktif: hari `[startedOn, endedOn]` menjadi libur, jadwal belum tersentuh di rentang itu dihapus, dan sisa bacaan disusun ulang mulai `endedOn + 1` (atau anchor normal bila lebih lambat). `keep` mempertahankan `targetDate`; `shift` memundurkan `targetDate` sebesar durasi aktual inklusif `endedOn - startedOn + 1` hari.

### 3.6 Regenerate / Update Plan Target Date

- **Endpoint:** `POST /api/v1/tracker/khatam/plans/:id/regenerate`
- **Description:** Mengkalkulasi ulang jadwal masa depan berdasarkan `MAX(end_position)` dari sesi bacaan/jadwal yang sudah selesai. Jadwal dan riwayat sesi masa lalu tetap utuh.

**Request:**

```json
{ "targetDate": "2026-10-20", "operation": "smart_recovery" }
```

- `operation`: wajib, salah satu dari `smart_recovery` | `target_change`.
  - `smart_recovery`: pemulihan karena jadwal terlewat. **Gratis tanpa kuota untuk semua paket** — tidak ada gating tier. Timestamp pemakaian (`last_smart_recovery_at`) dan counter (`smart_recovery_count`) tetap dicatat per plan/user dan di-update atomik di dalam transaksi regenerate yang sukses, semata-mata untuk telemetri.
  - `target_change`: perubahan target tanggal biasa. Berlaku validasi tanggal; tidak menyentuh counter Smart Recovery.
  - Operasi tidak dikenal ditolak `400 INVALID_REQUEST`.

**Response shape:** sama seperti §3.2 (`plan` + `schedules` baru dari hari ini/besok ke depan). Response dapat memuat `smartRecoveryCount` (telemetri) agar client dapat menampilkannya bila perlu; bentuk pasti kolomnya ditetapkan saat Phase 2–3.

**Error:**

| HTTP  | Code              | Kapan                                                                                |
| ----- | ----------------- | ------------------------------------------------------------------------------------ |
| `400` | `INVALID_REQUEST` | Body bukan JSON valid, `targetDate` tidak sah, atau `operation` hilang/tidak dikenal |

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
- **Description:** Primary query home screen. Auto-mark past schedule jadi `missed`, return schedule hari ini beserta `sessionSummary`.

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
      "surahNameId": "Al-Fatihah",
      "surahNameArabic": "الفاتحة"
    },
    "endPosition": {
      "page": 21,
      "surah": 2,
      "verse": 1,
      "juz": 2,
      "surahNameId": "Al-Baqarah",
      "surahNameArabic": "البقرة"
    },
    "verseCount": 8,
    "estimatedReading": "2m",
    "status": null,
    "isPaused": false,
    "pausedUntil": null,
    "sessionSummary": {
      "sessionCount": 2,
      "totalDuration": {
        "seconds": 1080,
        "minutes": 18,
        "hours": 0.3
      },
      "lastReadPosition": {
        "page": 4,
        "surah": 2,
        "verse": 25,
        "juz": 1,
        "surahNameId": "Al-Baqarah",
        "surahNameArabic": "البقرة"
      },
      "resumePosition": {
        "page": 4,
        "surah": 2,
        "verse": 26,
        "juz": 1,
        "surahNameId": "Al-Baqarah",
        "surahNameArabic": "البقرة"
      }
    }
  }
}
```

### 3.9 Get Schedules for Plan (Full Journey / Paginated)

- **Endpoint:** `GET /api/v1/tracker/khatam/plans/:id/schedules`
- **Query Params:**
  - `page` (optional, default: `1`, min: `1`)
  - `limit` (optional, default: `10`, max: `50`)
  - `status` (optional string, enum: `all`, `upcoming`, `completed`, default: `all`)
  - `from` (optional string, enum: `today`, default: kosong = tanpa filter). `from=today` menyaring `scheduled_date >= hari ini`, sehingga response hanya berisi sisa perjalanan mulai hari ini sampai `targetDate`. `meta.totalItems` ikut menyesuaikan, jadi pagination dihitung ulang terhadap himpunan yang sudah tersaring. Hari yang sudah lewat (termasuk `missed`) tidak ikut dikembalikan.

**Contoh:** `GET /api/v1/tracker/khatam/plans/:id/schedules?from=today&status=upcoming&limit=20`

**Catatan:** `from` hanya menerima `today`. Nilai lain menghasilkan `400` (`from must be: today`). Tanpa `from`, perilaku identik dengan sebelumnya sehingga client lama tidak terpengaruh.

**Batas atas pagination "sisa hari":** untuk mode "hari ini", nilai ini **sudah tersedia tanpa panggilan tambahan** di `schedulesSummary.remaining` dan `schedulesSummary.hasNext` dari §3.5. Kalau client memanggil endpoint ini langsung, `meta.totalItems` dihitung oleh query yang sama dengan pengambilan data, jadi juga benar-benar jumlah hari tersisa.

- `meta.totalItems` → jumlah sisa hari; `meta.totalPages` → jumlah halaman sisa. Keduanya bisa langsung dipakai untuk menghentikan pagination di halaman terakhir (`meta.hasNextPage == false`).
- **Jangan** memakai `schedulesSummary.total` (§3.5) sebagai batas: field itu menghitung **seluruh** plan termasuk hari yang sudah lewat. Pakai `schedulesSummary.remaining`.
- **Jangan** memakai `progress.daysRemaining` (§3.5) sebagai jumlah item: itu selisih hari kalender ke `targetDate`, sehingga berbeda dengan jumlah baris saat plan punya jeda/pause.
- `limit` harus tetap sama di sepanjang satu sesi pagination. Mengubah `limit` di tengah jalan membuat `totalPages` dan `offset` bergeser.
- `meta.totalItems` dan `schedulesSummary.remaining` mengukur hal yang sama, jadi keduanya harus sama besar bila dipanggil dengan `from=today`.

**Response `200 OK`:**

```json
{
  "code": "200",
  "message": "success",
  "data": [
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
        "surahNameId": "Al-Fatihah",
        "surahNameArabic": "الفاتحة"
      },
      "endPosition": {
        "page": 21,
        "surah": 2,
        "verse": 1,
        "juz": 2,
        "surahNameId": "Al-Baqarah",
        "surahNameArabic": "البقرة"
      },
      "verseCount": 8,
      "estimatedReading": "2m",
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
```

### 3.10 Create Reading Session

- **Endpoint:** `POST /api/v1/tracker/khatam/schedules/:id/sessions`
- **Description:** Mencatat satu sesi tilawah parsial pada schedule. `requestId` opsional (idempotency header/field).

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
  "durationSeconds": 600,
  "readingSource": "app",
  "requestId": "req-1234-5678"
}
```

- `readingSource` **wajib**: `"app"` bila bacaan tercatat dari aplikasi, `"physical"` bila pembaca membaca dari Quran fisik dan hanya mencatat timer. Nilainya penanda (`BR-CORE-10`) — tidak mengubah validasi, batas durasi, maupun perhitungan streak/milestone/analitik.
- Untuk `"physical"`, `endPosition` boleh tidak dikirim (timer-only). Sesi seperti itu menambah durasi tanpa menambah `pagesRead`.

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
    "duration": {
      "seconds": 600,
      "minutes": 10,
      "hours": 0.2
    },
    "createdAt": "2026-09-06T08:40:05Z",
    "sessionSummary": {
      "sessionCount": 1,
      "totalDuration": {
        "seconds": 600,
        "minutes": 10,
        "hours": 0.2
      },
      "lastReadPosition": {
        "page": 4,
        "surah": 2,
        "verse": 25,
        "juz": 1,
        "surahNameId": "Al-Baqarah",
        "surahNameArabic": "البقرة"
      },
      "resumePosition": {
        "page": 4,
        "surah": 2,
        "verse": 26,
        "juz": 1,
        "surahNameId": "Al-Baqarah",
        "surahNameArabic": "البقرة"
      }
    },
    "milestone": {
      "newlyUnlocked": ["streak_10"],
      "juzCompleted": 0,
      "schedulesCompleted": 3,
      "khatamCount": 0,
      "longestStreakDays": 10
    }
  }
}
```

`sessionSummary` adalah ringkasan seluruh sesi schedule ini SETELAH sesi yang baru disimpan, sehingga mobile bisa langsung memperbarui posisi lanjut baca tanpa memanggil ulang endpoint riwayat. `resumePosition` menunjuk ayat setelah posisi akhir terjauh — `null` bila bacaan sudah sampai ayat terakhir Al-Qur'an.

`milestone.newlyUnlocked` hanya berisi trofi yang baru terbuka pada aksi ini; replay `requestId` mengembalikan array kosong. `CreateSession` dapat membuka `streak_*` dan koleksi langka berbasis waktu, sedangkan `juz_*`, `activity_*`, dan `khatam_*` baru terbuka lewat endpoint complete.

_(Catatan: `durationSeconds` **minimal 60 detik**. Sesi di bawah satu menit ditolak — bukan diterima lalu dibulatkan — karena baris seperti itu tetap menandai hari sebagai aktif padahal tampil sebagai "0 menit" di riwayat dan rekap. Bila `durationSeconds` tidak dikirim, durasi dihitung dari `startedAt`–`endedAt` dan tunduk pada ambang yang sama. Batas atas tetap 24 jam.)_

**Error tambahan:**

| HTTP  | Code              | Kapan                                                                                                                                                                                                    |
| ----- | ----------------- | -------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `422` | `INVALID_REQUEST` | `readingSource` kosong atau bukan `app`/`physical`; `durationSeconds` kurang dari 60 atau melebihi 24 jam; `endedAt` sebelum `startedAt`; `startPosition` tidak melanjutkan posisi akhir sesi sebelumnya |

### 3.11 Get Reading Session History

- **Endpoint:** `GET /api/v1/tracker/khatam/schedules/:id/sessions`
- **Description:** Mengambil seluruh daftar sesi membaca untuk schedule tertentu (digunakan pada modal riwayat sesi mobile). `sessionSummary` merangkum seluruh sesi dan membawa `resumePosition` — ayat yang harus dibaca untuk melanjutkan (`null` bila belum ada bacaan atau sudah sampai ayat terakhir Al-Qur'an).

**Response `200 OK`:**

```json
{
  "code": "200",
  "message": "success",
  "data": {
    "scheduleId": "s1234567-1234-5678-90ab-cdef12345678",
    "totalSessions": 2,
    "totalDuration": {
      "seconds": 1080,
      "minutes": 18,
      "hours": 0.3
    },
    "sessionSummary": {
      "sessionCount": 2,
      "totalDuration": {
        "seconds": 1080,
        "minutes": 18,
        "hours": 0.3
      },
      "lastReadPosition": {
        "page": 4,
        "surah": 2,
        "verse": 25,
        "juz": 1,
        "surahNameId": "Al-Baqarah",
        "surahNameArabic": "البقرة"
      },
      "resumePosition": {
        "page": 4,
        "surah": 2,
        "verse": 26,
        "juz": 1,
        "surahNameId": "Al-Baqarah",
        "surahNameArabic": "البقرة"
      }
    },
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
        "duration": {
          "seconds": 600,
          "minutes": 10,
          "hours": 0.2
        },
        "readingSource": "app"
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
        "duration": {
          "seconds": 480,
          "minutes": 8,
          "hours": 0.1
        }
      }
    ]
  }
}
```

Setiap elemen `sessions` membawa `readingSource`: `app`, `physical`, atau `unknown` untuk sesi lama yang sumbernya tidak pernah tercatat (`BR-CORE-10`). Nilai ini penanda; `sessionSummary` dan `resumePosition` tetap dihitung dari seluruh sesi.

### 3.12 Complete Schedule (Mark Today Finished)

- **Endpoint:** `POST /api/v1/tracker/khatam/schedules/:id/complete`
- **Rate-limited:** Ya (60 req/min)
- **Description:** Validasi reading position terhadap schedule boundary, membuat sesi penutup otomatis untuk sisa ayat yang belum tersimpan, update schedule status jadi `completed` — 1 DB transaction. `requestId` opsional.

**Request Body:**

```json
{
  "endPosition": { "page": 21, "surah": 2, "verse": 141 },
  "endedAt": "2026-09-06T12:30:00Z",
  "durationSeconds": 1200,
  "readingSource": "physical",
  "requestId": "req-complete-123",
  "reflection": {
    "feelingEmoji": "🤲",
    "feelingLabel": "Tenang & Bersyukur",
    "encryptedContent": "U2FsdGVkX1+vupppZksvRf5pq5g5XjFRIipRkw++0019uqYsXIPL...",
    "encryptionIv": "dGVzdC1pdi12YWx1ZQ=="
  }
}
```

_(Catatan: `reflection` bersifat opsional — schedule tetap bisa diselesaikan tanpa refleksi. Bila `reflection` dikirim, `encryptedContent`, `feelingEmoji`, dan `feelingLabel` wajib terisi ketiganya.)_

_(Catatan: `durationSeconds` **minimal 60 detik**, sama seperti `POST /schedules/:id/sessions`, karena endpoint ini juga menulis sesi penutup. Nilai di bawah 60 detik ditolak dengan `INVALID_REQUEST`.)_

_(Catatan: `readingSource` **wajib** (`app` atau `physical`) dan disimpan pada sesi penutup — pembaca yang menuntaskan hari dari Quran fisik mengirim `physical`. Flag ini tidak mengubah validasi posisi maupun perhitungan.)_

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
      "exactDaysDone": 1,
      "hasMissedSchedule": false,
      "missedDaysCount": 0
    },
    "reflection": {
      "id": "ref-1234567-1234-5678-90ab-cdef12345678",
      "scheduleId": "s1234567-1234-5678-90ab-cdef12345678",
      "feelingEmoji": "🤲",
      "feelingLabel": "Tenang & Bersyukur",
      "encryptedContent": "U2FsdGVkX1+vupppZksvRf5pq5g5XjFRIipRkw++0019uqYsXIPL...",
      "encryptionIv": "dGVzdC1pdi12YWx1ZQ==",
      "createdAt": "2026-09-06T12:30:00Z"
    },
    "milestone": {
      "newlyUnlocked": ["juz_1", "activity_1"],
      "juzCompleted": 1,
      "schedulesCompleted": 1,
      "khatamCount": 0,
      "longestStreakDays": 10
    }
  }
}
```

`milestone.newlyUnlocked` memuat trofi yang baru terbuka karena penyelesaian jadwal ini. Replay `requestId` mengembalikan array kosong. `juz_*`, `activity_*`, dan `khatam_*` dievaluasi di sini; `khatam_*` hanya terbuka saat plan mencapai khatam penuh.

---

### 3.13 Pause Plan (Mode Jeda)

- **Endpoint:** `POST /api/v1/tracker/khatam/plans/:id/pause`
- **Description:** Menjeda rencana sampai tanggal tertentu. Jeda **bukan status baru**: status rencana tetap `active`, sehingga aturan satu rencana aktif tidak berubah dan pengguna tidak dapat membuat rencana kedua. Riwayat bacaan, jadwal lampau, catatan, dan refleksi tidak tersentuh. Target tanggal belum bergeser pada langkah ini — pergeseran diterapkan saat resume (§3.14), dan response ini memuat proyeksinya agar pengguna tahu di muka. Plan yang belum dimulai (`plan.status == "upcoming"`, lihat **Catatan status plan** di §3.2) **tidak dapat dijeda** — jeda mensyaratkan plan yang sudah berjalan (`active`).

**Request Body:**

```json
{
  "endDate": "2026-09-20",
  "reasonCode": "sick",
  "reasonNote": "demam tiga hari",
  "requestId": "req-pause-123"
}
```

- `requestId` **opsional**. Bila tidak dikirim, server menurunkan kunci idempotency dari isi permintaan (rencana, `endDate`, `reasonCode`, `reasonNote`), sehingga pengiriman ulang yang identik — double-tap atau retry setelah response hilang — tidak menghasilkan jeda kedua dan tidak memakan kuota. Bila dikirim, nilainya yang dipakai.
- `reasonCode` dan `reasonNote` **opsional**. Jeda tetap sah tanpa alasan.
- `reasonCode` bernilai salah satu dari `sick`, `travel`, `work`, `menstruation`, `family`, `rest`, `other` (satu nilai per chip di aplikasi; `postpartum` juga diterima untuk chip nifas yang belum dipakai). Nilai lain ditolak.
- `reasonNote` maksimal 280 karakter, boleh dikosongkan. Tanpa `reasonCode`, `reasonNote` ditolak.

**Aturan validasi:**

| Aturan                       | Gratis           | Pro                     |
| ---------------------------- | ---------------- | ----------------------- |
| `endDate` wajib diisi        | ya               | ya                      |
| Panjang satu jeda (inklusif) | maksimal 5 hari  | tanpa batas (unmetered) |
| Jumlah jeda per rencana      | maksimal 2 kali  | tanpa batas (unmetered) |
| Total pergeseran target      | maksimal 10 hari | tanpa batas (unmetered) |

- Angka batas ini **tidak di-hardcode klien**. Klien membacanya dari `GET /api/v1/me/entitlements` → `limits` (§9.1.1) dan memakainya sebagai batas UX di sheet jeda. Sumber kebenaran di server tetap `pkg/entitlement/limits.go`.
- Mengirim `pause` saat rencana sedang dijeda berarti **memperpanjang** jeda. Perpanjangan dihitung sebagai jeda baru, sehingga batas di atas tetap berlaku, dan rentangnya bersambung dengan jeda sebelumnya.
- Pesan penolakan menyebut batas yang dilampaui dan nilainya, bukan sekadar "tidak diizinkan".

**Response `200 OK`:**

```json
{
  "code": "200",
  "message": "Success pause the plan",
  "data": {
    "plan": {
      "id": "f8c3b2a1-1234-5678-90ab-cdef12345678",
      "name": "Khatam Ramadhan",
      "startDate": "2026-09-06T00:00:00Z",
      "targetDate": "2026-10-06T00:00:00Z",
      "status": "active",
      "isPaused": true,
      "pausedUntil": "2026-09-20T00:00:00Z",
      "pauses": [
        {
          "sequence": 1,
          "startDate": "2026-09-18T00:00:00Z",
          "endDate": "2026-09-20T00:00:00Z",
          "shiftDays": 3,
          "reasonCode": "sick",
          "reasonNote": "demam tiga hari"
        }
      ]
    },
    "projection": {
      "projectedTargetDate": "2026-10-09T00:00:00Z",
      "shiftDays": 3
    }
  }
}
```

**Error:**

| HTTP  | Code                         | Kapan                                                                  |
| ----- | ---------------------------- | ---------------------------------------------------------------------- |
| `400` | `PAUSE_END_DATE_REQUIRED`    | `endDate` kosong atau formatnya bukan `YYYY-MM-DD`                     |
| `400` | `INVALID_REQUEST`            | `endDate` sebelum hari ini                                             |
| `400` | `PAUSE_REASON_INVALID`       | `reasonCode` tidak dikenal, atau `reasonNote` diisi tanpa `reasonCode` |
| `400` | `PAUSE_REASON_NOTE_TOO_LONG` | `reasonNote` melampaui 280 karakter                                    |
| `404` | `KHATAM_PLAN_NOT_FOUND`      | Rencana tidak ada atau bukan milik pengguna                            |
| `409` | `KHATAM_PLAN_NOT_ACTIVE`     | Rencana sudah `completed`/`cancelled`                                  |
| `422` | `PAUSE_DURATION_EXCEEDED`    | Panjang jeda melampaui batas paket                                     |
| `422` | `PAUSE_COUNT_EXCEEDED`       | Jumlah jeda per rencana melampaui batas paket                          |
| `422` | `PAUSE_TOTAL_SHIFT_EXCEEDED` | Total pergeseran target melampaui batas paket                          |

### 3.14 Resume Plan

- **Endpoint:** `POST /api/v1/tracker/khatam/plans/:id/resume`
- **Description:** Mengakhiri jeda dan menyusun ulang jadwal dari **posisi bacaan terakhir yang benar-benar terekam**, bukan dari posisi yang seharusnya menurut jadwal. Target tanggal bergeser sebesar lama jeda aktual: resume lebih awal dari `endDate` menghasilkan pergeseran yang lebih pendek. Baris jadwal di dalam rentang jeda yang belum tersentuh pengguna dihapus sebagai bagian dari penyusunan ulang; baris yang sudah `completed`, punya sesi bacaan, atau punya refleksi tetap tersimpan.

**Request Body:**

```json
{
  "requestId": "req-resume-123"
}
```

**Response `200 OK`:**

```json
{
  "code": "200",
  "message": "Success resume the plan",
  "data": {
    "plan": {
      "id": "f8c3b2a1-1234-5678-90ab-cdef12345678",
      "name": "Khatam Ramadhan",
      "startDate": "2026-09-06T00:00:00Z",
      "targetDate": "2026-10-09T00:00:00Z",
      "status": "active",
      "isPaused": false,
      "pausedUntil": null,
      "pauses": [
        {
          "sequence": 1,
          "startDate": "2026-09-18T00:00:00Z",
          "endDate": "2026-09-20T00:00:00Z",
          "shiftDays": 3,
          "reasonCode": "sick",
          "reasonNote": "demam tiga hari"
        }
      ]
    },
    "shift": {
      "oldTargetDate": "2026-10-06T00:00:00Z",
      "newTargetDate": "2026-10-09T00:00:00Z",
      "shiftDays": 3,
      "resumedFrom": {
        "page": 42,
        "surah": 2,
        "verse": 255,
        "juz": 3,
        "surahNameId": "Al-Baqarah",
        "surahNameArabic": "البقرة"
      }
    },
    "schedules": []
  }
}
```

_(Catatan: `schedules` berisi deretan jadwal baru dari hari resume sampai `targetDate`, dengan bentuk elemen yang sama seperti §3.2.)_

**Error:**

| HTTP  | Code                     | Kapan                                       |
| ----- | ------------------------ | ------------------------------------------- |
| `404` | `KHATAM_PLAN_NOT_FOUND`  | Rencana tidak ada atau bukan milik pengguna |
| `409` | `PLAN_NOT_PAUSED`        | Rencana tidak sedang dijeda                 |
| `409` | `KHATAM_PLAN_NOT_ACTIVE` | Rencana sudah `completed`/`cancelled`       |

### 3.15 List Completed Khatam Archives

- **Endpoint:** `GET /api/v1/tracker/khatam/plans?status=completed`
- **Auth:** API Security Headers + Bearer Token.
- **Description:** Daftar ringkasan dasar seluruh plan completed milik pengguna. Gratis tanpa batas jumlah maupun usia. Plan active/cancelled tidak pernah muncul.
- **Query Parameters:** `status` wajib bernilai `completed`; `page` opsional (default `1`, minimum `1`); `limit` opsional (default `10`, maksimum `50`).

**Response `200 OK`:** `data` langsung berupa array dan memakai pagination standar.

```json
{
  "code": "200",
  "message": "success",
  "data": [
    {
      "planId": "f8c3b2a1-1234-5678-90ab-cdef12345678",
      "title": "Khatam Ramadhan",
      "startPosition": {
        "page": 1,
        "surah": 1,
        "verse": 1,
        "juz": 1,
        "surahNameId": "Al-Fatihah",
        "surahNameArabic": "الفاتحة"
      },
      "startSource": "manual",
      "startDate": "2026-09-06",
      "completedAt": "2026-10-06T12:30:00Z",
      "totalDays": 30,
      "totalReading": {
        "seconds": 45000,
        "minutes": 750,
        "hours": 12.5
      },
      "pagesRead": 604,
      "startingSurah": {
        "number": 1,
        "name": "Al-Fatihah"
      },
      "adjustmentCount": null
    }
  ],
  "pagination": {
    "page": 1,
    "limit": 10,
    "totalItems": 1,
    "totalPages": 1,
    "hasNextPage": false
  }
}
```

`pagesRead` adalah jumlah halaman mushaf unik yang disentuh sesi plan; pembacaan ulang halaman tidak dihitung lagi. `adjustmentCount` bernilai `null` jika riwayat plan berasal dari sebelum penghitung tersedia dan jumlahnya tidak dapat diketahui; plan baru mulai dari `0`. List kosong mengembalikan `"data": []`.

**Error:** `400 INVALID_REQUEST` bila parameter pagination/status tidak valid; `401 UNAUTHORIZED` untuk autentikasi tidak sah.

### 3.16 Get Completed Khatam Archive

- **Endpoint:** `GET /api/v1/tracker/khatam/plans/:id/archive`
- **Auth:** API Security Headers + Bearer Token.
- **Description:** Ringkasan lengkap satu plan completed milik pengguna: ringkasan archive, history bacaan per hari (beserta sesi dan reflection-nya), distribusi waktu per window sholat, dan total agregat. Gratis.

**Response `200 OK`:**

```json
{
  "code": "200",
  "message": "success",
  "data": {
    "archive": {
      "planId": "f8c3b2a1-1234-5678-90ab-cdef12345678",
      "title": "Khatam Ramadhan",
      "startPosition": {
        "page": 1,
        "surah": 1,
        "verse": 1,
        "juz": 1,
        "surahNameId": "Al-Fatihah",
        "surahNameArabic": "الفاتحة"
      },
      "startSource": "manual",
      "startDate": "2026-09-06",
      "completedAt": "2026-10-06T12:30:00Z",
      "totalDays": 30,
      "totalReading": {
        "seconds": 45000,
        "minutes": 750,
        "hours": 12.5
      },
      "pagesRead": 604,
      "startingSurah": { "number": 1, "name": "Al-Fatihah" },
      "adjustmentCount": null
    },
    "readingHistory": {
      "days": [
        {
          "scheduleId": "s1234567-1234-5678-90ab-cdef12345678",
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
            "page": 21,
            "surah": 2,
            "verse": 141,
            "juz": 1,
            "surahNameId": "Al-Baqarah",
            "surahNameArabic": "البقرة"
          },
          "status": "completed",
          "reflection": {
            "id": "r1234567-1234-5678-90ab-cdef12345678",
            "scheduleId": "s1234567-1234-5678-90ab-cdef12345678",
            "planId": "f8c3b2a1-1234-5678-90ab-cdef12345678",
            "userId": "u1234567-1234-5678-90ab-cdef12345678",
            "feelingEmoji": "😊",
            "feelingLabel": "Tenang",
            "encryptedContent": "base64-ciphertext...",
            "encryptionIv": "base64-iv...",
            "createdAt": "2026-09-06T08:45:00Z",
            "updatedAt": "2026-09-06T08:45:00Z"
          },
          "sessions": [
            {
              "sessionId": "ses-1234567-1234-5678-90ab-cdef12345678",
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
              "startedAt": "2026-09-06T08:30:00Z",
              "endedAt": "2026-09-06T08:40:00Z",
              "duration": {
                "seconds": 600,
                "minutes": 10,
                "hours": 0.2
              },
              "prayerWindow": "subuh"
            }
          ]
        },
        {
          "scheduleId": "s2234567-1234-5678-90ab-cdef12345678",
          "dayNumber": 2,
          "scheduledDate": "2026-09-07",
          "startPosition": {
            "page": 22,
            "surah": 2,
            "verse": 142,
            "juz": 2,
            "surahNameId": "Al-Baqarah",
            "surahNameArabic": "البقرة"
          },
          "endPosition": {
            "page": 42,
            "surah": 3,
            "verse": 91,
            "juz": 3,
            "surahNameId": "Ali 'Imran",
            "surahNameArabic": "آل عمران"
          },
          "status": null,
          "sessions": []
        }
      ]
    },
    "prayerDistribution": {
      "subuh": {
        "key": "subuh",
        "label": "Ba'da Subuh",
        "sessions": 12,
        "seconds": 5400,
        "pages": 180,
        "sessionsPct": 40,
        "secondsPct": 38
      },
      "dzuhur": {
        "key": "dzuhur",
        "label": "Dzuhur / Siang",
        "sessions": 8,
        "seconds": 4200,
        "pages": 140,
        "sessionsPct": 26,
        "secondsPct": 29
      },
      "isya": {
        "key": "isya",
        "label": "Isya / Malam",
        "sessions": 10,
        "seconds": 4800,
        "pages": 152,
        "sessionsPct": 33,
        "secondsPct": 33
      }
    },
    "totals": {
      "days": 30,
      "completedDays": 28,
      "missedDays": 2,
      "unrecordedDays": 0,
      "sessions": 30,
      "totalReading": {
        "seconds": 14400,
        "minutes": 240,
        "hours": 4.0
      },
      "pagesRead": 472,
      "reflections": 18,
      "avgSession": {
        "seconds": 480,
        "minutes": 8,
        "hours": 0.1
      },
      "longestSession": {
        "seconds": 1500,
        "minutes": 25,
        "hours": 0.4
      },
      "mostReadWindow": "subuh"
    }
  }
}
```

`days` diurutkan `scheduledDate` lalu `dayNumber`; `sessions` diurutkan `startedAt` lalu waktu pembuatan. Semua schedule yang masih tersimpan untuk plan disertakan, termasuk yang tidak memiliki sesi. `status` hanya mencerminkan nilai persisted (`completed`, `missed`, atau `null`); status turunan `paused` tidak ditambahkan pada arsip historis. `endedAt`, `duration`, `endPosition`, `prayerWindow`, dan `reflection` dapat `null`/kosong bila tidak tercatat.

- `reflection` adalah tadabbur milik **hari** (schedule) dan berada di level `day`, bukan di tiap sesi — reflection unik per hari, jadi muncul sekali per hari. `encryptedContent` dan `encryptionIv` dikirim **apa adanya** (end-to-end terenkripsi); server tidak pernah mendekripsi. Bila tidak ada, field `reflection` dihilangkan (`omitempty`).
- `prayerWindow` pada tiap sesi adalah window sholat saat sesi dimulai (dihitung dari `startedAt` pada timezone pengguna): `subuh`, `dhuha`, `dzuhur`, `ashar`, `maghrib`, `isya`, atau `night`.
- `prayerDistribution` adalah objek ber-key window sholat, hanya memuat window yang benar-benar ada bacaan. `sessionsPct`/`secondsPct` dihitung dari total plan (dibulatkan ke bawah).
- `totals.pagesRead` adalah jumlah halaman sesi (dihitung dari posisi), berbeda dari `archive.pagesRead` yang menghitung halaman unik pada rentang plan. `totals.reflections` menghitung reflection sekali per hari.
- Data dirakit dengan 2 query konstan (header+history, lalu satu query batch reflection), berapa pun jumlah hari/sesi.

- **Error:** `404 KHATAM_ARCHIVE_NOT_FOUND` bila plan tidak ada, bukan milik pengguna, belum completed, atau tidak memiliki waktu completion yang valid. Semua kondisi tersebut menggunakan respons sama.

### 3.17 Export Khatam Archive

- **Endpoint:** `GET /api/v1/tracker/khatam/plans/archive/export`
- **Auth:** API Security Headers + Bearer Token.
- **Description:** Ekspor semua arsip pengguna dalam CSV UTF-8; ekspor tidak dipaginasi. Pro-gated untuk akses data terstruktur.
- **Response `200 OK`:** `Content-Type: text/csv; charset=utf-8`, `Content-Disposition: attachment; filename="qurafy-khatam-archive.csv"`.
- **Kolom CSV berurutan:** `planId,title,startPage,startSurah,startVerse,startJuz,startSource,startDate,completedAt,totalDays,totalReadingSeconds,pagesRead,startingSurahNumber,startingSurahName,adjustmentCount,scheduledDate,dayNumber,scheduleStatus,scheduleStartPage,scheduleStartSurah,scheduleStartVerse,scheduleStartJuz,scheduleEndPage,scheduleEndSurah,scheduleEndVerse,scheduleEndJuz,sessionId,sessionNumber,startedAt,endedAt,sessionStartPage,sessionStartSurah,sessionStartVerse,sessionStartJuz,sessionEndPage,sessionEndSurah,sessionEndVerse,sessionEndJuz,durationSeconds`.
- CSV diratakan: satu row untuk setiap sesi dan metadata plan/schedule diulang pada setiap row. Schedule yang tidak memiliki sesi tetap menghasilkan satu row dengan kolom sesi kosong; arsip tanpa schedule yang tersimpan menghasilkan satu row ringkasan dengan kolom schedule dan sesi kosong.
- `adjustmentCount`, status/posisi akhir nullable, waktu selesai sesi, dan durasi kosong bila nilainya tidak diketahui. Catatan/refleksi pribadi tidak pernah diekspor. Field CSV di-escape sesuai standar; nilai teks yang diawali karakter formula spreadsheet dinetralisasi.
- **Error:**

  | HTTP  | Code                          | Kapan                                                                                                                                      |
  | ----- | ----------------------------- | ------------------------------------------------------------------------------------------------------------------------------------------ |
  | `401` | `UNAUTHORIZED`                | Header keamanan atau access token tidak sah                                                                                                |
  | `422` | `ARCHIVE_EXPORT_PRO_REQUIRED` | Pengguna bukan Pro atau entitlement belum tersedia. List (`GET /plans?status=completed`) dan detail (`GET /plans/:id/archive`) tetap Free. |

### 3.18 Get Pro Khatam Share Summary

- **Endpoint:** `GET /api/v1/tracker/khatam/plans/:id/archive/share`
- **Auth:** API Security Headers + Bearer Token.
- **Description:** Payload ringkasan aman untuk ditampilkan dan dibagikan melalui native share sheet mobile; hanya plan completed milik pengguna dan hanya untuk Pro. Server tidak menghasilkan gambar atau tautan publik.

**Response `200 OK`:**

```json
{
  "code": "200",
  "message": "success",
  "data": {
    "startDate": "2026-09-06",
    "completedAt": "2026-10-06T12:30:00Z",
    "totalDays": 30,
    "totalReading": {
      "seconds": 45000,
      "minutes": 750,
      "hours": 12.5
    },
    "pagesRead": 604,
    "startingSurah": {
      "number": 1,
      "name": "Al-Fatihah"
    }
  }
}
```

Payload tidak memuat nama plan (teks bebas), refleksi, catatan tadabbur, alasan jeda, atau data bebas lain. Daftar dan detail arsip tetap gratis tanpa pemeriksaan tier; hanya ekspor CSV (`§3.17`) dan share summary ini yang Pro-gated.

**Error:** `404 KHATAM_ARCHIVE_NOT_FOUND` untuk plan tidak ditemukan/bukan milik pengguna/belum completed/tanggal completion tidak valid; `422 ARCHIVE_SHARE_PRO_REQUIRED` bila tier bukan Pro atau entitlement belum tersedia.

---

### 3.19 Get Schedule Share Summary (Personal)

- **Endpoint:** `GET /api/v1/tracker/khatam/schedules/:id/share`
- **Auth:** API Security Headers + Bearer Token.
- **Description:** Payload satu jadwal untuk share card: konteks jadwal + ringkasan sesinya. Hanya jadwal milik pemanggil. Tidak memuat refleksi, catatan tadabbur, atau daftar sesi mentah. Nama plan ikut dikirim sebagai `planName`; `null` bila plan tidak diberi nama. Tidak di-gate Pro; gating gaya kartu (`share_card_styles`) dilakukan klien dari entitlements.

**Response `200 OK`:**

```json
{
  "code": "200",
  "message": "success",
  "data": {
    "scheduleId": "uuid-jadwal",
    "planId": "uuid-plan",
    "planName": "Khatam Ramadhan",
    "dayNumber": 12,
    "scheduledDate": "2026-10-12T00:00:00Z",
    "startPosition": {
      "page": 22,
      "surah": 2,
      "verse": 1,
      "juz": 1,
      "surahNameId": "Al-Baqarah",
      "surahNameArabic": "البقرة"
    },
    "endPosition": {
      "page": 23,
      "surah": 2,
      "verse": 20,
      "juz": 1,
      "surahNameId": "Al-Baqarah",
      "surahNameArabic": "البقرة"
    },
    "verseCount": 20,
    "status": "completed",
    "isPaused": false,
    "sessionSummary": {
      "sessionCount": 2,
      "totalDuration": { "seconds": 900, "minutes": 15, "hours": 0.3 },
      "lastReadPosition": {
        "page": 23,
        "surah": 2,
        "verse": 20,
        "juz": 1,
        "surahNameId": "Al-Baqarah",
        "surahNameArabic": "البقرة"
      },
      "resumePosition": {
        "page": 23,
        "surah": 2,
        "verse": 21,
        "juz": 1,
        "surahNameId": "Al-Baqarah",
        "surahNameArabic": "البقرة"
      }
    }
  }
}
```

- `status`: `completed` / `missed`, atau `null` bila jadwal belum dievaluasi (mis. hari mendatang).
- `sessionSummary`: `null` bila belum ada sesi.
- `resumePosition`: `null` bila bacaan sudah sampai ayat terakhir.

**Error:** `401 UNAUTHORIZED`; `404 KHATAM_SCHEDULE_NOT_FOUND` untuk jadwal tidak ditemukan/bukan milik pemanggil.

---

### 3.20 Khatam Bareng / Group Khatam (`/api/v1/khatam/groups`)

Fitur **khatam berkelompok (estafet)** — satu kelompok, satu mushaf dibagi per porsi giliran. Spesifikasi produk & business rule lengkap: `docs/features/khatam-group.md`; bagian ini adalah **wire shape yang pasti** untuk implementasi mobile.

**Berlaku untuk semua endpoint di bawah ini:**

- **Auth:** API Security Headers + `Authorization: Bearer <accessToken>`.
- **Header `X-Timezone`:** opsional tapi dianjurkan — menentukan batas hari kalender untuk status porsi (`scheduled`/`taken`/`done`/`missed`) dan label `date`/`timeRange`. **Batas hari inilah tenggat mengikat** porsi (selesai sebelum `23:59:59` hari itu); `timeRange` hanyalah perkiraan (§3.20.0 `RelaySlot`). Fallback `Asia/Jakarta` (§0).
- **Envelope:** `{"code","message","data"}` (camelCase). Error mengikuti §0.
- **Mode:** hanya `"estafet"` di v1. Mode `"bersama"` ditunda → kirim `422 GROUP_MODE_UNSUPPORTED`.
- **Satu pengguna = satu grup aktif.** `/groups/me` karena itu satu objek atau `null`, bukan daftar.
- **Reservasi path:** literal `me`, `history`, `join`, `user-search`, `invitations` didaftarkan sebelum `/{groupId}`; klien **tidak perlu** URL-encode khusus untuk keduanya.

**Daftar endpoint:**

| Method   | Path                                           | Auth tambahan     | Sukses              | Detail                                                                                      |
| -------- | ---------------------------------------------- | ----------------- | ------------------- | ------------------------------------------------------------------------------------------- |
| `GET`    | `/groups/me`                                   | Bearer            | `200`               | [§3.20.1](#3201-get-groupsme--grup-milikku)                                                 |
| `POST`   | `/groups`                                      | Bearer (host)     | `201`               | [§3.20.2](#3202-post-groups--buat-grup)                                                     |
| `GET`    | `/groups/{groupId}`                            | anggota           | `200`               | [§3.20.3](#3203-get-groupsgroupid--detail-grup)                                             |
| `GET`    | `/groups/{groupId}/relay-slots`                | anggota           | `200` (berpaginasi) | [§3.20.4](#3204-get-groupsgroupidrelay-slots--papan-giliran-penuh-berpaginasi)              |
| `POST`   | `/groups/{groupId}/start`                      | host              | `200`               | [§3.20.5](#3205-post-groupsgroupidstart--mulai-grup-host-dari-lobby)                        |
| `POST`   | `/groups/{groupId}/relay-slots/{slotId}/take`  | anggota           | `200`               | [§3.20.6](#3206-post-groupsgroupidrelay-slotsslotidtake--ambil-porsi)                       |
| `POST`   | `/groups/{groupId}/relay-slots/regenerate`     | host              | `200`               | [§3.20.6b](#3206b-post-groupsgroupidrelay-slotsregenerate--bangun-ulang-papan-giliran-host) |
| `GET`    | `/groups/{groupId}/relay-slots/{slotId}/share` | anggota           | `200`               | [§3.20.23](#32023-get-groupsgroupidrelay-slotsslotidshare--share-summary-satu-porsi)        |
| `GET`    | `/groups/{groupId}/invite`                     | host              | `200`               | [§3.20.7](#3207-kelola-undangan-host)                                                       |
| `POST`   | `/groups/{groupId}/invite/close`               | host              | `200`               | [§3.20.7](#3207-kelola-undangan-host)                                                       |
| `POST`   | `/groups/{groupId}/invite/reopen`              | host              | `200`               | [§3.20.7](#3207-kelola-undangan-host)                                                       |
| `POST`   | `/groups/join`                                 | Bearer            | `200`               | [§3.20.8](#3208-post-groupsjoin--gabung-via-kodetautan)                                     |
| `PATCH`  | `/groups/{groupId}`                            | host              | `200`               | [§3.20.9](#3209-patch-groupsgroupid--pengaturan-grup-host)                                  |
| `PUT`    | `/groups/{groupId}/privacy`                    | anggota (diri)    | `200`               | [§3.20.10](#32010-put-groupsgroupidprivacy--privasi-consent)                                |
| `DELETE` | `/groups/{groupId}/membership`                 | anggota           | `204`               | [§3.20.11](#32011-delete-groupsgroupidmembership--keluar-grup)                              |
| `DELETE` | `/groups/{groupId}?confirm=true`               | host              | `204`               | [§3.20.17](#32017-delete-groupsgroupid--hapus-grup-permanen-hard-delete)                    |
| `POST`   | `/groups/{groupId}/restore`                    | anggota           | `200`               | [§3.20.12](#32012-post-groupsgroupidrestore--pulihkan-grup-arsip)                           |
| `GET`    | `/groups/user-search?q=&excludeIds=`           | Bearer            | `200`               | [§3.20.13](#32013-get-groupsuser-search--cari-pengguna-undang-manual)                       |
| `GET`    | `/groups/invitations`                          | Bearer            | `200`               | [§3.20.19](#32019-undangan-pending-diundang--terimatolak)                                   |
| `POST`   | `/groups/{groupId}/invitations/accept`         | Bearer (diundang) | `200`               | [§3.20.19](#32019-undangan-pending-diundang--terimatolak)                                   |
| `POST`   | `/groups/{groupId}/invitations/reject`         | Bearer (diundang) | `204`               | [§3.20.19](#32019-undangan-pending-diundang--terimatolak)                                   |
| `GET`    | `/groups/{groupId}/analytics`                  | anggota           | `200`               | [§3.20.14](#32014-get-groupsgroupidanalytics--analitik-grup)                                |
| `GET`    | `/groups/{groupId}/analytics/relay/{userId}`   | anggota           | `200`               | [§3.20.14](#32014-get-groupsgroupidanalytics--analitik-grup)                                |
| `GET`    | `/groups/history`                              | Bearer            | `200`               | [§3.20.15](#32015-get-groupshistory--riwayat-grup-daftar)                                   |
| `GET`    | `/groups/history/{groupId}`                    | peserta grup      | `200`               | [§3.20.16](#32016-get-groupshistorygroupid--detail-riwayat-grup)                            |

> Kode error semua endpoint ini: [§3.20.18 Error register](#32018-error-register-khatam-bareng).

---

### 3.20.0 Model data (kamus field)

Model Dart UI mobile **dipetakan 1:1** ke objek di bawah (nama field sama, camelCase).

#### `Group`

```json
{
  "id": "grp-estafet-1",
  "name": "Khatam Keluarga",
  "mode": "estafet",
  "startDate": "2026-09-12",
  "targetDate": "2026-10-06",
  "readingRangeStart": {
    "page": 561,
    "surah": 67,
    "verse": 1,
    "juz": 29,
    "surahNameId": "Al-Mulk",
    "surahNameArabic": "الملك"
  },
  "memberCount": 5,
  "collectiveProgressPercent": 42,
  "status": "active",
  "isArchived": false,
  "isHost": true,
  "isStarted": true,
  "isStartLocked": false,
  "members": [
    {
      "id": "m-1",
      "name": "Kamu",
      "image": "https://lh3.googleusercontent.com/a/abc",
      "isHost": true,
      "isMe": true,
      "membershipStatus": "active",
      "hasConsent": true,
      "progressPercent": 46
    },
    {
      "id": "m-3",
      "name": "Fajar",
      "image": null,
      "isHost": false,
      "isMe": false,
      "membershipStatus": "active",
      "hasConsent": true,
      "progressPercent": 30
    },
    {
      "id": "m-7",
      "name": "Salma",
      "image": "https://lh3.googleusercontent.com/a/xyz",
      "isHost": false,
      "isMe": false,
      "membershipStatus": "pending",
      "hasConsent": true,
      "progressPercent": null
    }
  ]
}
```

| Field                       | Tipe                  | Nullable           | Catatan                                                                                                                                                                                                             |
| --------------------------- | --------------------- | ------------------ | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `id`                        | string                | tidak              | ID grup.                                                                                                                                                                                                            |
| `name`                      | string                | tidak              | Muncul di notifikasi & layar kunci.                                                                                                                                                                                 |
| `mode`                      | string                | tidak              | Terkunci setelah dibuat. v1 hanya `"estafet"`.                                                                                                                                                                      |
| `startDate`                 | string (`YYYY-MM-DD`) | tidak              | Hari grup dijadwalkan mulai (TZ host). Bila masih di depan → grup belum berjalan & terkunci.                                                                                                                        |
| `targetDate`                | string (`YYYY-MM-DD`) | tidak              | Sisa hari dihitung klien.                                                                                                                                                                                           |
| `readingRangeStart`         | `VersePosition`       | tidak              | Titik **mulai** bacaan grup. Seluruh ayat dari sini sampai 114:6 dibagi ke porsi estafet. `1:1` = seluruh mushaf. Berbeda dari `rangeStart` di analitik grup (tanggal).                                             |
| `memberCount`               | int                   | tidak              | Jumlah anggota **AKTIF** (angka, bukan panjang array). **Undangan `pending` tidak dihitung.**                                                                                                                       |
| `collectiveProgressPercent` | int (0–100)           | tidak              | Progres **kolektif**, bukan angka pribadi.                                                                                                                                                                          |
| `status`                    | string                | tidak              | Status siklus hidup: `"active"` (berjalan/lobby) \| `"completed"` (semua porsi tuntas) \| `"archived"` (arsip).                                                                                                     |
| `isArchived`                | bool                  | tidak              | `true` = grup kosong setelah seluruh anggotanya keluar. Tetap dikirim; `status` yang membedakan selesai dari berjalan.                                                                                              |
| `isHost`                    | bool                  | tidak              | Pemanggil adalah host grup ini.                                                                                                                                                                                     |
| `isStarted`                 | bool                  | tidak              | `false` = masih ruang tunggu (lobby); porsi/progres belum jalan.                                                                                                                                                    |
| `isStartLocked`             | bool                  | tidak              | `true` = grup **dijadwalkan** (`startDate` di masa depan sejak dibuat) dan belum berjalan. Host **tidak boleh** memulai manual kecuali mengirim `startNow:true` (§3.20.5). Bawaan `false`.                          |
| `members`                   | array `GroupMember`   | tidak (boleh `[]`) | Daftar anggota **+ undangan pending**. **Penuh** di `/groups/me`, `/groups/{id}`, `/groups/history/{id}`; **cuplikan (maks 5)** di kartu ringkas `GroupArchiveSummary` (§3.20.15). Pakai `memberCount` untuk total. |

> **`startDate` vs `isStarted`:** `startDate` adalah **jadwal** mulai yang dipilih host saat membuat grup.
>
> - **Berjadwal** (`startDate` di masa depan sejak dibuat → `isStartLocked:true`, `isStarted:false`): grup menunggu dan **mulai otomatis** saat tanggalnya tiba (dicek malas lewat `/groups/me` atau `/groups/{id}`). Host boleh membatalkan jadwal lebih awal lewat `startNow:true` (§3.20.5).
> - **Mulai hari ini** (`startDate` = hari ini atau tak dipilih → `isStartLocked:false`): grup **tidak pernah** mulai otomatis; host menekan Start kapan saja.
> - Grup berjadwal **yang tanggalnya sudah tiba tapi masih ada anggota pending** tetap `isStartLocked:true` & tidak jalan — host harus memutuskan (tunggu ACC, atau `force:true`).

> **`members` vs `memberCount`:** `members` boleh **lebih pendek** dari `memberCount` — pada kartu ringkas (`GroupArchiveSummary`) hanya 5 pertama untuk tumpukan avatar. Jangan simpulkan jumlah anggota dari `len(members)`; pakai `memberCount`. Untuk roster lengkap, ambil dari `/groups/me`, `/groups/{id}`, atau `/groups/history/{id}`.
>
> **Anggota `pending`** (diundang manual oleh host, belum menekan Terima) tetap tampil di roster dengan `membershipStatus:"pending"`, tetapi **tidak dihitung** di `memberCount` dan `progressPercent`-nya selalu `null`. Roster riwayat (`/groups/history/{id}`) tidak menyertakan pending (belum pernah jadi peserta).

#### `GroupMember`

```json
{
  "id": "m-1",
  "name": "Kamu",
  "image": "https://lh3.googleusercontent.com/a/abc",
  "isHost": true,
  "isMe": true,
  "membershipStatus": "active",
  "hasConsent": true,
  "progressPercent": 46
}
```

| Field              | Tipe        | Nullable | Catatan                                                                                                                                                                                            |
| ------------------ | ----------- | -------- | -------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `id`               | string      | tidak    | ID pengguna.                                                                                                                                                                                       |
| `name`             | string      | tidak    | Nama tampil.                                                                                                                                                                                       |
| `image`            | string      | **ya**   | URL foto profil (mis. foto akun Google). `null` bila pengguna belum punya foto — klien menampilkan avatar inisial. Bukan URL yang di-host layanan ini; langsung pakai di widget gambar.            |
| `isHost`           | bool        | tidak    | Host grup.                                                                                                                                                                                         |
| `isMe`             | bool        | tidak    | Anggota ini pemanggil — dipakai klien untuk "giliranmu".                                                                                                                                           |
| `membershipStatus` | string      | tidak    | `"active"` (anggota penuh) atau `"pending"` (diundang, belum Terima). Tampil di roster host; `pending` tanpa progres.                                                                              |
| `hasConsent`       | bool        | tidak    | Visibilitas progres ke anggota lain. **Bawaan `true` (terlihat)**; anggota dapat menyembunyikan lewat Setelan Privasi setelah bergabung. Dilaporkan apa adanya, termasuk ke host.                  |
| `progressPercent`  | int (0–100) | **ya**   | **Bermakna bila `hasConsent:true` ATAU pemanggil host ATAU baris milik pemanggil sendiri (`isMe:true`).** Bila `false`, bukan host, dan bukan diri sendiri → server kirim `null` — **jangan `0`**. |

> Aturan klien **non-host**: `visibleProgress = (hasConsent || isMe) ? progressPercent : null`; UI menampilkan **"Tersembunyi"** saat `null`. Baris `isMe:true` tak pernah `null` untuk dirinya sendiri — server selalu mengirim progres anggota itu sendiri, apa pun pilihan privasinya. (Host menerima seluruh angka apa pun `hasConsent`-nya.)
>
> **Aturan host:** pemanggil host selalu menerima `progressPercent` seluruh anggota (walau `hasConsent:false`). `hasConsent` tetap `false`; host boleh menampilkan angkanya tanpa label "tersembunyi".
>
> **Definisi `progressPercent`:** porsi yang sudah `done` ÷ total porsi yang **sedang/pernah dipegang** anggota itu (dibulatkan ke bawah), sama persis dengan `portionsDone`/`portionsTaken` di `GET /groups/{groupId}/analytics`. Anggota yang **belum pernah memegang porsi** → `null` (bukan `0`); `0` hanya muncul bila ia punya porsi tetapi belum menuntaskan satu pun.

#### `RelaySlot` (mode Estafet)

```json
{
  "id": "slot-3",
  "dayNumber": 2,
  "date": "2026-09-13",
  "timeRange": "05:00 – 14:00",
  "verseRange": "Al-Baqarah 41 – 60",
  "start": {
    "page": 5,
    "surah": 2,
    "verse": 41,
    "juz": 1,
    "surahNameId": "Al-Baqarah",
    "surahNameArabic": "البقرة"
  },
  "end": {
    "page": 7,
    "surah": 2,
    "verse": 60,
    "juz": 1,
    "surahNameId": "Al-Baqarah",
    "surahNameArabic": "البقرة"
  },
  "verseCount": 20,
  "status": "taken",
  "member": {
    "id": "u-3",
    "name": "Kamu",
    "image": "https://cdn.example/u-3.png"
  },
  "isMe": true,
  "isOpenForRelay": false,
  "isOverdue": false,
  "resumeFrom": {
    "page": 7,
    "surah": 2,
    "verse": 41,
    "juz": 1,
    "surahNameId": "Al-Baqarah",
    "surahNameArabic": "البقرة"
  }
}
```

> Di contoh ini porsi milik pemanggil (`isMe:true`) dan ia baru membaca s.d. ayat 40, jadi
> `resumeFrom` menunjuk ayat 41. Porsi orang lain akan bernilai `null`.

| Field            | Tipe                                                 | Nullable | Catatan                                                                                                                                                                                                                                                                                                                       |
| ---------------- | ---------------------------------------------------- | -------- | ----------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `id`             | string                                               | tidak    |                                                                                                                                                                                                                                                                                                                               |
| `dayNumber`      | int                                                  | tidak    | Nomor hari porsi.                                                                                                                                                                                                                                                                                                             |
| `date`           | string (`YYYY-MM-DD`)                                | tidak    | Tanggal giliran porsi. **Ini yang mengikat**: porsi harus selesai sebelum `23:59:59` pada tanggal ini (TZ host).                                                                                                                                                                                                              |
| `timeRange`      | string                                               | tidak    | **Perkiraan** rentang jam giliran, mis. `"05:00 – 14:00"`. **Bukan** jadwal mengikat — pemegang bebas membaca kapan saja sepanjang `date`. Lihat catatan di bawah.                                                                                                                                                            |
| `verseRange`     | string                                               | tidak    | Label siap tampil, mis. `"Al-Baqarah 21 – 141"`.                                                                                                                                                                                                                                                                              |
| `start`          | object `VersePosition`                               | **ya**   | `null` bila data terstruktur tak tersedia — kartu jatuh ke `verseRange`.                                                                                                                                                                                                                                                      |
| `end`            | object `VersePosition`                               | ya       | `null` mengikuti aturan `start`.                                                                                                                                                                                                                                                                                              |
| `verseCount`     | int                                                  | ya       | Jumlah ayat porsi.                                                                                                                                                                                                                                                                                                            |
| `status`         | `"scheduled"` \| `"taken"` \| `"done"` \| `"missed"` | tidak    | `scheduled` **termasuk porsi hari ini yang gilirannya berjalan**; `taken` = sudah diambil/dibaca. Lihat **semantik status** di bawah. `missed` netral (bukan penilaian).                                                                                                                                                      |
| `member`         | object `RelaySlotMember`                             | **ya**   | Identitas pemegang — **satu-satunya tempat nama pemegang dibawa**: `{ id, name, image }`. Terisi begitu porsi punya pemegang, untuk **siapa pun** yang memandang (host maupun anggota biasa); `null` **hanya** saat porsi belum dipegang. Papan giliran tidak menegakkan consent privasi progres.                             |
| `isMe`           | bool                                                 | tidak    | **`true` bila porsi ini milik pemanggil.** **Klien WAJIB memakai `isMe` untuk "giliranmu"** — jangan menyimpulkan dari `status`. Bawaan `false`.                                                                                                                                                                              |
| `isOpenForRelay` | bool                                                 | tidak    | Porsi terbuka untuk diambil → UI menampilkan tombol "Ambil". **Selalu `false`** untuk porsi `done` dan untuk porsi milik pemanggil sendiri (`isMe:true`) — "membantu diri sendiri" tak masuk akal. Anggota lain tetap melihat `true` untuk porsi lewat tenggat milik orang lain. Bawaan `false`.                              |
| `isOverdue`      | bool                                                 | tidak    | Porsi sudah **lewat hari gilirannya** (`date < hari ini`, TZ host) dan belum tuntas. Porsi seperti ini **tetap milik pemegangnya** (`isMe` bisa `true`) **sekaligus** terbuka untuk diambil orang lain (`isOpenForRelay:true` bagi orang lain, `false` bagi pemiliknya sendiri). UI menandai "Lewat tenggat". Bawaan `false`. |
| `resumeFrom`     | object `VersePosition`                               | **ya**   | **Ayat berikutnya yang harus dibaca** (ujung sesi terjauh + 1) — pakai ini untuk melanjutkan sesi. **Hanya terisi bila `isMe:true`** dan porsi masih `scheduled`/`taken`/`missed`; `null` untuk porsi orang lain, porsi yang belum pernah dibaca, dan porsi `done`.                                                           |

> ### ⚠️ Semantik `status` — jangan pakai untuk "giliranmu"
>
> | Status      | Arti                                                                                | Kapan                                      |
> | ----------- | ----------------------------------------------------------------------------------- | ------------------------------------------ |
> | `scheduled` | Porsi menunggu dibaca. **Termasuk porsi HARI INI yang gilirannya sedang berjalan.** | Selama belum diambil & belum lewat tenggat |
> | `taken`     | **Sudah diambil/dibaca** oleh pemegangnya                                           | Setelah aksi "Ambil"/"Mulai baca"          |
> | `done`      | Selesai                                                                             | Setelah pemegang menandai selesai          |
> | `missed`    | Lewat tenggat                                                                       | Setelah `date < hari ini`                  |
>
> **Kesalahan umum:** menganggap `taken` = "giliranku sekarang" lalu menyembunyikan `scheduled`. Akibatnya **porsi hari ini tidak muncul** padahal itu justru bagian pemanggil yang harus dibaca. **Gunakan `isMe`**, bukan `status`, untuk menentukan "giliranmu". Porsi `scheduled` hari ini **wajib ditampilkan** dengan tombol "Mulai baca".

Papan **selalu urut waktu** (hari → jam).

> ### 🔖 `resumeFrom` — melanjutkan sesi yang belum tuntas
>
> Porsi bisa dibaca **bertahap** (beberapa sesi; lihat §3.20.20). `resumeFrom` memberi tahu
> klien **ayat berikutnya yang belum dibaca**, supaya layar baca bisa langsung membuka
> di posisi yang benar tanpa memaksa pengguna menebak.
>
> | Keadaan                                                                                 | `resumeFrom`                                               |
> | --------------------------------------------------------------------------------------- | ---------------------------------------------------------- |
> | Porsi milik pemanggil (`isMe:true`), sudah ada sesi, masih `scheduled`/`taken`/`missed` | `{ "surah":…, "verse":…, … }` — ujung sesi **terjauh** + 1 |
> | Porsi milik pemanggil, **belum pernah** dibaca                                          | `null`                                                     |
> | Porsi milik pemanggil, sudah `done`                                                     | `null`                                                     |
> | **Porsi orang lain** (`isMe:false`)                                                     | `null` — selalu, walau mereka sudah membaca                |
>
> **Mengapa hanya porsi sendiri:** `resumeFrom` mengungkap _seberapa jauh_ seseorang sudah
> membaca. Papan giliran sendiri hanya membawa _siapa_ memegang porsi, bukan progresnya;
> `resumeFrom` akan membocorkan angka progres yang tetap dijaga consent di endpoint lain
> (analytics, riwayat sesi).
>
> **`resumeFrom` = ujung sesi TERJAUH + 1**, bukan sesi terakhir + 1 — definisi ini sama
> persis dengan aturan kelanjutan yang ditegakkan `POST …/sessions`. Jadi bila klien
> mengirim sesi baru mulai dari `resumeFrom`, server **pasti menerimanya**.
>
> **Tanpa clamp:** bila sesi terakhir melewati `end` porsi, `resumeFrom` tetap dihitung apa
> adanya. Yang menentukan "porsi selesai" tetap `status`, bukan `resumeFrom`.
>
> ⚠️ **Jangan pakai `resumeFrom` untuk "giliranmu"** — gunakan `isMe`. `resumeFrom:null`
> tidak berarti porsi bukan milikmu; bisa saja kamu belum mulai membaca.

> **`timeRange` adalah PERKIRAAN, bukan jadwal mengikat.** Server membagi jendela 05:00–23:00 secara rata ke porsi hari itu hanya untuk memberi _urutan tampilan_ di papan giliran. Pemegang porsi **boleh membaca kapan saja** sepanjang `date`-nya.
>
> **Yang mengikat adalah `date`** (deadline): porsi harus selesai sebelum **`23:59:59` pada `date`** (TZ host). Lewat itu → `status:"missed"` + `isOpenForRelay:true` (siapa pun boleh ambil alih).
>
> **Wajib untuk klien:** jangan pernah memblokir atau memaksa pemegang membaca hanya di dalam `timeRange`. Beri label pada `timeRange` sebagai **perkiraan** (mis. "Perkiraan giliran" / "± 3 jam"), dan tampilkan tenggat sebagai **"Selesai sebelum 24:00 · <tanggal>"**. Menyembunyikan tombol baca di luar `timeRange` adalah bug.

**Arti `isOpenForRelay`:** `true` = porsi **belum ada pemegang** dan boleh diambil siapa pun (server yang menetapkan; pemicunya _belum ada pemegang_, bukan porsi terlewat). Setelah diambil → `status:"taken"`, `member`=pengambil, `isOpenForRelay:false`.

| Keadaan                             | `member`  | `isOpenForRelay` | UI                                              |
| ----------------------------------- | --------- | ---------------- | ----------------------------------------------- |
| **Terbuka** (bisa diambil)          | `null`    | **`true`**       | Zona **"Bagian terbuka"** + tombol **"Ambil"**. |
| **Belum dipegang** (tak bisa ambil) | `null`    | `false`          | Label **"Belum dipegang"**, tanpa tombol.       |
| Ada pemegang                        | identitas | `false`          | Nama pemegang (dari `member.name`).             |

> **Papan giliran tidak menyembunyikan identitas pemegang.** Nama pemegang selalu tampil (host maupun anggota biasa). Gerbang `consent` (setelan privasi anggota) tetap berlaku di **angka progres** — `progressPercent` di roster, `GET /groups/{groupId}/analytics`, dan riwayat sesi — bukan di papan giliran. Jadi `member == null` selalu berarti **"Belum dipegang"**.

#### `RelaySlotMember` (identitas pemegang porsi)

Identitas pemegang satu porsi pada papan giliran — **satu-satunya tempat nama pemegang dibawa**, untuk merender avatar + nama. Hanya memuat apa yang dibutuhkan kartu — bukan status keanggotaan, consent, atau progres (yang tetap di `GroupMember`).

```json
{ "id": "u-3", "name": "Fajar", "image": "https://cdn.example/fajar.png" }
```

| Field   | Tipe           | Nullable | Catatan                                                                                                           |
| ------- | -------------- | -------- | ----------------------------------------------------------------------------------------------------------------- |
| `id`    | string         | tidak    | userID pemegang porsi.                                                                                            |
| `name`  | string         | tidak    | Nama tampil pemegang. Untuk porsi milik pemanggil (`isMe:true`) tanpa nama, server mengirim `"Kamu"`.             |
| `image` | string \| null | **ya**   | URL foto profil; `null` bila pengguna belum punya foto (mis. akun Google tanpa gambar) — klien tampilkan inisial. |

> **Keterlihatan `member`.** Terisi begitu porsi punya pemegang — untuk siapa pun (host maupun anggota biasa); `null` **hanya** saat porsi belum dipegang. Papan giliran tidak menegakkan consent privasi progres. Jadi `member == null` **selalu** berarti "Belum dipegang"; gunakan `isMe` untuk "giliranmu" — jangan menyimpulkan dari `member`.

#### `VersePosition` (posisi surah/ayat)

Dipakai `RelaySlot.start`/`.end` **dan** `MemberReading.start`/`.end` — supaya kartu bisa menampilkan nama surah Latin + Arab, halaman, juz, jumlah ayat **tanpa parsing** `verseRange`.

```json
{
  "page": 5,
  "surah": 2,
  "verse": 41,
  "juz": 1,
  "surahNameId": "Al-Baqarah",
  "surahNameArabic": "البقرة"
}
```

| Field             | Tipe   | Nullable | Catatan                                                                |
| ----------------- | ------ | -------- | ---------------------------------------------------------------------- |
| `surah`           | int    | tidak    | Nomor surah (1–114).                                                   |
| `verse`           | int    | tidak    | Nomor ayat dalam surah itu.                                            |
| `surahNameId`     | string | tidak    | Nama surah Latin, mis. `"Al-Baqarah"`.                                 |
| `surahNameArabic` | string | tidak    | Nama surah Arab, mis. `"البقرة"`. Ditampilkan RTL di tepi kanan baris. |
| `juz`             | int    | ya       | Juz posisi ini.                                                        |
| `page`            | int    | ya       | Halaman mushaf posisi ini.                                             |

> `start.surah != end.surah` menandai rentang menyeberang surah.

> **Perubahan kontrak (internal BE):** entity Dart lama memakai field datar (`startSurah`, `startVerse`, …). Wire shape **wajib** memakai objek `start`/`end`. Backend mengonversi dari kolom DB (`start_surah`, `start_ayah`, …) + lookup `pkg/quran` untuk `surahNameId`/`surahNameArabic`.

#### `GroupAnalytics`

Sumber tunggal layar **Analitik grup** (§3.20.14).

| Field                   | Tipe                       | Nullable           | Catatan                                                                    |
| ----------------------- | -------------------------- | ------------------ | -------------------------------------------------------------------------- |
| `progress`              | array `ProgressPoint`      | tidak (boleh `[]`) | Seri progres **kolektif** harian, urut menaik (mis. 14–30 titik terakhir). |
| `slots`                 | `SlotBreakdown`            | tidak              | Sebaran status porsi saat ini.                                             |
| `contributions`         | array `MemberContribution` | tidak (boleh `[]`) | Kontribusi tiap anggota — **tanpa urutan berarti** (bukan peringkat).      |
| `memberDetails`         | array `MemberDetail`       | tidak (boleh `[]`) | Rincian "siapa membaca apa" per anggota. Urut roster, **bukan** peringkat. |
| `prayerDistribution`    | `PrayerDistribution`       | tidak              | Distribusi durasi baca kolektif per jendela sholat (lihat sub-tabel).      |
| `weeklyActivity`        | `WeeklyActivityGroup`      | tidak              | Aktivitas menit per hari pada pekan lalu (Senin–Minggu).                   |
| `calendar`              | `GroupCalendar`            | tidak              | Consistency calendar bulanan (dipilih `?month=&year=`).                    |
| `currentStreak`         | int                        | tidak              | Rentetan hari ini berturut-turut ada ≥1 porsi tuntas.                      |
| `longestStreak`         | int                        | tidak              | Rentetan terpanjang sepanjang riwayat grup.                                |
| `averagePortionsPerDay` | number (1 desimal)         | tidak              | Rata-rata porsi tuntas per hari. `0` bila belum ada hari berjalan.         |
| `rangeStart`            | string (`YYYY-MM-DD`)      | tidak              | Awal rentang `progress` (label hero).                                      |
| `rangeEnd`              | string (`YYYY-MM-DD`)      | tidak              | Akhir rentang `progress`.                                                  |

- `SlotBreakdown`: `{ done, taken, scheduled, missed, open }` — semua int; total = jumlah kelimanya.
- `ProgressPoint`: `{ date, percent }`.
- `MemberContribution`: `{ member: GroupMember, portionsDone, portionsTaken }`.
- `MemberDetail`: `{ member, readings: MemberReading[], portionsDone, portionsTaken, versesRead }`.
- `MemberReading`: `{ id, verseRange, start: VersePosition|null, end: VersePosition|null, verseCount: int|null, status: done|taken|scheduled|missed, date, timeRange }`.

**`PrayerDistribution`** — distribusi durasi baca kolektif (detik) per jendela sholat:

> **Struktur durasi `{ seconds, minutes, hours }`:** seluruh metrik durasi di
> analitik grup memakai objek `Duration` berisi tiga satuan sekaligus, sehingga
> mobile **tidak perlu menghitung konversi apa pun**. `seconds` = total detik
> (sumber kebenaran), `minutes` = `round(seconds/60)` **tanpa minimum 1 menit**,
> `hours` = `round(minutes/60)` float **1 desimal**. Field lama
> (`totalSeconds`, `totalMinutes`, `totalDurationMinutes`, `durationMinutes`)
> **dihapus**.
>
> Aturan pembulatan yang sama berlaku untuk analitik personal, kalender, dan
> weekly recap. Bacaan di bawah 30 detik menghasilkan `minutes: 0`; klien
> mendeteksi "ada aktivitas" dari `seconds > 0`, bukan dari `minutes`. `hours`
> diturunkan dari `minutes` agar kedua nilai tidak pernah bertentangan.

| Field             | Tipe       | Catatan                                                                                                                                                |
| ----------------- | ---------- | ------------------------------------------------------------------------------------------------------------------------------------------------------ |
| `subuh`           | int        | Detik baca pada jendela Subuh.                                                                                                                         |
| `dhuha`           | int        | Detik baca pada jendela Dhuha.                                                                                                                         |
| `dzuhur`          | int        | Detik baca pada jendela Dzuhur.                                                                                                                        |
| `ashar`           | int        | Detik baca pada jendela Ashar.                                                                                                                         |
| `maghrib`         | int        | Detik baca pada jendela Maghrib.                                                                                                                       |
| `isya`            | int        | Detik baca pada jendela Isya.                                                                                                                          |
| `night`           | int        | Detik baca di luar kelima jendela (malam/tengah malam).                                                                                                |
| `primeTimeWindow` | string     | Label jendela dengan durasi terbanyak (mis. `"subuh"`).                                                                                                |
| `total`           | `Duration` | Durasi kolektif (`{ seconds, minutes, hours }`), memakai aturan pembulatan yang **sama** dengan bar mingguan/calendar, agar "Durasi baca" tak berbeda. |

**`WeeklyActivityGroup`** — aktivitas per hari pada pekan yang dipilih (Senin–Minggu) di zona host; bawaan pekan lalu:

| Field           | Tipe              | Catatan                                       |
| --------------- | ----------------- | --------------------------------------------- |
| `weekRange`     | string            | Label rentang pekan (mis. `"7 – 13 Sep"`).    |
| `totalDuration` | `Duration`        | Total durasi baca kolektif pada pekan itu.    |
| `bars`          | array `WeeklyBar` | 7 batang (Senin–Minggu), `duration` per hari. |

- `WeeklyBar`: `{ day, date, duration: Duration, isToday }`.

**`GroupCalendar`** — consistency calendar bulanan:

| Field           | Tipe                | Catatan                                    |
| --------------- | ------------------- | ------------------------------------------ |
| `month`         | int                 | Bulan (1–12).                              |
| `year`          | int                 | Tahun.                                     |
| `monthLabel`    | string              | Label bulan, mis. `"Oktober 2026"`.        |
| `totalDuration` | `Duration`          | Total durasi baca kolektif pada bulan itu. |
| `activeDays`    | int                 | Jumlah hari dengan sesi baca > 0.          |
| `calendar`      | array `CalendarDay` | Hari-hari dalam bulan itu.                 |

- `CalendarDay`: `{ date, dayNumber, status: completed|today|missed|upcoming, duration: Duration }`.

> **Jendela `prayerDistribution` & `weeklyActivity`:** `prayerDistribution` dihitung dari **90 hari terakhir** (hari ini + 89 hari ke belakang) di zona host — **bukan** seluruh riwayat sejak grup berdiri — sehingga beban query tidak membengkak seiring umur grup. `weeklyActivity` memakai pekan yang dipilih (`?weekStart`, bawaan pekan lalu); bila pekan itu lebih tua dari 90 hari, jendela pengambilan sesi diperluas sampai Senin pekan tersebut agar bar tidak kosong. `calendar` dihitung dari bulan yang diminta (`?month=&year=`, bawaan bulan berjalan).

**Field turunan (JANGAN dikirim server, dihitung klien):** `latestPercent`, `deltaPercent`, `totalVersesRead`, `surahsTouched`, `daysRemaining`, `visibleProgress`, `holderLabel`, `initials`.

**Aturan consent di analytics:** bagi **anggota biasa**, anggota `hasConsent:false` **wajib** membawa `readings: []` + seluruh angka `0`/`null`, dan bacaan mereka tidak muncul di `memberDetails`. **Pengecualian host:** host melihat `readings`/angka **seluruh** anggota apa adanya (tanpa nol paksa); `hasConsent` tetap `false` bila belum consent. **Pengecualian diri sendiri:** anggota yang menyembunyikan progresnya **tetap** melihat `readings` + angka miliknya sendiri apa adanya di `memberDetails`/`contributions`. Gerbang consent ini berlaku di **angka progres**; papan giliran (`relaySlots`/`relay-slots`) **tidak** bergerbang consent dan selalu menampilkan nama pemegang. **Grup `completed`/`archived` dikecualikan:** analitik grup yang sudah berakhir mengirim `readings` dan angka seluruh anggota apa adanya, termasuk yang `hasConsent:false`, karena datanya historis dan read-only.

#### `GroupArchiveSummary` (riwayat)

| Field           | Tipe    | Nullable | Catatan                                                                                                                                                       |
| --------------- | ------- | -------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `group`         | `Group` | tidak    | Bentuk sama seperti di atas. Di kartu ringkas ini, `group.members` hanya **cuplikan (maks 5)** untuk tumpukan avatar — pakai `group.memberCount` untuk total. |
| `status`        | string  | tidak    | `"active"` \| `"completed"` \| `"left"` \| `"archived"`.                                                                                                      |
| `portionsDone`  | int     | tidak    | Porsi tuntas saat grup berakhir.                                                                                                                              |
| `portionsTotal` | int     | tidak    | Total porsi grup. Klien menandai "tuntas penuh" bila `portionsDone >= portionsTotal`.                                                                         |
| `memberCount`   | int     | tidak    | Jumlah anggota yang pernah ikut.                                                                                                                              |

Label UI status riwayat: `active` → "Aktif" · `completed` → "Tuntas" · `left` → "Keluar" · `archived` → "Diarsipkan". Status **bukan penilaian** — tak ada urutan "rajin/malas" yang dikirim (`BR-GROUP-3`).

---

### 3.20.1 `GET /groups/me` — Grup Milikku

Grup aktif yang diikuti pemanggil. Karena satu pengguna = satu grup aktif, ini satu objek atau `null`.

Grup `completed`/`archived` **tidak** dikembalikan di sini — keduanya pindah ke riwayat (§3.20.15). Keanggotaan tetap tercatat agar roster, progres, dan analitik grup tuntas dapat dibuka; yang dilepas hanya slot "grup aktif".

**Response `200 OK`:**

```json
{
  "code": "200",
  "message": "success",
  "data": {
    "group": {
      "id": "grp-estafet-1",
      "name": "Khatam Keluarga",
      "mode": "estafet",
      "targetDate": "2026-10-06",
      "memberCount": 5,
      "collectiveProgressPercent": 42,
      "status": "active",
      "isArchived": false,
      "isHost": true,
      "isStarted": true,
      "members": [
        {
          "id": "m-1",
          "name": "Kamu",
          "isHost": true,
          "isMe": true,
          "hasConsent": true,
          "progressPercent": 46
        },
        {
          "id": "m-3",
          "name": "Fajar",
          "isHost": false,
          "isMe": false,
          "hasConsent": true,
          "progressPercent": 30
        }
      ]
    }
  }
}
```

**Belum punya grup:** `{ "code": "200", "message": "success", "data": { "group": null } }`.

> Klien memetakan `data.group == null` → layar pembuka ("apa itu Khatam Bareng" + tombol buat/gabung).

---

### 3.20.2 `POST /groups` — Buat Grup

**Auth:** Bearer + host. Kuota host dari paket (`BR-GROUP-7`): Free ≤1 grup, Pro multi-grup.

**Request:**

```json
{
  "name": "Khatam Keluarga",
  "mode": "estafet",
  "startDate": "2026-09-20",
  "targetDate": "2026-10-06",
  "startJuz": 29,
  "timezone": "Asia/Jakarta",
  "inviteUserIds": ["u-aisyah", "u-fajar"],
  "autoJoin": false
}
```

| Field           | Wajib | Catatan                                                                                                                                                                                                                                                                                                                                                      |
| --------------- | ----- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------ |
| `name`          | ya    | Tak boleh kosong/spasi → `422 GROUP_NAME_REQUIRED`.                                                                                                                                                                                                                                                                                                          |
| `mode`          | tidak | Bila kosong, server memakai `"estafet"`. Nilai selain `"estafet"` → `422 GROUP_MODE_UNSUPPORTED`.                                                                                                                                                                                                                                                            |
| `startDate`     | tidak | Jadwal mulai. **Kosong = hari ini** (host bebas menekan Start kapan saja). Tanggal **ke depan** = grup **terkunci** sampai tanggal itu lalu **mulai otomatis** (§3.20.5). Harus ≥ hari ini → `422 GROUP_START_DATE_INVALID`, dan < `targetDate` → `422 GROUP_TARGET_DATE_INVALID`.                                                                           |
| `targetDate`    | ya    | Harus > hari ini → `422 GROUP_TARGET_DATE_INVALID`.                                                                                                                                                                                                                                                                                                          |
| `startJuz`      | tidak | Titik mulai bacaan dari **juz**. Boleh 1–29. Grup membagi ayat dari awal juz itu sampai 114:6. Kosongkan bila memakai `startSurah`. Mengisi keduanya → `422 GROUP_RANGE_INVALID`. Di luar batas → `422 GROUP_RANGE_INVALID`.                                                                                                                                 |
| `startSurah`    | tidak | Titik mulai bacaan dari **surah** (ayat 1). Boleh 1–78 (maks **An-Naba**). Grup membagi ayat dari surah itu sampai 114:6. Kosongkan bila memakai `startJuz`. Mengisi keduanya → `422 GROUP_RANGE_INVALID`. Di luar batas → `422 GROUP_RANGE_INVALID`. Keduanya kosong = seluruh mushaf (1:1).                                                                |
| `timezone`      | tidak | **IANA name**, mis. `Asia/Jakarta`. Bila kosong, server memakai `Asia/Jakarta`. Nilai yang **bukan nama IANA** (mis. `"WIB"`, `"WIT"`, `"GMT+7"`, `"Jakarta"`) → `422 GROUP_TIMEZONE_INVALID`. Zona ini **disimpan permanen** sebagai zona grup (jangan kirim zona perangkat sementara — jadwal grup mengikutinya selamanya). Kirim zona **rumah** pengguna. |
| `inviteUserIds` | tidak | Pengguna yang diundang. Nasibnya ditentukan `autoJoin` (lihat di bawah). Pembuat otomatis jadi host & anggota pertama.                                                                                                                                                                                                                                       |
| `autoJoin`      | tidak | `true` = yang diundang **langsung jadi anggota aktif** (tanpa menekan Terima). `false` (bawaan) = masuk sebagai **undangan pending** (`membershipStatus:"pending"`) sampai mereka ACC (§3.20.19). Lihat aturan di bawah.                                                                                                                                     |

**Aturan `autoJoin` (ringkas):**

| `autoJoin`       | Undangan                                     | Konsekuensi                                                                               |
| ---------------- | -------------------------------------------- | ----------------------------------------------------------------------------------------- |
| `false` (bawaan) | Semua `inviteUserIds` → **pending**          | Tidak dihitung `memberCount`, belum dapat porsi, tak memakai slot kapasitas               |
| `true`           | `inviteUserIds` → **aktif** (langsung masuk) | Dihitung `memberCount`, dapat porsi. Pemakai slot kapasitas → tunduk pada aturan di bawah |

> **`autoJoin:true` — dua penjagaan:**
>
> 1. **Kandidat yang sudah aktif di grup lain dilewati total** (tak aktif, tak pending). Satu grup aktif per pengguna; memaksa masuk melanggar aturan. Status ini di luar kendali host, jadi **tidak** menggagalkan create — undangan lain tetap diproses. (`/users/search` juga sudah tak menawarkan mereka, §3.20.13.)
> 2. **Melebihi kapasitas paket → SELURUH create ditolak `422 GROUP_FULL`.** Kapasitas = host + yang di-auto-join (Free 5 / Pro 50). Ini kesalahan host yang bisa dicegah, jadi tegas: tak ada undangan yang dipotong diam-diam. Grup **tidak** dibuat.

**Response `201 Created`:** `data` = objek `Group` lengkap dengan `isHost:true`, `isStarted:false`, `members` = pembuat (aktif) + yang di-auto-join (aktif) + yang diundang (pending).

> Setelah ini UI masuk **ruang tunggu** (lobby): kode/QR undangan + roster anggota, sampai host menekan Start (§3.20.3) — atau, bila berjadwal, sampai tanggalnya tiba (mulai otomatis, §3.20.5). Bila `startDate` di masa depan, tampilkan `isStartLocked:true`.
>
> **Yang diundang pending belum jadi anggota** sampai mereka menerima undangan (§3.20.19). Mereka tampil di roster host dengan `membershipStatus:"pending"` dan tidak dihitung `memberCount`.

**Error:** `422 GROUP_NAME_REQUIRED` · `422 GROUP_MODE_UNSUPPORTED` · `422 GROUP_TIMEZONE_INVALID` · `422 GROUP_START_DATE_INVALID` · `422 GROUP_TARGET_DATE_INVALID` · `422 GROUP_RANGE_INVALID` · `422 GROUP_FULL` (saat `autoJoin:true` melebihi kapasitas) · `422 GROUP_HOST_LIMIT_EXCEEDED`.

---

### 3.20.3 `GET /groups/{groupId}` — Detail Grup

Payload digabung supaya satu panggilan cukup untuk layar Detail. Roster anggota ada di `group.members`.

```json
{
  "code": "200",
  "message": "success",
  "data": {
    "group": {
      "id": "grp-estafet-1",
      "mode": "estafet",
      "isStarted": true,
      "memberCount": 5,
      "...": "...",
      "members": [
        {
          "id": "m-1",
          "name": "Kamu",
          "isHost": true,
          "isMe": true,
          "hasConsent": true,
          "progressPercent": 46
        }
      ]
    },
    "relaySlots": [
      {
        "id": "slot-3",
        "dayNumber": 2,
        "date": "2026-09-13",
        "timeRange": "05:00 – 14:00",
        "verseRange": "Al-Baqarah 41 – 60",
        "start": {
          "page": 5,
          "surah": 2,
          "verse": 41,
          "juz": 1,
          "surahNameId": "Al-Baqarah",
          "surahNameArabic": "البقرة"
        },
        "end": {
          "page": 7,
          "surah": 2,
          "verse": 60,
          "juz": 1,
          "surahNameId": "Al-Baqarah",
          "surahNameArabic": "البقرة"
        },
        "verseCount": 20,
        "status": "taken",
        "member": { "id": "u-1", "name": "Kamu", "image": null },
        "isMe": true,
        "isOpenForRelay": false,
        "resumeFrom": {
          "page": 7,
          "surah": 2,
          "verse": 41,
          "juz": 1,
          "surahNameId": "Al-Baqarah",
          "surahNameArabic": "البقرة"
        },
        "sessionSummary": null
      },
      {
        "id": "slot-4",
        "dayNumber": 3,
        "date": "2026-09-14",
        "timeRange": "05:00 – 14:00",
        "verseRange": "Al-Baqarah 61 – 80",
        "start": {
          "page": 7,
          "surah": 2,
          "verse": 61,
          "juz": 1,
          "surahNameId": "Al-Baqarah",
          "surahNameArabic": "البقرة"
        },
        "end": {
          "page": 9,
          "surah": 2,
          "verse": 80,
          "juz": 1,
          "surahNameId": "Al-Baqarah",
          "surahNameArabic": "البقرة"
        },
        "verseCount": 20,
        "status": "taken",
        "member": { "id": "u-2", "name": "Aisyah", "image": null },
        "isMe": false,
        "isOpenForRelay": false,
        "resumeFrom": null,
        "sessionSummary": {
          "sessionCount": 1,
          "totalDuration": { "seconds": 420, "minutes": 7, "hours": 0.1 },
          "lastReadPosition": {
            "page": 8,
            "surah": 2,
            "verse": 70,
            "juz": 1,
            "surahNameId": "Al-Baqarah",
            "surahNameArabic": "البقرة"
          },
          "resumePosition": null
        }
      }
    ],
    "openRelayCount": 7,
    "canRegenerateRelay": false,
    "mySlots": [
      {
        "id": "slot-1",
        "dayNumber": 1,
        "date": "2026-09-10",
        "timeRange": "05:00 – 14:00",
        "verseRange": "Al-Baqarah 1 – 40",
        "start": {
          "page": 3,
          "surah": 2,
          "verse": 1,
          "juz": 1,
          "surahNameId": "Al-Baqarah",
          "surahNameArabic": "البقرة"
        },
        "end": {
          "page": 5,
          "surah": 2,
          "verse": 40,
          "juz": 1,
          "surahNameId": "Al-Baqarah",
          "surahNameArabic": "البقرة"
        },
        "verseCount": 40,
        "status": "taken",
        "member": { "id": "u-1", "name": "Kamu", "image": null },
        "isMe": true,
        "isOpenForRelay": false,
        "resumeFrom": {
          "page": 3,
          "surah": 2,
          "verse": 21,
          "juz": 1,
          "surahNameId": "Al-Baqarah",
          "surahNameArabic": "البقرة"
        },
        "sessionSummary": {
          "sessionCount": 2,
          "totalDuration": { "seconds": 780, "minutes": 13, "hours": 0.2 },
          "lastReadPosition": {
            "page": 3,
            "surah": 2,
            "verse": 20,
            "juz": 1,
            "surahNameId": "Al-Baqarah",
            "surahNameArabic": "البقرة"
          },
          "resumePosition": {
            "page": 3,
            "surah": 2,
            "verse": 21,
            "juz": 1,
            "surahNameId": "Al-Baqarah",
            "surahNameArabic": "البقرة"
          }
        }
      },
      {
        "id": "slot-3",
        "dayNumber": 2,
        "date": "2026-09-13",
        "timeRange": "05:00 – 14:00",
        "verseRange": "Al-Baqarah 41 – 60",
        "start": {
          "page": 5,
          "surah": 2,
          "verse": 41,
          "juz": 1,
          "surahNameId": "Al-Baqarah",
          "surahNameArabic": "البقرة"
        },
        "end": {
          "page": 7,
          "surah": 2,
          "verse": 60,
          "juz": 1,
          "surahNameId": "Al-Baqarah",
          "surahNameArabic": "البقرة"
        },
        "verseCount": 20,
        "status": "taken",
        "member": { "id": "u-1", "name": "Kamu", "image": null },
        "isMe": true,
        "isOpenForRelay": false,
        "resumeFrom": {
          "page": 7,
          "surah": 2,
          "verse": 41,
          "juz": 1,
          "surahNameId": "Al-Baqarah",
          "surahNameArabic": "البقرة"
        },
        "sessionSummary": null
      }
    ]
  }
}
```

| Field                | Isi                                                                                                                                                                                                                                                                                             | Dipakai layar Detail untuk                                                                                                         |
| -------------------- | ----------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- | ---------------------------------------------------------------------------------------------------------------------------------- |
| `relaySlots`         | **Potongan** giliran **orang lain** hari ini + giliran (siapa pun, termasuk pemanggil) di hari berikutnya, urut kronologis (~5). Porsi pemanggil hari ini & yang lewat tenggat **tidak** di sini — itu `mySlots`.                                                                               | Daftar **"Giliran berikutnya" (giliran grup)**.                                                                                    |
| `mySlots`            | **Array `RelaySlot`** — giliran pemanggil dengan `date <= hari ini` yang **belum tuntas** (termasuk porsi pinjaman lewat tenggat). Porsi `done` **tidak** ikut. Urut tanggal menaik (paling terlambat lebih dulu). `[]` bila tak ada.                                                           | **Kartu "Giliranku"** — render satu kartu per entri; entri pertama = yang paling mendesak.                                         |
| `openRelayCount`     | Angka porsi terbuka yang **bisa dibantu pemanggil** — porsi terbuka, **kecuali** porsi **lampau** (`scheduledDate` < hari ini) yang **masih dipegang pemanggil sendiri**. Porsi lampau **tanpa pemegang** atau milik **anggota lain** tetap dihitung. Angka ini **bisa berbeda antar anggota**. | Badge jumlah di label "Bagian terbuka". Selalu **cocok** dengan `pagination.totalItems` dari §3.20.4 `?status=open`.               |
| `canRegenerateRelay` | bool. `true` hanya bila **ketiganya**: pemanggil **host**, grup **sudah berjalan** (`isStarted`), **dan** ada porsi terbuka (`openForRelay:true`) pada tanggal **> hari ini** (zona host). Selain itu `false` (termasuk untuk semua anggota non-host dan saat lobby).                           | Show/hide tombol **"Susun ulang"** (§3.20.6b). `true` ⇒ aman ditekan: regenerate akan benar-benar menyusun ulang, **bukan** no-op. |

> **`sessionSummary` pada setiap `RelaySlot` (§3.20.3, §3.20.4, §3.20.20).** Ringkasan sesi baca **PORSI** — bukan orang. Bentuknya sengaja meniru `sessionSummary` khatam personal (§3.3/§3.5/§3.11) supaya klien bisa memakai **satu tipe & parser** untuk keduanya:
>
> | Field              | Isi                                                            | `null` bila                                                                                                       |
> | ------------------ | -------------------------------------------------------------- | ----------------------------------------------------------------------------------------------------------------- |
> | `sessionCount`     | jumlah sesi pada porsi itu                                     | _(objek `sessionSummary` sendiri `null` bila belum ada sesi)_                                                     |
> | `totalDuration`    | jumlah durasi seluruh sesi porsi                               | idem                                                                                                              |
> | `lastReadPosition` | `end` sesi **terakhir** yang berakhir                          | tak ada sesi yang punya `end`                                                                                     |
> | `resumePosition`   | ayat **setelah ujung TERJAUH** sesi porsi — posisi lanjut baca | porsi **bukan milik pemanggil**, porsi `done`, belum ada sesi berakhir, atau sudah sampai ayat terakhir Al-Qur'an |
>
> Dua definisi yang sengaja berbeda dan **jangan disamakan**: `lastReadPosition` = posisi terakhir yang **disentuh** (sesi terakhir), sedangkan `resumePosition` = posisi **lanjut** (ujung terjauh + 1). Rumus `resumePosition` identik dengan `resumeFrom` di level porsi dan dengan `resumePosition` khatam personal.
>
> **Privasi.** Sesi porsi dihitung untuk **semua** porsi (termasuk milik orang lain) karena porsi adalah unit bacaan bersama dalam estafet — inilah bedanya dari `resumeFrom`. Tetapi `resumePosition` tetap **hanya untuk porsi pemanggil** (`BR-GROUP-1`): ia menyatakan seberapa jauh pembaca berhenti, sehingga nilainya `null` pada porsi orang lain. Karena itu **jangan** mengasumsikan "`sessionSummary` ada ⇒ `resumePosition` ada"; selalu tangani `resumePosition` sebagai nullable.
>
> Untuk porsi sendiri, `sessionSummary.resumePosition` dan `RelaySlot.resumeFrom` **selalu bernilai sama** — keduanya pilihan baca yang sah untuk `start` sesi berikutnya.

> **`mySlots` selalu hadir sebagai array** (tak pernah `null`; `[]` bila kosong). Porsi **mendatang** (`date > hari ini`) **tidak** ikut di sini — porsi pemanggil yang akan datang tetap muncul di `relaySlots`.
>
> **Aturan status `done`:** `mySlots` **tidak pernah** memuat porsi `done` — baik `done` hari ini maupun lampau. `mySlots` adalah "yang masih harus kubaca", bukan riwayat. Porsi yang baru dituntaskan **hilang** dari daftar (disengaja). Riwayat porsi tuntas tersedia lewat papan §6.4 (`?status=done`) / analitik (§6.0.5).
>
> **Porsi sendiri tidak pernah dobel.** Giliran pemanggil yang **belum tuntas** dan `date <= hari ini` **hanya** ada di `mySlots`; ia **tidak** ikut potongan `relaySlots` — jadi kuota potongan utuh untuk giliran grup, dan tak ada kartu kembar. Porsi pemanggil yang `done` tak muncul di keduanya (sudah selesai).
>
> **Kenapa porsi lewat tenggat ikut muncul:** `POST /groups/{groupId}/relay-slots/{slotId}/take` **tidak mengubah** `scheduled_date` porsi. Jadi porsi orang lain yang lewat tenggat (tanggalnya kemarin) yang kamu ambil untuk diselamatkan tetap bertanggal kemarin. Ia sengaja ditampilkan **paling awal** di `mySlots` supaya kamu menuntaskannya sebelum kian terlambat.

> **Bagian terbuka tidak dikirim di Detail.** Detail **tidak** punya field `openRelaySlots` — hanya `openRelayCount` (angka badge). Daftar bagian terbuka dirender **100% dari §6.4** `GET /groups/{groupId}/relay-slots?status=open&page=1&limit=20`, lanjut `page=2, 3, …` (`page` **1-based**). Filter `open` dikerjakan di query (`open_for_relay`), jadi satu halaman berisi porsi terbuka saja dan `pagination.totalItems` akurat.
>
> **`openRelayCount` memakai aturan pengecualian yang sama dengan daftar `?status=open`** (§3.20.4): porsi **lampau** yang **masih dipegang pemanggil** tidak dihitung — ia sudah tampil di `mySlots`. Karena itu badge ini **selalu sama** dengan `pagination.totalItems` dari `?status=open` pertama, dan **bisa berbeda antar anggota** (bagi anggota lain, porsi lampau milikmu tetap dihitung karena merekalah yang bisa membantunya). Angka ini **bukan** total porsi terbuka grup — yang total grup adalah breakdown "open" di analitik (§6.0.5).

> **Catatan implementasi — Detail tidak pernah menarik seluruh papan.** Payload Detail dirakit dari beberapa query **sempit**, bukan satu tarikan penuh `group_relay_slots` yang dipotong di memori:
>
> - `relaySlots` → porsi **orang lain** bertanggal `>= hari ini` (semua status) dengan `LIMIT`, plus porsi pemanggil **mendatang** sebagai pelengkap bila kuota belum penuh. Porsi pemanggil dikecualikan **di query** agar gilirannya yang padat tidak menghabiskan kuota.
> - `mySlots` → porsi **milik pemanggil** yang belum tuntas & `date <= hari ini` (`assignee_id` difilter di query).
> - `openRelayCount` → `COUNT(*)` di database dengan pengecualian lampau-milik-pemanggil (bukan `len(...)` atas daftar yang ditarik).
> - progres per-anggota di `members[]` (`progressPercent`) → **agregat** `GROUP BY assignee_id`: satu baris per anggota, bukan satu baris per porsi.
>
> Konsekuensinya: biaya Detail tetap datar terhadap panjang papan (jumlah porsi grup), bukan tumbuh mengikutinya. Jangan "mengoptimalkan" ini kembali menjadi satu query papan penuh.

**Aturan payload per keadaan grup:**

| Field                | Berjalan (`isStarted:true`)                                                                                      | Ruang tunggu (`isStarted:false`)            |
| -------------------- | ---------------------------------------------------------------------------------------------------------------- | ------------------------------------------- |
| `relaySlots`         | potongan giliran                                                                                                 | `[]`                                        |
| `mySlots`            | giliran pemanggil belum tuntas (termasuk lewat tenggat), urut menaik (`done` tak pernah ikut); `[]` bila tak ada | `[]`                                        |
| `openRelayCount`     | total terbuka (`0` bila tak ada)                                                                                 | `0`                                         |
| `canRegenerateRelay` | host **dan** ada porsi terbuka di hari-hari mendatang                                                            | `false`                                     |
| `group.members`      | daftar anggota (penuh)                                                                                           | anggota yang sudah bergabung (roster lobby) |

> Porsi terbuka bisa muncul di "Giliran berikutnya"; klien menyaringnya agar tidak dobel. **Papan giliran penuh & bagian terbuka** diambil terpisah & berpaginasi (§3.20.4).

**Error:** `404 GROUP_NOT_FOUND` · `403 GROUP_NOT_MEMBER`.

---

### 3.20.4 `GET /groups/{groupId}/relay-slots` — Papan Giliran Penuh (berpaginasi)

**Query:**

| Param    | Default  | Catatan                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                          |
| -------- | -------- | -------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `page`   | `1`      | Halaman (1-based).                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                               |
| `limit`  | `20`     | Jumlah per halaman; maksimum 50. Dijepit ke 50 bila lebih.                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                       |
| `status` | `all`    | Filter opsional: `scheduled` \| `taken` \| `done` \| `missed` \| `open` \| `all`. `open` = porsi terbuka untuk relay (`openForRelay:true`); difilter **di query** sehingga satu halaman berisi porsi terbuka saja dan `pagination.totalItems` hanya menghitung porsi terbuka. **Khusus `open`:** porsi **lampau** (`scheduledDate` < hari ini, zona host) yang **masih dipegang pemanggil** dilewati dari hasil **dan** `pagination.totalItems` — ia sudah tampil di "Giliranku", jadi tak perlu "dibantu sendiri". Porsi lampau **tanpa pemegang** atau milik **anggota lain** tetap tampil (merekalah yang bisa membantunya). Aturan ini **hanya berlaku saat `status=open`**. |
| `date`   | —        | Opsional. `YYYY-MM-DD` = satu hari tertentu, atau **`today`** = hari ini menurut **zona host grup** (server yang resolve; klien tak perlu tahu TZ grup).                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                         |
| `mine`   | `false`  | `true` = hanya giliran yang **masih dipegang pemanggil** (`assigneeId` = pemanggil). Porsi yang sudah di-relay/dilepas ke orang lain **tidak** ikut.                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                             |
| `sort`   | `oldest` | `oldest` = terlama → terbaru (urutan bawaan). `newest` = terbaru → terlama.                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                      |

> **Semua filter bisa digabung (AND).** Mis. `?date=today&mine=true&sort=newest` = giliran hari ini milik pemanggil, terbaru dulu. Tanpa param apa pun, respons **persis** seperti sebelumnya (seluruh papan, terlama → terbaru).

**Response `200 OK`** — envelope paginasi (§0): `data` = **array** `RelaySlot` (urut waktu), plus key sibling `pagination` **dan `summary`**:

```json
{
  "code": "200",
  "message": "success",
  "data": [
    { "id": "slot-1", "dayNumber": 1, "date": "2026-09-12", "...": "..." }
  ],
  "pagination": {
    "page": 1,
    "limit": 20,
    "totalItems": 63,
    "totalPages": 4,
    "hasNextPage": true
  },
  "summary": { "totalSlots": 63, "doneSlots": 20, "openSlots": 7 }
}
```

| Field `summary` | Tipe | Catatan                                                                                                                                                                                                            |
| --------------- | ---- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------ |
| `totalSlots`    | int  | **Seluruh** porsi grup (semua status).                                                                                                                                                                             |
| `doneSlots`     | int  | Porsi berstatus `done`. **Seluruh** grup.                                                                                                                                                                          |
| `openSlots`     | int  | Porsi terbuka yang **bisa dibantu pemanggil** — sama artinya dengan `openRelayCount` di Detail (§3.20.3): terbuka, **kecuali** porsi **lampau** yang masih dipegang pemanggil sendiri. Bisa berbeda antar anggota. |

> **`totalSlots` & `doneSlots` adalah angka SELURUH grup** (tak mengikuti filter maupun pemanggil). **`openSlots` adalah angka "bisa kubantu"** — viewer-aware, sama persis dengan `openRelayCount` (§3.20.3) dan dengan `pagination.totalItems` saat `status=open`. Ketiganya dihitung lewat agregat DB, bukan dari halaman yang sedang dibuka.

> **`summary` tidak mengikuti filter halaman** (`status`/`date`/`mine`/`sort`): nilainya sama di semua kombinasi filter. `totalSlots` & `doneSlots` adalah angka SELURUH grup; `openSlots` angka "bisa kubantu" (lihat tabel). Header papan giliran ("20 bagian · 20 selesai") memakai `totalSlots`/`doneSlots` supaya angkanya benar walau klien hanya memegang satu halaman. Key ini **hanya** muncul di endpoint ini; endpoint berpaginasi lain tak berubah.

> **`timeRange` di papan ini = perkiraan urutan, bukan jadwal.** Lihat catatan lengkap di §3.20.0 `RelaySlot`. Deadline porsi tetap **sebelum `23:59:59` pada `date`**.

**Error:** `400 INVALID_REQUEST` (`date` bukan `YYYY-MM-DD`/`today`, `status` di luar daftar, `mine` bukan boolean, `sort` di luar `oldest|newest`) · `403 GROUP_NOT_MEMBER`.

---

### 3.20.5 `POST /groups/{groupId}/start` — Mulai Grup (host, dari lobby)

**Auth:** Bearer + host. Memindahkan grup dari ruang tunggu ke berjalan: porsi/progres mulai dihitung.

**Request (opsional):** body opsional — tanpa body = start biasa.

| Field      | Default | Arti                                                                                                                                                                                               |
| ---------- | ------- | -------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `force`    | `false` | Hapus permanen anggota `pending` (belum ACC), lalu mulai. Diisi setelah menerima `409 GROUP_MEMBERS_PENDING`.                                                                                      |
| `startNow` | `false` | Buka kunci grup **berjadwal** (mulai lebih awal dari `startDate`) & mulai sekarang. Diisi setelah menerima `409 GROUP_START_LOCKED`. Bila grup **tidak** terkunci, diabaikan (setara start biasa). |

```json
{ "force": false, "startNow": false }
```

**Matriks keadaan:**

| Keadaan grup                   | `{}`                        | `{"startNow":true}`         | `{"force":true}`         |
| ------------------------------ | --------------------------- | --------------------------- | ------------------------ |
| Berjadwal depan, tanpa pending | `409 GROUP_START_LOCKED`    | **mulai**                   | `409 GROUP_START_LOCKED` |
| Berjadwal depan, ada pending   | `409 GROUP_START_LOCKED`    | `409 GROUP_MEMBERS_PENDING` | `409 GROUP_START_LOCKED` |
| Tak terkunci, tanpa pending    | mulai                       | mulai (diabaikan)           | mulai                    |
| Tak terkunci, ada pending      | `409 GROUP_MEMBERS_PENDING` | `409 GROUP_MEMBERS_PENDING` | mulai (drop)             |
| Sudah berjalan                 | `409 GROUP_ALREADY_STARTED` | idem                        | idem                     |

> **`force` dan `startNow` saling bebas** — kirim keduanya (`{"startNow":true,"force":true}`) untuk membatalkan jadwal **dan** menjatuhkan pending sekaligus.

> **`startNow` menggeser `start_date` ke hari ini.** Porsi dihitung dari hari berjalan, dan **window join 7 hari ikut bergeser** (§3.20.7) — konsisten, karena grup memang mulai hari ini.

> **Start otomatis — HANYA grup berjadwal.** Grup mulai sendiri saat tanggalnya tiba **hanya bila** dia **dijadwalkan** (`startDate` di masa depan saat dibuat). Grup "mulai hari ini" **tidak pernah** mulai otomatis — host selalu menekan Start. Pemicunya **malas**: terjadi saat ada permintaan baca yang menyentuh grup (`GET /groups/me` atau `GET /groups/{id}`).
>
> **Pending menahan auto-start.** Meski grup berjadwal & tanggalnya tiba, auto-start **berhenti** bila masih ada anggota `pending` — grup tetap `isStarted:false` (dan `isStartLocked:true`). Host harus memutuskan: menunggu mereka ACC, atau memulai manual dengan `force:true`. Auto-start tak pernah menjatuhkan siapa pun.

**Error `409 GROUP_MEMBERS_PENDING`:**

```json
{
  "code": "GROUP_MEMBERS_PENDING",
  "message": "some invited members have not accepted yet",
  "data": {
    "pendingMembers": [
      { "userId": "b3c...", "name": "Budi", "image": "https://..." }
    ]
  }
}
```

> Anggota `pending` tidak dihitung sebagai anggota aktif dan tidak pernah dapat porsi. Setelah di-drop (force), mereka boleh join lagi via kode selama window terbuka.

**Response `200 OK`:** `data` = `Group` dengan `isStarted:true`.

**Error:** `403 GROUP_HOST_ONLY` · `409 GROUP_ALREADY_STARTED` · `409 GROUP_START_LOCKED` · `409 GROUP_MEMBERS_PENDING` · `422 GROUP_EMPTY`.

---

### 3.20.6 `POST /groups/{groupId}/relay-slots/{slotId}/take` — Ambil Porsi

**Auth:** Bearer + anggota. Porsi harus `isOpenForRelay:true`.

**Semantik:** porsi **langsung menjadi milik pemanggil** — tak ada konfirmasi kedua. **Atomik**: bila dua anggota menekan "Ambil" bersamaan, tepat satu berhasil, lainnya menerima `409 RELAY_SLOT_ALREADY_TAKEN`.

**Response `200 OK`:** `data` = `RelaySlot` setelah diambil (`status:"taken"`, `member`=pemanggil, `isOpenForRelay:false`). Karena porsi baru diambil dan belum ada sesi baca, `resumeFrom` **selalu `null`** di respons ini — muncul di `GET` berikutnya setelah pemanggil mencatat sesi (§3.20.20).

> Klien memuat ulang Detail/papan setelah sukses + snackbar netral _"Giliran diambil. Sekarang milikmu."_

**Error:** `409 RELAY_SLOT_ALREADY_TAKEN` · `409 RELAY_SLOT_NOT_OPEN` · `403 GROUP_NOT_MEMBER` · `404 GROUP_NOT_FOUND`.

---

### 3.20.6b `POST /groups/{groupId}/relay-slots/regenerate` — Bangun ulang papan giliran (host)

**Auth:** Bearer + **host**. Grup harus sudah berjalan (`isStarted:true`).

**Semantik:** membangun ulang papan giliran untuk **besok ke depan** memakai komposisi anggota **AKTIF terkini**, sehingga porsi yang ditinggal anggota lama (yang terbuka untuk relay) dibagi ulang ke anggota yang masih ada, dan jumlah porsi per hari menyesuaikan jumlah anggota aktif. Menutup celah yang tak terpicu otomatis: rekalkulasi otomatis hanya jalan saat anggota **bertambah** (join/accept); saat anggota **berkurang** papan masa depan tetap memakai jumlah porsi/hari lama dan menyisakan porsi "terbuka menggantung".

**Contoh motivasi:** grup 5 anggota → 5 porsi/hari. 2 anggota keluar; porsinya terbuka. Tanpa regenerate, hari-hari berikutnya tetap 5 porsi/hari (2 menggantung terbuka). Setelah host memanggil endpoint ini, hari-hari berikutnya menjadi **3 porsi/hari** (sesuai 3 anggota aktif) dan porsi terbuka masa depan terisi kembali.

**Batas yang mengikat** (sama semangatnya dengan §3.A.4 / `BR-GROUP-10`):

- **No-op bila tak ada porsi terbuka besok+.** Regenerate hanya relevan saat ada porsi menggantung terbuka di masa depan (karena komposisi berubah); tanpa itu, papan sudah sesuai dan endpoint langsung mengembalikan Detail tanpa membangun ulang apa pun. **Klien tak perlu menebak kondisi ini**: field `canRegenerateRelay` di Detail (§3.20.3) menyatakan persis kapan tombol "Susun ulang" boleh ditampilkan — `true` ⇒ endpoint ini akan benar-benar menyusun ulang, bukan no-op.
- Porsi **HARI INI dan lampau tidak disentuh**. Porsi terbuka di rentang itu diselesaikan lewat §3.20.6 (`take`), bukan regenerate.
- Porsi `done` **tidak pernah disentuh** (kontribusi historis, `BR-CORE-2/3`).
- Porsi **besok+** berstatus `taken` (sudah diambil, belum tentu dibaca) **ikut dibangun ulang** — slot masa depan belum punya bacaan berjalan, jadi mengambilnya kembali tidak merampas apa pun.
- Ayat dibagi rata tanpa celah/tumpang mulai dari ayat pertama porsi belum-tuntas besok, sampai `verse` terakhir mushaf.

**Request:** tanpa body.

**Response `200 OK`:** `data` = objek **Detail** (§3.20.3) terbaru — `group` + `relaySlots` + `openRelayCount` + `mySlots` — supaya klien langsung menyegarkan papan tanpa panggilan tambahan.

**Error:** `403 GROUP_HOST_ONLY` · `409 GROUP_NOT_STARTED` · `422 GROUP_EMPTY` · `403 GROUP_NOT_MEMBER` · `404 GROUP_NOT_FOUND`.

---

### 3.20.7 Kelola undangan (host)

**Ambil info undangan — `GET /groups/{groupId}/invite`:**

```json
{
  "code": "200",
  "message": "success",
  "data": {
    "code": "A2B3C4",
    "inviteLink": "https://qurafy.site/join/A2B3C4",
    "isClosed": false,
    "closedAt": null,
    "validUntil": "2026-09-20T14:00:00Z",
    "isActive": true
  }
}
```

| Field        | Catatan                                                                                                                                                                                                                             |
| ------------ | ----------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `code`       | Kode undangan, **6 karakter** base32 tanpa prefix (mis. `A2B3C4`). Alfabet tanpa `I/O/0/1` agar mudah diketik.                                                                                                                      |
| `inviteLink` | Tautan yang di-QR-kan & dibagikan.                                                                                                                                                                                                  |
| `isClosed`   | `true` = host menekan "Stop undangan". **Grup tetap jalan**; hanya penerimaan anggota ditutup.                                                                                                                                      |
| `closedAt`   | Timestamp `RFC3339` saat ditutup, atau `null`.                                                                                                                                                                                      |
| `validUntil` | Batas undangan (`RFC3339`): **akhir hari ke-7** (23:59:59 TZ host) sejak `startDate` grup.                                                                                                                                          |
| `isActive`   | **Pakai ini untuk menyalakan/mematikan tombol share.** `true` = undangan saat ini benar-benar bisa dipakai join. Sudah memperhitungkan `isClosed`, window 7 hari **dan** status grup (`completed`/`archived` menolak anggota baru). |

> **Mobile: jangan hitung tanggalnya sendiri.** Cukup baca `isActive`. Jangan membandingkan `validUntil` ke jam lokal device untuk memutuskan share — `validUntil` disajikan sebagai instan UTC (`RFC3339`) akhir hari TZ **host**, sehingga pembandingan di TZ lain mudah meleset. `isActive` = otoritas tunggal, dihitung backend dari predikat yang sama yang dipakai menegakkan join.

**Stop undangan — `POST /groups/{groupId}/invite/close`:** `data` = objek undangan dengan `isClosed:true`, `closedAt` terisi. **Tidak** mengubah `isStarted`.

**Buka lagi — `POST /groups/{groupId}/invite/reopen`:** `data` = objek undangan dengan `isClosed:false`. Ditolak `409 INVITE_WINDOW_EXPIRED` bila window 7 hari sudah lewat (`isActive` tetap `false`).

**Error:** `403 GROUP_HOST_ONLY` · `409 INVITE_ALREADY_CLOSED` · `409 INVITE_WINDOW_EXPIRED`.

---

### 3.20.8 `POST /groups/join` — Gabung via Kode/Tautan

**Request:**

```json
{ "code": "A2B3C4", "personalPlanAction": "keep" }
```

| Field                | Catatan                                                                                                                                                                                                             |
| -------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `code`               | Kode dari deep link / tempel manual.                                                                                                                                                                                |
| `personalPlanAction` | `keep` (bawaan) \| `pause`. `pause` menjeda rencana pribadi aktif pemanggil dan **memakai kuota jeda paketnya** (`BR-PAUSE`, `BR-GROUP-13`); bila kuota habis → `422 PAUSE_QUOTA_EXCEEDED`. Lihat catatan di bawah. |

> **Perilaku `pause` (dipilih anggota, bukan kelompok):**
>
> - Hanya berlaku bila pemanggil punya **rencana pribadi aktif**. Bila tidak ada, ini no-op (join tetap jalan, `200`).
> - **Sudah dijeda** → tidak menumpuk jeda; join tidak menghabiskan kuota berkali-kali.
> - Jeda dihitung sebagai **satu jeda biasa** dan memakan kuota paket pemanggil: untuk **Free** ini berarti 1 dari 2 slot jeda + panjang jeda hingga 5 hari + pergeseran target hingga 5 hari. **Pro** unmetered (tidak terpakai).
> - Panjang jeda = sampai `targetDate` rencana pribadi, **dijepit ke batas paket** (Free: 5 hari). Karena itu rencana pribadi milik Free dengan target jauh akan dijeda 5 hari saja, bukan sampai target.
> - Batas hari dihitung pada zona `X-Timezone` pemanggil.
> - **Wording UI yang diwajibkan** sebelum pengguna memilih: sampaikan bahwa menjeda akan memakai kuota jeda mereka (sisa slot + panjangnya).

**Response `200 OK`:**

```json
{
  "code": "200",
  "message": "success",
  "data": {
    "group": { "id": "grp-estafet-1", "name": "Khatam Keluarga", "...": "..." },
    "portionsRecalculated": true
  }
}
```

> **Perhatikan:** `portionsRecalculated` berada **di dalam `data`**, bersaudara dengan `group`. Bila `true`, pembagian porsi dihitung ulang karena komposisi berubah → klien menampilkan snackbar netral _"Pembagian porsi diperbarui."_ (**tanpa** push).

**Error:** `404 INVITE_CODE_NOT_FOUND` · `409 GROUP_FULL` · `409 INVITE_CLOSED` · `422 PAUSE_QUOTA_EXCEEDED`.

---

### 3.20.9 `PATCH /groups/{groupId}` — Pengaturan grup (host)

```json
{ "name": "Khatam Keluarga Baru", "targetDate": "2026-10-20" }
```

Field opsional — kirim hanya yang berubah. **`mode` TIDAK boleh** ada di sini (terkunci).

**Response `200 OK`:** `data` = `Group` terbaru. **Error:** `403 GROUP_HOST_ONLY` · `422 GROUP_NAME_REQUIRED` · `422 GROUP_TARGET_DATE_INVALID`.

---

### 3.20.10 `PUT /groups/{groupId}/privacy` — Privasi (consent)

**Auth:** Bearer + anggota (semua anggota, **bukan** host-only). Berlaku hanya untuk pemanggil sendiri. **Bawaan `true` (terlihat)** — anggota baru sudah terlihat tanpa aksi apa pun; pakai `visibilityOn:false` untuk **menyembunyikan** progres dari anggota lain. Dapat diakses **setelah bergabung**. Host tetap melihat semuanya (menyembunyikan tidak menyembunyikan dari host).

```json
{ "visibilityOn": true }
```

**Response `200 OK`:** `data` = `{ "visibilityOn": true }`.

---

### 3.20.11 `DELETE /groups/{groupId}/membership` — Keluar grup

**Auth:** Bearer + anggota. Riwayat bacaan **pribadi tidak dihapus** — hanya keanggotaan grup. Keluar **tidak menyentuh** KhatamPlan pribadi (`BR-GROUP-2`, `BR-GROUP-4`).

**Response `204 No Content`** (tanpa body).

**Error:** `409 GROUP_NOT_ACTIVE` — grup sudah `completed`/`archived`. Grup tuntas tidak bisa ditinggalkan; riwayatnya tetap utuh dan read-only.

> Host keluar: kepemilikan dialihkan ke anggota tertua (`joined_at` paling awal); bila kelompok tinggal 0 anggota → arsip.

---

### 3.20.12 `POST /groups/{groupId}/restore` — Pulihkan grup arsip

**Auth:** Bearer + anggota. Grup harus berstatus arsip.

**Response `200 OK`:** `data` = `Group` dengan `isArchived:false`. Riwayat kemajuan tetap utuh.

**Error:** `409 GROUP_NOT_ARCHIVED` · `403 GROUP_NOT_MEMBER`.

---

### 3.20.13 `GET /groups/user-search` — Cari pengguna (undang manual)

`GET /api/v1/khatam/groups/user-search?q=ais&excludeIds=u-fajar`

**Query:** `q` (kata kunci) · `excludeIds` (opsional, daftar ID yang dipisah koma untuk dibuang dari hasil).

**Response `200 OK`:** `data` = array `{ "id": "...", "name": "...", "image": "..." | null }`. Kueri kosong → `data: []` (klien menampilkan ajakan mengetik).

```json
{
  "code": "200",
  "message": "success",
  "data": [
    {
      "id": "u-aisyah",
      "name": "Aisyah",
      "image": "https://lh3.googleusercontent.com/a/abc"
    }
  ]
}
```

> `image` = URL foto profil kandidat, `null` bila belum punya foto (klien menampilkan avatar inisial). Hasil **tanpa** progres/consent (kandidat belum menjadi anggota). Setelah bergabung, anggota tampil **terlihat secara bawaan** dan dapat menyembunyikan progresnya sendiri lewat Setelan Privasi (§3.20.10).
>
> **Pengguna yang sedang aktif di grup lain tidak ditawarkan** — satu grup aktif per pengguna, jadi mereka memang tak bisa bergabung. Ini menegakkan hal yang sama dengan aturan `autoJoin` (§3.20.2): kandidat yang tak akan bisa masuk tidak ditampilkan.

---

### 3.20.14 `GET /groups/{groupId}/analytics` — Analitik grup

**Auth:** Bearer + anggota. **Read-only.** Dipakai layar **Analitik grup** (dari Detail "Perjalanan grup" atau detail riwayat).

**Query:** `month`, `year` (bulan consistency calendar) dan `weekStart=YYYY-MM-DD` (pekan untuk `weeklyActivity`). `weekStart` opsional; tanpa nilainya dipakai pekan lalu. Nilai di luar rentang grup dijepit ke pekan pertama grup atau pekan yang berakhir di `min(today, targetDate)`. Format selain `YYYY-MM-DD` ditolak `400 INVALID_REQUEST` dengan pesan `weekStart must be YYYY-MM-DD`.

**Response `200 OK`:** `data` = `GroupAnalytics`.

```json
{
  "code": "200",
  "message": "success",
  "data": {
    "progress": [
      { "date": "2026-09-05", "percent": 6 },
      { "date": "2026-10-06", "percent": 42 }
    ],
    "slots": { "done": 18, "taken": 2, "scheduled": 9, "missed": 3, "open": 2 },
    "contributions": [
      {
        "member": {
          "id": "m-1",
          "name": "Kamu",
          "hasConsent": true,
          "...": "..."
        },
        "portionsDone": 5,
        "portionsTaken": 6
      }
    ],
    "memberDetails": [
      {
        "member": {
          "id": "m-1",
          "name": "Kamu",
          "hasConsent": true,
          "...": "..."
        },
        "portionsDone": 5,
        "portionsTaken": 6,
        "versesRead": 100,
        "readings": [
          {
            "id": "slot-3",
            "verseRange": "Al-Baqarah 41 – 60",
            "start": {
              "page": 5,
              "surah": 2,
              "verse": 41,
              "juz": 1,
              "surahNameId": "Al-Baqarah",
              "surahNameArabic": "البقرة"
            },
            "end": {
              "page": 7,
              "surah": 2,
              "verse": 60,
              "juz": 1,
              "surahNameId": "Al-Baqarah",
              "surahNameArabic": "البقرة"
            },
            "verseCount": 20,
            "status": "taken",
            "date": "2026-10-06",
            "timeRange": "05:00 – 14:00"
          }
        ]
      },
      {
        "member": {
          "id": "m-4",
          "name": "Nadia",
          "hasConsent": false,
          "...": "..."
        },
        "portionsDone": 0,
        "portionsTaken": 0,
        "versesRead": 0,
        "readings": []
      }
    ],
    "currentStreak": 6,
    "longestStreak": 11,
    "averagePortionsPerDay": 1.4,
    "rangeStart": "2026-09-05",
    "rangeEnd": "2026-10-06",
    "prayerDistribution": {
      "subuh": 3600,
      "dhuha": 1200,
      "dzuhur": 1800,
      "ashar": 900,
      "maghrib": 2400,
      "isya": 3000,
      "night": 600,
      "primeTimeWindow": "isya",
      "total": { "seconds": 13500, "minutes": 225, "hours": 3.8 }
    },
    "weeklyActivity": {
      "weekRange": "5 – 11 Okt",
      "totalDuration": { "seconds": 13500, "minutes": 225, "hours": 3.8 },
      "bars": [
        {
          "day": "Sen",
          "date": "2026-10-05",
          "duration": { "seconds": 2400, "minutes": 40, "hours": 0.7 },
          "isToday": false
        },
        {
          "day": "Sel",
          "date": "2026-10-06",
          "duration": { "seconds": 3900, "minutes": 65, "hours": 1.1 },
          "isToday": true
        }
      ]
    },
    "calendar": {
      "month": 10,
      "year": 2026,
      "monthLabel": "Oktober 2026",
      "totalDuration": { "seconds": 50400, "minutes": 840, "hours": 14 },
      "activeDays": 6,
      "calendar": [
        {
          "date": "2026-10-01",
          "dayNumber": 1,
          "status": "completed",
          "duration": { "seconds": 1800, "minutes": 30, "hours": 0.5 }
        },
        {
          "date": "2026-10-02",
          "dayNumber": 2,
          "status": "missed",
          "duration": { "seconds": 0, "minutes": 0, "hours": 0 }
        },
        {
          "date": "2026-10-06",
          "dayNumber": 6,
          "status": "today",
          "duration": { "seconds": 3900, "minutes": 65, "hours": 1.1 }
        }
      ]
    }
  }
}
```

- Anggota **ber-consent** → `readings` berisi porsi yang benar-benar dipegangnya (minimal 1); UI **tidak** menampilkan kartu kosong.
- Anggota **tanpa consent** (dilihat anggota biasa) → `readings: []` + angka `0`; UI menampilkan ikon mata + "Progres disembunyikan".
- **Host** → melihat `readings`/angka **seluruh** anggota, termasuk yang tanpa consent.

> Papan giliran (`relaySlots`/`relay-slots`) **bukan** bagian gerbang consent ini: ia selalu menampilkan nama pemegang porsi. Yang dijaga consent adalah **angka progres** di analytics/roster/riwayat.

> **Jendela distribusi & aktivitas mingguan:** `prayerDistribution` dan `weeklyActivity` dihitung dari **90 hari terakhir** (bukan seluruh riwayat grup), dan `calendar` dari bulan yang dipilih. Lihat sub-tabel `PrayerDistribution`/`WeeklyActivityGroup`/`GroupCalendar` pada kamus field (§3.20.0).

**Error:** `403 GROUP_NOT_MEMBER` · `404 GROUP_NOT_FOUND`.

#### `GET /groups/{groupId}/analytics/relay/{userId}` — Rincian bacaan satu anggota

`GET /api/v1/khatam/groups/{groupId}/analytics/relay/{userId}`

Di-hit saat kartu anggota di-tap pada layar Analitik grup (§3.20.14). Merinci porsi (relay slots) **satu anggota** — bukan seluruh papan. **Read-only.**

**Auth:** Bearer + anggota grup. **Response `200 OK`:** `data` = `MemberRelayAnalytics`.

```json
{
  "code": "200",
  "message": "success",
  "data": {
    "member": {
      "id": "m-1",
      "name": "Kamu",
      "hasConsent": true,
      "isMe": true,
      "progressPercent": 83,
      "...": "..."
    },
    "readings": [
      {
        "id": "slot-3",
        "verseRange": "Al-Baqarah 41 – 60",
        "start": {
          "page": 5,
          "surah": 2,
          "verse": 41,
          "juz": 1,
          "surahNameId": "Al-Baqarah",
          "surahNameArabic": "البقرة"
        },
        "end": {
          "page": 7,
          "surah": 2,
          "verse": 60,
          "juz": 1,
          "surahNameId": "Al-Baqarah",
          "surahNameArabic": "البقرة"
        },
        "verseCount": 20,
        "status": "taken",
        "date": "2026-10-06",
        "timeRange": "05:00 – 14:00"
      }
    ],
    "portionsDone": 5,
    "portionsTaken": 6,
    "versesRead": 100
  }
}
```

| Field           | Tipe                  | Catatan                                                                       |
| --------------- | --------------------- | ----------------------------------------------------------------------------- |
| `member`        | `GroupMember`         | Anggota yang dirinci; `progressPercent` dihitung dari porsi yang dipegangnya. |
| `readings`      | array `MemberReading` | Porsi yang dipegang anggota itu (urut jadwal).                                |
| `portionsDone`  | int                   | Jumlah porsi `done` miliknya.                                                 |
| `portionsTaken` | int                   | Total porsi yang pernah/sedang dipegangnya.                                   |
| `versesRead`    | int                   | Jumlah ayat yang dibaca (lintas surah, dihitung server).                      |

> **Gerbang consent sama dengan analytics:** bagi anggota biasa, bila target `hasConsent:false` → `readings: []` + seluruh angka `0`. Pengecualian **host** dan **diri sendiri** melihat angka apa adanya.

**Error:** `403 GROUP_NOT_MEMBER` · `404 GROUP_NOT_FOUND`.

---

### 3.20.15 `GET /groups/history` — Riwayat grup (daftar)

Dipimpin tab **"Bareng"**: grup yang pernah/sedang diikuti pemanggil **selain** grup aktif (§3.20.1). Urut **paling baru dulu**.

**Auth:** Bearer. **Response `200 OK`:** `data` = array `GroupArchiveSummary`. Boleh `[]`.

```json
{
  "code": "200",
  "message": "success",
  "data": [
    {
      "group": {
        "id": "grp-ramadhan-2025",
        "name": "Khatam Ramadhan 2025",
        "mode": "estafet",
        "targetDate": "2025-04-10",
        "memberCount": 6,
        "collectiveProgressPercent": 100,
        "isArchived": true,
        "isHost": true,
        "isStarted": true,
        "members": [
          { "id": "m-1", "name": "Kamu", "hasConsent": true, "...": "..." }
        ]
      },
      "status": "completed",
      "portionsDone": 30,
      "portionsTotal": 30,
      "memberCount": 6
    }
  ]
}
```

**Error:** — (boleh `200` dengan `[]`).

---

### 3.20.16 `GET /groups/history/{groupId}` — Detail riwayat grup

Layar **Detail riwayat**: nama, label status, progres akhir, aksi "Lihat analitik grup", dan daftar anggota yang ikut. **Read-only.**

**Auth:** Bearer. **Response `200 OK`:** `data` = `{ group, summary }` — roster ada di `group.members`:

- `group` → `Group`. `group.members` = daftar anggota **lengkap** (termasuk yang sudah keluar), bukan cuplikan.
- `summary` → `GroupArchiveSummary` untuk grup ini.

```json
{
  "code": "200",
  "message": "success",
  "data": {
    "group": {
      "id": "grp-ramadhan-2025",
      "name": "Khatam Ramadhan 2025",
      "memberCount": 6,
      "...": "...",
      "members": [
        {
          "id": "m-1",
          "name": "Kamu",
          "isHost": true,
          "isMe": true,
          "hasConsent": true,
          "progressPercent": 100
        }
      ]
    },
    "summary": {
      "status": "completed",
      "portionsDone": 30,
      "portionsTotal": 30,
      "memberCount": 6
    }
  }
}
```

> Tombol **"Lihat analitik grup"** memanggil §3.20.14 dengan `groupId` yang sama; analitik tidak diduplikasi di sini.

**Error:** `404 GROUP_NOT_FOUND` · `403 NOT_GROUP_PARTICIPANT`.

---

### 3.20.17 `DELETE /groups/{groupId}` — Hapus grup permanen (hard delete)

`DELETE /api/v1/khatam/groups/grp-1?confirm=true`

**Auth:** Bearer + **host**. Menghapus grup **secara permanen**: seluruh aktivitas grup hilang — **anggota otomatis keluar, semua porsi relay dan undangan terhapus**. Berlaku pada status apa pun (lobby, berjalan, arsip, selesai). Beda dari arsip (§3.20.11/§3.20.12) yang hanya menyembunyikan dan bisa dipulihkan.

**Query:** `confirm` — **wajib** bernilai `true`. Tanpa itu → `400 INVALID_REQUEST` (mencegah terhapus karena kesalahan).

**Response `204 No Content`** (tanpa body).

> **Rencana pribadi tidak disentuh.** Jeda KhatamPlan pribadi anggota **dibiarkan apa adanya** — hard delete grup tidak melanjutkan/membatalkan jeda siapa pun. **Riwayat tidak bisa dipulihkan** setelah ini.

**Error:** `404 GROUP_NOT_FOUND` · `403 GROUP_NOT_MEMBER` · `403 GROUP_HOST_ONLY` · `400 INVALID_REQUEST` (tanpa `confirm=true`).

---

### 3.20.19 Undangan pending (diundang → Terima/Tolak)

Saat host membuat grup dengan `inviteUserIds` (§3.20.2), pengguna yang dipilih **tidak langsung menjadi anggota aktif**. Mereka masuk sebagai **undangan pending** dan menunggu keputusan sendiri. Ini memisahkan "diundang" dari "bergabung": roster host menampilkan mereka dengan `membershipStatus:"pending"` (§3.20.0), tetapi mereka **belum** dapat porsi, **belum** dihitung `memberCount`, dan **belum** bisa membuka Detail.

**Aturan kunci:**

- **Pending memesan slot?** Tidak. Kapasitas dicek **ulang saat Terima** ("first-accept wins"). Bila grup sudah penuh saat Terima → `409 GROUP_FULL`.
- **Satu grup aktif per pengguna** tetap berlaku: bila pemanggil sudah jadi anggota aktif di grup lain, Terima → `409 ALREADY_IN_ACTIVE_GROUP`.
- **Kedaluwarsa:** undangan pending berlaku **7 hari** sejak dikirim. Lewat itu dianggap hilang (`404 INVITATION_NOT_FOUND`), tanpa perlu aksi.
- **Join via kode** (§3.20.8): bila pemanggil sudah punya undangan pending untuk grup yang sama, ia diangkat jadi anggota aktif (bukan baris ganda).

#### `GET /groups/invitations` — Daftar undangan pending

`GET /api/v1/khatam/groups/invitations`

**Auth:** Bearer. **Response `200 OK`:** `data` = array `GroupInvitation` (boleh `[]`). Hanya undangan yang belum kedaluwarsa.

```json
{
  "code": "200",
  "message": "success",
  "data": [
    {
      "groupId": "grp-estafet-1",
      "groupName": "Khatam Keluarga",
      "mode": "estafet",
      "targetDate": "2026-10-06",
      "hostId": "u-host",
      "hostName": "Fahmi",
      "invitedAt": "2026-09-12T08:00:00Z",
      "expiresAt": "2026-09-19T08:00:00Z"
    }
  ]
}
```

| Field        | Tipe                  | Catatan                           |
| ------------ | --------------------- | --------------------------------- |
| `groupId`    | string                | ID grup pengundang.               |
| `groupName`  | string                | Nama grup.                        |
| `mode`       | string                | Terkunci; v1 `"estafet"`.         |
| `targetDate` | string (`YYYY-MM-DD`) | Target grup.                      |
| `hostId`     | string                | ID host.                          |
| `hostName`   | string                | Nama tampil host.                 |
| `invitedAt`  | string (RFC3339)      | Kapan undangan dikirim (UTC).     |
| `expiresAt`  | string (RFC3339)      | Kapan undangan kedaluwarsa (UTC). |

#### `POST /groups/{groupId}/invitations/accept` — Terima undangan

**Auth:** Bearer + pemanggil adalah penerima undangan pending itu. Tanpa body.

**Response `200 OK`:** `data` = `Group` terbaru dari sudut pandang penerima (ia kini `isMe`, `membershipStatus:"active"`).

**Error:** `404 GROUP_NOT_FOUND` · `404 INVITATION_NOT_FOUND` (tak ada pending / sudah kedaluwarsa) · `409 INVITE_CLOSED` (window join grup sudah lewat, atau grup `completed`/`archived`) · `409 GROUP_FULL` (grup penuh saat Terima) · `409 ALREADY_IN_ACTIVE_GROUP` (sudah aktif di grup lain).

> **Dua batas waktu berbeda.** Undangan pending kedaluwarsa **7 hari sejak dikirim** (`invitedAt`, lihat `expiresAt` di daftar undangan), sementara grup juga menutup penerimaan setelah **window join `startDate + 7 hari`**. Terima ditolak begitu **salah satu** lewat — jadi undangan yang `expiresAt`-nya masih jauh tetap ditolak `409 INVITE_CLOSED` bila window grup sudah menutup.

#### `POST /groups/{groupId}/invitations/reject` — Tolak undangan

**Auth:** Bearer + pemanggil adalah penerima undangan pending itu. Tanpa body.

**Response `204 No Content`** (tanpa body).

**Error:** `404 INVITATION_NOT_FOUND`.

---

### 3.20.20 `POST /groups/{groupId}/sessions` — Catat sesi baca grup

- **Endpoint:** `POST /api/v1/khatam/groups/{groupId}/sessions`
- **Auth:** Bearer Token + `X-Timezone`.
- **Aturan:** `BR-GROUP-11` / `BR-GROUP-12` (`docs/features/khatam-group.md` §8).

Anggota mencatat bacaan pada **porsi estafet miliknya**. Sesi yang menutup
**seluruh** ayat porsi otomatis menandai porsi `done` — inilah satu-satunya
penulis status `done`, dan yang membuat `collectiveProgressPercent` bergerak.

**Body:**

```json
{
  "slotId": "uuid-porsi",
  "start": { "surah": 2, "verse": 1 },
  "end": { "surah": 2, "verse": 20 },
  "startedAt": "2026-09-12T08:00:00Z",
  "endedAt": "2026-09-12T08:10:00Z",
  "durationSeconds": 600,
  "readingSource": "physical",
  "requestId": "uuid-opsional"
}
```

- `readingSource` **wajib**: `app` atau `physical` (`BR-CORE-10`). Nilainya hanya penanda — porsi tetap ditutup oleh aturan posisi yang sama, dan progres kolektif tidak membedakan sumber.

- `slotId` **wajib**. Porsi harus milik pemanggil (`403 NOT_YOUR_SLOT` bila bukan).
- `start` wajib; `end` opsional (tanpa `end`, sesi dihitung sejauh satu ayat).
- Posisi harus **di dalam** rentang ayat porsi, dan `start` **tidak boleh mundur**
  dari akhir sesi sebelumnya pada porsi itu (`422 INVALID_REQUEST`).
- `startedAt`/`endedAt` RFC3339. `requestId` opsional untuk idempotensi.
- `durationSeconds` **minimal 60 detik** (`422 INVALID_REQUEST` bila kurang), sama
  seperti sesi personal: porsi grup dan sesi personal menulis jenis baris yang sama
  dan keduanya dijumlahkan ke rekap, jadi keduanya memakai satu ambang.
- `startedAt` **sebaiknya selalu dikirim**: ia menentukan `activityDate` sesi —
  hari yang dipakai untuk streak dan bar analytics. Saat ini `startedAt` kosong
  masih diterima dan jatuh ke waktu sekarang, tetapi dicatat `Warn` di server:
  sesi seperti itu bisa tercatat di hari yang salah. Endpoint khatam personal
  (`POST /tracker/khatam/schedules/{id}/sessions`) sudah menolak `startedAt`
  kosong dengan `400 INVALID_REQUEST`; endpoint grup direncanakan ikut
  memperketat setelah klien dipastikan mengirim.

**Response `201 Created`:**

```json
{
  "code": "201",
  "message": "success",
  "data": {
    "session": {
      "id": "uuid-sesi",
      "groupId": "uuid-grup",
      "slotId": "uuid-porsi",
      "userId": "uuid-user",
      "start": {
        "page": 2,
        "surah": 2,
        "verse": 1,
        "juz": 1,
        "surahNameId": "Al-Baqarah",
        "surahNameArabic": "البقرة"
      },
      "end": {
        "page": 3,
        "surah": 2,
        "verse": 20,
        "juz": 1,
        "surahNameId": "Al-Baqarah",
        "surahNameArabic": "البقرة"
      },
      "startedAt": "2026-09-12T08:00:00Z",
      "endedAt": "2026-09-12T08:10:00Z",
      "duration": {
        "seconds": 600,
        "minutes": 10,
        "hours": 0.2
      },
      "createdAt": "2026-09-12T08:10:01Z"
    },
    "slot": {
      "...": "RelaySlot terkini (§3.20.4) — status menjadi done bila tertutup penuh",
      "sessionSummary": {
        "sessionCount": 1,
        "totalDuration": { "seconds": 600, "minutes": 10, "hours": 0.2 },
        "lastReadPosition": {
          "page": 3,
          "surah": 2,
          "verse": 20,
          "juz": 1,
          "surahNameId": "Al-Baqarah",
          "surahNameArabic": "البقرة"
        },
        "resumePosition": {
          "page": 3,
          "surah": 2,
          "verse": 21,
          "juz": 1,
          "surahNameId": "Al-Baqarah",
          "surahNameArabic": "البقرة"
        }
      }
    },
    "collectiveProgressPercent": 42,
    "myProgressPercent": 46
  }
}
```

`slot` & `collectiveProgressPercent` dikirim agar klien tak perlu memuat ulang papan.

> **`myProgressPercent`** adalah progres **PRIBADI pemanggil** — porsi `done` ÷ total
> porsi yang pernah/sedang dipegangnya (dibulatkan ke bawah). Rumusnya identik
> dengan `progressPercent` anggota itu di roster/Daftar (§3.20.2/§3.20.4), jadi
> angkanya konsisten dengan layar lain. Dikirim agar mobile dapat memperbarui
> progres milik pengguna secara **reaktif** setelah ia membaca, tanpa memuat ulang
> Detail.
>
> Nullability mengikuti aturan yang sama: **`null`** (bukan `0`) bila pemanggil
> belum pernah memegang porsi. Karena porsi selalu dipegang pemegang porsi saat
> sesi dicatat, angka ini praktis selalu terisi pada response sukses. Consent
> tidak menyaring angka milik sendiri (`BR-GROUP-1` hanya membatasi progres
> anggota lain).

> **`slot.resumeFrom`** (§3.20.4) berisi ayat berikutnya setelah sesi ini disimpan — kirim
> balik nilai itu sebagai `start` pada sesi berikutnya untuk melanjutkan. Bila sesi ini
> **menuntaskan** porsi (`slot.status:"done"`), `resumeFrom` bernilai `null`: tak ada lagi
> yang perlu dibaca.
>
> **`slot.sessionSummary`** (§3.20.3) ikut dikirim sebagai ringkasan porsi **setelah**
> sesi ini tersimpan, sehingga klien tak perlu memuat ulang riwayat hanya untuk
> memperbarui kartu "sesi saya" pada porsi itu. Aturan `resumePosition` di dalamnya
> sama dengan `resumeFrom`: porsi milik pemanggil dan **belum** `done` → terisi;
> sesi yang menuntaskan porsi → `resumePosition: null`.

**Efek analytics:** sesi ditulis ke rollup harian dengan `scope="group"`. Bar
mingguan/bulanan menampilkan segmen **personal** dan **grup** terpisah (bertumpuk)
pada hari yang sama; **streak pribadi tidak tersentuh** (`BR-GROUP-12`).

### 3.20.22 `GET /groups/{groupId}/relay-slots/{slotId}/sessions` — Riwayat sesi satu porsi

- **Endpoint:** `GET /api/v1/khatam/groups/{groupId}/relay-slots/{slotId}/sessions`
- **Auth:** Bearer Token.

Riwayat sesi **satu porsi** estafet, meniru `GET /tracker/khatam/schedules/{id}/sessions`
(§3.x): `slotId` berperan sebagai `scheduleId`. Sesinya dibaca dalam satu query lalu
dirangkum di memori — tanpa perulangan per porsi.

**Response `200 OK`:**

```json
{
  "code": "200",
  "message": "success",
  "data": {
    "slotId": "uuid-porsi",
    "totalSessions": 2,
    "totalDuration": { "seconds": 900, "minutes": 15, "hours": 0.3 },
    "sessionSummary": {
      "sessionCount": 2,
      "totalDuration": { "seconds": 900, "minutes": 15, "hours": 0.3 },
      "lastReadPosition": {
        "page": 2,
        "surah": 2,
        "verse": 10,
        "juz": 1,
        "surahNameId": "Al-Baqarah",
        "surahNameArabic": "البقرة"
      },
      "resumePosition": {
        "page": 2,
        "surah": 2,
        "verse": 11,
        "juz": 1,
        "surahNameId": "Al-Baqarah",
        "surahNameArabic": "البقرة"
      }
    },
    "sessions": [
      {
        "id": "uuid-sesi",
        "sessionNumber": 1,
        "startPosition": {
          "page": 2,
          "surah": 2,
          "verse": 1,
          "juz": 1,
          "surahNameId": "Al-Baqarah",
          "surahNameArabic": "البقرة"
        },
        "endPosition": {
          "page": 2,
          "surah": 2,
          "verse": 5,
          "juz": 1,
          "surahNameId": "Al-Baqarah",
          "surahNameArabic": "البقرة"
        },
        "startedAt": "2026-09-12T08:00:00Z",
        "endedAt": "2026-09-12T08:10:00Z",
        "duration": { "seconds": 600, "minutes": 10, "hours": 0.2 }
      }
    ]
  }
}
```

**Privasi (`BR-GROUP-1`):** `sessionSummary.resumePosition` hanya diisi bila porsi
milik pemanggil (sama seperti `resumeFrom` di level porsi); anggota lain mendapat
`null`. `lastReadPosition` dan daftar `sessions` mengikuti perilaku papan — menggambarkan
porsi (unit bacaan bersama), bukan aktivitas pribadi pemanggil.

**Error:** `GROUP_NOT_FOUND` / `GROUP_NOT_MEMBER` / `RELAY_SLOT_NOT_FOUND`
(lihat §3.20.18).

### 3.20.23 `GET /groups/{groupId}/relay-slots/{slotId}/share` — Share summary satu porsi

- **Endpoint:** `GET /api/v1/khatam/groups/{groupId}/relay-slots/{slotId}/share`
- **Auth:** Bearer Token; pemanggil wajib anggota aktif grup.

Payload share card **satu porsi**: konteks grup + porsi dan ringkasan sesinya. Tidak
memuat refleksi, catatan pribadi, daftar sesi mentah, atau identitas pemegang porsi.
Tidak di-gate Pro; gating gaya kartu dilakukan klien dari entitlements.

**Response `200 OK`:**

```json
{
  "code": "200",
  "message": "success",
  "data": {
    "groupId": "uuid-grup",
    "groupName": "Khatam Keluarga",
    "slotId": "uuid-porsi",
    "dayNumber": 4,
    "date": "2026-10-12",
    "timeRange": "07:00 – 09:00",
    "verseRange": "Al-Baqarah 1 – 20",
    "start": {
      "page": 22,
      "surah": 2,
      "verse": 1,
      "juz": 1,
      "surahNameId": "Al-Baqarah",
      "surahNameArabic": "البقرة"
    },
    "end": {
      "page": 23,
      "surah": 2,
      "verse": 20,
      "juz": 1,
      "surahNameId": "Al-Baqarah",
      "surahNameArabic": "البقرة"
    },
    "verseCount": 20,
    "status": "done",
    "sessionSummary": {
      "sessionCount": 3,
      "totalDuration": { "seconds": 1500, "minutes": 25, "hours": 0.4 },
      "lastReadPosition": {
        "page": 23,
        "surah": 2,
        "verse": 20,
        "juz": 1,
        "surahNameId": "Al-Baqarah",
        "surahNameArabic": "البقرة"
      },
      "resumePosition": null
    }
  }
}
```

**Privasi (`BR-GROUP-1`):** `sessionSummary.resumePosition` hanya diisi bila porsi
milik pemanggil; anggota lain mendapat `null`. `sessionSummary` tetap menggambarkan
porsi (unit bacaan bersama), bukan aktivitas pribadi pemanggil. `sessionSummary: null`
bila porsi belum punya sesi.

**Error:** `401 UNAUTHORIZED`; `403 GROUP_NOT_MEMBER`; `404 GROUP_NOT_FOUND`;
`404 RELAY_SLOT_NOT_FOUND` (lihat §3.20.18).

### 3.20.18 Error register (Khatam Bareng)

Error mengikuti envelop §0 (`{"code","message"}`). Kode-kode ini **dipetakan ke layar** di klien.

| Code                          | HTTP | Kapan                                                                                                                                         |
| ----------------------------- | ---- | --------------------------------------------------------------------------------------------------------------------------------------------- |
| `GROUP_NOT_FOUND`             | 404  | `groupId` tak ada.                                                                                                                            |
| `GROUP_NOT_MEMBER`            | 403  | Pemanggil bukan anggota.                                                                                                                      |
| `GROUP_HOST_ONLY`             | 403  | Aksi host dijalankan non-host.                                                                                                                |
| `GROUP_ALREADY_STARTED`       | 409  | Start grup yang sudah jalan.                                                                                                                  |
| `GROUP_NOT_ACTIVE`            | 409  | Aksi tulis/keluar pada grup yang sudah `completed`/`archived` (D3/D4).                                                                        |
| `GROUP_START_LOCKED`          | 409  | Start manual saat `startDate` masih di depan, **tanpa** `startNow:true`. Kirim `{"startNow":true}` untuk membatalkan jadwal & mulai sekarang. |
| `GROUP_MEMBERS_PENDING`       | 409  | Start saat masih ada anggota belum ACC (`data.pendingMembers`). Ulangi dengan `force:true` untuk menjatuhkan mereka.                          |
| `GROUP_NOT_ARCHIVED`          | 409  | Restore grup yang tidak arsip.                                                                                                                |
| `GROUP_NAME_REQUIRED`         | 422  | Nama kosong.                                                                                                                                  |
| `GROUP_START_DATE_INVALID`    | 422  | `startDate` lampau, atau tidak lebih awal dari `targetDate`.                                                                                  |
| `GROUP_TARGET_DATE_INVALID`   | 422  | Tanggal target invalid/lewat.                                                                                                                 |
| `GROUP_MODE_UNSUPPORTED`      | 422  | Mode selain `estafet`.                                                                                                                        |
| `GROUP_TIMEZONE_INVALID`      | 422  | `timezone` bukan nama IANA (mis. `"WIB"`, `"GMT+7"`). Kirim `Asia/Jakarta` dst.                                                               |
| `GROUP_RANGE_INVALID`         | 422  | Titik mulai bacaan invalid: `startJuz` di luar 1–29, `startSurah` di luar 1–78, atau keduanya diisi sekaligus.                                |
| `GROUP_EMPTY`                 | 422  | Start grup tanpa anggota minimum.                                                                                                             |
| `GROUP_HOST_LIMIT_EXCEEDED`   | 422  | Host melebihi kuota grup paketnya (Free: 1 grup).                                                                                             |
| `GROUP_FULL`                  | 409  | Melebihi kapasitas (Free 5 / Pro 50).                                                                                                         |
| `INVITE_CODE_NOT_FOUND`       | 404  | Kode undangan tak dikenal.                                                                                                                    |
| `INVITE_CLOSED`               | 409  | Undangan ditutup host / window join lewat / grup sudah selesai (completed/archived).                                                          |
| `INVITE_WINDOW_EXPIRED`       | 409  | Lewat masa berlaku.                                                                                                                           |
| `INVITE_ALREADY_CLOSED`       | 409  | Stop ulang undangan yang sudah tutup.                                                                                                         |
| `INVITATION_NOT_FOUND`        | 404  | Tak ada undangan pending (belum diundang / sudah diterima / ditolak / kedaluwarsa).                                                           |
| `ALREADY_IN_ACTIVE_GROUP`     | 409  | Terima undangan saat sudah aktif di grup lain.                                                                                                |
| `RELAY_SLOT_ALREADY_TAKEN`    | 409  | Porsi sudah dipegang.                                                                                                                         |
| `RELAY_SLOT_NOT_OPEN`         | 409  | Porsi tidak terbuka untuk relay.                                                                                                              |
| `RELAY_SLOT_NOT_FOUND`        | 404  | Porsi (`slotId`) tak ada di grup ini.                                                                                                         |
| `NOT_YOUR_SLOT`               | 403  | Catat sesi pada porsi milik anggota lain (§3.20.20).                                                                                          |
| `RELAY_SLOT_ALREADY_DONE`     | 409  | Catat sesi pada porsi yang sudah tuntas.                                                                                                      |
| `GROUP_NOT_STARTED`           | 409  | Catat sesi saat grup masih di ruang tunggu.                                                                                                   |
| `GROUP_MAX_SESSIONS_EXCEEDED` | 422  | Sesi per porsi melebihi batas (30).                                                                                                           |
| `NOT_GROUP_PARTICIPANT`       | 403  | Grup bukan bagian dari riwayat pemanggil.                                                                                                     |
| `PAUSE_QUOTA_EXCEEDED`        | 422  | Gabung dengan `pause` melebihi kuota jeda.                                                                                                    |
| `INVALID_REQUEST`             | 400  | Hapus grup (§3.20.17) tanpa `confirm=true`, `status` filter tak dikenal, `targetDate` bukan `YYYY-MM-DD`.                                     |

Sentinel legacy `GROUP_MEMBER_LIMIT_EXCEEDED`, `GROUP_INVITATION_EXPIRED`, `GROUP_INVITATION_INVALID`, `GROUP_KHATAM_HOST_PRO_REQUIRED` **tidak dipakai** lagi — digantikan kode di atas (`GROUP_MEMBER_LIMIT_EXCEEDED` → `GROUP_FULL`).

---

## 4. Reminders (`/api/v1/reminders`)

**Auth:** API Security Headers + Bearer Token.

Pengingat bacaan harian. Aturan bisnisnya `BR-REM-1` … `BR-REM-11` (`docs/core/business-rules.md` §3.1) dan `BR-PAUSE-11` (`docs/core/business-rules.md` §3.2); keputusan teknisnya `docs/features/post-mvp-technical-requirements.md` §2.

Dua catatan yang berlaku untuk seluruh area ini:

- **Zona waktu.** Header `X-Timezone` (§0.4) menentukan jam kirim dihitung. Nilainya disimpan server saat berubah, karena pengiriman terjadi di latar belakang tanpa request dari pengguna. Header yang tidak dapat diresolusi diabaikan dan nilai tersimpan dipertahankan — ia tidak pernah menghasilkan error.
- **Jam kirim.** `sendHour` adalah satu jam untuk seluruh pengingat pengguna, bukan satu jam per jenis. Free memakai jam default konfigurasi server; mengubahnya ke jam lain (custom) memerlukan Pro (`422 REMINDER_CUSTOM_SEND_HOUR_PRO_REQUIRED`). Server dapat menggesernya bila jatuh di dalam jam tenang; `effectiveSendTime` pada response adalah jam yang benar-benar akan dipakai.

  Response membawa **satu jam yang berlaku** per konsep, tanpa jam tersimpan terpisah:
  - `sendHour` — jam yang benar-benar berlaku (untuk Free = default server, untuk Pro = pilihan tersimpan).
  - `sendHourIsCustom` — `true` bila jam yang berlaku berbeda dari default server (yaitu pilihan Pro).

  Jam dihitung dari tier, bukan dipisah menjadi "tersimpan vs berlaku": pengguna downgrade yang barisnya masih memuat jam custom Pro tidak akan dikirim pada jam lama — server menjadwalkannya ulang ke default dan hanya melaporkan jam default (`sendHourIsCustom: false`).

- **Jam pengingat `behind`.** `behindSendHour` adalah jam terpisah khusus pengingat `behind` (jaring pengaman yang terpicu saat bacaan hari ini belum dibaca setelah jam kirim harian lewat). Ia bersifat Pro (karena `behind` sendiri Pro) dan wajib **lebih besar** dari `sendHour` agar selalu muncul setelah nudge harian. Bila tidak diset, server memakai default `sendHour + 2` jam (di-clamp ke `23`).
  - `behindSendHour` — jam behind yang benar-benar berlaku, **selalu berisi angka** (tidak pernah `null`). Bila pengguna tidak memilih, bernilai `sendHour + 2` (di-clamp ke `23`).
  - `behindSendHourIsCustom` — `true` bila `behindSendHour` adalah pilihan pengguna (bukan fallback default).

  Pengingat `behind` dijadwalkan dan dikirim memakai jam behind yang berlaku, bukan nilai tersimpan.

  Jam tenang tetap dapat dibaca/diubah seluruh tier.

### 4.1 Get Reminders

- **Endpoint:** `GET /api/v1/reminders`

**Response `200 OK`:**

```json
{
  "code": "200",
  "message": "success",
  "data": {
    "offerAvailable": true,
    "tier": "free",
    "maxPerDay": 1,
    "timezone": "Asia/Jakarta",
    "sendHour": 18,
    "sendHourIsCustom": false,
    "behindSendHour": 20,
    "behindSendHourIsCustom": false,
    "effectiveSendTime": "18:00",
    "shifted": false,
    "quietHours": {
      "enabled": true,
      "startMinutes": 1320,
      "endMinutes": 270,
      "startTime": "22:00",
      "endTime": "04:30"
    },
    "kinds": [
      {
        "kind": "daily",
        "isActive": true,
        "requiresPro": false,
        "availableInTier": true,
        "nextSendAt": "2026-09-29T13:00:00Z"
      },
      {
        "kind": "weekend",
        "isActive": false,
        "requiresPro": true,
        "availableInTier": false,
        "nextSendAt": null
      },
      {
        "kind": "behind",
        "isActive": false,
        "requiresPro": true,
        "availableInTier": false,
        "nextSendAt": null
      }
    ]
  }
}
```

_(Catatan: `offerAvailable` bernilai `false` selama pengguna belum pernah membuat rencana khatam — itu cara `BR-REM-1` menahan penawaran sampai rencana pertama ada. `shifted` bernilai `true` bila `effectiveSendTime` berbeda dari `sendHour` karena jam tenang. `nextSendAt` bernilai `null` bila jenis itu tidak punya jadwal berikutnya, misalnya karena tidak ada rencana aktif. Untuk `weekend`, `nextSendAt` menunjuk **Jumat berikutnya** pada jam kirim (bukan "besok"), karena pengingat akhir pekan hanya terpicu pada hari Jumat; `daily` memakai slot jam kirim berikutnya, sedangkan `behind` memakai `behindSendHour`. Contoh di atas menggambarkan pengguna Free: jam kirim default 18, dan jam behind default 20 (18+2).)_

**Error:**

| HTTP  | Code           | Kapan                                       |
| ----- | -------------- | ------------------------------------------- |
| `401` | `UNAUTHORIZED` | Header keamanan atau access token tidak sah |

### 4.2 Update Reminders

- **Endpoint:** `PATCH /api/v1/reminders`
- **Description:** Menyalakan atau memadamkan jenis pengingat dan mengubah pengaturan bersama. Semua field **opsional**: field yang tidak dikirim tidak diubah. Menyalakan jenis pertama adalah satu-satunya cara baris pengingat lahir, sehingga pengingat tidak pernah aktif dengan sendirinya (`BR-REM-1`). Saat rencana dijeda, pengingat berhenti sepenuhnya; hanya satu pesan `resume` yang dikirim ketika jeda berakhir (`BR-PAUSE-11`).

**Request Body:**

```json
{
  "sendHour": 18,
  "behindSendHour": 20,
  "timezone": "Asia/Jakarta",
  "quietHours": {
    "enabled": true,
    "startMinutes": 1320,
    "endMinutes": 270
  },
  "kinds": {
    "daily": true,
    "weekend": false
  }
}
```

**Aturan validasi:**

| Field                                    | Aturan                                                                                                                                                                                                                                                        |
| ---------------------------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `sendHour`                               | Bilangan bulat 0–23. Mengubahnya ke jam selain default server memerlukan Pro (`422 REMINDER_CUSTOM_SEND_HOUR_PRO_REQUIRED`); nilai yang sama dengan default diperlakukan idempoten. Ditolak bila jatuh di dalam jam tenang tanpa waktu layak dalam 120 menit. |
| `behindSendHour`                         | Bilangan bulat 0–23 dan wajib **lebih besar** dari `sendHour` yang berlaku. Memerlukan Pro (`422 REMINDER_CUSTOM_SEND_HOUR_PRO_REQUIRED`). Bila tidak dikirim, server memakai default `sendHour + 2` (di-clamp ke `23`).                                      |
| `timezone`                               | Nama IANA yang dapat diresolusi `time.LoadLocation`.                                                                                                                                                                                                          |
| `quietHours.startMinutes` / `endMinutes` | 0–1439. Nilai sama saat jam tenang aktif ditolak. Harus menyisakan minimal 240 menit bebas per hari.                                                                                                                                                          |
| `quietHours.enabled`                     | `false` berarti tidak ada jam tenang; `startMinutes` dan `endMinutes` diabaikan.                                                                                                                                                                              |
| `kinds.<kind>`                           | Hanya `daily`, `weekend`, `behind`. `behind` dan `weekend` ditolak di paket Gratis.                                                                                                                                                                           |

**Response `200 OK`:** bentuk `data` sama persis seperti §4.1 (termasuk `sendHourIsCustom` dan `behindSendHourIsCustom`), sehingga aplikasi dapat langsung menampilkan `effectiveSendTime` hasil pergeseran tanpa permintaan ulang. Server memvalidasi tier saat menghitung jadwal pengiriman, bukan hanya saat preferensi diubah: pengingat jenis Pro yang masih aktif pada pengguna downgrade tidak dikirim, dan jam kirim yang berlaku untuk pengguna downgrade adalah default server — bukan jam custom Pro yang tersimpan.

**Error:**

| HTTP  | Code                                       | Kapan                                                                |
| ----- | ------------------------------------------ | -------------------------------------------------------------------- |
| `400` | `REMINDER_SEND_HOUR_INVALID`               | `sendHour` di luar 0–23                                              |
| `400` | `REMINDER_BEHIND_HOUR_INVALID`             | `behindSendHour` di luar 0–23 atau tidak lebih besar dari `sendHour` |
| `400` | `REMINDER_TIMEZONE_INVALID`                | `timezone` bukan nama IANA yang sah                                  |
| `400` | `REMINDER_QUIET_HOURS_INVALID`             | Jam tenang tidak sah, atau awal sama dengan akhir saat aktif         |
| `400` | `REMINDER_KIND_INVALID`                    | `kinds` memuat jenis yang tidak dikenal                              |
| `409` | `REMINDER_PLAN_REQUIRED`                   | Pengingat dinyalakan sebelum pengguna pernah membuat rencana         |
| `422` | `REMINDER_QUIET_HOURS_TOO_LONG`            | Jam tenang menyisakan kurang dari 240 menit bebas per hari           |
| `422` | `REMINDER_SEND_HOUR_CONFLICTS_QUIET_HOURS` | `sendHour` di dalam jam tenang tanpa waktu layak dalam 120 menit     |
| `422` | `REMINDER_TIER_REQUIRED`                   | Jenis Pro (`weekend`/`behind`) dinyalakan di paket Gratis            |
| `422` | `REMINDER_CUSTOM_SEND_HOUR_PRO_REQUIRED`   | `sendHour` custom dinyalakan di paket Gratis                         |
| `422` | `REMINDER_DAILY_LIMIT_EXCEEDED`            | Jumlah jenis yang dinyalakan melampaui batas paket                   |

### 4.3 Disable Reminders (One Step)

- **Endpoint:** `POST /api/v1/reminders/disable`
- **Rate-limited:** Ya (60 req/min)
- **Description:** Memadamkan pengingat dalam satu langkah. Dipakai oleh aksi "matikan" di dalam notifikasi itu sendiri (`BR-REM-6`), sehingga tidak memerlukan pembacaan keadaan lebih dulu. Body boleh dikosongkan untuk memadamkan seluruh jenis. Idempoten: memanggilnya berkali-kali menghasilkan keadaan yang sama, dan tidak pernah mengembalikan error bila pengingatnya memang sudah padam.

**Request Body (opsional):**

```json
{
  "kind": "daily"
}
```

_(Catatan: `kind` opsional. Bila kosong atau body tidak dikirim, seluruh jenis pengingat pengguna dipadamkan.)_

**Response `200 OK`:**

```json
{
  "code": "200",
  "message": "Success disable reminders"
}
```

**Error:**

| HTTP  | Code                    | Kapan                             |
| ----- | ----------------------- | --------------------------------- |
| `400` | `REMINDER_KIND_INVALID` | `kind` diisi tetapi tidak dikenal |

### 4.4 Register Device

- **Endpoint:** `POST /api/v1/reminders/devices`
- **Rate-limited:** Ya (60 req/min)
- **Description:** Mendaftarkan atau menyegarkan token push perangkat. Aman dipanggil berulang: token yang sama hanya menempati satu baris, dan bila perangkat berganti akun, barisnya berpindah ke pengguna yang mendaftarkannya.

**Request Body:**

```json
{
  "token": "eXaMpLe-FCM-registration-token",
  "platform": "android",
  "deviceId": "optional-install-id"
}
```

_(Catatan: `deviceId` opsional dan hanya untuk membedakan beberapa pemasangan pada satu pengguna. `platform` bernilai `android`, `ios`, atau `web`.)_

**Response `200 OK`:**

```json
{
  "code": "200",
  "message": "Success register device"
}
```

**Error:**

| HTTP  | Code                             | Kapan                                                         |
| ----- | -------------------------------- | ------------------------------------------------------------- |
| `400` | `INVALID_REQUEST`                | `token` kosong, atau `platform` di luar himpunan yang dikenal |
| `422` | `REMINDER_DEVICE_LIMIT_EXCEEDED` | Jumlah perangkat aktif pengguna melampaui batas               |

### 4.5 Unregister Device

- **Endpoint:** `DELETE /api/v1/reminders/devices`
- **Description:** Menonaktifkan token perangkat, misalnya saat pengguna keluar dari akun. Token dikirim pada body, bukan pada query string, supaya ia tidak ikut tercatat di log akses server. Token yang tidak dikenal tetap dijawab `200`.

**Request Body:**

```json
{
  "token": "eXaMpLe-FCM-registration-token"
}
```

**Response `200 OK`:**

```json
{
  "code": "200",
  "message": "Success unregister device"
}
```

**Error:**

| HTTP  | Code              | Kapan                                |
| ----- | ----------------- | ------------------------------------ |
| `400` | `INVALID_REQUEST` | `token` kosong atau body tidak valid |

_(Catatan: `DELETE` di sini membawa body. Klien HTTP yang tidak mengizinkannya harus diaktifkan secara eksplisit — token sengaja tidak dipindahkan ke query string karena query string ikut tercatat di log akses server.)_

### 4.6 Record Reminder Opened

- **Endpoint:** `POST /api/v1/reminders/:id/opened`
- **Description:** Mencatat bahwa pengingat dibuka, untuk metrik kegunaan `BR-REM-11`. `:id` adalah `reminderLogId` yang dikirim pada payload push (§4.7). Berguna hanya bila dicatat dalam 24 jam setelah pengiriman.
- **Auth:** API Security Headers + Bearer Token.

**Request Body (opsional):**

```json
{
  "openedAt": "2026-09-29T13:10:00Z",
  "source": "push_tap"
}
```

_(Catatan: kedua field opsional. `openedAt` berdefault waktu server; `source` berdefault `push_tap` dan boleh bernilai `app_open`.)_

**Response `204 No Content`**

_(Catatan: endpoint ini **tidak pernah** mengembalikan `404`, juga tidak pernah `4xx` karena pengingatnya sudah kedaluwarsa atau sudah pernah dicatat. `204` diberikan tanpa syarat, sehingga tidak ada cara memakai endpoint ini untuk menebak keberadaan data, dan aplikasi tidak perlu menangani kasus "terlambat mencatat".)_

**Error:**

| HTTP  | Code              | Kapan                                                                        |
| ----- | ----------------- | ---------------------------------------------------------------------------- |
| `400` | `INVALID_REQUEST` | `openedAt` bukan format RFC3339, atau `source` di luar `push_tap`/`app_open` |

### 4.7 Push Payload Reference

Bentuk pesan yang dikirim server lewat FCM. Ini bukan endpoint, tetapi bagian dari kontrak karena aplikasi harus menanganinya.

```json
{
  "notification": {
    "title": "Waktunya membaca",
    "body": "Hari ini 4 halaman, mulai dari Al-Baqarah:255."
  },
  "data": {
    "kind": "daily",
    "reminderLogId": "3f7c1e9a-1234-5678-90ab-cdef12345678"
  }
}
```

_(Catatan: teks pesan disusun server seluruhnya dan tidak boleh disusun ulang aplikasi — bahasa yang mengundang dijaga di satu tempat (`BR-REM-5`), dan isinya tidak pernah memuat catatan tadabbur atau refleksi (`BR-REM-7`). `reminderLogId` dikirim balik lewat §4.6 saat notifikasi diketuk. Aksi "matikan" pada notifikasi memakai `kind` untuk memanggil §4.3 tanpa membaca keadaan lebih dulu. `data` sengaja hanya memuat dua pengenal ini; `planId` tidak dikirim, dan aplikasi yang membutuhkannya mengambilnya dari endpoint rencana.)_

---

## 5. Notifications (`/api/v1/notifications`)

**Auth:** API Security Headers + Bearer Token.

Pusat pemberitahuan: riwayat apa saja yang pernah dikatakan Qurafy kepada pengguna. Aturan bisnisnya `BR-NOTIF-1` … `BR-NOTIF-12` (`docs/core/business-rules.md` §7); keputusan teknisnya `docs/features/post-mvp-technical-requirements.md` §4.

Dua catatan yang berlaku untuk seluruh area ini:

- **Daftar bersifat pasif.** Setiap pemberitahuan tercatat di sini walaupun push-nya tertunda, tertahan jam tenang, atau tidak mungkin dikirim karena pengguna tidak punya perangkat aktif (`BR-NOTIF-2`). Yang tidak pernah muncul adalah pemberitahuan yang tidak pernah terjadi.
- **Urutan rute penting.** `/unread-count`, `/read-all`, dan `/preferences` harus terdaftar **sebelum** `/:id`, atau router akan memperlakukannya sebagai id. Pola yang sama sudah dipakai pada `/saved-verses/status` yang mendahului `/saved-verses/:id`.

### 5.1 Get Notifications

- **Endpoint:** `GET /api/v1/notifications`
- **Description:** Daftar pemberitahuan milik pengguna, terbaru lebih dulu. Terpaginasikan.

**Query Parameters:**

| Nama         | Tipe    | Wajib | Keterangan                                                                                                |
| ------------ | ------- | ----- | --------------------------------------------------------------------------------------------------------- |
| `page`       | integer | tidak | Berdefault `1`.                                                                                           |
| `limit`      | integer | tidak | Berdefault `10`, maksimum `50`.                                                                           |
| `category`   | string  | tidak | `reminder`, `pencapaian`, `hikmah`, `recap`, atau `kelompok`. Bila kosong, seluruh kategori dikembalikan. |
| `unreadOnly` | boolean | tidak | Bila `true`, hanya yang belum dibaca.                                                                     |

**Response `200 OK`:**

```json
{
  "code": "200",
  "message": "success",
  "data": [
    {
      "id": "6f1c9d2e-1234-5678-90ab-cdef12345678",
      "category": "pencapaian",
      "kind": "khatam_completed",
      "title": "Khatam!",
      "body": "Kamu menyelesaikan seluruh jadwal rencanamu.",
      "payload": {
        "category": "pencapaian",
        "planId": "f8c3b2a1-1234-5678-90ab-cdef12345678"
      },
      "isRead": false,
      "createdAt": "2026-09-29T13:04:11Z",
      "readAt": null
    },
    {
      "id": "a74e1b30-1234-5678-90ab-cdef12345678",
      "category": "hikmah",
      "kind": "daily_verse",
      "title": "Mutiara Ayat Hari Ini",
      "body": "Dan bersegeralah kamu kepada ampunan Tuhanmu…",
      "payload": {
        "category": "hikmah",
        "verseKey": "3:133",
        "verseDate": "2026-09-29"
      },
      "isRead": true,
      "createdAt": "2026-09-29T05:00:00Z",
      "readAt": "2026-09-29T05:12:40Z"
    },
    {
      "id": "b81f2c47-1234-5678-90ab-cdef12345678",
      "category": "recap",
      "kind": "weekly_recap",
      "title": "📈 Rekap mingguanmu siap",
      "body": "Pekan 21 - 27 Sep 2026: 5 hari membaca, 32 halaman, 90 menit. Buka untuk melihat rinciannya.",
      "payload": {
        "category": "recap",
        "kind": "weekly_recap",
        "weekStart": "2026-09-21"
      },
      "isRead": false,
      "createdAt": "2026-09-28T06:00:00Z",
      "readAt": null
    }
  ],
  "pagination": {
    "page": 1,
    "limit": 10,
    "totalItems": 42,
    "totalPages": 5,
    "hasNextPage": true
  }
}
```

_(Catatan: `payload` memuat peta `data` yang sama dengan yang dibawa push (§5.7), sehingga logika tautan dalam aplikasi untuk daftar dan untuk ketukan notifikasi adalah kode yang sama. `kind` bernilai salah satu dari `daily`, `weekend`, `behind`, `resume`, `first_plan`, `khatam_completed`, `streak_7`, `streak_30`, `streak_100`, `juz_5`, `juz_10`, `juz_15`, atau `daily_verse`. Teks `title` dan `body` dibekukan saat pemberitahuan dibuat, sehingga riwayat tidak pernah berubah kalimatnya ketika katalog teks diperbarui. Khusus `khatam_completed`, bentuk `body` mengikuti titik mulai rencana: "dari halaman pertama sampai halaman terakhir Al-Qur'an" bila rencana dimulai di Al-Fatihah 1:1, atau "dari <nama surah> sampai halaman terakhir Al-Qur'an" bila dimulai di tempat lain. Bentuk `title` dan skema `payload` tidak berubah.)_

**Error:**

| HTTP  | Code                            | Kapan                                                                                           |
| ----- | ------------------------------- | ----------------------------------------------------------------------------------------------- |
| `400` | `NOTIFICATION_CATEGORY_INVALID` | `category` di luar nilai yang dikenal (`reminder`, `pencapaian`, `hikmah`, `recap`, `kelompok`) |
| `401` | `UNAUTHORIZED`                  | Header keamanan atau access token tidak sah                                                     |

### 5.2 Update Notification

- **Endpoint:** `PATCH /api/v1/notifications/:id`
- **Description:** Menandai satu pemberitahuan sudah dibaca atau belum dibaca. `:id` adalah `id` dari §5.1.

**Request Body:**

```json
{
  "isRead": true
}
```

**Response `204 No Content`**

_(Catatan: `204` diberikan tanpa syarat, termasuk untuk id yang tidak dikenal, id milik pengguna lain, atau id yang bukan UUID. Alasannya sama dengan §4.6: aplikasi tidak punya cara memakai perbedaan itu, dan `404` versus `204` akan membuat endpoint ini dapat dipakai untuk menebak keberadaan pemberitahuan milik orang lain. Karena itu **tidak ada** kode galat `NOTIFICATION_NOT_FOUND` — ketiadaannya disengaja. Menandai terbaca tidak pernah mengubah apa pun bagi pengguna lain, termasuk pada mutiara ayat yang isinya sama untuk semua orang (`BR-NOTIF-12`).)_

**Error:**

| HTTP  | Code              | Kapan                                                 |
| ----- | ----------------- | ----------------------------------------------------- |
| `400` | `INVALID_REQUEST` | Body bukan JSON yang sah, atau `isRead` bukan boolean |

### 5.3 Mark All Read

- **Endpoint:** `POST /api/v1/notifications/read-all`
- **Description:** Menandai seluruh pemberitahuan pengguna sebagai terbaca. Body boleh kosong; bila memuat `category`, hanya kategori itu yang ditandai.

**Request Body:**

```json
{
  "category": "pencapaian"
}
```

**Response `200 OK`:**

```json
{
  "code": "200",
  "message": "success",
  "data": {
    "updatedCount": 7,
    "unreadCount": 3
  }
}
```

_(Catatan: `updatedCount` adalah jumlah baris yang benar-benar berubah, sehingga pemanggilan kedua mengembalikan `0` dan endpoint ini jujur tentang sifat idempotennya. `unreadCount` adalah sisa belum dibaca pengguna di seluruh kategori, supaya aplikasi dapat menyetel lencananya tanpa permintaan lanjutan.)_

**Error:**

| HTTP  | Code                            | Kapan                                                                                           |
| ----- | ------------------------------- | ----------------------------------------------------------------------------------------------- |
| `400` | `NOTIFICATION_CATEGORY_INVALID` | `category` di luar nilai yang dikenal (`reminder`, `pencapaian`, `hikmah`, `recap`, `kelompok`) |

### 5.4 Unread Count

- **Endpoint:** `GET /api/v1/notifications/unread-count`
- **Description:** Jumlah pemberitahuan yang belum dibaca, dipecah per kategori. Dipakai untuk lencana lonceng, yang harus tampil saat aplikasi dibuka tanpa perlu memuat daftarnya lebih dulu.

**Response `200 OK`:**

```json
{
  "code": "200",
  "message": "success",
  "data": {
    "total": 12,
    "byCategory": {
      "reminder": 3,
      "pencapaian": 4,
      "hikmah": 5
    }
  }
}
```

_(Catatan: `byCategory` disertakan karena aplikasi menampilkan tiga tab dan membutuhkan lencana per tab, bukan hanya totalnya. Endpoint ini sengaja berdiri sendiri alih-alih menumpang pada §5.1, karena memaksanya lewat daftar berarti aplikasi harus memuat satu halaman penuh beserta seluruh isinya hanya untuk menggambar satu angka.)_

### 5.5 Get Notification Preferences

- **Endpoint:** `GET /api/v1/notifications/preferences`

**Response `200 OK`:**

```json
{
  "code": "200",
  "message": "success",
  "data": {
    "hikmahEnabled": true,
    "hikmahEffectiveSendTime": "05:00",
    "pencapaianEnabled": true,
    "groupEnabled": true,
    "quietHours": {
      "enabled": true,
      "startMinutes": 1320,
      "endMinutes": 270,
      "startTime": "22:00",
      "endTime": "04:30"
    }
  }
}
```

_(Catatan: `hikmahEnabled` berdefault `true` — mutiara ayat menyala sendiri sejak pemasangan, berbeda dari pengingat (`BR-NOTIF-10`). Jam kirimnya **tetap** untuk semua pengguna: pukul **05:00 waktu lokal** pembaca, sehingga tidak ada lagi pilihan jam per pengguna. `hikmahEffectiveSendTime` adalah jam yang benar-benar akan dipakai hari ini setelah pergeseran jam tenang, dengan bentuk yang sama seperti `effectiveSendTime` pada §4.1. `groupEnabled` berdefault `true` untuk **semua tier** dan menyala/mematikan seluruh kategori `kelompok` sekaligus — bukan per jenis event (`BR-NOTIF-14`); mematikannya tidak memengaruhi pengingat bacaan pribadi. `quietHours` adalah jendela milik pengaturan pengingat yang sama; ia tidak pernah disimpan ulang di sini, sehingga kedua endpoint selalu menampilkan angka yang identik.)_

### 5.6 Update Notification Preferences

- **Endpoint:** `PATCH /api/v1/notifications/preferences`
- **Description:** Mengubah sakelar mutiara ayat, pencapaian, dan kelompok. Semua field **opsional**: field yang tidak dikirim tidak diubah. Endpoint ini juga yang dipanggil aksi "matikan" dari dalam pemberitahuan mutiara ayat, sehingga pembisuan berjalan satu langkah (`BR-NOTIF-10`).

**Request Body:**

```json
{
  "hikmahEnabled": false,
  "pencapaianEnabled": true,
  "groupEnabled": false
}
```

**Response `200 OK`:** bentuk yang sama dengan §5.5.

**Error:** hanya `401 UNAUTHORIZED` dari autentikasi. Tidak ada kesalahan validasi jam kirim lagi, karena jam mutiara ayat tetap pukul 05:00 lokal dan bukan pilihan pengguna.

### 5.7 Push Payload Reference

Bentuk pesan pemberitahuan sistem yang dikirim server lewat FCM. Ini bukan endpoint, tetapi bagian dari kontrak karena aplikasi harus menanganinya.

```json
{
  "notification": {
    "title": "Mutiara Ayat Hari Ini",
    "body": "Dan bersegeralah kamu kepada ampunan Tuhanmu…"
  },
  "data": {
    "category": "hikmah",
    "kind": "daily_verse",
    "notificationId": "a74e1b30-1234-5678-90ab-cdef12345678",
    "verseKey": "3:133"
  }
}
```

_(Catatan: `category` adalah yang membuat aksi "matikan" pada notifikasi bekerja tanpa membaca keadaan lebih dulu — ia memanggil §5.6 dengan `hikmahEnabled: false`. `notificationId` dikirim balik lewat §5.2 saat pemberitahuan dibuka. Teks pesan disusun server seluruhnya dan tidak boleh disusun ulang aplikasi. Pemberitahuan sistem tidak pernah memuat ajakan berlangganan, angka yang memeringkat, atau perbandingan dengan pengguna lain (`BR-NOTIF-11`), dan tidak pernah memuat catatan tadabbur, refleksi, alasan jeda, maupun nama rencana (`BR-NOTIF-4`).)_

_(Catatan: pengingat tetap memakai payload pada §4.7 dan `reminderLogId`, bukan `notificationId`. Keduanya jalur terpisah dan tidak boleh tertukar.)_

_(Catatan Android: server memposting lewat channel notifikasi `qurafy_reminders` untuk pengingat, dan `qurafy_notifications` untuk mutiara ayat serta pencapaian. Aplikasi **wajib mendaftarkan kedua channel itu** (id-nya bagian dari kontrak ini); kalau tidak, FCM memakai channel bawaannya, yang importance dan suaranya tidak dikontrol aplikasi.)_

---

## 6. User Settings (`/api/v1/settings`)

**Auth:** API Security Headers + Bearer Token.

### 6.1 Get User Settings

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
    "arabicFontSize": 36,
    "arabicFontFamily": "indopak",
    "recitationId": 7,
    "showTranslation": true,
    "showTransliteration": true,
    "showTajweed": false,
    "mushafTheme": "classic",
    "language": "id",
    "gender": null,
    "dailyTargetMinutes": null,
    "haidEnabled": false,
    "haidQuranNotice": true,
    "periodLengthDays": null,
    "profileOnboardingCompleted": false,
    "updatedAt": "2026-09-06T15:00:00Z"
  }
}
```

### 6.2 Update User Settings

- **Endpoint:** `PATCH /api/v1/settings`

**Request:**

```json
{
  "theme": "dark",
  "readerMode": "mushaf",
  "arabicFontSize": 28,
  "arabicFontFamily": "uthmanic",
  "recitationId": 7,
  "showTranslation": true,
  "showTransliteration": false,
  "showTajweed": true,
  "mushafTheme": "krem",
  "language": "id",
  "gender": "female",
  "dailyTargetMinutes": 45,
  "periodLengthDays": 5,
  "profileOnboardingCompleted": true
}
```

**Response `200 OK`:**

```json
{
  "code": "200",
  "message": "Success update user settings"
}
```

**Validasi Nilai (camelCase):**

- `theme`: `"light"`, `"dark"`, atau `"system"`
- `readerMode`: `"verse"` atau `"mushaf"`
- `arabicFontSize`: integer dalam rentang **`24` s/d `52`**
- `arabicFontFamily`: `"scheherazade"`, `"uthmanic"`, `"indopak"`, atau `"amiri"`
- `recitationId`: integer positif
- `showTranslation`: boolean
- `showTransliteration`: boolean
- `showTajweed`: boolean
- `mushafTheme`: `"classic"`, `"zaitun"`, `"krem"`, `"gading"`, `"sutra"`, `"zamrud"`, `"marun"`, atau `"nila"`. `krem`/`gading`/`sutra`/`zamrud`/`marun`/`nila` hanya untuk paket Pro — pengguna Free mendapat `422 MUSHAF_THEME_PRO_REQUIRED`
- `language`: `"id"` atau `"en"`. Bahasa teks yang digenerate server (push, reminder, pemberitahuan, pesan error). Nilai lain ditolak `400 INVALID_REQUEST`. Untuk respons sinkron, header `Accept-Language` pada request itu menang atas nilai ini; untuk push, nilai inilah yang dipakai. Pengguna lama otomatis bernilai `"id"`.
- `gender`: `"male"`, `"female"`, atau `null` (menghapus jawaban). Pengguna lama bernilai `null`. Nilai lain ditolak `400 INVALID_REQUEST`.
- `dailyTargetMinutes`: integer **`5` s/d `240`**, atau `null` (menghapus; Analytics memakai default 20). Nilai lain ditolak `400 INVALID_REQUEST`. Perubahan field ini membuang cache Analytics pengguna, dan `weekly.dailyTargetMinutes` serta `isTargetMet` (`menit personal >=target` ATAU jadwal khatam selesai) mengikuti angka ini.
- `haidEnabled`: boolean, default `false` (sakelar fitur tracker haid di perangkat ini).
- `haidQuranNotice`: boolean, default `true` (pemberitahuan lembut baca Quran saat haid).
- `profileOnboardingCompleted`: boolean, default `false`. Flag onboarding profil disimpan di server per akun (bukan per perangkat) sehingga akun berbeda di perangkat yang sama punya status onboarding masing-masing. Aplikasi mengirim `true` saat selesai/lewati onboarding profil dan membaca nilai ini di GET untuk menentukan perlu tidaknya overlay tampil. Nilai non-boolean ditolak `400 INVALID_REQUEST`.
- `periodLengthDays`: integer **`3` s/d `10`**, atau `null` (menghapus; server memakai default 7). Lama haid yang dipakai menghitung H = `startedOn + periodLengthDays - 1` untuk periode aktif, `expectedEndOn`, dan push pengingat hari H. Nilai lain ditolak `400 INVALID_REQUEST`.

### 6.3 User Timezone (`/api/v1/me/timezone`)

**Auth:** API Security Headers + Bearer Token.

Timezone pengguna disimpan di level user (tabel `users`), terpisah dari preferensi tampilan di `/settings`. Mobile memanggil endpoint ini saat pengguna mengizinkan akses lokasi.

#### `GET /api/v1/me/timezone`

**Response `200 OK`:**

```json
{
  "code": "200",
  "message": "success",
  "data": {
    "userId": "a3b8c9d0-1234-5678-90ab-cdef12345678",
    "timezone": "Asia/Jakarta"
  }
}
```

#### `PUT /api/v1/me/timezone`

**Request:**

```json
{
  "timezone": "Asia/Makassar"
}
```

**Response `200 OK`:**

```json
{
  "code": "200",
  "message": "success",
  "data": {
    "userId": "a3b8c9d0-1234-5678-90ab-cdef12345678",
    "timezone": "Asia/Makassar"
  }
}
```

> `timezone` adalah nama zona waktu IANA (misal `Asia/Jakarta`, `Asia/Makassar`, `Asia/Jayapura`). Nilai kosong atau tidak valid ditolak (`400`). Default bila belum pernah diset adalah `Asia/Jakarta`.

### 6.4 `DELETE /api/v1/me` — Hapus akun permanen

**Auth:** API Security Headers + Bearer Token.

```http
DELETE /api/v1/me?confirm=true
```

Menghapus akun pengguna **secara permanen dan tanpa pemulihan**: baris `users` dihapus, dan seluruh data miliknya ikut terhapus lewat `ON DELETE CASCADE` — rencana khatam, jadwal, sesi bacaan, habit, simpanan ayat, pengaturan, langganan, milestone, pengingat, perangkat, dan notifikasi. Sesi refresh token juga ikut terhapus. Record Firebase Auth pengguna dihapus setelah data database terhapus.

- **Query:** `confirm` **wajib** bernilai `true`. Tanpa itu → `400 INVALID_REQUEST`.
- **Grup Khatam:** grup yang **di-host** pengguna ikut terhapus permanen untuk semua anggota. Grup tempat pengguna hanya menjadi anggota: keanggotaannya hilang, grup tetap ada untuk anggota lain.
- **Response `204 No Content`** tanpa body.

**Error:**

| Kode                    | HTTP | Kondisi                                               |
| ----------------------- | ---- | ----------------------------------------------------- |
| `INVALID_REQUEST`       | 400  | `confirm` tidak bernilai `true`.                      |
| `UNAUTHORIZED`          | 401  | Bearer token tidak ada / tidak valid / sudah dicabut. |
| `ACCOUNT_DELETE_FAILED` | 500  | Penghapusan baris user gagal di database.             |

> Ini satu-satunya jalur yang menghapus riwayat bacaan (`BR-ACCT-1`, pengecualian `BR-CORE-2`). Setelah `204`, access token yang dipakai langsung masuk daftar cabut; klien wajib membersihkan token lokal dan tidak mencoba refresh.

---

### 6.4 Haid Tracker (`/api/v1/me/haid`)

**Auth:** Bearer Token untuk semua endpoint. **Privasi:** body dan query request pada prefix `/api/v1/me/haid` tidak pernah dicatat di access log; yang tersimpan hanya tanggal siklus, status selesai, pilihan plan, status kirim pengingat, dan catatan opsional.

| Endpoint | Isi |
| --- | --- |
| `GET /api/v1/me/haid/periods` | `{ "periods": [Period], "summary": Summary }` urut `startedOn` terbaru |
| `GET /api/v1/me/haid/summary` | `Summary` saja |
| `POST /api/v1/me/haid/periods` | Body `{ "startedOn": "YYYY-MM-DD", "endedOn"?: "YYYY-MM-DD", "note"?: "..." }` → `201` + `Period`. `startedOn` sama mengembalikan baris yang ada (idempoten). Mulai haid tidak menggeser rencana khatam |
| `PATCH /api/v1/me/haid/periods/{id}` | Body parsial `{ "startedOn"?, "endedOn"?: "YYYY-MM-DD"\|null, "note"?: "..."\|null, "planChoice"?: "keep"\|"shift", "resumeOn"?: "today"\|"tomorrow" }` → `200` + `Period`. Saat transisi periode terbuka → selesai (`endedOn` bertanggal), `planChoice` **wajib** dikirim; `resumeOn` opsional (default `tomorrow`) |
| `DELETE /api/v1/me/haid/periods/{id}` | `200` data `null` |

```json
// Period
{ "id": "uuid", "startedOn": "2026-12-12T00:00:00Z", "endedOn": null, "note": null,
  "expectedEndOn": "2026-12-16T00:00:00Z", "createdAt": "...", "updatedAt": "..." }
// Summary
{ "completedPeriods": 2, "averageCycleDays": 28, "averagePeriodDays": 5,
  "predictedStartFrom": "2027-01-07T00:00:00Z", "predictedStartTo": "2027-01-11T00:00:00Z",
  "activePeriodId": null, "periodLengthDays": 5, "activeExpectedEndOn": null }
```

Aturan: tanggal harus `YYYY-MM-DD`, tidak di masa depan, `endedOn >= startedOn`; `note` maks 500 karakter; hanya boleh satu periode terbuka (kalau masih ada → `409 HAID_PERIOD_ACTIVE`); `startedOn` ganda → `409 HAID_PERIOD_EXISTS` (kecuali POST idempoten mengembalikan baris yang ada). Periode **tidak** otomatis selesai pada H — tetap terbuka sampai user menandai selesai (`endedOn` = tanggal klik) dan boleh melewati H. H = `startedOn + periodLengthDays - 1` dihitung server dengan `periodLengthDays` dari settings (default 7 bila `null`); `Period.expectedEndOn` memuat H, `Summary.periodLengthDays` memuat nilai efektif, dan `Summary.activeExpectedEndOn` memuat H periode terbuka (null bila tidak ada). Prediksi butuh minimal dua siklus selesai: `averageCycleDays` = rata-rata jarak antar-awal siklus selesai dibatasi 21–40 hari, `predictedStartFrom`/`predictedStartTo` = ±2 hari dari awal terakhir + rata-rata; sebelum itu field prediksi `null`. `averagePeriodDays` = rata-rata lama haid siklus selesai (atau `null`).

**Selesai haid dan penyesuaian rencana:** saat user memilih selesai, aplikasi wajib mengirim `planChoice` pada PATCH yang mengisi `endedOn`:
- `keep`: `targetDate` tetap; hari haid `[startedOn, endedOn]` menjadi libur, jadwal setelah haid mengikuti tanggal target awal (bacaan tersisa disusun ulang mulai `resumeOn`).
- `shift`: `targetDate` dimundurkan sebesar durasi aktual inklusif `endedOn - startedOn + 1` hari; jadwal disusun ulang mulai `resumeOn`.
- `resumeOn` (opsional, hanya berlaku saat periode ditutup): `today` = jadwal khatam dibangun ulang mulai tanggal selesai haid (`endedOn`, hari ini); `tomorrow` = mulai `endedOn + 1` (default bila field tidak dikirim/null/kosong). Nilai lain ditolak `400 HAID_RESUME_ON_INVALID`. Saat reopen (`endedOn: null`) field ini diabaikan. Hari haid yang sudah lewat dan tidak punya baris jadwal tetap tampil sebagai status konsistensi `"haid"`; bila `today` dipilih, tanggal `endedOn` punya baris jadwal sehingga tidak dianggap libur.

Penyesuaian hanya diterapkan ke rencana `active` milik user (no-op bila tidak ada rencana aktif), idempoten per periode (retry PATCH yang sama atau menyelesaikan ulang periode yang pernah diterapkan tidak menggeser dua kali), dan tidak membatalkan jadwal yang sudah `completed` atau punya sesi bacaan/refleksi. Selama periode terbuka, rencana membawa `haidPause` (§3.4) dan tanggal mulai `startedOn` berstatus `paused` — tidak ada `missed` dan tidak ada pergeseran target sebelum user selesai dan memilih.

**Pengingat push hari H:** server mengirim satu push FCM pada hari H pukul 08:00 waktu user (zona `users.timezone`) hanya jika periode masih terbuka; tidak dikirim bila periode sudah selesai sebelum H, tidak diulang keesokan hari, dan idempoten sekali per periode (`h_reminder_sent_at`). Channel `qurafy_reminders`; `data` push: `{ "type": "haid_pause", "periodId": "uuid", "deepLink": "qurafy://haid/pause" }`. Aplikasi menangani notifikasi lokal saat selesai lebih cepat.

**Error:** `400 INVALID_REQUEST` (body/tanggal salah format), `400 HAID_PERIOD_INVALID`, `400 HAID_NOTE_TOO_LONG`, `400 HAID_PLAN_CHOICE_REQUIRED` (selesai tanpa `planChoice`), `400 HAID_PLAN_CHOICE_INVALID` (`planChoice` bukan `keep`/`shift`), `400 HAID_RESUME_ON_INVALID` (`resumeOn` bukan `today`/`tomorrow`), `404 HAID_PERIOD_NOT_FOUND`, `409 HAID_PERIOD_ACTIVE`, `409 HAID_PERIOD_EXISTS`, `401 UNAUTHORIZED`.

## 7. Saved Verses & Bookmarks (`/api/v1/saved-verses`)

Base URL: `/api/v1/saved-verses`  
Semua endpoint mewajibkan header `Authorization: Bearer <accessToken>`.

### 7.1 List Saved Verses (Favorites & Bookmarks)

Mengambil daftar ayat yang disimpan pengguna (favorit & bookmark). Response langsung di-_join_ dan diperkaya dengan teks Arab mushaf (Uthmani, IndoPak, Imlaei), terjemahan Indonesia & Inggris, serta transliterasi agar mobile app dapat langsung me-render ayat tanpa fetch ulang.

- **Endpoint:** `GET /api/v1/saved-verses`
- **Query Params:**
  - `type` (optional): `favorite` | `bookmark`
  - `page` (optional, default: `1`): nomor halaman
  - `limit` (optional, default: `20`, max: `100`): jumlah item per halaman

**Response `200 OK`:**

```json
{
  "code": "200",
  "message": "success",
  "data": [
    {
      "id": "a3b8c9d0-1111-2222-3333-444455556666",
      "surahNumber": 2,
      "verseNumber": 286,
      "verseKey": "2:286",
      "pageNumber": 49,
      "juzNumber": 3,
      "bismillahPre": false,
      "surahName": "Al-Baqarah",
      "type": "bookmark",
      "note": "Pengingat utama saat merasa lelah menghadapi tantangan.",
      "textUthmani": "لَا يُكَلِّفُ ٱللَّهُ نَفْسًا إِلَّا وُسْعَهَا...",
      "textIndopak": "لَا يُكَلِّفُ اللهُ نَفْسًا اِلَّا وُسْعَهَا...",
      "textImlaei": "لا يكلف الله نفسا إلا وسعها...",
      "translationId": "Allah tidak membebani seseorang melainkan sesuai dengan kesanggupannya...",
      "translationEn": "Allah does not charge a soul except [with that within] its capacity...",
      "transliteration": "lā yukallifullāhu nafsan illā wus'ahā...",
      "createdAt": "2026-09-17T08:30:00Z",
      "updatedAt": "2026-09-17T08:30:00Z"
    }
  ],
  "pagination": {
    "page": 1,
    "limit": 20,
    "totalItems": 1,
    "totalPages": 1,
    "hasNextPage": false
  }
}
```

---

### 7.2 Toggle Favorite Verse (Quick Love)

Menandai atau menghapus tanda favorit pada ayat (idempotent toggle). Metadata surah & mushaf otomatis diselesaikan oleh backend.

- **Endpoint:** `POST /api/v1/saved-verses/favorite`

**Request:**

```json
{
  "surahNumber": 13,
  "verseNumber": 28
}
```

**Response `200 OK` (Ditambahkan):**

```json
{
  "code": "200",
  "message": "Ayat berhasil ditambahkan ke favorit",
  "data": {
    "id": "b4c9d0e1-2222-3333-4444-555566667777",
    "isFavorite": true,
    "surahNumber": 13,
    "verseNumber": 28
  }
}
```

**Response `200 OK` (Dihapus / Toggle Off):**

```json
{
  "code": "200",
  "message": "Ayat berhasil dihapus dari favorit",
  "data": {
    "id": null,
    "isFavorite": false,
    "surahNumber": 13,
    "verseNumber": 28
  }
}
```

---

### 7.3 Create / Upsert Bookmark & Catatan Tadabbur

Menyimpan bookmark beserta catatan refleksi/tadabbur. Jika ayat sudah pernah di-bookmark, catatan akan diperbarui (upsert).

- **Endpoint:** `POST /api/v1/saved-verses/bookmark`

**Request:**

```json
{
  "surahNumber": 2,
  "verseNumber": 286,
  "note": "Pengingat utama saat merasa lelah menghadapi tantangan."
}
```

**Response `201 Created`:**

```json
{
  "code": "201",
  "message": "success",
  "data": {
    "id": "a3b8c9d0-1111-2222-3333-444455556666",
    "surahNumber": 2,
    "verseNumber": 286,
    "verseKey": "2:286",
    "pageNumber": 49,
    "juzNumber": 3,
    "surahName": "Al-Baqarah",
    "type": "bookmark",
    "note": "Pengingat utama saat merasa lelah menghadapi tantangan.",
    "textUthmani": "لَا يُكَلِّفُ ٱللَّهُ نَفْسًا إِلَّا وُسْعَهَا...",
    "textIndopak": "لَا يُكَلِّفُ اللهُ نَفْسًا اِلَّا وُسْعَهَا...",
    "textImlaei": "لا يكلف الله نفسا إلا وسعها...",
    "translationId": "Allah tidak membebani seseorang melainkan sesuai dengan kesanggupannya...",
    "translationEn": "Allah does not charge a soul except [with that within] its capacity...",
    "transliteration": "lā yukallifullāhu nafsan illā wus'ahā...",
    "createdAt": "2026-09-17T08:30:00Z",
    "updatedAt": "2026-09-17T08:30:00Z"
  }
}
```

---

### 7.4 Update Catatan Tadabbur

Memperbarui isi catatan refleksi pada bookmark yang sudah ada.

- **Endpoint:** `PATCH /api/v1/saved-verses/bookmark/:id`

**Request:**

```json
{
  "note": "Teks catatan tadabbur yang telah diperbarui."
}
```

**Response `200 OK`:**

```json
{
  "code": "200",
  "message": "Catatan tadabbur berhasil diperbarui",
  "data": {
    "id": "a3b8c9d0-1111-2222-3333-444455556666",
    "surahNumber": 2,
    "verseNumber": 286,
    "verseKey": "2:286",
    "pageNumber": 49,
    "juzNumber": 3,
    "surahName": "Al-Baqarah",
    "type": "bookmark",
    "note": "Teks catatan tadabbur yang telah diperbarui.",
    "textUthmani": "لَا يُكَلِّفُ ٱللَّهُ نَفْسًا إِلَّا وُسْعَهَا...",
    "textIndopak": "لَا يُكَلِّفُ اللهُ نَفْسًا اِلَّا وُسْعَهَا...",
    "textImlaei": "لا يكلف الله نفسا إلا وسعها...",
    "translationId": "Allah tidak membebani seseorang melainkan sesuai dengan kesanggupannya...",
    "translationEn": "Allah does not charge a soul except [with that within] its capacity...",
    "transliteration": "lā yukallifullāhu nafsan illā wus'ahā...",
    "createdAt": "2026-09-17T08:30:00Z",
    "updatedAt": "2026-09-17T09:15:00Z"
  }
}
```

---

### 7.5 Delete Saved Verse (Favorite / Bookmark)

Menghapus simpanan ayat milik user. Mendukung 2 cara pemanggilan:

1. **Delete by ID**:
   - `DELETE /api/v1/saved-verses/:id`

2. **Delete by Verse & Surah**:
   - `DELETE /api/v1/saved-verses?surahNumber=2&verseNumber=286&type=bookmark`
   - atau via JSON body:
     ```json
     {
       "surahNumber": 2,
       "verseNumber": 286,
       "type": "bookmark"
     }
     ```
   - _Catatan: parameter `type` opsional. Jika dikosongkan, menghapus baik favorit maupun bookmark pada ayat tersebut._

**Response `200 OK`:**

```json
{
  "code": "200",
  "message": "Simpanan ayat berhasil dihapus"
}
```

---

### 7.6 Batch Verse Status Check

Mengambil seluruh nomor ayat yang difavoritkan & dibookmark pada 1 surah tertentu (digunakan oleh Reader page).

- **Endpoint:** `GET /api/v1/saved-verses/status?surahNumber=2`

**Response `200 OK`:**

```json
{
  "code": "200",
  "message": "success",
  "data": {
    "surahNumber": 2,
    "favorites": [28, 255, 286],
    "bookmarked": [286]
  }
}
```

---

---

## 8. Analytics (`/api/v1/analytics`)

### 8.1 Get Global Analytics

Satu endpoint untuk keempat tab statistik. `period` wajib dan menentukan tab sekaligus bentuk `overview` yang dikirim: `weekly` (grafik 7 hari), `monthly` (kalender + breakdown mingguan), `yearly` (12 bucket bulan), atau `allTime` (tanpa rincian rentang). Setiap respons juga membawa `summary`, `speedInsight` (rentangnya sama dengan `overview`), dan `range` tanggal yang diwakili. Field yang tidak relevan untuk tab itu **tidak dikirim**.

- **Endpoint:** `GET /api/v1/analytics`
- **Auth:** Bearer Token
- **Headers:** `X-Timezone: Asia/Jakarta` (opsional, default: Asia/Jakarta)
- **Query Parameters:**
  - `month` (integer, opsional, `1-12`, default: bulan berjalan)
  - `year` (integer, opsional, default: tahun berjalan)
  - `weekOffset` (integer, opsional, default: 0; `0` = minggu ini, `1` = minggu lalu, dst. Nilai negatif di-clamp ke 0)
  - `days` (integer, opsional, default: 35, min: 7, max: 90)
  - `recentLimit` (integer, opsional, default: 5, max: 20)
  - `period` (string, **wajib**: `week` | `month` | `year` | `all`). Memilih tab **dan** bentuk `overview` yang dikirim. `week` = minggu aktif (Senin–hari ini, atau Senin–Minggu penuh bila `weekOffset > 0`); `month` = bulan `month`/`year` terpilih; `year` = tahun kalender `year` sebagai **12 bucket bulan**; `all` = sepanjang waktu. Nilai kosong/tak dikenal dinormalisasi ke `all`. Rentang yang dipakai `speedInsight` **selalu sama** dengan rentang `overview`, jadi tab kosong menghasilkan distribusi semua `0`.

> **Backdate:** kirim `month` + `year` untuk melihat bulan lampau (mis. `?month=3&year=2025`) dan/atau `weekOffset` untuk melihat minggu lampau (mis. `?weekOffset=1`). Bulan/minggu lampau dirender sebagai periode penuh (bulan penuh / Senin–Minggu penuh), dan objek `comparison` mengikuti periode yang dipilih.

> **Prayer distribution per periode:** `speedInsight.timeDistribution` selalu mewakili rentang `period` yang diminta (mis. `?period=week&weekOffset=1` → minggu lalu, `?period=month` → bulan ini, `?period=year` → tahun ini, `?period=all` → sepanjang waktu). `week` mengikuti `weekOffset`, jadi minggu kosong menghasilkan distribusi semua 0 dan `primeTimeWindow` kosong. Tidak ada lagi mode "gabungan": periode selalu eksplisit. Dihitung dari rollup harian dalam rentang itu dengan satu query agregat terindex.

> **Bentuk respons per tab (`overview`):** `overview.type` menentukan cabang yang terisi — `weekly` (`overview.weekly`: 7 bar), `monthly` (`overview.monthly`: kalender + `weeksBreakdown`), `yearly` (`overview.yearly`: 12 bucket bulan), atau `allTime` (tanpa rincian rentang). **Field yang tidak relevan tidak dikirim sama sekali (bukan `null`)**, jadi:
>
> - `comparison` hanya ada pada `week` dan `month`.
> - `recentSessions` hanya ada pada `week`.
> - `completedPlans` hanya ada pada `all`.
> - `overview.weekly` / `overview.monthly` / `overview.yearly` hanya salah satu yang hadir.
>
> Top-level selalu berisi `period`, `range` (`{ start, end }`), `summary`, `speedInsight`, dan `overview`. Server hanya meng-query dan menghitung cabang yang dipilih, sehingga tab `week` tidak membayar 12 bucket tahunan.

> **Catatan Durasi untuk Klien Mobile:**
>
> - **Semua field durasi kini memakai objek `Duration`** berisi tiga satuan sekaligus, sehingga mobile **tidak perlu menghitung konversi apa pun**:
>   ```json
>   { "seconds": 900, "minutes": 15, "hours": 0.2 }
>   ```
> - `seconds` = total detik (sumber kebenaran); `minutes` = `round(seconds/60)` minimal 1 bila `> 0` (helper `timeutil.SecondsToMinutes`); `hours` = float **1 desimal** (`round(seconds/3600 * 10)/10`).
> - Field durasi lama (`totalReadingSeconds`, `totalDurationSeconds`, `durationSeconds`, `durationMinutes`, `groupDurationMinutes`, `groupMinutes`, `totalReadingMinutes`, `totalGroupDurationSeconds`) **dihapus**. Nama objek baru mengikuti metriknya: `totalReading`, `duration`, `totalDuration`.
> - Status `paused` pada `monthlyOverview.calendar` (dan `consistency[].status` di §3.5) menandai hari yang berada di dalam rentang jeda rencana khatam: bukan hari gagal, bukan pula hari baca. `summary.currentStreak` tidak berkurang karena jeda, dan hari jeda tidak pernah berstatus `missed`. Rentang jeda tersedia pada `plan.pauses[]` (§3.13).
>
> **Catatan Segmen Personal vs Khatam Bareng:**
>
> - Bacaan dari **Khatam Bareng** (sesi grup, §3.20.20) tercatat dengan `scope='group'`, terpisah dari personal.
> - **Bar bertumpuk (stacked)** dipakai pada `weeklyOverview.bars` dan `monthlyOverview.calendar`: `duration`/`pagesRead` = segmen **personal**, `groupDuration`/`groupPagesRead` = segmen **Khatam Bareng**. Klien menumpuk keduanya.
> - **Total** di `weeklyOverview.totalDuration`/`totalPagesRead`, `monthlyOverview.totalDuration`/`totalPagesRead`, `weeksBreakdown`, `summary`, `comparison`, dan `yearly` = **personal + group** (digabung jadi satu angka).
> - **`isTargetMet` dihitung dari segmen personal saja.** Bacaan grup tidak menandai target harian tercapai (target adalah disiplin pribadi), dan **streak pribadi tidak tersentuh** oleh bacaan grup (`BR-GROUP-12`).
> - **`summary` menjumlahkan personal + group** untuk total baca (`totalReading`, `totalPagesRead`, `totalVersesRead`, `totalSessionsCount`). Namun `currentStreak`, `longestStreak`, dan `totalActiveDays` **tetap personal** — bacaan grup bukan disiplin pribadi (`BR-GROUP-12`), jadi tidak menyentuh streak maupun hari aktif.
> - **`recentSessions` memuat juga sesi grup.** Setiap item punya field `scope` (`"personal"` | `"group"`). Untuk item grup: `planId`, `scheduleId`, dan `dayNumber` bernilai `null`/`0` (sesi grup tidak terikat `plan_schedules`) dan `title` diisi `"Khatam Bareng"`. Ini murni **tampilan riwayat**.

**Response `200 OK`:**

```json
{
  "code": "200",
  "message": "success",
  "data": {
    "period": "week",
    "range": { "start": "2026-09-15", "end": "2026-09-21" },
    "summary": {
      "totalReading": {
        "seconds": 259200,
        "minutes": 4320,
        "hours": 72
      },
      "totalPagesRead": 1812,
      "totalVersesRead": 15400,
      "totalSessionsCount": 148,
      "totalKhatamCompleted": 3,
      "totalActiveDays": 104,
      "currentStreak": 7,
      "longestStreak": 14,
      "lastActiveDate": "2026-09-18"
    },
    "overview": {
      "type": "weekly",
      "weekly": {
        "weekRange": "15 - 21 Sep 2026",
        "totalDuration": {
          "seconds": 15480,
          "minutes": 258,
          "hours": 4.3
        },
        "totalPagesRead": 86,
        "dailyTargetMinutes": 20,
        "bars": [
          {
            "day": "Sen",
            "date": "2026-09-15",
            "duration": { "seconds": 1500, "minutes": 25, "hours": 0.4 },
            "groupDuration": { "seconds": 600, "minutes": 10, "hours": 0.2 },
            "pagesRead": 10,
            "groupPagesRead": 4,
            "isTargetMet": true,
            "isToday": false
          },
          {
            "day": "Sel",
            "date": "2026-09-16",
            "duration": { "seconds": 1200, "minutes": 20, "hours": 0.3 },
            "groupDuration": { "seconds": 0, "minutes": 0, "hours": 0 },
            "pagesRead": 8,
            "groupPagesRead": 0,
            "isTargetMet": true,
            "isToday": false
          },
          {
            "day": "Rab",
            "date": "2026-09-17",
            "duration": { "seconds": 0, "minutes": 0, "hours": 0 },
            "groupDuration": { "seconds": 0, "minutes": 0, "hours": 0 },
            "pagesRead": 0,
            "groupPagesRead": 0,
            "isTargetMet": false,
            "isToday": false
          },
          {
            "day": "Kam",
            "date": "2026-09-18",
            "duration": { "seconds": 2700, "minutes": 45, "hours": 0.8 },
            "groupDuration": { "seconds": 0, "minutes": 0, "hours": 0 },
            "pagesRead": 18,
            "groupPagesRead": 0,
            "isTargetMet": true,
            "isToday": false
          },
          {
            "day": "Jum",
            "date": "2026-09-19",
            "duration": { "seconds": 1800, "minutes": 30, "hours": 0.5 },
            "groupDuration": { "seconds": 0, "minutes": 0, "hours": 0 },
            "pagesRead": 12,
            "groupPagesRead": 0,
            "isTargetMet": true,
            "isToday": false
          },
          {
            "day": "Sab",
            "date": "2026-09-20",
            "duration": { "seconds": 900, "minutes": 15, "hours": 0.2 },
            "groupDuration": { "seconds": 0, "minutes": 0, "hours": 0 },
            "pagesRead": 6,
            "groupPagesRead": 0,
            "isTargetMet": false,
            "isToday": false
          },
          {
            "day": "Min",
            "date": "2026-09-21",
            "duration": { "seconds": 1200, "minutes": 20, "hours": 0.3 },
            "groupDuration": { "seconds": 0, "minutes": 0, "hours": 0 },
            "pagesRead": 8,
            "groupPagesRead": 0,
            "isTargetMet": true,
            "isToday": true
          }
        ]
      }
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
        "duration": { "seconds": 15480, "minutes": 258, "hours": 4.3 },
        "pagesRead": 70,
        "sessionCount": 9
      },
      "lastWeek": {
        "duration": { "seconds": 13320, "minutes": 222, "hours": 3.7 },
        "pagesRead": 60,
        "sessionCount": 7
      },
      "thisMonth": {
        "duration": { "seconds": 66600, "minutes": 1110, "hours": 18.5 },
        "pagesRead": 255,
        "sessionCount": 38
      },
      "lastMonth": {
        "duration": { "seconds": 54720, "minutes": 912, "hours": 15.2 },
        "pagesRead": 210,
        "sessionCount": 31
      }
    },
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
        "duration": { "seconds": 2700, "minutes": 45, "hours": 0.8 },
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
        "id": "d2a830c9-29f0-4f6b-a103-86e4265cf312",
        "scope": "group",
        "planId": null,
        "scheduleId": null,
        "title": "Khatam Bareng",
        "dayNumber": 0,
        "startedAt": "2026-09-17T20:05:00+07:00",
        "endedAt": "2026-09-17T20:35:00+07:00",
        "duration": { "seconds": 1800, "minutes": 30, "hours": 0.5 },
        "startPosition": {
          "page": 210,
          "surah": 9,
          "verse": 1,
          "juz": 10,
          "surahNameId": "At-Taubah",
          "surahNameArabic": "التوبة"
        },
        "endPosition": {
          "page": 215,
          "surah": 9,
          "verse": 46,
          "juz": 10,
          "surahNameId": "At-Taubah",
          "surahNameArabic": "التوبة"
        },
        "pagesRead": 6,
        "versesRead": 46,
        "isCompleted": true
      }
    ]
  }
}
```

**Response `200 OK` — tab bulan (`?period=month&month=9&year=2026`):**

```json
{
  "code": "200",
  "message": "success",
  "data": {
    "period": "month",
    "range": { "start": "2026-09-01", "end": "2026-09-30" },
    "summary": {
      "totalReading": { "seconds": 259200, "minutes": 4320, "hours": 72 },
      "totalPagesRead": 1812,
      "totalVersesRead": 15400,
      "totalSessionsCount": 148,
      "totalKhatamCompleted": 3,
      "totalActiveDays": 104,
      "currentStreak": 7,
      "longestStreak": 14,
      "lastActiveDate": "2026-09-18"
    },
    "overview": {
      "type": "monthly",
      "monthly": {
        "month": "September",
        "year": 2026,
        "monthLabel": "1 - 30 September 2026",
        "totalDuration": { "seconds": 66600, "minutes": 1110, "hours": 18.5 },
        "totalPagesRead": 255,
        "totalVersesRead": 1820,
        "juzEstimate": 12.8,
        "completionPercentage": 42,
        "weeksBreakdown": [
          {
            "weekNumber": 1,
            "label": "1 - 7 Sep",
            "pagesRead": 62,
            "duration": { "seconds": 16200, "minutes": 270, "hours": 4.5 },
            "activeDays": 6
          }
        ],
        "calendar": [
          {
            "date": "2026-09-15",
            "dayNumber": 15,
            "status": "completed",
            "duration": { "seconds": 1500, "minutes": 25, "hours": 0.4 },
            "groupDuration": { "seconds": 600, "minutes": 10, "hours": 0.2 },
            "pagesRead": 10,
            "groupPagesRead": 4
          }
        ]
      }
    },
    "speedInsight": {
      "averageMinutesPerPage": 4.4,
      "primeTimeWindow": "Ba'da Subuh",
      "timeDistribution": {
        "subuh": 40,
        "dhuha": 10,
        "dzuhur": 15,
        "ashar": 10,
        "maghrib": 20,
        "isya": 5,
        "night": 0
      }
    },
    "comparison": {
      "thisWeek": {
        "duration": { "seconds": 15480, "minutes": 258, "hours": 4.3 },
        "pagesRead": 86,
        "sessionCount": 12
      },
      "lastWeek": {
        "duration": { "seconds": 12000, "minutes": 200, "hours": 3.3 },
        "pagesRead": 70,
        "sessionCount": 10
      },
      "thisMonth": {
        "duration": { "seconds": 66600, "minutes": 1110, "hours": 18.5 },
        "pagesRead": 255,
        "sessionCount": 30
      },
      "lastMonth": {
        "duration": { "seconds": 54000, "minutes": 900, "hours": 15 },
        "pagesRead": 210,
        "sessionCount": 26
      }
    }
  }
}
```

**Response `200 OK` — tab sepanjang waktu (`?period=all`):**

```json
{
  "code": "200",
  "message": "success",
  "data": {
    "period": "all",
    "range": { "start": "0001-01-01", "end": "9999-12-31" },
    "summary": {
      "totalReading": { "seconds": 259200, "minutes": 4320, "hours": 72 },
      "totalPagesRead": 1812,
      "totalVersesRead": 15400,
      "totalSessionsCount": 148,
      "totalKhatamCompleted": 3,
      "totalActiveDays": 104,
      "currentStreak": 7,
      "longestStreak": 14,
      "lastActiveDate": "2026-09-18"
    },
    "overview": { "type": "allTime" },
    "speedInsight": {
      "averageMinutesPerPage": 3.5,
      "primeTimeWindow": "Ba'da Subuh",
      "timeDistribution": {
        "subuh": 40,
        "dhuha": 15,
        "dzuhur": 10,
        "ashar": 5,
        "maghrib": 25,
        "isya": 5,
        "night": 0
      }
    },
    "completedPlans": [
      {
        "id": "plan-completed-001",
        "title": "Khatam Ramadhan 1447H",
        "totalDays": 30,
        "totalReading": { "seconds": 45000, "minutes": 750, "hours": 12.5 },
        "completedAt": "2026-03-20T18:00:00+07:00"
      }
    ]
  }
}
```

**Field per tab:**

| Field                       | `week`   | `month`   | `year`   | `all`     | Keterangan                                                                                                                                                    |
| --------------------------- | -------- | --------- | -------- | --------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `period`                    | ✓        | ✓         | ✓        | ✓         | Periode efektif (setelah normalisasi).                                                                                                                        |
| `range.start` / `range.end` | ✓        | ✓         | ✓        | ✓         | Rentang tanggal inklusif yang diwakili payload (`YYYY-MM-DD`). `all` memakai batas terbuka.                                                                   |
| `summary`                   | ✓        | ✓         | ✓        | ✓         | Akumulasi personal + group; streak/hari aktif tetap personal.                                                                                                 |
| `speedInsight`              | ✓        | ✓         | ✓        | ✓         | Dihitung dari rentang `period` itu saja (satu query agregat terindex).                                                                                        |
| `overview.type`             | `weekly` | `monthly` | `yearly` | `allTime` | Diskriminator bentuk `overview`.                                                                                                                              |
| `overview.weekly`           | ✓        | —         | —        | —         | `weekRange`, `totalDuration`, `totalPagesRead`, `dailyTargetMinutes`, `bars[]`.                                                                               |
| `overview.monthly`          | —        | ✓         | —        | —         | `month`, `year`, `monthLabel`, `totalDuration`, `totalPagesRead`, `totalVersesRead`, `juzEstimate`, `completionPercentage`, `weeksBreakdown[]`, `calendar[]`. |
| `overview.yearly`           | —        | —         | ✓        | —         | `year`, `totals`, `months[]` (tepat 12). Lihat §8.2.                                                                                                          |
| `comparison`                | ✓        | ✓         | —        | —         | `thisWeek`/`lastWeek`/`thisMonth`/`lastMonth`.                                                                                                                |
| `recentSessions`            | ✓        | —         | —        | —         | Maksimum `recentLimit` sesi terakhir.                                                                                                                         |
| `completedPlans`            | —        | —         | —        | ✓         | Riwayat khatam selesai.                                                                                                                                       |

_(Tanda `—` berarti key **tidak dikirim sama sekali**, bukan `null`. `overview.monthly.calendar[].status` dapat bernilai `completed`, `partial`, `missed`, atau `paused`; `paused` menandai hari dalam rentang jeda rencana khatam.)_

### 8.2 Analytics Tahunan (`overview.type = "yearly"`)

Tab tahunan **tidak lagi memakai endpoint terpisah**. `GET /api/v1/analytics/yearly` **dihapus**; gunakan endpoint yang sama dengan `period=year`:

- **Endpoint:** `GET /api/v1/analytics?period=year&year=YYYY`
- **Auth:** Bearer Token
- **Headers:** `X-Timezone: Asia/Jakarta` (opsional, default: Asia/Jakarta)
- **Query Parameters:**
  - `period=year` (**wajib** untuk tab tahunan)
  - `year` (integer, opsional, default: tahun berjalan menurut `X-Timezone`; tahun masa depan ditolak `422 INVALID_REQUEST`)

**Response `200 OK` (lengkap):**

```json
{
  "code": "200",
  "message": "success",
  "data": {
    "period": "year",
    "range": { "start": "2026-01-01", "end": "2026-12-31" },
    "summary": {
      "totalReading": { "seconds": 259200, "minutes": 4320, "hours": 72 },
      "totalPagesRead": 1812,
      "totalVersesRead": 15400,
      "totalSessionsCount": 148,
      "totalKhatamCompleted": 3,
      "totalActiveDays": 104,
      "currentStreak": 7,
      "longestStreak": 14,
      "lastActiveDate": "2026-10-21"
    },
    "speedInsight": {
      "averageMinutesPerPage": 2.4,
      "primeTimeWindow": "Ba'da Subuh",
      "timeDistribution": {
        "subuh": 40,
        "dhuha": 10,
        "dzuhur": 15,
        "ashar": 10,
        "maghrib": 20,
        "isya": 5,
        "night": 0
      }
    },
    "overview": {
      "type": "yearly",
      "yearly": {
        "year": 2026,
        "totals": {
          "totalDuration": { "seconds": 43200, "minutes": 720, "hours": 12 },
          "totalPagesRead": 288,
          "totalSessionsCount": 72,
          "activeDays": 49
        },
        "months": [
          {
            "monthNumber": 1,
            "month": "Januari",
            "isAvailable": true,
            "totalDuration": { "seconds": 3900, "minutes": 65, "hours": 1.1 },
            "totalPagesRead": 26,
            "totalSessionsCount": 6,
            "activeDays": 4
          },
          {
            "monthNumber": 2,
            "month": "Februari",
            "isAvailable": true,
            "totalDuration": { "seconds": 4200, "minutes": 70, "hours": 1.2 },
            "totalPagesRead": 28,
            "totalSessionsCount": 7,
            "activeDays": 5
          },
          {
            "monthNumber": 3,
            "month": "Maret",
            "isAvailable": true,
            "totalDuration": { "seconds": 5100, "minutes": 85, "hours": 1.4 },
            "totalPagesRead": 34,
            "totalSessionsCount": 9,
            "activeDays": 6
          },
          {
            "monthNumber": 4,
            "month": "April",
            "isAvailable": true,
            "totalDuration": { "seconds": 4650, "minutes": 78, "hours": 1.3 },
            "totalPagesRead": 31,
            "totalSessionsCount": 8,
            "activeDays": 5
          },
          {
            "monthNumber": 5,
            "month": "Mei",
            "isAvailable": true,
            "totalDuration": { "seconds": 3900, "minutes": 65, "hours": 1.1 },
            "totalPagesRead": 26,
            "totalSessionsCount": 6,
            "activeDays": 4
          },
          {
            "monthNumber": 6,
            "month": "Juni",
            "isAvailable": true,
            "totalDuration": { "seconds": 4350, "minutes": 72, "hours": 1.2 },
            "totalPagesRead": 29,
            "totalSessionsCount": 7,
            "activeDays": 5
          },
          {
            "monthNumber": 7,
            "month": "Juli",
            "isAvailable": true,
            "totalDuration": { "seconds": 4200, "minutes": 70, "hours": 1.2 },
            "totalPagesRead": 28,
            "totalSessionsCount": 7,
            "activeDays": 5
          },
          {
            "monthNumber": 8,
            "month": "Agustus",
            "isAvailable": true,
            "totalDuration": { "seconds": 4800, "minutes": 80, "hours": 1.3 },
            "totalPagesRead": 32,
            "totalSessionsCount": 8,
            "activeDays": 6
          },
          {
            "monthNumber": 9,
            "month": "September",
            "isAvailable": true,
            "totalDuration": { "seconds": 4500, "minutes": 75, "hours": 1.2 },
            "totalPagesRead": 30,
            "totalSessionsCount": 8,
            "activeDays": 5
          },
          {
            "monthNumber": 10,
            "month": "Oktober",
            "isAvailable": true,
            "totalDuration": { "seconds": 3600, "minutes": 60, "hours": 1 },
            "totalPagesRead": 24,
            "totalSessionsCount": 6,
            "activeDays": 4
          },
          {
            "monthNumber": 11,
            "month": "November",
            "isAvailable": false,
            "totalDuration": null,
            "totalPagesRead": null,
            "totalSessionsCount": null,
            "activeDays": null
          },
          {
            "monthNumber": 12,
            "month": "Desember",
            "isAvailable": false,
            "totalDuration": null,
            "totalPagesRead": null,
            "totalSessionsCount": null,
            "activeDays": null
          }
        ]
      }
    }
  }
}
```

_(Catatan: `overview.yearly.months` selalu berisi tepat 12 entri (`1`–`12`). Saat `isAvailable` bernilai `false` — bulan yang belum berjalan — seluruh field metriknya bernilai `null`, sehingga bulan depan tidak pernah dihitung sebagai terlewat. `totals` hanya menjumlahkan bulan yang `isAvailable: true`, jadi angkanya sama dengan penjumlahan manual seluruh bulan tersedia pada contoh di atas. Pada tab tahunan, `comparison`, `recentSessions`, dan `completedPlans` **tidak dikirim** karena tidak relevan — `period`, `range`, `summary`, `speedInsight`, dan `overview` selalu ada.)_

**Field `overview.yearly`:**

| Field                         | Tipe               | Keterangan                                                       |
| ----------------------------- | ------------------ | ---------------------------------------------------------------- |
| `year`                        | integer            | Tahun kalender yang dirangkum.                                   |
| `totals.totalDuration`        | `Duration`         | Total durasi bulan-bulan yang sudah berjalan (personal + group). |
| `totals.totalPagesRead`       | integer            | Total halaman bulan-bulan yang sudah berjalan.                   |
| `totals.totalSessionsCount`   | integer            | Total sesi bulan-bulan yang sudah berjalan.                      |
| `totals.activeDays`           | integer            | Hari dengan bacaan (`duration > 0` atau `pagesRead > 0`).        |
| `months[].monthNumber`        | integer            | `1`–`12`, urut menaik dan selalu lengkap.                        |
| `months[].month`              | string             | Nama bulan Bahasa Indonesia (mis. `"Oktober"`).                  |
| `months[].isAvailable`        | boolean            | `false` untuk bulan yang belum berjalan di tahun berjalan.       |
| `months[].totalDuration`      | `Duration \| null` | `null` bila `isAvailable:false`.                                 |
| `months[].totalPagesRead`     | integer `\| null`  | `null` bila `isAvailable:false`.                                 |
| `months[].totalSessionsCount` | integer `\| null`  | `null` bila `isAvailable:false`.                                 |
| `months[].activeDays`         | integer `\| null`  | `null` bila `isAvailable:false`.                                 |

**Error:**

| HTTP  | Code                     | Kapan                                              |
| ----- | ------------------------ | -------------------------------------------------- |
| `422` | `ANALYTICS_PRO_REQUIRED` | Pengguna bukan Pro atau entitlement belum tersedia |
| `422` | `INVALID_REQUEST`        | `year` adalah tahun masa depan                     |

### 8.3 Get Weekly Recap

Read-model rekap mingguan untuk ditampilkan Senin pagi. Dibatasi ke Pro.

- **Endpoint:** `GET /api/v1/recaps/weekly`
- **Auth:** Bearer Token
- **Headers:** `X-Timezone: Asia/Jakarta` (**wajib**, menentukan batas pekan lokal)
- **Query Parameters:**
  - `weekStart` (string, `YYYY-MM-DD`, wajib) — hari Senin awal pekan

**Response `200 OK`:**

```json
{
  "code": "200",
  "message": "success",
  "data": {
    "weekStart": "2026-09-28",
    "weekEnd": "2026-10-04",
    "weekLabel": "28 Sep - 4 Okt 2026",
    "planName": "Khatam Ramadhan #1",
    "isEmpty": false,
    "totalReading": { "seconds": 1500, "minutes": 25, "hours": 0.4 },
    "totalPersonalReading": { "seconds": 1200, "minutes": 20, "hours": 0.3 },
    "totalGroupReading": { "seconds": 300, "minutes": 5, "hours": 0.1 },
    "totalPagesRead": 30,
    "totalPersonalPages": 24,
    "totalGroupPages": 6,
    "activeDays": 5,
    "completedDays": 4,
    "targetMetDays": 4,
    "missedDays": 1,
    "pausedDays": 1,
    "dailyBreakdown": [
      {
        "date": "2026-09-28",
        "dayName": "Sen",
        "status": "completed",
        "isTargetMet": true,
        "schedules": [
          {
            "scope": "personal",
            "planName": "Khatam Ramadhan #1",
            "dayNumber": 1,
            "totalDays": 30,
            "startPosition": {
              "page": 106,
              "surah": 5,
              "verse": 1,
              "juz": 6,
              "surahNameId": "Al-Ma'idah",
              "surahNameArabic": "المائدة"
            },
            "endPosition": {
              "page": 112,
              "surah": 5,
              "verse": 40,
              "juz": 6,
              "surahNameId": "Al-Ma'idah",
              "surahNameArabic": "المائدة"
            },
            "duration": { "seconds": 1200, "minutes": 20, "hours": 0.3 },
            "pagesRead": 24,
            "sessionCount": 2,
            "reflection": {
              "feelingEmoji": "🤲",
              "feelingLabel": "Tenang & Bersyukur",
              "encryptedContent": "U2FsdGVkX1+vupppZksvRf5pq5g5XjFRIipRkw++0019uqYsXIPL...",
              "encryptionIv": "dGVzdC1pdi12aXZ2YWx1ZQ=="
            },
            "sessions": [
              {
                "sessionId": "8f14e45f-ceea-467f-a1f0-4b1d1f0f0001",
                "scope": "personal",
                "startPosition": {
                  "page": 106,
                  "surah": 5,
                  "verse": 1,
                  "juz": 6,
                  "surahNameId": "Al-Ma'idah",
                  "surahNameArabic": "المائدة"
                },
                "endPosition": {
                  "page": 109,
                  "surah": 5,
                  "verse": 20,
                  "juz": 6,
                  "surahNameId": "Al-Ma'idah",
                  "surahNameArabic": "المائدة"
                },
                "duration": { "seconds": 600, "minutes": 10, "hours": 0.2 },
                "startedAt": "2026-09-28T05:10:00+07:00",
                "endedAt": "2026-09-28T05:20:00+07:00"
              },
              {
                "sessionId": "8f14e45f-ceea-467f-a1f0-4b1d1f0f0002",
                "scope": "personal",
                "startPosition": {
                  "page": 109,
                  "surah": 5,
                  "verse": 20,
                  "juz": 6,
                  "surahNameId": "Al-Ma'idah",
                  "surahNameArabic": "المائدة"
                },
                "endPosition": {
                  "page": 112,
                  "surah": 5,
                  "verse": 40,
                  "juz": 6,
                  "surahNameId": "Al-Ma'idah",
                  "surahNameArabic": "المائدة"
                },
                "duration": { "seconds": 600, "minutes": 10, "hours": 0.2 },
                "startedAt": "2026-09-28T12:05:00+07:00",
                "endedAt": "2026-09-28T12:15:00+07:00"
              }
            ]
          },
          {
            "scope": "group",
            "planName": "Khatam Bareng Keluarga",
            "startPosition": {
              "page": 112,
              "surah": 5,
              "verse": 41,
              "juz": 6,
              "surahNameId": "Al-Ma'idah",
              "surahNameArabic": "المائدة"
            },
            "endPosition": {
              "page": 115,
              "surah": 5,
              "verse": 60,
              "juz": 6,
              "surahNameId": "Al-Ma'idah",
              "surahNameArabic": "المائدة"
            },
            "duration": { "seconds": 300, "minutes": 5, "hours": 0.1 },
            "pagesRead": 6,
            "sessionCount": 1,
            "sessions": [
              {
                "sessionId": "8f14e45f-ceea-467f-a1f0-4b1d1f0f0003",
                "scope": "group",
                "startPosition": {
                  "page": 112,
                  "surah": 5,
                  "verse": 41,
                  "juz": 6,
                  "surahNameId": "Al-Ma'idah",
                  "surahNameArabic": "المائدة"
                },
                "endPosition": {
                  "page": 115,
                  "surah": 5,
                  "verse": 60,
                  "juz": 6,
                  "surahNameId": "Al-Ma'idah",
                  "surahNameArabic": "المائدة"
                },
                "duration": { "seconds": 300, "minutes": 5, "hours": 0.1 },
                "startedAt": "2026-09-28T20:05:00+07:00",
                "endedAt": "2026-09-28T20:10:00+07:00"
              }
            ]
          }
        ]
      },
      {
        "date": "2026-09-29",
        "dayName": "Sel",
        "status": "missed",
        "isTargetMet": false
      }
    ]
  }
}
```

_(Catatan: `dailyBreakdown` berisi tepat 7 item dari `weekStart` sampai `weekStart+6`. `status` bernilai salah satu dari `completed`, `incomplete`, `paused`, `missed`, `today`, `upcoming`. Read-model ini dideduplikasi per `user + pekan lokal`. `isEmpty` bernilai `true` saat pekan itu tidak punya aktivitas sama sekali._

_`schedules` berisi **paling banyak dua entri per hari**: satu `scope: "personal"` dan satu `scope: "group"`. Hari yang dibaca personal **dan** grup menghasilkan dua entri terpisah; hari yang hanya salah satu menghasilkan satu entri. Semua sesi pada scope yang sama digabung menjadi satu ringkasan di entri itu — dua sesi personal pada plan day yang sama menjadi `sessionCount: 2` dengan `duration` hasil penjumlahan._

_Porsi estafet grup **tidak** memecah entri. Bila user memegang lebih dari satu porsi relay pada hari yang sama (mis. porsi sendiri ditambah porsi lewat tenggat yang ia ambil alih), seluruh sesinya masuk ke `sessions[]` pada entri grup yang sama, urut kronologis: dua sesi dari relay pertama lalu satu sesi dari relay kedua menjadi satu entri `sessionCount: 3`. Entri grup diberi label oleh **relay pertama** hari itu — `startPosition`/`endPosition` dan nama surahnya berasal dari relay tersebut — karena satu entri hanya dapat memuat satu rentang. Rentang aktual tiap relay tetap terbaca dari `startPosition`/`endPosition` pada masing-masing item `sessions[]`._

_Tiap entri berisi `scope`, `planName`, `startPosition`/`endPosition`, `duration`, `pagesRead`, `sessionCount`, `sessions`, dan `reflection` (khusus entri personal). Bentuk ini **sama untuk kedua scope**: `planName` berisi **nama plan** pada entri `scope: "personal"` dan **nama grup** pada entri `scope: "group"` (porsi estafet tidak punya plan personal), sehingga klien dapat memberi label pada entri mana pun tanpa bercabang per `scope`. Nama surah **tidak** dikirim di level entri — baik personal maupun grup — melainkan di dalam `startPosition`/`endPosition` (lihat catatan posisi di bawah). `totalDays` dan `dayNumber` hanya milik plan personal — entri grup **tidak** mengirim keduanya, karena porsi estafet tidak punya nomor hari plan. Pada entri grup, `startPosition`/`endPosition` berasal dari porsi relay, dilengkapi `page`, `juz`, serta nama surah._

_Entri personal muncul dalam dua keadaan. Pertama, hari itu punya jadwal plan — entri tetap dikirim **meski belum ada bacaan** (`duration` nol), karena app memerlukan `planName`, `dayNumber`, dan rentang surah untuk melabeli hari `missed`/`upcoming`. Kedua, hari itu punya total bacaan tersimpan tetapi baris jadwalnya tidak tersedia — entri dibangun dari total tersebut tanpa identitas plan. Hari yang tidak punya jadwal **dan** tidak punya bacaan tidak mengirim entri personal sama sekali._

_`startPosition`/`endPosition` di tiap entri adalah rentang yang **dijadwalkan** untuk jadwal itu, sedangkan `startPosition`/`endPosition` pada tiap item `sessions[]` adalah rentang **aktual** sesi tersebut._

_Identitas plan sengaja berada di dalam entri jadwal, bukan di level hari: hari yang memuat personal dan grup tidak boleh meminjam judul plan personal untuk aktivitas grup._

_`planName` di level atas (`data.planName`) adalah nama plan yang menandai pekan itu — plan dengan jumlah hari terbanyak di pekan tersebut, dan plan yang lebih tua yang menang bila jumlahnya sama. Field ini memudahkan app memberi judul rekap (mis. "Rekap pekan ini: Khatam Ramadhan #1"). Nilainya kosong (`omitempty`) bila tidak ada jadwal sama sekali di pekan itu. Bila pekan menyeberangi dua plan (satu khatam tutup Kamis, plan berikutnya mulai Jumat), `planName` per hari tetap menyebut plan yang berlaku pada hari itu, sedangkan `planName` level atas menyebut plan yang dominan._

_`dayNumber` dan `totalDays` adalah nomor hari jadwal tersebut di dalam plan-nya dan total hari plan itu — dipakai app untuk menampilkan progres hari (mis. "Hari 1 dari 30"). Keduanya **hanya ada pada entri personal** dan ikut `omitempty`, jadi tidak muncul pada entri grup maupun entri personal fallback yang dibangun dari total tanpa baris jadwal._

_Setiap objek posisi berisi `page`, `surah`, `verse`, `juz` (nullable — field hilang bila tidak diketahui) plus `surahNameId` (Indonesia) dan `surahNameArabic` (Arab). Nama surah selalu terisi tanpa query tambahan: katalog 114 surah adalah tabel tetap di dalam layanan. **Inilah satu-satunya tempat nama surah berada**: untuk membaca surah mana yang dicakup sebuah entri, klien membaca `startPosition.surahNameId`/`surahNameArabic` (atau `endPosition`), pada kedua scope._

> **Perubahan kontrak (nama surah hanya di dalam posisi):** field `surahNameId` dan `surahNameArabic` **dihapus dari level entri** `schedules[]` — baik pada entri personal maupun grup. Sebelumnya keduanya dikirim di level entri **dan** di dalam `startPosition`/`endPosition`, sehingga satu entri memuat sumber kebenaran ganda yang bisa berbeda. Klien yang membaca `schedules[].surahNameId` harus beralih ke `schedules[].startPosition.surahNameId`; tidak ada perubahan pada bentuk objek posisi itu sendiri.

> **Perubahan kontrak (posisi terpadu):** seluruh objek posisi (`startPosition`, `endPosition`, `resumeFrom`, `lastReadPosition`, `start`, `end` pada `RelaySlot`/`MemberReading`, `resumedFrom`, `mySlots`) memakai **satu bentuk yang sama**: `page`, `surah`, `verse`, `juz`, `surahNameId`, `surahNameArabic` — keenam field selalu hadir (tanpa `omitempty`). Bentuk lama yang memakai `surahName` (dan `surahNameAr` pada recap) sudah tidak dipakai lagi.

_`sessions[]` di dalam entri personal berisi sesi-sesi jadwal itu saja; pada entri grup berisi **seluruh sesi scope grup hari itu**, termasuk dari porsi relay yang berbeda. Keduanya urut kronologis (`startedAt` naik). Tiap item berisi `sessionId`, `scope`, `startPosition`, `endPosition`, `duration`, `startedAt`, dan `endedAt` (posisi dan waktu hilang bila tidak tersimpan). `scope` selalu ada, jadi klien tidak perlu menebak jenis sesi dari ada/tidaknya field lain. `duration` pada tiap item adalah durasi sesi itu sendiri — bukan total jadwal; total per jadwal ada di `duration` entri._

_Sesi grup yang ditampilkan adalah **porsi milik user itu sendiri** (pemegang porsi estafet), bukan aktivitas anggota lain. Tanggalnya mengikuti tanggal porsi yang dijadwalkan, sehingga sesi yang dikerjakan lewat tengah malam tetap menempel ke hari porsinya._

_Bila sebuah scope punya total di level hari tetapi baris sesinya tidak tersedia, entri tetap muncul dengan ringkasan dari total tersimpan — bacaan yang dilaporkan hari itu tidak pernah hilang dari daftar. Entri grup yang lahir dari jalur ini hanya membawa `scope`, `duration`, `pagesRead`, dan `sessionCount: 0`: nama grup dan surahnya memang tidak tersimpan di jalur total, jadi tidak dikarang. Hari yang benar-benar tanpa jadwal menghilangkan `schedules` seluruhnya (`omitempty`). Sesi yang durasinya tidak tercatat menghilangkan blok `duration` (`omitempty`), bukan mengirim nol._

> **Perubahan kontrak (angka harian hanya di `schedules`):** `duration`, `groupDuration`, `pagesRead`, dan `groupPagesRead` **dihapus dari level hari** (`dailyBreakdown[]`). Sebelumnya durasi grup terkirim dua kali — sebagai `dailyBreakdown[].groupDuration` **dan** sebagai `schedules[].duration` pada entri grup — sehingga klien yang menjumlahkan keduanya melaporkan 61 detik sebagai 122 detik. Sekarang satu-satunya sumber angka per hari adalah `schedules[]`: jumlahkan `duration` pada seluruh entri untuk mendapat total hari itu, dan pisahkan per `scope` bila perlu. Field total pekan (`totalReading`, `totalPersonalReading`, `totalGroupReading`, `totalPagesRead`, `totalPersonalPages`, `totalGroupPages`) **tidak berubah**.

_`reflection` berada di dalam **entri personal**, bukan di level hari. Refleksi tersimpan pada `plan_schedules` (satu baris `schedule_reflections` per schedule personal), jadi ia milik bacaan personal itu. Menaruhnya di level hari akan membuat refleksi tampak mencakup entri grup yang ada di sebelahnya. Konsekuensinya: entri `scope: "group"` **tidak pernah** membawa `reflection`, dan pada hari yang hanya dibaca grup tidak ada `reflection` sama sekali. Body tetap terenkripsi di klien; backend tidak memegang plaintext._

**Objek durasi (`duration`, `totalReading`):**

Seluruh durasi pada endpoint ini — per sesi, per hari, dan total pekan — memakai satu bentuk yang sama dengan endpoint analitik lain:

| Field     | Tipe               | Arti                                      |
| --------- | ------------------ | ----------------------------------------- |
| `seconds` | integer            | Sumber kebenaran, tidak pernah dibulatkan |
| `minutes` | integer            | `round(seconds / 60)`                     |
| `hours`   | number (1 desimal) | `round(minutes / 60)`                     |

Aturan pembulatan:

- `minutes` **tidak** memakai aturan "minimum 1 menit". Bacaan 90 detik menghasilkan `{"seconds":90,"minutes":2,"hours":0}`.
- `hours` dibulatkan dari `minutes`, bukan dari `seconds`, agar tidak bertentangan dengan `minutes` (mis. 3540 detik tidak boleh tampil `59 menit` sekaligus `1.0 jam`). Karena hanya 1 desimal, rentang 57–62 menit tampil sebagai `1.0`.
- **`seconds` adalah satu-satunya nilai yang dijamin akurat.** `totalReading.seconds` selalu sama persis dengan jumlah **seluruh** `schedules[].duration.seconds` di pekan itu. Membulatkan tiap hari lalu menjumlahkannya bisa berbeda kurang dari 1 menit dari pembulatan total — itu konsekuensi pembulatan, bukan data hilang. Klien yang butuh presisi memakai `seconds`.
- Hari tanpa bacaan tidak mengirim `schedules` sama sekali (`omitempty`), jadi klien merender "belum ada bacaan" dari ketiadaan entri, bukan dari objek durasi bernilai nol.

_`reflection` adalah refleksi hari itu, muncul hanya kalau hari itu punya jadwal dengan refleksi tersimpan. Isinya dua bagian dengan sifat privasi berbeda: `feelingEmoji` + `feelingLabel` adalah **mood plaintext** — disimpan terbuka sesuai `docs/khatam/schedule-reflections.md` §1 nomor 3 supaya app bisa memvisualisasikan dan memfilternya — sedangkan `encryptedContent` + `encryptionIv` adalah ciphertext badan refleksi apa adanya, yang backend **tidak pernah mendekripsi** (E2E, lihat `docs/khatam/schedule-reflections.md`). Klien yang bertanggung jawab mendekripsi badan tersebut. Alasan jeda (`pauseReason`) dan distribusi waktu tetap tidak pernah disertakan.)_

**Pemisahan personal vs grup (sama dengan tab Week analytics):**

Satu hari bisa berisi bacaan **personal** dan **Khatam Bareng** sekaligus. Keduanya dilaporkan terpisah sebagai entri `schedules[]` dengan `scope` berbeda:

| Field                                                              | Arti                                 |
| ------------------------------------------------------------------ | ------------------------------------ |
| `schedules[].duration`, `schedules[].pagesRead` (scope `personal`) | segmen **personal** hari itu         |
| `schedules[].duration`, `schedules[].pagesRead` (scope `group`)    | segmen **Khatam Bareng** hari itu    |
| `totalReading`, `totalPagesRead`                                   | **gabungan** personal + grup sepekan |
| `totalPersonalReading`, `totalPersonalPages`                       | total personal sepekan               |
| `totalGroupReading`, `totalGroupPages`                             | total grup sepekan                   |

Aturannya:

- `totalPersonalReading.seconds + totalGroupReading.seconds` **selalu sama persis** dengan `totalReading.seconds`, karena semuanya dijumlah dari detik mentah lalu dibulatkan sekali.
- `totalReading.seconds` juga sama dengan jumlah **seluruh** `schedules[].duration.seconds` di sepekan itu. Karena angka harian sudah tidak dikirim di level hari, tidak ada nilai yang bisa terhitung dua kali.
- `status` diperiksa **per scope** dan hanya `completed` bila **setiap scope yang punya aktivitas memenuhi ambang**:

  | Kondisi                                                 | `status`                        |
  | ------------------------------------------------------- | ------------------------------- |
  | Semua scope beraktivitas & memenuhi ambang              | `completed`                     |
  | Ada aktivitas, tapi ada scope di bawah ambang           | `incomplete`                    |
  | Tidak ada aktivitas sama sekali, hari lampau            | `missed`                        |
  | Tidak ada aktivitas, hari ini / mendatang / dalam pause | `today` / `upcoming` / `paused` |
  - Scope **tanpa** aktivitas tidak dianggap gagal. User yang hanya membaca personal, atau hanya ikut grup, tetap bisa `completed` dari satu scope itu saja. Hari yang memuat keduanya baru `completed` bila **keduanya** memenuhi ambang.
  - **Ambang laporan per scope: `seconds >= 60`.** Scope yang totalnya di bawah satu menit penuh dianggap **tidak punya aktivitas**: entri `schedules`-nya hilang seluruhnya, halamannya tidak dihitung, dan sesinya tidak ikut dikirim. Bacaan tanpa timer (`seconds == 0`) juga gugur di ambang ini. Ini yang menjaga rekap tidak pernah menampilkan hari "0 menit" yang tetap dihitung sebagai aktivitas.
  - `isTargetMet` tetap mengikuti **disiplin personal** saja (sama seperti analytics): hari yang hanya berisi bacaan grup tidak bisa memenuhi target harian.
  - `activeDays` menghitung hari yang punya bacaan **yang lolos ambang**. Hari yang seluruhnya di bawah satu menit tidak menaikkan `activeDays`, tidak mengubah `status`, dan tidak masuk total pekan — perilakunya sama dengan hari tanpa bacaan sama sekali.

**Error:**

| HTTP  | Code                        | Kapan                                                |
| ----- | --------------------------- | ---------------------------------------------------- |
| `422` | `WEEKLY_RECAP_PRO_REQUIRED` | Pengguna bukan Pro atau entitlement belum tersedia   |
| `500` | `INTERNAL`                  | Gagal membaca data harian **atau** data jadwal pekan |

> **Perubahan kontrak (jadwal gagal dibaca bukan lagi "degradasi diam-diam"):** sebelumnya kegagalan query jadwal ditelan dan endpoint tetap membalas `200` dengan `schedules` kosong. Karena angka harian kini hanya hidup di `schedules[]`, membalas `200` tanpa jadwal akan membuat semua durasi hari itu tampak nol — jadi kegagalan itu sekarang menjadi `500`.

---

## 11. Calendar (`/api/v1/calendar`)

Kalender = **peta jadwal yang masih berjalan**. Sumbernya plan personal aktif dan grup aktif.
Tiga endpoint, semuanya `GET` dan read-only. Business rule: BR-CAL-1…10 di
`docs/core/business-rules.md`; plan kerja di `docs/features/calendar.md`.

### 11.0 Aturan data bersama

Berlaku di ketiga endpoint.

| Aturan                 | Detail                                                                                                                                                                                                                                                                                                                                                                                                                                                                 |
| ---------------------- | ---------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| Plan personal          | Hanya `khatam_plans.status = 'active'`. Plan `cancelled`/`completed` **tidak pernah** muncul                                                                                                                                                                                                                                                                                                                                                                           |
| Grup                   | Hanya `khatam_groups.status = 'active'`; grup `completed`/`archived` tidak muncul                                                                                                                                                                                                                                                                                                                                                                                      |
| Grup yang diikuti      | Anggota `membership_status = 'active'` **atau** pemegang porsi `done` (porsi tuntas tetap tampil setelah keluar grup)                                                                                                                                                                                                                                                                                                                                                  |
| Porsi yang dipancarkan | Porsi milik pembaca, atau porsi `open_for_relay = true`                                                                                                                                                                                                                                                                                                                                                                                                                |
| Status personal        | `completed`/`missed` tersimpan dipakai apa adanya; sisanya diturunkan dari tanggal — lampau → `missed`, hari ini → `today`, depan → `upcoming`                                                                                                                                                                                                                                                                                                                         |
| Status grup            | Belum mulai → `paused`; semua `done` → `completed`; sebagian → `partial`; lampau → `missed`; hari ini → `today`; depan → `upcoming`                                                                                                                                                                                                                                                                                                                                    |
| Jeda (`plan_pauses`)   | Tanggal dalam rentang jeda → `paused`, **menimpa** `missed`                                                                                                                                                                                                                                                                                                                                                                                                            |
| Strip juz              | Menunjuk juz yang memuat **ayat awal** slot, untuk ayat mana pun (bukan hanya batas juz). `null` hanya bila posisi tidak diketahui (porsi grup belum dibagi)                                                                                                                                                                                                                                                                                                           |
| Jam slot personal      | Selalu `null`. Hanya `prayerWindow` (key saja, tanpa label)                                                                                                                                                                                                                                                                                                                                                                                                            |
| Zona waktu             | Header `X-Timezone` → `users.timezone` → `Asia/Jakarta`. Header invalid **diabaikan**, bukan `400`                                                                                                                                                                                                                                                                                                                                                                     |
| Tulis                  | Kalender tidak pernah menulis; `Idempotency-Key` tidak berefek                                                                                                                                                                                                                                                                                                                                                                                                         |
| Habit                  | **Setiap** habit aktif `source = 'manual'` muncul sejak tanggal `startDate`-nya (tanggal sebelum habit mulai tidak dibawa) di setiap tanggal rentang; habit tanpa entry tetap tampil dengan `value: 0`. Diagregasi di SQL (`generate_series` tanggal × habit, `LEFT JOIN` entry); `done` ditentukan server (`mode done`: `value >= 1`; `mode increment`: `value >= target`, atau `value > 0` bila tanpa target). Tanggal lampau yang belum tuntas → `status: "missed"` |

**Nilai `system`:** `personalPlan` (plan khatam pribadi), `group` (Khatam Bareng),
`habit` (habit harian). Habit `derived_tilawah` tidak dipancarkan — nilainya sudah tercermin
sebagai jadwal baca / statistik harian. Status habit: `done`, `inProgress`, `pending`
(belum disentuh, hari ini/depan), dan `missed` (tanggal lampau yang belum tuntas).

**Label interval sholat** (`Ba'da Subuh`) dan **jam sholat** tidak dikirim server — itu tanggung
jawab klien. Server hanya mengirim key `prayerWindow`.

---

### 11.1 `GET /api/v1/calendar` — Kalender Bulanan

- **Auth:** Bearer token
- **Headers:** `X-Timezone` (opsional)

| Param   | Tipe         | Default        | Keterangan                         |
| ------- | ------------ | -------------- | ---------------------------------- |
| `month` | `YYYY-MM`    | bulan berjalan | Diabaikan bila `from`/`to` dikirim |
| `from`  | `YYYY-MM-DD` | awal bulan     | Harus dikirim bersama `to`         |
| `to`    | `YYYY-MM-DD` | akhir bulan    | Maks rentang **42 hari**           |

```json
{
  "code": "200",
  "message": "success",
  "data": {
    "from": "2026-10-01",
    "to": "2026-10-31",
    "timezone": "Asia/Jakarta",
    "days": [
      {
        "date": "2026-10-12",
        "isToday": true,
        "schedules": [
          {
            "system": "personalPlan",
            "sourceId": "0f1c9b7e-1111-4a2b-8c3d-000000000001",
            "sourceName": "Khatam Ramadhan",
            "status": "today",
            "dayNumber": 7,
            "juz": { "label": "Juz 2", "juz": 2 }
          },
          {
            "system": "group",
            "sourceId": "9a3e5c2d-2222-4b3c-9d4e-000000000002",
            "sourceName": "Juz 4 Bareng",
            "status": "today",
            "dayNumber": 2,
            "juz": null
          }
        ],
        "habits": [
          {
            "id": "6d1a9c2e-1111-4a2b-8c3d-000000000001",
            "title": "Tilawah Al-Qur'an",
            "iconKey": "bookOpen",
            "mode": "increment",
            "value": 5,
            "target": 5,
            "status": "done"
          }
        ],
        "totals": {
          "seconds": 900,
          "minutes": 15,
          "hours": 0.2,
          "pagesRead": 4,
          "isTargetMet": true
        }
      },
      {
        "date": "2026-10-13",
        "isToday": false,
        "schedules": [],
        "habits": [],
        "totals": {
          "seconds": 0,
          "minutes": 0,
          "hours": 0,
          "pagesRead": 0,
          "isTargetMet": false
        }
      }
    ]
  }
}
```

| Field                    | Tipe           | Keterangan                                                                                                                |
| ------------------------ | -------------- | ------------------------------------------------------------------------------------------------------------------------- |
| `days`                   | array          | **Selalu lengkap** `from`…`to`, tanpa lubang, urut naik                                                                   |
| `days[].schedules`       | array          | **Tidak pernah `null`**; kosong = `[]`                                                                                    |
| `days[].schedules[].juz` | object \| null | `null` bila slot tidak mulai di awal juz                                                                                  |
| `days[].habits`          | array          | **Tidak pernah `null`**; kosong = `[]`. Satu baris per habit aktif untuk tanggal itu (termasuk habit yang belum disentuh) |
| `days[].totals`          | object         | Rollup `user_daily_reading_stats` (personal + group). Hari tanpa rollup → nol                                             |

`schedules` di sini hanya **penanda hari** — tanpa posisi ayat, `startTime`, `member`, atau
`deepLink`. Detail kartu ada di §11.3.

**Error:**

| HTTP  | Code                      | Kapan                                                    |
| ----- | ------------------------- | -------------------------------------------------------- |
| `400` | `INVALID_DATE_RANGE`      | `month`/`from`/`to` bukan format sah, atau `from` > `to` |
| `400` | `CALENDAR_RANGE_TOO_WIDE` | Rentang melebihi 42 hari                                 |
| `401` | `UNAUTHORIZED`            | Token tidak ada/tidak sah                                |
| `500` | `INTERNAL_SERVER_ERROR`   | Query/DB gagal                                           |

---

### 11.2 `GET /api/v1/calendar/week` — Strip Mingguan

- **Auth:** Bearer token
- **Headers:** `X-Timezone` (opsional)

| Param        | Tipe         | Default  | Keterangan                           |
| ------------ | ------------ | -------- | ------------------------------------ |
| `date`       | `YYYY-MM-DD` | hari ini | Pekan yang memuat tanggal ini        |
| `weekOffset` | integer      | `0`      | `1` = pekan lalu, `-1` = pekan depan |

```json
{
  "code": "200",
  "message": "success",
  "data": {
    "weekStart": "2026-10-12",
    "weekEnd": "2026-10-18",
    "timezone": "Asia/Jakarta",
    "days": [
      {
        "date": "2026-10-12",
        "dayName": "Sen",
        "isToday": true,
        "hasContent": true,
        "systems": ["personalPlan", "group", "habit"],
        "juz": { "label": "Juz 2", "juz": 2 }
      },
      {
        "date": "2026-10-14",
        "dayName": "Rab",
        "isToday": false,
        "hasContent": false,
        "systems": [],
        "juz": null
      }
    ]
  }
}
```

| Field        | Keterangan                                                                                |
| ------------ | ----------------------------------------------------------------------------------------- |
| `days`       | **Tepat 7 entri**; `weekStart` selalu Senin, `weekEnd` selalu Minggu                      |
| `dayName`    | Teks siap tampil `Sen`…`Min`; server yang menentukan indeks Senin                         |
| `systems`    | Unik per hari; `[]` bila tidak ada jadwal. `habit` muncul bila ada habit entry hari itu   |
| `juz`        | Strip **pertama** hari itu (personal diutamakan, lalu grup); habit tidak menyumbang strip |
| `hasContent` | `true` bila `systems` tidak kosong                                                        |

**Error:** sama dengan §11.1 (`INVALID_DATE_RANGE` untuk `date`/`weekOffset` tidak sah).

---

### 11.3 `GET /api/v1/calendar/day` — Agenda Harian

- **Auth:** Bearer token
- **Headers:** `X-Timezone` (opsional)

| Param  | Tipe         | Default  | Keterangan     |
| ------ | ------------ | -------- | -------------- |
| `date` | `YYYY-MM-DD` | hari ini | Tanggal agenda |

```json
{
  "code": "200",
  "message": "success",
  "data": {
    "date": "2026-10-12",
    "weekStart": "2026-10-12",
    "timezone": "Asia/Jakarta",
    "schedules": [
      {
        "id": "5b7d1e40-3333-4c5f-8a6b-000000000003",
        "system": "personalPlan",
        "sourceId": "0f1c9b7e-1111-4a2b-8c3d-000000000001",
        "sourceName": "Khatam Ramadhan",
        "title": "Hal. 29–32",
        "subtitle": "QS. Al-Baqarah: 142–176 · Juz 2",
        "status": "today",
        "dayNumber": 7,
        "startTime": null,
        "endTime": null,
        "prayerWindow": "subuh",
        "startedAt": "2026-10-12T05:04:00+07:00",
        "endedAt": "2026-10-12T05:19:00+07:00",
        "completedAt": "2026-10-12T05:19:00+07:00",
        "start": {
          "page": 29,
          "surah": 2,
          "verse": 142,
          "juz": 2,
          "surahNameId": "Al-Baqarah",
          "surahNameArabic": "البقرة"
        },
        "end": {
          "page": 32,
          "surah": 2,
          "verse": 176,
          "juz": 2,
          "surahNameId": "Al-Baqarah",
          "surahNameArabic": "البقرة"
        },
        "verseCount": 35,
        "estimatedReading": "9 mnt",
        "readingDuration": { "seconds": 900, "minutes": 15, "hours": 0.2 },
        "juz": { "label": "Juz 2", "juz": 2 },
        "isMine": true,
        "isOpenForRelay": false,
        "isOverdue": false,
        "member": null,
        "resumeFrom": null,
        "deepLink": {
          "kind": "personalSchedule",
          "scheduleId": "5b7d1e40-3333-4c5f-8a6b-000000000003"
        }
      },
      {
        "id": "c1a2f3b4-4444-4d6a-9e7c-000000000004",
        "system": "group",
        "sourceId": "9a3e5c2d-2222-4b3c-9d4e-000000000002",
        "sourceName": "Juz 4 Bareng",
        "title": "Porsi 3",
        "subtitle": "QS. Al-Baqarah: 176–200",
        "status": "taken",
        "dayNumber": 2,
        "startTime": "20:00",
        "endTime": "20:30",
        "prayerWindow": null,
        "startedAt": null,
        "endedAt": null,
        "completedAt": null,
        "start": {
          "page": 32,
          "surah": 2,
          "verse": 176,
          "juz": 2,
          "surahNameId": "Al-Baqarah",
          "surahNameArabic": "البقرة"
        },
        "end": {
          "page": 36,
          "surah": 2,
          "verse": 200,
          "juz": 2,
          "surahNameId": "Al-Baqarah",
          "surahNameArabic": "البقرة"
        },
        "verseCount": 25,
        "estimatedReading": "7 mnt",
        "juz": null,
        "isMine": true,
        "isOpenForRelay": false,
        "isOverdue": false,
        "member": {
          "id": "d9f0a1b2-5555-4e7b-8c9d-000000000005",
          "name": "Faru",
          "image": "https://storage.example.com/avatars/faru.jpg"
        },
        "resumeFrom": null,
        "deepLink": {
          "kind": "groupSlot",
          "groupId": "9a3e5c2d-2222-4b3c-9d4e-000000000002",
          "slotId": "c1a2f3b4-4444-4d6a-9e7c-000000000004"
        }
      }
    ],
    "habits": [
      {
        "id": "6d1a9c2e-1111-4a2b-8c3d-000000000001",
        "title": "Tilawah Al-Qur'an",
        "iconKey": "bookOpen",
        "mode": "increment",
        "value": 5,
        "target": 5,
        "status": "done"
      },
      {
        "id": "6d1a9c2e-2222-4a2b-8c3d-000000000002",
        "title": "Minum air",
        "iconKey": "droplet",
        "mode": "increment",
        "value": 2,
        "target": 8,
        "status": "inProgress"
      },
      {
        "id": "6d1a9c2e-3333-4a2b-8c3d-000000000003",
        "title": "Olahraga",
        "iconKey": "activity",
        "mode": "done",
        "value": 0,
        "target": null,
        "status": "pending"
      }
    ],
    "counts": { "total": 2, "completed": 0, "remaining": 2, "missed": 0 },
    "groupInfo": {
      "groupId": "9a3e5c2d-2222-4b3c-9d4e-000000000002",
      "memberCount": 30,
      "dailyTargetPages": 4
    },
    "plans": [
      {
        "system": "personalPlan",
        "sourceId": "0f1c9b7e-1111-4a2b-8c3d-000000000001",
        "sourceName": "Khatam Ramadhan",
        "status": "today",
        "hasSchedulesToday": true
      }
    ],
    "totals": {
      "seconds": 900,
      "minutes": 15,
      "hours": 0.2,
      "pagesRead": 4,
      "isTargetMet": true
    }
  }
}
```

**Field `schedules[]`:**

| Field                             | personal                                         | group                                                                    | Keterangan                                                                                                                                                                                       |
| --------------------------------- | ------------------------------------------------ | ------------------------------------------------------------------------ | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------ |
| `id`                              | `scheduleId`                                     | `slotId`                                                                 |                                                                                                                                                                                                  |
| `system`                          | `personalPlan`                                   | `group`                                                                  | Habit punya array sendiri, lihat `habits[]`                                                                                                                                                      |
| `sourceId` / `sourceName`         | `planId` / nama plan                             | `groupId` / nama grup                                                    |                                                                                                                                                                                                  |
| `title`                           | `Hal. 29–32`                                     | `Porsi 3`                                                                | Diturunkan, bukan teks bebas                                                                                                                                                                     |
| `status`                          | `completed`/`missed`/`today`/`upcoming`/`paused` | `scheduled`/`taken`/`done`/`missed`, plus `paused` bila grup belum mulai |                                                                                                                                                                                                  |
| `startTime` / `endTime`           | **selalu `null`**                                | `HH:mm` bila porsi punya jam                                             |                                                                                                                                                                                                  |
| `prayerWindow`                    | key `subuh`…`night` atau `null`                  | idem                                                                     | **Key saja**, tanpa label                                                                                                                                                                        |
| `start` / `end`                   | `Position`                                       | `Position`                                                               | `surah: 0` bila porsi belum dibagi                                                                                                                                                               |
| `verseCount` / `estimatedReading` | dari rentang ayat                                | dari rentang ayat                                                        | Estimasi, bukan hasil ukur                                                                                                                                                                       |
| `readingDuration`                 | `seconds`/`minutes`/`hours` baca **aktual**      | selalu nol                                                               | `SUM(reading_sessions.duration_seconds)` item itu, bukan selisih `startedAt`→`endedAt` (selisih ikut menghitung jeda antar sesi). Nol bila belum dibaca. Porsi grup tidak punya durasi per-porsi |
| `juz`                             | strip atau `null`                                | strip atau `null`                                                        |                                                                                                                                                                                                  |
| `isMine`                          | `true`                                           | `assignee_id == aku`                                                     | Klien wajib memakai ini untuk "giliranmu", bukan `status`                                                                                                                                        |
| `isOpenForRelay`                  | `false`                                          | `open_for_relay`                                                         | Bisa `true` bersamaan `isMine`                                                                                                                                                                   |
| `isOverdue`                       | `false`                                          | tanggal < hari ini & belum `done`                                        |                                                                                                                                                                                                  |
| `member`                          | `null`                                           | `{ id, name, image }` atau `null`                                        |                                                                                                                                                                                                  |
| `deepLink`                        | `{ kind: "personalSchedule", scheduleId }`       | `{ kind: "groupSlot", groupId, slotId }`                                 |                                                                                                                                                                                                  |

**Urutan `schedules[]`:** yang punya `startTime` dulu (naik), lalu personal menurut `startedAt`,
lalu `sourceId` + `id` naik. Deterministik.

**Field `habits[]`:** satu baris untuk **setiap** habit aktif (`source = "manual"`) pada tanggal
itu, sejak tanggal `startDate`-nya — tanggal sebelum habit mulai tidak dibawa. Habit yang belum
disentuh tampil `value: 0`; tanggal lampau yang belum tuntas berstatus `"missed"`. Urut `isPinned`
desc lalu `createdAt`. Terpisah dari `schedules[]` dan **tidak** dihitung ke `counts`.
`derived_tilawah` tidak pernah muncul.

| Field     | Tipe        | Keterangan                                                                                                                                                                                |
| --------- | ----------- | ----------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `id`      | string      | ID habit                                                                                                                                                                                  |
| `title`   | string      | Nama habit                                                                                                                                                                                |
| `iconKey` | string      | Kunci ikon katalog habit                                                                                                                                                                  |
| `mode`    | string      | `done` \| `increment`                                                                                                                                                                     |
| `value`   | int         | Hitungan hari itu; `0` bila belum disentuh                                                                                                                                                |
| `target`  | int \| null | Kuota harian mode `increment`; `null` untuk mode `done`                                                                                                                                   |
| `status`  | string      | `done` (target tercapai) \| `inProgress` (mode `increment`, `value > 0` belum target, hari ini/depan) \| `pending` (`value: 0`, hari ini/depan) \| `missed` (tanggal lampau belum tuntas) |

**`groupInfo.dailyTargetPages`** diturunkan dari rentang ayat target grup ÷ jumlah porsi ÷ 10 ayat
per halaman, dibulatkan ke atas (minimal 1). Bernilai `0` bila grup belum punya target ayat.

**`plans[]`** memuat plan/grup aktif pada tanggal itu yang **tidak menghasilkan** `schedules`
(mis. hari jeda, grup belum dimulai), supaya klien bisa menampilkan "Hari jeda" alih-alih hari
kosong.

**`counts`:** `total` = `len(schedules)`; `completed` = status `done`/`completed`;
`missed` = `missed`; `remaining` = `total − completed − missed`.

**Error:**

| HTTP  | Code                    | Kapan                              |
| ----- | ----------------------- | ---------------------------------- |
| `400` | `INVALID_DATE_RANGE`    | `date` bukan `YYYY-MM-DD` yang sah |
| `401` | `UNAUTHORIZED`          | Token tidak ada/tidak sah          |
| `500` | `INTERNAL_SERVER_ERROR` | Query/DB gagal                     |

---

## 12. Habit Tracker (`/api/v1/habits`)

**Auth (semua endpoint):** API Security Headers + `Authorization: Bearer <accessToken>`.

**Fitur gratis** — tidak ada tier Free/Pro maupun gating entitlement. Semua pengguna mendapat seluruh kemampuan habit dan checklist sholat.

**Zona waktu:** semua tanggal adalah tanggal lokal pengguna — header `X-Timezone` (§0.4) → `users.timezone` → `Asia/Jakarta`. Menulis tanggal masa depan ditolak.

**Pengingat habit:** `reminderEnabled` + `reminderTime` hanya menyimpan konfigurasi alarm harian. Alarm **dijadwalkan lokal oleh perangkat**, bukan push dari server; detail perilaku ada di `docs/features/habit.md` §3.2–§3.3 dan §4. Waktu adalah wall-clock `HH:mm` tanpa zona, mengikuti zona perangkat saat dijadwalkan. Quiet hours di `/reminders` **tidak** berlaku untuk alarm habit.

**Dua konsep yang dipisah:**

| Konsep        | Model                                                      | Dibuat oleh                           |
| ------------- | ---------------------------------------------------------- | ------------------------------------- |
| Habit         | Tabel `habits` + `habit_entries`                           | Pengguna (`POST /habits`)             |
| Sholat fardhu | Katalog tetap 5 key di kode + tabel `prayer_logs` (sparse) | Tidak ada pembuatan; 5 key selalu ada |

Katalog sholat tetap: `subuh`/`sunrise`, `dzuhur`/`sun`, `ashar`/`cloudSun`, `maghrib`/`sunset`, `isya`/`moon`. Tidak ada operasi buat/ubah/arsip sholat — pengguna hanya menandai selesai. Jaminan "tepat 5 per hari" berasal dari katalog, bukan baris database.

**Domain `Habit`:**

| Field             | Tipe           | Keterangan                                                                                                                                                                                                                                                                                                                                |
| ----------------- | -------------- | ----------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `id`              | string (UUID)  | PK                                                                                                                                                                                                                                                                                                                                        |
| `title`           | string         | 1–100 karakter                                                                                                                                                                                                                                                                                                                            |
| `iconKey`         | string         | kunci ikon Lucide, tanpa prefiks                                                                                                                                                                                                                                                                                                          |
| `category`        | enum           | `prayer` \| `worship` \| `quran` \| `selfCare` \| `learning` \| `other` \| `exercise` \| `health` \| `sleep` \| `family` \| `work` \| `social` \| `morning` \| `night` \| `food` \| `finance` \| `hobby` \| `household` \| `creativity` \| `writing` \| `music` \| `hygiene` \| `reflection` \| `productivity` \| `cooking` \| `language` |
| `mode`            | enum           | `done` \| `increment`                                                                                                                                                                                                                                                                                                                     |
| `scheduleLabel`   | string         | teks bebas, boleh kosong                                                                                                                                                                                                                                                                                                                  |
| `reminderEnabled` | bool           | `true` bila alarm harian aktif; default `false`                                                                                                                                                                                                                                                                                           |
| `reminderTime`    | string \| null | wall-clock `HH:mm` (24 jam, tanpa zona), `null` bila belum diatur; tetap terisi walau `reminderEnabled=false`                                                                                                                                                                                                                             |
| `target`          | int \| null    | wajib `>= 1` untuk `increment`; `null` untuk `done`                                                                                                                                                                                                                                                                                       |
| `targetUnit`      | string         | wajib terisi untuk `increment`                                                                                                                                                                                                                                                                                                            |
| `isPinned`        | bool           | habit prioritas, tampil paling atas                                                                                                                                                                                                                                                                                                       |
| `source`          | enum           | `manual` \| `derived_tilawah`                                                                                                                                                                                                                                                                                                             |
| `status`          | enum           | `active` \| `archived` \| `upcoming` (read-only, diturunkan saat `startDate` > hari ini)                                                                                                                                                                                                                                                  |
| `startDate`       | string         | tanggal lokal `YYYY-MM-DD` kapan habit mulai bisa dicentang; default hari ini saat dibuat                                                                                                                                                                                                                                                 |
| `streak`          | int            | hari selesai beruntun berakhir kemarin; hari ini yang belum selesai **tidak** memutus streak (dihitung server sebagai agregasi SQL)                                                                                                                                                                                                       |
| `doneToday`       | bool           | selesai hari ini menurut `X-Timezone`                                                                                                                                                                                                                                                                                                     |
| `entries`         | array          | `{ "date": "YYYY-MM-DD", "value": int }`, urut menurun                                                                                                                                                                                                                                                                                    |

### 12.1 `GET /api/v1/habits` — Daftar habit + checklist sholat hari ini

- **Query Params:**
  - `status` (optional, default `active`): `active` \| `archived`
  - `from` (optional, `YYYY-MM-DD`, default hari pertama bulan sebelumnya)
  - `to` (optional, `YYYY-MM-DD`, default hari ini)
- Rentang `from`–`to` maksimal **366 hari**; rentang lebih panjang dibaca lewat §12.5.

**Response `200 OK`:**

```json
{
  "code": "200",
  "message": "success",
  "data": {
    "prayers": {
      "date": "2026-11-05",
      "total": 5,
      "doneCount": 2,
      "items": [
        {
          "prayerKey": "subuh",
          "title": "Subuh",
          "iconKey": "sunrise",
          "done": true
        },
        {
          "prayerKey": "dzuhur",
          "title": "Dzuhur",
          "iconKey": "sun",
          "done": true
        },
        {
          "prayerKey": "ashar",
          "title": "Ashar",
          "iconKey": "cloudSun",
          "done": false
        },
        {
          "prayerKey": "maghrib",
          "title": "Maghrib",
          "iconKey": "sunset",
          "done": false
        },
        {
          "prayerKey": "isya",
          "title": "Isya",
          "iconKey": "moon",
          "done": false
        }
      ]
    },
    "habits": [
      {
        "id": "6d1a9c2e-1111-4a2b-8c3d-000000000001",
        "title": "Tilawah Al-Qur'an",
        "iconKey": "bookOpen",
        "category": "quran",
        "mode": "increment",
        "scheduleLabel": "Setelah Subuh",
        "target": 5,
        "targetUnit": "halaman",
        "isPinned": true,
        "source": "manual",
        "status": "active",
        "streak": 12,
        "doneToday": false,
        "reminderEnabled": true,
        "reminderTime": "05:00",
        "entries": [
          { "date": "2026-11-05", "value": 3 },
          { "date": "2026-11-04", "value": 5 }
        ]
      }
    ]
  }
}
```

| Field               | Keterangan                                            |
| ------------------- | ----------------------------------------------------- |
| `prayers.date`      | tanggal lokal yang dipakai untuk `done`               |
| `prayers.total`     | selalu `5` (katalog)                                  |
| `prayers.doneCount` | jumlah `done=true` hari itu                           |
| `prayers.items[]`   | selalu 5 item, urut `subuh`→`isya`                    |
| `habits[]`          | urut `isPinned` desc, lalu `createdAt`                |
| `entries[]`         | hanya tanggal dalam rentang `from`–`to`, urut menurun |

Habit `derived_tilawah` menyintesis `entries` dari aktivitas bacaan (tanggal dengan setidaknya satu sesi baca).

**Error:** `401 UNAUTHORIZED` · `400 INVALID_REQUEST` (`from`/`to` tidak sah, `from > to`, atau rentang melebihi 366 hari).

### 12.2 `POST /api/v1/habits` — Buat habit

- Idempoten bila `requestId` dikirim: dijamin atomik oleh unique index `(user_id, request_id)`, sehingga retry dengan `requestId` yang sama mengembalikan habit yang sama (tidak membuat duplikat).

**Request Body:**

```json
{
  "requestId": "f3b2c1a0-1111-2222-3333-444455556666",
  "title": "Tadabbur 1 ayat",
  "iconKey": "book",
  "category": "quran",
  "mode": "done",
  "scheduleLabel": "Setelah Maghrib",
  "target": null,
  "targetUnit": "",
  "isPinned": false,
  "source": "manual",
  "startDate": "2026-11-10",
  "reminderEnabled": true,
  "reminderTime": "05:00"
}
```

- `startDate` opsional (`YYYY-MM-DD`, default hari ini menurut `X-Timezone`). Tanggal mulai boleh di masa depan: habit berstatus `upcoming`, tidak bisa dicentang, dan otomatis `active` pada tanggal itu.
- `target`/`targetUnit` wajib bila `mode = "increment"`; harus `null`/kosong bila `mode = "done"`.
- `iconKey` harus salah satu dari allowlist: `sunrise`, `sun`, `cloudSun`, `sunset`, `moon`, `star`, `bookOpen`, `book`, `heart`, `handHeart`, `activity`, `droplet`, `bed`. Nilai lain ditolak `400 INVALID_REQUEST`.
- `scheduleLabel` maksimal 100 karakter; `targetUnit` maksimal 40 karakter.
- `reminderEnabled` opsional, default `false`. `reminderTime` opsional, default `null`. Format `reminderTime` wajib `HH:mm` 24 jam. `reminderEnabled = true` mewajibkan `reminderTime` terisi; pelanggaran → `400 INVALID_REQUEST`.
- `category` harus salah satu dari 26 nilai: `prayer`, `worship`, `quran`, `selfCare`, `learning`, `other`, `exercise`, `health`, `sleep`, `family`, `work`, `social`, `morning`, `night`, `food`, `finance`, `hobby`, `household`, `creativity`, `writing`, `music`, `hygiene`, `reflection`, `productivity`, `cooking`, `language`. Checklist sholat fardhu tetap terpisah di §12.6/§12.7; `category: "prayer"` pada habit hanyalah label.
- `source` opsional, default `manual`; hanya `manual` atau `derived_tilawah`. `derived_tilawah` dipaksa `mode = "done"`, `target = null`, `targetUnit = ""`, `reminderEnabled = false`, `reminderTime = null`, dan maksimal satu per user.
- Judul harus unik di antara habit aktif pengguna (tanpa membedakan huruf besar/kecil). Habit yang sudah diarsipkan atau dihapus membebaskan judulnya.

**Response `201 Created`:** objek `Habit` (bentuk sama dengan elemen `habits[]` di §12.1, `entries` kosong).

**Error:**

| HTTP  | Code              | Kapan                                                                                                                                                                                                     |
| ----- | ----------------- | --------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `400` | `INVALID_REQUEST` | `title`/`scheduleLabel` terlalu panjang, `category`/`mode`/`iconKey`/`source` tak dikenal, `target` tidak valid untuk mode, `reminderTime` tidak berformat `HH:mm`, atau `reminderEnabled=true` tanpa jam |
| `422` | `HABIT_DUPLICATE` | User sudah punya habit aktif dengan judul yang sama (tanpa membedakan huruf besar/kecil), atau sudah punya habit `source = "derived_tilawah"`                                                             |

### 12.3 `PATCH /api/v1/habits/:id` — Ubah / arsipkan habit

**Request Body** (semua field opsional, hanya yang dikirim yang berubah):

```json
{
  "title": "Tadabbur 1 ayat",
  "iconKey": "book",
  "target": 3,
  "targetUnit": "ayat",
  "isPinned": true,
  "status": "archived",
  "startDate": "2026-11-10",
  "reminderEnabled": true,
  "reminderTime": "04:30"
}
```

- `status` hanya boleh berpindah `active` ↔ `archived` (arsip lunak; history `habit_entries` **tidak dihapus**). `upcoming` adalah status turunan, bukan nilai input.
- `startDate` boleh diubah (`YYYY-MM-DD`) selama belum ada entry pada tanggal sebelum `startDate` baru; pelanggaran → `400 INVALID_REQUEST`.
- `category` dan `mode` tidak dapat diubah.
- Perubahan `target` tidak mengubah `habit_entries` masa lalu; hanya memengaruhi penilaian "done" ke depan.
- `reminderEnabled` dan `reminderTime` bersifat opsional dan **partial update**: field yang tidak dikirim tidak berubah.
  - `reminderEnabled: false` mematikan alarm tetapi mempertahankan `reminderTime`.
  - `reminderEnabled: true` tanpa `reminderTime` memakai jam lama; bila jam lama belum ada → `400 INVALID_REQUEST`.
  - `reminderTime: null` menghapus jam sekaligus memaksa `reminderEnabled = false`.
  - `reminderEnabled: true` bersama `reminderTime: null` dalam satu request ditolak `400 INVALID_REQUEST`.
  - Backend wajib membedakan field tidak dikirim vs bernilai `null`.
- Habit `source = "derived_tilawah"` hanya boleh diubah `status`/`isPinned`; request PATCH yang memuat field reminder apa pun ditolak seluruhnya dengan `422 HABIT_DERIVED_READ_ONLY`.
- Mengarsipkan habit tidak menghapus konfigurasi reminder; aplikasi membatalkan alarm lokalnya.

**Response `200 OK`:** objek `Habit` terbaru.

**Error:** `404 HABIT_NOT_FOUND` · `400 INVALID_REQUEST` (termasuk format reminder tidak sah atau `reminderEnabled=true` tanpa jam) · `422 HABIT_DUPLICATE` (judul bertabrakan dengan habit aktif lain) · `422 HABIT_DERIVED_READ_ONLY`.

### 12.4 `PUT /api/v1/habits/:id/entries/:date` — Set progres absolut (idempoten)

- **Path:** `:date` = `YYYY-MM-DD` tanggal lokal user; tanggal masa depan atau sebelum `startDate` habit ditolak.
- **Semantik:** nilai **absolut**, bukan delta — retry/double-tap aman tanpa drift.

**Request Body:**

```json
{ "value": 1 }
```

- Mode `done`: `value` hanya `0` (batalkan) atau `1` (selesai). `0` menghapus baris entry.
- Mode `increment`: `value >= 0` = hitungan hari itu. `0` menghapus baris entry.

**Response `200 OK`:**

```json
{
  "code": "200",
  "message": "success",
  "data": {
    "id": "6d1a9c2e-1111-4a2b-8c3d-000000000001",
    "date": "2026-11-05",
    "value": 1,
    "done": true,
    "streak": 12
  }
}
```

**Error:**

| HTTP  | Code                      | Kapan                                                                          |
| ----- | ------------------------- | ------------------------------------------------------------------------------ |
| `400` | `INVALID_REQUEST`         | `date` tidak valid/masa depan/sebelum `startDate`, `value` di luar aturan mode |
| `404` | `HABIT_NOT_FOUND`         | Habit tidak ada / bukan milik pemanggil / berstatus `archived`                 |
| `422` | `HABIT_DERIVED_READ_ONLY` | Menulis entry pada habit `derived_tilawah`                                     |

### 12.5 `GET /api/v1/habits/:id/entries` — Riwayat per habit (berpaginasi)

- **Query Params:** `from` (wajib), `to` (wajib), `page` (default `1`), `limit` (default `31`, max `366`)

**Response `200 OK`:**

```json
{
  "code": "200",
  "message": "success",
  "data": [
    { "date": "2026-11-05", "value": 3 },
    { "date": "2026-11-04", "value": 5 }
  ],
  "pagination": {
    "page": 1,
    "limit": 31,
    "totalItems": 2,
    "totalPages": 1,
    "hasNextPage": false
  }
}
```

Habit `derived_tilawah` menyintesis `entries` dari aktivitas bacaan; pagination tetap dihitung di server.

**Error:** `400 INVALID_REQUEST` · `404 HABIT_NOT_FOUND`.

### 12.6 `GET /api/v1/habits/prayers` — Checklist sholat 5 waktu

- **Query Params:** `date` (optional, `YYYY-MM-DD`, default hari ini)
- **Response `200 OK`:** selalu tepat 5 item, urut `subuh` → `isya`, bentuk sama dengan `prayers` di §12.1.

```json
{
  "code": "200",
  "message": "success",
  "data": {
    "date": "2026-11-04",
    "total": 5,
    "doneCount": 5,
    "items": [
      {
        "prayerKey": "subuh",
        "title": "Subuh",
        "iconKey": "sunrise",
        "done": true
      },
      {
        "prayerKey": "dzuhur",
        "title": "Dzuhur",
        "iconKey": "sun",
        "done": true
      },
      {
        "prayerKey": "ashar",
        "title": "Ashar",
        "iconKey": "cloudSun",
        "done": true
      },
      {
        "prayerKey": "maghrib",
        "title": "Maghrib",
        "iconKey": "sunset",
        "done": true
      },
      { "prayerKey": "isya", "title": "Isya", "iconKey": "moon", "done": true }
    ]
  }
}
```

**Error:** `401 UNAUTHORIZED` · `400 INVALID_REQUEST` (`date` tidak valid atau masa depan).

### 12.7 `PUT /api/v1/habits/prayers/:prayerKey/entries/:date` — Tandai/batalkan sholat

- **Path:** `:prayerKey` = `subuh` \| `dzuhur` \| `ashar` \| `maghrib` \| `isya`; `:date` = `YYYY-MM-DD` tanggal lokal user.
- **Semantik:** status **absolut** `done` (idempoten) — `true` menandai, `false` membatalkan. Retry/double-tap aman.

**Request Body:**

```json
{ "done": true }
```

**Response `200 OK`:**

```json
{
  "code": "200",
  "message": "success",
  "data": {
    "date": "2026-11-05",
    "prayerKey": "subuh",
    "done": true,
    "doneCount": 3,
    "total": 5
  }
}
```

**Error:**

| HTTP  | Code              | Kapan                                                       |
| ----- | ----------------- | ----------------------------------------------------------- |
| `400` | `INVALID_REQUEST` | `prayerKey` tak dikenal, `date` tidak valid atau masa depan |
| `401` | `UNAUTHORIZED`    | Bearer token tidak ada/tidak sah                            |

### 12.8 `DELETE /api/v1/habits/:id` — Hapus permanen habit

- **Auth:** API Security Headers + Bearer Token.
- **Description:** Menghapus habit **permanen**, termasuk seluruh `habit_entries`-nya (cascade). Berbeda dari arsip (`PATCH status:"archived"`) yang mempertahankan history. Menghapus habit `derived_tilawah` membebaskan slot sehingga pengguna bisa membuat habit turunan baru.

**Response `204 No Content`** (tanpa body).

**Error:**

| HTTP  | Code              | Kapan                                   |
| ----- | ----------------- | --------------------------------------- |
| `401` | `UNAUTHORIZED`    | Bearer token tidak ada/tidak sah        |
| `404` | `HABIT_NOT_FOUND` | Habit tidak ada / bukan milik pemanggil |

---

## 13. Milestones (`/api/v1/milestones`)

Milestone adalah angka **seumur hidup** dan tersedia untuk **Free**. Endpoint ini
tidak boleh memakai gating Pro dan tidak boleh mengembalikan
`ANALYTICS_PRO_REQUIRED`. Aturan bisnis: `BR-MILESTONE-1 … BR-MILESTONE-13`.

### 13.1 Katalog lencana

Backend hanya memakai `code`, `family`, dan `target` untuk menentukan lencana
yang baru terbuka. `title`, `tier`, dan `shape` adalah milik aplikasi; kode
bersifat permanen dan tidak boleh diubah/dihapus setelah dirilis. Kode tak
dikenal di response wajib diabaikan klien.

| Code                    | Family   | Target | Title               | Tier      | Shape       |
| ----------------------- | -------- | ------ | ------------------- | --------- | ----------- |
| `juz_1`                 | juz      | 1      | 1 juz               | common    | shield      |
| `juz_5`                 | juz      | 5      | 5 juz               | common    | shield      |
| `juz_10`                | juz      | 10     | 10 juz              | rare      | octagon     |
| `juz_15`                | juz      | 15     | 15 juz              | rare      | octagon     |
| `juz_20`                | juz      | 20     | 20 juz              | epic      | rosette     |
| `juz_25`                | juz      | 25     | 25 juz              | mythic    | star        |
| `juz_30`                | juz      | 30     | Khatam              | legendary | crown       |
| `activity_1`            | activity | 1      | 1 jadwal            | common    | shield      |
| `activity_10`           | activity | 10     | 10 jadwal           | common    | shield      |
| `activity_25`           | activity | 25     | 25 jadwal           | common    | shield      |
| `activity_50`           | activity | 50     | 50 jadwal           | common    | shield      |
| `activity_75`           | activity | 75     | 75 jadwal           | common    | shield      |
| `activity_100`          | activity | 100    | 100 jadwal          | rare      | octagon     |
| `activity_150`          | activity | 150    | 150 jadwal          | rare      | octagon     |
| `activity_200`          | activity | 200    | 200 jadwal          | rare      | octagon     |
| `activity_250`          | activity | 250    | 250 jadwal          | epic      | rosette     |
| `activity_300`          | activity | 300    | 300 jadwal          | epic      | rosette     |
| `activity_400`          | activity | 400    | 400 jadwal          | mythic    | star        |
| `activity_500`          | activity | 500    | 500 jadwal          | legendary | crown       |
| `activity_600`          | activity | 600    | 600 jadwal          | legendary | dome        |
| `activity_700`          | activity | 700    | 700 jadwal          | legendary | mihrab      |
| `activity_800`          | activity | 800    | 800 jadwal          | legendary | lantern     |
| `activity_900`          | activity | 900    | 900 jadwal          | legendary | shamsa      |
| `activity_1000`         | activity | 1000   | 1000 jadwal         | legendary | tripleCrown |
| `streak_10`             | streak   | 10     | 10 hari streak      | common    | shield      |
| `streak_20`             | streak   | 20     | 20 hari streak      | rare      | octagon     |
| `streak_30`             | streak   | 30     | 30 hari streak      | rare      | octagon     |
| `streak_40`             | streak   | 40     | 40 hari streak      | epic      | rosette     |
| `streak_50`             | streak   | 50     | 50 hari streak      | epic      | rosette     |
| `streak_75`             | streak   | 75     | 75 hari streak      | mythic    | star        |
| `streak_100`            | streak   | 100    | 100 hari streak     | legendary | tripleCrown |
| `khatam_1`              | khatam   | 1      | Khatam ke-1         | common    | shield      |
| `khatam_2`              | khatam   | 2      | Khatam ke-2         | rare      | octagon     |
| `khatam_3`              | khatam   | 3      | Khatam ke-3         | rare      | octagon     |
| `khatam_5`              | khatam   | 5      | Khatam ke-5         | epic      | rosette     |
| `khatam_7`              | khatam   | 7      | Khatam ke-7         | mythic    | star        |
| `khatam_8`              | khatam   | 8      | Khatam ke-8         | legendary | crown       |
| `khatam_10`             | khatam   | 10     | Khatam ke-10        | legendary | tripleCrown |
| `pioneer_qurafy`        | special  | —      | Perintis Qurafy     | mythic    | shamsa      |
| `ramadan_khatam_2027`   | special  | —      | Khatam Ramadan 2027 | legendary | dome        |
| `dawn_guard`            | special  | —      | Penjaga Fajar       | epic      | lantern     |
| `night_guard`           | special  | —      | Penjaga Malam       | epic      | mihrab      |
| `ramadan_presence_2027` | special  | —      | Ramadan 2027        | rare      | ketupat     |

### 13.2 `GET /api/v1/milestones`

- **Auth:** API Security Headers + Bearer Token.
- **Tier:** Free (tanpa gating Pro).
- **Query/pagination:** tidak ada.
- **Header:** `X-Timezone` opsional, menentukan batas hari streak.

```json
{
  "code": "200",
  "message": "success",
  "data": {
    "juzCompleted": 8,
    "completedJuz": [1, 2, 3, 4, 5, 6, 7, 8],
    "schedulesCompleted": 42,
    "khatamCount": 1,
    "longestStreakDays": 30,
    "specialUnlocked": [
      { "code": "pioneer_qurafy", "unlockedAt": "2026-01-14T03:00:00Z" }
    ]
  }
}
```

| Field                | Catatan                                                                                                                                    |
| -------------------- | ------------------------------------------------------------------------------------------------------------------------------------------ |
| `juzCompleted`       | Jumlah juz tuntas, 0–30. Dihitung dari cakupan ayat jadwal `completed`, lintas plan.                                                       |
| `completedJuz`       | Nomor juz tuntas, urut naik, tanpa duplikat. Selalu array.                                                                                 |
| `schedulesCompleted` | Jumlah jadwal personal `completed` seumur hidup; bukan jumlah sesi.                                                                        |
| `khatamCount`        | Jumlah plan personal yang menutup seluruh 30 juz dalam plan itu, termasuk khatam berulang. Plan Juz 20–An-Nas tidak dihitung khatam penuh. |
| `longestStreakDays`  | Rekor hari berturut-turut dengan aktivitas bacaan personal. Bukan `currentStreak`.                                                         |
| `specialUnlocked`    | Koleksi langka yang sudah terbuka; selalu array.                                                                                           |

Error: `401 UNAUTHORIZED`, `500 INTERNAL_ERROR`.

### 13.3 Blok `milestone` pada response sesi

Response `POST /api/v1/tracker/khatam/schedules/:id/sessions` (§3.10) dan
`POST /api/v1/tracker/khatam/schedules/:id/complete` (§3.12) membawa field
tambahan `milestone`:

```json
"milestone": {
  "newlyUnlocked": ["juz_1", "streak_10"],
  "juzCompleted": 6,
  "schedulesCompleted": 12,
  "khatamCount": 1,
  "longestStreakDays": 30
}
```

- `newlyUnlocked` hanya berisi lencana yang **baru terbuka pada aksi itu**,
  termasuk kode `special`. Urut katalog: juz, activity, streak, khatam, special.
- Replay `requestId` yang sama mengembalikan `newlyUnlocked: []` dan progres
  saat ini; overlay tidak boleh muncul dua kali.
- `CreateSession` dapat membuka `streak_*` dan koleksi langka berbasis waktu.
  `juz_*`, `activity_*`, dan `khatam_*` baru terbuka lewat `Complete`.
- `pioneer_qurafy` ("Perintis Qurafy") terbuka pada aksi baca personal pertama
  (sesi atau `Complete`) untuk akun yang dibuat pada tahun rilis Qurafy
  (konstanta server, saat ini 2026), bukan saat akun dibuat.
- `schedulesCompleted` dan `khatamCount` tidak berubah pada `CreateSession`.
- Blok ini tidak mengirim `specialUnlocked` penuh dan tidak mengirim
  `completedJuz`.

---

## 14. Inspiration (`/api/v1/inspiration`)

**Auth:** Publik, sama seperti `/quran`. Bearer opsional: bila ada sesi valid, bahasa cadangan memakai `user_settings.language`; tanpa sesi request tetap dilayani. Katalog 12 kategori (10 ayat per kategori) di-embed di binary; teks ayat dan terjemahan dibaca dari tabel Quran saat request. Tidak ada CRUD dan tidak ada tabel baru.

**Bahasa:** query `lang` opsional, hanya `id` atau `en`. Tanpa `lang`, urutannya `Accept-Language` lalu `user_settings.language` lalu `id`. Nilai lain ditolak `400 INVALID_REQUEST` dengan pesan `lang must be id or en`.

### 14.1 `GET /api/v1/inspiration/categories`

**Response `200 OK`:**

```json
{
  "code": "200",
  "message": "success",
  "data": [
    {
      "slug": "patience",
      "title": "Sabar",
      "description": "Menahan diri dan tetap taat saat keadaan berat atau lambat berubah.",
      "quoteCount": 10,
      "coverAsset": "patience"
    }
  ]
}
```

`data` berisi array langsung, urut sesuai katalog. `coverAsset` adalah kunci aset cover yang dibundel di app.

### 14.2 `GET /api/v1/inspiration/categories/{slug}`

**Response `200 OK`:**

```json
{
  "code": "200",
  "message": "success",
  "data": {
    "slug": "patience",
    "title": "Sabar",
    "description": "Menahan diri dan tetap taat saat keadaan berat atau lambat berubah.",
    "translationResource": {
      "resourceId": 33,
      "language": "id",
      "attribution": "Terjemahan Kementerian Agama RI, Quran Foundation (resource 33)"
    },
    "verses": [
      {
        "verseKey": "2:45",
        "surahName": "Al-Baqarah",
        "surahNameArabic": "البقرة",
        "surahNumber": 2,
        "verseNumber": 45,
        "positionLabel": "Al-Baqarah · 2:45",
        "textUthmani": "وَٱسْتَعِينُوا۟ بِٱلصَّبْرِ وَٱلصَّلَوٰةِ ...",
        "textImlaei": "وَاسْتَعِينُوا بِالصَّبْرِ وَالصَّلَاةِ ...",
        "textIndopak": "وَاسۡتَعِيۡنُوۡا بِالصَّبۡرِ وَالصَّلٰوةِ ...",
        "translation": "Dan mintalah pertolongan (kepada Allah) dengan sabar dan salat ...",
        "reference": "QS. Al-Baqarah 2:45"
      }
    ]
  }
}
```

- `lang=id` memakai resource 33 (Kemenag), `lang=en` memakai resource 20 (Saheeh International). `translationResource.attribution` dikirim sekali per respons dan wajib ditampilkan.
- Urutan `verses[]` mengikuti urutan katalog, bukan urutan id ayat.
- `positionLabel` dipakai share card (`"Al-Baqarah · 2:45"`), `reference` untuk teks kutipan (`"QS. Al-Baqarah 2:45"`).
- Tiga varian teks dikirim apa adanya dari Quran: `textUthmani`, `textImlaei`, dan `textIndopak`. Kartu share wajib mengikuti kontrak font yang sama dengan §2.3: font Uthmani/Amiri/Scheherazade memakai `textImlaei`, font IndoPak memakai `textIndopak`. Jangan memakai `textUthmani` untuk kartu berfont non-Uthmani karena karakter seperti U+06DF bisa tampil sebagai dotted circle.
- Slug tidak dikenal: `404 INSPIRATION_CATEGORY_NOT_FOUND`.
- Katalog divalidasi saat startup: 12 kategori, 10 ayat, format `surah:ayah`, dan semua verse key harus ada di `quran.verses` beserta terjemahan 33 dan 20. Key yang hilang menggagalkan start dengan nama key-nya.

## 9. Endpoint Summary

```http
# Auth
POST /api/v1/auth/google
POST /api/v1/auth/refresh
POST /api/v1/auth/logout

# Entitlement
GET  /api/v1/me/entitlements
POST /api/v1/me/entitlements/acknowledge
GET  /api/v1/me/subscriptions/history
DELETE /api/v1/me?confirm=true
# Bentuk response ada di §9.1.1.
GET  /api/v1/subscriptions/plans
POST /api/v1/subscriptions/verify
POST /api/v1/subscriptions/webhook/:provider
POST /api/v1/admin/subscriptions/grant
# Bentuk lengkap endpoint di atas (auth, header, body, error) ada di §9.1.
# Webhook dipanggil toko (bukan aplikasi); verify dipanggil aplikasi setelah
# pembelian StoreKit/Play Billing; plans memasok katalog (fitur + SKU, tanpa
# harga — harga dibaca dari SDK toko); grant hanya untuk operator selama
# pembelian toko belum aktif.

# Quran (proxy + cache)
GET /api/v1/quran/metadata
GET /api/v1/quran/chapters
GET /api/v1/quran/chapters/:chapter/verses
GET /api/v1/quran/juz/:juz/verses
GET /api/v1/quran/schedules/:id/verses
GET /api/v1/quran/recitations
GET /api/v1/quran/recitations/:recitationId/chapters
GET /api/v1/quran/recitations/:recitationId/chapters/:chapter
GET /api/v1/quran/recitations/:recitationId/verses/:verseKey
GET /api/v1/quran/tafsirs/:verseKey

# Inspiration (katalog ter-embed)
GET /api/v1/inspiration/categories
GET /api/v1/inspiration/categories/:slug

# Khatam Plan
POST   /api/v1/tracker/khatam/plans
GET    /api/v1/tracker/khatam/plans/active
GET    /api/v1/tracker/khatam/plans?status=completed&page=:page&limit=:limit
GET    /api/v1/tracker/khatam/plans/archive/export
GET    /api/v1/tracker/khatam/plans/:id
GET    /api/v1/tracker/khatam/plans/:id/archive
GET    /api/v1/tracker/khatam/plans/:id/archive/share
GET    /api/v1/tracker/khatam/plans/:id/overview
POST   /api/v1/tracker/khatam/plans/:id/regenerate
POST   /api/v1/tracker/khatam/plans/:id/cancel
POST   /api/v1/tracker/khatam/plans/:id/pause
POST   /api/v1/tracker/khatam/plans/:id/resume

# Daily Schedule & Reading Session
GET  /api/v1/tracker/khatam/today
GET  /api/v1/tracker/khatam/plans/:id/schedules
GET  /api/v1/tracker/khatam/schedules/:id/sessions
POST /api/v1/tracker/khatam/schedules/:id/sessions
POST /api/v1/tracker/khatam/schedules/:id/complete

# Milestones (Free)
GET  /api/v1/milestones

# User Settings
GET   /api/v1/settings
PATCH /api/v1/settings

# Reminders
GET    /api/v1/reminders
PATCH  /api/v1/reminders
POST   /api/v1/reminders/disable
POST   /api/v1/reminders/devices
DELETE /api/v1/reminders/devices
POST   /api/v1/reminders/:id/opened

# Notifications
GET    /api/v1/notifications?page=:page&limit=:limit&category=:category&unreadOnly=:unreadOnly
GET    /api/v1/notifications/unread-count
GET    /api/v1/notifications/preferences
PATCH  /api/v1/notifications/preferences
PATCH  /api/v1/notifications/:id
POST   /api/v1/notifications/read-all

# Saved Verses (Favorites & Bookmarks)
GET    /api/v1/saved-verses
POST   /api/v1/saved-verses/favorite
POST   /api/v1/saved-verses/bookmark
PATCH  /api/v1/saved-verses/bookmark/:id
DELETE /api/v1/saved-verses/:id
DELETE /api/v1/saved-verses?surahNumber=:surahNumber&verseNumber=:verseNumber&type=:type
GET    /api/v1/saved-verses/status?surahNumber=:surahNumber

# Habit Tracker (gratis, tanpa tier; wire shape lengkap §12)
# Sholat fardhu = katalog tetap 5 key; tidak ada create/update/archive sholat.
GET    /api/v1/habits
POST   /api/v1/habits
PATCH  /api/v1/habits/:id
PUT    /api/v1/habits/:id/entries/:date
GET    /api/v1/habits/:id/entries?from=:from&to=:to&page=:page&limit=:limit
GET    /api/v1/habits/prayers?date=:date
PUT    /api/v1/habits/prayers/:prayerKey/entries/:date
DELETE /api/v1/habits/:id

# Analytics & Statistics
GET    /api/v1/analytics?period=:period&days=:days&recentLimit=:recentLimit&month=:month&year=:year&weekOffset=:weekOffset
GET    /api/v1/recaps/weekly?weekStart=:weekStart
# Satu endpoint untuk semua tab: period=week|month|year|all (§8.1). Tab tahunan
# = period=year → overview.type "yearly" (§8.2); endpoint /analytics/yearly sudah
# dihapus. Rekap mingguan di §8.3. Semuanya dibatasi ke Pro
# (422 ANALYTICS_PRO_REQUIRED / 422 WEEKLY_RECAP_PRO_REQUIRED).

# Calendar (jadwal berjalan: personal + Khatam Bareng, read-only)
# Bentuk lengkap ada di §11. Status diturunkan dari tanggal (BR-CAL-3), bukan
# menunggu scheduler. Plan cancelled/completed dan grup completed/archived
# tidak pernah muncul (BR-CAL-1).
GET    /api/v1/calendar?month=:month&from=:from&to=:to
GET    /api/v1/calendar/week?date=:date&weekOffset=:weekOffset
GET    /api/v1/calendar/day?date=:date

# Khatam Groups (Khatam Bareng — estafet)
# Wire shape lengkap (request/response + model data) ada di §3.20.
# Spesifikasi produk & business rule: docs/features/khatam-group.md.
# Bentuk field diselaraskan dengan model Dart UI mobile (wire shape = model Dart 1:1).
# Satu pengguna = satu grup aktif -> "grup milikku" (`/me`), bukan daftar.
# Mode hanya `estafet` di v1; mode `bersama` ditunda (422 GROUP_MODE_UNSUPPORTED).
# Join via kode hanya terbuka 7 hari pertama sejak grup mulai; setelah itu -> 409 INVITE_CLOSED.
# Path literal (`me`, `history`, `join`, `user-search`) didaftarkan sebelum `/{groupId}`.
GET    /api/v1/khatam/groups/me
POST   /api/v1/khatam/groups
GET    /api/v1/khatam/groups/history
GET    /api/v1/khatam/groups/history/:groupId
GET    /api/v1/khatam/groups/user-search?q=:q&excludeIds=:excludeIds
POST   /api/v1/khatam/groups/join
GET    /api/v1/khatam/groups/:groupId
PATCH  /api/v1/khatam/groups/:groupId
POST   /api/v1/khatam/groups/:groupId/start
GET    /api/v1/khatam/groups/:groupId/relay-slots?page=:page&limit=:limit&status=:status&date=:date
POST   /api/v1/khatam/groups/:groupId/relay-slots/:slotId/take
GET    /api/v1/khatam/groups/:groupId/invite
POST   /api/v1/khatam/groups/:groupId/invite/close
POST   /api/v1/khatam/groups/:groupId/invite/reopen
PUT    /api/v1/khatam/groups/:groupId/privacy
DELETE /api/v1/khatam/groups/:groupId/membership
POST   /api/v1/khatam/groups/:groupId/restore
GET    /api/v1/khatam/groups/:groupId/analytics
```

### 9.1 Subscription Endpoints (detail)

Ringkasan rutenya ada di daftar §9 di atas; bentuk lengkapnya di sini.

**Auth:** API Security Headers. Webhook **tidak** memakai reader JWT (dipanggil adapter toko); `verify` dan `plans` memakai Bearer Token; grant operator tidak memakai reader JWT — hanya lewat guard basic-auth `/api/v1`.

#### 9.1.1 `GET /api/v1/me/entitlements`

- **Auth:** API Security Headers + Bearer Token.
- **Description:** Snapshot entitlement kanonis pengguna. Sumber kebenaran tunggal untuk gating di sisi klien.

**Response `200 OK`:**

```json
{
  "tier": "pro",
  "status": "active",
  "expiresAt": "2027-01-01T00:00:00Z",
  "cancelAtPeriodEnd": false,
  "features": [
    "analytics_history",
    "archive_export",
    "archive_share",
    "reminder_weekend",
    "reminder_behind",
    "reminder_custom_send_hour",
    "unlimited_pause",
    "group_khatam_host",
    "weekly_recap",
    "background_audio",
    "share_card_styles",
    "pro_badge",
    "priority_feature_review"
  ],
  "limits": {
    "maxDaysPerPause": 0,
    "maxPausesPerPlan": 0,
    "maxTotalShiftDays": 0,
    "maxRemindersPerDay": 3
  },
  "newlyUnlocked": ["first_pro_member"],
  "trialEligible": true,
  "hasPurchases": true
}
```

_(Catatan: `tier` bernilai `free` atau `pro`; `status` salah satu dari `none`, `active`, `grace`, `expired`, `refunded`, `revoked`. `expiresAt` bernilai `null` untuk Free maupun langganan tanpa kedaluwarsa. `features` berisi daftar feature key yang **aktif** — inilah yang dibaca klien, bukan `tier`, supaya penambahan kemampuan baru tidak memerlukan perubahan klien. `newlyUnlocked` berisi kode lencana khusus yang **belum diakui** aplikasi untuk pembaca itu; field ini muncul di GET dan response verify dengan sumber yang sama, dan tidak menandai apa pun. Setelah aplikasi menampilkannya, panggil `POST /api/v1/me/entitlements/acknowledge` (§9.1.6) agar tidak muncul lagi. `trialEligible` bernilai `false` bila pembaca **pernah** memakai trial gratis; app memakainya untuk memilih label tombol paywall yang netral. Field ini hilang hanya pada respons lama, dan app boleh menganggapnya `true`. `hasPurchases` bernilai `true` bila ada minimal satu baris `subscriptions` atau `iap_verifications` untuk pembaca itu, apa pun statusnya; app memakainya sebagai gate sebelum memanggil restore. Bila lookup gagal, server menjawab `true` (konservatif) dan mencatat WARN.)_

**`limits` — batas mode jeda per paket:**

Server adalah sumber kebenaran angka batas jeda (`pkg/entitlement/limits.go`); klien **tidak** menyimpan salinannya. Nilai **0 berarti tanpa batas** (unmetered). Contoh ini adalah Pro: jeda tanpa batas, pengingat maksimal 3/hari.

| Field                | Arti                                              | Free | Pro               |
| -------------------- | ------------------------------------------------- | ---- | ----------------- |
| `maxDaysPerPause`    | Panjang satu jeda, inklusif                       | `5`  | `0` (tanpa batas) |
| `maxPausesPerPlan`   | Jumlah jeda (dan perpanjangan) per rencana        | `2`  | `0` (tanpa batas) |
| `maxTotalShiftDays`  | Total pergeseran tanggal target dari seluruh jeda | `10` | `0` (tanpa batas) |
| `maxRemindersPerDay` | Batas pengingat per hari lokal                    | `1`  | `3`               |

_(Catatan: `limits` disertakan pada **kedua** tier — pengguna Free pun menerima `5/2/10/1`. Nilai ini dipakai sheet jeda sebagai batas UX (disable tombol, batasi date picker) dan untuk menyusun pesan penolakan `422 PAUSE_\*_EXCEEDED` (§3.13), sehingga angka di copy tidak pernah menyimpang dari yang ditegakkan server.)_

#### 9.1.2 `POST /api/v1/subscriptions/webhook/:provider`

- **Auth:** API Security Headers (guard basic-auth) + verifikasi toko. Dipanggil **toko**, bukan aplikasi.
- **Path param:** `provider` bernilai `play_store` atau `app_store`.
- **Description:** Menerima pemberitahuan pembelian/perpanjangan/pembatalan/refund dari toko, lalu menyesuaikan entitlement pembaca.

**Alur verifikasi (toko asli):** verifikasi dilakukan **sebelum** body diubah menjadi entitlement, sehingga permintaan yang tidak lolos tidak pernah menyentuh langganan.

- **Google Play:** RTDN datang sebagai **Pub/Sub push**. Server memverifikasi **OIDC token** pada header `Authorization: Bearer <id_token>` terhadap audience `PLAY_PUBSUB_AUDIENCE` dan memastikan klaim `email`/`email_verified` cocok dengan `PLAY_PUBSUB_SERVICE_ACCOUNT` (diverifikasi ke Google). Setelah itu amplop Pub/Sub (`message.data`, base64) dibuka menjadi Developer Notification; state dan expiry diambil ulang dari Play (`purchases.subscriptionsv2.get`) sebelum ledger ditulis, sehingga event tanpa expiry tidak bisa memberi Pro permanen.
- **Apple App Store:** App Store Server Notifications **V2**. Body berisi `signedPayload` (JWS). Server memverifikasi rantai sertifikat (`x5c`) terhadap root Apple (`APPLE_ROOT_CA_PEM`) dan tanda tangan ES256-nya.
- **Development:** bila `IAP_ALLOW_HMAC=true` (hanya build dev) dan kredensial toko belum ada, guard HMAC interim dipakai: header `X-Qurafy-Signature` berisi digest HMAC-SHA256 (hex huruf kecil) dari **raw body** dengan `PLAY_STORE_WEBHOOK_SECRET` / `APP_STORE_WEBHOOK_SECRET`. Guard ini **ditolak** saat start pada build produksi.

**Resolusi pengguna:** `userId` **tidak** diambil dari payload (payload dapat dipalsukan bila tanda tangan bocor — SEC-WHK-1). Server mencari baris langganan berdasarkan `providerSubId` (purchase token Play) atau `originalTransactionId` (Apple dan perpanjangan Play). Bila tidak ada baris yang cocok, event tetap dicatat untuk audit tetapi **tidak** ada entitlement yang diberikan (tetap `200`, agar toko berhenti mengulang).

**Request Body Play (amplop Pub/Sub):**

```json
{
  "message": {
    "messageId": "136969346945",
    "data": "<base64 dari DeveloperNotification: {packageName, subscriptionNotification:{notificationType, purchaseToken}}>"
  }
}
```

**Request Body Apple (V2):**

```json
{
  "signedPayload": "<JWS berisi notificationType, data.signedTransactionInfo>"
}
```

**Request Body (envelope netral, untuk dev/HMAC):**

```json
{
  "eventId": "store-event-id",
  "eventType": "purchase",
  "payload": {
    "providerSubId": "sub_123",
    "originalTransactionId": "orig_123",
    "tier": "pro",
    "status": "active",
    "expiresAt": "2026-10-06T00:00:00Z",
    "cancelAtPeriodEnd": false,
    "environment": "production"
  }
}
```

_(Catatan: `eventId` dan `eventType` wajib; sisanya opsional dan bergantung jenis event. `eventType` mengikuti jenis event toko, misalnya `purchase`, `renewal`, `cancelled`, `refund`, `expired`, `grace`, `revoked`.)_

**Response `200 OK`:**

```json
{ "code": "200", "message": "success" }
```

_(Catatan: baris event dan baris langganan commit dalam **satu transaksi DB**. `eventId` yang diulang diserap sebagai duplikat — tetap `200`, tidak mengubah apa pun. Event `purchase` memakai id kanonik `purchase:<providerSubId>` yang sama dengan verify, sehingga urutan RTDN/verify mana pun tidak menggandakan entri riwayat. Status `refunded` bersifat **final**: event `revoked`/`expired`/`renewal` berikutnya pada token yang sama tetap dicatat sebagai fakta, tetapi tidak mengubah baris langganan. Jenis notifikasi yang belum dipetakan — termasuk `refund_review_pending` dan `unknown` — tetap dijawab `200` dan dicatat sebagai event tanpa mengubah entitlement, dengan log WARN berisi `event_id`, `event_type`, dan `order_id` bila ada. Hanya body yang tidak dapat dinormalisasi (data kosong, base64 rusak, JSON tidak terbaca) yang ditolak `400`, supaya Pub/Sub tidak mengulang pesan sah terus-menerus.)_

**Error:**

| HTTP  | Code                | Kapan                                                                         |
| ----- | ------------------- | ----------------------------------------------------------------------------- |
| `400` | `INVALID_REQUEST`   | Body tidak dapat dinormalisasi, `eventId`/`eventType` kosong                  |
| `401` | `SIGNATURE_INVALID` | Tanda tangan/OIDC hilang atau tidak cocok                                     |
| `400` | `INVALID_REQUEST`   | Provider belum dikonfigurasi (pesan: "this purchase provider is not enabled") |

#### 9.1.3 `GET /api/v1/subscriptions/plans`

- **Auth:** API Security Headers + Bearer Token.
- **Description:** Katalog paket yang boleh ditawarkan klien. **Tanpa harga** — harga resmi dibaca klien dari SDK toko (Play Billing / StoreKit), karena berbeda per region, mata uang, dan pajak lokal. Server memasok identitas, fitur (key untuk gating), **teks fitur siap tampil** (`featureItems`) untuk layar paywall, SKU, dan urutan — sehingga copy fitur bisa diubah lewat deploy server tanpa rilis aplikasi.

**Response `200 OK`:**

```json
{
  "plans": [
    {
      "id": "free",
      "tier": "free",
      "displayName": "Gratis",
      "billingPeriod": "",
      "features": [],
      "featureItems": [
        {
          "title": "Baca mushaf & audio qari",
          "subtitle": "Seluruh qari & terjemahan"
        },
        {
          "title": "Khatam tracker",
          "subtitle": "Satu rencana aktif & progres harian"
        },
        {
          "title": "Smart Recovery",
          "subtitle": "Pulihkan jadwal tanpa batas"
        },
        {
          "title": "Pengingat harian",
          "subtitle": "Satu pengingat setiap hari"
        }
      ],
      "sortOrder": 0,
      "highlighted": false
    },
    {
      "id": "pro_monthly",
      "tier": "pro",
      "displayName": "Qurafy Pro Bulanan",
      "billingPeriod": "monthly",
      "productIds": {
        "play_store": "qurafy_pro_monthly",
        "app_store": "qurafy.pro.monthly"
      },
      "features": ["analytics_history", "archive_export", "..."],
      "featureItems": [
        {
          "title": "Seluruh akses paket Free",
          "subtitle": "Termasuk 30 Juz & audio qari"
        },
        {
          "title": "Jeda tanpa batas",
          "subtitle": "Durasi, jumlah, dan pergeseran bebas"
        },
        {
          "title": "Analitik tilawah mendalam",
          "subtitle": "Grafik mingguan, bulanan & tahunan"
        },
        {
          "title": "Pengingat cerdas tilawah",
          "subtitle": "Otomatis saat weekend & tertinggal"
        },
        {
          "title": "Kustom jam notifikasi",
          "subtitle": "Fleksibel sesuai waktu luangmu"
        },
        {
          "title": "Ekspor riwayat ke CSV",
          "subtitle": "Simpan & bagikan pencapaian"
        }
      ],
      "sortOrder": 1,
      "highlighted": false
    },
    {
      "id": "pro_yearly",
      "tier": "pro",
      "displayName": "Qurafy Pro Tahunan",
      "billingPeriod": "yearly",
      "productIds": {
        "play_store": "qurafy_pro_yearly",
        "app_store": "qurafy.pro.yearly"
      },
      "features": ["analytics_history", "archive_export", "..."],
      "featureItems": [
        {
          "title": "Seluruh akses paket Free",
          "subtitle": "Termasuk 30 Juz & audio qari"
        },
        {
          "title": "Jeda tanpa batas",
          "subtitle": "Durasi, jumlah, dan pergeseran bebas"
        },
        {
          "title": "Analitik tilawah mendalam",
          "subtitle": "Grafik mingguan, bulanan & tahunan"
        },
        {
          "title": "Pengingat cerdas tilawah",
          "subtitle": "Otomatis saat weekend & tertinggal"
        },
        {
          "title": "Kustom jam notifikasi",
          "subtitle": "Fleksibel sesuai waktu luangmu"
        },
        {
          "title": "Ekspor riwayat ke CSV",
          "subtitle": "Simpan & bagikan pencapaian"
        }
      ],
      "sortOrder": 2,
      "highlighted": true
    }
  ]
}
```

_(Catatan: `billingPeriod` bernilai ``(Free),`monthly`, atau `yearly`. `productIds`hanya ada untuk paket berbayar.`features`adalah **feature key** untuk gating;`featureItems` adalah **teks siap tampil** (`title`tebal +`subtitle`pendukung, boleh kosong) supaya klien merender daftar fitur apa adanya tanpa menyimpan salinan copy-nya sendiri. Paket Pro bulanan dan tahunan berbagi`features`dan`featureItems`yang sama — yang membedakan hanya harga dan periode.`featureItems`Free berisi apa yang sudah dimiliki pembaca.`features` paket Pro selalu sama dengan daftar di §9.1.1. Produk sekali beli `qurafy_pro_lifetime` dan enam SKU Dukungan Qurafy (`qurafy_support_19k` … `qurafy_support_499k`) **tidak** ada di katalog ini — tidak dijual lewat paywall — tetapi tetap diterima verify. Dukungan Qurafy tidak pernah mengubah tier.)_

**Error:**

| HTTP  | Code           | Kapan                           |
| ----- | -------------- | ------------------------------- |
| `401` | `UNAUTHORIZED` | Bearer Token hilang/tidak valid |

#### 9.1.4 `POST /api/v1/subscriptions/verify`

- **Auth:** API Security Headers + Bearer Token + rate limit.
- **Description:** Dipanggil aplikasi setelah pembelian store selesai. Server memverifikasi bukti ke toko, lalu menulis entitlement. Ini jalur utama pembelian; webhook tetap dipakai untuk perpanjangan, refund, dan kedaluwarsa.

**Request Body:**

```json
{
  "provider": "play_store",
  "productId": "qurafy_pro_monthly",
  "purchaseToken": "<Play purchaseToken>"
}
```

_(Catatan: untuk `app_store`, kirim `transactionId` (bukan `purchaseToken`) yang berisi transaction id atau JWS. `provider` bernilai `play_store` atau `app_store`. Untuk produk sekali beli `qurafy_pro_lifetime`, server memakai `purchases.products.get` dan `purchases.products.acknowledge`, bukan `subscriptionsv2`; entitlement-nya Pro dengan `expiresAt` `null`. Refund/void dari RTDN mencabutnya lewat token tanpa membaca state langganan.)_

**Alur:** (1) cek `productId` ada di katalog; (2) panggil klien toko untuk verifikasi; (3) tulis baris `iap_verifications`, baris langganan, dan event purchase kanonik (`event_id` = `purchase:` + `providerSubId`) dalam **satu transaksi** (idempotensi lewat `(provider, transactionId, environment)` dan unique `event_id`); (4) invalidasi cache entitlement; (5) kembalikan snapshot terbaru.

_(Catatan: event purchase dari verify adalah sumber utama riwayat pembelian pertama, karena RTDN `PURCHASED` biasanya tiba sebelum baris langganan ada sehingga tidak bisa dipetakan ke pembaca. Verify berulang tidak menambah event karena `event_id` unik. Event RTDN yatim tidak di-backfill. Verify ulang pada token yang barisnya sudah `refunded` tidak menghidupkan Pro: snapshot dikembalikan apa adanya dan kejadiannya dicatat di log. Pembelian yang sudah terikat ke akun lain ditolak `409 PURCHASE_ALREADY_LINKED`; guard-nya ada di `ON CONFLICT ... WHERE subscriptions.user_id = EXCLUDED.user_id`, jadi seluruh transaksi verify (verifikasi, langganan, event, badge) tidak menulis sebagian.)_

_(Dukungan Qurafy: untuk `productId` `qurafy_support_19k`/`39k`/`79k`/`149k`/`299k`/`499k`, verify memakai jalur produk sekali beli, mencatat kontribusi (bukan baris langganan), memberi badge permanen `supporter_qurafy` pada dukungan pertama, lalu men-consume pembelian di toko agar SKU yang sama bisa dibeli lagi. Respons tetap `EntitlementsView`; tier tidak berubah dan `newlyUnlocked` berisi `supporter_qurafy` hanya untuk badge yang belum diakui. Gagal consume tidak menggagalkan verify: kontribusi tetap `verified` dan dicoba lagi pada verify/RTDN berikutnya; bila toko menjawab pembelian sudah di-consume, kontribusi langsung ditandai `consumed` (bukan retry abadi). Bila **semua** kontribusi pembaca sudah `refunded`, badge dicabut; masih ada satu yang tidak refunded maka badge tetap. Dukungan sah berikutnya memberi badge lagi.)_

**Response `200 OK`** — sama dengan §9.1.1 (`EntitlementsView`).

**Error:**

| HTTP  | Code                            | Kapan                                                                      |
| ----- | ------------------------------- | -------------------------------------------------------------------------- |
| `400` | `INVALID_REQUEST`               | Body bukan JSON, `provider`/`productId` kosong                             |
| `401` | `UNAUTHORIZED`                  | Bearer Token hilang/tidak valid                                            |
| `422` | `PURCHASE_PRODUCT_UNKNOWN`      | `productId` tidak ada di katalog, atau produk hasil verifikasi tidak cocok |
| `422` | `PURCHASE_RECEIPT_INVALID`      | Toko menolak bukti pembelian                                               |
| `409` | `PURCHASE_ALREADY_LINKED`       | Token/pembelian sudah terikat ke akun lain                                 |
| `503` | `PURCHASE_PROVIDER_UNAVAILABLE` | Kredensial provider belum dikonfigurasi atau toko tidak dapat dihubungi    |

#### 9.1.5 `POST /api/v1/admin/subscriptions/grant`

- **Auth:** API Security Headers (guard basic-auth) **saja** — sengaja tanpa reader JWT, supaya token klien yang bocor tidak bisa mencetak Pro.
- **Description:** Memberi Qurafy Pro secara manual sementara integrasi toko belum aktif, untuk mengaktifkan beta tester dan Anggota Pendiri tanpa struk toko. **Endpoint sementara** — hapus setelah pembelian mengalir lewat Google Play dan App Store.

**Request Body:**

```json
{
  "userId": "a3b8c9d0-1234-5678-90ab-cdef12345678",
  "durationDays": 30,
  "reason": "founding member"
}
```

_(Catatan: `durationDays` opsional — hilangkan untuk grant tanpa kedaluwarsa. `reason` opsional dan **tidak pernah** masuk log.)_

**Response `200 OK`:**

```json
{
  "userId": "a3b8c9d0-1234-5678-90ab-cdef12345678",
  "tier": "pro",
  "status": "active",
  "provider": "manual",
  "expiresAt": "2026-10-06T00:00:00Z"
}
```

_(Catatan: `provider` bernilai `manual` untuk grant operator; `expiresAt` bernilai `null` bila `durationDays` dihilangkan.)_

**Error:**

| HTTP  | Code                         | Kapan                                                      |
| ----- | ---------------------------- | ---------------------------------------------------------- |
| `400` | `SUBSCRIPTION_GRANT_INVALID` | Body bukan JSON, `userId` kosong, atau `durationDays` <= 0 |

#### 9.1.6 `POST /api/v1/me/entitlements/acknowledge`

- **Auth:** API Security Headers + Bearer Token + rate limit.
- **Description:** Menandai lencana dari `newlyUnlocked` sudah ditampilkan aplikasi, sehingga tidak dikembalikan lagi oleh `GET /me/entitlements` maupun response verify. Idempoten: kode yang tidak dikenal, sudah diakui, atau milik pembaca lain diabaikan dan tetap dijawab `200`, supaya aplikasi tidak macet mengulang.

**Request Body:**

```json
{
  "codes": ["first_pro_member"]
}
```

**Response `200 OK`:** `data` bernilai `null`.

**Error:**

| HTTP  | Code              | Kapan                                 |
| ----- | ----------------- | ------------------------------------- |
| `400` | `INVALID_REQUEST` | Body bukan JSON                       |
| `401` | `UNAUTHORIZED`    | Bearer Token hilang/tidak valid       |

#### 9.1.7 `GET /api/v1/me/subscriptions/history`

- **Auth:** API Security Headers + Bearer Token.
- **Description:** Timeline langganan pembaca, terbaru dulu. Entri `current` (langganan yang berlaku sekarang) selalu di depan bila pembaca pernah berlangganan, diikuti event toko. Tidak ada nominal, token, order id, atau payload mentah.
- **Query:** `limit` opsional (default `20`, maksimum `50`). Jumlah entri yang dikembalikan, termasuk `current`, tidak melebihi `limit`.

**Response `200 OK`:**

```json
{
  "entries": [
    {
      "type": "current",
      "productId": "qurafy_pro_monthly",
      "occurredAt": "2026-12-01T07:00:00Z",
      "status": "active",
      "expiresAt": "2027-01-01T07:00:00Z",
      "environment": "production",
      "cancelAtPeriodEnd": false
    },
    {
      "type": "renewal",
      "productId": "qurafy_pro_monthly",
      "occurredAt": "2026-12-01T07:00:00Z",
      "status": "active",
      "expiresAt": "2027-01-01T07:00:00Z",
      "environment": "production"
    }
  ]
}
```

_(Catatan: `type` bernilai `current`, `purchase`, `renewal`, `grace`, `cancelled`, `expired`, `refunded`, atau `revoked`. `occurredAt` adalah waktu event diproses server untuk event, dan `startedAt` langganan untuk `current`. `status` adalah keadaan setelah event itu. `environment` bernilai `production` atau `sandbox`; `productId` dan `environment` dihilangkan bila baris lama tidak menyimpannya. `cancelAtPeriodEnd` hanya relevan pada `current`. Event yang tidak bisa dipetakan ke pembaca tidak pernah dikembalikan.)_

**Error:**

| HTTP  | Code              | Kapan                                       |
| ----- | ----------------- | ------------------------------------------- |
| `400` | `INVALID_REQUEST` | `limit` bukan bilangan bulat positif        |
| `401` | `UNAUTHORIZED`    | Bearer Token hilang/tidak valid             |

---

## 10. Standard Error Format

```json
{
  "code": "KHATAM_PLAN_ALREADY_ACTIVE",
  "message": "user already has an active khatam plan",
  "requestId": "a1b2c3d4-000042"
}
```

Setiap respons (sukses maupun galat) membawa header `X-Request-Id` dengan nilai yang sama dengan `requestId` di body galat dan `request_id` di log server. Pengguna yang melapor cukup mengutip nilai itu untuk penelusuran.

Respons error dapat memuat field `data` (opsional) untuk konteks mesin yang dibutuhkan client, misalnya:

```json
{
  "code": "GROUP_HOST_LIMIT_EXCEEDED",
  "message": "host group quota exceeded for current plan",
  "data": {
    "maxGroups": 1
  }
}
```

| HTTP Status | Code Example                                   | Description                                                                                                                                   |
| ----------- | ---------------------------------------------- | --------------------------------------------------------------------------------------------------------------------------------------------- |
| `400`       | `INVALID_REQUEST`                              | Validation failure / invalid JSON / bad date format                                                                                           |
| `400`       | `PAUSE_END_DATE_REQUIRED`                      | Mode jeda tanpa tanggal selesai                                                                                                               |
| `400`       | `PAUSE_REASON_INVALID`                         | Kode alasan jeda tidak dikenal, atau catatan tanpa kode                                                                                       |
| `400`       | `PAUSE_REASON_NOTE_TOO_LONG`                   | Catatan alasan jeda melampaui 280 karakter                                                                                                    |
| `400`       | `REMINDER_SEND_HOUR_INVALID`                   | Jam kirim pengingat di luar 0–23                                                                                                              |
| `400`       | `REMINDER_TIMEZONE_INVALID`                    | Zona waktu pengingat bukan nama IANA yang sah                                                                                                 |
| `400`       | `REMINDER_QUIET_HOURS_INVALID`                 | Jam tenang pengingat tidak sah                                                                                                                |
| `400`       | `REMINDER_KIND_INVALID`                        | Jenis pengingat tidak dikenal                                                                                                                 |
| `400`       | `NOTIFICATION_CATEGORY_INVALID`                | Kategori pemberitahuan di luar `reminder`, `pencapaian`, `hikmah`, `recap`, `kelompok`                                                        |
| `400`       | `NOTIFICATION_SEND_HOUR_INVALID`               | Jam kirim mutiara ayat di luar 0–23                                                                                                           |
| `400`       | `INVALID_DATE_RANGE`                           | Parameter tanggal kalender bukan format sah, atau `from` > `to`                                                                               |
| `400`       | `CALENDAR_RANGE_TOO_WIDE`                      | Rentang kalender melebihi 42 hari                                                                                                             |
| `401`       | `UNAUTHORIZED`                                 | Missing/invalid API security headers atau JWT access token                                                                                    |
| `401`       | `SIGNATURE_INVALID`                            | Tanda tangan/OIDC webhook langganan tidak valid (ditolak sebelum menyentuh entitlement)                                                       |
| `400`       | `SUBSCRIPTION_GRANT_INVALID`                   | Body grant operator bukan JSON, `userId` kosong, atau `durationDays` <= 0                                                                     |
| `422`       | `PURCHASE_PRODUCT_UNKNOWN`                     | `productId` verifikasi pembelian tidak ada di katalog                                                                                         |
| `422`       | `PURCHASE_RECEIPT_INVALID`                     | Bukti pembelian ditolak toko                                                                                                                  |
| `503`       | `PURCHASE_PROVIDER_UNAVAILABLE`                | Kredensial provider IAP belum dikonfigurasi atau toko tidak dapat dihubungi                                                                   |
| `404`       | `SAVED_VERSE_NOT_FOUND`                        | Resource not found                                                                                                                            |
| `404`       | `HABIT_NOT_FOUND`                              | Habit tidak ada / bukan milik pemanggil / berstatus `archived`                                                                                |
| `404`       | `RECITER_NOT_FOUND`                            | Qari tidak ada atau tidak aktif pada daftar track audio                                                                                       |
| `404`       | `AUDIO_TRACK_NOT_FOUND`                        | Pasangan qari/surah tidak punya audio full-surah                                                                                              |
| `404`       | `KHATAM_ARCHIVE_NOT_FOUND`                     | Arsip tidak ada, bukan milik pengguna, belum completed, atau completion timestamp tidak valid                                                 |
| `409`       | `KHATAM_PLAN_ALREADY_ACTIVE`                   | Active plan conflict                                                                                                                          |
| `409`       | `KHATAM_PLAN_NOT_ACTIVE`                       | Rencana sudah selesai atau dibatalkan                                                                                                         |
| `409`       | `PLAN_NOT_PAUSED`                              | Resume diminta pada rencana yang tidak dijeda                                                                                                 |
| `409`       | `REMINDER_PLAN_REQUIRED`                       | Pengingat dinyalakan sebelum ada rencana khatam                                                                                               |
| `422`       | `OUT_OF_BOUNDS_VERSE`                          | Semantic validation error                                                                                                                     |
| `422`       | `HABIT_DERIVED_READ_ONLY`                      | Habit `derived_tilawah` hanya boleh diubah `status`/`isPinned`                                                                                |
| `422`       | `HABIT_DUPLICATE`                              | User sudah punya habit aktif dengan judul yang sama (tanpa membedakan huruf besar/kecil), atau sudah punya habit `source = "derived_tilawah"` |
| `422`       | `PAUSE_DURATION_EXCEEDED`                      | Panjang jeda melampaui batas paket                                                                                                            |
| `422`       | `PAUSE_COUNT_EXCEEDED`                         | Jumlah jeda per rencana melampaui batas paket                                                                                                 |
| `422`       | `PAUSE_TOTAL_SHIFT_EXCEEDED`                   | Total pergeseran target melampaui batas paket                                                                                                 |
| `422`       | `REMINDER_QUIET_HOURS_TOO_LONG`                | Jam tenang menyisakan kurang dari 240 menit bebas per hari                                                                                    |
| `422`       | `REMINDER_SEND_HOUR_CONFLICTS_QUIET_HOURS`     | Jam kirim jatuh di jam tenang tanpa waktu layak dalam 120 menit                                                                               |
| `422`       | `REMINDER_TIER_REQUIRED`                       | Jenis pengingat ini memerlukan Qurafy Pro                                                                                                     |
| `422`       | `REMINDER_CUSTOM_SEND_HOUR_PRO_REQUIRED`       | Jam kirim custom (`sendHour` bukan default server) memerlukan Qurafy Pro                                                                      |
| `422`       | `ARCHIVE_EXPORT_PRO_REQUIRED`                  | Ekspor archive CSV memerlukan Qurafy Pro                                                                                                      |
| `422`       | `ARCHIVE_SHARE_PRO_REQUIRED`                   | Ringkasan khatam untuk dibagikan memerlukan Qurafy Pro                                                                                        |
| `422`       | `ANALYTICS_PRO_REQUIRED`                       | Analytics (`GET /analytics`, semua `period`) memerlukan Qurafy Pro                                                                            |
| `422`       | `INVALID_REQUEST`                              | `GET /analytics?period=year` dengan `year` tahun masa depan                                                                                   |
| `422`       | `WEEKLY_RECAP_PRO_REQUIRED`                    | Weekly recap memerlukan Qurafy Pro                                                                                                            |
| `404`       | `GROUP_NOT_FOUND`                              | Group khatam tidak ditemukan                                                                                                                  |
| `403`       | `GROUP_NOT_MEMBER`                             | Pemanggil bukan anggota group                                                                                                                 |
| `403`       | `GROUP_HOST_ONLY`                              | Aksi host dijalankan oleh non-host                                                                                                            |
| `409`       | `GROUP_ALREADY_STARTED`                        | `POST /groups/:id/start` pada grup yang sudah berjalan                                                                                        |
| `409`       | `GROUP_NOT_ACTIVE`                             | Aksi tulis/keluar pada grup yang sudah `completed`/`archived`                                                                                 |
| `409`       | `GROUP_START_LOCKED`                           | `POST /groups/:id/start` saat `startDate` masih di depan tanpa `startNow:true`                                                                |
| `409`       | `GROUP_MEMBERS_PENDING`                        | `POST /groups/:id/start` saat ada anggota belum ACC (ulangi dengan `force:true`)                                                              |
| `409`       | `GROUP_NOT_ARCHIVED`                           | `POST /groups/:id/restore` pada grup yang tidak berstatus arsip                                                                               |
| `422`       | `GROUP_NAME_REQUIRED`                          | Nama grup kosong                                                                                                                              |
| `422`       | `GROUP_START_DATE_INVALID`                     | `startDate` lampau atau tidak lebih awal dari `targetDate`                                                                                    |
| `422`       | `GROUP_TARGET_DATE_INVALID`                    | `targetDate` invalid / sudah lewat                                                                                                            |
| `422`       | `GROUP_MODE_UNSUPPORTED`                       | `mode` selain `estafet` (mode `bersama` belum didukung)                                                                                       |
| `422`       | `GROUP_TIMEZONE_INVALID`                       | `timezone` pada `POST /groups` bukan nama IANA (mis. `"WIB"`, `"GMT+7"`) — kirim `Asia/Jakarta`, `Asia/Makassar`, `Asia/Jayapura`             |
| `422`       | `GROUP_RANGE_INVALID`                          | `startJuz` di luar 1–29 / `startSurah` di luar 1–78 / keduanya diisi pada `POST /groups`                                                      |
| `422`       | `GROUP_EMPTY`                                  | `POST /groups/:id/start` tanpa anggota minimum                                                                                                |
| `422`       | `GROUP_HOST_LIMIT_EXCEEDED`                    | Host melebihi kuota grup paketnya (Free dibatasi 1 grup) — naik Pro untuk beberapa grup                                                       |
| `409`       | `GROUP_FULL`                                   | Group sudah penuh (kapasitas sesuai paket host: Free 5 / Pro 50)                                                                              |
| `404`       | `INVITE_CODE_NOT_FOUND`                        | Kode undangan group tidak dikenal                                                                                                             |
| `409`       | `INVITE_CLOSED`                                | Undangan ditutup host / window join (7 hari pertama) lewat / grup sudah selesai (completed/archived)                                          |
| `409`       | `INVITE_WINDOW_EXPIRED`                        | Undangan lewat masa berlaku                                                                                                                   |
| `409`       | `INVITE_ALREADY_CLOSED`                        | Stop ulang undangan yang sudah ditutup                                                                                                        |
| `409`       | `RELAY_SLOT_ALREADY_TAKEN`                     | Porsi relay sudah dipegang anggota lain                                                                                                       |
| `409`       | `RELAY_SLOT_NOT_OPEN`                          | Porsi tidak terbuka untuk relay                                                                                                               |
| `403`       | `NOT_GROUP_PARTICIPANT`                        | Grup yang diminta bukan bagian dari riwayat pemanggil                                                                                         |
| `422`       | `PAUSE_QUOTA_EXCEEDED`                         | Gabung dengan `pause` melebihi kuota jeda paket                                                                                               |
| `422`       | `REMINDER_DAILY_LIMIT_EXCEEDED`                | Jumlah jenis pengingat melampaui batas paket                                                                                                  |
| `422`       | `REMINDER_DEVICE_LIMIT_EXCEEDED`               | Jumlah perangkat terdaftar melampaui batas                                                                                                    |
| `422`       | `NOTIFICATION_SEND_HOUR_CONFLICTS_QUIET_HOURS` | Jam kirim mutiara ayat jatuh di jam tenang tanpa waktu layak dalam 120 menit                                                                  |
| `429`       | `TOO_MANY_REQUESTS`                            | Rate limit exceeded                                                                                                                           |
| `500`       | `INTERNAL_SERVER_ERROR`                        | Internal server error                                                                                                                         |
