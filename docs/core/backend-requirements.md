# Qurafy Backend — Requirements & Engineering Rules

**Stack:** Go · PostgreSQL · Redis · Quran API (eksternal) · JWT Auth
**Rujukan:** `docs/core/prd-core.md` (produk & business rules inti), `docs/core/prd-next-phase.md` (fitur fase berikutnya), `docs/core/subscription-feature-spec.md` (langganan), repo Flutter untuk kontrak API yang sudah disepakati.

Dokumen ini adalah rule tetap untuk implementasi backend — dibaca bersama `AGENTS.md` di repo ini.

---

## 1. Scope MVP (selaras PRD)

Backend MVP HANYA melayani 3 domain:

1. **Auth** — Firebase Authentication dengan Google provider, JWT issuance/refresh, logout/blacklist.
2. **Quran Proxy/Cache** — proxy ke Quran API eksternal, cache di Redis.
3. **Khatam Tracker** — KhatamPlan, PlanSchedule, ReadingSession (core product).

**Di luar scope MVP** (jangan dibangun kecuali diminta eksplisit): Hifz/memorization, Habit tracker, Notes/Favorites, Analytics lanjutan, subscription/payment, audio streaming, Khatam Scan/OCR.

---

## 2. Business Logic Rules — WAJIB Diimplementasikan di Domain Layer

Ini bukan saran, ini kontrak yang harus lolos test sebelum PR merge. Rujuk `docs/core/prd-core.md` §6 dan §8 untuk detail penuh.

### 2.1 Active Plan Constraint

- Satu user hanya boleh punya **1 KhatamPlan berstatus `active`** dalam satu waktu.
- Di-enforce di **2 layer**: (a) partial unique index di database (`UNIQUE (user_id) WHERE status = 'active'`), (b) validasi service layer sebelum insert — jangan andalkan salah satu saja.
- Kalau user create plan baru saat masih ada plan aktif → return error `KHATAM_PLAN_ALREADY_ACTIVE` (409), jangan auto-cancel plan lama diam-diam.
- **Catatan resolusi konflik dengan PRD:** `docs/core/prd-core.md` §6.12 menggambarkan kemungkinan UX "pilih cancel old plan atau keep & block" di sisi Flutter. Kontrak backend yang dipakai untuk implementasi tetap **409 + no auto-cancel** seperti di atas — cancel plan lama tetap harus jadi aksi eksplisit terpisah (`POST .../plans/:id/cancel`), bukan side-effect dari create plan baru.

### 2.2 Hard Reading Boundary

- Endpoint `complete schedule` HARUS validasi bahwa reading session yang dikirim benar-benar berada dalam range `PlanSchedule.start_position` — `PlanSchedule.end_position` milik hari itu.
- Validasi ini di **usecase/domain layer**, bukan cuma di handler HTTP — supaya testable tanpa perlu spin up HTTP server.
- Klien (Flutter) TIDAK PERNAH dipercaya sebagai otoritas untuk menentukan completion — backend selalu re-validasi posisi terhadap schedule tersimpan.

### 2.3 Schedule Status — Hanya 2 Nilai Persisted

- `completed` atau `missed`. TIDAK ADA status `pending` disimpan — dihitung on-the-fly berdasarkan `scheduled_date` vs waktu sekarang dan ada/tidaknya completion.
- Job/cron harian (atau lazy-check saat query) menandai schedule sebagai `missed` setelah `scheduled_date` lewat tanpa completion — reading session yang sudah ada TETAP tersimpan, tidak dihapus/diubah.

### 2.4 Regenerate — Tidak Pernah Menghapus History

- Regenerate plan menghitung ulang `PlanSchedule` **ke depan saja** (dari hari ini/besok), dari posisi bacaan aktual terakhir.
- Semua `PlanSchedule` dan `ReadingSession` di masa lalu **tidak boleh di-mutate atau dihapus** oleh proses regenerate — hanya insert row baru untuk hari-hari ke depan, dan (kalau perlu) update `PlanSchedule` yang belum lewat tanggalnya.
- Regenerate dan "ubah target date" pada dasarnya proses yang sama secara logic — implementasikan sebagai satu usecase yang dipanggil dari 2 trigger berbeda, jangan duplicate logic.

