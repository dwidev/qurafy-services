# Spesifikasi Fitur dan Ketentuan Langganan Qurafy (Free vs Pro)

**Status Dokumen:** Otoritatif — Sumber tunggal kebenaran spesifikasi fungsional, paket harga, aturan penawaran, perubahan fitur existing, fitur baru, dan pembagian paket Free vs Qurafy Pro.  
**Rujukan Kontrak & Aturan:**
- `docs/core/api-contract.md` (Single source of truth wire request/response/error API)
- `docs/core/backend-requirements.md` (Engineering rules & Clean Architecture)
- `docs/core/prd-core.md` (Aturan inti domain khatam)

---

## 1. Prinsip Dasar & Filosofi Freemium

Qurafy menganut model **freemium berkeadilan** dengan batasan moral dan bisnis yang tegas: **Qurafy tidak menjual ibadah dan tidak menjual isi Al-Qur'an.**

### 1.1 Isi vs Kemampuan
- **Isi (Selalu Gratis Selamanya):** Seluruh teks Al-Qur'an, seluruh terjemahan yang tersedia, tafsir, audio murottal dari seluruh qari, pencarian ayat, serta pengaturan tampilan huruf/tema. Isi ini berasal dari sumber terbuka dan tidak pernah dimasukkan ke dalam paket berbayar.
- **Kemampuan (Boleh Menjadi Pro):** Kelonggaran tanpa kuota produk (unlimited pause), wawasan historis mendalam (retrospektif weekly/monthly/yearly), ketepatan pengingat kontekstual, alat berbagi & ekspor arsip, serta skala kolaborasi kelompok (group khatam). Smart Recovery **bukan** kemampuan Pro: pemulihan jadwal tertinggal gratis untuk semua paket (`MR-1`…`MR-10`).

### 1.2 Garis Merah Mengikat (`MR-1` s/d `MR-21`)

> **Teks lengkap 21 garis merah langganan ada di `docs/core/business-rules.md` §6.** Ringkasannya:
> - **MR-1 s/d MR-10 (Hak Ibadah Pengguna):** menjalankan satu plan aktif sampai selesai, mencatat, dan melihat jadwal hari ini tidak boleh di-paywall; mode jeda & pemulihan wajib tersedia di Free; daftar/detail arsip khatam gratis selamanya; catatan, refleksi, tadabbur tidak boleh dikunci saat langganan berakhir.
> - **MR-11 s/d MR-17 (Siklus Hidup Langganan):** langganan berakhir tidak membatalkan plan aktif atau menghapus session; downgrade tidak membatalkan jeda aktif; satu langganan untuk satu akun tersinkron di seluruh perangkat.
> - **MR-18 s/d MR-21 (Larangan Penyanderaan Data):** fitur yang gratis pada rilis perdana tidak boleh ditarik ke paket berbayar; data ibadah tidak boleh menjadi alat negosiasi atau ancaman kehilangan data.
>
> Detail aturan siklus hidup (MR-11 … MR-21) juga ada di register tersebut.

### 1.3 Detail Aturan Siklus Hidup Langganan

> **Teks lengkap MR-11 … MR-21 ada di `docs/core/business-rules.md` §6.2.** Tidak disalin ulang di sini.

---

## 2. Matriks Pembagian Paket: Free vs Qurafy Pro

Tabel ini menetapkan hak akses, batas angka, dan status penegakan (*enforcement*) di sisi backend:

| Fitur / Operasi | Paket Free | Paket Qurafy Pro | Penegakan Server | Status & Dampak API |
|---|---|---|---|---|
| **Baca Mushaf & Audio Qari** | Penuh (seluruh qari & terjemahan) | Penuh | Lisensi konten standar | Endpoint Quran API tetap publik/terotentikasi standar |
| **Active Khatam Plan** | 1 plan aktif hingga tuntas | 1 plan aktif (sama) | Aturan domain khatam | `GET /plans/active` & `GET /plans/:id/overview` selalu terbuka |
| **Smart Recovery (Jadwal Terlewat)** | **Tanpa kuota** — gratis penuh untuk semua paket | Tanpa kuota produk (*unmetered*) | Tidak ada gating tier (pemulihan adalah hak ibadah, `MR-1`…`MR-10`) | `POST .../regenerate` kirim `operation: "smart_recovery"`. Counter `smart_recovery_count` + `last_smart_recovery_at` tetap dicatat untuk telemetri |
| **Ubah Target Tanggal Biasa** | Bebas sesuai batas logis plan | Bebas | Validasi domain standar | `POST .../regenerate` kirim `operation: "target_change"`. Tidak memakan kuota recovery |
| **Mode Jeda (Pause Plan)** | Max **5 hari/jeda**, 2x/plan, total shift **10 hari** | Tanpa kuota produk (*unmetered*) | Ya, evaluasi batas produk | Free tolak via `PAUSE_*_EXCEEDED`. Pro bebas kuota produk, tetap patuh validasi tanggal logis & anti-abuse |
| **Progress & Status Hari Ini** | Terbuka penuh di Home | Terbuka penuh di Home | Ya | Read model active plan tidak boleh di-gate |
| **Historical Analytics (Weekly/Monthly)** | Terkunci (paywall) | Terbuka penuh | Ya, autoritatif server | `GET /api/v1/analytics` menolak Free dengan `422 ANALYTICS_PRO_REQUIRED` |
| **Yearly Analytics (Tahunan Kalender)** | Terkunci | Terbuka (12 bucket bulan kalender) | Ya, agregasi DB | `GET /api/v1/analytics/yearly?year=YYYY` gated Pro (`422 ANALYTICS_PRO_REQUIRED`) |
| **Arsip Khatam: List & Detail** | Gratis tanpa batas usia/jumlah | Tersedia penuh | Ownership user | `GET /plans?status=completed` & `GET /plans/:id/archive` tetap Free |
| **Arsip Khatam: Ekspor CSV** | Terkunci | Unduh file CSV lengkap | Ya, streaming guard | `GET /plans/archive/export` gated Pro (`422 ARCHIVE_EXPORT_PRO_REQUIRED`) |
| **Arsip Khatam: Share Summary** | Terkunci | Ringkasan pencapaian khatam | Ya, payload guard | `GET /plans/:id/archive/share` gated Pro (`422 ARCHIVE_SHARE_PRO_REQUIRED`) |
| **Pengingat: Frekuensi & Jam Kirim** | 1x sehari, jam default server (cth: 20:00) | Bebas tentukan jam custom (00:00-23:00) | Ya, validasi setting & cron | Free tolak custom send hour (`422 REMINDER_CUSTOM_SEND_HOUR_PRO_REQUIRED`) |
| **Pengingat: Jam Tenang (Quiet Hours)** | Bebas diatur | Bebas diatur | Validasi rentang jam | Terbuka untuk seluruh tier |
| **Pengingat: Kontekstual Weekend & Behind**| Tidak tersedia | Tersedia (opsional dinyalakan) | Ya, filter jenis & cron | Free tolak jenis Pro (`422 REMINDER_TIER_REQUIRED`) |
| **Group Khatam: Host (Buat & Kelola)** | Boleh **1 grup**, maks **5 anggota** | Boleh **beberapa grup**, maks **50 anggota** | Ya, cek kuota host per paket (`BR-GROUP-7`) | `POST /groups` Free melebihi kuota → `422 GROUP_HOST_LIMIT_EXCEEDED` |
| **Group Khatam: Member (Bergabung)** | Gratis & tanpa batas grup | Gratis & tanpa batas grup | Ya, atomik cap anggota | Terbuka untuk Free & Pro via `POST /groups/join`. Penuh → `409 GROUP_FULL` |
| **Weekly Recap (Senin Pagi)** | Tidak ada | Banner in-app setiap Senin pagi | Ya, read-model on-demand | `GET /api/v1/recaps/weekly` gated Pro (`422 WEEKLY_RECAP_PRO_REQUIRED`) |
| **Murottal Background & Lockscreen** | Player hanya saat app aktif | Kontrol audio saat layar mati | Client/native check | Didukung via flag feature key `background_audio` |
| **Share-Card Styles (Ayat/Schedule)** | Template dasar (standar) | Seluruh variasi template premium | Client rendering check | Didukung via flag feature key `share_card_styles` |
| **Profile Pro Badge** | Tidak ada | Lencana Pro aktif di profil | Autoritatif snapshot | Didukung via flag feature key `pro_badge` |
| **Priority Feature Request Review** | Kanal standar | Prioritas triase tim produk | Operasional/triage | Didukung via flag feature key `priority_feature_review` |
| **Tadabbur (Simpanan Baru)** | Max 50 simpanan baru | Tanpa batas simpanan | Ya, counter penambahan | Hanya penambahan baru dibatasi; simpanan lama tetap terbuka penuh (MR-19, MR-20) |
| **Mode Ramadan** | Sasaran Ramadan penuh tanpa batas | Sasaran Ramadan + beberapa sasaran kustom personal | Validasi domain sasaran | Sasaran Ramadan tidak di-paywall |

---

## 3. Spesifikasi Perubahan Fitur Existing

### 3.1 Khatam Tracker — Regenerate & Smart Recovery
- **Tujuan:** Membedakan antara pemulihan jadwal terlewat (*Smart Recovery*) dan pergeseran target khatam biasa (*Target Change*). **Smart Recovery gratis tanpa kuota untuk semua paket** — pemulihan jadwal tertinggal adalah hak ibadah (`MR-1`…`MR-10`) dan tidak boleh di-paywall maupun dibatasi.
- **Perubahan Kontrak (`POST /api/v1/tracker/khatam/plans/:id/regenerate`):**
  - Request body wajib memuat:
    ```json
    {
      "targetDate": "2026-12-31",
      "operation": "smart_recovery" // atau "target_change"
    }
    ```
