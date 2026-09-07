# Product Requirement Document (PRD) — Qurafy MVP

## Quran Khatam Workflow — Consolidated PRD

**Versi:** 2.0 (Gabungan dari PRD-GLOBAL.md + PROJECT-PRD.md)
**Status:** Final Draft — Siap untuk Development
**Fokus MVP:** Khatam Plan Workflow (fitur utama pertama)
**Stack:** Flutter (mobile) · Golang (backend) · PostgreSQL (core DB) · Redis (cache) · Quran API (eksternal)

---

## 0. Latar Belakang Produk

Qurafy dibangun karena kebutuhan yang sederhana namun sering tidak terpenuhi oleh aplikasi Quran pada umumnya: kemampuan untuk benar-benar **menyelesaikan** target khatam Al-Qur'an, bukan sekadar membaca tanpa arah.

Kebanyakan aplikasi Quran berhenti di level _reader_ — menampilkan teks, terjemahan, dan audio — tapi tidak menjawab pertanyaan paling praktis yang dihadapi pengguna setiap hari:

> **"Hari ini saya harus membaca sampai mana agar target khatam saya tercapai?"**

Qurafy diposisikan sebagai **workflow companion**, bukan reader biasa. Produk ini dibangun sebagai aplikasi mobile SaaS dengan arsitektur client-server penuh (Flutter di sisi mobile, Golang di sisi backend), dengan PostgreSQL sebagai database inti, Redis sebagai caching layer, dan Quran API eksternal sebagai sumber konten Al-Qur'an.

Filosofi produk yang menjadi dasar seluruh keputusan desain di dokumen ini:

> **"Plan the reading, not just display the Quran."**
> Reader adalah alat. **Khatam Plan adalah core product.**

Untuk rilis pertama (MVP), seluruh energi development difokuskan pada satu alur inti: pengguna dapat membuat rencana khatam, menerima jadwal bacaan harian, membaca sesuai batas hari tersebut, mencatat progres aktual, dan pada akhirnya menyelesaikan khatam-nya — dengan backend sebagai satu-satunya source of truth untuk status dan progress.

---

## 1. Product Overview

### 1.1 Vision

Qurafy adalah aplikasi mobile yang membantu pengguna membangun dan **menyelesaikan** target khatam Al-Qur'an — bukan sekadar Quran reader. Alur inti:

```
Set Target → Generate Plan → Daily Reading → Focus Mode
    → Record Reading → Track Progress → Adjust Plan → Complete Khatam
```

Pertanyaan yang selalu bisa dijawab aplikasi:

> **"Hari ini saya harus membaca sampai mana agar target khatam saya tercapai?"**

### 1.2 Target User

Muslim yang ingin membaca Al-Qur'an secara konsisten dengan target khatam tertentu.

- _"Saya ingin khatam dalam 30 hari."_
- _"Saya sudah sampai halaman 120, mau lanjut sampai selesai dalam 20 hari."_

### 1.3 Goals — MVP

1. User membuat target khatam berdasarkan posisi awal & tanggal target.
2. Sistem menghasilkan jadwal bacaan harian otomatis.
3. User tahu target bacaan hari ini kapan saja.
4. User membaca Al-Qur'an di dalam aplikasi (Reader).
5. Focus Mode membatasi bacaan hanya pada konten hari itu.
6. Sistem mencatat actual reading session (bisa lebih dari satu sesi per hari).
7. User melihat progress keseluruhan khatam.
8. Sistem mendeteksi hari yang terlewat (missed).
9. User bisa regenerate plan dari posisi bacaan terakhir tanpa kehilangan histori.
10. User menyelesaikan (khatam) plan-nya.

### 1.4 Non-Goals — MVP

Fitur berikut **secara eksplisit tidak dikerjakan** di rilis pertama:

