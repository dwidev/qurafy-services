# Backend Spec — Milestone & Trofi

Status: **disepakati untuk backend.** Dokumen ini merujuk aturan bisnis
`BR-MILESTONE-*` di `docs/core/business-rules.md` §5.7 dan kontrak final di
`docs/core/api-contract.md` §13.

Terkait: `docs/core/api-contract.md` §0 (envelope), §3.10 (Create Session),
§3.12 (Complete Schedule), §8 (analytics — Pro, bukan untuk milestone),
`docs/core/business-rules.md` (`BR-GROUP-12`, `BR-NOTIF-*`).

---

## 1. Ringkasan

Aplikasi menampilkan **43 lencana** dalam lima keluarga: Juz (7), Kegiatan (17),
Istiqamah/streak (7), Khatam (7), dan Koleksi Langka (5). Katalog, judul, tier,
bentuk, dan warna lencana **milik aplikasi**; backend memakai kode + `target`
dari katalog itu untuk menentukan lencana yang baru terbuka.

Endpoint dipisah dari analytics karena angka milestone adalah agregat
**seumur hidup** dan tersedia untuk pengguna **Free**, sedangkan
`GET /api/v1/analytics` dibatasi Pro (`ANALYTICS_PRO_REQUIRED`).

| Hal              | Nilai                                    |
| ---------------- | ---------------------------------------- |
| Endpoint         | `GET /api/v1/milestones`                 |
| Auth             | Bearer Token                             |
| Tier             | **Free** (tanpa gating Pro)              |
| Query            | Tidak ada                                |
| Pagination       | Tidak ada                                |
| Sumber kebenaran | Server; klien tidak menyimpan status trofi permanen |

---

## 2. Katalog lencana

Katalog lengkap ada di `docs/core/api-contract.md` §13.1. Backend hanya
membutuhkan `code`, `family`, dan `target`; `title`, `tier`, dan `shape` tetap
milik aplikasi.

| Keluarga | Kode | Target |
| --- | --- | --- |
| `juz` | `juz_1`, `juz_5`, `juz_10`, `juz_15`, `juz_20`, `juz_25`, `juz_30` | 1, 5, 10, 15, 20, 25, 30 |
| `activity` | `activity_1`, `activity_10`, `activity_25`, `activity_50`, `activity_75`, `activity_100`, `activity_150`, `activity_200`, `activity_250`, `activity_300`, `activity_400`, `activity_500`, `activity_600`, `activity_700`, `activity_800`, `activity_900`, `activity_1000` | 1, 10, 25, 50, 75, 100, 150, 200, 250, 300, 400, 500, 600, 700, 800, 900, 1000 |
| `streak` | `streak_10`, `streak_20`, `streak_30`, `streak_40`, `streak_50`, `streak_75`, `streak_100` | 10, 20, 30, 40, 50, 75, 100 |
| `khatam` | `khatam_1`, `khatam_2`, `khatam_3`, `khatam_5`, `khatam_7`, `khatam_8`, `khatam_10` | 1, 2, 3, 5, 7, 8, 10 |
| `special` | `pioneer_qurafy`, `ramadan_khatam_2027`, `dawn_guard`, `night_guard`, `ramadan_presence_2027` | — |

Aturan kode:

- Kode **permanen**: tidak boleh diubah atau dihapus setelah dirilis.
- Menambah kode baru aman; klien mengabaikan kode yang tidak dikenal.
- `target` untuk `family = special` tidak dipakai untuk evaluasi; syaratnya ada
  di §4.
- Urutan `newlyUnlocked` mengikuti urutan katalog: `juz`, `activity`, `streak`,
  `khatam`, lalu `special`; di dalam keluarga urut `target` naik.

---

## 3. Data yang dikirim

