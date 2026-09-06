# Qurafy Backend Project Plan
- `docs/prd-mvp.md`
- `docs/backend-requirements.md`
- `docs/backend-tech-stack.md`
- `docs/backend-roadmap.md`

---

## 1. Tujuan Proyek

Backend ini adalah service inti untuk aplikasi Qurafy dan hanya fokus pada scope MVP berikut:

1. Auth
2. Quran proxy/cache
3. Khatam tracker

Prinsip utamanya:

- Clean Architecture per domain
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

---

## 2. Kondisi Repo Saat Ini

Berdasarkan pengecekan awal, repo sudah punya beberapa setup manual:

- `cmd/api/main.go` sudah ada, tetapi masih sangat minimal dan belum mengikuti arsitektur target
- Docker asset sudah ada: `Dockerfile`, `docker-compose.yaml`, `docker-compose.local.yaml`
- File env sudah ada: `.env`, `.env.local`, `.env.uat`, `.env.example`
- `go.mod` sudah berisi dependency inti yang selaras dengan tech stack
- Folder target sudah ada: `internal/`, `pkg/`, `db/`, `migrations/`

Yang belum terlihat terisi penuh:

- handler/usecase/repository/entity per domain
- schema dan query `sqlc`
- migration awal
- middleware dan response helper
- unit test untuk business rule

---

## 3. Target Arsitektur

Struktur yang dituju:

```text
cmd/api/main.go
internal/<domain>/{handler,usecase,repository,entity}/
internal/firebase/                 # Firebase Admin Auth/FCM integration
pkg/{database,redis,quran,httpresponse,validator}/
db/{schema.sql,queries,generated}/
migrations/
```

Domain yang wajib dipisah:

1. `auth`
2. `khatam`
3. `read` atau `quran` untuk proxy/cache
4. `middleware` sebagai cross-cutting concern

Aturan penting yang harus dijaga:

- Usecase tidak boleh bergantung pada HTTP framework atau driver database langsung
- Interface dan implementasi repository domain berada langsung di `repository/`; koneksi PostgreSQL umum berada di `pkg/database/`
- Contract repository mengikuti capability domain: `UserRepository`, `AuthRepository`, dan `QuranRepository` saat domain Quran dimulai
- JWT middleware menyimpan `Principal` (`user_id`, email) ke request context; domain handler mengambilnya melalui accessor middleware
- Handler harus tipis dan tidak mengandung business logic
- Unit test business rule direncanakan pada tahap hardening/testing terpisah

---

## 4. Prioritas Pengerjaan

### Phase 0 - Foundation

Target:

- rapikan bootstrap aplikasi
- siapkan koneksi Postgres dan Redis
- siapkan logger, config, middleware dasar, dan health check
- siapkan migration awal

Deliverable:

- service bisa dijalankan lokal
- health endpoint aktif
- koneksi DB dan Redis tervalidasi

### Phase 1 - Auth

Target:

- Firebase Authentication dengan Google provider
- issue access token dan refresh token
- refresh token rotation
- logout dan revocation
- JWT middleware untuk route protected
- user settings tetap disiapkan sebagai domain terpisah sesuai PRD

Deliverable:

- user bisa login secara end-to-end
- token lifecycle aman dan teruji

### Phase 2 - Quran Proxy/Cache

Target:

- wrapper `pkg/quran` untuk Quran.com API v4, dengan base URL configurable via `QURAN_API_BASE_URL` dan OAuth2 Client Credentials yang hanya disimpan di backend
- cache-aside Redis
- endpoint untuk chapter, verse, juz, dan page
- endpoint `GET /api/v1/read/progress` ikut disiapkan bila dipakai flow Flutter

Deliverable:

- reader app bisa mengambil data Quran lewat backend
- response tersimpan di cache untuk request berulang
- usecase tidak bergantung langsung pada `net/http` atau response parsing provider

### Phase 3 - Khatam Core

Target:

- model dan migration untuk plan, schedule, session, idempotency
- generate schedule
- create plan
- fetch active plan, detail plan, schedule harian
- create session
- complete schedule dengan validasi boundary, transaction, dan idempotency
- regenerate plan tanpa menghapus histori
- cancel plan

Deliverable:

- flow utama khatam berjalan end-to-end
- business rule paling kritis tertutup test

