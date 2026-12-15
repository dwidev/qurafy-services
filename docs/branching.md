# Branching — Qurafy services (backend)

Backend memakai model yang sama dengan `qurafy_app`: **`release/x.y.z` adalah
branch siklus rilis**, `main` adalah cermin produksi yang hanya diperbarui
setelah rilis produksi selesai.

| Branch / tag | Isi |
| --- | --- |
| `main` | Cermin produksi. Tidak menerima PR fitur. Hanya di-update dari `release/x.y.z` setelah rilis produksi (CEO merge sendiri atau memerintahkan Rais). |
| `release/x.y.z` | Siklus rilis aktif, mis. `release/0.0.1`. Dicabang dari `main`. Semua PR fitur/fix/docs selama siklus menargetkan branch ini. Push ke sini otomatis Deploy UAT. |
| `feat/*`, `fix/*`, `docs/*`, `ci/*` | Dicabang dari `release/x.y.z` (atau `main` untuk hotfix), PR kembali ke branch asal, dihapus setelah merge. |
| tag `vX.Y.Z` | Penanda rilis, dibuat **CEO** di `release/x.y.z` pada commit yang sudah lolos UAT. Hanya dipakai Deploy Production; push tag tidak memicu UAT. |

## Versi

- Versi backend mengikuti versi rilis aplikasi: rilis app `1.0.0` memakai backend `v1.0.0`.
- **Sebelum rilis pertama ke Play Store, versi yang dipakai `0.0.1`** (`release/0.0.1`, tag `v0.0.1`). Naik ke `1.0.0` saat rilis Play Store pertama.
- Build number (`+N`) hanya milik app (versionCode Play); backend tidak punya build number.
- Tag yang sudah pernah naik ke produksi tidak dihapus atau dipindah. Sebelum rilis produksi pertama, tag lama yang belum pernah dipakai boleh dihapus lalu dibuat ulang di commit terbaru `release/x.y.z`.

## Alur rilis backend

1. **Buka siklus**: CEO/agent membuat `release/x.y.z` dari `main` (mis. `git checkout -b release/0.0.1 origin/main && git push -u origin release/0.0.1`). Push pertama langsung memicu Deploy UAT (`uat-<sha>`).
2. **Kerja di siklus**: PR selalu ke `release/x.y.z` (bukan `main`). Setiap commit yang masuk ke branch ini otomatis Deploy UAT.
3. **Kode beku**: CEO membuat dan push tag `vX.Y.Z` di commit `release/x.y.z`. Push tag **tidak** memicu UAT; tag khusus dipakai `Deploy Production` dengan commit yang sama. UAT tetap memakai commit branch `release/x.y.z`.
4. **Uji UAT**: cek `https://api-uat.qurafy.site/healthz` dan alur yang berubah. Jangan push commit baru ke `release/x.y.z` setelah tag dibuat; commit setelah tag adalah isi rilis berikutnya.
5. **Produksi**: CEO menjalankan `Deploy Production` dengan input tag `vX.Y.Z`, lalu menyetujui environment `production`. Gate hanya menerima tag yang commit-nya ada di `release/x.y.z` yang sesuai.
6. **Tutup siklus**: setelah produksi sehat, merge `release/x.y.z` ke `main` (CEO manual atau perintah ke Rais). **Branch `release/x.y.z` tidak dihapus** — disimpan sebagai jejak rilis supaya tag lama tetap lolos gate untuk rollback. `main` sekarang mencerminkan produksi; siklus berikutnya (versi baru) dicabang dari `main`.

## Hotfix

- **Tidak ada siklus berjalan**: cabang `release/x.y.z` (PATCH naik) dari `main`, perbaiki, tag `vX.Y.Z`, Deploy UAT → produksi, merge ke `main`.
- **Ada siklus berjalan**: perbaiki di branch siklus itu (atau cabang `fix/*` dari `main` lalu merge `main` ke `release/x.y.z` bila bug juga ada di produksi), tag PATCH baru, deploy, merge ke `main` setelah produksi sehat.

## Yang tidak boleh

1. PR fitur langsung ke `main`.
2. Push ke `main` selain merge dari `release/x.y.z` setelah rilis produksi.
3. Tag di luar pola `vX.Y.Z`, atau tag yang tidak dibuat dari `release/x.y.z`.
4. Agent membuat/menghapus tag — tag hanya dibuat CEO.
5. Deploy UAT dari commit di luar branch `release/*` — gate menolaknya; `main` bukan lagi jalur UAT.
6. Menghapus branch `release/x.y.z` yang tag-nya sudah dipakai — gate produksi membutuhkannya untuk verifikasi dan rollback.

Aturan mobile ada di `qurafy_app/docs/branching.md`.