| Field                          | Tipe         | Dipakai mobile untuk                |
| ------------------------------ | ------------ | ----------------------------------- |
| `juzCompleted`                 | integer 0–30 | Tangga Juz + skor lencana tertinggi |
| `completedJuz`                 | integer[]    | Peta 30 juz                         |
| `schedulesCompleted`           | integer ≥ 0  | Tangga Kegiatan                     |
| `khatamCount`                  | integer ≥ 0  | Tangga Khatam                       |
| `longestStreakDays`            | integer ≥ 0  | Tangga Istiqamah                    |
| `specialUnlocked[]`            | array object | Rak Koleksi Langka                  |
| `specialUnlocked[].code`       | string       | Identitas lencana                   |
| `specialUnlocked[].unlockedAt` | ISO-8601 UTC | Riwayat kapan terbuka               |

Aturan bentuk:

- `completedJuz` selalu array, urut naik, tanpa duplikat; boleh kosong.
- `specialUnlocked` selalu array; boleh kosong. `unlockedAt` opsional di JSON.
- Tidak ada field `null` untuk angka; gunakan `0`.
- Envelope mengikuti §0 (`code`, `message`, `data`).

---

## 4. Definisi metrik

Semua metrik memakai **aktivitas personal**. Sesi/jadwal Khatam Bareng
(`reading_sessions.scope = 'group'`, `group_relay_slots`) tidak dihitung.

### 4.1 `juzCompleted` — juz tuntas

1. Satu juz tuntas bila **seluruh ayat** dalam rentang juz tercakup oleh
   jadwal berstatus `completed` milik plan personal.
2. Rentang ayat diambil dari `JuzStart(juz)` dan `JuzStart(juz+1)-1` melalui
   indeks ayat global (`pkg/quran`). Juz 30 berakhir di ayat terakhir Al-Qur'an.
3. Hanya jadwal `completed` yang dihitung. Sesi parsial tidak menambah apa pun
   sampai jadwalnya selesai.
4. Perhitungan **lintas plan dan lintas waktu**, dideduplikasi per nomor juz.
5. Plan yang dibatalkan atau diregenerasi tidak menghapus juz yang sudah tuntas.
6. Hari dalam masa jeda belum dihitung; setelah jadwalnya selesai, baru dihitung.
7. Khatam berulang tidak menambah juz unik; itu dihitung di `khatamCount`.

Konsekuensi yang disengaja: membaca 18 dari 20 ayat sebuah juz **belum**
mendapat lencana juz itu.

### 4.2 `schedulesCompleted`

- Jumlah jadwal personal berstatus `completed` seumur hidup, lintas plan.
- **Bukan** jumlah sesi: satu jadwal bisa punya beberapa sesi.
- Tidak pernah berkurang saat plan dibatalkan, diarsipkan, atau diregenerasi.
- Bertambah tepat sekali saat status jadwal bertransisi menjadi `completed`.

### 4.3 `khatamCount`

- Jumlah plan personal yang **seluruh 30 juznya tercakup jadwal `completed`
  dalam plan itu**, termasuk pengulangan.
- Plan yang dimulai dari Juz 20 dan selesai di An-Nas **tidak** dihitung khatam
  penuh; juz 20–30 tetap menambah `juzCompleted`.
- Khatam yang dipecah ke beberapa plan tidak menambah `khatamCount`, meskipun
  total juz unik seumur hidup bisa mencapai 30.
- Konsekuensinya, `juz_30` bisa terbuka dari gabungan beberapa plan, sedangkan
  `khatam_1` hanya dari satu plan yang menutup 30 juz.
- Tidak pernah berkurang saat plan diarsipkan.

### 4.4 `longestStreakDays`

- Jumlah hari berturut-turut **terpanjang** dengan aktivitas bacaan personal
  tercatat (sesi baca atau jadwal selesai).
- Memakai `longest_streak` yang sudah dihitung analytics agar angka streak di
  aplikasi konsisten. Bukan `current_streak`, karena trofi tidak boleh hilang
  saat streak putus.
- Bacaan grup tidak menyentuh streak (`BR-GROUP-12`).
- Hari di dalam jeda plan tidak memutus streak dan tidak dihitung sebagai hari
  baca sampai jadwalnya selesai.
- Batas hari mengikuti `X-Timezone` (default `Asia/Jakarta`), sama seperti
  analytics.

### 4.5 Koleksi langka

Kode permanen; setelah terbuka, klien menampilkannya sebagai `Tercapai`
selamanya.