- Hifz / Memorization tracker
- Habit tracker
- Notes & Favorites ayat
- Advanced analytics / streak dashboard
- Subscription / payment
- Social / community feature
- Offline synchronization
- Khatam Scan (OCR posisi via kamera)
- Audio murottal (bisa masuk MVP-lanjutan jika waktu memungkinkan, tapi tidak blocking)
- Email/password auth, OTP

Semua di atas → roadmap Phase 2 ke atas (lihat §12).

---

## 2. Core User Journey

```
Install App → Login (Google) → Create Khatam Plan
   → Choose Starting Position → Choose Target Date
   → System Generates Daily Schedule → Today's Reading
   → Focus Mode → Complete Reading → Progress Updated
   → (loop harian) → Khatam Completed 🎉
```

---

## 3. Authentication (MVP)

- **Metode:** Google Sign-In melalui Firebase Authentication saja.
- **Flow:**
  ```
  Flutter (Firebase Auth + Google provider) → Firebase ID Token
      → Go Backend POST /api/v1/auth/google
      → Verify Firebase ID Token → Find/Create User
      → Issue Access Token (JWT, short-lived ~15 menit)
        + Refresh Token (long-lived ~30 hari, disimpan di DB/Redis)
  ```
- Token disimpan di Flutter via `flutter_secure_storage`.
- Dio interceptor: auto-inject access token, deteksi 401 → refresh token → retry. **Concurrent 401 harus di-dedupe** menjadi satu refresh operation (tidak boleh N refresh paralel).
- Logout: refresh token dihapus dari DB, access token aktif masuk Redis blacklist sampai expired.
- **Future:** Email/password + OTP verification, multi-provider.

---

## 4. Quran Reader (MVP)

Backend Go menjadi **proxy + cache** terhadap Quran API eksternal — bukan sumber data primer.

```
Flutter → Go API → Redis (cache check)
                        ↓ cache miss
                    Quran API (external)
                        ↓
                    simpan ke Redis (TTL 12–24 jam) → response ke Flutter
```

Konten yang didukung MVP: Surah, Ayat, Juz, Page, Translation, Transliteration.
Mode tampilan: **Verse View** (list vertikal per ayat) dan **Mushaf View** (layout menyerupai mushaf cetak).

User settings terkait reader (per-user, disimpan di DB): `theme`, `reader_mode`, `arabic_font_size`, `show_translation`, `show_transliteration`.

**Future:** audio murottal (`just_audio`, streaming + background playback + verse highlight).

---

## 5. Khatam Plan — Fitur Utama MVP

### 5.1 Definisi

`KhatamPlan` adalah rencana yang menentukan bagaimana user menyelesaikan Al-Qur'an sampai target date tertentu.

> **Business Rule:** Satu user hanya boleh memiliki **1 active KhatamPlan** pada satu waktu. Plan lama (completed/cancelled) tetap disimpan sebagai histori.

### 5.2 Create Khatam Plan

User menentukan:

**a. Starting Position** (salah satu, source = `manual` untuk MVP):

- Juz (`Juz 12`)
- Surah + Ayat (`Al-Baqarah 2:120`)
- Page (`Page 235`)

**b. Target Date** — sistem menghitung `remaining_days = target_date - start_date`.

### 5.3 Schedule Generation

```
Remaining Quran Content ÷ Remaining Days → Daily Reading Target
```

- Unit distribusi yang dipakai konsisten: **page** sebagai unit utama (canonical), karena paling mudah divalidasi dan dipahami user, dengan `verse` sebagai representasi presisi tambahan pada `ReadingPosition` (lihat §6.3).
- Output: satu `PlanSchedule` row per hari, dari `start_date` sampai `target_date`.

### 5.4 Daily Reading Boundary (Hard Rule)

> User **hanya bisa membaca konten yang termasuk schedule hari itu.** Halaman di luar range hari tersebut terkunci (baik di Focus Mode maupun saat menandai completion) — walau reader/browsing biasa tetap bisa scroll bebas untuk referensi, **completion hanya valid untuk range hari berjalan**.

