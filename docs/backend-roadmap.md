# Qurafy Backend — Roadmap

Urutan pengerjaan mengikuti dependency alami: infra dasar → auth (semua endpoint butuh ini) → quran proxy (dipakai reader & khatam) → khatam core (fitur utama) → hardening. Selaras `docs/prd-mvp.md` §14 (Development Order) dan §1.4 (Non-Goals MVP).

---

## Phase 0 — Foundation & Infra

- [x] Init repo, Go module, folder structure sesuai `docs/backend-requirements.md` §3.1
- [x] Setup `pgx` connection pool + config loading dari env
- [x] Setup Redis client
- [x] Setup migration tool (`goose`), jalankan migration awal: `users`, `user_settings`
- [x] Structured logger (`slog`) + middleware request logging
- [x] Error response format standar (`httpresponse` package) sesuai kontrak PRD §9
- [x] Health check endpoint (`GET /healthz`)
- [x] Docker Compose untuk local dev (Postgres + Redis)

**Exit criteria:** service bisa jalan lokal, connect ke DB & Redis, health check hijau.

---

## Phase 1 — Auth

- [x] Migration: `refresh_tokens`
- [x] Firebase ID token verification untuk Google Sign-In
- [x] `POST /api/v1/auth/google` — verify token, find-or-create user, issue access + refresh token
- [x] `POST /api/v1/auth/refresh` — validasi refresh token, rotate, issue access token baru
- [x] `POST /api/v1/auth/logout` — revoke refresh token, blacklist access token di Redis
- [x] JWT middleware (validasi access token di setiap protected route)
- [ ] Unit test: token issuance, refresh rotation, blacklist check (ditunda)

**Exit criteria:** Flutter app bisa login via Google, dapat token, dan token divalidasi di protected endpoint dummy.

---

## Phase 2 — Quran Proxy & Cache

- [x] Quran API client (`pkg/quran`) untuk Quran.com API v4
- [x] `GET /api/v1/quran/chapters`
- [x] `GET /api/v1/quran/chapters/:chapter/verses`
- [x] `GET /api/v1/quran/juz/:juz/verses`
- [x] `GET /api/v1/quran/pages/:page`
- [x] Redis cache layer (cache-aside pattern) untuk semua endpoint di atas, sesuai TTL di `docs/backend-requirements.md` §5
- [x] Fallback behavior kalau Quran API eksternal down (return cached data kalau ada, error jelas kalau tidak ada cache)

**Exit criteria:** Reader page di Flutter bisa render konten Quran lewat backend, response kedua dst lebih cepat karena cache.

---

## Phase 3 — Khatam Core (Fitur Utama)

Ini bagian paling kritis — ikuti business rules §2 di `docs/backend-requirements.md` dengan ketat, test dulu sebelum lanjut ke endpoint berikutnya.

- [ ] Migration: `khatam_plans`, `plan_schedules`, `reading_sessions`, `idempotency_keys`
- [ ] Entity + `ReadingPosition` value object (dipakai konsisten di semua tempat)
- [ ] Usecase: **generate schedule** dari starting position + target date (algoritma pembagian halaman rata, §5.3 PRD)
  - [ ] Unit test: pembagian benar untuk berbagai kombinasi durasi/starting position
- [ ] `POST /api/v1/tracker/khatam/plans` — create plan
  - [ ] Enforce active plan constraint (§2.1) — unit test untuk reject kalau sudah ada plan aktif
- [ ] `GET /api/v1/tracker/khatam/plans/active`
- [ ] `GET /api/v1/tracker/khatam/plans/:id`
- [ ] `GET /api/v1/tracker/khatam/today`
- [ ] `GET /api/v1/tracker/khatam/plans/:id/schedules`
- [ ] `POST /api/v1/tracker/khatam/schedules/:id/sessions` — start/tambah reading session
- [ ] `POST /api/v1/tracker/khatam/schedules/:id/complete`
  - [ ] Validasi hard boundary (§2.2) — unit test reject kalau posisi di luar schedule
  - [ ] Transaction atomic (§2.5) — unit/integration test rollback saat gagal di tengah
  - [ ] Idempotency via `request_id` (§2.6) — unit test retry tidak double-process
- [ ] `PATCH /api/v1/tracker/khatam/plans/:id` — ubah target date → trigger regenerate
- [ ] `POST /api/v1/tracker/khatam/plans/:id/regenerate`
  - [ ] Unit test: history sebelum hari ini tidak berubah sama sekali
- [ ] `POST /api/v1/tracker/khatam/plans/:id/cancel`
- [ ] Background job/lazy-check: tandai schedule `missed` setelah tanggal lewat tanpa completion

**Exit criteria:** end-to-end flow Flutter (create plan → lihat jadwal harian → baca → complete → lihat progress → regenerate) berfungsi penuh lewat backend asli, semua business rule punya test yang lolos.

---

## Phase 4 — Settings & Polish

- [ ] `GET /api/v1/settings`
- [ ] `PATCH /api/v1/settings`
- [ ] Rate limiting middleware untuk endpoint sensitif (auth, complete)
- [ ] Review semua error response — pastikan konsisten dengan format PRD §9
- [ ] Integration test end-to-end untuk flow utama Khatam
- [ ] Review logging — pastikan tidak ada data sensitif ke-log
- [ ] Load test dasar untuk endpoint yang paling sering dipanggil (`today`, `quran/pages`)

**Exit criteria:** MVP backend siap dipakai bareng Flutter app untuk internal testing/beta.

---

## Eksplisit TIDAK Dikerjakan di Roadmap Ini

Sesuai `docs/prd-mvp.md` §1.4 & §12 — jangan mulai kerjakan sampai ada keputusan eksplisit untuk masuk fase berikutnya:
- Hifz/memorization endpoints
- Habit tracker endpoints
- Notes/Favorites endpoints
- Analytics/streak aggregation lanjutan
- Payment/subscription
- Audio streaming
- Khatam Scan (OCR)
- Push notification/reminder service
