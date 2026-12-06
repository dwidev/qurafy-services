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

## Kenapa berbeda dari mobile

| | `qurafy_app` | `qurafy-services` |
| --- | --- | --- |
| Jalur integrasi | `release/x.y.z` | `main` |
| `main` | cermin store, hanya fast-forward setelah rollout 100% | trunk, menerima PR kapan pun |
| Alasan | satu build harus diuji dan diunggah ke toko | deploy dikendalikan tag + persetujuan manual, bukan unggahan |

Aturan mobile ada di `qurafy_app/docs/branching.md`.
