# cmd/qf-poc — alat sekali pakai untuk Content Sync QF

**Bukan bagian produk.** Tidak diimpor aplikasi, tidak dijalankan di CI. Boleh dihapus
setelah migrasi selesai.

Semua perintah hanya melakukan **GET**. Tidak ada yang menulis ke database. Token tidak
pernah dicetak atau disimpan ke disk.

## Kenapa ada

Selama Langkah 0 dipakai untuk membuktikan resource mana yang tersedia dan **mushaf mana
yang jadi acuan**. Alat ini menggantikan skrip Node sekali pakai supaya semuanya Go dan
memakai klien yang sama dengan yang nanti dipakai worker sync.

## Prasyarat

`.env.production` berisi:

```dotenv
QURAN_CLIENT_ID=...
QURAN_CLIENT_SECRET=...
QURAN_API_AUTH_URL=https://oauth2.quran.foundation
QURAN_API_BASE_URL=https://apis.quran.foundation/content/api/v4
```

Jangan pernah commit `.env.production`.

**Hanya production.** Alat ini menolak base URL yang tidak berakhiran
`/content/api/v4`, supaya key production tidak terpakai ke endpoint lain.

## Perintah

### `verify` — mulai dari sini

Cek resource mana yang tersedia di production dan berapa record-nya.

```bash
go run ./cmd/qf-poc verify
```

### `mushaf-compare` — bukti pemilihan mushaf

Bandingkan tata letak semua mushaf pada titik-titik uji.

```bash
go run ./cmd/qf-poc mushaf-compare
```

Keluaran production (2026-10-29):

```text
MUSHAF   NAMA                   HALAMAN  94:1       96:1       96:19      2:255      78:1       18:1       36:1
1        QCF V2                 604      596        597        598        42         582        293        440
2        QCF V1                 604      596        597        597        42         582        293        440   <- acuan
4        Uthmani Hafs           604      596        597        598        42         582        293        440
5        KFGQPC HAFS            604      596        597        598        42         582        293        440
11       Uthmani Recite Quran t 604      596        597        597        42         582        293        440
19       QCF V4 Tajweed         604      596        597        598        42         582        293        440
```

**Pembeda kunci ada di kolom `96:19`.** Hanya `mushafs:2` dan `mushafs:11` yang
menempatkan surah 96 (Al-'Alaq) dalam **satu halaman** (597). Mushaf lain memecahnya ke
halaman 598. Ini yang cocok dengan mushaf fisik pemilik produk.

### `pages <mushafID>`

Daftar 604 halaman beserta ayat awal dan akhir tiap halaman.

```bash
go run ./cmd/qf-poc pages 2
```

Dipakai untuk menurunkan `pkg/quran/page_data.go` dan mengoreksi
`quran.verses.page_number` (D5a/D5b).

### `juz`

Ringkas 30 juz dari `quran_core:1`.

```bash
go run ./cmd/qf-poc juz
```

### `snapshot <group> <id>`

Ringkas satu snapshot: jumlah record per `record_type`.

```bash
go run ./cmd/qf-poc snapshot quran_core 1
```

### `parity` — bukti identitas ayat (Langkah 2)

Membandingkan `id` ayat dari `quran_core:1` production dengan `public.verses.id`
lokal, lewat `verse_key`. Keluar dengan kode 1 kalau ada selisih, jadi bisa dipakai
sebagai gerbang otomatis.

```bash
go run ./cmd/qf-poc parity
```

Butuh `DATABASE_URL` di `.env.local` **dan** kredensial production di
`.env.production`. Hasilnya tercatat di §0.11b rencana eksekusi.

Kalau selisih ≠ 0, Opsi A (`id` = indeks global 1..6236) batal dan seluruh
aritmetika `id` harus diganti ke `verse_key`.

## Aturan keamanan

1. Token hanya di memori, di-cache sampai mendekati kedaluwarsa.
2. Tidak ada perintah yang mencetak token atau header `Authorization`.
3. Semua perintah hanya `GET`.
4. `.env.production` tidak pernah dibaca kecuali dari working directory.

## Klien

Logika HTTP ada di `internal/quran/foundation` — paket yang **juga akan dipakai** worker sync
produksi. Yang sengaja belum ada di sana: retry, rate limit, dan pencatatan `build_log`.
Itu masuk Langkah 1.

## Setelah migrasi

Hapus `cmd/qf-poc`. Paket `internal/quran/foundation` **tetap** dipakai.

**Keputusan 2026-10-29:** folder ini sengaja dipertahankan apa adanya sampai migrasi
selesai, bukan dipindah atau dipecah. Alasannya `pages` dan `juz` masih dipakai
Langkah 5 untuk menurunkan `pkg/quran/page_data.go` dan mengoreksi `juzStart`.

Yang **sudah selesai** tugasnya dan bisa dihapus lebih awal:

- `mushaf-compare` — keputusan `mushafs:2` sudah terkunci dan tercatat di
  `docs/features/qf-content-sync-be-execution-plan.md` §0.16b.

Yang **paling akhir** dihapus bersama folder ini:

- `verify`, `snapshot`, `pages`, `juz`

Daftar periksa saat menghapus:

1. `rm -rf cmd/qf-poc`
2. Pastikan `internal/quran/foundation/` masih dipakai worker sync
3. Grep `qf-poc` di `docs/` dan perbarui referensinya
