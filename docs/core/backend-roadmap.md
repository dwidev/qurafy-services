# Qurafy Backend — Roadmap

**Rujukan:** `docs/core/prd-core.md` (produk & business rules inti), `docs/core/prd-next-phase.md` (fitur fase berikutnya), `docs/core/subscription-feature-spec.md` (langganan), `docs/core/backend-requirements.md` (engineering rules & arsitektur), `docs/core/backend-tech-stack.md` (package list).

Urutan pengerjaan mengikuti dependency alami: infra dasar → auth (semua endpoint butuh ini) → quran proxy (dipakai reader & khatam) → khatam core (fitur utama) → hardening. Selaras `docs/core/prd-core.md` §4 (di luar cakupan MVP) dan §11 (arah berikutnya).

---

## 1. Tujuan Proyek

Backend ini adalah service inti untuk aplikasi Qurafy. Cakupan MVP:

1. Auth
2. Quran proxy/cache
3. Khatam tracker

Cakupan setelah MVP diperluas mengikuti `docs/core/prd-next-phase.md`: pengingat, mode jeda, arsip khatam, kartu ayat, khatam bareng, mode Ramadan, dan langganan Qurafy Pro (`docs/core/subscription-feature-spec.md`). Rencana teknisnya ada di §10 sampai §13.

Prinsip utamanya:

- Clean Architecture per domain (struktur folder lengkap: `docs/core/backend-requirements.md` §3.1)
- Business rule divalidasi di usecase, bukan hanya di handler
- PostgreSQL sebagai source of truth
- Redis untuk cache dan idempotency
- SQL type-safe dengan `sqlc`
- Migrations versioned dengan `goose`

PRD menegaskan alur produk berikut:

- login Google melalui Firebase Authentication untuk MVP
- reader Quran sebagai proxy/cache, bukan source of truth
- satu active khatam plan per user
- daily schedule dari starting position ke target date
- regenerate tanpa menghapus histori
- backend adalah source of truth untuk progress dan completion

Business rule lengkap dan cara enforce-nya ada di `docs/core/backend-requirements.md` §2 — checklist singkatnya juga tercermin di item-item Phase 3 & 4 di bawah.

---

## 2. Phase 0 — Foundation & Infra

- [x] Init repo, Go module, folder structure sesuai `docs/core/backend-requirements.md` §3.1
- [x] Setup `pgx` connection pool + config loading dari env
- [x] Setup Redis client
- [x] Setup migration tool (`goose`), jalankan migration awal: `users`, `user_settings`
- [x] Structured logger (`slog`) + middleware request logging
- [x] Error response format standar (`httpresponse` package) sesuai format error di `docs/core/api-contract.md` §10
- [x] Health check endpoint (`GET /healthz`)
- [x] Docker Compose untuk local dev (Postgres + Redis)

**Exit criteria:** service bisa jalan lokal, connect ke DB & Redis, health check hijau.

---

## 3. Phase 1 — Auth

- [x] Migration: `refresh_tokens`
- [x] Firebase ID token verification untuk Google Sign-In
- [x] `POST /api/v1/auth/google` — verify token, find-or-create user, issue access + refresh token
- [x] `POST /api/v1/auth/refresh` — validasi refresh token, rotate, issue access token baru
- [x] `POST /api/v1/auth/logout` — revoke refresh token, blacklist access token di Redis
- [x] JWT middleware (validasi access token di setiap protected route)
- [x] Unit test: token issuance, refresh rotation, blacklist check

**Exit criteria:** Flutter app bisa login via Google, dapat token, dan token divalidasi di protected endpoint dummy.

---

## 4. Phase 2 — Quran Proxy & Cache

