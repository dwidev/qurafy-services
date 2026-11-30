# Spesifikasi Fitur: Khatam Bareng (Group Khatam) — Mode Estafet

**Status Dokumen:** Otoritatif dan **satu-satunya dokumen kebutuhan** untuk fitur Khatam Bareng. Menggantikan seluruh deskripsi Group Khatam yang lebih lama di `subscription-feature-spec.md` §4.4, `backend-roadmap.md` §12.1, dan `docs/core/group-khatam-spec.md` (berkas lama, sudah dihapus — digantikan dokumen ini).
**Mode:** Fitur ini punya dua mode yang dipilih host saat pembuatan grup dan **tidak dapat diubah** setelahnya, **tetapi dokumen ini hanya mencakup Mode Estafet untuk saat ini**:

1. **Mode Estafet (DICAKUP di sini)** — seluruh mushaf dibagi rata ke seluruh anggota, dibaca bergiliran mengikuti satuan **hari → slot waktu → porsi ayat**. Ada relay bila anggota bolos.
2. **Mode Khatam Bersama (DITUNDA — §11)** — host menetapkan satu rentang target dan `targetDate`; semua anggota membaca rentang target yang sama. UI mobile-nya belum disusun ulang, jadi wire shape-nya sengaja ditunda.

**Acuan Aturan Mengikat:** `docs/core/business-rules.md` §5.5 (`BR-GROUP-1` … `BR-GROUP-14`) — teks aturan bisnis tinggal di register tunggal itu, tidak disalin di sini. Aturan inti lintas fitur: `docs/core/business-rules.md` §2 (`BR-CORE-1` … `BR-CORE-9`).

**Sumber Kebenaran Wire Shape:** dokumen ini (§6). Bentuk response — path, envelope `{code,message,data}`, nama field (`camelCase`), dan kode error — diselaraskan dengan model Dart UI Flutter (`lib/features/khatam_group/domain/entities/*.dart`). Model Dart sudah menyiapkan tanda tangan agar **wire shape = model Dart 1:1**; satu pengecualian: posisi ayat dikirim sebagai objek `start`/`end` (`VersePosition`) — mapper klien menyesuaikan.

**Rujukan Kontrak & Aturan:**

- Model Dart UI mobile (`lib/features/khatam_group/domain/entities/*.dart`) + dummy data yang sudah dikonsumsi UI — rujukan bentuk field. **Dokumen ini otoritatif untuk wire shape backend.**
- `docs/core/api-contract.md` — daftar path endpoint & error register (ringkasan); wire shape lengkap ada di §6 dokumen ini
- `docs/core/backend-requirements.md` — engineering rules & Clean Architecture
- `docs/core/subscription-feature-spec.md` — matriks Free vs Pro
- `docs/core/backend-roadmap.md` — urutan eksekusi teknis (ringkasan; dokumen ini yang otoritatif untuk detail fitur)

---

## 1. Ringkasan & Tujuan

Khatam Bareng memungkinkan sekelompok pengguna **menuntaskan bacaan bersama-sama**. Untuk saat ini yang dicakup adalah **Mode Estafet**:

- **Estafet** — menuntaskan satu mushaf lebih cepat daripada satu orang: seluruh Al-Qur'an (6.236 ayat / 604 halaman) dibagi rata ke semua anggota, lalu dibaca bergiliran menurut jadwal **hari → slot waktu → porsi ayat** yang di-generate otomatis oleh sistem.

**Model UX yang mengikat wire shape (dari UI mobile):**

1. **Satu pengguna = satu grup aktif.** UI tab "Bareng" menampilkan **grup tunggal** atau keadaan kosong. Karena itu endpoint utama berbentuk **"grup milikku"** — `GET /groups/me` (bukan daftar grup). Di bawah grup aktif, tab yang sama juga menampilkan **riwayat** grup yang sudah berakhir (read-only) lewat `GET /groups/history`.
2. **Ruang tunggu (lobby).** Setelah grup dibuat, anggota masuk **lobby** sampai host menekan Start (`isStarted: false` → `true`). Porsi/progres belum berjalan selama lobby.
3. **Detail ringan, papan penuh terpisah.** `GET /groups/{id}` hanya mengirim **potongan** (`relaySlots` terdekat + `openRelayCount`); papan penuh **dan bagian terbuka** lewat endpoint **berpaginasi** (§6.4).

**Aturan yang mengikat wire shape:**

1. **Tanpa peringkat.** Jangan kirim field yang mengurutkan/membandingkan anggota — termasuk di analitik & riwayat (`BR-GROUP-3`).
2. **Progress terlihat secara bawaan.** Anggota baru langsung TERLIHAT ke anggota lain; yang bisa dilakukan anggota adalah **menyembunyikan** lewat Setelan Privasi setelah bergabung. Bila disembunyikan, angkanya **tidak** dikirim — bukan `0`. Pakai `hasConsent` + `progressPercent` (nullable). Host selalu melihat semuanya (`BR-GROUP-1` pengecualian host), dan **diri sendiri selalu melihat progresnya sendiri** walau disembunyikan (pengecualian diri sendiri) — consent membatasi apa yang _orang lain_ lihat.
3. **Mode terkunci** setelah grup dibuat — tak ada endpoint ganti mode.
4. **Konten pribadi tak bocor** ke grup (refleksi, catatan tadabbur tidak ada di payload grup; `BR-GROUP-5`).
5. **`missed` netral** — tidak ada makna "gagal".
6. **Analitik & riwayat read-only** — tak pernah mengubah state grup.

**Tujuan produk:**

- Menambah lapisan alasan sosial untuk bertahan (retensi kelompok > retensi individu).
- Membuka pertumbuhan lewat undangan.
- **Tanpa** menimbulkan rasa diawasi: kerahasiaan sebagai bawaan, tanpa peringkat, tanpa menyoroti anggota yang tertinggal.

**Non-tujuan (v1):**

- Tidak ada leaderboard / ranking / perbandingan kecepatan antar anggota (`BR-GROUP-3`).
- Tidak ada push notification khusus grup di v1 (konsisten dengan Weekly Recap v1).
- Tidak mengubah, menjeda, atau membatalkan KhatamPlan pribadi anggota (`BR-GROUP-4`, `BR-GROUP-8`).
- **Mode Khatam Bersama belum dicakup** (§11).

---

## 2. Keputusan Desain Final (hasil klarifikasi)

### 2.1 Keputusan yang berlaku untuk mode yang dicakup (Estafet)

| #   | Aspek                        | Keputusan                                                                                                                                                                                                                                                                                                                                                                                                                          |
| --- | ---------------------------- | ---------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| 1   | Pilihan mode                 | Dipilih host saat `POST /groups` (`mode`). **Immutable** setelah grup dibuat di v1. Untuk saat ini hanya `estafet` yang diterima                                                                                                                                                                                                                                                                                                   |
| 2   | Durasi grup                  | `targetDate` ditentukan host; jumlah hari = selisih hari hari-ini → `targetDate`                                                                                                                                                                                                                                                                                                                                                   |
| 3   | Zona waktu                   | **TZ host** menjadi acuan seluruh grup (hari & slot jam) dan **disimpan permanen** (`host_timezone`). `POST /groups` menerima `timezone` **IANA**; bila kosong server memakai `Asia/Jakarta`. Nilai bukan-IANA (mis. `"WIB"`, `"GMT+7"`) ditolak `422 GROUP_TIMEZONE_INVALID` — bukan diam-diam jatuh ke UTC. Tak ada endpoint untuk mengubahnya nanti, jadi host harus mengirim zona **rumah**-nya, bukan zona perangkat saat itu |
| 4   | Sumber "selesai"             | **Hanya dari sesi baca app yang tervalidasi** (kemajuan pribadi sah), sesuai `BR-GROUP-11` & `BR-CORE-5`. Klaim manual tidak dihitung sebagai kemajuan sah                                                                                                                                                                                                                                                                         |
| 5   | Baca Quran fisik             | Diakomodasi dengan cara **mencatat sesi di app** setelah selesai (pola sama seperti KhatamPlan pribadi via `POST /schedules/:id/complete`); jadi tetap tervalidasi                                                                                                                                                                                                                                                                 |
| 6   | Host                         | **Free**: kelola 1 grup, maks **5 anggota**. **Pro**: maks **50 anggota**, boleh kelola beberapa grup (`BR-GROUP-7`)                                                                                                                                                                                                                                                                                                               |
| 7   | Join                         | Selalu **gratis, tanpa batas** untuk semua tier (`BR-GROUP-6`)                                                                                                                                                                                                                                                                                                                                                                     |
| 8   | Anggota baru di tengah jalan | Mengikuti **bagian tersisa**; bagian yang belum tersentuh **dihitung ulang** (`BR-GROUP-10`) — lihat §3.A.4                                                                                                                                                                                                                                                                                                                        |
| 9   | Visibilitas kemajuan         | Kemajuan anggota **terlihat secara bawaan**; anggota dapat **menyembunyikannya** lewat Setelan Privasi setelah bergabung (`BR-GROUP-1`). Host selalu melihat semuanya; **diri sendiri selalu melihat progresnya sendiri** walau disembunyikan. Field wire: `hasConsent` + `progressPercent` (nullable)                                                                                                                             |
| 10  | Grup idle                    | Diarsipkan hanya bila seluruh anggotanya keluar; dapat dipulihkan, tidak pernah dihapus (`BR-GROUP-9`). Arsip otomatis 90 hari **belum** diimplementasikan.                                                                                                                                                                                                                                                                        |
| 11  | Kapasitas                    | Atomik `FOR UPDATE` saat join untuk mencegah race (`GROUP_FULL`)                                                                                                                                                                                                                                                                                                                                                                   |

### 2.2 Keputusan khusus **Mode Estafet**

| #   | Aspek             | Keputusan                                                                                                                                                    |
| --- | ----------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------ |
| 1   | Satuan giliran    | Seluruh mushaf dibagi rata, unit pembagian = **ayat**                                                                                                        |
| 2   | Pembagian         | Rata per ayat (`TotalVerses = 6236`), porsi dinyatakan sebagai rentang ayat `surah:ayah → surah:ayah`                                                        |
| 3   | Pembagian waktu   | **Hari → slot waktu (jam) → porsi ayat**. Jika anggota > hari, hari itu dipecah jadi beberapa slot jam (mis. 05:00–07:00 User A, 07:00–09:00 User B)         |
| 4   | Slot jam          | **Hanya penanda/label**, bukan pengikat. Anggota boleh membaca kapan saja pada hari gilirannya                                                               |
| 5   | Kepemilikan porsi | Porsi terikat ke **orang + hari giliran**. Porsi = milik anggota sampai tenggatnya lewat                                                                     |
| 6   | Bolos & relay     | Tenggat = akhir hari giliran / akhir slot jam. Setelah lewat, porsi **dibuka bebas** (tetap milik pemegang aslinya, tapi siapa pun anggota boleh ambil alih) |

> Keputusan khusus Mode Khatam Bersama sengaja dihilangkan — lihat §11.

---

## 3.A Mode Estafet — Algoritma Pembagian

### 3.A.1 Definisi

- `T = 6236` — total ayat (`pkg/quran.TotalVerses`).
- `S` — indeks ayat global titik mulai bacaan (`readingRangeStart`), default 1. Ayat yang dibagi = `S..6236`; mis. mulai juz 29 (`Al-Mulk 1`) → hanya juz 29–30 yang dibagi.
- `N` — jumlah anggota grup (termasuk host).
- `D` — jumlah hari = `date(targetDate) − date(startDate) + 1` (TZ host).
- `startDate` = tanggal grup dibuat (hari ke-1).

### 3.A.2 Aturan pembagian

1. **Total slot = N** (satu porsi per anggota).
2. Porsi dihitung dari pembagian rata ayat: setiap anggota mendapat `T / N` ayat (pembulatan berurutan, sisa ayat dibagikan ke porsi-porsi terakhir agar total tepat `T`).
3. Porsi ke-`i` dinyatakan sebagai rentang **global verse index** `[lo_i, hi_i]`, lalu dikonversi ke `surah:ayah` awal & akhir memakai invers `pkg/quran.GlobalVerseIndex`.
4. **Penempatan slot:**
   - Jika `N ≤ D`: satu porsi per hari. Porsi ke-`i` → hari ke-`i`.
   - Jika `N > D`: porsi disebar merata ke `D` hari, sehingga tiap hari memuat `ceil(N/D)` porsi. Jika dalam satu hari ada lebih dari satu porsi, hari itu dipecah menjadi slot jam berurutan dalam jendela **05:00–23:00** (TZ host), lebar slot = `18 jam / jumlah porsi hari itu`. Contoh: 50 anggota & 30 hari → ±2 porsi/hari → 2 slot @ 9 jam per hari.
   - **Slot jam (`timeRange`) murni PERKIRAAN** — hanya untuk memberi urutan tampilan; **bukan** jadwal mengikat. Pemegang bebas membaca kapan saja sepanjang hari itu; tenggat tetap akhir hari giliran (lihat §3.A.3). Klien **wajib** melabelinya sebagai "perkiraan" dan tidak boleh memblokir tombol baca di luar `timeRange`.

### 3.A.3 Tenggat & Relay

- Tenggat sebuah porsi = **23:59:59 pada hari giliran (TZ host)** — berlaku baik mode harian maupun mode slot jam (tidak ada kelonggaran).
- **`timeRange` tidak mengubah tenggat.** Ia perkiraan urutan jam saja; pemegang boleh membaca kapan saja sepanjang hari giliran, lalu porsi harus selesai sebelum tenggat.
- Setelah tenggat lewat → porsi `open_for_relay = true`, **tetapi `assignee_id` TIDAK dilepas**: porsi tetap milik pemegang aslinya (muncul di `mySlots`-nya dengan `isOverdue:true`) sekaligus terbuka untuk diambil anggota lain.
- Porsi yang `open_for_relay` dapat diklaim oleh anggota mana pun; klaim pertama yang menang, dan porsi lewat tenggat terbuka **sampai ada yang men-take** (tak ditenggat ulang). Satu porsi aktif tidak bisa diklaim dua kali (lihat UNIQUE index §8).

### 3.A.4 Rekalkulasi saat komposisi berubah (`BR-GROUP-10`)

- **Anggota baru bergabung (dalam window 7 hari):** sistem merekalkulasi pembagian **hanya untuk ayat yang belum tersentuh**, dengan aturan:
  1. Porsi yang **sudah selesai tidak pernah diubah** (`BR-CORE-2`, `BR-CORE-3`).
  2. **Porsi HARI INI dan sebelumnya tidak disentuh.** Rekalkulasi hanya menyentuh porsi **besok dan seterusnya** (TZ host). Ini melindungi anggota yang sedang membaca hari ini: saat orang baru bergabung, giliran hari ini tidak berpindah tangan dan ayatnya tidak berubah.
  3. Rekalkulasi dimulai dari **ayat pertama porsi belum-selesai paling awal yang jatuh setelah hari ini** (mis. hari ini hari-3 → rekalkulasi mulai ayat awal porsi hari-4).
  4. **Jumlah porsi per hari mengikuti komposisi anggota TERKINI.** Bila jumlah anggota berubah dari saat grup dibuat (mis. dibuat 3 orang → kini 5 orang), grid porsi besok ke atas **dibangun ulang** memakai `portionsPerDay(N, D)` terbaru, sehingga **setiap anggota tetap kebagian porsi tiap hari** (selama `N ≤ 2D`, lihat §3.A.2). Tanpa ini, jumlah porsi harian "membeku" di angka anggota saat start dan anggota baru bisa tak kebagian. Sisa ayat dibagi rata ke porsi masa depan itu ke **anggota terkini** round-robin, mulai dari ayat belum-tersentuh.
  5. **Urutan anggota tidak berubah**; anggota baru mengisi porsi mengikuti rotasi round-robin (termasuk porsi-porsi terakhir menjelang `targetDate`). Bila `N > D`, slot jam menangani kepadatan (lihat §3.A.2 aturan 4).
  6. Anggota baru **tidak wajib mengejar** bagian yang sudah lewat; ia bertanggung jawab hanya atas porsi hasil rekalkulasi.
  7. Bila **tidak ada porsi setelah hari ini** (semua porsi hari ini ke bawah), rekalkulasi tidak mengubah apa pun (no-op).
  8. **Porsi terbuka (`open_for_relay`) yang jatuh besok ke atas diganti** oleh rekalkulasi: porsi itu kembali punya pemegang hasil pembagian rata ke anggota aktif. Ini keputusan produk — porsi terbuka masa depan dianggap "belum dibagi", bukan hak yang menunggu pengambil. (Porsi terbuka **hari ini/lampau** tetap terbuka; ia termasuk porsi yang tidak disentuh oleh butir 2.)
  9. **Porsi `taken` masa depan ikut dibangun ulang.** Porsi **besok ke atas** berstatus `taken` (sudah diambil, belum tentu dibaca) **ikut dibangun ulang** — slot masa depan belum punya bacaan berjalan, jadi mengambilnya kembali tidak merampas apa pun.
     > **Implementasi:** grid massa depan dibangun ulang atomik (`ReplaceFutureSlots`: DELETE porsi belum-selesai setelah hari ini + INSERT grid baru, dalam satu transaksi). Porsi `done` (historis) tidak pernah tersentuh; porsi `scheduled` dan `taken` masa depan dihapus lalu dibangun ulang. Diuji lewat `TestGridRebuild_GrowsDailyPortionsWithMembers`.
- **Beban anggota lama saat rekalkulasi.** Ketika anggota keluar lalu anggota baru bergabung, rekalkulasi **membagi ulang sisa porsi besok+ kepada SELURUH anggota aktif** (termasuk anggota lama). Jadi anggota lama **tidak** mewarisi jatah penuh anggota yang keluar; bebannya turun kembali mendekati **`6236 / jumlah anggota aktif`** untuk porsi besok ke atas. Anggota lama **tidak pernah** mendapat lebih banyak dari porsi adil tersebut, dan porsi hari ini/lampau/`done` miliknya tidak tersentuh. Diuji lewat `TestLeaveThenJoin_BalancesLoadForRemainingMember`.
- **Perubahan komposisi diinformasikan** ke seluruh anggota lewat **tampilan di halaman grup** (badge "jadwal diperbarui") — tanpa push khusus (§5.1).
- **Anggota keluar:** porsi milik anggota keluar yang belum selesai — berstatus `scheduled`, `taken`, **atau** `missed` — **dibuka** (`open_for_relay = true`, `assignee_id` dilepas) sehingga tampil sebagai porsi **terbuka untuk relay**, bukan "tersembunyi". Porsi yang sudah `done` **tidak disentuh** dan tetap tercatat sebagai kontribusi historis orang tersebut (riwayat tidak dihapus, `BR-GROUP-12`). Porsi anggota lain tidak tersentuh.
  > **Implementasi:** `Leave` wajib memanggil `OpenSlotsByAssignee`. Tanpa itu, porsi menggantung tetap terikat pemegang yang sudah bukan anggota, sehingga anggota lain tak bisa mengambil alih (porsi itu seharusnya tampil sebagai `isOpenForRelay:true`). Setelah membuka porsi, `Leave` **mengumumkan porsi yang BARU terbuka** ke seluruh anggota aktif lewat broadcast `group_relay_opened` (`internal/group/usecase/notify.go::notifyRelayOpened`, best-effort). Ini penting karena job tick `scanRelayOpened` hanya memindai porsi **lewat tenggat** (`scheduled_date < hari ini`), sehingga porsi masa depan yang dibuka karena anggota keluar **tidak akan pernah** tersentuh job — tanpa notifikasi inline, porsi itu terbuka diam-diam. Hanya porsi yang bertransisi ke terbuka pada operasi ini yang diumumkan (selisih himpunan terbuka sebelum/sesudah). `RegenerateRelay` memakai jalur yang sama (defensif: regenerate umumnya justru _menutup_ porsi terbuka). Diuji lewat `TestNotifyRelayOpenedOnLeave` dan `TestNotifyRelayOpenedNoopWhenNothingOpens`.