- **Aturan Bisnis & Penegakan Backend:**
  - Jika `operation == "smart_recovery"`:
    - Tidak ada pemeriksaan tier maupun kuota. Setiap pengguna (Gratis atau Pro) boleh melakukan Smart Recovery kapan saja.
    - Dalam transaksi DB yang sama dengan pembuatan jadwal baru, lakukan: (1) increment atomik counter `smart_recovery_count`, (2) set `last_smart_recovery_at = now()` — keduanya **semata-mata untuk telemetri**, bukan penegakan kuota.
  - Jika `operation == "target_change"`:
    - Berlaku validasi tanggal target standar (`targetDate > today`). Tidak menyentuh counter `smart_recovery_count`.
  - Sesi bacaan yang sudah selesai dan jadwal masa lalu tidak boleh dihapus atau dimutasi.
  - Karena kedua operasi memakai mesin jadwal yang sama (`rebuildSchedule`), tidak ada lagi perbedaan kemampuan antara keduanya; yang tersisa hanyalah semantik niat pengguna.

### 3.2 Khatam Tracker — Mode Jeda & Proteksi Downgrade
- **Tujuan:** Memberikan kelonggaran jeda tanpa kuota produk bagi Pro, menjaga batas longgar namun tetap terukur bagi Free, dan melindungi user yang downgrade di tengah masa jeda.
- **Aturan Batas:**
  - **Free:** Maksimal **5 hari inklusif** per aksi jeda, maksimal 2 kali jeda per plan, dan akumulasi pergeseran target maksimal **10 hari**. Pelanggaran memicu `422 PAUSE_DURATION_EXCEEDED`, `422 PAUSE_COUNT_EXCEEDED`, atau `422 PAUSE_TOTAL_SHIFT_EXCEEDED`.
  - **Pro:** Tidak ada kuota produk (`PauseMaxDays: 0`, `PauseMaxCount: 0`, `PauseMaxTotalShiftDays: 0`). User Pro tetap wajib memenuhi validasi tanggal logis (`endDate >= today`), idempotency, dan rate limit.
  - **Distribusi angka ke klien:** Angka-angka ini **tidak disimpan klien**. Server mengirimnya di `GET /api/v1/me/entitlements` → `limits` (`maxDaysPerPause`, `maxPausesPerPlan`, `maxTotalShiftDays`, `maxRemindersPerDay`), dengan `0` berarti tanpa batas. Klien memakainya untuk batas UX di sheet jeda dan untuk menyusun pesan penolakan, sehingga angka di copy tidak pernah menyimpang dari `pkg/entitlement/limits.go`. Sumber kebenaran tunggal tetap `pkg/entitlement/limits.go`.
- **Proteksi Downgrade (MR-11 & MR-12):**
  - Jika user Pro sedang berada dalam status jeda aktif (`is_paused = true`), lalu status Pro-nya habis (*expired* atau *downgrade*), jeda yang sedang berjalan **tidak dibatalkan secara paksa**. Plan tetap dalam status jeda hingga tanggal `paused_until` tercapai atau di-resume manual oleh user.
  - Aturan batas Free hanya ditegakkan saat user tersebut mencoba mengajukan permohonan jeda *berikutnya*.

### 3.3 Arsip Khatam — Gating Ekspor CSV & Share Summary
- **Tujuan:** Menjadikan ekspor data terstruktur dan ringkasan visual sebagai benefit Pro, sambil menjaga hak membaca histori khatam tetap gratis.
- **Perubahan Endpoint:**
  - `GET /api/v1/tracker/khatam/plans/archive/export`:
    - Wajib memeriksa tier via `TierProvider`.
    - Jika Free, tolak dengan status `422 ARCHIVE_EXPORT_PRO_REQUIRED`.
    - Jika Pro, stream file `text/csv` UTF-8 dengan sanitasi formula injection.
  - `GET /api/v1/tracker/khatam/plans/:id/archive/share`:
    - Memeriksa tier via `TierProvider`. Jika Free, tolak dengan status `422 ARCHIVE_SHARE_PRO_REQUIRED`.
  - `GET /api/v1/tracker/khatam/plans?status=completed` dan `GET /api/v1/tracker/khatam/plans/:id/archive`:
    - **Tetap gratis selamanya** tanpa memeriksa tier.