- [x] Quran API client (`pkg/quran`) untuk Quran.com API v4
- [x] `GET /api/v1/quran/chapters`
- [x] `GET /api/v1/quran/chapters/:chapter/verses`
- [x] `GET /api/v1/quran/juz/:juz/verses`
- [x] `GET /api/v1/quran/schedules/:id/verses` (aggregator ayat schedule via VersesByRange — single call range query, cached di Redis `quran:range:<from>:<to>` TTL 6 jam)
- [x] Redis cache layer (cache-aside pattern) untuk semua endpoint di atas, sesuai TTL di `docs/core/backend-requirements.md` §5
- [x] Fallback behavior kalau Quran API eksternal down (return cached data kalau ada, error jelas kalau tidak ada cache)

**Exit criteria:** Reader page di Flutter bisa render konten Quran lewat backend, response kedua dst lebih cepat karena cache.

> **Catatan perkembangan:** fase ini sudah **digantikan**. Konten Al-Qur'an kini disalin ke PostgreSQL lokal (migration `0008` dan `0009`, seeder `cmd/seed_quran`), sehingga tidak ada lagi ketergantungan ke API Quran Foundation saat runtime. Panggilan ke API eksternal hanya terjadi di dalam seeder, bukan di jalur pembaca. Lihat `docs/quran/quran-migration-roadmap.md`.

---

## 5. Phase 3 — Khatam Core (Fitur Utama)

Ini bagian paling kritis — ikuti business rules §2 di `docs/core/backend-requirements.md` dengan ketat, test dulu sebelum lanjut ke endpoint berikutnya. Migration plan & prinsip schema: `docs/core/backend-requirements.md` §4.

- [x] Migration: `khatam_plans`, `plan_schedules`, `reading_sessions`, `idempotency_keys`
- [x] Entity + `ReadingPosition` value object (enriched dengan surah name/juz dari static metadata)
- [x] Static Quran metadata (`pkg/quran/metadata.go`) — 114 surah, page→surah/juz lookup, tanpa dependency ke external API
- [x] Usecase: **generate schedule** dari starting position + target date (pembagian halaman rata, enriched surah_name per schedule)
- [x] `POST /api/v1/tracker/khatam/plans` — create plan (enforce active plan constraint §2.1)
- [x] `GET /api/v1/tracker/khatam/plans/active`
- [x] `GET /api/v1/tracker/khatam/plans/:id`
- [x] `GET /api/v1/tracker/khatam/today`
- [x] `GET /api/v1/tracker/khatam/plans/:id/schedules`
- [x] `GET /api/v1/tracker/khatam/plans/:id/overview` — aggregate read model (progress, today, full schedule list, consistency) untuk Plan Detail screen (`docs/core/prd-core.md` §6.13, `docs/core/api-contract.md` §3.5)
- [x] `POST /api/v1/tracker/khatam/schedules/:id/sessions` — start/tambah reading session
- [x] `POST /api/v1/tracker/khatam/schedules/:id/complete` (validasi hard boundary §2.2, transaction atomic §2.5)
- [x] `POST /api/v1/tracker/khatam/plans/:id/regenerate` (resume dari posisi bacaan terakhir, bukan dari awal plan)
- [x] `POST /api/v1/tracker/khatam/plans/:id/cancel`
- [x] Background job/lazy-check: tandai schedule `missed` setelah tanggal lewat tanpa completion

**Exit criteria:** end-to-end flow Flutter (create plan → lihat jadwal harian → baca → complete → lihat progress → regenerate) berfungsi penuh lewat backend asli, semua business rule punya test yang lolos.

---

## 6. Phase 4 — Settings, Tests & Polish

- [x] `GET /api/v1/settings`
- [x] `PATCH /api/v1/settings`
- [x] Rate limiting middleware untuk endpoint sensitif (auth, complete)
- [x] Review semua error response — pastikan konsisten dengan format di `docs/core/api-contract.md` §10
- [x] Enhanced Error Logging & Tracing — log detail error & error origin di level internal/middleware untuk mempermudah debugging
- [x] Redis Idempotency Enforcement — deduping `request_id` via Redis di usecase session/completion
- [x] Refactor usecase modular (khatam, auth, quran, settings) — pecah file per concern di bawah struct Service tunggal
- [x] Unit tests untuk business rules §2:
  - [x] Unit test: schedule generation engine (§2.8)
  - [x] Unit test: active plan constraint (§2.1)
  - [x] Unit test: hard boundary validation (§2.2)
  - [x] Unit test: transaction atomic & auto-complete plan (§2.5, §5.9)
  - [x] Unit test: idempotency via `request_id` (§2.6)
  - [x] Unit test: regenerate history immutability (§2.4)