- **Regenerate manual oleh host (`BR-GROUP-10b`).** Rekalkulasi di atas hanya **terpicu otomatis** saat anggota **bertambah** (join/accept). Saat anggota **berkurang** (keluar/`left`), grid papan masa depan **tidak** ikut menyusut: porsi milik anggota keluar dibuka (`open_for_relay`), tetapi jumlah porsi per hari tetap angka lama, sehingga tersisa porsi "terbuka menggantung" selama-lamanya. Host dapat memicu rekalkulasi secara **manual** lewat `POST /groups/{groupId}/relay-slots/regenerate` untuk membangun ulang grid **besok ke atas** dengan komposisi anggota **aktif terkini** — porsi terbuka masa depan ikut terisi kembali oleh anggota aktif, dan jumlah porsi/hari menyesuaikan (mis. 5 anggota → 2 keluar → grid besok+ jadi 3 porsi/hari, tanpa porsi terbuka di masa depan). Ruang lingkup dan penjagaan **identik** dengan butir 1–9 di atas: porsi hari ini & lampau tidak disentuh, porsi `done` tidak disentuh, dan porsi `taken` besok+ **ikut dibangun ulang** (slot masa depan belum punya bacaan berjalan). Berbeda dari butir 8 (yang hanya mengganti porsi terbuka), regenerate manual **selalu** membangun ulang grid besok+ (tidak ada fast-path "jumlah slot sama") agar komposisi anggota terkini benar-benar diterapkan. Diuji lewat `TestRegenerateRelay_ShrinksGridToActiveMembers`.
- **Anggota keluar bergabung kembali (rejoin via kode).** Baris keanggotaan `(group_id, user_id)` bersifat **UNIK** dan **tetap ada** meski `membership_status='left'`. Karena itu join **wajib** memakai `switch` status, bukan INSERT buta:
  1. `pending` → `AcceptPendingTx` (angkat undangan jadi aktif);
  2. `left` → `ReactivateLeftTx` (**reaktivasi baris yang sama**, `left_at` dikosongkan);
  3. `active` → idempoten, tidak menyisipkan baris kedua (dan tertangkap lebih dulu oleh pre-check "satu grup aktif");
  4. tidak ada baris → `CreateMember` (anggota baru).
     > **Bug yang pernah terjadi:** join buta-INSERT untuk pengguna `left` → melanggar `UNIQUE(group_id, user_id)` (SQLSTATE 23505) → **500**. Diuji lewat `TestJoin_LeftMemberRejoinsWithoutDuplicate`. Reaktivasi pada grup berjalan **memicu rekalkulasi** (butir 1–8 di atas).
- **Window join tertutup:** dihitung sejak `startDate` sampai `startDate + 7 hari` (TZ host). Setelah itu undangan ditutup permanen dan **komposisi terkunci** sampai khatam selesai — tidak ada rekalkulasi lagi (§5.2).
- **Grup selesai/arsip tidak menerima anggota baru:** join (lewat kode undangan) dan terima undangan pending pada grup berstatus `completed` atau `archived` ditolak dengan `INVITE_CLOSED`. Kelompoknya sudah menuntaskan bacaannya, jadi anggota baru tak punya porsi untuk dikerjakan. Karena undangan biasanya sudah kedaluwarsa (7 hari) sebelum grup selesai, efek praktisnya kecil — tetapi tanpa penjagaan ini undangan yang belum kedaluwarsa masih bisa menyusupkan anggota ke grup yang sudah tuntas. Diuji lewat `TestJoin_RejectsCompletedGroup` dan `TestAcceptInvitation_RejectsCompletedGroup`.
- **Perubahan `targetDate`:** hanya menyentuh hari ini ke depan (semangat `BR-CORE-3`); jadwal lampau tidak diubah. Hanya **host** yang berwenang mengubah `targetDate`.

### 3.A.5 Contoh (sesuai ilustrasi pengguna)

Grup 50 anggota, `targetDate` = 30 hari kemudian:

```
Hari 1  ⏤ 05:00–07:00  User A : Al-Fatihah 1 → Al-Baqarah 20
          07:00–09:00  User B : Al-Baqarah 21 → ...
Hari 2  ⏤ 05:00–07:00  User C : ...
          ...
Hari 30 ⏤ ...          ...    : An-Nas 6  (khatam)
```

- Setiap porsi adalah rentang ayat utuh, tanpa memotong tengah ayat.
- Label jam (`timeRange`) hanya **perkiraan** agar giliran teratur; User A tetap boleh membaca kapan saja di Hari 1.
- Jika User A tidak selesai sampai 23:59 Hari 1 → porsinya dibuka, anggota lain boleh ambil alih.

---

## 3.B Mode Khatam Bersama — Algoritma Pembagian

> **DITUNDA.** Algoritma Mode Khatam Bersama (target harian bersama, `group_daily_goals`, hitungan agregat "M dari N") **belum dicakup** dokumen ini karena UI mobile-nya belum disusun ulang. Lihat §11 untuk cakupan dan alasan penundaan.

---

## 4. Model Hak Akses & Paket

| Peran                                            | Free                                  | Qurafy Pro                                    | Penegakan                                      |
| ------------------------------------------------ | ------------------------------------- | --------------------------------------------- | ---------------------------------------------- |
| **Host (buat & kelola grup)**                    | Boleh, **1 grup**, maks **5 anggota** | Boleh, **beberapa grup**, maks **50 anggota** | `BR-GROUP-7`; cek kuota host via entitlement   |
| **Join sebagai anggota**                         | Gratis, tanpa batas grup              | Gratis, tanpa batas grup                      | `BR-GROUP-6`; atomik cap sesuai kapasitas grup |
| **Lihat kemajuan kolektif**                      | Ya                                    | Ya                                            | `BR-GROUP-1`                                   |
| **Lihat kemajuan anggota lain**                  | Hanya bila anggota itu consent        | Hanya bila anggota itu consent                | `BR-GROUP-1`                                   |
| **Lihat kemajuan seluruh anggota (khusus host)** | **Ya, tanpa consent**                 | **Ya, tanpa consent**                         | `BR-GROUP-1` (pengecualian host)               |

> **Catatan perubahan dari dokumen lama:** dokumen sebelumnya (`subscription-feature-spec.md` §2 & §4.4, roadmap lama) menyatakan _host wajib Pro tanpa kecuali_. Sesuai `BR-GROUP-7` yang otoritatif, **Free kini boleh menjadi host** dengan batas kecil (1 grup, ≤5 anggota). Batas ini berlaku **sama untuk kedua mode** — pilihan mode tidak dipagari tier.

> **Satu grup aktif per pengguna (host boleh banyak grup).** Yang dibatasi "satu" adalah **keanggotaan yang diikuti**, bukan hosting. Host Pro boleh **mengelola beberapa grup**, tetapi ia hanya **mengikuti satu grup aktif** pada satu waktu — grup yang muncul di `GET /groups/me`. Grup lain yang ia kelola muncul di `GET /groups/history` (dengan `isHost:true`). Ditegakkan partial unique index `uq_group_members_one_active` **pada keanggotaan aktif**; hosting dihitung terpisah dari kuota host (`BR-GROUP-7`).

### 4.1 Turun paket (downgrade Pro → Free) — grandfather

Tunduk semangat `MR-11`/`MR-12` (**langganan berakhir tidak menghentikan atau menghapus apa pun**). Saat host Pro yang punya >1 grup, atau grup dengan >5 anggota, turun ke Free:

| Keadaan saat downgrade     | Perlakuan                                                                                                                                                                                                                                                                                                     |
| -------------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| **>1 grup dikelola**       | Semua grup **tetap jalan** (grandfather). Host **tidak** bisa membuat grup baru sampai jumlah grup yang dikelola ≤1 (batas Free). Buat grup baru saat masih >1 → `422 GROUP_HOST_LIMIT_EXCEEDED`.                                                                                                             |
| **Grup dengan >5 anggota** | Grup **tetap utuh**; **tidak ada anggota yang dikeluarkan/disisihkan**. Kapasitas efektif grup **dikunci di jumlah anggota saat downgrade** (_high-water mark_) — mis. grup 20 anggota tidak menerima anggota baru sampai jumlahnya turun di bawah 20. Join saat sudah di high-water mark → `409 GROUP_FULL`. |
| **Data & riwayat**         | Tidak ada yang dihapus atau diarsipkan otomatis (`BR-CORE-2`, `BR-GROUP-9`). Grup yang sudah >5 anggota tidak berubah jadi arsip.                                                                                                                                                                             |

> **Ringkas:** downgrade = **membekukan pertumbuhan, bukan memangkas yang sudah ada**. Cek dilakukan saat **aksi penambahan** (buat grup, join), bukan retroaktif. Kapasitas efektif grup = `min(batas paket host terkini, jumlah anggota saat downgrade)` — hanya _cap_ anggota **baru**; anggota lama tidak pernah tersentuh.

**Feature key terkait:** `group_khatam_host` (sudah ada di `internal/subscription/entity/subscription.go`). Feature key ini sekarang bermakna **"memperluas host ke Pro"** (≤50 + multi-grup), bukan lagi gerbang mutlak host.

---

## 5. Privasi, Notifikasi, Keanggotaan & Rencana Pribadi

Aturan mengikat lintas bagian ini: `BR-GROUP-1` … `BR-GROUP-14`, `BR-NOTIF-1`, `BR-NOTIF-8`, `BR-NOTIF-9`, `BR-NOTIF-14`, `MR-21`.

### 5.0 Prinsip Privasi & Zero-Ranking

Mengikat (`BR-GROUP-1`, `BR-GROUP-3`, `BR-GROUP-5`, `MR-21`):

1. **Terlihat secara bawaan — antar-anggota.** Kemajuan anggota **terlihat** ke anggota lain secara bawaan; anggota yang ingin menyembunyikannya memakai Setelan Privasi **setelah bergabung** (`hasConsent` → `false`). Snapshot grup menampilkan anggota yang disembunyikan sebagai "tersembunyi/anonim". **Pengecualian host:** host melihat kemajuan **seluruh** anggota tanpa peduli consent — angka, bacaan, dan nama pemegang porsi. Flag `hasConsent` tetap dilaporkan apa adanya; yang dibuka host adalah datanya, bukan flag consentnya.
2. **Yang boleh tampil:**
   - **Umum:** persentase kemajuan kolektif, jumlah ayat tersisa, hitungan hari menuju `targetDate`, dan **"bila consent diberikan"** status orang tersebut.
   - **Mode Estafet:** status porsi (`belum / giliran hari ini / selesai / dibuka untuk relay`).
   - **Mode Khatam Bersama (ditunda — §11):** hitungan agregat "M dari N anggota" — **tanpa** menyebut siapa yang belum (`BR-GROUP-3`).
3. **Dilarang keras:** leaderboard, daftar anggota paling lambat, perbandingan kecepatan antaranggota, notifikasi yang menyoroti anggota tertinggal.
4. **Konten pribadi tidak dibagikan** — catatan tadabbur, refleksi, pause reason tidak pernah muncul di tampilan grup (`BR-GROUP-5`).
5. **Anggota baru melihat bagian tersisa**, bukan bagian yang sudah selesai (`BR-GROUP-10`).

**Bukti wajib (DoD):** unit test yang membuktikan API grup tidak membocorkan teks refleksi/catatan dan tidak ada query yang menghasilkan urutan/peringkat anggota (`BR-GROUP-3`).

### 5.1 Notifikasi Kelompok (`BR-NOTIF-1`, `BR-NOTIF-14`)

Kegiatan kelompok memakai **kategori pemberitahuan `kelompok`** (kategori ke-5, lihat `business-rules.md` §7). Kategori ini berdiri sendiri agar pengguna dapat mematikannya tanpa mematikan pengingat bacaan pribadinya.

**Jenis notifikasi & penerima:**

| Kejadian                        | Penerima                                                                        | Push              | Catatan                                                                          |
| ------------------------------- | ------------------------------------------------------------------------------- | ----------------- | -------------------------------------------------------------------------------- |
| Giliran hari ini (Mode Estafet) | Anggota yang giliran hari ini                                                   | Ya (dapat diatur) | Pakai **jam kirim pengingat** pengguna (bukan jam baru)                          |
| Porsi dibuka untuk relay        | **Semua** anggota                                                               | Ya (dapat diatur) | Broadcast tanpa menyebut siapa yang bolos (`BR-GROUP-3`)                         |
| Anggota baru bergabung          | Host + anggota lain (join by code **atau** accept saat grup **sudah berjalan**) | Ya (dapat diatur) | Teks netral, tanpa angka                                                         |
| Undangan diterima               | **Host saja** (join by code **atau** accept saat grup **belum mulai**)          | Ya (dapat diatur) | Group belum jalan → belum ada porsi, jadi wordingnya beda (tidak menyebut porsi) |
| Kelompok selesai                | Semua anggota                                                                   | Ya (dapat diatur) | Nada pencapaian, tanpa perbandingan                                              |
| Perubahan porsi (rekalkulasi)   | Semua anggota                                                                   | **Tidak**         | Cukup badge/tampilan di **halaman grup**                                         |

**Aturan mengikat:**

- Semua push tunduk **jam tenang** (`BR-NOTIF-9`) dan **kuota kelompok tersendiri** (max 10/hari, `BR-NOTIF-14`); yang tertahan tetap tercatat di daftar.
- **Dapat diatur lewat satu sakelar kategori `groupEnabled`** (menyala bawaan; tersedia untuk **semua tier**, konsisten `BR-GROUP-6`). Sakelar ini mematikan/menyalakan seluruh kategori `kelompok` sekaligus — bukan per jenis event (menyusul bila metrik menuntut).
- **Tidak pernah** menyoroti anggota tertinggal, menyebut siapa yang belum membaca, atau menampilkan peringkat (`BR-GROUP-3`).
- Nama grup adalah teks bebas milik pengguna; notifikasi yang dikirim ke anggota lain **tidak** boleh memuat data pribadi selain yang sudah disepakati (`BR-NOTIF-4`, `BR-GROUP-5`).

> **Dampak ke kontrak preferensi (`api-contract.md` §5.5/§5.6 — diperbarui saat implementasi):** `GET`/`PATCH /api/v1/notifications/preferences` perlu memuat **`groupEnabled`** (boolean, bawaan `true`) yang menyalakan/mematikan seluruh kategori `kelompok`. Bentuk field final dicatat di sini lalu dipindahkan ke kontrak pusat saat implementasi Tahap 1. Penambahan ini menyertai perubahan `BR-NOTIF-1` (5 kategori).

### 5.2 Accept Invitation & Window Join (`BR-GROUP-6`, `BR-GROUP-10`)

- **Join langsung masuk.** Membuka kode undangan yang sah langsung menjadikan pengguna anggota; **tidak ada persetujuan host**. Keamanan dijaga cap atomik `FOR UPDATE` (`GROUP_FULL`).
- **Kode multi-pakai.** Satu kode dapat dipakai beberapa orang, hingga:
  - host menekan **"Stop undangan"** (`isClosed`), atau
  - **`startDate` + 7 hari** terlampaui.
- **Window join = 7 hari pertama sejak kelompok mulai** (`startDate` → `startDate + 7 hari`, TZ host). Setelah itu:
  - undangan **ditutup permanen** (`POST /groups/{id}/invite/reopen` pun ditolak `INVITE_WINDOW_EXPIRED`),
  - **komposisi kelompok terkunci** sampai khatam selesai.
    > **Perhitungan per HARI, bukan per jam.** Batas window dibandingkan pada **tanggal lokal host** (konvensi `DateOnly`), bukan pada instan `startDate + 7 hari`. Hari ke-7 dihitung penuh: selama tanggal lokal host masih ≤ `startDate + 7 hari`, join masih diterima; penolakan mulai hari ke-8. `validUntil` pada payload undangan **diturunkan dari rumus yang sama** (`joinWindowEndDay`) sebagai **akhir hari** (23:59:59 TZ host) — jadi yang ditampilkan benar-benar sama dengan yang ditegakkan. Pernah terjadi bug: `validUntil` memakai jam `startDate`, sehingga tampak sudah kedaluwarsa padahal join masih menerima sepanjang hari itu. Dikunci `TestInviteWindowEnd_MatchesJoinExpiry`.
- **Stop undangan ≠ grup berhenti.** `POST /groups/{id}/invite/close` hanya menutup penerimaan anggota; **jangan** ubah `isStarted`.
- **V1: host hanya mengelola undangan.** Kemampuan mengeluarkan anggota (kick) **ditunda** ke fase berikutnya.
- **Host keluar:** kepemilikan dialihkan ke anggota tertua (`joined_at` paling awal); kelompok tinggal 0 anggota → arsip.

### 5.3 Perlakuan Rencana Pribadi saat Bergabung (`BR-GROUP-4`, `BR-GROUP-8`, `BR-GROUP-12`, `BR-GROUP-13`)

- Saat pengguna yang punya **KhatamPlan pribadi aktif** bergabung (atau membuat) kelompok, ia **memilih**:
  1. **Jeda** rencana pribadinya, atau
  2. **Tetap jalan**.
     Keputusan ini **milik anggota**, bukan kelompok (menegaskan `BR-GROUP-4`). Kelompok tidak pernah memaksa menjeda/membatalkan.
