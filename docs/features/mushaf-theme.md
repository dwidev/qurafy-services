# Backend — Tema Mushaf (`mushafTheme`)

Spesifikasi perubahan backend agar preferensi **tema kertas mushaf** tersimpan
per pengguna dan tersinkron antar-perangkat, menyusul fitur Flutter di
Preferensi Bacaan → kartu "Tema mushaf".

Status: **sudah diimplementasikan di server.** Klien mengirim field ini di
payload `PATCH /settings` dan membacanya dari `GET /settings`.

---

## 1. Ringkasan

| Item              | Nilai                                            |
| ----------------- | ------------------------------------------------ |
| Field API         | `mushafTheme` (camelCase, string)                |
| Kolom DB          | `user_settings.mushaf_theme`                     |
| Tipe              | `TEXT` / `VARCHAR`                               |
| Default           | `'classic'`                                      |
| Wajib             | Tidak — klien lama tidak mengirimkannya          |
| Divalidasi server | Ya, daftar nilai tertutup + gating Pro           |
| Endpoint terkait  | `GET /api/v1/settings`, `PATCH /api/v1/settings` |

Field ini **berbeda** dari `theme` yang sudah ada (`light`/`dark`/`system`).
`theme` mengatur tema aplikasi; `mushafTheme` hanya mengatur warna kertas,
tinta, dan bingkai halaman mushaf.

---

## 2. Nilai yang Diizinkan

Id dikirim apa adanya dari klien; server tidak menyimpan nama tampilan atau
kode warna. Nama di bawah hanya referensi untuk tim BE/QA.

| `mushafTheme` | Label klien | Tier | Karakter kertas                   |
| ------------- | ----------- | ---- | --------------------------------- |
| `classic`     | Putih       | Free | Putih, tinta hitam, bingkai hijau |
| `zaitun`      | Zaitun      | Free | Hijau zaitun sangat muda          |
| `krem`        | Krem        | Pro  | Krem hangat, aksen emas           |
| `gading`      | Gading      | Pro  | Gading terang, aksen emas         |
| `sutra`       | Sutra       | Pro  | Rosé kertas, aksen terracotta     |
| `zamrud`      | Zamrud      | Pro  | Hijau tua, tinta krem, emas       |
| `marun`       | Marun       | Pro  | Marun tua, tinta krem, emas       |
| `nila`        | Nila        | Pro  | Biru malam, tinta krem, emas      |

Bila `mushafTheme` kosong/tidak ada di database (baris lama), server
mengembalikan `"classic"`.

Nilai di luar daftar ditolak — jangan menyimpan nilai tak dikenal lalu
berharap klien mem-fallback. Klien punya fallback ke `classic`, tetapi data
kotor di server tetap harus dicegah (pola yang sama dengan
`arabicFontFamily`).

---

## 3. Migrasi Database

Contoh untuk Postgres; sesuaikan nomor migrasi dengan urutan repo BE.

```sql
ALTER TABLE user_settings
  ADD COLUMN mushaf_theme TEXT NOT NULL DEFAULT 'classic';

ALTER TABLE user_settings
  ADD CONSTRAINT user_settings_mushaf_theme_check
  CHECK (mushaf_theme IN (
    'classic', 'zaitun', 'krem', 'gading',
    'sutra', 'zamrud', 'marun', 'nila'
  ));
```

Catatan:

- `NOT NULL DEFAULT 'classic'` membuat baris lama otomatis valid tanpa backfill.
- Nama constraint bebas; yang penting daftar nilainya sama persis dengan §2.
- Penambahan nilai baru di masa depan = migrasi baru yang mengubah constraint.

---

## 4. `GET /api/v1/settings`

Tambahkan field ke objek `data`:

```json
{
  "code": "200",
  "message": "success",
  "data": {
    "userId": "a3b8c9d0-1234-5678-90ab-cdef12345678",
    "theme": "system",
    "readerMode": "verse",
    "arabicFontSize": 36,
    "arabicFontFamily": "indopak",
    "recitationId": 7,
    "showTranslation": true,
    "showTransliteration": true,
    "showTajweed": false,
    "mushafTheme": "classic",
    "updatedAt": "2026-09-06T15:00:00Z"
  }
}
```

Aturan:

- Selalu ada di response (bukan `omitempty`), supaya klien baru tidak perlu
  menebak.
- Nilai yang dikembalikan adalah nilai tersimpan, **termasuk** bila pengguna
  sudah downgrade dari Pro (lihat §6).

---

## 5. `PATCH /api/v1/settings`

Tambahkan field opsional ke body:

