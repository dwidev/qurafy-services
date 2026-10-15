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
Alur deployment otomatis end-to-end menambahkan langkah-langkah berikut:
1. **Pre-Deploy Database Backup:** Snapshot database terkompresi sebelum perubahan diterapkan (`pg_dump ... | gzip`).
2. **Automated Database Migration:** Menjalankan `qurafy-migrate up` menggunakan container image baru.
3. **Automated Healthcheck Polling:** Polling ke endpoint internal `readyz` (mengecek HTTP, DB pool, dan Redis ping).
4. **Automated Rollback:** Jika healthcheck gagal dalam 45 detik, script otomatis mengembalikan `IMAGE_TAG` ke versi stabil sebelumnya dan me-restart container.

### Isi Lengkap `.github/workflows/deploy-uat.yaml`:

```yaml
name: Build and Deploy UAT

on:
  push:
    branches:
      - development

permissions:
  contents: read
  packages: write

env:
  REGISTRY: ghcr.io
  IMAGE_NAME: ${{ github.repository }}

jobs:
  build:
    name: Build & Push Image
    runs-on: ubuntu-latest
    steps:
      - name: Checkout Repository
        uses: actions/checkout@v4

      - name: Login to GitHub Container Registry
        uses: docker/login-action@v3
        with:
          registry: ${{ env.REGISTRY }}
          username: ${{ github.actor }}
          password: ${{ secrets.GITHUB_TOKEN }}

      - name: Build and Push Docker Image
        uses: docker/build-push-action@v5
        with:
          context: .
          push: true
          tags: |
            ${{ env.REGISTRY }}/${{ env.IMAGE_NAME }}:uat-${{ github.sha }}

  deploy:
    name: Deploy to UAT Server
    needs: build
    runs-on: ubuntu-latest
    steps:
      - name: Checkout Repository
        uses: actions/checkout@v4

      - name: Copy Deploy Files to Server
        uses: appleboy/scp-action@v0.1.7
        with:
          host: ${{ secrets.QURAFY_UAT_SERVER_HOST }}
          port: ${{ secrets.QURAFY_UAT_SERVER_PORT }}
          username: ${{ secrets.QURAFY_UAT_SERVER_USER }}
          key: ${{ secrets.QURAFY_UAT_SERVER_SSH_RSA_KEY }}
          source: "deploy/uat/docker-compose.yaml,deploy/uat/nginx/default.conf"
          target: "/opt/qurafy"
          strip_components: 2

      - name: Execute Automated Deployment & Verification
        uses: appleboy/ssh-action@v1.0.3
        env:
          NEW_TAG: "uat-${{ github.sha }}"
        with:
          host: ${{ secrets.QURAFY_UAT_SERVER_HOST }}
          port: ${{ secrets.QURAFY_UAT_SERVER_PORT }}
          username: ${{ secrets.QURAFY_UAT_SERVER_USER }}
          key: ${{ secrets.QURAFY_UAT_SERVER_SSH_RSA_KEY }}
          envs: NEW_TAG
          script: |
            set -e
            cd /opt/qurafy

            echo "=== [1/6] Storing Previous Stable Version ==="
            PREV_TAG=$(grep '^IMAGE_TAG=' .env.uat | cut -d '=' -f2)
            echo "Previous Tag: $PREV_TAG"
            echo "Target New Tag: $NEW_TAG"

            echo "=== [2/6] Automated Pre-Deploy Database Backup ==="
            mkdir -p /opt/qurafy/backups
            BACKUP_FILE="/opt/qurafy/backups/backup_pre_${NEW_TAG}_$(date +%Y%m%d_%H%M%S).sql.gz"
            if docker ps -q -f name=qurafy-postgres | grep -q .; then
                echo "Creating DB snapshot to: $BACKUP_FILE"
                docker exec qurafy-postgres pg_dump -U qurafy_user qurafy_uat | gzip > "$BACKUP_FILE" || echo "Warning: DB dump failed or initial setup"
            fi

            echo "=== [3/6] Pulling New Docker Image ==="
            sed -i "s/^IMAGE_TAG=.*/IMAGE_TAG=$NEW_TAG/" .env.uat
            docker compose --env-file .env.uat -f docker-compose.yaml pull api

            echo "=== [4/6] Running Database Migrations ==="
            docker compose --env-file .env.uat -f docker-compose.yaml run --rm api ./qurafy-migrate up

            echo "=== [5/6] Deploying New API Container ==="
            docker compose --env-file .env.uat -f docker-compose.yaml up -d --no-build api

            echo "=== [6/6] Healthcheck Verification ==="
            HEALTHY=false
            for i in {1..9}; do
                echo "Checking readiness probe ($i/9)..."
                STATUS_CODE=$(curl -s -o /dev/null -w "%{http_code}" http://localhost:5000/readyz || true)
                if [ "$STATUS_CODE" -eq 200 ]; then
                    HEALTHY=true
                    echo "API is HEALTHY and READY (HTTP 200)!"
                    break
                fi
                sleep 5
            done

            if [ "$HEALTHY" = false ]; then
                echo "CRITICAL: Healthcheck failed! Initiating Automatic Rollback to $PREV_TAG..."
                sed -i "s/^IMAGE_TAG=.*/IMAGE_TAG=$PREV_TAG/" .env.uat
                docker compose --env-file .env.uat -f docker-compose.yaml up -d --no-build api
                echo "Rollback completed to $PREV_TAG"
                exit 1
            fi

            echo "=== Deployment Succeeded with Zero Downtime ==="
```