- **Jeda yang dipilih dihitung sebagai jeda biasa** dan tunduk pada kuota paket (`BR-PAUSE`), sehingga bukan celah jeda tak terbatas. Panjang jeda = sampai `targetDate` rencana pribadi, **dijepit ke batas panjang paket** (Free: 5 hari; Pro unmetered). Karena join memilih tanggalnya sendiri, pemakai Free dengan target jauh akan dijeda 5 hari saja. Di aplikasi mobile ditampilkan **info wording** yang menjelaskan hal ini sebelum pengguna memilih (memakai sisa slot kuota + panjang jeda).
- **Isolasi data total (`BR-GROUP-12`).** Bila pengguna memilih "tetap jalan":
  - Satu sesi baca boleh dicatat **sekali** dengan **penanda tujuan terpisah** (grup vs pribadi) — lihat catatan penanda tujuan sesi di §8.
  - Kemajuan bertujuan grup **tidak pernah** masuk ke statistik pribadi, dan sebaliknya.
  - **Keluar/dikeluarkan dari kelompok:** riwayat sesi bertujuan kelompok **tetap tersimpan** sebagai kontribusi historis kelompok (nama tetap tercatat), tetapi **tidak** ikut dihitung pada kemajuan pribadi pengguna tersebut (`BR-CORE-2`, `BR-GROUP-9`).
  - `GET /analytics` pribadi **mengecualikan** sesi bertag tujuan grup dari **seluruh statistik/agregat** (summary, weekly/monthly bars, streak, comparison).
  - **Pengecualian terbatas — daftar `recentSessions`.** Sejak revisi ini, array `recentSessions` di `GET /analytics` **memuat juga** sesi grup (ditandai `scope: "group"`) agar pengguna bisa melihat riwayat bacaan bareng di tempat yang sama. Sesi grup di sini bersifat **read-only history**: ia **tidak** menambah durasi/halaman/ayat, **tidak** mengubah streak, dan **tidak** masuk `summary`/`weeklyOverview`/`monthlyOverview`/`comparison`. Isolasi angka tetap utuh; yang dibuka hanya tampilan riwayat. Sesi grup punya `planId`/`scheduleId`/`dayNumber` NULL (placeholder `title: "Khatam Bareng"`), karena tidak terikat ke `plan_schedules`.

---

## 6. Kontrak API (Wire Shape Lengkap)

Prefix: `/api/v1/khatam/groups`. Semua endpoint butuh Auth (Security Headers + Bearer Token) + header `X-Timezone` (lihat `api-contract.md` §0). Envelope response = `{"code","message","data"}` (`camelCase`). Wire shape di bagian ini **otoritatif**; salinannya untuk klien mobile ada di `docs/core/api-contract.md` §3.20 (source of truth kontrak bersama), dengan §9 memuat daftar path ringkas.

| Method   | Path                                          | Deskripsi                                                                                                                                                                                                        | Gating                                          |
| -------- | --------------------------------------------- | ---------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- | ----------------------------------------------- |
| `GET`    | `/groups/me`                                  | Grup tunggal yang diikuti pemanggil, atau `null`                                                                                                                                                                 | Bearer                                          |
| `POST`   | `/groups`                                     | Buat grup (pembuat otomatis host & anggota ke-1). Mode `estafet` saja di v1                                                                                                                                      | Free ≤1 grup & ≤5 anggota; Pro ≤50 & multi-grup |
| `GET`    | `/groups/{groupId}`                           | Detail: `group` (dengan `members` penuh) + potongan `relaySlots` + `openRelayCount`                                                                                                                              | Hanya anggota grup                              |
| `GET`    | `/groups/{groupId}/relay-slots`               | Papan giliran penuh, **berpaginasi**                                                                                                                                                                             | Anggota; tanpa identitas tanpa consent          |
| `POST`   | `/groups/{groupId}/start`                     | Mulai grup dari ruang tunggu (`isStarted:true`). Host saja. Body opsional `{force}`: bila ada anggota belum ACC → `409 GROUP_MEMBERS_PENDING`; `force:true` menjatuhkan (hapus permanen) yang pending lalu start | Host                                            |
| `POST`   | `/groups/{groupId}/relay-slots/{slotId}/take` | Ambil porsi terbuka → langsung milik pemanggil. **Atomik**                                                                                                                                                       | Anggota; porsi harus `isOpenForRelay`           |
| `GET`    | `/groups/{groupId}/invite`                    | Info undangan (kode + tautan + status)                                                                                                                                                                           | Host                                            |
| `POST`   | `/groups/{groupId}/invite/close`              | Stop undangan (grup tetap jalan)                                                                                                                                                                                 | Host                                            |
| `POST`   | `/groups/{groupId}/invite/reopen`             | Buka undangan lagi                                                                                                                                                                                               | Host                                            |
| `POST`   | `/groups/join`                                | Gabung via kode/tautan                                                                                                                                                                                           | Gratis semua tier; atomik cap                   |
| `PATCH`  | `/groups/{groupId}`                           | Ubah nama & `targetDate` (mode terkunci)                                                                                                                                                                         | Host                                            |
| `PUT`    | `/groups/{groupId}/privacy`                   | Consent visibilitas progres pemanggil                                                                                                                                                                            | Anggota (diri sendiri)                          |
| `DELETE` | `/groups/{groupId}/membership`                | Keluar grup                                                                                                                                                                                                      | Anggota                                         |
| `DELETE` | `/groups/{groupId}?confirm=true`              | **Hapus grup permanen** (hard delete): anggota keluar otomatis, semua porsi & undangan terhapus                                                                                                                  | Host; wajib `confirm=true`                      |
| `POST`   | `/groups/{groupId}/restore`                   | Pulihkan grup terarsip (`isArchived:true` → `false`)                                                                                                                                                             | Anggota; grup harus arsip                       |
| `GET`    | `/groups/user-search`                         | Cari pengguna untuk undang manual di Buat Grup                                                                                                                                                                   | Bearer                                          |
| `GET`    | `/groups/invitations`                         | Daftar undangan pending pemanggil (belum diterima/ditolak/kedaluwarsa)                                                                                                                                           | Bearer                                          |
| `POST`   | `/groups/{groupId}/invitations/accept`        | Terima undangan pending → jadi anggota aktif (kapasitas dicek ulang)                                                                                                                                             | Bearer (penerima undangan)                      |
| `POST`   | `/groups/{groupId}/invitations/reject`        | Tolak undangan pending                                                                                                                                                                                           | Bearer (penerima undangan)                      |
| `GET`    | `/groups/{groupId}/analytics`                 | Analitik grup (read-only)                                                                                                                                                                                        | Anggota                                         |
| `GET`    | `/groups/history`                             | Riwayat grup yang pernah diikuti (selain grup aktif)                                                                                                                                                             | Bearer                                          |
| `GET`    | `/groups/history/{groupId}`                   | Detail riwayat grup (read-only)                                                                                                                                                                                  | Bearer (peserta grup itu)                       |

> **Catatan reservasi path:** literal `me`, `history`, `join`, `user-search`, `invitations` didaftarkan **sebelum** `/{groupId}` agar chi tidak salah mencocokkannya sebagai ID grup.

### 6.0 Model data (kamus field)

#### 6.0.1 `Group`

| Field                       | Tipe                   | Nullable           | Catatan                                                                                                                                                                                                                                                                                                      |
| --------------------------- | ---------------------- | ------------------ | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------ |
| `id`                        | string                 | tidak              | ID grup.                                                                                                                                                                                                                                                                                                     |
| `name`                      | string                 | tidak              | Muncul di notifikasi & layar kunci. Tak boleh kosong.                                                                                                                                                                                                                                                        |
| `mode`                      | string                 | tidak              | Terkunci setelah dibuat. **Sementara hanya `"estafet"`**.                                                                                                                                                                                                                                                    |
| `targetDate`                | string (ISO-8601 date) | tidak              | Tanggal target. Sisa hari dihitung klien.                                                                                                                                                                                                                                                                    |
| `readingRangeStart`         | `VersePosition`        | tidak              | Titik **mulai** bacaan grup; sisa ayat sampai 114:6 yang dibagi ke porsi. `1:1` = seluruh mushaf.                                                                                                                                                                                                            |
| `memberCount`               | int                    | tidak              | Jumlah anggota **AKTIF** (angka, bukan panjang array). **Undangan `pending` tidak dihitung** (§6.17).                                                                                                                                                                                                        |
| `collectiveProgressPercent` | int (0–100)            | tidak              | Progres kolektif. **Bukan** angka pribadi.                                                                                                                                                                                                                                                                   |
| `status`                    | string                 | tidak              | Status siklus hidup: `"active"` \| `"completed"` \| `"archived"`.                                                                                                                                                                                                                                            |
| `isArchived`                | bool                   | tidak              | `true` = grup kosong setelah seluruh anggotanya keluar. Default `false`.                                                                                                                                                                                                                                     |
| `isHost`                    | bool                   | tidak              | Apakah pemanggil host grup ini.                                                                                                                                                                                                                                                                              |
| `isStarted`                 | bool                   | tidak              | `false` = masih ruang tunggu (lobby). Porsi/progres belum jalan.                                                                                                                                                                                                                                             |
| `members`                   | array `GroupMember`    | tidak (boleh `[]`) | Daftar anggota **+ undangan pending** (`membershipStatus:"pending"`, §6.17). **Penuh** di `/me`, Detail, History detail; **cuplikan (maks 5)** di kartu ringkas `GroupArchiveSummary` (§6.15). Pakai `memberCount` untuk total — panjang array bisa lebih pendek. Tidak ada field `previewMembers` terpisah. |

#### 6.0.2 `GroupMember`

| Field              | Tipe        | Nullable | Catatan                                                                                                                                                                                  |
| ------------------ | ----------- | -------- | ---------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `id`               | string      | tidak    | ID pengguna.                                                                                                                                                                             |
| `name`             | string      | tidak    | Nama tampil.                                                                                                                                                                             |
| `image`            | string      | **ya**   | URL foto profil (mis. foto akun Google). `null` bila pengguna belum punya foto → klien menampilkan avatar inisial. Dipakai klien untuk avatar di roster.                                 |
| `isHost`           | bool        | tidak    | Host grup.                                                                                                                                                                               |
| `isMe`             | bool        | tidak    | Anggota ini adalah pemanggil. Klien memakai ini untuk mengenali "giliranmu".                                                                                                             |
| `membershipStatus` | string      | tidak    | `"active"` (anggota penuh) \| `"pending"` (diundang, belum Terima, §6.17). Pending tampil di roster host, tanpa progres, tidak dihitung `memberCount`.                                   |
| `hasConsent`       | bool        | tidak    | Visibilitas progres ke anggota lain. **Bawaan `true` (terlihat)**; anggota dapat menyembunyikannya lewat Setelan Privasi setelah bergabung. Dilaporkan **apa adanya**, termasuk ke host. |
| `progressPercent`  | int (0–100) | **ya**   | **Bermakna bila `hasConsent` `true` ATAU pemanggil host** dan anggota `active`. Bila `false` **dan bukan host**, atau anggota `pending`, kirim `null` — **jangan kirim `0`**.            |

> **Aturan host:** pemanggil yang merupakan host grup selalu menerima `progressPercent` seluruh anggota, walau `hasConsent` anggota itu `false`. `hasConsent` tetap `false` (apa adanya) — klien host boleh menampilkan angka tanpa label "tersembunyi".
>
> **Aturan non-host:** klien memaksa `visibleProgress = (hasConsent || isMe) ? progressPercent : null`. UI menampilkan `"Tersembunyi"` saat `null`. Baris `isMe:true` **tak pernah** `null` untuk dirinya sendiri — server sudah memastikan anggota selalu menerima progresnya sendiri, apa pun pilihan privasinya.
>
> **Definisi `progressPercent`:** porsi `done` ÷ total porsi yang sedang/pernah dipegang anggota (dibulatkan ke bawah) — **sama** dengan `portionsDone`/`portionsTaken` di analitik, sehingga roster dan analytics konsisten. Anggota yang belum pernah memegang porsi → `null` (bukan `0`).

#### 6.0.3 `RelaySlot` (mode Estafet)

| Field            | Tipe                                                 | Nullable | Catatan                                                                                                                                                                                                                                                                            |
| ---------------- | ---------------------------------------------------- | -------- | ---------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `id`             | string                                               | tidak    |                                                                                                                                                                                                                                                                                    |
| `dayNumber`      | int                                                  | tidak    | Nomor hari (mis. 2).                                                                                                                                                                                                                                                               |
| `date`           | string (ISO-8601 date)                               | tidak    | Tanggal porsi.                                                                                                                                                                                                                                                                     |
| `timeRange`      | string                                               | tidak    | **Perkiraan** rentang jam giliran, mis. `"05:00 – 14:00"`. **Bukan** jadwal mengikat — pemegang bebas membaca kapan saja sepanjang `date`. Deadline = sebelum `23:59:59` pada `date` (§3.A.3).                                                                                     |
| `verseRange`     | string                                               | tidak    | Label siap tampil, mis. `"Al-Baqarah 21 – 141"`.                                                                                                                                                                                                                                   |
| `start`          | object `VersePosition`                               | **ya**   | Posisi awal porsi (§6.0.4). `null` bila data terstruktur tak tersedia — kartu jatuh ke `verseRange`.                                                                                                                                                                               |
| `end`            | object `VersePosition`                               | ya       | Posisi akhir porsi. `null` mengikuti aturan `start`.                                                                                                                                                                                                                               |
| `verseCount`     | int                                                  | ya       | Jumlah ayat porsi.                                                                                                                                                                                                                                                                 |
| `status`         | `"scheduled"` \| `"taken"` \| `"done"` \| `"missed"` | tidak    | `scheduled` **termasuk porsi HARI INI yang gilirannya berjalan**; `taken` = sudah diambil/dibaca. **Jangan pakai status untuk "giliranmu"** — pakai `isMe`. `missed` netral.                                                                                                       |
| `member`         | object `RelaySlotMember`                             | **ya**   | Identitas pemegang — **satu-satunya tempat nama pemegang dibawa**: `{ id, name, image }`. Terisi begitu porsi punya pemegang, untuk **siapa pun** (host maupun anggota biasa); `null` **hanya** saat porsi belum dipegang. Papan giliran tidak menegakkan consent privasi progres. |
| `isMe`           | bool                                                 | tidak    | **`true` bila porsi ini milik pemanggil.** **Klien pakai `isMe` untuk "giliranmu"**, bukan `status`. Default `false`.                                                                                                                                                              |
| `isOpenForRelay` | bool                                                 | tidak    | Porsi boleh diambil siapa saja (termasuk porsi **lewat tenggat** yang masih memegang pemilik aslinya) → UI menampilkan tombol "Ambil". **Selalu `false`** untuk porsi `done` dan porsi milik pemanggil sendiri (`isMe:true`). Default `false`.                                     |
| `isOverdue`      | bool                                                 | tidak    | Porsi sudah **lewat hari gilirannya** (`date < hari ini`, TZ host) dan belum tuntas. Bisa `true` bersamaan dengan `isMe:true` (porsi lewat tenggat milik pemanggil). Default `false`.                                                                                              |

> **Semantik `status` (⚠️ sumber bug "bacaan hari ini tidak muncul"):** `scheduled` mencakup porsi **hari ini** yang masih menunggu dibaca — porsi milikmu sering berstatus ini **sebelum** kamu menekan "Mulai baca". Klien **wajib memakai `isMe`** untuk menandai "giliranmu"; memakai `status == "taken"` akan menyembunyikan porsi hari ini yang seharusnya tampil.

> Papan **selalu urut waktu** (hari → jam).

**Aturan "Bagian terbuka" (`isOpenForRelay`):** `true` = porsi **boleh diambil siapa pun**. Server yang menetapkan nilainya. Pemicu: (a) porsi **belum ada pemegangnya**, atau (b) porsi **lewat tenggat** (tenggat terlewati) — pada kasus (b) `assignee_id` **tidak** dilepas, pemilik asli tetap melihatnya di `mySlots` (dengan `isOverdue:true`) sambil tetap bisa diambil orang lain. Setelah diambil → `status:"taken"`, `member`=pengambil, `isOpenForRelay:false`, kepemilikan pindah.

Normalisasi `open_for_relay` dilakukan **di DB** untuk porsi `done`: `MarkRelaySlotDone` ikut men-set `open_for_relay = false`, sehingga porsi yang sudah tuntas **tidak pernah** muncul di `?status=open` dan tidak lagi punya tombol "Ambil" (termasuk porsi `missed` yang tadinya open lalu dituntaskan). Di samping itu, read model `buildRelaySlot` tetap menormalkan `isOpenForRelay` ke `false` untuk porsi milik pemanggil sendiri (`isMe:true`) — "membantu diri sendiri" tak masuk akal, dan `TakeRelaySlot` pun menolaknya (`assignee_id IS DISTINCT FROM` pengambil). Kolom `open_for_relay` tetap menjadi sumber kebenaran untuk filter `?status=open` dan klaim atomik `TakeRelaySlot`.

| Keadaan                                   | `member`  | `isOpenForRelay`                                        | `isOverdue` | Yang tampil di UI                                                                                  |
| ----------------------------------------- | --------- | ------------------------------------------------------- | ----------- | -------------------------------------------------------------------------------------------------- |
| **Terbuka tanpa pemegang** (bisa diambil) | `null`    | **`true`**                                              | `false`     | Kartu di zona **"Bagian terbuka"** + tombol **"Ambil"**.                                           |
| **Lewat tenggat, masih ada pemegang**     | identitas | `true` bagi **orang lain**, `false` bagi **pemiliknya** | **`true`**  | Kartu pemilik menandai **"Lewat tenggat"**; anggota lain melihatnya bisa diambil (tombol "Ambil"). |
| **Belum dipegang** (tidak bisa diambil)   | `null`    | `false`                                                 | `false`     | Label `holderLabel` = **"Belum dipegang"**, tanpa tombol ambil.                                    |
| Ada pemegang                              | identitas | `false`                                                 | bisa `true` | Nama pemegang (dari `member.name`); tandai "Lewat tenggat" bila `isOverdue`.                       |

> **Papan giliran tidak menyembunyikan identitas pemegang.** Nama pemegang selalu tampil (host maupun anggota biasa) — gerbang `consent` anggota hanya berlaku di **angka progres** (roster `progressPercent`, Analytics, riwayat sesi). `member == null` selalu berarti "Belum dipegang".

#### 6.0.4 `VersePosition` (posisi surah/ayat)

Dipakai `RelaySlot.start`/`.end` **dan** `MemberReading.start`/`.end`. Tujuannya agar kartu bisa menampilkan nama surah Latin + Arab, halaman, juz, dan jumlah ayat **tanpa parsing** `verseRange`.

| Field             | Tipe   | Nullable | Catatan                                                                |
| ----------------- | ------ | -------- | ---------------------------------------------------------------------- |
| `surah`           | int    | tidak    | Nomor surah (1–114).                                                   |
| `verse`           | int    | tidak    | Nomor ayat dalam surah itu.                                            |
| `surahNameId`     | string | tidak    | Nama surah Latin, mis. `"Al-Baqarah"`.                                 |
| `surahNameArabic` | string | tidak    | Nama surah Arab, mis. `"البقرة"`. Ditampilkan RTL di tepi kanan baris. |
| `juz`             | int    | ya       | Juz yang memuat posisi ini.                                            |
| `page`            | int    | ya       | Halaman mushaf posisi ini.                                             |

