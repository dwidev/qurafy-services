# Branching — Qurafy services (backend)

Backend **tidak** memakai release branch. `main` adalah satu-satunya jalur integrasi.
Ini berbeda dari `qurafy_app` yang memakai `release/x.y.z` karena toko menuntut satu
build yang diuji dan diunggah; backend tidak punya toko, jadi satu trunk cukup.

| Branch | Isi |
| --- | --- |
| `main` | Trunk. Semua PR fitur, perbaikan, dan dokumentasi masuk ke sini. |
| `feat/*`, `fix/*`, `docs/*`, `ci/*` | Dicabang dari `main`, PR kembali ke `main`, dihapus setelah merge. |
| tag `vX.Y.Z` | Penanda rilis. Dibuat **CEO**, tidak pernah oleh agent atau workflow. |

## Aturan

1. **PR selalu ke `main`.** Tidak ada PR ke branch rilis, karena branch rilis tidak ada di sini.
2. **Tag dibuat CEO**, hanya pada commit yang sudah menjadi bagian dari `main`.
3. **Deploy UAT dua jalur** (`docs/ops/produksi.md` §4): dispatch commit/`main` selama pengembangan, tag `vX.Y.Z` saat menyiapkan calon rilis.
4. **Deploy produksi manual**, memilih tag yang sudah lolos UAT, dengan persetujuan environment `production`. Tag yang belum pernah jalan di UAT tidak dipakai.
5. **`development` sudah ditinggalkan.** Jangan buat branch itu lagi.

## Versi dan tag

- **Satu versi untuk satu rilis Qurafy.** Versi backend mengikuti versi rilis aplikasi: rilis app `1.0.0` memakai backend `v1.0.0`. Build number (`+N`) hanya milik app (versionCode Play); backend tidak punya build number.
- Tag `vX.Y.Z` dibuat CEO pada commit di `main` saat kode beku untuk rilis itu. Tag yang sama dipakai untuk Deploy UAT dan Deploy Production — bukan tag terpisah per lingkungan.
- **Tag yang sudah pernah naik ke produksi tidak dihapus atau dipindah.** Sebelum rilis pertama, tag lama yang belum pernah dipakai boleh dihapus lalu dibuat ulang di `main` terbaru (contoh: `v1.0.0` lama dari 6 Des diganti `v1.0.0` di `main` saat go-live pertama).
- Selama pengembangan, Deploy UAT memakai `ref` = `main`/SHA dan image bernama `uat-<sha>`; itu bukan rilis dan tidak butuh tag.

## Alur rilis backend (ringkas)

1. Kerja harian: PR ke `main`; Deploy UAT boleh kapan saja dari `main`/SHA.
2. Kode beku: CEO membuat dan push tag `vX.Y.Z` di `main`. Push tag memicu Deploy UAT dengan image `uat-vX.Y.Z`.
3. Uji UAT untuk tag itu (`https://api-uat.qurafy.site/healthz` + alur yang berubah). Jangan deploy UAT dari commit yang lebih baru selama menguji calon rilis itu.
4. CEO menjalankan `Deploy Production` dengan input tag `vX.Y.Z`, lalu menyetujui environment `production`.
5. Rilis app dan backend memakai nomor versi yang sama; catat di changelog app.

## Kenapa berbeda dari mobile

| | `qurafy_app` | `qurafy-services` |
| --- | --- | --- |
| Jalur integrasi | `release/x.y.z` | `main` |
| `main` | cermin store, hanya fast-forward setelah rollout 100% | trunk, menerima PR kapan pun |
| Alasan | satu build harus diuji dan diunggah ke toko | deploy dikendalikan tag + persetujuan manual, bukan unggahan |

Aturan mobile ada di `qurafy_app/docs/branching.md`.