### 3.4 Pengingat — Custom Send Hour & Validasi Runtime
- **Tujuan:** Pengguna Free menggunakan jam default server, pengguna Pro bebas mengatur waktu optimal membaca.
- **Perubahan Kontrak (`/api/v1/reminders`):**
  - Respons `GET /api/v1/reminders` memisahkan jam yang berlaku dari jam tersimpan: `sendHour` + `sendHourIsCustom` (jam yang berlaku), dan `storedSendHour` + `storedSendHourIsCustom` (jam yang tersimpan pada baris pengguna). Keduanya berbeda hanya setelah downgrade: pilihan custom lama tetap tersimpan (`MR-12`) tetapi tidak berlaku, sehingga pengguna Free melihat jam default sebagai jam berlaku.
  - Pada `PATCH /api/v1/reminders`:
    - Request yang mengirim perubahan `sendHour` di luar jam default konfigurasi server (misal `20:00`) akan diperiksa status tier-nya. Jika Free, tolak dengan status `422 REMINDER_CUSTOM_SEND_HOUR_PRO_REQUIRED`.
    - Request aktivasi jenis reminder `weekend` atau `behind` oleh pengguna Free ditolak dengan status `422 REMINDER_TIER_REQUIRED`.
    - Pengaturan jam tenang (`quietHours`) tetap diizinkan untuk semua tier.
- **Validasi Runtime Worker (`reminderjob`):**
  - Saat scheduler memproses antrean `next_send_at`, worker melakukan evaluasi tier pengguna terkini. Jika pengguna telah kembali ke tier Free namun konfigurasi reminder Pro masih aktif, worker secara otomatis mengabaikan pengiriman reminder jenis Pro tersebut tanpa merusak data setting pengguna.

### 3.5 Analytics — Gating Retrospektif
- **Tujuan:** Mengarahkan pengguna Free pada progres harian aktif di Home, dan menjadikan analisis statistik jangka panjang sebagai benefit Pro.
- **Perubahan Endpoint (`GET /api/v1/analytics`):**
  - Handler memeriksa tier melalui `TierProvider`.
  - Jika tier pengguna adalah `free`, tolak dengan status `422 ANALYTICS_PRO_REQUIRED`.
  - **Jaminan Free:** Endpoint progres aktif `/plans/active` dan `/plans/:id/overview` tidak diproteksi oleh gate ini, sehingga pengguna Free tetap mengetahui pencapaian hari ini, persentase total, dan sisa hari rencana aktifnya.

---

## 4. Spesifikasi Fitur Baru

### 4.1 Entitlement Engine & Read Model Snapshot
- **Tujuan:** Memberikan single source of truth status hak akses yang autoritatif, provider-neutral, dan ter-cache efisien.
- **Model Data PostgreSQL:**
  - Tabel `subscriptions`: mencatat riwayat langganan, status (`active`, `grace`, `expired`, `refunded`, `revoked`), provider (`play_store`, `app_store`, `stripe`, dll), serta masa berlaku `started_at` dan `expires_at`.
  - Tabel `subscription_events`: mencatat event ID eksternal untuk menjamin deduplikasi dan idempoten webhook store.
- **Endpoint Snapshot:** `GET /api/v1/me/entitlements`
  - Respons standar:
    ```json
    {
      "code": "200",
      "message": "success",
      "data": {
        "tier": "pro",
        "status": "active",
        "expiresAt": "2027-01-01T00:00:00Z",
        "cancelAtPeriodEnd": false,
        "features": [
          "analytics_history",
          "archive_export",
          "archive_share",
          "reminder_weekend",
          "reminder_behind",
          "reminder_custom_send_hour",
          "unlimited_pause",
          "group_khatam_host",
          "weekly_recap",
          "background_audio",
          "share_card_styles",
          "pro_badge",
          "priority_feature_review"
        ]
      }
    }
    ```

### 4.2 Yearly Analytics (Analisis Tahunan Kalender)
- **Endpoint:** `GET /api/v1/analytics/yearly?year=YYYY` (Header: `X-Timezone`).
- **Aturan Perhitungan:**
  - Wajib berbasis **tahun kalender penuh** (Januari s/d Desember), bukan all-time.
  - Membaca timezone lokal dari header `X-Timezone` untuk memetakan tanggal sesi tilawah secara presisi.
  - Mengembalikan ringkasan tahunan serta array tepat **12 bucket bulan kalender**.
  - Untuk bulan yang belum berjalan pada tahun saat ini, kembalikan atribut `isAvailable: false` dan metrik bernilai `null` (tidak boleh menganggap hari di masa depan sebagai *missed*).
  - Gated Pro: Mengembalikan `422 ANALYTICS_PRO_REQUIRED` jika dipanggil oleh pengguna Free.