- [ ] Integration test DB & Load test (opsional)
- [ ] Load test dasar untuk endpoint yang paling sering dipanggil (`today`, `quran/pages`)

**Prinsip testing:** mock repository untuk unit test usecase, database nyata (`testcontainers-go`) hanya untuk integration test — lihat `docs/core/backend-tech-stack.md` §6.

**Exit criteria:** MVP backend siap dipakai bareng Flutter app untuk internal testing/beta.

---

## 7. Definition of Done (MVP)

Backend dianggap siap MVP jika:

- struktur folder mengikuti architecture target (`docs/core/backend-requirements.md` §3.1)
- auth, Quran proxy/cache, dan Khatam core sudah berjalan
- semua rule bisnis kritikal (`docs/core/backend-requirements.md` §2) punya test
- Docker dev environment dapat dijalankan
- config, logging, centralized error response via `pkg/apperror`, dan middleware dasar konsisten
- tidak ada data sensitif yang di-log

---

## 8. Eksplisit TIDAK Dikerjakan

Sesuai `docs/core/prd-core.md` §4 dan `docs/core/prd-next-phase.md` §1.4 — jangan mulai kerjakan sampai ada keputusan eksplisit:

- Hifz/memorization endpoints
- Habit tracker endpoints
- Khatam Scan (OCR)
- Unduhan untuk luring (teks maupun audio)
- Qadha / pilihan cara menyusul bacaan — ditunda (`docs/core/prd-next-phase.md` §7)
- Pengingat yang berdiri sendiri di luar rencana khatam

Butir berikut **sudah selesai dikerjakan setelah MVP** sehingga tidak lagi menjadi larangan: Notes/Favorites (`internal/savedverse`, migration `0010`), analytics & streak aggregation (`internal/analytics`, migration `0011`), audio streaming/recitations, dan schedule reflections (migration `0013`).

---

## 9. Cara Kerja Setelah MVP

Roadmap fase 0–4 di atas sudah selesai. Fase berikutnya mengikuti `docs/core/prd-next-phase.md`, dengan aturan kerja berikut:

1. **Satu dokumen kebutuhan teknis pasca-MVP**, bukan satu dokumen per fitur. Dokumen itu dibuat setelah PRD bisnisnya disetujui, dan menjadi rujukan sebelum kode ditulis.
2. **Alur kerja tetap:** PRD bisnis (`docs/core/prd-core.md`, lalu `docs/core/prd-next-phase.md`) → aturan teknis (`docs/core/backend-requirements.md`) → kontrak (`docs/core/api-contract.md`) → implementasi.
3. **Setiap aturan bisnis yang tersentuh wajib punya test pada PR yang sama.** ID-nya sudah ditetapkan: `BR-REM`, `BR-PAUSE`, `BR-ARCH`, `BR-SHARE`, `BR-GROUP`, `BR-RMD`, dan `MR` untuk aturan langganan.
4. **Perubahan skema selalu migration baru** (up + down), tidak pernah mengedit migration yang sudah jalan.
5. **Aturan inti `docs/core/backend-requirements.md` §2 tetap mengikat** dan hanya boleh diperluas.
6. **Hak akses diperiksa per kemampuan, bukan per peran global** — supaya garis merah `docs/core/subscription-feature-spec.md` §4 tidak mungkin dilanggar tanpa sengaja.

> **Fase A adalah penghalang rilis.** Qurafy Pro dirilis bersamaan dengan rilis perdana, sehingga Pengingat, Mode Jeda, dan Arsip Khatam harus selesai sebelum aplikasi dirilis — bukan sesudahnya.