### 2.5 Transaction & Atomicity

- "Complete reading" adalah operasi multi-step (update session, update schedule status, opsional update summary/cache) — WAJIB dalam satu DB transaction. Rollback penuh kalau ada langkah yang gagal.
- Gunakan `pgx` transaction (`BeginTx`/`Commit`/`Rollback` via `defer`) — jangan multiple terpisah query tanpa transaction untuk operasi yang harus atomic.

### 2.6 Idempotency

- Endpoint mutasi kritikal (`complete schedule`, `create reading session`) HARUS aman terhadap retry (network timeout, double-tap di client).
- Implementasi: client mengirim `request_id` (UUID) per aksi mutasi; simpan `request_id` yang sudah diproses di Redis dengan TTL beberapa jam; kalau `request_id` sama masuk lagi, return response yang sama tanpa re-eksekusi side effect.

### 2.7 ReadingPosition sebagai Value Object Konsisten

- Semua posisi (start/end plan, schedule, session) memakai struktur sama: `{page, surah, verse, juz}`.
- **Unit kanonik untuk kalkulasi pembagian jadwal (§5.3 PRD) adalah ayat (verse), direpresentasikan sebagai global ordinal 1–6236** (Al-Fatihah:1 = 1, An-Nas:6 = 6236) — bukan `page`. Konversi `(surah, ayah) ↔ global ordinal` lewat `pkg/quran.GlobalVerseIndex` / `pkg/quran.VerseFromGlobalIndex` (lihat §2.8).
- `page` dan `juz` **derived/enriched** dari global ordinal ayat via boundary table statis (lihat §2.8) — dipakai untuk tampilan reader & referensi mushaf, bukan basis matematika pembagian jadwal.
- Simpan sebagai JSONB di Postgres, tapi definisikan Go struct yang sama persis dipakai di semua tempat (jangan reimplementasi struct berbeda per model).

### 2.8 Schedule Generation Engine — Verse-Precise, No Overlap

Algoritma generate schedule (dipakai baik saat create plan §5.2 maupun regenerate §5.7 — **satu usecase, dua trigger**, jangan duplicate logic):

1. Konversi `startPosition` (surah, ayah) → `startGlobalIndex` via `GlobalVerseIndex`.
2. `remainingVerses = 6236 - startGlobalIndex + 1`, `totalDays = targetDate - startDate + 1` (inklusif).
3. Validasi: `remainingVerses >= totalDays` — kalau tidak, reject dengan error (target date terlalu mepet untuk sisa ayat).
4. `baseVersesPerDay = remainingVerses / totalDays` (integer division), `remainder = remainingVerses % totalDays`.
5. Alokasikan `+1` verse ke **`remainder` hari pertama** (bukan hari terakhir) — supaya total ayat yang dialokasikan across semua hari selalu tepat sama dengan `remainingVerses`, tanpa drift pembulatan di hari terakhir.
6. Untuk tiap hari: `dayStartIndex` = akhir hari sebelumnya **+ 1** (no overlap — lihat catatan di §5.3 PRD soal continuity). Hari pertama: `dayStartIndex = startGlobalIndex`.
7. Konversi `dayStartIndex`/`dayEndIndex` kembali ke `(surah, ayah)` via `VerseFromGlobalIndex`, lalu enrich `page`/`juz` via boundary table.
8. **Guard wajib:** ayat akhir di hari terakhir harus persis global index `6236` (An-Nas:6) — kalau tidak, ini bug di step 4-6, bukan kondisi yang boleh di-silent-fix.

**Data statis yang dibutuhkan** (tambahan di `pkg/quran/metadata.go`, tanpa dependency ke external API — selaras §5 `core/backend-tech-stack.md`):