```json
{
  "theme": "dark",
  "readerMode": "mushaf",
  "arabicFontSize": 28,
  "arabicFontFamily": "uthmanic",
  "recitationId": 7,
  "showTranslation": true,
  "showTransliteration": false,
  "showTajweed": true,
  "mushafTheme": "krem"
}
```

Validasi:

1. Field tidak dikirim → nilai lama dipertahankan (PATCH parsial).
2. Field dikirim `null`/kosong → `400 INVALID_REQUEST`.
3. Nilai tidak ada di daftar §2 → `400 INVALID_REQUEST`.
4. Nilai Pro (`krem`, `gading`, `sutra`, `zamrud`, `marun`, `nila`) dikirim
   oleh pengguna Free → `422 MUSHAF_THEME_PRO_REQUIRED`.
5. Nilai Free (`classic`, `zaitun`) selalu diterima.

Gating Pro memakai sumber entitlement yang sama dengan endpoint Pro lain
(`ARCHIVE_EXPORT_PRO_REQUIRED`, `WEEKLY_RECAP_PRO_REQUIRED`, dst). Jangan
membaca status Pro dari body request.

Contoh response error:

```json
{
  "code": "422",
  "message": "Tema mushaf ini tersedia di paket Pro",
  "error": "MUSHAF_THEME_PRO_REQUIRED"
}
```

### 5.1 Kode error baru

| HTTP | Kode                        | Kapan                                       |
| ---- | --------------------------- | ------------------------------------------- |
| 400  | `INVALID_REQUEST`           | Nilai di luar daftar / null / tipe salah    |
| 422  | `MUSHAF_THEME_PRO_REQUIRED` | Tema Pro diminta pengguna tanpa entitlement |

Klien akan menampilkan pesan generik untuk kode 422 ini; tidak ada alur
khusus di aplikasi. Gating di UI tetap dilakukan lebih dulu (tema Pro
terkunci + paywall), jadi 422 hanya jaring pengaman.

---

## 6. Downgrade Pro → Free

Keputusan produk: tema Pro dikembalikan ke default Free (`classic`) saat
pengguna kembali ke Free.

- `GET /settings` untuk pengguna Free yang masih menyimpan tema Pro
  mengembalikan `classic` dan menyimpannya kembali ke database.
- `PATCH` apa pun dari pengguna Free yang barisnya masih menyimpan tema Pro
  menormalkan tema ke `classic` (tidak lagi gagal 422 karena payload penuh
  aplikasi ikut membawa tema lama).
- Klien lama yang mengirim ulang tema Pro yang tersimpan (nilai sama) dianggap
  mempertahankan default Free, bukan permintaan Pro baru.
- `PATCH` ke tema Pro lain oleh pengguna Free tetap ditolak
  `422 MUSHAF_THEME_PRO_REQUIRED` (§5).

---

## 7. Kompatibilitas & Rollout

1. Deploy migrasi + endpoint (GET mengembalikan `classic` untuk semua baris
   lama).
2. Deploy aplikasi yang mengirim `mushafTheme`. Aplikasi versi lama tidak
   terpengaruh karena field-nya opsional.
3. Verifikasi tidak ada klien yang memakai nama field lain (`mushaf_theme`,
   `mushafThemeId`, `readerTheme`). Kontrak hanya mengenal `mushafTheme`.

---

## 8. Checklist QA

- [ ] Pengguna baru: `GET /settings` → `mushafTheme: "classic"`.
- [ ] `PATCH { "mushafTheme": "zaitun" }` (Free) → 200; GET mengembalikan `zaitun`.
- [ ] `PATCH { "mushafTheme": "krem" }` (Free) → 422 `MUSHAF_THEME_PRO_REQUIRED`; nilai lama tidak berubah.
- [ ] `PATCH { "mushafTheme": "krem" }` (Pro) → 200.
- [ ] `PATCH { "mushafTheme": "apa-saja" }` → 400 `INVALID_REQUEST`.
- [ ] `PATCH` tanpa field `mushafTheme` → nilai lama tetap.
- [ ] `PATCH` dengan field lain saja tidak mengubah `mushafTheme`.
- [ ] Dua perangkat akun yang sama: simpan tema di A, buka settings di B → tema sama.
- [ ] Pengguna Pro downgrade: GET mengembalikan dan menyimpan `classic`; PATCH tema Pro lain ditolak 422.

---

## 9. Di Luar Ruang Lingkup

- Rendering warna kertas/tinta/bingkai tetap 100% di klien
  (`lib/core/design_system/mushaf_theme.dart`). Server tidak menyimpan hex.
- Tema tidak memengaruhi teks ayat, tajwid, atau audio — hanya tampilan
  halaman mushaf.
- Tidak ada endpoint baru; cukup dua endpoint settings yang sudah ada.