### Phase 4 - Settings and Hardening

Target:

- settings endpoint
- rate limiting endpoint sensitif
- konsistensi error response
- integration test alur utama
- review logging dan observability

Deliverable:

- backend siap dipakai untuk internal testing/beta

---

## 5. Urutan Kerja yang Disarankan

1. Rapikan entrypoint `cmd/api/main.go` supaya hanya menjadi wiring layer.
2. Bangun `pkg/database`, `pkg/redis`, `pkg/httpresponse`, dan `pkg/validator`.
3. Tambahkan migration awal dan schema dasar.
4. Bentuk domain `auth` dulu karena dipakai hampir semua request protected.
5. Tambahkan middleware JWT dan request logging.
6. Implementasikan Quran proxy/cache.
7. Bangun Khatam core mulai dari entity, usecase, repository, lalu handler.
8. Tambahkan unit test untuk semua rule bisnis utama pada tahap testing yang disepakati.
9. Tambahkan integration test untuk repository dan flow kritikal.
10. Terakhir, hardening: rate limit, logging audit, dan konsistensi error response.

---

## 6. Business Rule Checklist

Checklist ini harus dianggap wajib, bukan opsional:

- hanya 1 `active` KhatamPlan per user
- complete schedule divalidasi ulang terhadap boundary schedule yang tersimpan
- status schedule yang disimpan hanya `completed` dan `missed`
- regenerate tidak boleh menghapus atau memodifikasi histori lama
- complete reading harus berjalan dalam satu transaksi database
- endpoint mutasi kritikal harus idempotent lewat `request_id`
- jika user membuat plan baru saat masih ada active plan, backend harus menolak dengan `409` dan tidak auto-cancel plan lama

Catatan konflik PRD:

- PRD menggambarkan kemungkinan UX untuk memilih cancel old plan atau keep & block
- backend contract yang dipakai untuk implementasi tetap `409` + no auto-cancel, sesuai `docs/backend-requirements.md`
- jika flow cancel diperlukan, itu harus menjadi aksi eksplisit terpisah dari create plan

Unit test untuk item di atas ditunda sesuai keputusan pengerjaan saat ini dan tetap menjadi acceptance gate sebelum rilis MVP.

---

## 7. Database & Migration Plan

Prioritas migrasi awal:

1. `users`
2. `user_settings`
3. `refresh_tokens`
4. `khatam_plans`
5. `plan_schedules`
6. `reading_sessions`
7. `idempotency_keys`

Prinsip database:

- partial unique index untuk active plan
- JSONB untuk `ReadingPosition`
- constraint dan index dipakai untuk rule yang memang harus dijaga di DB
- semua perubahan schema memakai migration baru, bukan edit migration lama
- idempotency utama tetap via Redis TTL; bila `idempotency_keys` dipakai di DB, itu harus dijustifikasi sebagai kebutuhan audit/replay, bukan pengganti Redis
- migration yang sudah dibuat memakai format native Goose satu file dengan blok `-- +goose Up` dan `-- +goose Down`, karena Goose membaca pasangan filename `.up.sql`/`.down.sql` sebagai duplicate version

---

## 8. Testing Plan

Minimal coverage yang harus ada:

- unit test usecase untuk business rule
- unit test boundary validation
- unit test idempotency
- unit test regenerate tidak mengubah histori
- unit test transaction rollback
- integration test repository bila diperlukan untuk query kompleks
- test untuk conflict active plan harus memastikan response `409`, bukan auto-cancel

Prinsipnya:

- mock repository untuk unit test usecase
- database nyata hanya untuk integration test

---

## 9. Definition of Done

Backend dianggap siap MVP jika:

- struktur folder mengikuti architecture target
- auth, Quran proxy/cache, dan Khatam core sudah berjalan
- semua rule bisnis kritikal punya test
- Docker dev environment dapat dijalankan
- config, logging, centralized error response via `pkg/apperror`, dan middleware dasar konsisten
- tidak ada data sensitif yang di-log

---

## 10. Next Execution Order

Jika pengerjaan dilanjutkan dari kondisi sekarang, urutan paling aman adalah:

1. review dan rapikan bootstrap project
2. buat migration + schema dasar
3. implement foundation package
4. implement auth
5. implement quran proxy/cache
6. implement khatam core
7. tambah test dan hardening