### 5.5 Reading Session

Satu hari bisa punya banyak sesi baca (user boleh baca terputus-putus):

```
Day 1 Target: Page 1 → 20
  Session #1: Page 1 → 10
  Session #2: Page 11 → 15
Actual progress: Page 1 → 15  (belum mencapai target)
```

Reading session menyimpan histori aktual, terpisah dari target schedule.

### 5.6 Schedule Status

Hanya 2 nilai **persisted**: `completed`, `missed`. Status "belum selesai & belum lewat waktu" dihitung on-the-fly (tidak disimpan sebagai `pending`).

- **Completed**: seluruh target hari itu telah dibaca (backend memvalidasi, bukan hanya trust dari Flutter).
- **Missed**: tanggal schedule sudah lewat tapi target belum tercapai. Actual reading yang sudah ada **tetap disimpan**, tidak dihapus.

### 5.7 Regenerate Plan

Dipicu user ketika kondisi aktual tidak lagi sesuai schedule (misal ada hari yang missed).

```
Last Actual Reading Position + Remaining Quran Content + Remaining Days
    → New Schedule (mulai dari hari ini)
```

> **Rule penting:** Regenerate **tidak pernah menghapus actual reading history**. Yang berubah hanya `PlanSchedule` ke depan. Progress yang sudah tercatat tidak pernah dianggap "belum dibaca".

### 5.8 Change Target Date

User bisa mengubah target date kapan saja pada plan aktif → trigger regenerate otomatis berbasis posisi baca terkini. Reading history tetap dipertahankan.

### 5.9 Khatam Completion

Ketika seluruh konten dari starting position sampai akhir Qur'an selesai dibaca → `KhatamPlan.status = completed` → tampilkan completion screen (jumlah hari, jumlah ayat, tanggal selesai).

### 5.10 Active Plan Constraint & Conflict Handling

Jika user mencoba membuat plan baru saat masih ada plan aktif:

```
Existing Active Plan → User creates new plan → Show confirmation
   → pilih: Cancel old plan  ATAU  keep & block
   → jika cancel → old plan status = 'cancelled' (histori tetap ada) → create new active plan
```

Constraint ini **di-enforce di database** (partial unique index) + validasi service layer, bukan hanya di Flutter.

### 5.11 Plan Overview (Detail Screen)

Halaman **Plan Detail** (lihat §11 — progress card, streak, "Today" card, "Full Journey" list per hari, consistency calendar) adalah satu screen yang butuh gabungan beberapa data sekaligus: plan aktif, progress terhitung (persentase, hari tersisa, streak), schedule hari ini, seluruh daftar schedule, dan status per-hari untuk consistency grid.

Alih-alih Flutter memanggil beberapa endpoint terpisah untuk merender satu screen ini (rawan race condition antar-request, lebih banyak round-trip di mobile, dan logic perhitungan progress/streak berisiko diduplikasi di client), backend menyediakan **satu aggregate endpoint read-only** khusus untuk screen ini: `GET /api/v1/tracker/khatam/plans/:id/overview` (§9).

Prinsip:

- Ini murni **read model tambahan**, bukan pengganti endpoint granular yang sudah ada (`plans/active`, `today`, `plans/:id/schedules`) — endpoint granular tetap dipakai untuk kebutuhan lain (home widget, notification deep link, background sync).
- Semua angka turunan (`percentCompleted`, `daysRemaining`, `streak`, status per hari untuk consistency grid) **dihitung di backend**, bukan di Flutter — supaya jadi satu sumber kebenaran dan konsisten dengan §5.6 (Schedule Status dihitung on-the-fly, bukan disimpan sebagai `pending`).
- Tidak ada business rule baru di endpoint ini — murni komposisi dari data plan + schedules yang sudah ada.

---

## 6. Domain Model (MVP)

### 6.1 Entity Relationship

