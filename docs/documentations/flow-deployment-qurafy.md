# Panduan Alur Deployment (Flow & Best Practices) — Qurafy

Dokumen ini menjelaskan konsep arsitektur, siklus hidup deployment, prinsip zero downtime, dan penanganan kegagalan pada backend service Qurafy.

---

## 1. Diagram Alur Deployment End-to-End

```
[ Developer ]
     │  git push origin development
     ▼
[ GitHub Actions Runner ]
     │  1. Build multi-stage Docker image (API + Migration binary)
     │  2. Push image ke GitHub Container Registry (ghcr.io)
     │  3. SCP compose & nginx config ke UAT Server
     │  4. Trigger SSH Deployment Script di Server (/opt/qurafy)
     ▼
[ UAT Server: /opt/qurafy ]
     │
     ├── Step 1: Simpan versi stable sebelumnya (PREV_TAG)
     ├── Step 2: Backup Snapshot PostgreSQL (pg_dump | gzip)
     ├── Step 3: Pull Docker image versi baru (NEW_TAG)
     ├── Step 4: Eksekusi Migrasi Database (./qurafy-migrate up)
     ├── Step 5: Rolling update container API (docker compose up -d api)
     ├── Step 6: Polling Healthcheck & Readiness Probe (/readyz)
     │       │
     │       ├── [ SUCCESS: HTTP 200 ] ──► Selesai (Zero Downtime)
     │       │
     │       └── [ FAILED: Timeout ] ──► Auto-Rollback ke PREV_TAG & Exit 1
```

---

## 2. Rincian Setiap Tahapan Deployment

### Tahap 1: Build Image & Keamanan Container
- **Multi-Stage Build:** Source code Go hanya dikompilasi di stage builder. Image runtime akhir berbasis `alpine` minimalis tanpa Go SDK, compiler, atau file source code mentah.
- **Non-Root User:** Container berjalan di bawah user non-root `appuser:appgroup` untuk mitigasi privilege escalation.
- **Self-Contained Binaries:** Image memuat binary server (`qurafy-app`), binary migrasi (`qurafy-migrate`), dan file SQL `migrations/`.

### Tahap 2: Pre-Deploy Database Snapshot (Disaster Recovery)
- Sebelum skema tabel diubah atau container baru di-start, script deployment membuat dump database terkompresi di server:
  ```bash
  /opt/qurafy/backups/backup_pre_uat-<commit-sha>_<timestamp>.sql.gz
  ```
- **Tujuan:** Jika migrasi baru memiliki bug data atau perubahan yang merusak integritas, data dapat di-restore 100% ke titik sebelum deploy.

### Tahap 3: Eksekusi Database Migration
- Migrasi dijalankan secara terisolasi via container ephemeral (`docker compose run --rm api ./qurafy-migrate up`).
- **Prinsip Backward Compatibility:** Setiap migration baru harus bersifat *non-breaking* (misal: penambahan kolom nullable / default value), sehingga container versi lama yang sedang melayani request tetap bisa berjalan tanpa error sebelum container baru aktif.

### Tahap 4: Zero-Downtime Container Switchover
- Container API baru dijalankan dengan `docker compose up -d --no-build api`.
- **Graceful Shutdown:** Container lama menerima sinyal `SIGTERM`, menyelesaikan request aktif yang sedang berjalan hingga batas `SHUTDOWN_TIMEOUT` (10 detik), lalu terminate secara bersih.
- **Nginx Reverse Proxy:** Nginx tetap menerima traffic di port 80/443 dan mem-forward ke upstream container tanpa memutus koneksi client.

### Tahap 5: Health & Readiness Probe Verification
Setelah container baru start, script CI/CD melakukan polling ke endpoint internal:
- **`GET /healthz` (Liveness):** Memastikan proses web server Go hidup dan router dapat merespons.
- **`GET /readyz` (Readiness):** Memastikan aplikasi siap melayani traffic nyata dengan mem-ping PostgreSQL pool dan Redis client.
- Script melakukan polling setiap 5 detik hingga maksimal 9 percobaan (45 detik).

### Tahap 6: Automated Rollback on Failure
- Jika readiness probe tidak mengembalikan status `200 OK` dalam 45 detik:
  1. Script otomatis mengembalikan `IMAGE_TAG` di `.env.uat` ke tag versi sebelumnya (`PREV_TAG`).
  2. Menjalankan `docker compose up -d --no-build api` untuk membangkitkan kembali versi stabil.
  3. Mengeluarkan exit code `1` sehingga pipeline GitHub Actions ditandai **FAIL** dan tim developer langsung menerima notifikasi kegagalan.

---

## 3. Best Practices Panduan Operasional

1. **Jangan Menyimpan Credentials di Git:**
   Seluruh kredensial sensitif (`JWT_SECRET`, password DB, API keys) hanya hidup di file `/opt/qurafy/.env.uat` di server atau di GitHub Secrets.
2. **Uji Migrasi Secara Dua Arah (Up & Down):**
   Setiap migration SQL wajib memiliki blok `-- +goose Up` dan `-- +goose Down` yang valid sebelum di-merge ke branch `development`.
3. **Pembersihan Backup Berkala:**
   File snapshot database di `/opt/qurafy/backups/` sebaiknya dirotasi secara berkala (misal menghapus file backup yang berusia lebih dari 30 hari via cron job):
   ```bash
   find /opt/qurafy/backups -type f -name "*.sql.gz" -mtime +30 -delete
   ```