- `surahCumulativeAyah` — reuse `surahs[].Verses` yang **sudah ada**, cukup dihitung kumulatif sekali di `init()`, tidak perlu array baru.
- **Juz**: boundary presisi ayat (`{surah, ayah}` per juz, 30 entri, data publik standar) — **bukan** `juzStartPages` yang lama (itu cuma per-halaman). `JuzForGlobalIndex` presisi 100% karena berbasis ayat.
- **Page**: `surahs[].StartPage/EndPage` yang ada **tidak menyimpan ayat presis per halaman** (selama ini `VersesInPageRange` juga cuma proration/perkiraan). Karena `page` sekarang murni field display (bukan basis kalkulasi lagi), pakai estimasi interpolasi proporsional dulu — cukup akurat (`±1-3` halaman dari titik acuan yang diverifikasi). Upgrade ke tabel 604-halaman presisi via codegen sekali-jalan dari Quran API (bukan hardcode manual — 604 baris data manual terlalu rawan salah untuk konten presisi keagamaan) ada di roadmap non-blocking.

### 2.9 Aggregate Read Endpoint — Plan Overview

`GET /api/v1/tracker/khatam/plans/:id/overview` (shape lengkap: `docs/core/api-contract.md` §3.5; latar belakang produk: PRD §5.11) adalah **read model agregasi**, khusus melayani screen Plan Detail di Flutter (progress card, today card, full journey list, consistency calendar). Aturan implementasi:

- Endpoint ini **hanya query/compose**, tidak menambahkan business rule baru. Semua rule tetap di §2.1–§2.8 dan tetap divalidasi di usecase masing-masing domain (`khatam`).
- `progress.*` (`percentCompleted`, `daysRemaining`, `streak`, `exactDaysDone`) dan `consistency[].status` **dihitung di usecase**, bukan query mentah — konsisten dengan §2.3 (status "pending" tidak persisted).
- Usecase yang meng-compose response ini menerapkan optimasi query DB:
  - **Schedule list:** di-query dengan `LIMIT 10` saja (hanya 10 hari pertama yang me-load kolom JSONB `start_position` & `end_position`).
  - **Progress stats:** dihitung langsung via agregasi DB (`count(*)`, `count(*) FILTER (WHERE status = 'completed')`).
  - **Consistency & streak:** di-query lewat kolom ringan (`day_number, scheduled_date, status`) tanpa kolom JSONB position.
  - Untuk melihat seluruh list jadwal di luar 10 item pertama, gunakan endpoint paginated `GET /api/v1/tracker/khatam/plans/:id/schedules`.
- Endpoint granular yang sudah ada (`plans/active`, `today`, `plans/:id/schedules`) **tetap dipertahankan apa adanya** — dipakai untuk kebutuhan di luar screen ini (home widget, notification deep link, background sync). Endpoint `overview` adalah tambahan, bukan pengganti.
- Cache Redis untuk `plan aktif` dan `today` (§5) tetap dipakai sebagai sumber compose — endpoint ini tidak menambah key cache baru kecuali diperlukan untuk hasil composed-nya sendiri.

---

## 3. Go Best Practices — WAJIB

### 3.1 Project Layout (Clean Architecture, selaras dengan Flutter)

```
cmd/
  api/main.go                 # entrypoint, wiring dependency injection
internal/
  auth/
    handler/                  # HTTP layer — parsing request, calling usecase, formatting response
    usecase/                  # business logic murni, tidak tahu HTTP/DB detail
    repository/               # interface (contract) + implementasi Postgres/Redis (pakai kode hasil sqlc di dalamnya)
    entity/                   # struct domain
  khatam/
    handler/
    usecase/
    repository/
    entity/
  read/                        # quran proxy/cache
    handler/
    usecase/
    repository/
  middleware/                  # JWT auth, rate limit, request logging, recover
pkg/
  database/                    # pgx pool setup, migration runner
  redis/                       # redis client setup
  quran/                       # external Quran API client
  httpresponse/                # standar format response & error
  validator/                   # request validation helper
db/
  schema.sql                   # referensi schema untuk sqlc
  queries/                     # file .sql per domain, input sqlc generate
  generated/                   # output sqlc generate (di-commit ke repo)
migrations/                    # SQL migration files (versioned, dijalankan via goose)
sqlc.yaml                      # config sqlc
Dockerfile
docker-compose.yml
```

