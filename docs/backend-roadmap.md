# Qurafy Backend — Roadmap

**Rujukan:** `docs/prd-mvp.md` (produk & business rules), `docs/backend-requirements.md` (engineering rules & arsitektur), `docs/backend-tech-stack.md` (package list).

Urutan pengerjaan mengikuti dependency alami: infra dasar → auth (semua endpoint butuh ini) → quran proxy (dipakai reader & khatam) → khatam core (fitur utama) → hardening. Selaras `docs/prd-mvp.md` §14 (Development Order) dan §1.4 (Non-Goals MVP).

---

## 1. Tujuan Proyek

Backend ini adalah service inti untuk aplikasi Qurafy dan hanya fokus pada scope MVP berikut:

1. Auth
2. Quran proxy/cache
3. Khatam tracker

Prinsip utamanya:

- Clean Architecture per domain (struktur folder lengkap: `docs/backend-requirements.md` §3.1)
- Business rule divalidasi di usecase, bukan hanya di handler
- PostgreSQL sebagai source of truth
- Redis untuk cache dan idempotency
- SQL type-safe dengan `sqlc`
- Migrations versioned dengan `goose`

PRD menegaskan alur produk berikut:

- login Google melalui Firebase Authentication untuk MVP
- reader Quran sebagai proxy/cache, bukan source of truth
- satu active khatam plan per user
- daily schedule dari starting position ke target date
- regenerate tanpa menghapus histori
- backend adalah source of truth untuk progress dan completion

Business rule lengkap dan cara enforce-nya ada di `docs/backend-requirements.md` §2 — checklist singkatnya juga tercermin di item-item Phase 3 & 4 di bawah.

---

## 2. Phase 0 — Foundation & Infra

- [x] Init repo, Go module, folder structure sesuai `docs/backend-requirements.md` §3.1
- [x] Setup `pgx` connection pool + config loading dari env
- [x] Setup Redis client
- [x] Setup migration tool (`goose`), jalankan migration awal: `users`, `user_settings`
- [x] Structured logger (`slog`) + middleware request logging
- [x] Error response format standar (`httpresponse` package) sesuai format error di `docs/api-contract.md` §6
- [x] Health check endpoint (`GET /healthz`)
- [x] Docker Compose untuk local dev (Postgres + Redis)

**Exit criteria:** service bisa jalan lokal, connect ke DB & Redis, health check hijau.

---

## 3. Phase 1 — Auth

- [x] Migration: `refresh_tokens`
- [x] Firebase ID token verification untuk Google Sign-In
- [x] `POST /api/v1/auth/google` — verify token, find-or-create user, issue access + refresh token
- [x] `POST /api/v1/auth/refresh` — validasi refresh token, rotate, issue access token baru
- [x] `POST /api/v1/auth/logout` — revoke refresh token, blacklist access token di Redis
- [x] JWT middleware (validasi access token di setiap protected route)
- [x] Unit test: token issuance, refresh rotation, blacklist check

**Exit criteria:** Flutter app bisa login via Google, dapat token, dan token divalidasi di protected endpoint dummy.

---

## 4. Phase 2 — Quran Proxy & Cache

- [x] Quran API client (`pkg/quran`) untuk Quran.com API v4
- [x] `GET /api/v1/quran/chapters`
- [x] `GET /api/v1/quran/chapters/:chapter/verses`
- [x] `GET /api/v1/quran/juz/:juz/verses`
- [x] `GET /api/v1/quran/schedules/:id/verses` (aggregator ayat schedule via VersesByChapter)
- [x] Redis cache layer (cache-aside pattern) untuk semua endpoint di atas, sesuai TTL di `docs/backend-requirements.md` §5
- [x] Fallback behavior kalau Quran API eksternal down (return cached data kalau ada, error jelas kalau tidak ada cache)

**Exit criteria:** Reader page di Flutter bisa render konten Quran lewat backend, response kedua dst lebih cepat karena cache.

---

## 5. Phase 3 — Khatam Core (Fitur Utama)

Ini bagian paling kritis — ikuti business rules §2 di `docs/backend-requirements.md` dengan ketat, test dulu sebelum lanjut ke endpoint berikutnya. Migration plan & prinsip schema: `docs/backend-requirements.md` §4.