> `start.surah != end.surah` menandai rentang **menyeberang surah**; `start.surahNameId`/`end.surahNameId` masing-masing memakai nama surahnya sendiri.

> **Perubahan kontrak (internal BE):** entity Dart lama memakai field datar (`startSurah`, `startVerse`, …). Wire shape **wajib** memakai objek `start`/`end`. Backend mengonversi dari kolom DB (`start_surah`, `start_ayah`, …) ke `VersePosition` + `surahNameId`/`surahNameArabic` (lookup `pkg/quran`).

#### 6.0.5 `GroupAnalytics`

Sumber tunggal halaman **Analitik grup**.

| Field                   | Tipe                       | Nullable           | Catatan                                                                    |
| ----------------------- | -------------------------- | ------------------ | -------------------------------------------------------------------------- |
| `progress`              | array `ProgressPoint`      | tidak (boleh `[]`) | Seri progres **kolektif** harian, urut menaik. Mis. 14–30 titik terakhir.  |
| `slots`                 | `SlotBreakdown`            | tidak              | Sebaran status porsi saat ini.                                             |
| `contributions`         | array `MemberContribution` | tidak (boleh `[]`) | Kontribusi tiap anggota — **tanpa urutan berarti** (bukan peringkat).      |
| `memberDetails`         | array `MemberDetail`       | tidak (boleh `[]`) | Rincian "siapa membaca apa" per anggota. Urut roster, **bukan** peringkat. |
| `currentStreak`         | int                        | tidak              | Rentetan hari ini berturut-turut ada ≥1 porsi tuntas.                      |
| `longestStreak`         | int                        | tidak              | Rentetan terpanjang sepanjang riwayat grup.                                |
| `averagePortionsPerDay` | number (1 desimal)         | tidak              | Rata-rata porsi tuntas per hari. `0` bila belum ada hari berjalan.         |
| `rangeStart`            | string (ISO-8601 date)     | tidak              | Awal rentang yang dicakup `progress` (dipakai label hero).                 |
| `rangeEnd`              | string (ISO-8601 date)     | tidak              | Akhir rentang `progress`.                                                  |

- `SlotBreakdown`: `done`, `taken`, `scheduled`, `missed` (netral), `open` — semua int; total = jumlah kelimanya. `open` = porsi `open_for_relay` (belum dipegang **atau** lewat tenggat yang masih memegang pemiliknya), jadi bisa tumpang tindih dengan `missed`/`taken`.
- `ProgressPoint`: `{ date, percent }`.
- `MemberContribution`: `{ member: GroupMember, portionsDone, portionsTaken }`.
- `MemberDetail`: `{ member, readings: MemberReading[], portionsDone, portionsTaken, versesRead }`.
- `MemberReading`: `{ id, verseRange, start: VersePosition|null, end: VersePosition|null, verseCount: int|null, status: done|taken|scheduled|missed|open, date, timeRange }`.

**Field turunan (jangan dikirim backend, dihitung klien):** `latestPercent`, `deltaPercent`, `totalVersesRead`, `surahsTouched`, `daysRemaining`, `visibleProgress`, `holderLabel`, `initials`.

**Aturan consent di analytics:** bagi **anggota biasa**, anggota `hasConsent:false` **wajib** membawa `readings: []` + seluruh angka `0`/`null`, dan bacaan mereka **tidak** boleh muncul di `memberDetails`. **Pengecualian host:** host melihat `readings`, `portionsDone`, `portionsTaken`, `versesRead`, dan `progressPercent` **seluruh** anggota apa adanya (tanpa nol paksa); `hasConsent` tetap `false` bila anggota belum consent. **Pengecualian diri sendiri:** anggota yang menyembunyikan progresnya **tetap** melihat `readings` + angka miliknya sendiri apa adanya di `memberDetails`/`contributions` — consent-nya hanya menyembunyikan dirinya dari **pandangan orang lain**. Gerbang consent ini berlaku di **angka progres**; papan giliran (`relaySlots`/`relay-slots`) **tidak** bergerbang consent dan selalu menampilkan nama pemegang.

#### 6.0.6 `GroupArchiveSummary` (riwayat)

| Field           | Tipe    | Nullable | Catatan                                                                                                                                                     |
| --------------- | ------- | -------- | ----------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `group`         | `Group` | tidak    | Bentuk sama seperti §6.0.1. Di kartu ringkas ini `group.members` hanya **cuplikan (maks 5)** untuk tumpukan avatar — pakai `group.memberCount` untuk total. |
| `status`        | string  | tidak    | `"active"` \| `"completed"` \| `"left"` \| `"archived"`.                                                                                                    |
| `portionsDone`  | int     | tidak    | Porsi tuntas saat grup berakhir.                                                                                                                            |
| `portionsTotal` | int     | tidak    | Total porsi grup. Klien menandai "tuntas penuh" bila `portionsDone >= portionsTotal`.                                                                       |
| `memberCount`   | int     | tidak    | Jumlah anggota yang pernah ikut.                                                                                                                            |

> `status` bukan penilaian: `"left"` = pemanggil keluar sebelum tuntas; `"archived"` = grup kosong setelah seluruh anggotanya keluar. Tak ada urutan "rajin/malas" yang dikirim (`BR-GROUP-3`).

#### 6.0.7 Label status riwayat → UI

| Nilai       | Label UI     | Arti                                           |
| ----------- | ------------ | ---------------------------------------------- |
| `active`    | "Aktif"      | Masih diikuti — pengguna belum keluar/tuntas.  |
| `completed` | "Tuntas"     | Khatam tuntas.                                 |
| `left`      | "Keluar"     | Pengguna keluar sebelum tuntas.                |
| `archived`  | "Diarsipkan" | Grup kosong setelah seluruh anggotanya keluar. |

---

### 6.1 `GET /groups/me` — Grup Milikku

Grup yang diikuti pemanggil saat ini. Karena satu pengguna = satu grup, ini satu objek atau `null`.

**Response `200`:**

```json
{
  "code": "200",
  "message": "success",
  "data": {
    "group": {
      "id": "grp-estafet-1",
      "name": "Khatam Keluarga",
      "mode": "estafet",
      "targetDate": "2026-10-06",
      "memberCount": 5,
      "collectiveProgressPercent": 42,
      "status": "active",
      "isArchived": false,
      "isHost": true,
      "isStarted": true,
      "members": [
        {
          "id": "m-1",
          "name": "Kamu",
          "image": "https://lh3.googleusercontent.com/a/abc",
          "isHost": true,
          "isMe": true,
          "hasConsent": true,
          "progressPercent": 46
        },
        {
          "id": "m-3",
          "name": "Fajar",
          "image": null,
          "isHost": false,
          "isMe": false,
          "hasConsent": true,
          "progressPercent": 30
        }
      ]
    }
  }
}
```

**Belum punya grup:** `{ "code": "200", "message": "success", "data": { "group": null } }`

> Klien memetakan `data.group == null` → keadaan **kosong** (layar pembuka "apa itu Khatam Bareng" + tombol buat/gabung).

---

### 6.2 `POST /groups` — Buat Grup

**Auth:** Bearer. **Host only** (cek entitlement host: Free ≤1 grup, Pro multi-grup — `BR-GROUP-7`).

**Request:**

```json
{
  "name": "Khatam Keluarga",
  "mode": "estafet",
  "startDate": "2026-09-20",
  "targetDate": "2026-10-06",
  "startJuz": 29,
  "timezone": "Asia/Jakarta",
  "inviteUserIds": ["u-aisyah", "u-fajar"],
  "autoJoin": false
}
```

| Field           | Wajib | Catatan                                                                                                                                                                                                                                                    |
| --------------- | ----- | ---------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `name`          | ya    | Tak boleh kosong/kosong-spasi.                                                                                                                                                                                                                             |
| `mode`          | tidak | Bila kosong, server memakai `"estafet"`. Nilai selain `"estafet"` ditolak `GROUP_MODE_UNSUPPORTED` (§11).                                                                                                                                                  |
| `startDate`     | tidak | Jadwal mulai. **Kosong = hari ini** (host memulai kapan saja — grup **tak pernah** auto-start). Tanggal **ke depan** = grup **terkunci** (§6.5) lalu **mulai otomatis** saat tanggal tiba. Harus ≥ hari ini (`GROUP_START_DATE_INVALID`) & < `targetDate`. |
| `targetDate`    | ya    | Harus > hari ini.                                                                                                                                                                                                                                          |
| `startJuz`      | tidak | Titik mulai bacaan dari **juz** (1–29). Sisa mushaf dari awal juz itu sampai 114:6 dibagi ke porsi. Kosongkan bila memakai `startSurah`; mengisi keduanya → `GROUP_RANGE_INVALID`.                                                                         |
| `startSurah`    | tidak | Titik mulai bacaan dari **surah** (ayat 1), maks **An-Naba** (78). Sisa mushaf dari surah itu sampai 114:6 dibagi ke porsi. Kosongkan bila memakai `startJuz`; mengisi keduanya → `GROUP_RANGE_INVALID`. Keduanya kosong = seluruh mushaf.                 |
| `timezone`      | tidak | **IANA name**, mis. `Asia/Jakarta`. Bila kosong, server memakai `Asia/Jakarta`. Bukan-IANA (mis. `"WIB"`, `"GMT+7"`) → `422 GROUP_TIMEZONE_INVALID`. Disimpan permanen sebagai zona grup — kirim zona **rumah** pengguna.                                  |
| `inviteUserIds` | tidak | Pengguna yang diundang saat buat. Nasibnya ditentukan `autoJoin`. Pembuat otomatis jadi host & anggota pertama.                                                                                                                                            |
| `autoJoin`      | tidak | `true` = yang diundang **langsung jadi anggota aktif** (tanpa Terima). `false` (bawaan) = **undangan pending** (§6.17) sampai mereka Terima. Lihat aturan di bawah.                                                                                        |

**Aturan `autoJoin`:**

- **`false` (bawaan):** semua `inviteUserIds` → **pending**. Tidak dihitung `memberCount`, belum dapat porsi, tak memakai slot kapasitas.
- **`true`:** `inviteUserIds` → **aktif** (langsung masuk). Dihitung `memberCount`, dapat porsi, dan memakai slot kapasitas. Dua penjagaan berlaku:
  1. **Kandidat yang sudah aktif di grup lain dilewati total** (tak aktif, tak pending) — satu grup aktif per pengguna (§1). Status di luar kendali host, jadi tidak menggagalkan create; undangan lain tetap diproses. Pencarian pengguna (§6.13) juga sudah tak menawarkan mereka.
  2. **Melebihi kapasitas paket → SELURUH create ditolak `GROUP_FULL`.** Kapasitas = host + yang di-auto-join (Free 5 / Pro 50). Grup **tidak** dibuat — tak ada undangan dipotong diam-diam.

**Response `201`:** `data` = objek `Group` lengkap, dengan `isHost:true`, `isStarted:false`, `members` = pembuat (aktif) + yang di-auto-join (aktif) + yang diundang (pending). Bila `startDate` di masa depan, `isStartLocked:true`.

> Setelah ini UI langsung masuk **ruang tunggu** (lobby): QR/kode undangan + daftar anggota, sampai host menekan Start (§6.3) — atau, bila berjadwal, sampai tanggalnya tiba (mulai otomatis, §6.5).
>
> **Yang diundang pending belum jadi anggota** sampai mereka menerima undangan (§6.17). Mereka tampil di roster host dengan `membershipStatus:"pending"`, tidak dihitung `memberCount`, dan belum dapat porsi.

**Error:** `422 GROUP_NAME_REQUIRED` · `422 GROUP_MODE_UNSUPPORTED` (mode selain `estafet`) · `422 GROUP_START_DATE_INVALID` · `422 GROUP_TARGET_DATE_INVALID` · `422 GROUP_RANGE_INVALID` · `422 GROUP_FULL` (saat `autoJoin:true` melebihi kapasitas) · `422 GROUP_HOST_LIMIT_EXCEEDED` (host Free sudah punya 1 grup).

---

### 6.3 `GET /groups/{groupId}` — Detail Grup (data per layar)

Payload digabung supaya satu panggilan cukup untuk layar Detail.

```json
{
  "code": "200",
  "message": "success",
  "data": {
    "group": {
      "id": "grp-estafet-1",
      "mode": "estafet",
      "isStarted": true,
      "memberCount": 5,
      "...": "...",
      "members": [
        {
          "id": "m-1",
          "name": "Kamu",
          "isHost": true,
          "isMe": true,
          "hasConsent": true,
          "progressPercent": 46
        }
      ]
    },
    "relaySlots": [
      {
        "id": "slot-3",
        "dayNumber": 2,
        "date": "2026-09-13",
        "timeRange": "05:00 – 14:00",
        "verseRange": "Al-Baqarah 41 – 60",
        "start": {
          "page": 5,
          "surah": 2,
          "verse": 41,
          "juz": 1,
          "surahNameId": "Al-Baqarah",
          "surahNameArabic": "البقرة"
        },
        "end": {
          "page": 7,
          "surah": 2,
          "verse": 60,
          "juz": 1,
          "surahNameId": "Al-Baqarah",
          "surahNameArabic": "البقرة"
        },
        "verseCount": 20,
        "status": "taken",
        "member": { "id": "u-1", "name": "Kamu", "image": null },
        "isMe": true,
        "isOpenForRelay": false,
        "isOverdue": false
      }
    ],
    "openRelayCount": 7,
    "canRegenerateRelay": false,
    "mySlots": [
      {
        "id": "slot-1",
        "dayNumber": 1,
        "date": "2026-09-10",
        "timeRange": "05:00 – 14:00",
        "verseRange": "Al-Baqarah 1 – 40",
        "start": {
          "page": 3,
          "surah": 2,
          "verse": 1,
          "juz": 1,
          "surahNameId": "Al-Baqarah",
          "surahNameArabic": "البقرة"
        },
        "end": {
          "page": 5,
          "surah": 2,
          "verse": 40,
          "juz": 1,
          "surahNameId": "Al-Baqarah",
          "surahNameArabic": "البقرة"
        },
        "verseCount": 40,
        "status": "taken",
        "member": { "id": "u-1", "name": "Kamu", "image": null },
        "isMe": true,
        "isOpenForRelay": true,
        "isOverdue": true
      },
      {
        "id": "slot-3",
        "dayNumber": 2,
        "date": "2026-09-13",
        "timeRange": "05:00 – 14:00",
        "verseRange": "Al-Baqarah 41 – 60",
        "start": {
          "page": 5,
          "surah": 2,
          "verse": 41,
          "juz": 1,
          "surahNameId": "Al-Baqarah",
          "surahNameArabic": "البقرة"
        },
        "end": {
          "page": 7,
          "surah": 2,
          "verse": 60,
          "juz": 1,
          "surahNameId": "Al-Baqarah",
          "surahNameArabic": "البقرة"
        },
        "verseCount": 20,
        "status": "taken",
        "member": { "id": "u-1", "name": "Kamu", "image": null },
        "isMe": true,
        "isOpenForRelay": false,
        "isOverdue": false
      }
    ]
  }
}
```

**Tiga sumber porsi di Detail:**

| Field                | Isi                                                                                                                                                                                                                                                                 | Dipakai layar Detail untuk                                                                                   |
| -------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- | ------------------------------------------------------------------------------------------------------------ |
| `relaySlots`         | **Potongan** giliran **orang lain** hari ini + giliran (siapa pun, termasuk pemanggil) di hari berikutnya, urut kronologis (mis. total ~5). Porsi pemanggil hari ini & yang lewat tenggat **tidak** di sini — itu `mySlots`.                                        | Daftar **"Giliran berikutnya" (giliran grup)**.                                                              |
| `mySlots`            | **Array `RelaySlot`** — giliran pemanggil dengan `date <= hari ini` yang **belum tuntas** (termasuk porsi pinjaman lewat tenggat). Porsi `done` **tidak** ikut. Urut tanggal menaik (paling terlambat lebih dulu). `[]` bila tak ada (termasuk saat lobby).         | **Kartu "Giliranku"** — render satu kartu per entri; entri pertama = paling mendesak.                        |
| `openRelayCount`     | Angka porsi terbuka yang **bisa dibantu pemanggil** (mis. `7`) — terbuka, **kecuali** porsi **lampau** yang masih dipegang pemanggil sendiri (sudah ada di `mySlots`). Porsi lampau tanpa pemegang / milik anggota lain tetap dihitung. Bisa berbeda antar anggota. | Badge jumlah di label "Bagian terbuka". Selalu sama dengan `pagination.totalItems` dari §6.4 `?status=open`. |
| `canRegenerateRelay` | bool. `true` hanya bila pemanggil **host**, grup **sudah berjalan**, **dan** ada porsi terbuka di tanggal **> hari ini** (zona host). Selain itu `false` (termasuk semua anggota non-host & lobby).                                                                 | Show/hide tombol **"Susun ulang"** (§6.6b). `true` ⇒ aksi benar-benar menyusun ulang, bukan no-op.           |

> **`mySlots` selalu hadir sebagai array** (tak pernah `null`; `[]` bila kosong). Porsi **mendatang** (`date > hari ini`) **tidak** ikut di sini — porsi pemanggil yang akan datang tetap muncul di `relaySlots`.
>
> **Aturan status `done`:** `mySlots` **tidak pernah** memuat porsi `done` — baik `done` hari ini maupun lampau. `mySlots` adalah "yang masih harus kubaca", bukan riwayat; porsi yang baru dituntaskan **hilang** dari daftar (disengaja). Riwayat porsi tuntas tersedia lewat papan §6.4 (`?status=done`) / analitik (§6.0.5).
>
> **Porsi sendiri tidak pernah dobel.** Giliran pemanggil yang **belum tuntas** dan `date <= hari ini` **hanya** ada di `mySlots`; ia tidak ikut `relaySlots`, jadi kuota potongan (giliran grup) tetap utuh dan tak ada kartu kembar. Porsi pemanggil yang `done` tak muncul di keduanya.
>
> **Porsi lewat tenggat milik pemanggil (`isOverdue:true`).** Ia tetap muncul di `mySlots` pemanggil (paling awal, urut tanggal menaik) **sekaligus** `isOpenForRelay:true` — anggota lain boleh mengambilnya, dan ia juga tampil di papan porsi terbuka (§6.4). Karena `isOverdue` & `isMe` bisa bersamaan, klien memakai `isOverdue` untuk menandai "Lewat tenggat", bukan menganggapnya giliran normal. Bila orang lain men-take, kepemilikan pindah dan porsi hilang dari `mySlots` pemanggil lama.
>
> **Setelah porsi diselamatkan dituntaskan, ia hilang dari `mySlots`.** Porsi lewat tenggat yang kamu ambil (mis. tanggalnya kemarin) tetap bertanggal kemarin saat dituntaskan — take tidak mengubah `scheduled_date`. Begitu `status` jadi `done`, ia keluar dari `mySlots` (aturan "`done` tak pernah ikut"). Yang tersisa di `mySlots` hanya porsi yang **masih harus dibaca**; riwayat porsi tuntas lihat §6.4 (`?status=done`).
>
> **Kenapa porsi lewat tenggat ikut muncul (dan tampil paling awal):** `POST /groups/{groupId}/relay-slots/{slotId}/take` **tidak mengubah** `scheduled_date` porsi. Porsi orang lain yang lewat tenggat (tanggalnya kemarin) yang kamu ambil untuk diselamatkan tetap bertanggal kemarin. Ia sengaja diurutkan **paling awal** di `mySlots` supaya kamu menuntaskannya sebelum kian terlambat — inilah alasan pemanggil "menyelamatkan" porsi yang mau lewat.