**Aturan keras** (selaras `internal/<domain>/{handler,usecase,repository,entity}`, mirroring struktur `features/<fitur>/{presentation,domain,data}` di Flutter):

1. `usecase/` tidak boleh import package HTTP framework (`net/http`, `gin`, `echo`, dll) atau driver DB langsung — hanya bicara ke `repository` lewat interface.
2. `repository/` mendefinisikan interface dan implementasi contract domain (`UserRepository`, `AuthRepository`, dan seterusnya). Detail koneksi PostgreSQL tetap berada di `pkg/database`, sehingga repository domain tidak membutuhkan folder adapter database tambahan.
3. `handler/` setipis mungkin — parse request → validasi format → panggil usecase → format response. Tidak ada business logic di handler.
4. Domain rules di §2 di atas WAJIB ada unit test di `usecase/*_test.go`, dijalankan tanpa dependency database nyata (pakai mock repository).
5. Query SQL ditulis di `db/queries/<domain>.sql`, di-generate lewat `sqlc generate` — jangan tulis raw `pgx.Query`/`Scan()` manual untuk query yang bisa dihandle sqlc. Kode hasil generate (`db/generated/`) **di-commit ke repo** (bukan di-gitignore), supaya build tidak butuh `sqlc` CLI ter-install di setiap environment CI/deploy.
6. `repository/` implementasi konkret adalah **wrapper tipis** di atas kode hasil generate sqlc — tempat menambahkan logic yang sqlc tidak bisa handle (transaction orchestration lintas beberapa query, misalnya untuk §2.5).
7. **Usecase modular per concern/feature:** File `usecase/` dipecah per-fungsi/concern spesifik, tidak boleh dijadikan satu file monolitik yang terlalu panjang. Struct `Service` dan constructor `New()` didefinisikan di `service.go`, sedangkan method-method implementasi dipecah ke file terpisah (contoh Khatam: `service.go`, `plan.go`, `schedule.go`, `session.go`, `regenerate.go`, `overview.go`, `helper.go`; Auth: `service.go`, `login.go`, `refresh.go`, `logout.go`; Quran: `service.go`, `reader.go`, `schedule_verses.go`; Settings: `service.go`, `get.go`, `update.go`). Semua file tetap berada dalam package `usecase` dan mengimplementasikan receiver `(s *Service)` yang sama.
8. File `repository/` dipecah per-entity/concern, bukan satu file monolith — misalnya `plan_repository.go`, `schedule_repository.go`, `session_repository.go`, `<domain>_tx.go` (transaction wrapper). Interface contract tetap di satu file `contracts.go`, mapper helper di `mapper.go`.
9. Transaction infra (`TxBeginner`, `Tx`) bersifat generic dan tinggal di `pkg/database/tx.go` — bisa dipakai oleh semua domain. Domain-specific transaction wrapper (misal `KhatamTx`) tinggal di `repository/<domain>_tx.go` masing-masing domain.

### 3.2 Error Handling

- Jangan `panic` untuk expected error (validation, not found, conflict) — return `error` biasa, di-handle middleware/handler jadi HTTP response terstruktur.
- Format error konsisten (selaras `docs/core/api-contract.md` §10):
  ```json
  { "code": "KHATAM_PLAN_ALREADY_ACTIVE", "message": "..." }
  ```
- Semua sentinel/custom application error dan mapping default `code`, `message`, serta HTTP status didefinisikan terpusat di `pkg/apperror/errors.go`. Domain baru menambahkan error ke package tersebut, bukan membuat var error yang tersebar di handler atau usecase.
- Handler, middleware, dan router mengirim error melalui `pkg/httpresponse.AppError`. Error yang tidak dikenal dipetakan ke `INTERNAL_SERVER_ERROR` tanpa membocorkan detail internal.
- Gunakan `apperror.WithMessage` hanya untuk memperjelas pesan error input tanpa mengubah code atau HTTP status.
- `panic`/`recover` hanya di middleware paling luar sebagai safety net, bukan flow control normal.

