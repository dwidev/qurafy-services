# Panduan Teknis Perubahan Konfigurasi CI/CD & Docker (UAT)

Dokumen ini berisi panduan teknis langkah demi langkah untuk Anda ubah secara manual pada file `Dockerfile`, `deploy/uat/docker-compose.yaml`, dan `.github/workflows/deploy-uat.yaml`.

---

## 1. Perubahan File: `Dockerfile`

### Mengapa Perlu Diubah?
- Saat ini `Dockerfile` hanya mem-build binary server API (`qurafy-app`), tetapi **tidak mem-build binary migration** (`qurafy-migrate`) dan **tidak menyertakan folder `migrations/`** ke dalam image final.
- Agar proses migrasi database bisa dijalankan otomatis oleh CI/CD langsung dari dalam container (tanpa butuh Go/Goose ter-install di server host), binary `qurafy-migrate` dan file SQL migration harus ikut masuk ke image Docker.

### Bagian yang Diubah di `Dockerfile`:

```dockerfile
ARG GO_VERSION=1.27.0
FROM golang:${GO_VERSION}-alpine AS builder

WORKDIR /app

COPY go.mod go.sum ./
RUN go mod download

COPY . .

# 1. Build binary API dan binary Migration
RUN CGO_ENABLED=0 GOOS=linux go build -ldflags="-w -s" -o qurafy-app ./cmd/api
RUN CGO_ENABLED=0 GOOS=linux go build -ldflags="-w -s" -o qurafy-migrate ./cmd/migrate

FROM alpine:3.21.7 AS final

RUN apk --no-cache add ca-certificates tzdata

RUN addgroup -S appgroup && adduser -S appuser -G appgroup

WORKDIR /app

# 2. Salin binary API, binary Migration, dan folder migrations SQL
COPY --from=builder /app/qurafy-app .
COPY --from=builder /app/qurafy-migrate .
COPY --from=builder /app/migrations ./migrations

RUN chown -R appuser:appgroup /app

USER appuser

EXPOSE 5000

CMD ["./qurafy-app"]
```

---

## 2. Perubahan File: `deploy/uat/docker-compose.yaml`

### Mengapa Perlu Diubah?
- **Eksplisit Environment:** Mendaftarkan seluruh variabel yang dibutuhkan aplikasi Go di blok `environment:` service `api` agar nilai dari `.env.uat` diteruskan secara presisi ke dalam container tanpa membocorkan variabel sistem lainnya.
- **Port Healthcheck:** Memastikan wget healthcheck membaca port container yang benar (`${PORT:-5000}`).

### Isi Lengkap `deploy/uat/docker-compose.yaml`:

```yaml
services:
  nginx:
    image: nginx:alpine
    container_name: qurafy-nginx
    volumes:
      - ./nginx/default.conf:/etc/nginx/conf.d/default.conf:ro
      - ./certbot/www:/var/www/certbot:ro
      - /etc/letsencrypt:/etc/letsencrypt:ro
    ports:
      - "80:80"
      - "443:443"
    networks:
      - public-net
    depends_on:
      - api

  api:
    image: ghcr.io/dwidev/qurafy-services:${IMAGE_TAG}
    container_name: qurafy-api
    environment:
      - PORT=${PORT:-5000}
      - APP_VERSION=${APP_VERSION}
      - APP_ENV=${APP_ENV:-uat}
      - SHUTDOWN_TIMEOUT=${SHUTDOWN_TIMEOUT:-10}
      - DATABASE_URL=${DATABASE_URL}
      - REDIS_URL=redis://redis:6379/0
      - JWT_SECRET=${JWT_SECRET}
      - ACCESS_TOKEN_TTL_SECONDS=${ACCESS_TOKEN_TTL_SECONDS:-900}
      - REFRESH_TOKEN_TTL_SECONDS=${REFRESH_TOKEN_TTL_SECONDS:-2592000}
      - BASIC_AUTH_USER=${BASIC_AUTH_USER}
      - BASIC_AUTH_PASSWORD=${BASIC_AUTH_PASSWORD}
      - FIREBASE_PROJECT_ID=${FIREBASE_PROJECT_ID}
      - QURAN_API_BASE_URL=${QURAN_API_BASE_URL}
      - QURAN_API_AUTH_URL=${QURAN_API_AUTH_URL}
      - QURAN_CLIENT_ID=${QURAN_CLIENT_ID}
      - QURAN_CLIENT_SECRET=${QURAN_CLIENT_SECRET}
    restart: unless-stopped
    depends_on:
      db:
        condition: service_healthy
      redis:
        condition: service_healthy
    networks:
      - internal-net
      - public-net
    healthcheck:
      test:
        [
          "CMD",
          "wget",
          "--no-verbose",
          "--tries=1",
          "--spider",
          "http://localhost:${PORT:-5000}/healthz",
        ]
      interval: 15s
      timeout: 5s
      retries: 5
      start_period: 10s

  db:
    image: postgres:18-alpine
    container_name: qurafy-postgres
    restart: unless-stopped
    environment:
      - POSTGRES_USER=${POSTGRES_USER}
      - POSTGRES_PASSWORD=${POSTGRES_PASSWORD}
      - POSTGRES_DB=${POSTGRES_DB}
    volumes:
      - qurafy-pgdata:/var/lib/postgresql
    networks:
      - internal-net
    healthcheck:
      test:
        ["CMD", "pg_isready", "-U", "${POSTGRES_USER}", "-d", "${POSTGRES_DB}"]
      interval: 10s
      timeout: 5s
      retries: 5

  redis:
    image: redis:7-alpine
    container_name: qurafy-redis
    restart: unless-stopped
    networks:
      - internal-net
    healthcheck:
      test: ["CMD", "redis-cli", "ping"]
      interval: 10s
      timeout: 5s
      retries: 5

volumes:
  qurafy-pgdata:

networks:
  internal-net:
    driver: bridge
    internal: true
  public-net:
```

---

## 3. Perubahan File: `.github/workflows/deploy-uat.yaml`

### Mengapa Perlu Diubah?
Alur deployment otomatis end-to-end menambahkan langkah: pre-deploy backup database, migrasi, healthcheck container API, rollback otomatis, lalu smoke test worker `quran-sync`.

### Pemicu: tag rilis, bukan branch

Workflow saat ini **tidak** berjalan pada push `development`. Pemicunya tag `vX.Y.Z` dari commit `main`, dengan gate: tag cocok pola, tag benar-benar ada pada commit itu, dan commit adalah nenek moyang `origin/main`.

Produksi tidak ikut terpicu tag. Produksi dijalankan manual lewat workflow `Deploy Production` dengan input tag yang sudah lolos UAT, dan menunggu approval environment `production`.

Isi lengkap workflow ada di `.github/workflows/deploy-uat.yaml` pada `main`; prosedur deploy ada di [`docs/ops/produksi.md`](produksi.md). Contoh workflow lengkap yang dulu disalin ke dokumen ini dihapus supaya tidak lagi menjadi salinan usang.