> **Bagian terbuka TIDAK dikirim di Detail.** Tidak ada lagi field `openRelaySlots`. Klien memuat daftarnya **langsung dari §6.4** `GET /groups/{groupId}/relay-slots?status=open&page=1&limit=20` (paginasi 1-based). Detail hanya memberi `openRelayCount` untuk badge, supaya klien tahu ada berapa tanpa panggilan tambahan.
>
> **`openRelayCount` = "yang bisa kubantu".** Ia memakai pengecualian yang sama dengan daftar `?status=open`: porsi **lampau** (`date` < hari ini, zona host) yang **masih dipegang pemanggil** tidak dihitung (sudah ada di `mySlots`). Porsi lampau **tanpa pemegang** / milik **anggota lain** tetap dihitung. Jadi badge **selalu sama** dengan `pagination.totalItems` `?status=open`, dan **bisa berbeda antar anggota** — ini bukan total porsi terbuka grup.

**Aturan payload:**

| Field                | Grup berjalan (`isStarted:true`)                                                                                 | Ruang tunggu (`isStarted:false`)            |
| -------------------- | ---------------------------------------------------------------------------------------------------------------- | ------------------------------------------- |
| `relaySlots`         | potongan giliran                                                                                                 | `[]`                                        |
| `mySlots`            | giliran pemanggil belum tuntas (termasuk lewat tenggat), urut menaik (`done` tak pernah ikut); `[]` bila tak ada | `[]`                                        |
| `openRelayCount`     | total terbuka (`0` bila tak ada)                                                                                 | `0`                                         |
| `canRegenerateRelay` | host **dan** ada porsi terbuka di hari-hari mendatang                                                            | `false`                                     |
| `group.members`      | daftar anggota (penuh)                                                                                           | anggota yang sudah bergabung (roster lobby) |

> **Catatan klien:** porsi terbuka bisa muncul di "Giliran berikutnya"; klien menyaringnya agar tidak dobel. **Papan giliran penuh & bagian terbuka** diambil terpisah & berpaginasi (§6.4).
>
> **Paging "Bagian terbuka".** Daftar dirender 100% dari §6.4: `GET /groups/{groupId}/relay-slots?status=open&page=1&limit=20`, lanjut `page=2, 3, …` (`page` **1-based**). Detail **tidak** mengirim daftarnya — hanya `openRelayCount` untuk badge. Filter `open` dikerjakan di query (`open_for_relay`), jadi satu halaman berisi porsi terbuka saja dan `pagination.totalItems` akurat.

**Error:** `404 GROUP_NOT_FOUND` · `403 GROUP_NOT_MEMBER`.

---

### 6.4 `GET /groups/{groupId}/relay-slots` — Papan Giliran Penuh (berpaginasi)

Sumber **papan penuh** — detail grup hanya kirim potongan (§6.3).

**Query:**

| Param    | Default  | Catatan                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                               |
| -------- | -------- | --------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `page`   | `1`      | Halaman (1-based).                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                    |
| `limit`  | `20`     | Jumlah per halaman; maksimum 50 (dijepit bila lebih).                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                 |
| `status` | `all`    | Filter opsional: `scheduled` \| `taken` \| `done` \| `missed` \| `open` (porsi terbuka) \| `all`. `open` difilter **di query** (`open_for_relay`), bukan setelah fetch — agar satu halaman berisi porsi terbuka saja dan `totalItems` akurat. **Khusus `open`:** porsi **lampau** (`scheduled_date` < hari ini, zona host) yang **masih dipegang pemanggil** dilewati dari hasil **dan** `totalItems` — ia sudah tampil di "Giliranku", jadi tak perlu dibantu sendiri. Porsi lampau **tanpa pemegang** atau milik **anggota lain** tetap tampil (merekalah yang bisa membantunya). Hanya berlaku saat `status=open`. |
| `date`   | —        | Opsional. `YYYY-MM-DD` untuk lompat ke satu hari, atau **`today`** = hari ini menurut **zona host** (server yang resolve; klien tak perlu tahu TZ grup).                                                                                                                                                                                                                                                                                                                                                                                                                                                              |
| `mine`   | `false`  | `true` = hanya giliran yang **masih dipegang pemanggil** (`assigneeId` = pemanggil). Porsi yang sudah dilepas/di-relay ke orang lain tak ikut.                                                                                                                                                                                                                                                                                                                                                                                                                                                                        |
| `sort`   | `oldest` | `oldest` = terlama → terbaru (bawaan). `newest` = terbaru → terlama.                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                  |

> **Filter dapat digabung (AND).** Contoh: `?date=today&mine=true&sort=newest` = giliran hari ini milik pemanggil, terbaru dulu. Tanpa param apa pun, respons **persis** seperti sebelumnya.

**Response `200`** — envelope paginasi `api-contract.md` §0: `data` = **array** `RelaySlot` (urut waktu), plus key sibling `pagination` **dan `summary`**:

```json
{
  "code": "200",
  "message": "success",
  "data": [
    { "id": "slot-1", "dayNumber": 1, "date": "2026-09-12", "...": "..." }
  ],
  "pagination": {
    "page": 1,
    "limit": 20,
    "totalItems": 63,
    "totalPages": 4,
    "hasNextPage": true
  },
  "summary": { "totalSlots": 63, "doneSlots": 20, "openSlots": 7 }
}
```

> **`summary`** = `{ totalSlots, doneSlots, openSlots }`, dihitung lewat **agregat DB** (bukan dari halaman yang sedang dibuka, bukan di memori) dan **tidak** mengikuti filter `status`/`date`/`mine`/`sort`. **`totalSlots`** & **`doneSlots`** = angka **SELURUH grup** (dipakai header papan "20 bagian · 20 selesai"). **`openSlots`** = angka **"bisa kubantu"** — memakai pengecualian yang sama dengan `?status=open` & `openRelayCount` §6.3 (porsi lampau milik pemanggil tak dihitung), jadi **bisa berbeda antar anggota**. Key ini hanya ada di endpoint ini.

**Error:** `400 INVALID_REQUEST` (`date`/`status`/`mine`/`sort` tak sah) · `403 GROUP_NOT_MEMBER`.

---

### 6.5 `POST /groups/{groupId}/start` — Mulai Grup (host, dari lobby)

**Auth:** Bearer + host. Memindahkan grup dari ruang tunggu ke berjalan: porsi/progres mulai dihitung.

**Request (opsional):**

```json
{ "force": false, "startNow": false }
```

- Body **opsional**. Tanpa body / body kosong = semua flag `false` (start biasa).
- `force:true` dipakai setelah menerima `409 GROUP_MEMBERS_PENDING`: host memilih memulai sekarang dan **menjatuhkan** anggota yang belum ACC (lihat di bawah).
- `startNow:true` dipakai setelah menerima `409 GROUP_START_LOCKED`: host memilih **membatalkan jadwal** dan mulai sekarang meski `startDate` masih di depan. Bila grup tidak terkunci, `startNow` **diabaikan** (setara start biasa, bukan error).
- Keduanya bebas dikombinasikan (`{"startNow":true,"force":true}`).

**Aturan start (pending & jadwal):**

| Keadaan                          | `{}`                        | `{"startNow":true}`         | `{"force":true}`         |
| -------------------------------- | --------------------------- | --------------------------- | ------------------------ |
| `startDate` depan, tanpa pending | `409 GROUP_START_LOCKED`    | **mulai**                   | `409 GROUP_START_LOCKED` |
| `startDate` depan, ada pending   | `409 GROUP_START_LOCKED`    | `409 GROUP_MEMBERS_PENDING` | `409 GROUP_START_LOCKED` |
| Tak terkunci, tanpa pending      | mulai                       | mulai (diabaikan)           | mulai                    |
| Tak terkunci, ada pending        | `409 GROUP_MEMBERS_PENDING` | `409 GROUP_MEMBERS_PENDING` | mulai (drop pending)     |
| Sudah berjalan                   | `409 GROUP_ALREADY_STARTED` | idem                        | idem                     |

> **`startNow` menggeser `start_date` ke hari ini.** Porsi dibagi dari hari berjalan (bukan tanggal jadwal yang dibatalkan), dan **window join 7 hari ikut bergeser** (§6.7) — konsisten, sebab grup benar-benar mulai hari ini. `startNow` sengaja **tidak** mengabaikan pending: host tetap harus memutuskan sadar lewat `force`.

> **Start otomatis — HANYA grup berjadwal.** Grup mulai **sendiri** saat tanggalnya tiba **hanya bila** ia **dijadwalkan** (`startDate` di masa depan saat dibuat). Grup **"mulai hari ini"** (`startDate` = hari ini/kosong) **tidak pernah** auto-start — host selalu menekan Start. Pemicunya **malas**: terjadi ketika grup dibaca (`GET /groups/me` atau `GET /groups/{id}`). Setelah jalan, `isStarted:true` dan porsi terbagi seperti start biasa.
>
> **Pending menahan auto-start.** Meski grup berjadwal & tanggalnya tiba, auto-start **berhenti** bila masih ada anggota `pending` — grup tetap di lobby (`isStartLocked:true`). Host memutuskan: tunggu mereka ACC, atau start manual dengan `force:true`. Auto-start **tidak pernah** menjatuhkan siapa pun, dan juga **tidak** memutuskan sendiri saat ada yang menggantung.

> **Kenapa pending tak diabaikan diam-diam?** Sebelumnya start manual langsung mengabaikan yang pending — grup jalan tanpa mereka, tanpa host sadar. Sekarang host diberi tahu lebih dulu dan memutuskan sadar (tunggu atau force). Anggota `pending` **tidak dihitung sebagai anggota aktif** dan **tidak pernah dapat porsi** (baik sebelum maupun sesudah force). Berbeda dari start **otomatis** berjadwal, yang berjalan tanpa manusia sehingga **tidak boleh** menjatuhkan siapa pun.

> **Setelah di-drop:** anggota yang dijatuhkan **boleh bergabung lagi** via kode undangan selama window join masih terbuka (baris keanggotaannya memang sudah hilang, jadi join memperlakukannya sebagai anggota baru).

**Response `200`:** `data` = `Group` dengan `isStarted:true`.

**Error `409 GROUP_MEMBERS_PENDING` — payload:**

```json
{
  "code": "GROUP_MEMBERS_PENDING",
  "message": "some invited members have not accepted yet",
  "data": {
    "pendingMembers": [
      { "userId": "b3c...", "name": "Budi", "image": "https://..." },
      { "userId": "c4d...", "name": "Citra", "image": "" }
    ]
  }
}
```

**Error lain:** `403 GROUP_HOST_ONLY` · `409 GROUP_ALREADY_STARTED` · `422 GROUP_EMPTY` (syarat minimal anggota belum terpenuhi).

---

### 6.6 `POST /groups/{groupId}/relay-slots/{slotId}/take` — Ambil Porsi ("Bagian terbuka")

**Auth:** Bearer + anggota grup. Porsi harus `isOpenForRelay:true`.

**Semantik:** porsi **langsung menjadi milik pemanggil** — tak ada langkah konfirmasi kedua. Harus **atomik**: bila dua anggota menekan "Ambil" hampir bersamaan, tepat satu yang berhasil, yang lain menerima `409 RELAY_SLOT_ALREADY_TAKEN`.

> **Porsi lewat tenggat** (`isOverdue:true`) juga bisa diambil lewat endpoint ini: syaratnya tetap `isOpenForRelay:true`. Pemilik aslinya **tidak bisa** men-take porsinya sendiri yang masih ia pegang (server menolaknya — porsi itu sudah miliknya; ia cukup menuntaskannya lewat sesi baca biasa). Begitu diambil orang lain, kepemilikan pindah dan porsi hilang dari `mySlots` pemilik lama.
>
> **Porsi yang belum dipegang** (mis. terbuka karena anggota keluar) `assignee_id`-nya `null` — pengambil pertama menang.

**Response `200`:** `data` = `RelaySlot` setelah diambil (`status:"taken"`, `member`=pemanggil, `isOpenForRelay:false`).

> Klien memuat ulang data Detail (atau papan) setelah sukses + snackbar netral _"Giliran diambil. Sekarang milikmu."_

**Error:** `409 RELAY_SLOT_ALREADY_TAKEN` · `409 RELAY_SLOT_NOT_OPEN` · `403 GROUP_NOT_MEMBER` · `404 GROUP_NOT_FOUND`.

---

### 6.6b `POST /groups/{groupId}/relay-slots/regenerate` — Regenerate papan giliran (host)

**Auth:** Bearer + **host**. Grup harus sudah berjalan (`isStarted:true`).

**Semantik:** memicu **rekalkulasi manual** (`BR-GROUP-10b`, §3.A.4) untuk membangun ulang porsi **besok ke atas** dengan komposisi anggota **aktif terkini**. Dipakai host saat anggota berkurang (keluar) sehingga grid masa depan memakai jumlah porsi/hari lama dan menyisakan porsi terbuka menggantung. Setelah regenerate: porsi terbuka masa depan terisi kembali oleh anggota aktif, dan jumlah porsi/hari menyesuaikan jumlah anggota aktif (5 → 2 keluar → **3 porsi/hari** besok+).

**Batas:** **no-op bila tak ada porsi terbuka besok+** (regenerate hanya relevan saat ada porsi menggantung); porsi hari ini & lampau tidak disentuh (pakai `take` §6.6 untuk rentang itu); porsi `done` tidak disentuh; porsi `taken` besok+ **ikut dibangun ulang** (slot masa depan belum punya bacaan berjalan).

> **Kapan tombol ini ditampilkan:** klien tak perlu menebak. Detail (§6.3) mengirim `canRegenerateRelay` yang bernilai `true` **hanya** saat pemanggil host, grup sudah berjalan, **dan** ada porsi terbuka di hari-hari mendatang — kondisi yang persis sama dengan syarat non-no-op di atas. Jadi `canRegenerateRelay:true` ⇒ aman ditekan (aksi benar-benar menyusun ulang).

**Response `200`:** `data` = objek **Detail** (`group` + `relaySlots` + `openRelayCount` + `mySlots`) terbaru.

**Error:** `403 GROUP_HOST_ONLY` · `409 GROUP_NOT_STARTED` · `422 GROUP_EMPTY` · `403 GROUP_NOT_MEMBER` · `404 GROUP_NOT_FOUND`.

---

### 6.7 Kelola undangan (host)

**Ambil info undangan:** `GET /groups/{groupId}/invite`

```json
{
  "code": "200",
  "message": "success",
  "data": {
    "code": "A2B3C4",
    "inviteLink": "https://qurafy.site/join/A2B3C4",
    "isClosed": false,
    "closedAt": null,
    "validUntil": "2026-09-20T14:00:00Z",
    "isActive": true
  }
}
```

| Field        | Catatan                                                                                                                                                                                                                                                                                                            |
| ------------ | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------ |
| `code`       | Kode unik undangan, **6 karakter** base32 tanpa prefix (mis. `A2B3C4`). Alfabet tanpa `I/O/0/1`.                                                                                                                                                                                                                   |
| `inviteLink` | Tautan yang di-QR-kan & dibagikan.                                                                                                                                                                                                                                                                                 |
| `isClosed`   | `true` = host sudah menekan "Stop undangan". **Grup tetap jalan**; hanya penerimaan anggota ditutup.                                                                                                                                                                                                               |
| `validUntil` | Batas undangan = akhir hari ke-7 sejak `startDate` grup (lihat §10 butir 1). **Dihitung live dari `start_date`**, bukan dibaca dari kolom `group_invites.expires_at` (kolom itu snapshot yang ditulis saat undangan dibuat — sebelum `start_date` final ditetapkan saat grup start — sehingga tak bisa dipercaya). |
| `isActive`   | **Otoritas tunggal untuk tombol share.** `true` = bisa dipakai join sekarang: tidak `isClosed`, window 7 hari belum lewat, dan grup masih menerima anggota (`completed`/`archived` ditolak). Dihitung dari predikat yang sama dengan penegakan join; mobile tak perlu menghitung tanggal sendiri.                  |

**Stop undangan:** `POST /groups/{groupId}/invite/close` → `data` = objek undangan dengan `isClosed:true`, `closedAt` terisi. **Jangan** ubah `isStarted`.

**Buka undangan lagi:** `POST /groups/{groupId}/invite/reopen` → `isClosed:false`.

**Error:** `403 GROUP_HOST_ONLY` · `409 INVITE_ALREADY_CLOSED` · `409 INVITE_WINDOW_EXPIRED`.

---

### 6.8 `POST /groups/join` — Gabung via Kode/Tautan

**Request:**

```json
{ "code": "A2B3C4", "personalPlanAction": "keep" }
```

| Field                | Catatan                                                                                                                                           |
| -------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------- |
| `code`               | Kode dari deep link / tempel manual.                                                                                                              |
| `personalPlanAction` | `keep` (bawaan) \| `pause`. Muncul hanya bila pengguna punya rencana pribadi aktif. `pause` memakai kuota jeda paket (`BR-PAUSE`, `BR-GROUP-13`). |

**Response `200`:** `data` = `Group` yang diikuti.

**Error (dipetakan ke layar):** `404 INVITE_CODE_NOT_FOUND` · `409 GROUP_FULL` · `409 INVITE_CLOSED` · `422 PAUSE_QUOTA_EXCEEDED`.

> Bila join memicu pembagian porsi dihitung ulang, kembalikan penanda `data.portionsRecalculated: true` → klien menampilkan snackbar netral "Pembagian porsi diperbarui." **Tanpa** push.

---

### 6.9 `PATCH /groups/{groupId}` — Pengaturan grup (host)

```json
{ "name": "Khatam Keluarga Baru", "targetDate": "2026-10-20" }
```

Field opsional — kirim hanya yang berubah. **`mode` TIDAK boleh** ada di sini (terkunci).