| Kode | Syarat buka |
| --- | --- |
| `pioneer_qurafy` | "Perintis Qurafy". Akun dibuat pada tahun rilis Qurafy (konstanta server, saat ini 2026 UTC) dan sudah melakukan aksi baca personal pertama. Trofi terbuka pada sesi/penyelesaian jadwal personal pertama, bukan saat akun dibuat; backfill hanya memberi akun tahun rilis yang sudah punya aktivitas baca. Kode `pioneer_qurafy` permanen. |
| `ramadan_khatam_2027` | Plan personal selesai (khatam) di dalam Ramadan 1448 H. |
| `dawn_guard` | Sesi personal dimulai pada jendela fajar 04:30–06:30 waktu lokal. |
| `night_guard` | Sesi personal dimulai pada sepertiga malam terakhir, 01:30–04:30 waktu lokal. |
| `ramadan_presence_2027` | Ada aktivitas personal tercatat (sesi atau jadwal selesai) selama Ramadan 1448 H. |

Aturan:

- Jendela waktu memakai `startedAt` sesi dan jendela sholat server yang sama
  dengan analytics. Membuka aplikasi tanpa aktivitas **tidak** dihitung.
- Jendela Ramadan 1448 H: **8 Februari 2027 00:00 – 9 Maret 2027 23:59:59**
  waktu lokal pengguna. Nilai ini konstanta server sampai ada sumber kalender
  Hijriah; ubah di satu tempat bila tanggal resmi berbeda.
- Evaluasi dilakukan saat event terjadi, lalu disimpan di
  `user_special_trophies` (`user_id`, `code`, `unlocked_at`). Jangan evaluasi
  ulang seluruh riwayat tiap request.
- `ramadan_khatam_2027` dan `ramadan_presence_2027` bisa terbuka bersamaan.

---

## 5. Kontrak API

### 5.1 `GET /api/v1/milestones`

- **Auth:** `Authorization: Bearer <accessToken>`
- **Header:** `X-Basic-Auth`/`X-App-Key` sesuai §0; `X-Timezone` disarankan.
- **Query:** tidak ada; **pagination:** tidak ada.
- **Tier:** Free.

Response `200 OK`:

```json
{
  "code": "200",
  "message": "success",
  "data": {
    "juzCompleted": 8,
    "completedJuz": [1, 2, 3, 4, 5, 6, 7, 8],
    "schedulesCompleted": 42,
    "khatamCount": 1,
    "longestStreakDays": 30,
    "specialUnlocked": [
      { "code": "pioneer_qurafy", "unlockedAt": "2026-01-14T03:00:00Z" }
    ]
  }
}
```

Error: `401 UNAUTHORIZED`, `500 INTERNAL_ERROR`. Tidak pernah
`ANALYTICS_PRO_REQUIRED`.

### 5.2 Blok overlay pada response sesi

Hanya dua endpoint mutasi personal yang membawa blok `milestone`:

- `POST /api/v1/tracker/khatam/schedules/:id/sessions` (§3.10)
- `POST /api/v1/tracker/khatam/schedules/:id/complete` (§3.12)

```json
"milestone": {
  "newlyUnlocked": ["juz_1", "streak_10"],
  "juzCompleted": 6,
  "schedulesCompleted": 12,
  "khatamCount": 1,
  "longestStreakDays": 30
}
```

Aturan:

- `newlyUnlocked` hanya berisi lencana yang **baru terbuka pada aksi itu**.
- Replay `requestId` yang sama wajib mengembalikan `newlyUnlocked: []` dan
  progres saat ini; overlay tidak boleh muncul dua kali.
- `CreateSession` dapat membuka lencana `streak_*` dan koleksi langka berbasis
  waktu. Lencana `juz_*`, `activity_*`, dan `khatam_*` baru terbuka lewat
  `Complete`.
- `schedulesCompleted` dan `khatamCount` tidak berubah pada `CreateSession`.
- Blok ini tidak memuat `specialUnlocked` penuh; kode special yang baru terbuka
  masuk ke `newlyUnlocked`.

---

## 6. Yang **tidak boleh** dikirim backend

- Daftar seluruh trofi, judul, deskripsi, tier, bentuk, warna, ikon, atau target
  tangga. Semua milik katalog aplikasi; menambah lencana = rilis aplikasi.