---

## 10. Phase 5 — Fase A: Pengingat, Mode Jeda, Arsip Khatam

### 10.1 Pengingat Harian

Aturan: `BR-REM-1` … `BR-REM-11` (`docs/core/prd-next-phase.md` §5.4), ditambah `BR-PAUSE-11` (`docs/core/prd-next-phase.md` §6.4) yang ditunda saat Mode Jeda.

- [ ] Migration: `user_reminder_settings` (zona waktu, jam kirim, jam tenang, izin tetap diingatkan saat jeda — satu baris per pengguna), `user_reminders` (jenis pengingat, aktif, waktu kirim berikutnya — satu baris per jenis), `user_devices` (token push per perangkat), `reminder_logs` (terkirim, dibuka — untuk metrik `BR-REM-11`)
- [ ] Penjadwal pengirim harian + dedup harian di Redis (`BR-REM-2`, `BR-REM-10`)
- [ ] Penanganan jam tenang: geser ke waktu terdekat yang diizinkan, atau batalkan (`BR-REM-4`)
- [ ] Pengingat kontekstual Pro: menjelang akhir pekan dan saat bacaan mulai tertinggal, wajib dinyalakan satu per satu (`BR-REM-3`)
- [ ] Pengingat berhenti saat rencana dijeda, selesai, atau dibatalkan (`BR-REM-8`)
- [ ] Pesan kembali tepat satu kali saat jeda berakhir (`BR-PAUSE-11`)
- [ ] Penghentian satu langkah dari dalam pengingat (`BR-REM-6`)
- [ ] Endpoint `/api/v1/reminders` sesuai `docs/core/api-contract.md` §4
- [ ] Unit test seluruh `BR-REM` dan `BR-PAUSE-11`

> **Catatan desain:** dua keputusan menyimpang dari teks asli bagian ini, keduanya dibahas di `docs/features/post-mvp-technical-requirements.md` §2.
>
> 1. **Skema menjadi empat tabel.** Kolom tingkat-pengguna (zona waktu, jam kirim, jam tenang) dipisah ke `user_reminder_settings` alih-alih diduplikasi di tiap baris jenis, karena satu nilai yang hidup di beberapa baris akan melenceng tanpa error. `sendHour` juga tingkat-pengguna, bukan per jenis, mengikuti PRD §5.3 ("Pengguna memilih **satu jam**").
> 2. **Ada penjadwal, berjalan di dalam proses `api`.** Bagian ini semula berbunyi "scheduler pengirim harian per zona waktu"; §2.6 mencatat pembalikan pilihan "tidak ada scheduler" beserta alasannya, syarat keluarnya, dan penegasan bahwa Mode Jeda tetap tanpa scheduler. Pengelompokan memakai `next_send_at` per pengguna, bukan per zona waktu, karena sekaligus menyerap pergeseran jam tenang.

### 10.2 Mode Jeda

Aturan: `BR-PAUSE-1` … `BR-PAUSE-12` (`docs/core/prd-next-phase.md` §6.4).

- [x] Migration: kolom penanda jeda pada `khatam_plans` + tabel `plan_pauses` (mulai, selesai, urutan jeda, pergeseran target)
- [x] `POST /api/v1/tracker/khatam/plans/:id/pause` — wajib tanggal selesai (`BR-PAUSE-4`), validasi batas per paket (`BR-PAUSE-5`, `BR-PAUSE-6`)
- [x] `POST /api/v1/tracker/khatam/plans/:id/resume` — jadwal disusun ulang dari posisi bacaan terakhir yang terekam (`BR-PAUSE-3`)
- [x] Rencana yang dijeda tetap satu-satunya rencana aktif; partial unique index tidak berubah (`BR-PAUSE-2`)
- [x] Rentetan hari dibekukan selama rentang jeda pada perhitungan analytics (`BR-PAUSE-7`)
- [x] Riwayat lampau tidak tersentuh oleh jeda maupun resume (`BR-PAUSE-1`, `BR-PAUSE-9`)
- [x] Unit test seluruh `BR-PAUSE`, termasuk uji khusus riwayat tidak berubah