### 3.3 Context & Cancellation

- Semua fungsi usecase/repository yang I/O-bound (DB, Redis, HTTP eksternal) menerima `context.Context` sebagai parameter pertama — propagate dari request HTTP, jangan `context.Background()` di tengah call chain.

### 3.4 Go Formatting & Readability

- Kode Go ditulis vertikal dan mudah dipindai: satu operasi bermakna per baris, hindari statement padat dalam satu baris.
- Beri satu baris kosong setelah blok `if`, `for`, atau `switch` selesai sebelum statement logis berikutnya.
- Jangan memberi baris kosong di antara kondisi `if` dan isi bloknya.
- Jalankan `gofmt` setelah perubahan Go; pemeriksaan format dilakukan melalui `make fmt`.

### 3.5 Firebase Integration

- Firebase Admin client berada di `internal/firebase/` sebagai integration layer aplikasi. Client yang sama dapat diperluas untuk Firebase Auth dan Firebase Cloud Messaging.
- Backend menerima Firebase ID Token dari Flutter pada endpoint auth, bukan Google ID Token mentah.
- Firebase ID Token diverifikasi dengan Firebase Admin SDK dan `context.Context`; jangan memverifikasi signature secara manual atau mempercayai claim dari client.
- Firebase project ID dibaca dari `FIREBASE_PROJECT_ID`. Credential menggunakan Application Default Credentials atau `GOOGLE_APPLICATION_CREDENTIALS`; service-account JSON tidak boleh masuk repository atau log.

### 3.6 Configuration

- Config dari environment variables, di-load sekali di `main.go` ke satu struct config, di-inject ke dependency lain — jangan baca `os.Getenv` tersebar di banyak file.
- Tidak ada credential/secret hardcoded di kode.
- URL Quran.com API dibaca dari `QURAN_API_BASE_URL`; default adalah `https://apis.quran.foundation/content/api/v4`. Credential backend dibaca dari `QURAN_CLIENT_ID` dan `QURAN_CLIENT_SECRET`, sedangkan OAuth2 URL dibaca dari `QURAN_API_AUTH_URL`.

### 3.7 Logging

- Structured logging (mis. `slog` dari stdlib, atau `zerolog`/`zap`) — bukan `fmt.Println`.
- Log request ID/trace ID di setiap log line supaya bisa di-trace per-request.
- Jangan log data sensitif (token, password) — log boleh log user ID, endpoint, status code, durasi.

### 3.8 Testing

- Unit test untuk semua usecase, terutama rule di §2 — pakai mock repository (interface-based, gampang di-mock, bisa pakai `testify/mock` atau hand-written fake).
- Integration test untuk repository (opsional tapi direkomendasikan) — pakai test container Postgres atau schema terpisah.
- Coverage tidak perlu 100%, tapi **wajib** ada test untuk: active plan constraint, boundary validation, regenerate tidak menghapus history, completion idempotency.

### 3.9 Dependency Management

- Daftar package definitif (versi, alasan pemilihan, dan yang sengaja tidak dipakai) ada di **`docs/core/backend-tech-stack.md`** — itu sumber kebenaran, bukan ringkasan di bawah ini.
- Ringkasan cepat: Router `chi`, DB driver `pgx/v5`, Migration `goose`, Validation `go-playground/validator`, JWT `golang-jwt/jwt/v5`, Redis `go-redis/v9`, Logging `log/slog` (stdlib), Testing `testify`.
- Setiap penambahan dependency baru di luar `docs/core/backend-tech-stack.md` butuh diskusi (selaras aturan AGENTS.md) — update dokumen itu dulu sebelum `go get`.

### 3.10 Concurrency