```
User (1) ──── (0..1 active) KhatamPlan
                     │
                     └── (1..N) PlanSchedule
                                    │
                                    └── (0..N) ReadingSession

User (1) ──── (0..1) UserSettings
```

### 6.2 Entities

**User**
| Field | Type | Notes |
|---|---|---|
| id | UUID / TEXT | PK |
| firebase_uid | TEXT | unique, dari Firebase Authentication |
| name | TEXT | |
| email | TEXT | unique |
| image | TEXT | nullable |
| created_at / updated_at | TIMESTAMPTZ | |

**UserSettings** (1–1 dengan User)
| Field | Type | Notes |
|---|---|---|
| user_id | TEXT | PK/FK → users.id |
| theme | ENUM('light','dark','system') | default 'system' |
| reader_mode | ENUM('verse','mushaf') | default 'verse' |
| arabic_font_size | INTEGER | default 4 |
| show_translation | BOOLEAN | default true |
| show_transliteration | BOOLEAN | default true |

**KhatamPlan** — root aggregate MVP
| Field | Type | Notes |
|---|---|---|
| id | UUID | PK |
| user_id | TEXT | FK → users.id |
| name | TEXT | optional label, mis. "Ramadhan Plan" |
| start_position | JSONB / composite | lihat ReadingPosition §6.3 |
| start_source | ENUM('manual','scan') | MVP hanya 'manual'; 'scan' disiapkan untuk Phase 2 |
| start_date | DATE | |
| target_date | DATE | |
| status | ENUM('active','completed','cancelled') | |
| created_at / updated_at | TIMESTAMPTZ | |

`UNIQUE (user_id) WHERE status = 'active'` → enforce 1 active plan per user di level DB.

**PlanSchedule**
| Field | Type | Notes |
|---|---|---|
| id | UUID | PK |
| plan_id | UUID | FK → khatam_plans.id, ON DELETE CASCADE |
| day_number | INTEGER | urutan hari ke-N dalam plan |
| scheduled_date | DATE | |
| start_position | JSONB | ReadingPosition |
| end_position | JSONB | ReadingPosition |
| status | ENUM('completed','missed') | nullable = belum ditentukan (dihitung on-the-fly) |
| created_at / updated_at | TIMESTAMPTZ | |

`UNIQUE (plan_id, day_number)`, index `(plan_id, scheduled_date)`.

**ReadingSession**
| Field | Type | Notes |
|---|---|---|
| id | UUID | PK |
| schedule_id | UUID | FK → plan_schedules.id |
| start_position | JSONB | ReadingPosition |
| end_position | JSONB | ReadingPosition |
| started_at | TIMESTAMPTZ | |
| ended_at | TIMESTAMPTZ | nullable jika sesi masih berjalan |
| duration_seconds | INTEGER | computed atau disimpan langsung |
| created_at | TIMESTAMPTZ | |

### 6.3 Value Object: `ReadingPosition` (canonical)

Disimpan sebagai JSONB (atau kolom komposit) agar konsisten di seluruh sistem — **satu definisi posisi, dipakai di `KhatamPlan.start_position`, `PlanSchedule.start/end_position`, `ReadingSession.start/end_position`.**

```json
{
  "page": 120,
  "surah": 5,
  "verse": 32,
  "juz": 6
}
```

`page` adalah unit primer untuk kalkulasi schedule; field lain untuk presisi & tampilan reader.

### 6.4 Dropped dari skema PROJECT-PRD (masuk roadmap, bukan MVP)

`memorization_goals`, `memorization_progress`, `memorization_repeat_targets`, `memorization_mastered_ranges`, `habits`, `habit_entries`, `favorite_verses`, `verse_notes`, `verse_note_tags`, `user_activity` (streak/analytics agregat). Skema-skema ini **tidak dibuat di migration MVP** — akan didesain ulang saat domain terkait masuk roadmap agar tidak membebani migration awal dengan tabel yang belum dipakai.

---

## 7. Business Rules (MVP) — Ringkasan Wajib

