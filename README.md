# Qurafy Backend (qurafy-services)

Backend API untuk **Qurafy** — aplikasi mobile perencanaan khatam Al-Qur'an. Service ini dikonsumsi oleh aplikasi Flutter (repo terpisah).

Tanggung jawab utama: **Auth**, **proxy/cache konten Quran**, dan **Khatam Plan tracker** (fitur inti produk), ditambah reminder, notification centre, analytics, recap, saved verses, settings, dan subscription.

Aturan arsitektur dan business rules yang mengikat ada di [`AGENTS.md`](AGENTS.md) dan `docs/core/` — baca keduanya sebelum mengubah kode.

---

## Tech stack

| Komponen | Teknologi |
| --- | --- |
| Bahasa | Go 1.27 |
| Database | PostgreSQL 18 (`pgx/v5`, `sqlc` untuk query) |
| Cache / dedup / lock | Redis 7 (`go-redis/v9`) |
| Router | `chi` v5 |
| Migrasi | `goose` |
| Auth | Firebase Auth (verify ID token) + JWT (`golang-jwt/jwt/v5`) |
| Push | Firebase Cloud Messaging |
| Logging | `log/slog` (JSON di produksi, teks di lokal) |

Daftar paket resmi: `docs/core/backend-tech-stack.md`.

---

## Struktur proyek

```
cmd/
  api/            main.go + run.go — hanya lifecycle proses
  migrate/        runner migrasi goose
  seed_quran/     seeder master data Quran
internal/
  container/      composition root: membangun seluruh dependency graph
  adapter/        adapter lintas-domain
  <domain>/       {entity,handler,usecase,repository}/ per domain:
                  auth, khatam, quran, settings, savedverse, analytics,
                  recap, reminder, notification, subscription
  config/         struct Config, dibaca sekali dari env
  firebase/       Firebase app, Auth verifier, Messaging client
  httpserver/     router chi + Dependencies
  middleware/     middleware HTTP (JWT, rate limit, basic auth, timezone)
pkg/              helper bersama: apperror, database, redis, httpresponse,
                  jsonutil, pagination, quiethours, quran, timeutil,
                  entitlement, push
migrations/       migrasi goose (up + down)
db/               queries/<domain>.sql + generated/ (output sqlc, di-commit)
```

Poin penting: **`cmd/api` tidak berisi wiring.** Seluruh perakitan dependency ada di `internal/container`. Detail lengkap ada di `AGENTS.md` §2.1.

---

## Menjalankan secara lokal

### Prasyarat
- Go 1.27+
- Docker & Docker Compose (untuk Postgres + Redis)
- Kredensial service account Firebase (untuk Auth & FCM)

### 1. Siapkan environment

```bash
cp .env.example .env.local
```

Isi variabel di `.env.local`. **Semua variabel wajib** — tidak ada nilai default di kode, dan aplikasi menolak start sambil menyebut semua variabel yang hilang sekaligus.

Variabel penting:

| Variabel | Keterangan |
| --- | --- |
| `DATABASE_URL` | Dibaca aplikasi |
| `DATABASE_URL_MIGRATOR` | Dibaca `cmd/migrate` dan `cmd/seed_quran` |
| `REDIS_URL` | Contoh: `redis://localhost:6379/0` |
| `PORT` | Port HTTP |
| `JWT_SECRET` | Rahasia penandatanganan JWT |
| `ACCESS_TOKEN_TTL_SECONDS` / `REFRESH_TOKEN_TTL_SECONDS` | TTL token (detik) |
| `BASIC_AUTH_USER` / `BASIC_AUTH_PASSWORD` | Basic auth di `/api/v1` |
| `FIREBASE_PROJECT_ID` | Project Firebase |
| `GOOGLE_APPLICATION_CREDENTIALS` | Path service account JSON (jangan pernah di-commit) |
| `SHUTDOWN_TIMEOUT` | Batas waktu graceful shutdown (detik) |
| `REMINDER_*` | Konfigurasi job reminder |
| `NOTIFICATION_*` | Konfigurasi notification job |

Satuan waktu **selalu detik**, tertulis di nama variabelnya.

Untuk Autentikasi Firebase lokal, tempatkan service account di:

```
secrets/firebase-service-account.json
```

Folder `secrets/` di-*gitignore*.

### 2. Jalankan infrastruktur, migrasi, lalu API

```bash
make up                 # jalankan Postgres + Redis (Docker)
make migrate-up         # terapkan migrasi
make seed-quran         # seed master data Quran (surah, verse, audio timing)
make run                # jalankan API (go run ./cmd/api)
```

Mode watch (butuh `air`):