- Endpoint refresh token: kalau ada multiple request 401 bersamaan dari client yang sama, backend tidak perlu dedupe (itu tanggung jawab client-side interceptor) — tapi refresh token rotation di backend harus atomic (pakai DB transaction/row lock) supaya tidak ada race condition dua refresh token valid bersamaan untuk user yang sama.

---

## 4. Database Design (PostgreSQL)

Skema ini adalah representasi relasional dari domain model di `docs/core/prd-core.md` §7.

```sql
-- ============================================
-- USERS
-- ============================================
CREATE TABLE users (
    id          UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    firebase_uid TEXT NOT NULL UNIQUE,
    name        TEXT NOT NULL,
    email       TEXT NOT NULL UNIQUE,
    image       TEXT,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at  TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- ============================================
-- USER SETTINGS (1-1 dengan users)
-- ============================================
CREATE TABLE user_settings (
    user_id               UUID PRIMARY KEY REFERENCES users(id) ON DELETE CASCADE,
    theme                 TEXT NOT NULL DEFAULT 'system'
                              CHECK (theme IN ('light','dark','system')),
    reader_mode           TEXT NOT NULL DEFAULT 'verse'
                              CHECK (reader_mode IN ('verse','mushaf')),
    arabic_font_size      INTEGER NOT NULL DEFAULT 36,
    arabic_font_family    TEXT NOT NULL DEFAULT 'indopak'
                              CHECK (arabic_font_family IN ('scheherazade','uthmanic','indopak','amiri')),
    recitation_id         INTEGER NOT NULL DEFAULT 7,
    show_translation      BOOLEAN NOT NULL DEFAULT true,
    show_transliteration  BOOLEAN NOT NULL DEFAULT true,
    updated_at            TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- ============================================
-- REFRESH TOKENS
-- ============================================
CREATE TABLE refresh_tokens (
    id          UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id     UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    token_hash  TEXT NOT NULL UNIQUE,   -- simpan hash, bukan token mentah
    expires_at  TIMESTAMPTZ NOT NULL,
    revoked_at  TIMESTAMPTZ,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX idx_refresh_tokens_user_id ON refresh_tokens(user_id);

-- ============================================
-- KHATAM PLANS
-- ============================================
CREATE TABLE khatam_plans (
    id             UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id        UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    name           TEXT,
    start_position JSONB NOT NULL,     -- {page, surah, verse, juz}
    start_source   TEXT NOT NULL DEFAULT 'manual'
                      CHECK (start_source IN ('manual','scan')),
    start_date     DATE NOT NULL,
    target_date    DATE NOT NULL,
    status         TEXT NOT NULL DEFAULT 'active'
                      CHECK (status IN ('active','completed','cancelled')),
    created_at     TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at     TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- Business Rule §2.1 — hanya 1 active plan per user, di-enforce di DB
CREATE UNIQUE INDEX idx_khatam_plans_one_active_per_user
    ON khatam_plans(user_id) WHERE status = 'active';

CREATE INDEX idx_khatam_plans_user_id ON khatam_plans(user_id);

-- ============================================
-- PLAN SCHEDULES (1 row per hari per plan)
-- ============================================
CREATE TABLE plan_schedules (
    id             UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    plan_id        UUID NOT NULL REFERENCES khatam_plans(id) ON DELETE CASCADE,
    day_number     INTEGER NOT NULL,
    scheduled_date DATE NOT NULL,
    start_position JSONB NOT NULL,
    end_position   JSONB NOT NULL,
    status         TEXT CHECK (status IN ('completed','missed')),  -- NULL = belum ditentukan
    created_at     TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at     TIMESTAMPTZ NOT NULL DEFAULT now(),

    UNIQUE (plan_id, day_number)
);

CREATE INDEX idx_plan_schedules_plan_date ON plan_schedules(plan_id, scheduled_date);

-- ============================================
-- READING SESSIONS (banyak per schedule)
-- ============================================
CREATE TABLE reading_sessions (
    id                UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    schedule_id       UUID NOT NULL REFERENCES plan_schedules(id) ON DELETE CASCADE,
    start_position    JSONB NOT NULL,
    end_position      JSONB,               -- NULL kalau sesi masih berjalan
    started_at        TIMESTAMPTZ NOT NULL DEFAULT now(),
    ended_at          TIMESTAMPTZ,
    duration_seconds  INTEGER,
    reading_source    TEXT NOT NULL DEFAULT 'app' CHECK (reading_source IN ('app', 'physical', 'unknown')), -- BR-CORE-10, penanda saja
    created_at        TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX idx_reading_sessions_schedule_id ON reading_sessions(schedule_id);

-- ============================================
-- IDEMPOTENCY KEYS (untuk mutasi kritikal, lihat §2.6)
-- Bisa juga full di Redis saja — tabel ini opsional sebagai fallback durable
-- ============================================
CREATE TABLE idempotency_keys (
    request_id   UUID PRIMARY KEY,
    user_id      UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    endpoint     TEXT NOT NULL,
    response_body JSONB,
    created_at   TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX idx_idempotency_keys_created_at ON idempotency_keys(created_at);
-- Cleanup job: hapus row lebih tua dari 24-48 jam
```