- [x] Migration: `khatam_plans`, `plan_schedules`, `reading_sessions`, `idempotency_keys`
- [x] Entity + `ReadingPosition` value object (enriched dengan surah name/juz dari static metadata)
- [x] Static Quran metadata (`pkg/quran/metadata.go`) — 114 surah, page→surah/juz lookup, tanpa dependency ke external API
- [x] Usecase: **generate schedule** dari starting position + target date (pembagian halaman rata, enriched surah_name per schedule)
- [x] `POST /api/v1/tracker/khatam/plans` — create plan (enforce active plan constraint §2.1)
- [x] `GET /api/v1/tracker/khatam/plans/active`
- [x] `GET /api/v1/tracker/khatam/plans/:id`
- [x] `GET /api/v1/tracker/khatam/today`
- [x] `GET /api/v1/tracker/khatam/plans/:id/schedules`
- [x] `GET /api/v1/tracker/khatam/plans/:id/overview` — aggregate read model (progress, today, full schedule list, consistency) untuk Plan Detail screen (PRD §5.11, `docs/api-contract.md` §3.5)
- [x] `POST /api/v1/tracker/khatam/schedules/:id/sessions` — start/tambah reading session
- [x] `POST /api/v1/tracker/khatam/schedules/:id/complete` (validasi hard boundary §2.2, transaction atomic §2.5)
- [x] `PATCH /api/v1/tracker/khatam/plans/:id` — ubah target date → trigger regenerate
- [x] `POST /api/v1/tracker/khatam/plans/:id/regenerate` (resume dari posisi bacaan terakhir, bukan dari awal plan)
- [x] `POST /api/v1/tracker/khatam/plans/:id/cancel`
- [x] Background job/lazy-check: tandai schedule `missed` setelah tanggal lewat tanpa completion

**Exit criteria:** end-to-end flow Flutter (create plan → lihat jadwal harian → baca → complete → lihat progress → regenerate) berfungsi penuh lewat backend asli, semua business rule punya test yang lolos.

---

## 6. Phase 4 — Settings, Tests & Polish

- [x] `GET /api/v1/settings`
- [x] `PATCH /api/v1/settings`
- [x] Rate limiting middleware untuk endpoint sensitif (auth, complete)
- [x] Review semua error response — pastikan konsisten dengan format di `docs/api-contract.md` §6
- [x] Enhanced Error Logging & Tracing — log detail error & error origin di level internal/middleware untuk mempermudah debugging
- [x] Redis Idempotency Enforcement — deduping `request_id` via Redis di usecase session/completion
- [x] Refactor usecase modular (khatam, auth, quran, settings) — pecah file per concern di bawah struct Service tunggal
- [ ] Generic Reader Progress (`GET /api/v1/read/progress`) — DITUNDA / DEFERRED (Nanti Dulu)
- [x] Unit tests untuk business rules §2:
  - [x] Unit test: schedule generation engine (§2.8)
  - [x] Unit test: active plan constraint (§2.1)
  - [x] Unit test: hard boundary validation (§2.2)
  - [x] Unit test: transaction atomic & auto-complete plan (§2.5, §5.9)
  - [x] Unit test: idempotency via `request_id` (§2.6)
  - [x] Unit test: regenerate history immutability (§2.4)
- [ ] Integration test DB & Load test (opsional)
- [ ] Load test dasar untuk endpoint yang paling sering dipanggil (`today`, `quran/pages`)

**Prinsip testing:** mock repository untuk unit test usecase, database nyata (`testcontainers-go`) hanya untuk integration test — lihat `docs/backend-tech-stack.md` §6.

**Exit criteria:** MVP backend siap dipakai bareng Flutter app untuk internal testing/beta.

---

## 7. Definition of Done (MVP)

Backend dianggap siap MVP jika:

- struktur folder mengikuti architecture target (`docs/backend-requirements.md` §3.1)
- auth, Quran proxy/cache, dan Khatam core sudah berjalan
- semua rule bisnis kritikal (`docs/backend-requirements.md` §2) punya test
- Docker dev environment dapat dijalankan
- config, logging, centralized error response via `pkg/apperror`, dan middleware dasar konsisten
- tidak ada data sensitif yang di-log

---

## 8. Eksplisit TIDAK Dikerjakan di Roadmap Ini

Sesuai `docs/prd-mvp.md` §1.4 & §12 — jangan mulai kerjakan sampai ada keputusan eksplisit untuk masuk fase berikutnya:

- Hifz/memorization endpoints
- Habit tracker endpoints
- Notes/Favorites endpoints
- Analytics/streak aggregation lanjutan
- Payment/subscription
- Audio streaming
- Khatam Scan (OCR)
- Push notification/reminder service