> **Catatan pengerjaan (Mode Jeda):** kebutuhan teknisnya ada di `docs/features/post-mvp-technical-requirements.md` §1, kontraknya di `docs/core/api-contract.md` §3.13 & §3.14. Tiga hal yang perlu diketahui:
>
> 1. **`BR-PAUSE-11` masih terbuka** (pengingat dihentikan selama jeda, diganti satu pesan saat jeda berakhir, kecuali pengguna memilih tetap diingatkan) karena fitur pengingat belum ada. Keadaan jeda sudah dapat dibaca dari `khatam_plans.paused_until` dan `plan_pauses`, sehingga fitur pengingat tinggal menghormatinya. **Ketiga klausanya dilunasi pada §10.1**, dan kebutuhan teknisnya sudah tertulis di `docs/features/post-mvp-technical-requirements.md` §2.9.
> 2. **Resume berjalan malas** pada jalur baca saat `paused_until` sudah lewat tanggal, mengikuti pola `MarkPastMissed`; tidak ada scheduler.
> 3. **Alasan jeda opsional** (`reasonCode` + `reasonNote`, migrasi `0015`): jeda tetap sah tanpa alasan, kode dibatasi himpunan tetap, dan catatan disimpan sebagai teks biasa sehingga tidak boleh masuk log.
> 4. **Batas paket dibaca lewat `pkg/entitlement`** dengan bawaan Gratis. Batas Pro (`LimitsFor(entitlement.TierPro)`) sudah ada dan teruji, tetapi belum ada cara pengguna menjadi Pro sampai fase langganan.

### 10.3 Arsip Khatam

Aturan: `BR-ARCH-1` … `BR-ARCH-8` (`docs/core/prd-next-phase.md` §8.4).

- [ ] Read model arsip: tanggal mulai/selesai, hari, detik baca, halaman mushaf unik, surah awal, posisi/sumber awal, dan adjustment count (`BR-ARCH-8`; count legacy `null` bila tak diketahui)
- [ ] `GET /api/v1/tracker/khatam/plans?status=completed` — daftar completed milik pengguna, gratis tanpa batas
- [ ] `GET /api/v1/tracker/khatam/plans/:id/archive` — ringkasan + history per hari dan sesi dalam satu response, gratis
- [ ] `GET /api/v1/tracker/khatam/plans/archive/export` — ekspor CSV seluruh ringkasan dan history sesi, gratis (`BR-ARCH-5`)
- [ ] `GET /api/v1/tracker/khatam/plans/:id/archive/share` — payload ringkasan aman untuk native share sheet; Pro saja, tanpa render gambar/link server
- [ ] Persist adjustment count baru secara atomik pada regenerate, pause, dan resume; migration meninggalkan nilai historis `NULL`
- [ ] Statistik lanjutan, laporan perjalanan/tahunan Pro di luar cakupan tahap ini (bergantung pada pemeriksaan hak akses di §13)
- [ ] Cap khatam hanya pada plan completed dengan completion timestamp valid; tidak ada tanggal fallback (`BR-ARCH-6`)
- [ ] Unit test seluruh `BR-ARCH`, termasuk kepemilikan, halaman unik, ekspor, paket, dan privasi

**Exit criteria Fase A:** pengguna dapat diingatkan pada jam pilihannya, menjeda dan melanjutkan rencana tanpa kehilangan satu pun riwayat, dan melihat arsip khatamnya. Seluruh aturan `BR-REM`, `BR-PAUSE`, `BR-ARCH` punya test yang lolos.

---

## 11. Phase 6 — Fase B: Kartu Ayat untuk Berbagi

Aturan: `BR-SHARE-1` … `BR-SHARE-10` (`docs/core/prd-next-phase.md` §9.4).