**Response `200`:** `data` = `Group` terbaru. **Error:** `403 GROUP_HOST_ONLY` · `422 GROUP_NAME_REQUIRED` · `422 GROUP_TARGET_DATE_INVALID`.

---

### 6.10 `PUT /groups/{groupId}/privacy` — Privasi (consent)

**Auth:** Bearer + anggota (semua anggota, **bukan** host-only).

```json
{ "visibilityOn": true }
```

**Response `200`:** `data` = `{ "visibilityOn": true }`.

> Layar **Privasi** tersendiri (ikon gear di header Detail), **dapat diakses setelah bergabung**. Bawaan anggota baru adalah `true` (**terlihat**); gunakan `visibilityOn:false` untuk **menyembunyikan** progres dari anggota lain. Hanya berlaku untuk pemanggil sendiri. Host tetap melihat semuanya — menyembunyikan tidak menyembunyikan dari host (`BR-GROUP-1` pengecualian host).

---

### 6.11 `DELETE /groups/{groupId}/membership` — Keluar grup

**Auth:** Bearer + anggota. Riwayat bacaan **pribadi tidak dihapus** — hanya keanggotaan grup.

**Response `204`** (tanpa body) atau `200` `data: null`.

**Error:** `409 GROUP_NOT_ACTIVE` — grup sudah `completed`/`archived` dan tidak bisa ditinggalkan.

> Wording dialog konfirmasi UI: judul _"Keluar dari grup ini?"_, isi _"Kamu bisa bergabung lagi lewat tautan undangan baru. Kemajuan yang sudah tercatat tetap tersimpan untukmu."_ Keluar **tidak menyentuh** KhatamPlan pribadi (`BR-GROUP-2`, `BR-GROUP-4`).

> **Host keluar:** kepemilikan dialihkan ke anggota tertua (`joined_at` paling awal); kelompok tinggal 0 anggota → arsip.

---

### 6.12 `POST /groups/{groupId}/restore` — Pulihkan grup arsip

**Response `200`:** `data` = `Group` dengan `isArchived:false`. Riwayat kemajuan tetap utuh.

**Error:** `409 GROUP_NOT_ARCHIVED` · `403 GROUP_NOT_MEMBER`.

---

### 6.12b `DELETE /groups/{groupId}` — Hapus grup permanen (hard delete)

`DELETE /api/v1/khatam/groups/grp-1?confirm=true`

**Auth:** Bearer + **host**. Menghapus grup **secara permanen** — bukan arsip. Berlaku pada status apa pun (lobby, berjalan, arsip, selesai).

**Efek (semuanya dalam satu `DELETE FROM khatam_groups WHERE id=$1`, via `ON DELETE CASCADE`):**

1. **Anggota otomatis keluar** — baris `group_members` ikut terhapus.
2. **Seluruh porsi relay dihapus** — baris `group_relay_slots` ikut terhapus.
3. **Undangan dihapus** — baris `group_invites` ikut terhapus.
4. Grup hilang dari `/groups/me`, `/groups/history`, dan `/groups/{id}`.

**Response `204`** (tanpa body).

**Wajib konfirmasi.** Tanpa `confirm=true` → `400 INVALID_REQUEST`. Ini mencegah penghapusan karena kesalahan; klien **wajib** menampilkan dialog konfirmasi sebelum memanggil.

> **Rencana khatam pribadi anggota TIDAK disentuh** (`BR-GROUP-2`, `BR-GROUP-4`). Jeda KhatamPlan yang sedang berjalan **dibiarkan apa adanya** — hard delete grup tidak melanjutkan/membatalkan jeda siapa pun, dan tidak memakai kuota jeda siapa pun.

> **Wording dialog konfirmasi UI:** judul _"Hapus grup ini permanen?"_, isi _"Seluruh aktivitas grup — anggota, porsi giliran, dan undangan — akan dihapus permanen dan **tidak bisa dipulihkan**. Rencana khatam pribadimu tidak terpengaruh."_ Tombol destruktif berwarna merah.

**Beda arsip vs hapus:** arsip (§6.11/§6.12) hanya menyembunyikan dan **bisa dipulihkan**; hard delete **final** — data hilang, tidak ada restore.

**Error:** `404 GROUP_NOT_FOUND` · `403 GROUP_NOT_MEMBER` · `403 GROUP_HOST_ONLY` · `400 INVALID_REQUEST` (tanpa `confirm=true`).

---

### 6.13 `GET /groups/user-search` — Cari pengguna (undang manual)

`GET /api/v1/khatam/groups/user-search?q=ais&excludeIds=u-fajar`

**Response `200`:** `data` = array `{ id, name, image }` (tanpa progres/consent — kandidat belum menjadi anggota). `image` = URL foto profil kandidat, `null` bila belum punya foto → klien menampilkan avatar inisial. Anggota baru yang bergabung tampil terlihat secara bawaan dan dapat menyembunyikan progresnya sendiri lewat Setelan Privasi.

> Kueri kosong → klien menampilkan ajakan mengetik. Backend boleh mengembalikan `[]`.
>
> **Pengguna yang sedang aktif di grup lain tidak ditawarkan** (satu grup aktif per pengguna, §1) — sama dengan aturan `autoJoin` (§6.2): kandidat yang tak bisa bergabung tidak ditampilkan.

---

### 6.14 `GET /groups/{groupId}/analytics` — Analitik grup

Dipakai layar **Analitik grup** — dibuka dari Detail ("Perjalanan grup" → "Analitik grup") atau dari detail riwayat. **Read-only**, tidak mengubah apa pun.

**Auth:** Bearer + anggota grup. **Response `200`:** `data` = `GroupAnalytics` (§6.0.5).

```json
{
  "code": "200",
  "message": "success",
  "data": {
    "progress": [
      { "date": "2026-09-05", "percent": 6 },
      { "date": "2026-10-06", "percent": 42 }
    ],
    "slots": { "done": 18, "taken": 2, "scheduled": 9, "missed": 3, "open": 2 },
    "contributions": [
      {
        "member": {
          "id": "m-1",
          "name": "Kamu",
          "hasConsent": true,
          "...": "..."
        },
        "portionsDone": 5,
        "portionsTaken": 6
      }
    ],
    "memberDetails": [
      {
        "member": {
          "id": "m-1",
          "name": "Kamu",
          "hasConsent": true,
          "...": "..."
        },
        "portionsDone": 5,
        "portionsTaken": 6,
        "versesRead": 100,
        "readings": [
          {
            "id": "slot-3",
            "verseRange": "Al-Baqarah 41 – 60",
            "start": {
              "page": 5,
              "surah": 2,
              "verse": 41,
              "juz": 1,
              "surahNameId": "Al-Baqarah",
              "surahNameArabic": "البقرة"
            },
            "end": {
              "page": 7,
              "surah": 2,
              "verse": 60,
              "juz": 1,
              "surahNameId": "Al-Baqarah",
              "surahNameArabic": "البقرة"
            },
            "verseCount": 20,
            "status": "taken",
            "date": "2026-10-06",
            "timeRange": "05:00 – 14:00"
          }
        ]
      },
      {
        "member": {
          "id": "m-4",
          "name": "Nadia",
          "hasConsent": false,
          "...": "..."
        },
        "portionsDone": 0,
        "portionsTaken": 0,
        "versesRead": 0,
        "readings": []
      }
    ],
    "currentStreak": 6,
    "longestStreak": 11,
    "averagePortionsPerDay": 1.4,
    "rangeStart": "2026-09-05",
    "rangeEnd": "2026-10-06"
  }
}
```

**Kapan `memberDetails`/`contributions` "kaya" vs "kosong"?**

- Anggota **ber-consent** (bawaan) → `readings` berisi porsi yang benar-benar dipegangnya (minimal 1). UI **tidak** menampilkan kartu kosong.
- Anggota yang **menyembunyikan progres** → `readings: []` + angka `0`. UI menampilkan ikon mata + "Progres disembunyikan".
- **Host** → melihat `readings`/angka **seluruh** anggota, termasuk yang menyembunyikan progres.

> Papan giliran (`relaySlots`/`relay-slots`) **bukan** bagian gerbang consent ini: ia selalu menampilkan nama pemegang porsi. Yang dijaga consent adalah **angka progres** di analytics/roster/riwayat.

**Error:** `403 GROUP_NOT_MEMBER` · `404 GROUP_NOT_FOUND`.

---

### 6.15 `GET /groups/history` — Riwayat grup (daftar)

Dipimpin tab **"Bareng"**: daftar grup yang pernah/sedang diikuti pemanggil **selain** grup aktif (§6.1). Urut **paling baru dulu**.

**Auth:** Bearer. **Response `200`:** `data` = array `GroupArchiveSummary` (§6.0.6). Boleh `[]`.

```json
{
  "code": "200",
  "message": "success",
  "data": [
    {
      "group": {
        "id": "grp-ramadhan-2025",
        "name": "Khatam Ramadhan 2025",
        "mode": "estafet",
        "targetDate": "2025-04-10",
        "memberCount": 6,
        "collectiveProgressPercent": 100,
        "isArchived": true,
        "isHost": true,
        "isStarted": true,
        "members": [
          { "id": "m-1", "name": "Kamu", "hasConsent": true, "...": "..." }
        ]
      },
      "status": "completed",
      "portionsDone": 30,
      "portionsTotal": 30,
      "memberCount": 6
    }
  ]
}
```

**Error:** — (boleh `200` dengan `[]`).

---

### 6.16 `GET /groups/history/{groupId}` — Detail riwayat grup

Dipakai layar **Detail riwayat**: nama, label status, progres akhir, aksi "Lihat analitik grup", dan daftar anggota yang ikut. **Read-only.**

**Auth:** Bearer. **Response `200`:** `data` = objek gabungan `{ group, summary }` — roster ada di `group.members`:

- `group` → `Group` (§6.0.1). `group.members` = daftar anggota **lengkap** (termasuk yang sudah keluar), bukan cuplikan.
- `summary` → `GroupArchiveSummary` (§6.0.6) untuk grup ini.

```json
{
  "code": "200",
  "message": "success",
  "data": {
    "group": {
      "id": "grp-ramadhan-2025",
      "name": "Khatam Ramadhan 2025",
      "memberCount": 6,
      "...": "...",
      "members": [
        {
          "id": "m-1",
          "name": "Kamu",
          "isHost": true,
          "isMe": true,
          "hasConsent": true,
          "progressPercent": 100
        }
      ]
    },
    "summary": {
      "status": "completed",
      "portionsDone": 30,
      "portionsTotal": 30,
      "memberCount": 6
    }
  }
}
```

> Tombol **"Lihat analitik grup"** memanggil §6.14 dengan `groupId` yang sama; analitik tidak diduplikasi di sini.

**Error:** `404 GROUP_NOT_FOUND` · `403 NOT_GROUP_PARTICIPANT`.

---

### 6.17 Undangan pending — diundang lalu Terima/Tolak

Undangan manual host (§6.2 `inviteUserIds`) **tidak** langsung menjadikan orang sebagai anggota. Ia masuk sebagai baris **`pending`**: host menunggu yang bersangkutan menekan **Terima** di layarnya sendiri. Ini memisahkan _"diundang"_ dari _"bergabung"_.

**Mengapa begini.** Host bisa salah memilih orang; alur lama membuat orang itu seketika jadi anggota (dan langsung kebagian porsi). Pending memberi orang yang diundang hak memutuskan, dan menahan pembagian porsi sampai komposisi benar-benar pasti.

**Aturan:**

- **Pending bukan anggota.** Belum bisa membuka Detail (`GET /groups/{id}` → `403 GROUP_NOT_MEMBER`), belum dapat porsi, dan **tidak dihitung** `memberCount`.
- **Pending TIDAK memesan slot.** Kapasitas baru dicek saat Terima; kalau saat itu grup sudah penuh, Terima ditolak `GROUP_FULL` (siapa cepat, dia dapat). Pending tidak pernah "mengunci" slot.
- **Tampil di roster host** dengan `membershipStatus:"pending"`, `progressPercent:null` — supaya host tahu undangan sudah terkirim tapi belum diterima.
- **Satu grup aktif per pengguna** tetap berlaku. Terima saat sudah aktif di grup lain → `ALREADY_IN_ACTIVE_GROUP`.
- **Kedaluwarsa 7 hari.** Undangan lewat 7 hari sejak dikirim dianggap hilang — dihitung _malas_ (saat daftar dibaca / saat Terima), tanpa perlu scheduler. Berlaku **7 hari sejak `invitedAt`** (kapan undangan dikirim), bukan sejak `startDate` grup.
- **Terima juga tunduk pada window join grup.** Selain TTL undangan di atas, Terima ditolak `INVITE_CLOSED` bila **window join grup sudah lewat** (`startDate + 7 hari`, §5.2) atau grup sudah `completed`/`archived`. Tanpa ini, undangan pending jadi jalur pintas menyusupkan anggota setelah komposisi terkunci. Urutan alasan: grup tutup → undangan hilang/kedaluwarsa (`INVITATION_NOT_FOUND`) → window lewat (`INVITE_CLOSED`).
  > **Dua jam yang berbeda, jangan tertukar.** TTL undangan pending bertitik nol `invitedAt`; window join bertitik nol `startDate` grup. Karena itu undangan pending yang dikirim mendekati akhir window akan kedaluwarsa **lebih dulu** oleh window, walau `expiresAt` di `/groups/invitations` masih jauh. Yang mengikat adalah **yang lebih dulu tercapai**.
- **Join via kode lebih dulu** bila pemanggil sudah punya undangan pending untuk grup itu: `POST /groups/join` (§6.8) mengangkat baris pending yang sama jadi aktif, bukan membuat baris kedua.

**Endpoint:**

| Method | Path                                   | Auth              | Sukses                   |
| ------ | -------------------------------------- | ----------------- | ------------------------ |
| `GET`  | `/groups/invitations`                  | Bearer            | `200` (`[]` bila kosong) |
| `POST` | `/groups/{groupId}/invitations/accept` | Bearer (penerima) | `200` (`Group`)          |
| `POST` | `/groups/{groupId}/invitations/reject` | Bearer (penerima) | `204`                    |

```json
// GET /groups/invitations
{
  "code": "200",
  "message": "success",
  "data": [
    {
      "groupId": "grp-estafet-1",
      "groupName": "Khatam Keluarga",
      "mode": "estafet",
      "targetDate": "2026-10-06",
      "hostId": "u-host",
      "hostName": "Fahmi",
      "invitedAt": "2026-09-12T08:00:00Z",
      "expiresAt": "2026-09-19T08:00:00Z"
    }
  ]
}
```

**Error:** `404 GROUP_NOT_FOUND` · `404 INVITATION_NOT_FOUND` · `409 GROUP_FULL` · `409 ALREADY_IN_ACTIVE_GROUP`.

> **Catatan UI.** Layar "Undangan" memanggil `GET /groups/invitations`; Terima memanggil `accept` dan langsung menerima `Group` terbaru (pemanggil kini `isMe` + `active`). Bila `accept` mengembalikan `GROUP_FULL`, tampilkan pesan "Grup sudah penuh" dan biarkan undangan tetap ada sampai kedaluwarsa.

---

## 7. Error Register

Kode error **diselaraskan dengan mapping error UI** (kode Flutter sudah memakai kode ini).

| Code                        | HTTP | Kapan                                                                                                                                |
| --------------------------- | ---- | ------------------------------------------------------------------------------------------------------------------------------------ |
| `GROUP_NOT_FOUND`           | 404  | `groupId` tak ada.                                                                                                                   |
| `GROUP_NOT_MEMBER`          | 403  | Pemanggil bukan anggota.                                                                                                             |
| `GROUP_HOST_ONLY`           | 403  | Aksi host dijalankan non-host.                                                                                                       |
| `GROUP_ALREADY_STARTED`     | 409  | Start grup yang sudah jalan.                                                                                                         |
| `GROUP_START_LOCKED`        | 409  | Start manual saat `startDate` masih di depan (grup berjadwal mulai otomatis).                                                        |
| `GROUP_MEMBERS_PENDING`     | 409  | Start saat masih ada anggota belum ACC; `data.pendingMembers` memuat daftarnya. Ulangi dengan `force:true` untuk menjatuhkan mereka. |
| `GROUP_NOT_ARCHIVED`        | 409  | Restore grup yang tidak arsip.                                                                                                       |
| `GROUP_NAME_REQUIRED`       | 422  | Nama kosong.                                                                                                                         |
| `GROUP_START_DATE_INVALID`  | 422  | `startDate` lampau, atau tidak lebih awal dari `targetDate`.                                                                         |
| `GROUP_TARGET_DATE_INVALID` | 422  | Tanggal target invalid/lewat.                                                                                                        |
| `GROUP_MODE_UNSUPPORTED`    | 422  | Mode selain `estafet` (mode `bersama` belum didukung).                                                                               |
| `GROUP_EMPTY`               | 422  | Start grup tanpa anggota minimum.                                                                                                    |
| `GROUP_HOST_LIMIT_EXCEEDED` | 422  | Host melebihi kuota grup paketnya (Free: 1 grup).                                                                                    |
| `GROUP_FULL`                | 409  | Melebihi kapasitas (Free 5 / Pro 50).                                                                                                |
| `INVITE_CODE_NOT_FOUND`     | 404  | Kode undangan tak dikenal.                                                                                                           |
| `INVITE_CLOSED`             | 409  | Undangan ditutup host / window join lewat.                                                                                           |
| `INVITE_WINDOW_EXPIRED`     | 409  | Lewat masa berlaku.                                                                                                                  |
| `INVITE_ALREADY_CLOSED`     | 409  | Stop ulang undangan yang sudah tutup.                                                                                                |
| `INVITATION_NOT_FOUND`      | 404  | Tak ada undangan pending (belum diundang / diterima / ditolak / kedaluwarsa).                                                        |
| `ALREADY_IN_ACTIVE_GROUP`   | 409  | Terima undangan saat sudah aktif di grup lain.                                                                                       |
| `RELAY_SLOT_ALREADY_TAKEN`  | 409  | Porsi sudah dipegang.                                                                                                                |
| `RELAY_SLOT_NOT_OPEN`       | 409  | Porsi tidak terbuka untuk relay.                                                                                                     |
| `NOT_GROUP_PARTICIPANT`     | 403  | Grup yang diminta bukan bagian dari riwayat pemanggil.                                                                               |
| `PAUSE_QUOTA_EXCEEDED`      | 422  | Gabung dengan `pause` melebihi kuota jeda.                                                                                           |

Sentinel baru yang perlu ditambahkan di `pkg/apperror/errors.go`:

```go
ErrGroupNotFound            // 404 GROUP_NOT_FOUND
ErrGroupNotMember          // 403 GROUP_NOT_MEMBER — bukan anggota grup
ErrGroupHostOnly           // 403 GROUP_HOST_ONLY — aksi host oleh non-host
ErrGroupAlreadyStarted     // 409 GROUP_ALREADY_STARTED
ErrGroupNotArchived        // 409 GROUP_NOT_ARCHIVED
ErrGroupNameRequired       // 422 GROUP_NAME_REQUIRED
ErrGroupTargetDateInvalid  // 422 GROUP_TARGET_DATE_INVALID
ErrGroupModeUnsupported    // 422 GROUP_MODE_UNSUPPORTED — mode selain estafet
ErrGroupEmpty              // 422 GROUP_EMPTY — start tanpa anggota minimum
ErrGroupHostLimitExceeded  // 422 GROUP_HOST_LIMIT_EXCEEDED — kuota host paket
ErrGroupFull               // 409 GROUP_FULL — kapasitas penuh
ErrInviteCodeNotFound      // 404 INVITE_CODE_NOT_FOUND
ErrInviteClosed            // 409 INVITE_CLOSED
ErrInviteWindowExpired     // 409 INVITE_WINDOW_EXPIRED
ErrInviteAlreadyClosed     // 409 INVITE_ALREADY_CLOSED
ErrInvitationNotFound      // 404 INVITATION_NOT_FOUND — tak ada undangan pending
ErrAlreadyInActiveGroup    // 409 ALREADY_IN_ACTIVE_GROUP — sudah aktif di grup lain
ErrRelaySlotAlreadyTaken   // 409 RELAY_SLOT_ALREADY_TAKEN
ErrRelaySlotNotOpen        // 409 RELAY_SLOT_NOT_OPEN
ErrNotGroupParticipant     // 403 NOT_GROUP_PARTICIPANT
ErrPauseQuotaExceeded      // 422 PAUSE_QUOTA_EXCEEDED
```

> **Catatan:** `GROUP_KHATAM_HOST_PRO_REQUIRED` tidak dipakai lagi untuk fitur grup (kuota host memakai `GROUP_HOST_LIMIT_EXCEEDED`; lihat §10 butir 1). Sentinel legacy di `pkg/apperror/errors.go` — `ErrGroupKhatamHostProRequired`, `ErrGroupMemberLimitExceeded` (`GROUP_MEMBER_LIMIT_EXCEEDED`), `ErrGroupInvitationExpired` (`GROUP_INVITATION_EXPIRED`), `ErrGroupInvitationInvalid` (`GROUP_INVITATION_INVALID`) — **digantikan** oleh kode di tabel di atas saat implementasi (mis. `GROUP_MEMBER_LIMIT_EXCEEDED` → `GROUP_FULL`). Format envelope error mengikuti `api-contract.md` §0.

---

## 8. Skema Database (Target)

Nama tabel: `khatam_groups`, `group_members`, `group_relay_slots`, `group_invites`.

> `group_daily_goals`/`group_daily_completions` (khusus Mode Khatam Bersama) **ditunda** bersama mode-nya — lihat §11.

```sql
-- khatam_groups
CREATE TABLE khatam_groups (
    id             UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    host_user_id   UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    name           TEXT NOT NULL,
    mode           TEXT NOT NULL DEFAULT 'estafet'
                     CHECK (mode IN ('estafet', 'bersama')),   -- immutable (v1); runtime hanya 'estafet'
    host_timezone  TEXT NOT NULL,           -- IANA tz host, acuan hari & slot
    start_date     DATE NOT NULL,
    target_date    DATE NOT NULL,
    is_started     BOOLEAN NOT NULL DEFAULT false,  -- false = ruang tunggu (lobby)
    -- rentang target (hanya untuk mode 'bersama'); NULL untuk 'estafet'
    target_start_surah INT, target_start_ayah INT,
    target_end_surah   INT, target_end_ayah   INT,
    status         TEXT NOT NULL DEFAULT 'active'
                     CHECK (status IN ('active', 'completed', 'archived')),
    created_at     TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at     TIMESTAMPTZ NOT NULL DEFAULT now(),
    last_activity_at TIMESTAMPTZ NOT NULL DEFAULT now()  -- jejak aktivitas; job arsip 90 hari belum ada
);

-- group_members
-- Satu pengguna hanya mengikuti SATU grup aktif (§1): partial unique index di bawah
-- menegakkan itu. Baris berstatus keluar/arsip tidak menghalangi join grup baru.
CREATE TABLE group_members (
    id                  UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    group_id            UUID NOT NULL REFERENCES khatam_groups(id) ON DELETE CASCADE,
    user_id             UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    role                TEXT NOT NULL DEFAULT 'member' CHECK (role IN ('host', 'member')),
    progress_visible    BOOLEAN NOT NULL DEFAULT true,   -- visibilitas progres ke anggota lain (BR-GROUP-1) → hasConsent; bawaan TERLIHAT, anggota dapat menyembunyikan setelah bergabung
    membership_status   TEXT NOT NULL DEFAULT 'active'
                          CHECK (membership_status IN ('active', 'left', 'pending')),  -- 'left' = riwayat keluar; 'pending' = undangan belum diterima (§6.17)
    joined_at           TIMESTAMPTZ NOT NULL DEFAULT now(),
    invited_at          TIMESTAMPTZ,   -- kapan undangan pending dikirim; kedaluwarsa = invited_at + 7 hari (§6.17)
    left_at             TIMESTAMPTZ,
    UNIQUE (group_id, user_id)
);
-- Satu grup aktif per pengguna (dipakai untuk GET /groups/me):
CREATE UNIQUE INDEX uq_group_members_one_active
    ON group_members(user_id)
    WHERE membership_status = 'active';
--   Indeks unik ini SENGAJA hanya untuk 'active': pengguna boleh punya banyak
--   undangan 'pending' sekaligus (pending tidak dianggap keanggotaan).

-- Status kartu riwayat (`GroupArchiveSummary.status`, §6.15) adalah TURUNAN, bukan kolom tunggal:
--   'archived'  → khatam_groups.status = 'archived'
--   'completed' → khatam_groups.status = 'completed' (progres 100%)
--   'active'    → khatam_groups.status = 'active' DAN membership_status = 'active'
--   'left'      → membership_status = 'left' (pengguna keluar sebelum tuntas)
-- → 'left' diambil dari baris group_members pemanggil, bukan dari khatam_groups.status.
-- → baris 'pending' TIDAK muncul di riwayat (belum pernah jadi peserta).

-- group_relay_slots  (porsi estafet — pemetaan langsung ke RelaySlot, §6.0.3)
CREATE TABLE group_relay_slots (
    id             UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    group_id       UUID NOT NULL REFERENCES khatam_groups(id) ON DELETE CASCADE,
    assignee_id    UUID REFERENCES users(id) ON DELETE SET NULL, -- NULL saat dibuka untuk relay
    day_number     INT NOT NULL,
    scheduled_date DATE NOT NULL,
    slot_start     TIME,          -- label jam (opsional, bila N > D)
    slot_end       TIME,
    start_surah    INT NOT NULL,  start_ayah INT NOT NULL,
    end_surah      INT NOT NULL,  end_ayah   INT NOT NULL,
    status         TEXT NOT NULL DEFAULT 'scheduled'
                     CHECK (status IN ('scheduled', 'taken', 'done', 'missed')),
    open_for_relay BOOLEAN NOT NULL DEFAULT false,  -- isOpenForRelay
    completed_at   TIMESTAMPTZ,
    created_at     TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at     TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX idx_group_relay_slots_group_date ON group_relay_slots(group_id, scheduled_date);
CREATE INDEX idx_group_relay_slots_open ON group_relay_slots(group_id) WHERE open_for_relay;
-- Tiap baris = satu porsi (PK `id` sudah unik). Anti-klaim-ganda TIDAK memakai unique index,
-- melainkan UPDATE atomik saat "take":
--   UPDATE group_relay_slots SET assignee_id = $user, status = 'taken', open_for_relay = false
--    WHERE id = $slot AND group_id = $group AND open_for_relay AND assignee_id IS DISTINCT FROM $user;
-- → baris terdampak 0 berarti sudah diambil orang lain (atau porsi sudah dipegang pemanggil)
--   → 409 RELAY_SLOT_ALREADY_TAKEN. `IS DISTINCT FROM` (bukan `IS NULL`) karena porsi lewat
--   tenggat tetap memegang assignee aslinya namun boleh diambil orang lain.
-- (Jangan pasang unique (group_id, day_number, slot_start): banyak anggota boleh memegang
--  porsi paralel di hari/slot yang sama.)

-- group_invites  (kode + tautan undangan, §6.7)
CREATE TABLE group_invites (
    id             UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    group_id       UUID NOT NULL REFERENCES khatam_groups(id) ON DELETE CASCADE,
    code           TEXT NOT NULL UNIQUE,   -- kode tampil, 6 karakter base32 tanpa prefix
    token_hash     TEXT NOT NULL UNIQUE,   -- hash dari token 32 byte URL-safe (multi-pakai)
    expires_at     TIMESTAMPTZ NOT NULL,   -- start_date grup + 7 hari (23:59:59 TZ host)
    is_closed      BOOLEAN NOT NULL DEFAULT false,  -- "Stop undangan" (grup tetap jalan)
    closed_at      TIMESTAMPTZ,
    created_at     TIMESTAMPTZ NOT NULL DEFAULT now()
);
```

> **Satu grup aktif per pengguna:** `GET /groups/me` mengembalikan satu objek atau `null`. Ditegakkan partial unique index `uq_group_members_one_active`. Riwayat grup lain (sudah keluar/selesai/arsip) muncul lewat `GET /groups/history`.

> **`VersePosition`:** kolom `start_surah`/`start_ayah`/`end_surah`/`end_ayah` dikonversi ke objek `start`/`end` saat serialisasi, dengan `surahNameId`/`surahNameArabic`/`juz`/`page` di-_lookup_ dari `pkg/quran`.

> **Token undangan:** 32 byte acak URL-safe (43 karakter base64url), **multi-pakai**, masa berlaku mengikuti `start_date` grup + 7 hari; hanya hash (`token_hash`) yang disimpan (§10 butir 4). Field `code` adalah kode tampil (**6 karakter base32 tanpa prefix**) yang dipakai di QR/tautan dan join.

> **Window join 7 hari:** keanggotaan baru hanya diterima antara `start_date` dan `start_date + 7 hari` (TZ host). Setelah itu join ditolak `409 INVITE_CLOSED`; komposisi terkunci sampai khatam selesai.

> **Penanda tujuan sesi (`BR-GROUP-12`) — TERIMPLEMENTASI:** tabel `reading_sessions` kini punya kolom `scope TEXT NOT NULL DEFAULT 'personal' CHECK (scope IN ('personal','group'))`, `group_id UUID NULL`, dan `relay_slot_id UUID NULL`, dengan `CHECK` yang memaksa sesi personal punya `schedule_id` dan sesi grup punya `group_id` + `relay_slot_id`. Migrasi `0031_group_reading_sessions.sql`. Kemajuan pribadi (`GET /analytics`) hanya menghitung `scope = 'personal'`; kemajuan grup ditulis lewat `scope = 'group'`. Baris `scope = 'group'` **tidak pernah dihapus** saat anggota keluar (`BR-CORE-2`).
>
> **Rollup analytics ber-scope:** `user_daily_reading_stats` bertambah kolom `scope` dengan `UNIQUE (user_id, activity_date, scope)` (migrasi `0032_reading_stats_scope.sql`). Bar analitik (`weeklyOverview`, `monthlyOverview`) menampilkan segmen **personal** dan **grup** bertumpuk; **streak pribadi tidak tersentuh** oleh bacaan grup.
>
> **Invalidasi cache analytics saat sesi grup disimpan:** `GET /analytics` meng-cache response per user (`analytics:global:<userId>:*`, TTL 1 jam). Karena sesi grup menulis ke rollup yang sama, `CreateGroupSession` membuang cache pemanggil tepat setelah rollup ditulis (`WithAnalyticsCache` → adapter `AnalyticsCacheInvalidator`), agar kontribusi grup langsung terlihat alih-alih tersembunyi di balik response basi. Ini pola yang sama dengan khatam pribadi setelah pause/resume. Best-effort: gagal invalidasi tak menggagalkan sesi (cache kedaluwarsa sendiri lewat TTL), dan tanpa rollup (tak ada data baru) cache sengaja tidak dibuang.
>
> **Satu-satunya penulis status `done` (`BR-GROUP-11`) — TERIMPLEMENTASI:** `POST /khatam/groups/{groupId}/sessions` (api-contract §3.20.20). Sesi baca tervalidasi yang menutup **seluruh** ayat porsi memanggil `MarkRelaySlotDone` (atomik, idempoten), sehingga `collectiveProgressPercent` grup bergerak. Sebelum ini tak ada query yang menulis `done`, sehingga progres grup selalu 0%.
>
> **`resumeFrom` pada `RelaySlot` — TERIMPLEMENTASI:** porsi bisa dibaca bertahap (banyak sesi), dan aturan kelanjutan sudah ditegakkan server (`start` tak boleh mundur dari akhir sesi sebelumnya → `422`). Namun klien tak punya cara **membaca** sampai ayat berapa sudah dibaca, sehingga layar baca harus menebak atau menunggu error. Field `resumeFrom` menutup celah itu: berisi **ujung sesi terjauh + 1 ayat** (bentuk `VersePosition`, sama seperti `start`/`end`), siap dikirim balik sebagai `start` sesi berikutnya.
>
> - **Hanya diisi untuk porsi MILIK pemanggil (`isMe:true`)**, dan hanya saat `status` `scheduled`/`taken`/`missed`. Nilai `null` untuk porsi orang lain, porsi yang belum pernah dibaca, dan porsi `done` — supaya progres bacaan anggota tak bocor ke anggota lain (papan giliran hanya membawa _siapa_ memegang porsi, bukan seberapa jauh ia membaca). `missed` disertakan karena porsi lewat tenggat masih dipegang pemilik aslinya dan boleh dituntaskan lewat POST sesi.
> - **Definisi "sudah sampai mana" dipakai bersama:** ujung **terjauh** (bukan sesi terakhir), persis pola validasi kelanjutan di `CreateGroupSession`; jadi `resumeFrom` yang dipakai sebagai `start` **selalu diterima** server.
> - Muncul di semua respons yang memuat `RelaySlot`: §3.20.3 Detail, §3.20.4 papan, §3.20.6 take (`null` — porsi baru, belum ada sesi), §3.20.20 catat sesi.
> - **Tanpa migrasi DB:** dihitung dari `reading_sessions` yang sudah ada, lewat `sessionReader` yang memuat sesi grup **sekali** per request (`FindByGroup`) lalu membaginya per porsi di memori — bukan `FindBySlot` per porsi, jadi tak ada N+1 di papan berpaginasi.

> **`RelaySlot.sessionSummary` — TERIMPLEMENTASI.** Setiap `RelaySlot` (§3.20.3 Detail, §3.20.4 papan, §3.20.20 catat sesi) membawa ringkasan sesi **PORSI** berbentuk `{sessionCount, totalDuration, lastReadPosition, resumePosition}` — sengaja meniru `sessionSummary` khatam personal agar klien memakai satu tipe & parser.
>
> - **`lastReadPosition`** = `end` sesi **terakhir** yang berakhir (posisi terakhir yang disentuh).
> - **`resumePosition`** = ayat setelah ujung **TERJAUH** — rumus yang **sama** dengan `resumeFrom` (keduanya memanggil `resumeFromFor`, satu definisi untuk seluruh sistem). Kedua field ini sengaja berbeda maksud; jangan disamakan.
> - **Nullability `resumePosition`:** `null` bila porsi **bukan milik pemanggil**, porsi `done`, belum ada sesi berakhir, atau sudah sampai ayat terakhir Al-Qur'an.
> - **Privasi (`BR-GROUP-1`):** angka agregat sesi (`sessionCount`, `totalDuration`, `lastReadPosition`) diisi untuk **SEMUA** porsi — porsi adalah unit bacaan bersama, dan inilah bedanya dari `resumeFrom`. Namun `resumePosition` mengikuti aturan `resumeFrom` yang lebih ketat: hanya porsi pemanggil, karena ia membocorkan seberapa jauh pembaca berhenti.
> - **Tanpa query tambahan:** dihitung dari sesi yang sudah dimuat `sessionReader` (satu `FindByGroup` per request, dibagi per porsi di memori). Dikunci dua tes regresi N+1 (`TestDetail_SessionSummaryNoNPlusOne`, `TestRelaySlotsPaged_SessionSummaryNoNPlusOne`) — biaya tetap datar terhadap jumlah porsi per halaman.
> - Untuk porsi sendiri, `sessionSummary.resumePosition` **selalu sama** dengan `resumeFrom`; keduanya sah dipakai sebagai `start` sesi berikutnya.

- **Nomor migration:** `0021`–`0026` sudah terpakai. Grup memakai **nomor berikutnya yang bebas** saat eksekusi (mis. `0027_khatam_groups.sql`).
- Group membership cap dicek & di-insert dalam **satu transaksi** dengan `SELECT ... FOR UPDATE` pada baris `khatam_groups` untuk mencegah race (anggota ke-(cap+1) ditolak `GROUP_FULL`).

> **Hapus grup: apa yang ikut hilang & apa yang tetap (`DELETE /groups/{id}`, host saja) — TERIMPLEMENTASI.** Host bisa menghapus grup pada status apa pun (lobby/berjalan/arsip/selesai). Ini **hard delete**, jadi tidak semua data setara perlakuannya — perbedaan ini disengaja, bukan cacat:
>
> | Data                                                                       | Saat grup dihapus | Sebab                                                                                          |
> | -------------------------------------------------------------------------- | ----------------- | ---------------------------------------------------------------------------------------------- |
> | `group_members`, `group_relay_slots`, `group_invites`                      | **Hilang**        | FK `ON DELETE CASCADE` ke `khatam_groups(id)`                                                  |
> | `reading_sessions` `scope='group'` (sesi baca grup)                        | **Hilang**        | FK `ON DELETE CASCADE` ke `khatam_groups(id)` **dan** `group_relay_slots(id)` (migrasi `0031`) |
> | `user_daily_reading_stats` (baris `scope='group'` **maupun** `'personal'`) | **Tetap**         | Tabel hanya FK ke `users(id)` — **tak punya** `group_id`/`relay_slot_id`                       |
> | `user_reading_streaks` (streak & total user)                               | **Tetap**         | idem: terikat ke `users(id)`                                                                   |
> | Rencana khatam pribadi anggota                                             | **Tetap**         | Hard delete tidak memanggil seam jeda rencana pribadi                                          |
>
> **Konsekuensinya (contoh alur yang benar):** A bergabung ke Grup A, menyelesaikan bacaannya, lalu Host A menghapus grup.
>
> - **Statistik A tetap ada.** Bacaan itu sudah ter-rollup ke `user_daily_reading_stats` A sebagai baris `scope='group'`, dan baris itu **tidak terikat** ke grup — jadi poin/kontribusi A untuk Grup A **tidak ikut terhapus**. Bar mingguan/bulanan A tetap menampilkan segmen grupnya, dan streak boleh tetap tersambung. Ini amanat `BR-GROUP-12`: bacaan grup adalah kontribusi historis user, bukan milik grup.
> - **Sesi bacaan (detailnya) hilang.** `reading_sessions` ikut ter-cascade karena induknya (grup/porsi) sudah mati. Jadi agregat harian tetap ada, tetapi riwayat per-sesi (porsi mana, ayat berapa) tak bisa lagi ditelusuri.
>
> Ringkasnya: **angkanya tetap, jejaknya hilang.** Ini catatan perilaku yang disengaja; kalau kelak butuh audit trail grup yang dibubarkan, itu perubahan terpisah (soft-delete grup atau arsip sesi sebelum cascade). Dikunci unit test: `TestDeleteGroup_DoesNotTouchPersonalAnalytics` (group) + `TestGetAnalytics_WeeklyBarStacksPersonalAndGroup` (analytics).