1. Satu user hanya memiliki satu `active` KhatamPlan.
2. Satu KhatamPlan memiliki banyak `PlanSchedule` (1 per hari).
3. Satu `PlanSchedule` dapat memiliki banyak `ReadingSession`.
4. User hanya dapat menandai completion untuk konten yang termasuk schedule hari itu (hard boundary).
5. Schedule = `completed` hanya jika **seluruh** target hari itu selesai — validasi di **backend**.
6. Schedule yang tidak selesai sampai `scheduled_date` berakhir → `missed`. Actual reading tetap tersimpan.
7. Regenerate **tidak pernah menghapus** actual reading history.
8. Regenerate menghitung ulang schedule dari **posisi bacaan aktual terakhir**, bukan dari target lama.
9. Mengubah target date tidak menghapus reading history.
10. Backend adalah **source of truth** untuk progress & completion — Flutter tidak pernah menjadi otoritas status.

---

## 8. Architecture

### 8.1 Backend (Go)

```
HTTP Handler → Use Case / Service → Repository → PostgreSQL
                                          ↓
                                   Quran Service → Redis → Quran API (external)
```

Struktur folder (domain-based clean architecture):

```
/internal
    /auth
    /read       (Quran reader/proxy)
    /tracker    (Khatam Plan domain)
    /middleware (JWT auth, rate limit)
/pkg
    /database   (pgx pool, migration)
    /redis
    /quran      (external client)
```

### 8.2 Flutter

```
Presentation (UI, state) → Domain (use case, business rules)
    → Data (DTO, repository impl) → Remote Data Source (Dio) → Go API
```

```
/lib
├── core (network/Dio+interceptor, theme, routing/GoRouter)
├── features
│   ├── auth
│   ├── read     (Verse View, Mushaf View)
│   ├── khatam   (create plan, today, focus mode, progress)
│   └── settings
└── main.dart
```

State management: Riverpod atau BLoC (isolasi business logic ketat, sesuai learning goal).

### 8.3 Redis — Use Case MVP (jangan overload semua use case sekaligus)

- **Quran cache**: `quran:chapter:<id>`, `quran:page:<page>`, `quran:juz:<juz>` — TTL 12–24 jam.
- **Rate limiting** endpoint sensitif (auth, complete schedule).
- **Refresh token / blacklist** access token saat logout.
- Streak cache & session store lanjutan → **ditunda ke Phase 2** karena streak bukan MVP.

### 8.4 Model Online-Only

Tidak ada offline sync di MVP. Semua mutasi (create plan, complete reading, regenerate) real-time ke Go API. Quran content boleh di-cache di memori Flutter untuk kelancaran render selama sesi, tapi status mutasi selalu bergantung response server.

---

## 9. API Contract (MVP)

```http
# Auth
POST /api/v1/auth/google
POST /api/v1/auth/refresh
POST /api/v1/auth/logout

# Quran (proxy + cache)
GET /api/v1/quran/chapters
GET /api/v1/quran/chapters/:chapter/verses
GET /api/v1/quran/juz/:juz/verses
GET /api/v1/quran/pages/:page

# Reading (generic reader progress, non-khatam)
GET /api/v1/read/progress

# Khatam Plan
POST   /api/v1/tracker/khatam/plans
GET    /api/v1/tracker/khatam/plans/active
GET    /api/v1/tracker/khatam/plans/:id
GET    /api/v1/tracker/khatam/plans/:id/overview   # aggregate read model untuk Plan Detail screen (§5.11): progress, today, schedules, consistency
PATCH  /api/v1/tracker/khatam/plans/:id            # e.g. change target_date
POST   /api/v1/tracker/khatam/plans/:id/regenerate
POST   /api/v1/tracker/khatam/plans/:id/cancel

# Daily Schedule & Reading Session
GET  /api/v1/tracker/khatam/today
GET  /api/v1/tracker/khatam/plans/:id/schedules
POST /api/v1/tracker/khatam/schedules/:id/sessions      # mulai/tambah reading session
POST /api/v1/tracker/khatam/schedules/:id/complete       # tandai selesai (backend validasi)

# User Settings
GET  /api/v1/settings
PATCH /api/v1/settings
```