- [ ] Payload kartu ayat: teks ayat utuh, nomor ayat, nama surah, dan sumber terjemahan — dibaca dari data lokal, bukan diketik pengguna (`BR-SHARE-1`, `BR-SHARE-2`, `BR-SHARE-4`, `BR-SHARE-8`)
- [ ] Penguncian teks dan sumber pada payload, sehingga tidak ada kartu yang dapat dibuat tanpa melewatinya (`BR-SHARE-3`)
- [ ] Varian tampilan dan tanda air menurut paket (`BR-SHARE-9`)
- [ ] Pemastian catatan tadabbur dan refleksi tidak pernah ikut pada payload (`BR-SHARE-6`)
- [ ] Pemeriksaan kebenaran teks dan sumber sebagai syarat rilis, sebelum pekerjaan tampilan
- [ ] Unit test seluruh `BR-SHARE`

**Exit criteria Fase B:** setiap kartu yang dihasilkan memuat ayat utuh beserta sumbernya, dan ayat pada kartu identik dengan ayat pada pembaca.

---

## 12. Phase 7 — Fase C: Khatam Bareng & Mode Ramadan

### 12.1 Khatam Bareng

Aturan: `BR-GROUP-1` … `BR-GROUP-11` (`docs/core/prd-next-phase.md` §10.4).

- [ ] Migration: `khatam_groups`, `group_members`, `group_assignments`, `group_invites`
- [ ] Endpoint: buat kelompok, undang dan gabung, keluar, detail beserta kemajuan bersama
- [ ] Persetujuan keterlihatan per anggota, **bawaan tertutup** (`BR-GROUP-1`)
- [ ] Tidak ada query yang menghasilkan urutan atau peringkat anggota; larangan dibuktikan dengan test (`BR-GROUP-3`)
- [ ] Keluar kelompok tidak menyentuh riwayat bacaan pribadi (`BR-GROUP-2`)
- [ ] Kelompok tidak dapat mengubah rencana pribadi anggota (`BR-GROUP-4`)
- [ ] Batas jumlah kelompok dan kapasitas anggota per paket (`BR-GROUP-6`, `BR-GROUP-7`)
- [ ] Anggota baru mengikuti bagian yang tersisa, bagian yang belum tersentuh dihitung ulang (`BR-GROUP-10`)
- [ ] Job arsip otomatis setelah 90 hari tanpa kegiatan, dapat dipulihkan, tidak pernah dihapus (`BR-GROUP-9`)
- [ ] Unit test seluruh `BR-GROUP`

### 12.2 Mode Ramadan

Aturan: `BR-RMD-1` … `BR-RMD-11` (`docs/core/prd-next-phase.md` §11.4).

- [ ] Utilitas kalender Hijriah: acuan bawaan penetapan pemerintah, peralihan gratis (`BR-RMD-9`)
- [ ] Deteksi rentang Ramadan dan penawaran target satu juz per hari sebagai pilihan (`BR-RMD-1`, `BR-RMD-2`)
- [ ] Sasaran tersimpan: sasaran Ramadan tanpa batas untuk semua paket, sasaran lain sebagai kemampuan Pro (`BR-RMD-6`, `BR-RMD-7`)
- [ ] Perubahan target tidak membuat rencana kedua (`BR-RMD-4`)
- [ ] Frekuensi pengingat tidak naik selama Ramadan (`BR-RMD-5`)
- [ ] Alur pasca-Ramadan: lanjutkan atau tutup dengan baik, tanpa kehilangan apa pun (`BR-RMD-8`)
- [ ] Ringkasan Ramadan tetap dapat dibuka setelah Ramadan berakhir (`BR-RMD-11`)
- [ ] Unit test seluruh `BR-RMD`

**Exit criteria Fase C:** kelompok khatam berjalan tanpa satu pun tampilan yang memeringkat atau membocorkan catatan pribadi; mode Ramadan dapat dipakai dan ditinggalkan tanpa menghapus apa pun.

---

## 13. Phase 8 — Fase D: Qurafy Pro