### 4.3 Weekly Recap In-App (Rekap Mingguan Senin Pagi)
- **Endpoint:** `GET /api/v1/recaps/weekly?weekStart=YYYY-MM-DD` (Header: `X-Timezone`).
- **Aturan Teknis:**
  - Bersifat *on-demand in-app banner* yang dipanggil aplikasi Flutter saat dibuka pada hari Senin (tanpa pengiriman push notification FCM pada v1).
  - Parameter `weekStart` wajib merupakan tanggal hari Senin waktu lokal pengguna.
  - Mengagregasikan data tilawah 7 hari pada pekan sebelumnya (Senin s/d Minggu): total durasi menit, jumlah halaman, konsistensi hari aktif, dan pemenuhan target harian.
  - Menyertakan nama plan yang menandai pekan itu: `planName` di level pekan (plan dengan hari terbanyak di pekan tersebut) plus `planName`/`dayNumber`/`totalDays` per hari yang punya jadwal — sehingga banner bisa memberi judul "Rekap pekan ini: Khatam Ramadhan #1".
  - Mengembalikan *explicit empty state* jika tidak terdapat rekaman bacaan pada pekan terkait.
  - Gated Pro: Mengembalikan `422 WEEKLY_RECAP_PRO_REQUIRED`.

### 4.4 Khatam Bareng (Group Khatam) — Dua Mode: Estafet & Khatam Bersama

> **Detail lengkap ada di dokumen otoritatif: `docs/features/khatam-group.md`.** Ringkasan berikut hanya menyangkut aspek paket Free vs Pro.

- **Tujuan:** Menuntaskan bacaan bersama-sama dengan salah satu dari dua mode — **estafet** (bagian dipecah rata lalu dibaca bergiliran menurut jadwal **hari → slot waktu → porsi ayat**) atau **khatam bersama** (host menetapkan satu rentang target, semua anggota membaca rentang yang sama serentak). Tanpa rasa diawasi: kerahasiaan sebagai bawaan, tanpa peringkat. Batas paket **sama untuk kedua mode**.
- **Model Hak Akses (`BR-GROUP-7`):**
  - **Host:** Free boleh mengelola **1 grup dengan maks 5 anggota**; Qurafy Pro boleh mengelola **beberapa grup dengan maks 50 anggota**. Melebihi kuota → `422 GROUP_HOST_LIMIT_EXCEEDED`.
  - **Anggota:** Pengguna Free maupun Pro dapat bergabung secara **gratis dan tanpa batas** menggunakan token undangan yang valid (`BR-GROUP-6`).
- **Batas Kapasitas Atomik:**
  - Batas anggota mengikuti paket host (Free 5 / Pro 50).
  - Pengecekan kuota anggota dan penambahan member baru wajib dijalankan dalam satu transaksi serializable dengan kunci baris database (`FOR UPDATE`) untuk mencegah *race condition* (anggota ke-(cap+1) ditolak `409 GROUP_FULL`).
- **Turun Paket (Pro → Free) = Grandfather (`MR-11`, `MR-12`):** semua grup yang sudah ada **tetap jalan** dan **tidak ada anggota yang dikeluarkan**. Yang dibekukan hanya **pertumbuhan**: host dengan >1 grup tidak bisa membuat grup baru (`422 GROUP_HOST_LIMIT_EXCEEDED`), dan grup yang anggotanya sudah melebihi batas Free dikunci kapasitasnya di jumlah saat downgrade (*high-water mark*) — join baru ditolak `409 GROUP_FULL` sampai jumlahnya turun di bawah *cap*. Tidak ada data yang dihapus/diarsipkan otomatis. Detail: `docs/features/khatam-group.md` §4.1.
- **Sumber Kemajuan (`BR-GROUP-11`):** Porsi ditandai selesai **hanya** dari kemajuan pribadi yang sah (sesi baca app tervalidasi), bukan klaim tombol manual. Baca Quran fisik tetap dicatat sebagai sesi di app.
- **Privasi & Zero-Ranking (`BR-GROUP-1`, `BR-GROUP-3`, `BR-GROUP-5`):**
  - Kemajuan anggota hanya terlihat setelah anggota tersebut **memberi consent** (bawaan tersembunyi).
  - Grup hanya menampilkan persentase kemajuan bersama, ayat tersisa, dan hitungan hari menuju target.
  - Dilarang menyediakan leaderboard, daftar anggota terlambat, atau perbandingan kecepatan tilawah antaranggota.
  - Konten pribadi (catatan tadabbur, refleksi) tidak pernah muncul di tampilan grup.
  - Bergabung atau keluar dari grup tidak memengaruhi active KhatamPlan pribadi (`BR-GROUP-2`, `BR-GROUP-4`, `BR-GROUP-8`).
- **Lifecycle:** Grup tidak aktif selama 90 hari diarsipkan otomatis, dapat dipulihkan, dan tidak pernah dihapus (`BR-GROUP-9`).
- **Daftar Endpoint Group:** lihat `docs/features/khatam-group.md` §6.

---

## 5. Katalog Feature Keys Server

Server mengekspos daftar feature key terstandarisasi untuk dikonsumsi oleh aplikasi klien:

