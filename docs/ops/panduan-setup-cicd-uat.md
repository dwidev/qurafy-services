# Panduan Teknis Perubahan Konfigurasi CI/CD & Docker (UAT)

Dokumen ini tidak lagi menyalin isi file konfigurasi. Bagian 1–2 yang dulu memuat contoh `Dockerfile` dan compose UAT dihapus karena **dokumen yang menyalin isi file lain selalu tertinggal dari filenya** — salinan di sini sempat berbeda beberapa revisi dari file yang sebenarnya. Yang berlaku adalah file di repo.

## 1. Di mana file sebenarnya

| File | Isi |
|---|---|
| `Dockerfile` (root repo) | Sumber kebenaran build image: API, migrator, worker |
| `deploy/uat/docker-compose.yaml` | Compose UAT |
| `deploy/prod/docker-compose.yaml` | Compose produksi |
| `.github/workflows/deploy-uat.yaml` | Deploy UAT (dipicu tag) |
| `.github/workflows/deploy-prod.yaml` | Deploy produksi (manual, input tag) |

Kalau salah satunya perlu diubah: ubah filenya, buka PR ke `main`, dan jangan menyalin isinya ke dokumen ini.

---

## 2. Perubahan File: `.github/workflows/deploy-uat.yaml`

### Mengapa Perlu Diubah?
Alur deployment otomatis end-to-end menambahkan langkah: pre-deploy backup database, migrasi, healthcheck container API, rollback otomatis, lalu smoke test worker `quran-sync`.

### Pemicu: tag rilis, bukan branch

Workflow saat ini **tidak** berjalan pada push `development`. Pemicunya tag `vX.Y.Z` dari commit `main`, dengan gate: tag cocok pola, tag benar-benar ada pada commit itu, dan commit adalah nenek moyang `origin/main`.

Produksi tidak ikut terpicu tag. Produksi dijalankan manual lewat workflow `Deploy Production` dengan input tag yang sudah lolos UAT, dan menunggu approval environment `production`.

Isi lengkap workflow ada di `.github/workflows/deploy-uat.yaml` pada `main`; prosedur deploy ada di [`docs/ops/produksi.md`](produksi.md). Contoh workflow lengkap yang dulu disalin ke dokumen ini dihapus supaya tidak lagi menjadi salinan usang.