Aturan: `MR-1` … `MR-21` (`docs/core/subscription-feature-spec.md` §4 dan §7). **Dirilis bersamaan dengan rilis perdana**, sehingga fase ini berjalan bersamaan dengan Phase 5 dan bukan setelahnya.

- [ ] Dokumen kebutuhan teknis langganan: katalog paket, validasi struk toko aplikasi, siklus hidup langganan
- [ ] Migration: `subscriptions`, `subscription_events`, `user_entitlements` (atau bentuk setara), `lifetime_grants` untuk kuota Anggota Pendiri
- [ ] Validasi pembelian dari toko aplikasi + penerimaan pemberitahuan pembaruan, pembatalan, dan gagal bayar
- [ ] Pemeriksaan hak akses **per kemampuan**, bukan per peran global, sehingga kemampuan gratis tidak mungkin ikut tertutup (`MR-1` … `MR-10`, `MR-18`)
- [ ] Uji coba 7 hari, masa tenggang 7 hari, pembatalan satu langkah, pemberitahuan sebelum uji coba berakhir (`MR-13` … `MR-17`)
- [ ] Uji khusus: langganan berakhir di tengah rencana tidak menghentikan apa pun (`MR-11`)
- [ ] Uji khusus: turun paket tidak menghapus data; catatan lama tetap dapat dibuka (`MR-12`, `MR-19`, `MR-20`)
- [ ] Batas yang mengikat: jeda, pengingat, kelompok, simpanan tadabbur (`docs/core/subscription-feature-spec.md` §6.7)
- [ ] Pemeriksaan hak akses untuk wawasan mendalam dan laporan (`docs/core/subscription-feature-spec.md` §6.4)
- [ ] Penegakan larangan: tidak ada jalur yang menahan data pengguna karena status langganan (`MR-21`)
- [ ] Unit test seluruh aturan `MR` yang bersifat teknis

**Exit criteria Fase D:** hak akses Pro berjalan tanpa satu pun kemampuan gratis ikut tertutup, dan perjalanan khatam pengguna tidak pernah terhenti karena langganan berakhir.

---

## 14. Phase 9 — Fase E: Pusat Pemberitahuan

Aturan: `BR-NOTIF-1` … `BR-NOTIF-12` (`docs/core/prd-next-phase.md` §12.4). **Ketergantungan kerasnya hanya Fase A**, karena ia memakai ulang tabel perangkat, mesin jam tenang, dan kanal pengiriman yang sudah dibangun di §10.

- [ ] Prasyarat: ekstraksi `Sender`, `PushMessage`, `PushResult`, dan `FCMSender` dari `internal/reminder/` ke `pkg/push/`, dengan commit sendiri sehingga job pengingat tetap hijau (`AGENTS.md` §2.5)
- [ ] Migration: `notification_items` (kategori, jenis, judul, badan, `payload`, `source_id`, `dedup_key`, `read_at`, keadaan push — satu baris per pengguna per pemberitahuan), `daily_verses` (satu baris per tanggal), `notification_preferences` (sakelar dan penjadwalan hikmah — satu baris per pengguna)
- [ ] Proyeksi pengingat: setiap pengingat berstatus `sent` menulis satu baris daftar, best-effort, tanpa pernah menahan jalur pengiriman (`BR-NOTIF-2`)
- [ ] Pemilihan mutiara ayat: kolam kandidat tersaring panjang, rotasi modulo yang menghabiskan satu putaran penuh sebelum mengulang, dan pembekuan hasil per tanggal (`BR-NOTIF-5`, `BR-NOTIF-6`)
- [ ] Pencapaian: emisi inline setelah commit untuk khatam selesai dan rencana pertama, lewat adapter di `cmd/api` (`BR-NOTIF-7`)
- [ ] Pencapaian: pass rekonsiliasi untuk ambang rentetan hari dan juz, dibaca dari keadaan yang sudah commit (`BR-NOTIF-7`)
- [ ] Batas atas push sistem satu per hari lokal, dengan pencapaian yang melewatinya tetap tercatat di daftar (`BR-NOTIF-8`)
- [ ] Jam tenang berlaku untuk seluruh push; mutiara ayat dijadwalkan ulang, pencapaian ditahan lalu dikirim (`BR-NOTIF-9`)
- [ ] Job pengirim sendiri dengan dua irama dan dua kunci, diluncurkan setelah `shutdownCtx` ada (`BR-NOTIF-8`, `BR-NOTIF-9`)
- [ ] Sakelar mutiara ayat aktif bawaan, dapat dimatikan satu langkah dari dalam pemberitahuannya sendiri (`BR-NOTIF-10`)
- [ ] Lint bahasa atas seluruh katalog teks: tanpa kata menyalahkan, tanpa jumlah kegagalan, tanpa perbandingan, tanpa ajakan berlangganan (`BR-NOTIF-3`, `BR-NOTIF-11`)
- [ ] Retensi: pemangkasan baris pemberitahuan berumur lebih dari 90 hari, tidak pernah menyentuh catatan pengingat, riwayat bacaan, catatan, maupun refleksi (`BR-NOTIF-12`)
- [ ] Endpoint `/api/v1/notifications` sesuai `docs/core/api-contract.md` §5
- [ ] Unit test seluruh `BR-NOTIF`, ditambah test mesin keputusan pengingat yang belum bertes (`§10.1`)

