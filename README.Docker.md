# Docker — Qurafy Backend

Panduan build image, menjalankan stack lokal, dan deployment UAT untuk `qurafy-services`.

---

## Image

`Dockerfile` adalah multi-stage build:

| Stage | Base | Isi |
| --- | --- | --- |
| `builder` | `golang:1.27.0-alpine` | Download module + build 3 binary statis (CGO off) |
| `final` | `alpine:3.21.7` | `ca-certificates` + `tzdata`, non-root user `appuser` |

Binary yang dihasilkan:

- `qurafy-app` — API (`./cmd/api`), ini yang jadi `CMD`
- `qurafy-migrator` — runner migrasi (`./cmd/migrate`)
- `qurafy-quran-sync` — worker Content Sync (`./cmd/quran_sync`), dijalankan
  sebagai service terpisah `quran-sync` di UAT

Image hanya membawa `qurafy-app` sebagai proses utama; binary lain tersedia untuk dijalankan sebagai one-off (mis. `docker compose run --rm api ./qurafy-migrator up`) atau sebagai service tersendiri (`quran-sync`). Folder `migrations/` ikut disalin.

Container berjalan sebagai **non-root** (`appuser`) dan listen di port `5000` (default `EXPOSE`).

---

## Menjalankan stack lokal

Root `docker-compose.yaml` mendefinisikan tiga service: `api`, `db` (Postgres 18), `redis` (Redis 7).

Timestamp:

```bash
docker compose --env-file .env.local -f docker-compose.yaml -f docker-compose.local.yaml up --build
```

Atau lewat Makefile (env default `local`):

```bash
make up                 # hanya db + redis
make run                # API via go run (di host)
```

### Profil `containerized`

`docker-compose.local.yaml` memberi service `api` profil bernama `containerized`. Karena itu:

- **Default** (`docker compose up`): hanya `db` + `redis` yang jalan; API dijalankan di host dengan `make run` / `make dev`. Ini alur pengembangan yang disarankan karena cepat dan tidak perlu rebuild image tiap perubahan kode.
- **`--profile containerized`**: ikut menjalankan `api` di dalam container, untuk menguji image produksi secara lokal.

Compose lokal juga membuka port host untuk `db` (`5432`) dan `redis` (`6379`) dan menonaktifkan `internal: true` pada network agar bisa diakses dari host.

### Database & Redis bawaan

| Service | Image | Catatan |
| --- | --- | --- |
| `db` | `postgres:18-alpine` | Volume `qurafy-pgdata` |
| `redis` | `redis:7-alpine` | `--maxmemory 256mb --maxmemory-policy allkeys-lru` |

Keduanya punya healthcheck; `api` menunggu keduanya `service_healthy` sebelum start.

---

## Environment

Compose meneruskan variabel dari file env. Semua variabel dijelaskan di [`.env.example`](.env.example) dan di [README utama](README.md).

Beberapa catatan khusus container:

- `DATABASE_URL` di compose diarahkan ke hostname `db` (`postgresql://...@db:5432/...`), bukan `localhost`.
- `REDIS_URL` diarahkan ke `redis:6379`.
- `GOOGLE_APPLICATION_CREDENTIALS` ditetapkan ke `/app/secrets/firebase-service-account.json`, dan service account di-mount read-only:

  ```yaml
  volumes:
    - ./secrets/firebase-service-account.json:/app/secrets/firebase-service-account.json:ro
  ```

  File di `secrets/` **tidak boleh di-commit**.

> Catatan: `REMINDER_DEFAULT_SEND_HOUR` ada di `.env.example` dan dibaca aplikasi (default `20` bila kosong), tetapi saat ini **belum diteruskan** oleh `docker-compose.yaml` maupun `deploy/uat/docker-compose.yaml`. Kalau kamu perlu mengubahnya di dalam container, tambahkan variabel itu ke `environment:` pada compose terkait.

---

## Health & kesiapan

| Endpoint | Peran | Dipakai oleh |
| --- | --- | --- |
| `/healthz` | Liveness — 200 selama proses hidup | `healthcheck` compose |
| `/readyz` | Readiness — ping Postgres, Redis, Firebase Auth | Orchestrator / probe |

`healthcheck` compose memakai `wget --spider http://localhost:${PORT}/healthz` (interval 15s, 5 retry, start period 10s).

Shutdown memakai `SIGTERM`; urutannya server → job → close resource (lihat README utama). Beri `STOP_GRACE`/grace period orchestrator lebih besar dari `SHUTDOWN_TIMEOUT` agar tidak dipotong paksa.

---

## Deployment UAT

Stack UAT ada di `deploy/uat/docker-compose.yaml` dan memakai image yang sudah di-build dari registry (bukan build lokal):

```yaml
api:
  image: ghcr.io/dwidev/qurafy-services:${IMAGE_TAG}
```

Perbedaan dari stack lokal:

- Menambahkan service `nginx` (port `80`/`443`, TLS Let's Encrypt) di depan `api`.
- `api` membaca `DATABASE_URL` / `REDIS_URL` dari env eksternal (bukan hostname compose), karena Postgres dan Redis dikelola terpisah.
- Network `internal-net` tidak `internal: true` agar `db` dapat dijangkau.

Operasi via Makefile (memakai `.env.uat`):

```bash
make uat-up        # start stack
make uat-up-api    # pull image terbaru + recreate api
make uat-down      # stop stack
```

Panduan setup CI/CD lengkap: `docs/ops/panduan-setup-cicd-uat.md`.

---

## Referensi

- [README utama](README.md)
- [AGENTS.md](AGENTS.md) — aturan arsitektur
- [Docker's Go guide](https://docs.docker.com/language/golang/)