| Feature Key | Deskripsi Kemampuan | Konsumen Utama |
|---|---|---|
| `analytics_history` | Akses tab statistik weekly & monthly | Backend API Guard & Flutter Bloc |
| `archive_export` | Ekspor seluruh riwayat khatam ke file CSV | Backend API Guard |
| `archive_share` | Ringkasan kartu pencapaian khatam | Backend API Guard |
| `reminder_weekend` | Pengingat menjelang akhir pekan (Jumat/Sabtu) | Backend API Guard & Worker |
| `reminder_behind` | Pengingat saat bacaan mulai tertinggal | Backend API Guard & Worker |
| `reminder_custom_send_hour` | Bebas menentukan jam kirim pengingat harian | Backend API Guard |
| `unlimited_pause` | Mode jeda tanpa batas durasi, jumlah, atau pergeseran | Backend Logic Guard |
| `group_khatam_host` | Memperluas host Khatam Bareng ke Pro (beberapa grup & maks 50 anggota; Free dibatasi 1 grup/5 anggota) | Backend API Guard |
| `weekly_recap` | Banner rekap tilawah mingguan setiap Senin pagi | Backend API Guard |
| `background_audio` | Pemutaran audio murottal di latar belakang & layar mati | Flutter Native Audio Player |
| `share_card_styles` | Membuka katalog template kartu ayat/schedule premium | Flutter UI Share Sheet |
| `pro_badge` | Menampilkan lencana Qurafy Pro di profil pengguna | Flutter Profile Header |
| `priority_feature_review` | Penanda prioritas peninjauan umpan balik pengguna | Operasional Customer Support |

### 5.1 Katalog Paket & SKU Toko

Selain feature key, server mengekspos **katalog paket** di `GET /api/v1/subscriptions/plans` (lihat `api-contract.md` §9.1.3). Katalog memuat identitas paket, periode tagihan, daftar feature key, **teks fitur siap tampil** (`featureItems`), dan **SKU tiap toko**, tetapi **bukan harga**.

Setiap paket membawa `featureItems`: daftar `{ title, subtitle }` berbahasa Indonesia yang **siap dirender** di layar paywall. Ini memindahkan copy fitur dari aplikasi ke server, sehingga mengubah kata-kata (mis. "Jeda tanpa batas — Durasi, jumlah, dan pergeseran bebas") cukup lewat deploy server tanpa rilis aplikasi. `featureItems` berbeda dari `features`: yang pertama untuk tampilan, yang kedua untuk gating server. Paket Pro bulanan dan tahunan berbagi `featureItems` yang sama; paket Free punya daftarnya sendiri agar tabel perbandingan dirender penuh dari server.

**Alasan harga tidak ada di server:** dengan penagihan toko (Google Play Billing / StoreKit), harga resmi ditentukan toko dan berbeda per region, mata uang, dan pajak lokal. Klien membaca harga dari SDK toko pada runtime; server hanya menyuplai identitas, fitur, copy, dan SKU. Ini menghindari harga basi dan penolakan review.

Katalog adalah **konstanta kode** (`internal/subscription/entity/catalog.go`), bukan tabel DB: himpunan paket berubah hanya saat SKU baru dirilis ke toko, yang sudah memerlukan rilis aplikasi dan konfigurasi toko. Tidak ada migrasi maupun permukaan admin yang perlu diamankan.

| Paket | Tier | Periode | Play SKU | App Store SKU |
|---|---|---|---|---|
| Free | `free` | — | — | — |
| Qurafy Pro Bulanan | `pro` | `monthly` | `qurafy_pro_monthly` | `qurafy.pro.monthly` |
| Qurafy Pro Tahunan | `pro` | `yearly` | `qurafy_pro_yearly` | `qurafy.pro.yearly` |

_(Catatan: SKU harus **persis** sama dengan yang dikonfigurasi di Play Console dan App Store Connect. SKU yang tidak cocok membuat verifikasi menolak pembelian sah, maka keduanya adalah konstanta bernama, bukan string lepas. Verifikasi pembelian memakai `POST /api/v1/subscriptions/verify` — lihat `api-contract.md` §9.1.4.)_

---

## 6. Standar Penanganan Error & Kode Galat API

Seluruh endpoint protected mengembalikan format error standar dengan HTTP status 422:

