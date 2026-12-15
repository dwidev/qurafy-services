# Panduan Alur Deployment (Flow & Best Practices) — Qurafy

Dokumen ini menjelaskan konsep arsitektur, siklus hidup deployment, prinsip zero downtime, dan penanganan kegagalan pada backend service Qurafy.

Backend memakai branch siklus `release/x.y.z`; `main` adalah cermin produksi dan baru di-update setelah rilis produksi. Push ke `release/x.y.z` otomatis Deploy UAT (`uat-<sha>`); tag `vX.Y.Z` di branch itu memicu UAT `uat-vX.Y.Z`; deploy produksi dijalankan manual dengan memilih tag yang sudah lolos UAT. Aturan lengkap di [`docs/branching.md`](../branching.md); prosedur langkah-demi-langkah ada di [`docs/ops/produksi.md`](../ops/produksi.md).

---

## 1. Diagram Alur Deployment End-to-End

```
[ Developer ] kerja di branch fitur, buka PR ke release/x.y.z
      │
      ▼
[ release/x.y.z ] merge setelah review → Deploy UAT otomatis (uat-<sha>)
      │
      │  CEO membuat tag rilis: git tag v0.0.1 && git push origin v0.0.1
      ▼
[ Deploy UAT ]  (otomatis, dipicu tag)
      │  gate: pola vX.Y.Z, tag ada pada commit, commit bagian dari release/x.y.z
      │  1. Build multi-stage Docker image (API + migrator + worker)
      │  2. Push image ghcr.io/<repo>:uat-v0.0.1
      │  3. SCP compose & nginx config ke server UAT
      │  4. SSH: deploy ke /opt/qurafy
      ▼
[ UAT Server: /opt/qurafy ]
      ├── Simpan versi stable sebelumnya (PREV_TAG dari .env)
      ├── Backup PostgreSQL (pg_dump)
      ├── Pull image baru (NEW_TAG)
      ├── Migrasi database (./qurafy-migrator up)
      ├── Rolling update container API
      ├── Healthcheck API
      │     ├── sehat  ──► deploy quran-sync, selesai
      │     └── gagal  ──► rollback ke PREV_TAG, exit 1
      ▼
[ Uji manual di UAT ] healthz, alur yang berubah, log
      │
      ▼
[ Deploy Production ]  (manual: Actions → Deploy Production → input tag)
      │  gate: sama seperti UAT
      │  environment production: menunggu approval reviewer
      │  alur di server sama dengan UAT, direktori /opt/qurafy
      ▼
[ Produksi ]
```

Satu tag hanya memicu UAT. Produksi naik hanya kalau seseorang memilih tag itu di `Deploy Production` dan menyetujui environment `production`.

---

## 2. Rincian Setiap Tahapan Deployment

### Tahap 1: Build Image & Keamanan Container
- **Multi-Stage Build:** Source code Go hanya dikompilasi di stage builder. Image runtime akhir berbasis `alpine` minimalis tanpa Go SDK, compiler, atau file source code mentah.
- **Non-Root User:** Container berjalan di bawah user non-root `appuser:appgroup` untuk mitigasi privilege escalation.
- **Self-Contained Binaries:** Image memuat binary server (`qurafy-app`), binary migrasi (`qurafy-migrator`), worker (`qurafy-quran-sync`), dan file SQL `migrations/`.

### Tahap 2: Pre-Deploy Database Snapshot (Disaster Recovery)
- Sebelum skema tabel diubah atau container baru di-start, script deployment membuat dump database di server:
  ```bash
  /opt/qurafy/backups/backup_<PREV_TAG>_<timestamp>.sql.gz
  ```
  Produksi memakai `pg_dump -Fc` di `/opt/qurafy/backups/`.
- **Tujuan:** Jika migrasi baru memiliki bug data atau perubahan yang merusak integritas, data dapat di-restore 100% ke titik sebelum deploy.

### Tahap 3: Eksekusi Database Migration
- Migrasi dijalankan secara terisolasi via container ephemeral (`docker compose run --rm api ./qurafy-migrator up`).
- **Prinsip Backward Compatibility:** Setiap migration baru harus bersifat *non-breaking* (misal: penambahan kolom nullable / default value), sehingga container versi lama yang sedang melayani request tetap bisa berjalan tanpa error sebelum container baru aktif.

### Tahap 4: Zero-Downtime Container Switchover
- Container API baru dijalankan dengan `docker compose up -d --no-build api`.
- **Graceful Shutdown:** Container lama menerima sinyal `SIGTERM`, menyelesaikan request aktif yang sedang berjalan hingga batas `SHUTDOWN_TIMEOUT` (10 detik), lalu terminate secara bersih.
- **Nginx Reverse Proxy:** Nginx tetap menerima traffic di port 80/443 dan mem-forward ke upstream container tanpa memutus koneksi client.

### Tahap 5: Healthcheck Verification
- Script CI/CD membaca status healthcheck Docker container API (`docker inspect --format='{{.State.Health.Status}}'`), polling tiap 5 detik hingga 20 percobaan (100 detik).
- Setelah API sehat, `quran-sync` dinaikkan dan diuji dengan `./qurafy-quran-sync -status` (worker tidak punya healthcheck karena tidak melayani port).

### Tahap 6: Automated Rollback on Failure
- Jika healthcheck API tidak pernah `healthy`:
  1. `IMAGE_TAG` di `.env` dikembalikan ke `PREV_TAG`.
  2. Image lama di-pull ulang lalu `docker compose up -d --no-build api quran-sync`.
  3. Exit code `1` membuat pipeline GitHub Actions **FAIL**.
- Kalau smoke test `quran-sync` gagal setelah API sehat, hanya worker yang dikembalikan; API tetap di versi baru.
- Rollback manual dan kasus "migrasi sudah terlanjur jalan" ada di bagian 4 `docs/ops/produksi.md`.

---

## 3. Best Practices Panduan Operasional

1. **Jangan Menyimpan Credentials di Git:**
   Seluruh kredensial sensitif (`JWT_SECRET`, password DB, API keys) hanya hidup di file `.env` di server atau di GitHub Secrets.
2. **Uji Migrasi Secara Dua Arah (Up & Down):**
   Setiap migration SQL wajib memiliki blok `-- +goose Up` dan `-- +goose Down` yang valid sebelum PR di-merge ke `main`. Migrasi yang tidak punya `Down` membuat rollback image tidak cukup — satu-satunya jalan kembali adalah restore backup.
3. **Rilis hanya dari tag:**
   Jangan deploy produksi dari branch. Tag `vX.Y.Z` dibuat CEO di commit `release/x.y.z`; setelah produksi sehat, `release/x.y.z` di-merge ke `main`. Perbaikan berarti tag versi berikutnya, bukan tag yang sama yang dihapus dan dibuat ulang (kecuali sebelum rilis produksi pertama).
4. **Pembersihan Backup Berkala:**
   File snapshot database di `/opt/qurafy/backups/` sebaiknya dirotasi secara berkala:
   ```bash
   find /opt/qurafy/backups -type f -name "*.sql.gz" -mtime +30 -delete
   ```
   Script deploy sudah menyimpan 10 backup terakhir; rotasi tambahan hanya untuk file lama.