**Error format terstruktur:**

```json
{
  "code": "KHATAM_PLAN_ALREADY_ACTIVE",
  "message": "User already has an active khatam plan"
}
```

Kategori status: `400, 401, 403, 404, 409, 422, 429, 500`.

---

## 10. Transaction & Idempotency

**Complete Reading** harus atomic:

```
BEGIN
  update reading_session (ended_at, end_position)
  update plan_schedule (status = completed jika target tercapai)
  update plan aggregate progress (jika diperlukan, computed/cached)
COMMIT / ROLLBACK
```

Tidak boleh terjadi `schedule = completed` tapi progress belum ter-update.

**Idempotency**: operasi `complete` & `create session` harus aman terhadap retry (mis. akibat network timeout). Gunakan idempotency key / natural constraint (`UNIQUE(schedule_id, ended_at)` tidak cukup — rekomendasi: client-generated `request_id` per aksi mutasi kritikal, disimpan sementara di Redis untuk deduplikasi).

---

## 11. MVP Screens

```
Splash → Login (Google)
  → Home
      ├── Today's Reading
      ├── Progress
      └── Active Plan → Create Plan → Plan Detail
                                          → Reader → Focus Mode → Completion
  → Settings
```

---

## 12. Roadmap (Non-Goals MVP → Fase Selanjutnya)

| Fase        | Fitur                                                                                                     |
| ----------- | --------------------------------------------------------------------------------------------------------- |
| **Phase 2** | Khatam Scan (OCR posisi via kamera), reminder/notifikasi, catch-up recommendation, reading streak         |
| **Phase 3** | Audio murottal (`just_audio`, verse highlight), Notes, Favorites, Search, analytics lanjutan (`fl_chart`) |
| **Phase 4** | Hifz/Memorization tracker + review flow, Habit tracker                                                    |
| **Phase 5** | Subscription, advanced personalization                                                                    |

---

## 13. Success Criteria — MVP

User dapat menyelesaikan alur penuh:

```
Login → Create Khatam Plan → Terima Daily Schedule → Buka Today's Reading
  → Baca hanya konten hari ini → Complete Reading → Lihat Progress → Lanjut besok
```

Dan sistem terbukti menangani:

- ✓ Partial reading (belum sampai target)
- ✓ Missed day (histori tetap ada)
- ✓ Regenerate plan tanpa reset progress
- ✓ Change target date
- ✓ Duplicate completion request (idempotent)
- ✓ Token expiration & concurrent refresh
- ✓ Quran API failure (fallback ke cache jika ada)
- ✓ Redis cache miss (fallback ke Quran API)
- ✓ PostgreSQL transaction failure (rollback bersih)

---

## 14. Development Order

```
1. Domain Requirement (dokumen ini)
2. Domain Model (§6) → 3. Database Schema (migration SQL)
4. API Contract (§9) → 5. Go Backend (handler → usecase → repo)
6. Business Logic Tests (rule §7, terutama boundary & regenerate)
7. Flutter Data Layer → 8. Flutter UI → 9. Integration → 10. Testing → 11. Deployment
```

## 15. Definition of Done (per fitur)

- [ ] Requirement & business rule jelas
- [ ] API contract tersedia
- [ ] Database impact dipahami
- [ ] Unit test untuk business logic penting (boundary, regenerate, completion validation)
- [ ] Error case & concurrency case (duplicate request, race condition active-plan) diuji
- [ ] Flutter: loading/error/success state lengkap
- [ ] Backend melakukan validasi (bukan hanya trust dari Flutter)
- [ ] Developer bisa menjelaskan desain tanpa bergantung pada AI