| Kode Galat | HTTP Status | Pesan Error Kanonis | Penyebab |
|---|---|---|---|
| `ARCHIVE_EXPORT_PRO_REQUIRED` | 422 | `exporting khatam archive CSV requires Qurafy Pro` | User Free memanggil endpoint export arsip CSV |
| `ARCHIVE_SHARE_PRO_REQUIRED` | 422 | `sharing khatam archive summary requires Qurafy Pro` | User Free memanggil endpoint ringkasan share arsip |
| `REMINDER_CUSTOM_SEND_HOUR_PRO_REQUIRED` | 422 | `custom reminder send hour requires Qurafy Pro` | User Free mencoba menyetel jam kirim di luar default server |
| `REMINDER_TIER_REQUIRED` | 422 | `selected reminder kind requires Qurafy Pro` | User Free mencoba mengaktifkan reminder weekend/behind |
| `ANALYTICS_PRO_REQUIRED` | 422 | `historical analytics requires Qurafy Pro` | User Free memanggil endpoint analitik mingguan/bulanan/tahunan |
| `WEEKLY_RECAP_PRO_REQUIRED` | 422 | `weekly recap requires Qurafy Pro` | User Free memanggil endpoint weekly recap |
| `GROUP_HOST_LIMIT_EXCEEDED` | 422 | `host group quota exceeded for current plan` | Host melebihi kuota grup paketnya (Free dibatasi 1 grup) |
| `GROUP_FULL` | 409 | `group has reached maximum capacity` | Permintaan join saat grup penuh (Free 5 / Pro 50) |
| `GROUP_MODE_UNSUPPORTED` | 422 | `group mode is not supported` | `mode` saat buat grup selain `estafet` (mode `bersama` ditunda) |
| `GROUP_NOT_FOUND` | 404 | `khatam group not found` | Grup tidak ditemukan |
| `GROUP_NOT_MEMBER` | 403 | `caller is not a member of this group` | Pemanggil bukan anggota grup |
| `RELAY_SLOT_ALREADY_TAKEN` | 409 | `relay slot already taken` | Porsi relay sudah dipegang anggota lain |
| `RELAY_SLOT_NOT_OPEN` | 409 | `relay slot is not open` | Mengambil porsi yang belum dibuka |
| `INVITE_CODE_NOT_FOUND` | 404 | `invitation code is invalid` | Kode undangan tidak dikenal |
| `INVITE_CLOSED` | 409 | `invitation is closed` | Undangan ditutup host / window join lewat |
| `INVITE_WINDOW_EXPIRED` | 409 | `invitation window has expired` | Undangan lewat masa berlaku |
| `PURCHASE_RECEIPT_INVALID` | 422 | `purchase receipt could not be verified` | Toko menolak bukti pembelian pada `POST /subscriptions/verify` |
| `PURCHASE_PRODUCT_UNKNOWN` | 422 | `purchase product is not recognised` | `productId` bukan bagian katalog, atau produk hasil verifikasi tidak cocok |
| `PURCHASE_PROVIDER_UNAVAILABLE` | 503 | `purchase provider is not available` | Kredensial provider IAP belum dikonfigurasi atau toko tidak dapat dihubungi |

---

## 7. Perlindungan Privasi & Keamanan Data

1. **Allowlist Data Berbagi:**
   - Payload share card, rekap mingguan, dan data grup dilarang keras menyertakan data pribadi bebas seperti isi refleksi harian (*tadabbur note*), catatan bookmark, atau alasan permohonan jeda (*pause reason*).
2. **Isolasi Rencana Personal:**
   - Kemajuan anggota dalam group khatam hanya diagregasikan sebagai total halaman atau persentase kelompok. Posisi baca pribadi atau detail jadwal harian tidak pernah dibocorkan ke anggota lain tanpa persetujuan eksplisit.
3. **Audit & Log Keamanan:**
   - Tidak pernah mencatat data kartu pembayaran, raw token receipt vendor, token perangkat FCM, atau teks refleksi ke dalam application logs.
4. **Ketahanan Kegagalan (Graceful Failure):**
   - Jika terjadi gangguan (*outage*) pada koneksi ke provider penagihan (Apple App Store / Google Play Store), sistem backend secara aman mempertahankan akses paket Free serta menjamin seluruh riwayat ibadah tetap dapat diakses tanpa hambatan.

---

## 8. Tipe Langganan & Paket Harga

Model monetisasi Qurafy menggunakan kombinasi langganan berulang dan penawaran khusus terbatas:

| Tipe | Harga | Peran & Ketentuan |
|---|---|---|
| **Bulanan** | Rp29.000 / bulan (rentang wajar Rp25.000–Rp39.000) | Pintu masuk berisiko rendah dan harga acuan. Tidak disorot dalam promosi utama. |
| **Tahunan** | Rp199.000 / tahun (setara ±Rp16.600/bulan, diskon ±43%) | **Penawaran utama.** Siklusnya selaras dengan durasi penyelesaian khatam. Disertai **uji coba gratis 7 hari** dengan pemberitahuan sebelum berakhir (MR-13). |
| **Lifetime (Anggota Pendiri)** | Rp699.000 sekali bayar, kuota **terbatas 2.000 pembeli pertama** dalam jendela waktu terbatas | Modal awal dan pengguna awal. Hak mencakup seluruh kemampuan Pro yang tersedia saat pembelian serta pembaruan tanpa batas. Layanan baru berbiaya besar per pengguna dapat diposisikan di luar paket lifetime **dan hal ini dinyatakan sejak awal, bukan setelah pembelian**. |

Ketentuan tambahan:
- Harga sudah memperhitungkan potongan toko aplikasi sebesar 15–30%.
- Harga disesuaikan per wilayah mengikuti ketentuan toko; prinsipnya harus masuk akal bagi pengguna Indonesia, bukan hasil konversi harga negara lain.
- Pembelian di kanal web (jika diaktifkan) dapat memakai payment gateway dengan potongan lebih kecil, namun harga dijaga tetap wajar antar kanal.