```bash
make dev
```

API tersedia di `http://localhost:<PORT>` (`PORT` default contoh: `5000`).

#### Prasyarat: schema `qf_raw` dan `quran`

Mulai migrasi `0042`, tabel Layer A tinggal di schema `qf_raw`, dan mulai
`0045` read model tinggal di schema `quran`. Kedua schema itu **dibuat admin,
bukan oleh goose** — role `migrator` sengaja tidak punya izin `CREATE` pada
database, hanya pada schema tersebut.

Keduanya diatur di `db-role-permission.sql`, satu file bersama untuk semua role
project (terletak di `qurafy-saas/`, satu level di atas repo ini). Pada database
**baru**, jalankan sekali sebagai admin sebelum `make migrate-up`:

```bash
psql "postgresql://admin:<password>@<host>:5432/qurafy" \
     -f ../db-role-permission.sql
```

Blok `2b` menangani `qf_raw`, blok `2c` menangani `quran`. Aman dijalankan ulang.

**Di server, jalankan langkah ini sebelum `docker compose up`.** Container
menjalankan migrasi saat start, dan migrasi `0045` akan gagal dengan
`permission denied for database` kalau schema `quran` belum ada. Ini bukan
langkah opsional.

Hak akses yang dihasilkan:

| Role | `public` | `qf_raw` | `quran` |
| :-- | :-- | :-- | :-- |
| `migrator` | `USAGE`, `CREATE` + ALL pada tabel | `USAGE`, `CREATE` + ALL | `USAGE`, `CREATE` + ALL |
| `appuser` | baca + tulis | **hanya `SELECT`** | **hanya `SELECT`** |

`appuser` sengaja tidak bisa menulis ke kedua schema itu: `qf_raw` adalah cermin
data pihak ketiga, dan isi `quran` selalu dirakit ulang dari `qf_raw` — tulisan
manual ke sana akan hilang pada rebuild berikutnya.

Tanpa langkah ini `make migrate-up` gagal dengan `permission denied for database`.

`make migrate-down` menghapus tabel di dalam `qf_raw` tetapi **tidak** menghapus
schema-nya, karena schema itu milik admin.

---

## Perintah Make

| Perintah | Fungsi |
| --- | --- |
| `make up` / `make down` | Start / stop Postgres + Redis lokal |
| `make run` | Jalankan API dengan `go run` |
| `make dev` | Jalankan API dengan `air` (hot reload) |
| `make build` | Build binary ke `./tmp/qurafy-api` |
| `make test` | Jalankan seluruh test Go |
| `make cover` / `make cover-html` | Ringkasan / laporan HTML coverage |
| `make vet` | `go vet` |
| `make fmt` | Cek `gofmt` (gagal jika ada file belum rapi) |
| `make check` | `fmt` + `test` + `vet` + validasi compose |
| `make migrate-up` / `-down` / `-reset` / `-status` | Operasi migrasi goose |
| `make seed-quran` | Seed master data Quran |
| `make sync-quran` | Sync QF Content Sync ke `qf_raw` (sekali jalan) |
| `make sync-quran SYNC_ENV=.env.production` | Sama, memuat kredensial QF dari file env itu |
| `make sync-quran-status` | Tampilkan checkpoint dan 5 run terakhir |
| `make sync-quran-reset` | Kosongkan data hasil sync (untuk uji dari nol) |
| `make logs` / `logs-db` / `logs-redis` | Ikuti log container |
| `make config` | Validasi `docker compose config` |

Jalankan **`make check`** sebelum membuka PR.

### Menguji sync Quran dari nol

```bash
make sync-quran-reset                        # kosongkan data hasil sync
make sync-quran SYNC_ENV=.env.production     # bootstrap: 14 request, satu per resource
make sync-quran-status                       # cek hasil

make sync-quran SYNC_ENV=.env.production     # incremental: harus changes=0, snapshots=0
```

Pakai `SYNC_ENV=...`, **bukan** `--env`: make tidak mengenal opsi `--env`, dan
argumen itu diam-diam diperlakukan sebagai target tambahan sehingga perintahnya
jalan tanpa file yang dimaksud.

Hasil bootstrap yang diharapkan: **480.877 record** dari 14 resource, dengan
`quran_core:1` = 90.345 record. Yang paling penting dicek adalah log sync:

```
"mode":"bootstrap","halaman":14,"perubahan":14,"snapshot":14
```

Kalau `perubahan` atau `snapshot` **kurang dari 14**, berarti ada resource yang
tidak tersinkron walaupun statusnya `ok`. Ini kegagalan diam yang pernah
terjadi, jadi angkanya yang diperiksa — bukan statusnya.