### 4.1 Catatan Desain Schema

- `JSONB` dipakai untuk `ReadingPosition` supaya fleksibel (bukan 4 kolom terpisah × 3 tempat) — trade-off: query filter by `page` butuh JSONB operator (`->>'page'`) atau generated column kalau perlu index tercepat nanti. Untuk MVP, cukup.
- `plan_schedules.status` nullable secara sengaja (lihat §2.3 — status "pending" tidak persisted).
- Semua tabel domain-non-append (`khatam_plans`, `plan_schedules`) punya `updated_at` untuk audit ringan; `reading_sessions` append-only jadi cukup `created_at`.
- Tidak ada tabel untuk Hifz/Habit/Notes/Analytics — sesuai scope MVP (§1).

### 4.2 Migration Practice

- Setiap perubahan schema = 1 file migration baru (naik, bukan edit file lama) — pakai `golang-migrate`/`goose` dengan naming `NNNN_description.up.sql` / `.down.sql`.
- Migration harus reversible (`.down.sql` selalu ada, walau cuma `DROP TABLE`).

---

## 5. Redis Usage (selaras PRD §8.3)

| Key pattern                      | Tujuan                                                   | TTL                     |
| -------------------------------- | -------------------------------------------------------- | ----------------------- |
| `quran:chapters`                 | Cache daftar surah Quran API                             | 12-24 jam               |
| `quran:chapter:<id>:page:<page>:per_page:<perPage>` | Cache response Quran API per halaman surah | 12-24 jam               |
| `quran:page:<page>`              | Cache per halaman                                        | 12-24 jam               |
| `quran:juz:<juz>`                | Cache per juz                                            | 12-24 jam               |
| `quran:range:<from>:<to>`        | Cache per rentang ayat schedule (shared antar user)      | 6 jam                   |
| `auth:blacklist:<jti>`           | Access token yang di-logout, ditolak sampai expired asli | sisa masa berlaku token |
| `idempotency:<request_id>`       | Dedupe mutasi kritikal (§2.6)                            | beberapa jam            |
| `ratelimit:<user_id>:<endpoint>` | Rate limiting                                            | window sesuai endpoint  |

Jangan pakai Redis untuk data yang butuh durability (itu tugas Postgres) — Redis murni cache & ephemeral state.

---

## 6. API Contract

Kontrak API (daftar endpoint, request/response shape, format error) **tidak** didokumentasikan di file ini — lihat **`docs/core/api-contract.md`** sebagai satu-satunya sumber kebenaran. Semua payload request dan response WAJIB menggunakan `camelCase`. Jangan ubah shape response/endpoint tanpa update dokumen itu juga (frontend Flutter sudah dibangun mengasumsikan kontrak itu).

Aturan implementasi endpoint aggregate `GET .../plans/:id/overview` (reuse repository/usecase yang sudah ada, tidak menambah business rule baru, dsb.) tetap didokumentasikan di sini karena itu aturan _engineering_, bukan _shape_ — lihat §2.9.