> **Catatan keputusan:** tiga hal menyimpang dari bentuk paling sederhana, ketiganya dibahas di `docs/features/post-mvp-technical-requirements.md` §4.
>
> 1. **Job pengirim terpisah, bukan perluasan tick pengingat.** Anggaran waktu tick pengingat adalah intervalnya sendiri, sehingga menambahkan fan-out untuk seluruh pengguna ke dalamnya akan membuat pengiriman pengingat dilewati sebagai `missed_window`. Lihat §4.7.
> 2. **Batas atas frekuensi sistem sendiri.** Membebaskan pemberitahuan sistem dari jatah pengingat tanpa memberi batas baru akan menghadirkan kembali masalah notifikasi berlebihan yang `BR-REM-2` ada untuk mencegah. Lihat §4.6.
> 3. **Mutiara ayat aktif secara bawaan.** Pengecualian yang disengaja atas `BR-REM-1` dan prinsip `docs/core/prd-next-phase.md` §2.1 nomor 3, dicatat sebagai `BR-NOTIF-10` beserta tiga syarat wajibnya. Lihat §4.5, §4.6, dan §4.11.

**Exit criteria Fase E:** pusat pemberitahuan tidak pernah menampilkan satu pun baris yang tidak pernah terkirim; mutiara ayat pada satu tanggal lokal identik bagi seluruh pembaca yang menjalani tanggal itu; setiap pencapaian tiba tepat sekali; dan tidak ada push kategori apa pun yang tiba di dalam jam tenang.

---

## 15. Utang Teknis MVP

- [ ] Integration test DB (`testcontainers-go`)
- [ ] Load test dasar untuk endpoint yang paling sering dipanggil (`today`, `quran/pages`)

Keduanya belum dikerjakan, bukan karena ditolak, melainkan karena belum diprioritaskan.

---

## 16. Definition of Done (Fase Selanjutnya)

Berlaku untuk seluruh fase di atas:

- [ ] Dokumen kebutuhan teknis fase itu tersedia sebelum kode ditulis
- [ ] Seluruh aturan bisnis fase itu punya test yang lolos pada PR yang sama
- [ ] Kasus data historis diuji: jeda, hari terlewat, ulang rencana, batal rencana, dan langganan berakhir tidak menghapus apa pun
- [ ] Batas paket Gratis dan Pro diuji, termasuk penolakan yang jelas saat batas dilampaui
- [ ] Tidak ada kemampuan gratis yang ikut bergantung pada pemeriksaan hak akses
- [ ] `make check` hijau: format, test, vet, dan validasi config
- [ ] Tidak ada data sensitif yang di-log
