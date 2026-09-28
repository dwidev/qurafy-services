# Qurafy Backend — Tech Stack & Package List

Daftar package definitif untuk backend Go. Ini bukan "contoh" — kalau AI coding assistant butuh pilih library, pilih dari sini, jangan pilih alternatif sendiri kecuali didiskusikan dulu (selaras `AGENTS.md` §5).

---

## 1. Core

| Kebutuhan   | Package                                                                                   | Alasan                                                                                                                                                                                                                                                                                      |
| ----------- | ----------------------------------------------------------------------------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| Language    | Go 1.22+                                                                                  | Native routing pattern matching (`net/http` ServeMux) sudah cukup matang sejak 1.22                                                                                                                                                                                                         |
| Router      | [`go-chi/chi`](https://github.com/go-chi/chi) v5                                          | Ringan, idiomatic, kompatibel penuh dengan `net/http` standar (middleware chain gampang, tidak "membungkus" `http.Handler` dengan cara aneh seperti Gin). Lebih disukai dibanding Gin/Echo untuk project yang ingin tetap dekat ke stdlib.                                                  |
| DB Driver   | [`jackc/pgx/v5`](https://github.com/jackc/pgx) (pakai `pgxpool` untuk connection pooling) | Driver Postgres tercepat & paling lengkap fitur di ekosistem Go, native support untuk banyak tipe Postgres (JSONB, UUID) tanpa driver tambahan                                                                                                                                              |
| SQL Codegen | [`sqlc-dev/sqlc`](https://sqlc.dev)                                                       | Generate Go struct + fungsi query type-safe dari file `.sql` yang kita tulis sendiri — bukan ORM (tidak ada query builder magic/lazy loading), tapi juga bukan raw string SQL manual + `Scan()` yang rawan salah tipe/urutan kolom. Kompatibel langsung dengan `pgx` sebagai driver output. |
| Migration   | [`pressly/goose/v3`](https://github.com/pressly/goose)                                    | Migration tool sederhana, mendukung SQL murni (bukan DSL Go yang menambah learning curve), embed-able ke binary                                                                                                                                                                             |
| Validation  | [`go-playground/validator/v10`](https://github.com/go-playground/validator)               | Standar de-facto untuk struct tag validation di Go, terintegrasi baik dengan JSON request binding                                                                                                                                                                                           |

---

## 2. Auth & Security

| Kebutuhan                      | Package                                                                     | Alasan                                                                                                |
| ------------------------------ | --------------------------------------------------------------------------- | ----------------------------------------------------------------------------------------------------- |
| JWT                            | [`golang-jwt/jwt/v5`](https://github.com/golang-jwt/jwt)                    | Fork resmi yang aktif di-maintain setelah `dgrijalva/jwt-go` deprecated — jangan pakai versi lama itu |
| Firebase ID Token Verification | [`firebase.google.com/go/v4`](https://pkg.go.dev/firebase.google.com/go/v4) | Firebase Admin SDK resmi untuk verifikasi Firebase ID Token dari client SDK                           |
| Password/Token Hashing         | `crypto/bcrypt` (stdlib, via `golang.org/x/crypto/bcrypt`)                  | Untuk hash refresh token sebelum disimpan (§2 core/backend-requirements.md — jangan simpan token mentah)   |
| UUID                           | [`google/uuid`](https://github.com/google/uuid)                             | Generate `request_id`, entity ID kalau tidak pakai `gen_random_uuid()` dari Postgres langsung         |

---

## 3. Redis

| Kebutuhan    | Package                                                  | Alasan                                                                                                                         |
| ------------ | -------------------------------------------------------- | ------------------------------------------------------------------------------------------------------------------------------ |
| Redis Client | [`redis/go-redis/v9`](https://github.com/redis/go-redis) | Client resmi yang paling banyak dipakai, mendukung semua fitur yang kita perlukan (SET dengan TTL, pipeline kalau perlu nanti) |

---

## 4. Logging & Observability

| Kebutuhan             | Package                                                                           | Alasan                                                                                                                                     |
| --------------------- | --------------------------------------------------------------------------------- | ------------------------------------------------------------------------------------------------------------------------------------------ |
| Structured Logging    | `log/slog` (stdlib, Go 1.21+)                                                     | Sudah built-in, tidak perlu dependency eksternal (`zerolog`/`zap`) untuk kebutuhan MVP — cukup sampai butuh fitur lanjutan (sampling, dsb) |
| Request ID Middleware | [`go-chi/chi/middleware`](https://github.com/go-chi/chi) (`middleware.RequestID`) | Sudah termasuk paket chi, tidak perlu tambahan terpisah                                                                                    |

---

## 5. HTTP Client (Quran API External)

| Kebutuhan   | Package             | Alasan                                                                                                                                              |
| ----------- | ------------------- | --------------------------------------------------------------------------------------------------------------------------------------------------- |
| HTTP Client | `net/http` (stdlib) | Tidak perlu library HTTP client tambahan (`resty`, dll) untuk kebutuhan proxy sederhana — stdlib `http.Client` dengan timeout eksplisit sudah cukup |

Provider content: Quran.com API v4. Backend memakai OAuth2 Client Credentials, cache access token sampai mendekati expiry, lalu mengirim `x-auth-token` dan `x-client-id` ke Content API. Payload response yang sudah valid disimpan sebagai cache Redis, sehingga usecase dan handler tidak terikat pada detail transport provider.

---

## 6. Testing

| Kebutuhan                               | Package                                                                                   | Alasan                                                                                                    |
| --------------------------------------- | ----------------------------------------------------------------------------------------- | --------------------------------------------------------------------------------------------------------- |
| Assertion & Mocking                     | [`stretchr/testify`](https://github.com/stretchr/testify) (`assert`, `require`, `mock`)   | Standar de-facto untuk test assertion & mock repository interface di §2 requirements                      |
| Integration Test DB (opsional, Phase 4) | [`testcontainers-go`](https://github.com/testcontainers/testcontainers-go) modul Postgres | Spin up Postgres asli dalam Docker untuk integration test repository, tanpa perlu maintain test DB manual |

---

## 7. Config

| Kebutuhan   | Package                                                                                                      | Alasan                                                                                                                                                        |
| ----------- | ------------------------------------------------------------------------------------------------------------ | ------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| Env Loading | [`joho/godotenv`](https://github.com/joho/godotenv) (dev only) + `os.Getenv` manual mapping ke struct config | `godotenv` cuma untuk load `.env` file saat development lokal — di production, env var di-inject langsung oleh platform deploy (jangan commit `.env` ke repo) |

---

## 8. Full `go.mod` Reference (Direct Dependencies)

```
require (
    github.com/go-chi/chi/v5              v5.x
    github.com/jackc/pgx/v5                v5.x
    github.com/pressly/goose/v3            v3.x
    github.com/go-playground/validator/v10 v10.x
    github.com/golang-jwt/jwt/v5           v5.x
    firebase.google.com/go/v4              latest (Firebase Admin SDK)
    golang.org/x/crypto                    latest (bcrypt)
    github.com/google/uuid                 v1.x
    github.com/redis/go-redis/v9           v9.x
    github.com/stretchr/testify            v1.x
    github.com/joho/godotenv               v1.x   // dev only
)
```

> **Catatan `sqlc`:** ini bukan library yang di-`go get` sebagai dependency runtime — `sqlc` adalah CLI codegen tool (install via `go install github.com/sqlc-dev/sqlc/cmd/sqlc@latest` atau Docker image resmi), dijalankan lewat `sqlc generate` untuk menghasilkan kode Go dari `db/queries/*.sql` + `db/schema.sql`. Hasil generate-nya (`internal/<domain>/repository/generated/`) itu yang di-commit ke repo dan dipakai sebagai dependency biasa (`pgx` di baliknya).

Versi persis di-lock via `go.sum` saat `go get` pertama kali — jangan hardcode versi di dokumen ini karena akan cepat basi; gunakan versi mayor (`v5`, `v9`, dst) sebagai acuan kompatibilitas.

---

## 9. Dependency yang SENGAJA Tidak Dipakai (dan Kenapa)

| Package populer                     | Kenapa tidak dipakai di project ini                                                                                                                                                                                                                                                                              |
| ----------------------------------- | ---------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `gin-gonic/gin` / `labstack/echo`   | Chi sudah cukup untuk kebutuhan REST API sederhana kita, dan lebih dekat ke `net/http` idiomatic — mengurangi "magic" framework yang perlu dipelajari tim                                                                                                                                                        |
| `gorm.io/gorm` (ORM)                | Kita pakai `sqlc` + `pgx` (SQL eksplisit, codegen type-safe) — bukan ORM. Untuk domain sekompleks Khatam Plan (JSONB, partial unique index, transaction eksplisit), kontrol penuh atas query lebih penting daripada kenyamanan ORM, dan `sqlc` tetap kasih type-safety yang biasanya jadi alasan orang pilih ORM |
| Raw `pgx` query manual tanpa `sqlc` | Bisa saja, tapi rawan human error (nama kolom salah ketik, urutan `Scan()` tidak sinkron dengan `SELECT`) yang baru ketahuan saat runtime — `sqlc` mendeteksi mismatch itu saat `go generate`, sebelum kode di-compile bahkan                                                                                    |
| `dgrijalva/jwt-go`                  | Sudah deprecated & tidak di-maintain, banyak known CVE — pakai fork resminya (`golang-jwt/jwt/v5`)                                                                                                                                                                                                               |
| `sirupsen/logrus`                   | Sudah maintenance-mode (fitur baru diarahkan ke library lain), dan `log/slog` stdlib sudah cukup untuk kebutuhan kita                                                                                                                                                                                            |
| `uber-go/zap` / `rs/zerolog`        | Lebih cepat dari `slog` tapi kita belum butuh level performa itu di MVP — bisa dipertimbangkan lagi kalau logging jadi bottleneck nyata                                                                                                                                                                          |

---

## 10. Docker & Containerization

Service ini di-containerize untuk local dev maupun deployment. Struktur:

```
Dockerfile              # multi-stage build untuk image production
docker-compose.yml       # local dev: app + Postgres + Redis
.dockerignore
```

### 10.1 Dockerfile (multi-stage)

```dockerfile
# ---- Build stage ----
FROM golang:1.22-alpine AS builder
WORKDIR /app
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 GOOS=linux go build -o /qurafy-api ./cmd/api

# ---- Runtime stage ----
FROM alpine:3.19
RUN apk add --no-cache ca-certificates
WORKDIR /app
COPY --from=builder /qurafy-api .
COPY migrations ./migrations
EXPOSE 8080
CMD ["./qurafy-api"]
```

**Prinsip:** multi-stage supaya image final kecil (Alpine + binary saja, tidak bawa Go toolchain). Jangan `COPY . .` di runtime stage — hanya binary hasil build + file yang benar-benar dibutuhkan saat runtime (migrations).

### 10.2 docker-compose.yml (Local Dev)

```yaml
services:
  api:
    build: .
    ports:
      - "8080:8080"
    env_file: .env
    depends_on:
      postgres:
        condition: service_healthy
      redis:
        condition: service_started

  postgres:
    image: postgres:16-alpine
    environment:
      POSTGRES_USER: qurafy
      POSTGRES_PASSWORD: qurafy
      POSTGRES_DB: qurafy
    ports:
      - "5432:5432"
    volumes:
      - qurafy_pgdata:/var/lib/postgresql/data
    healthcheck:
      test: ["CMD-SHELL", "pg_isready -U qurafy"]
      interval: 5s
      timeout: 5s
      retries: 5

  redis:
    image: redis:7-alpine
    ports:
      - "6379:6379"

volumes:
  qurafy_pgdata:
```

**Catatan:**

- Untuk **development sehari-hari** dengan hot-reload, lebih nyaman jalankan `api` langsung di host (`go run ./cmd/api` atau pakai [`air`](https://github.com/air-verse/air) untuk live-reload) sambil `postgres` & `redis` tetap di Docker Compose — rebuild image Docker setiap ubah kode itu lambat. `air` boleh ditambahkan sebagai dev dependency (bukan bagian dari `go.mod` production).
- `sqlc generate` dan `goose` migration dijalankan **di luar container** saat development (langsung dari host, connect ke Postgres yang expose port 5432 dari compose) — bukan bagian dari `docker build`.
- Environment variable production (`DATABASE_URL`, `REDIS_URL`, JWT secret, Firebase project ID, dan credential reference) di-inject oleh platform deploy, bukan disimpan di `docker-compose.yml` — file itu cuma untuk local dev dengan value dummy. Firebase Admin memakai Application Default Credentials atau `GOOGLE_APPLICATION_CREDENTIALS`; service-account JSON tidak boleh di-commit.

### 10.3 Update Struktur Folder (§3.1 core/backend-requirements.md)

Tambahan di root repo:

```
Dockerfile
docker-compose.yml
.dockerignore
db/
  schema.sql            # dipakai sqlc sebagai referensi schema
  queries/              # file .sql berisi query, input ke sqlc generate
sqlc.yaml               # config sqlc
```

---

## 11. Update `AGENTS.md` §3.7 Reference

`docs/core/backend-requirements.md` §3.7 merujuk ke dokumen ini sebagai daftar definitif — kalau ada penambahan/perubahan package, update di sini dulu, baru sinkronkan catatan singkat di `core/backend-requirements.md`.