### 8.1 Aturan Siklus Hidup & Siklus Penagihan
1. **Masa tenggang 7 hari (grace period) setelah gagal bayar** sebelum hak Pro ditangguhkan (MR-15).
2. Pembatalan renewal bersifat **satu langkah, mudah ditemukan, tanpa perlu menghubungi dukungan** (MR-14). Pembatalan tidak langsung mematikan akses selama periode berbayar belum habis.
3. Pengembalian dana mengikuti ketentuan toko aplikasi, dan Qurafy tidak mempersulit permintaan yang wajar (MR-16).
4. Satu langganan berlaku untuk satu pengguna dan aktif di seluruh perangkat pengguna tersebut (MR-17).

---

## 9. Program Khusus & Perlindungan Sosial

### 9.1 Anggota Pendiri (Founding Member)
Pembeli pada 2.000 kuota lifetime pertama mendapatkan:
- Penanda khusus di profil dan arsip khatam.
- Hak suara atas arah pengembangan fitur.
- Penanda ini tidak pernah diberikan lagi setelah jendela kuota ditutup.

### 9.2 Sponsor & Sedekah Langganan
Jalur bagi pengguna mampu untuk **membiayai langganan Pro pengguna lain** yang tidak mampu, dengan aturan ketat:
1. **Penerima tidak pernah diumumkan**, tidak masuk daftar terbuka, dan tidak diberi penanda yang menandai keadaannya.
2. **Pemberi tidak menerima keuntungan fungsional apa pun** selain catatan pribadi bahwa ia telah bersedekah — tanpa badge publik yang bersifat pamer.
3. Program ini **tidak boleh menjadi cara tidak langsung untuk mendiskon harga** paket Pro.

### 9.3 Keringanan bagi yang Tidak Mampu
Tersedia mekanisme permohonan keringanan, termasuk untuk penuntut ilmu. Kriteria dan batasnya diputuskan sekali dan dijalankan konsisten, bukan dinilai kasus per kasus tanpa pedoman.

---

## 10. Etika Momen Penawaran (Anti-Guilt-Trip)

### 10.1 Momen yang Diizinkan
- Setelah pengguna menyelesaikan target hariannya.
- Setelah pengguna menyelesaikan satu khatam penuh.
- Setelah pengguna memakai Qurafy dengan tekun selama beberapa pekan.
- Saat pengguna menyentuh batas paket gratis, dengan penjelasan tenang dan pilihan untuk tidak melanjutkan.

### 10.2 Momen yang Dilarang Keras
> **Dilarang menawarkan langganan saat pengguna sedang menjalani hari terlewat (*missed*), saat pengguna baru saja menjeda rencananya, atau saat pengguna sedang membuka catatan dan refleksinya.** Menawarkan pada momen itu adalah memanfaatkan kesulitan pengguna.

### 10.3 Aturan Tambahan
1. Tawaran selalu dapat ditutup, dan penutupan itu dihormati untuk jangka waktu yang wajar.
2. Tawaran tidak pernah muncul sebagai penghalang yang menutupi bacaan mushaf.
3. Tawaran tidak muncul lebih dari satu kali dalam satu sesi.
4. Dilarang menampilkan hitungan waktu yang menakut-nakuti menjelang berakhirnya langganan (MR-21).

---

## 11. Metrik Monetisasi & Definisi Berhasil

| Metrik | Arti | Sasaran Awal |
|---|---|---|
| Tingkat konversi ke Pro | Pengguna aktif yang berlangganan | 2–5% pada tahun pertama |
| Bauran paket | Perbandingan tahunan terhadap bulanan | Tahunan di atas 60% dari pembeli |
| Tingkat berhenti tahunan | Perpanjangan yang tidak dilanjutkan | Di bawah 35% per tahun |
| Nilai seumur pengguna (LTV) | Pendapatan rata-rata per pengguna | Melebihi biaya akuisisi minimal 3 kali |
| Rasio pembatalan di tengah khatam | Pembatalan saat rencana berjalan | Dipantau ketat sebagai indikator ketidaknyamanan |
| Tingkat penggunaan kemampuan Pro | Kemampuan Pro yang benar-benar dipakai | Kemampuan dengan pemakaian rendah dievaluasi, bukan ditambah |

**Definisi Berhasil:** Pro berhasil jika pengguna yang membayar merasa mendapat kemudahan yang nyata, perpanjangan tahunan sehat, dan **tidak ada satu pun pengguna gratis yang merasa Qurafy menghalangi ibadahnya**.

Ukuran kegagalan yang paling penting bukan pendapatan yang rendah, melainkan munculnya kesan bahwa Qurafy mengunci Al-Qur'an di balik pembayaran.