- `achieved[]` atau boolean per trofi untuk snapshot penuh — dapat diturunkan
  klien; mengirimnya menciptakan sumber kebenaran kedua.
- Status "hampir tercapai" atau jumlah halaman menuju lencana berikutnya.
- Teks perayaan lencana.
- Push notification untuk milestone. Milestone tidak masuk
  `notification_items` dan tidak memakai kuota kategori `pencapaian`.

---

## 7. Rekomendasi implementasi

1. **Domain baru** `internal/milestone/` (`entity`, `handler`, `usecase`,
   `repository`) + adapter di `internal/adapter/` agar khatam tidak mengimpor
   domain milestone.
2. **Rollup** `user_milestone_rollups` (`user_id`, `completed_juz` integer[],
   `schedules_completed`, `khatam_count`, `longest_streak_days`,
   `backfilled_at`, `updated_at`) dan `user_special_trophies` (`user_id`,
   `code`, `unlocked_at`, unik `user_id + code`).
3. **Event hook atomik.** Backfill rollup (`Prepare`) sebelum event menulis,
   lalu perbarui rollup dan evaluasi trofi di transaksi yang sama dengan
   penyelesaian sesi/jadwal. Urutan ini mencegah event pertama "tertelan" oleh
   backfill. Bila evaluasi gagal, transaksi ikut rollback.
4. **Idempotensi.** Evaluasi trofi harus aman berulang (`ON CONFLICT DO
   NOTHING`); `newlyUnlocked` dihitung dari baris yang benar-benar baru masuk.
5. **Backfill lazy, sekali per pengguna.** Saat rollup pertama kali dibaca atau
   saat event pertama terjadi, hitung `completed_juz`, `schedules_completed`,
   `khatam_count`, dan `longest_streak_days` dari riwayat yang ada; berikan
   `pioneer_qurafy` hanya bila akun tahun rilis Qurafy (konstanta server, saat
   ini 2026) sudah punya aktivitas baca personal.
   Tandai `backfilled_at`. Jalan baca normal tidak menulis rollup. Pengguna baru
   mendapat `pioneer_qurafy` dari aksi baca pertamanya, bukan dari backfill.
6. **Filter grup** di semua query: `reading_sessions.scope = 'personal'` dan
   jadwal dari `khatam_plans` personal. Jangan hitung `group_relay_slots`.
7. **Performa.** Endpoint hanya membaca satu baris rollup + daftar trofi
   special. Jangan agregasi 604 halaman per request.
8. **Cache klien.** Mobile boleh cache singkat (mis. 60 detik) dan refresh saat
   layar Pencapaian dibuka; server tetap sumber kebenaran.

---

## 8. Acceptance checklist

- [ ] Juz dihitung dari seluruh ayat dalam rentang juz, bukan `halaman / 20`
      dan bukan hanya field `juz` pada posisi.
- [ ] Juz yang sama di dua plan berbeda tetap dihitung satu.
- [ ] Plan dibatalkan/diregenerasi tidak menurunkan `juzCompleted`,
      `schedulesCompleted`, atau `khatamCount`.
- [ ] Sesi parsial tidak menambah juz.
- [ ] Plan Juz 20–An-Nas menambah juz 20–30 tetapi tidak menambah `khatamCount`.
- [ ] Khatam yang dipecah ke beberapa plan tidak menambah `khatamCount`.
- [ ] Hari jeda tidak memutus `longestStreakDays`.
- [ ] Bacaan grup tidak menambah metrik mana pun.
- [ ] Batas hari mengikuti `X-Timezone`, bukan UTC.
- [ ] `specialUnlocked` idempoten: event berulang tidak membuat duplikat.
- [ ] Replay `requestId` mengembalikan `newlyUnlocked: []`.
- [ ] Kode tak dikenal di response diabaikan klien.
- [ ] Response 401/500 sesuai §5.1; tidak pernah `ANALYTICS_PRO_REQUIRED`.
- [ ] Backfill pengguna lama selesai sebelum rilis klien.
- [ ] Milestone tidak membuat baris/push di notification center.