---

## 9. Definition of Done

1. **Kontrak dibekukan:** wire shape lengkap §6 sudah final (dokumen ini) dan tercermin di `docs/core/api-contract.md` §9 (daftar path) + §10 (error register).
2. **Migration** (Up/Down) tanpa mengedit migrasi lama; `goose up` bersih (tabel: `khatam_groups`, `group_members`, `group_relay_slots`, `group_invites`).
3. **sqlc generate** untuk query di `db/queries/`.
4. **Unit test** mencakup:
   - **Mode Estafet:** pembagian rata ayat tepat `6236` & tidak memotong ayat; penempatan slot hari→jam; relay porsi; rekalkulasi anggota baru (`BR-GROUP-10`) — termasuk **porsi selesai tak berubah, porsi hari ini ke bawah tak disentuh, urutan anggota tetap, anggota baru dapat porsi terakhir**.
   - **Satu grup aktif:** `GET /groups/me` mengembalikan satu grup atau `null`; partial unique index menolak grup aktif kedua.
   - **Lobby vs berjalan:** grup `isStarted:false` mengembalikan `relaySlots:[]`, `openRelayCount:0`; `POST /start` non-host → `GROUP_HOST_ONLY`, grup berjalan → `GROUP_ALREADY_STARTED`.
   - **Start & anggota pending (§6.5):** start saat ada anggota belum ACC → `GROUP_MEMBERS_PENDING` + `data.pendingMembers` (userId, name, image); grup tidak start. `force:true` menghapus PERMANEN baris pending lalu grup start; mereka tidak dapat porsi & boleh join lagi via kode. `force:true` tanpa pending = start biasa. Anggota pending tidak pernah dihitung aktif / dapat porsi.
   - **Jadwal mulai & auto-start (§6.2/§6.5):** `startDate` ke depan → grup `isStartLocked:true`, start manual ditolak `GROUP_START_LOCKED`; grup `isStarted:false` & tanpa porsi sampai tanggalnya. Saat tanggal tiba → grup mulai **otomatis** saat dibaca (`/groups/me`/`/groups/{id}`), porsi terbagi, `isStartLocked:false`; auto-start **tidak** menghapus anggota pending. `startDate` lampau → `GROUP_START_DATE_INVALID`; `startDate` ≥ `targetDate` → `GROUP_TARGET_DATE_INVALID`; `startDate` kosong = hari ini (perilaku lama, tak terkunci).
   - **`autoJoin` create (§6.2):** `autoJoin:false` (bawaan) → `inviteUserIds` pending; `autoJoin:true` → langsung aktif (masuk `memberCount`, dapat porsi). Kandidat yang sudah aktif di grup lain **dilewati total** (grup tetap dibuat). Melebihi kapasitas paket saat `autoJoin:true` → SELURUH create ditolak `GROUP_FULL` (grup tidak dibuat). Pencarian pengguna (§6.13) tidak menawarkan pengguna yang sudah aktif di grup lain.
   - **"Bagian terbuka":** `isOpenForRelay:true` saat porsi belum ada pemegang **atau** porsi lewat tenggat (yang tetap memegang pemilik aslinya); ambil → `taken` milik pengambil & **atomik** (dua ambil serentak → satu sukses, satu `RELAY_SLOT_ALREADY_TAKEN`; pemilik asli tak bisa men-take porsinya sendiri).
   - **Detail ringan:** `GET /groups/{id}` mengirim potongan `relaySlots` + `openRelayCount`; papan penuh **dan bagian terbuka** hanya lewat §6.4 berpaginasi (Detail tidak mengirim `openRelaySlots`).
   - **Consent & privasi:** anggota tanpa consent → `progressPercent:null` (bukan `0`); bacaan pemegang tersembunyi tak muncul di `memberDetails`; analitik & riwayat tak mengembalikan field peringkat (`BR-GROUP-3`); tak ada catatan/refleksi di payload grup (`BR-GROUP-5`).
   - **Analitik:** `progress` urut menaik; `slots` jumlahkan benar; `rangeStart`/`rangeEnd` konsisten; anggota tanpa consent → `readings:[]` + angka `0`.
   - **Riwayat:** `GET /groups/history` urut terbaru dulu, boleh `[]`; `GET /groups/history/{id}` mengirim `{group, members, summary}` dengan `members` **lengkap**.
   - **Undangan:** info `code`/`inviteLink`/`isClosed`; stop undangan **tidak** mengubah `isStarted`; reopen membalik `isClosed`.
   - **Window join:** join ditolak `INVITE_CLOSED` setelah `start_date + 7 hari`.
   - **Isolasi data (`BR-GROUP-12`):** sesi `scope = group` tidak masuk `GET /analytics` pribadi; sesi `scope = group` tetap ada setelah anggota keluar.
   - **Sesi baca grup (`BR-GROUP-11`):** catat sesi pada porsi sendiri; menutup **seluruh** ayat porsi → porsi `done` & `collectiveProgressPercent` bergerak (inilah penulis `done` satu-satunya); sesi parsial tetap `taken`; porsi orang lain → `NOT_YOUR_SLOT`; posisi di luar boundary → `422`; `start` mundur dari sesi sebelumnya → `422`; porsi sudah `done` → `RELAY_SLOT_ALREADY_DONE`; grup belum mulai → `GROUP_NOT_STARTED`; idempoten via `requestId`. Rollup ditulis `scope = group` **tanpa** menyentuh streak pribadi; bar analitik (personal+grup) bertumpuk pada hari yang sama.
   - **Perlakuan rencana pribadi (`BR-GROUP-13`):** join dengan `personalPlanAction: pause` menjeda plan pribadi **dan** menghitung kuota jeda paket; `keep` tidak mengubah plan pribadi.
   - **Kuota & downgrade (`BR-GROUP-6`, `BR-GROUP-7`, `BR-GROUP-14`):** Free hanya boleh mengelola 1 grup (ke-2 → `GROUP_HOST_LIMIT_EXCEEDED`), kapasitas Free 5 / Pro 50 (ke-(cap+1) → `GROUP_FULL`). **Downgrade host Pro → Free = grandfather:** grup >1 tetap jalan (tak ada yang diarsipkan/dikeluarkan), pembuatan grup baru diblokir `GROUP_HOST_LIMIT_EXCEEDED`, dan _cap_ anggota grup ber-anggota >5 terkunci di jumlah saat downgrade (anggota baru → `GROUP_FULL`).
   - **Notifikasi (`BR-NOTIF-14`):** event grup masuk kategori `kelompok`, tunduk jam tenang & batas push, diatur lewat satu sakelar kategori `groupEnabled`; tidak ada notif yang menyoroti anggota tertinggal.
   - **Lintas:** race konkurensi cap (anggota ke-(cap+1) ditolak `GROUP_FULL`); mode `estafet` immutable setelah create; mode selain `estafet` ditolak `GROUP_MODE_UNSUPPORTED`; restore grup arsip (`BR-GROUP-9`) — job arsip 90 hari belum diimplementasikan.
5. `make check` (format, vet, full test) hijau tanpa regresi.
6. Handoff payload ke tim mobile Flutter didokumentasikan sebelum staging.

---

## 10. Keputusan Final Parameter Teknis

| #   | Parameter                          | Keputusan                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                              |
| --- | ---------------------------------- | -------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| 1   | Error kuota host                   | **Satu kode**: `GROUP_HOST_LIMIT_EXCEEDED` (422). `GROUP_KHATAM_HOST_PRO_REQUIRED` dipensiunkan/tidak dipakai untuk kasus ini                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                          |
| 2   | Jendela slot jam                   | **05:00–23:00** (18 jam), dibagi rata ke jumlah porsi hari itu (TZ host). Di luar jendela tidak ada giliran                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                            |
| 3   | Tenggat relay                      | **Tepat akhir hari giliran** (23:59:59 TZ host). Langsung `open_for_relay = true`, tanpa kelonggaran                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                   |
| 4   | Kode & token undangan              | Kode tampil **6 karakter base32 tanpa prefix** (32⁶ ≈ 30 bit; `/join` diberi rate limiter ketat); token **32 byte acak URL-safe** (43 karakter base64url), **multi-pakai**, masa berlaku = **`start_date` grup + 7 hari**, disimpan sebagai hash (`token_hash`)                                                                                                                                                                                                                                                                                                                                                                        |
| 5   | Cache kuota host                   | Pakai **cache entitlement existing** `entitlement:user:<id>` (TTL 5–15 menit). Tanpa cache baru                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                        |
| 6   | Job arsip grup idle                | **Worker tersendiri** (pola `reminderjob`/`notificationjob`): ticker **harian**, di-start dari `cmd/api/main.go`. Murni housekeeping DB — tanpa push/notifikasi                                                                                                                                                                                                                                                                                                                                                                                                                                                                        |
| 7   | Mode grup                          | **Immutable** setelah create (v1). Runtime hanya menerima `estafet`; mode lain → `GROUP_MODE_UNSUPPORTED`                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                              |
| 8   | Window join                        | **7 hari pertama sejak `start_date`** (TZ host). Setelah itu join ditolak `INVITE_CLOSED`; komposisi terkunci                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                          |
| 9   | Accept invitation                  | **Langsung masuk** (tanpa approve host), kode **multi-pakai**                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                          |
| 10  | Rekalkulasi anggota baru           | Porsi selesai tetap; **porsi hari ini ke bawah tidak disentuh**; mulai ayat porsi belum-selesai besok; urutan anggota tetap; anggota baru dapat **porsi terakhir di hari-hari akhir**; tidak wajib mengejar bagian lampau                                                                                                                                                                                                                                                                                                                                                                                                              |
| 11  | Perlakuan rencana pribadi          | Saat join user **pilih** `keep` (default) atau `pause`; jeda tunduk kuota paket (`BR-PAUSE`)                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                           |
| 12  | Isolasi data                       | Sesi `scope` `personal`/`group` terpisah; tidak saling menyilang (`BR-GROUP-12`)                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                       |
| 13  | Notifikasi kelompok                | Kategori **`kelompok`** (ke-5); satu sakelar kategori `groupEnabled` (menyala bawaan, semua tier); tunduk jam tenang & kuota kelompok 10/hari; rekalkulasi cukup via halaman grup                                                                                                                                                                                                                                                                                                                                                                                                                                                      |
| 14  | Ubah `targetDate`                  | **Host saja** (`PATCH /groups/{id}`); hanya hari ini ke depan (`BR-CORE-3`)                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                            |
| 15  | Restore grup                       | Endpoint `POST /groups/{id}/restore` (`isArchived:true` → `false`)                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                     |
| 16  | Potongan Detail                    | `relaySlots` = giliran **orang lain** hari ini + giliran (siapa pun, termasuk pemanggil) di hari berikutnya, urut kronologis (total ~5). Porsi pemanggil **hari ini & lewat tenggat** TIDAK ikut `relaySlots` — disajikan di `mySlots`. `mySlots` = array giliran pemanggil `date <= hari ini` yang **belum tuntas** (termasuk porsi lewat tenggat yang diselamatkan), urut tanggal menaik. Porsi `done` **tidak pernah** ikut (baik hari ini maupun lampau) — `mySlots` = "yang masih harus kubaca", bukan riwayat. `openRelayCount` = angka badge. **Bagian terbuka tidak dikirim di Detail** — daftarnya dari §6.4 (`?status=open`) |
| 17  | "Terdekat" porsi terbuka           | Urut **waktu menaik** (paling awal tiba)                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                               |
| 18  | Jendela analitik                   | **30 titik `progress` terakhir**, `rangeStart`–`rangeEnd` konsisten                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                    |
| 19  | Satu grup aktif                    | "Satu" = **keanggotaan yang diikuti** (`GET /groups/me`), bukan hosting. Host Pro boleh kelola beberapa grup; hanya satu yang ia ikuti aktif (§4)                                                                                                                                                                                                                                                                                                                                                                                                                                                                                      |
| 20  | Downgrade Pro → Free               | **Grandfather**: grup tetap jalan, tidak ada anggota dikeluarkan; hanya pertumbuhan dibekukan (buat grup & join baru). _Cap_ anggota dikunci di jumlah saat downgrade (§4.1)                                                                                                                                                                                                                                                                                                                                                                                                                                                           |
| 21  | Jadwal mulai (`startDate`)         | Dipilih saat create; **kosong = hari ini**. Tanggal ke depan → grup terkunci (`isStartLocked`), start manual ditolak `GROUP_START_LOCKED`. Saat tanggal tiba → mulai **otomatis (lazy)** ketika grup dibaca — **hanya** untuk grup berjadwal, dan **berhenti** bila ada pending (host memutuskan). Grup "mulai hari ini" **tak pernah** auto-start. Host boleh **membatalkan jadwal** lebih awal lewat `startNow:true` (§6.5); `start_date` lalu bergeser ke hari ini (window join ikut bergeser). Tidak ada endpoint ubah `startDate`; tak ada scheduler tersendiri                                                                   |
| 22  | Auto-join saat create (`autoJoin`) | `true` = undangan langsung **aktif** (tanpa Terima); `false` (bawaan) = pending. Kandidat yang sudah aktif di grup lain **dilewati total** (di luar kendali host). Melebihi kapasitas paket → SELURUH create ditolak `GROUP_FULL` (tegas, bukan potong senyap). Pencarian pengguna ikut mengecualikan yang sudah bergrup aktif                                                                                                                                                                                                                                                                                                         |

### 10.1 Catatan konsekuensi keputusan

- **Error:** `ErrGroupKhatamHostProRequired` tidak direferensikan runtime (boleh tetap ada di `pkg/apperror` demi kompatibilitas). Pastikan `api-contract.md` & `subscription-feature-spec.md` hanya menyebut `GROUP_HOST_LIMIT_EXCEEDED` untuk kuota host.
- **Jendela jam:** lebar slot = `18 jam / jumlah porsi hari itu`. Contoh 2 porsi/hari → 2 slot @ 9 jam (05:00–14:00, 14:00–23:00). Angka ini murni label; tenggat tetap akhir hari.
- **Worker arsip:** jalankan sekali sehari (mis. 03:00 TZ server), batch query grup dengan `last_activity_at < now() - interval '90 days' AND status = 'active'`, ubah `status = 'archived'`. Tidak menghapus baris apa pun (`BR-CORE-2`, `BR-GROUP-9`).

---

## 11. Mode Khatam Bersama — ditunda

Mode **Khatam Bersama tidak dicakup** dokumen ini **untuk sekarang**. Alasannya:

- UI mode Bersama belum disusun ulang (tata letak "Tujuan hari ini" + "Progres bersama" masih rencana; kode mobile belum mengunci bentuknya).
- Mengunci wire shape untuk UI yang belum final berisiko salah. Lebih baik ditunda sampai UI-nya dikerjakan, lalu ditambahkan ke sini.

**Dampak ke kontrak saat ini:**

- Field `mode` hanya bernilai `"estafet"`; server menolak mode lain → `422 GROUP_MODE_UNSUPPORTED`.
- Endpoint khusus Mode Bersama (`daily-progress`, `GET /groups/:id/daily-progress`), field `targetRange`, `myDailyGoal`, `sharedProgress`, `bersamaToday`/`bersamaAggregate` **tidak** masuk kontrak ini.
- Tabel `group_daily_goals`/`group_daily_completions` **tidak** dibuat.

Ketika mode Bersama dikerjakan nanti, tambahkan: field `targetRange` + `target` di request create, objek `myDailyGoal` + `sharedProgress` di response detail, endpoint `daily-progress`, dan tabel `group_daily_goals`/`group_daily_completions` — beserta blok "Bersama hanya agregat" (tanpa daftar identitas penuntas, `BR-GROUP-3`).

---

## 12. Sinkronisasi Dokumen

Dokumen ini adalah **satu-satunya sumber otoritatif** untuk Khatam Bareng di sisi backend — termasuk bentuk wire shape (§6). Dokumen lain hanya boleh memuat ringkasan + rujukan ke sini, tidak boleh menduplikasi detail teknis:

| Dokumen                                       | Peran                                                   | Aturan                                                                              |
| --------------------------------------------- | ------------------------------------------------------- | ----------------------------------------------------------------------------------- |
| `docs/core/business-rules.md` §5.5            | **Register aturan bisnis (`BR-GROUP-1..14`)**           | Sumber otoritatif teks aturan bisnis; dokumen ini merujuk, tidak menyalin           |
| `docs/core/business-rules.md` §7              | **Aturan pemberitahuan (`BR-NOTIF-1..14`)**             | Notifikasi kelompok merujuk kategori & aturan di sana (`BR-NOTIF-1`, `BR-NOTIF-14`) |
| `docs/core/prd-next-phase.md` §10             | PRD bisnis (masalah, tujuan, kriteria, metrik)          | Latar & kriteria; teks aturan merujuk `business-rules.md` §5.5                      |
| `docs/core/backend-roadmap.md` §12.1          | Ringkasan eksekusi teknis (tahap: estafet lalu bersama) | Ringkas + rujukan ke dokumen ini; tidak menduplikasi skema/wire shape               |
| `docs/core/api-contract.md` §9/§10            | Daftar path & error register                            | Hanya path + baris error; wire shape lengkap ada di §6 dokumen ini                  |
| `docs/core/subscription-feature-spec.md` §4.4 | Matriks Free vs Pro                                     | Hanya aspek paket; detail merujuk ke dokumen ini                                    |
| `docs/core/group-khatam-spec.md`              | **DIHAPUS**                                             | Digantikan sepenuhnya oleh dokumen ini                                              |
| `docs/features/khatam-group-from-mobile.md`   | **DIHAPUS**                                             | Kontrak mobile sudah terserap ke dokumen ini (§6/§7) & `api-contract.md`            |
| `docs/core/subscription-backend-roadmap.md`   | **DIHAPUS**                                             | Digabung ke `docs/core/backend-roadmap.md` (satu-satunya roadmap backend)           |