`sync-quran-reset` hanya mengosongkan data hasil sync. Tabel, migrasi, dan
langganan tetap; data aplikasi di schema `public` tidak disentuh.

---

## Endpoint

Semua endpoint berada di bawah `/api/v1` dan dilindungi **basic auth**, dengan proteksi JWT pada rute yang membutuhkan pengguna.

### Operasional (tanpa basic auth)

| Method | Path | Keterangan |
| --- | --- | --- |
| GET | `/healthz` | Liveness — selalu 200 selama proses hidup |
| GET | `/readyz` | Readiness — ping Postgres, Redis, dan ketersediaan Firebase Auth |

### Domain

| Prefix | Domain |
| --- | --- |
| `/api/v1/auth` | Login Google, refresh token, logout |
| `/api/v1/me` | Entitlements pengguna |
| `/api/v1/subscriptions` | Webhook provider pembayaran |
| `/api/v1/tracker/khatam` | Khatam plan: buat, detail, jadwal, sesi, pause/resume, regenerate, cancel, arsip, share |
| `/api/v1/quran` | Metadata, chapters, verses, recitations (dilayani dari Postgres) |
| `/api/v1/settings` | Preferensi pengguna |
| `/api/v1/saved-verses` | Ayat tersimpan, bookmark, favorit |
| `/api/v1/analytics` | Analytics + yearly |
| `/api/v1/recaps` | Recap mingguan |
| `/api/v1/reminders` | Pengaturan reminder + registrasi device |
| `/api/v1/notifications` | Notification centre + preferensi |

Kontrak API yang mengikat (request/response, format error) ada di `docs/core/api-contract.md` — **sumber kebenaran bersama repo mobile**. Jangan ubah kontrak tanpa memperbarui dokumen itu lebih dulu.

### Format respons

Non-paginated:

```json
{ "code": "200", "message": "success", "data": {} }
```

Paginated (via `httpresponse.Paginated`):

```json
{
  "code": "200",
  "message": "success",
  "data": [],
  "pagination": {
    "page": 1, "limit": 20, "totalItems": 100,
    "totalPages": 5, "hasNextPage": true
  }
}
```

Nama field selalu **camelCase**.

---

## Background jobs

Job berjalan di dalam proses API yang sama dan berhenti lewat context saat shutdown.

### Reminder job (`REMINDER_*`)
Mengecek reminder yang jatuh tempo setiap interval tick, mengirim push via FCM, dan mencatat log pengiriman. Catch-up window harus ≥ tick interval, jika tidak aplikasi menolak start.

### Notification job (`NOTIFICATION_*`)
Flush pencapaian dan pemindaian ambang (rentetan hari, juz) ke notification centre. Interval reconcile lebih panjang karena pemindaian bersarang di dalam tick flush.

### Urutan shutdown
Saat menerima `SIGINT`/`SIGTERM`:

1. HTTP server berhenti menerima koneksi dan menuntaskan request in-flight (`SHUTDOWN_TIMEOUT`).
2. Context job di-cancel, lalu semua job ditunggu (dengan deadline).
3. Baru setelah itu koneksi Postgres dan Redis ditutup.

Urutan ini **satu arah** — jangan pernah menutup resource selama masih ada job yang bisa memakainya. Implementasinya ada di `cmd/api/run.go`.

---

## Testing

```bash
make test               # semua test
make check              # fmt + test + vet + validasi compose
```

Aturan dari `AGENTS.md`: setiap business rule wajib punya unit test di `usecase/*_test.go`, dijalankan terhadap repository yang di-mock — bukan database hidup.

---

## Docker

Lihat [`README.Docker.md`](README.Docker.md) untuk build image, compose lokal, dan deployment UAT.

---

## Dokumentasi

| Dokumen | Isi |
| --- | --- |
| `AGENTS.md` | Aturan arsitektur dan konvensi Go — **mengikat** |
| `docs/core/business-rules.md` | Sumber tunggal semua business rule (`BR-*`, `MR-*`) |
| `docs/core/prd-core.md` | Kebutuhan produk inti (MVP) |
| `docs/core/prd-next-phase.md` | Kebutuhan fitur lanjutan |
| `docs/core/subscription-feature-spec.md` | Split Free vs Pro |
| `docs/core/api-contract.md` | Kontrak API |
| `docs/core/backend-requirements.md` | Aturan engineering repo ini |
| `docs/core/backend-tech-stack.md` | Daftar paket resmi |
| `docs/core/backend-roadmap.md` | Roadmap & Definition of Done |
| `docs/ops/panduan-setup-cicd-uat.md` | Panduan setup CI/CD UAT |
