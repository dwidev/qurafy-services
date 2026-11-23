# Qurafy Backend — Roadmap

**Status:** **Satu-satunya roadmap backend** Qurafy (MVP + seluruh fitur pasca-MVP, termasuk langganan Qurafy Pro). Menggabungkan dan menggantikan `subscription-backend-roadmap.md` (berkas lama, sudah dihapus).

**Rujukan:** `docs/core/prd-core.md` (produk & business rules inti), `docs/core/prd-next-phase.md` (fitur fase berikutnya), `docs/core/subscription-feature-spec.md` (langganan), `docs/core/backend-requirements.md` (engineering rules & arsitektur), `docs/core/backend-tech-stack.md` (package list), `docs/features/khatam-group.md` (spesifikasi Khatam Bareng).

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
- [x] `GET /api/v1/quran/groups/:groupId/relay-slots/:slotId/verses` (versi grup dari endpoint di atas, berbagi inti `versesForRange` yang sama; bentuk response identik, identitas `groupId`+`slotId`. Otorisasi: anggota aktif grup saja, non-anggota → 404)
- [x] Redis cache layer (cache-aside pattern) untuk semua endpoint di atas, sesuai TTL di `docs/core/backend-requirements.md` §5
- [x] `GET /api/v1/quran/pages/:page` (Mushaf Madinah 15 baris per halaman, line-by-line glyph & text mode — detail: `docs/features/mushaf-page-roadmap.md`; tabel `quran.mushaf_pages` 604 baris, cache Redis 7 hari)
- [x] Fallback behavior kalau Quran API eksternal down (return cached data kalau ada, error jelas kalau tidak ada cache)

**Exit criteria:** Reader page di Flutter bisa render konten Quran lewat backend, response kedua dst lebih cepat karena cache.

> **Catatan perkembangan:** fase ini sudah **digantikan**. Konten Al-Qur'an kini disalin ke PostgreSQL lokal lewat Content Sync QF (worker `cmd/quran_sync`), sehingga tidak ada lagi ketergantungan ke API Quran Foundation saat pembaca membuka aplikasi. Panggilan ke API eksternal hanya dilakukan worker sync dan builder Layer B, bukan di jalur pembaca.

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

Aturan: `BR-REM-1` … `BR-REM-11` (`docs/core/business-rules.md` §3.1), ditambah `BR-PAUSE-11` (`docs/core/business-rules.md` §3.2) yang ditunda saat Mode Jeda.

- [x] Migration: `user_reminder_settings` (zona waktu, jam kirim, jam tenang, izin tetap diingatkan saat jeda — satu baris per pengguna), `user_reminders` (jenis pengingat, aktif, waktu kirim berikutnya — satu baris per jenis), `user_devices` (token push per perangkat), `reminder_logs` (terkirim, dibuka — untuk metrik `BR-REM-11`) — migration `0017_daily_reminders.sql`
- [x] Penjadwal pengirim harian + dedup harian di Redis (`BR-REM-2`, `BR-REM-10`) — `internal/reminder/job`
- [x] Penanganan jam tenang: geser ke waktu terdekat yang diizinkan, atau batalkan (`BR-REM-4`) — `internal/reminder/usecase/quiet.go`
- [x] Pengingat kontekstual Pro: menjelang akhir pekan dan saat bacaan mulai tertinggal, wajib dinyalakan satu per satu (`BR-REM-3`) — `internal/reminder/usecase/evaluate.go`
- [x] Pengingat berhenti saat rencana dijeda, selesai, atau dibatalkan (`BR-REM-8`)
- [x] Pesan kembali tepat satu kali saat jeda berakhir (`BR-PAUSE-11`) — `internal/reminder/job/projector.go`
- [x] Penghentian satu langkah dari dalam pengingat (`BR-REM-6`) — `POST /api/v1/reminders/disable`
- [x] Endpoint `/api/v1/reminders` sesuai `docs/core/api-contract.md` §4
- [x] Unit test seluruh `BR-REM` dan `BR-PAUSE-11`

> **Catatan desain:** dua keputusan menyimpang dari teks asli bagian ini, keduanya dibahas di `docs/features/post-mvp-technical-requirements.md` §2.
>
> 1. **Skema menjadi empat tabel.** Kolom tingkat-pengguna (zona waktu, jam kirim, jam tenang) dipisah ke `user_reminder_settings` alih-alih diduplikasi di tiap baris jenis, karena satu nilai yang hidup di beberapa baris akan melenceng tanpa error. `sendHour` juga tingkat-pengguna, bukan per jenis, mengikuti PRD §5.3 ("Pengguna memilih **satu jam**").
> 2. **Ada penjadwal, berjalan di dalam proses `api`.** Bagian ini semula berbunyi "scheduler pengirim harian per zona waktu"; §2.6 mencatat pembalikan pilihan "tidak ada scheduler" beserta alasannya, syarat keluarnya, dan penegasan bahwa Mode Jeda tetap tanpa scheduler. Pengelompokan memakai `next_send_at` per pengguna, bukan per zona waktu, karena sekaligus menyerap pergeseran jam tenang.

### 10.2 Mode Jeda

Aturan: `BR-PAUSE-1` … `BR-PAUSE-12` (`docs/core/business-rules.md` §3.2).

- [x] Migration: kolom penanda jeda pada `khatam_plans` + tabel `plan_pauses` (mulai, selesai, urutan jeda, pergeseran target)
- [x] `POST /api/v1/tracker/khatam/plans/:id/pause` — wajib tanggal selesai (`BR-PAUSE-4`), validasi batas per paket (`BR-PAUSE-5`, `BR-PAUSE-6`)
- [x] `POST /api/v1/tracker/khatam/plans/:id/resume` — jadwal disusun ulang dari posisi bacaan terakhir yang terekam (`BR-PAUSE-3`)
- [x] Rencana yang dijeda tetap satu-satunya rencana aktif; partial unique index tidak berubah (`BR-PAUSE-2`)
- [x] Rentetan hari dibekukan selama rentang jeda pada perhitungan analytics (`BR-PAUSE-7`)
- [x] Riwayat lampau tidak tersentuh oleh jeda maupun resume (`BR-PAUSE-1`, `BR-PAUSE-9`)
- [x] Unit test seluruh `BR-PAUSE`, termasuk uji khusus riwayat tidak berubah

> **Catatan pengerjaan (Mode Jeda):** kebutuhan teknisnya ada di `docs/features/post-mvp-technical-requirements.md` §1, kontraknya di `docs/core/api-contract.md` §3.13 & §3.14. Tiga hal yang perlu diketahui:
>
> 1. **`BR-PAUSE-11` dilunasi pada §10.1** (pengingat dihentikan selama jeda, diganti satu pesan saat jeda berakhir, kecuali pengguna memilih tetap diingatkan). Keadaan jeda dibaca dari `khatam_plans.paused_until` dan `plan_pauses`. Kebutuhan teknisnya ada di `docs/features/post-mvp-technical-requirements.md` §2.9.
> 2. **Resume berjalan malas** pada jalur baca saat `paused_until` sudah lewat tanggal, mengikuti pola `MarkPastMissed`; tidak ada scheduler.
> 3. **Alasan jeda opsional** (`reasonCode` + `reasonNote`, migrasi `0015`): jeda tetap sah tanpa alasan, kode dibatasi himpunan tetap, dan catatan disimpan sebagai teks biasa sehingga tidak boleh masuk log.
> 4. **Batas paket dibaca lewat `pkg/entitlement`** dengan bawaan Gratis. Batas Pro (`LimitsFor(entitlement.TierPro)`) sudah ada dan teruji. Cara pengguna menjadi Pro sekarang ada dua: webhook toko (seam HMAC, menunggu integrasi Play/Apple asli) dan endpoint operator `POST /api/v1/admin/subscriptions/grant` (lihat §15).

### 10.3 Arsip Khatam

Aturan: `BR-ARCH-1` … `BR-ARCH-8` (`docs/core/business-rules.md` §3.3).

- [x] Read model arsip: tanggal mulai/selesai, hari, detik baca, halaman mushaf unik, surah awal, posisi/sumber awal, dan adjustment count (`BR-ARCH-8`; count legacy `null` bila tak diketahui)
- [x] `GET /api/v1/tracker/khatam/plans?status=completed` — daftar completed milik pengguna, gratis tanpa batas
- [x] `GET /api/v1/tracker/khatam/plans/:id/archive` — ringkasan + history per hari dan sesi dalam satu response, gratis
- [x] `GET /api/v1/tracker/khatam/plans/archive/export` — ekspor CSV seluruh ringkasan dan history sesi, gratis (`BR-ARCH-5`)
- [x] `GET /api/v1/tracker/khatam/plans/:id/archive/share` — payload ringkasan aman untuk native share sheet; Pro saja, tanpa render gambar/link server
- [x] Persist adjustment count baru secara atomik pada regenerate, pause, dan resume; migration meninggalkan nilai historis `NULL` — migration `0021_khatam_archive_adjustment_count.sql`
- [x] Statistik lanjutan, laporan perjalanan/tahunan Pro di luar cakupan tahap ini (bergantung pada pemeriksaan hak akses di §13) — analitik tahunan & weekly recap selesai di §15.4
- [x] Cap khatam hanya pada plan completed dengan completion timestamp valid; tidak ada tanggal fallback (`BR-ARCH-6`)
- [x] Unit test seluruh `BR-ARCH`, termasuk kepemilikan, halaman unik, ekspor, paket, dan privasi

**Exit criteria Fase A:** pengguna dapat diingatkan pada jam pilihannya, menjeda dan melanjutkan rencana tanpa kehilangan satu pun riwayat, dan melihat arsip khatamnya. Seluruh aturan `BR-REM`, `BR-PAUSE`, `BR-ARCH` punya test yang lolos.

---

## 11. Phase 6 — Fase B: Kartu Ayat untuk Berbagi

Aturan: `BR-SHARE-1` … `BR-SHARE-10` (`docs/core/business-rules.md` §4.1).

- [ ] Payload kartu ayat: teks ayat utuh, nomor ayat, nama surah, dan sumber terjemahan — dibaca dari data lokal, bukan diketik pengguna (`BR-SHARE-1`, `BR-SHARE-2`, `BR-SHARE-4`, `BR-SHARE-8`)
- [ ] Penguncian teks dan sumber pada payload, sehingga tidak ada kartu yang dapat dibuat tanpa melewatinya (`BR-SHARE-3`)
- [ ] Varian tampilan dan tanda air menurut paket (`BR-SHARE-9`)
- [ ] Pemastian catatan tadabbur dan refleksi tidak pernah ikut pada payload (`BR-SHARE-6`)
- [ ] Pemeriksaan kebenaran teks dan sumber sebagai syarat rilis, sebelum pekerjaan tampilan
- [ ] Unit test seluruh `BR-SHARE`

**Exit criteria Fase B:** setiap kartu yang dihasilkan memuat ayat utuh beserta sumbernya, dan ayat pada kartu identik dengan ayat pada pembaca.

---

## 12. Phase 7 — Fase C: Khatam Bareng & Mode Ramadan

### 12.1 Khatam Bareng — Tiga Tahap Rilis

Aturan: `BR-GROUP-1` … `BR-GROUP-14` (`docs/core/business-rules.md` §5.5).
**Spesifikasi lengkap (mode estafet: algoritma, skema DB, wire shape API): `docs/features/khatam-group.md` — dokumen otoritatif fitur ini, termasuk bentuk wire shape (diselaraskan dengan model Dart UI mobile).** Fase ini hanya ringkasan eksekusi.

> **Urutan rilis:** Khatam Bareng dikerjakan dalam **tiga tahap berurutan**.
> **Tahap 1 (12.1.1) mengirim inti Mode Estafet** — grup, anggota, porsi, relay, undangan, privasi, riwayat, analitik, arsip. **Tahap 2 (12.1.2) mengirim notifikasi grup** — ditunda sampai **UI mobile selesai**, atas permintaan produk. **Tahap 3 (12.1.3) baru menambah Mode Khatam Bersama** di atas fondasi yang sudah stabil.
> Mode Khatam Bersama **tidak dimulai** sebelum UI mobile-nya disusun ulang dan tahap sebelumnya selesai & teruji (`khatam-group.md` §11).

#### 12.1.1 Tahap 1 — Inti Mode Estafet

**Fondasi & algoritma:**
- [ ] Migration: `khatam_groups` (kolom `mode` disiapkan, default `estafet`; kolom `is_started` untuk lobby; kolom rentang target nullable untuk persiapan Mode Bersama), `group_members` (partial unique index **satu grup aktif per pengguna**), `group_relay_slots` (porsi estafet per ayat), `group_invites` (kode + token hash; skema lengkap: `khatam-group.md` §8). Tabel khusus Mode Bersama (`group_daily_goals`, `group_daily_completions`) **belum dibuat** di tahap ini
- [ ] Algoritma **mode estafet**: bagi rata 6.236 ayat ke semua anggota; giliran **hari → slot jam → porsi**; rekalkulasi bagian tersisa saat komposisi berubah (`BR-GROUP-10`)
- [ ] Endpoint estafet (wire shape: `khatam-group.md` §6): `GET /groups/me`, buat kelompok (mode estafet), `start` dari lobby, detail (potongan `relaySlots` + `openRelayCount`; daftar bagian terbuka lewat endpoint berpaginasi), papan giliran berpaginasi `GET /groups/:id/relay-slots`, ambil porsi `POST .../relay-slots/:slotId/take`, kelola undangan (`invite`/`close`/`reopen`), gabung (`POST /groups/join`), ubah identitas (`PATCH`), privasi (`PUT .../privacy`), keluar (`DELETE .../membership`), pulihkan arsip (`POST .../restore`), analitik `GET .../analytics`, riwayat `GET /groups/history` + `GET /groups/history/:id`, cari pengguna `GET /groups/user-search`
- [ ] Persetujuan keterlihatan per anggota, **bawaan tertutup** (`BR-GROUP-1`)
- [ ] Tidak ada query yang menghasilkan urutan atau peringkat anggota; larangan dibuktikan dengan test (`BR-GROUP-3`)
- [ ] Batas jumlah kelompok dan kapasitas anggota per paket (`BR-GROUP-6`, `BR-GROUP-7`)
- [ ] **Downgrade host (Pro → Free) = grandfather** (`BR-GROUP-14`): grup tetap jalan, tidak ada anggota dikeluarkan; bekukan pertumbuhan (buat grup & join baru); *cap* anggota dikunci di jumlah saat downgrade
- [ ] Anggota baru mengikuti bagian yang tersisa, bagian yang belum tersentuh dihitung ulang (`BR-GROUP-10`)
- [ ] Kemajuan porsi hanya dari kemajuan pribadi sah, bukan klaim manual (`BR-GROUP-11`)
- [ ] Job arsip otomatis setelah 90 hari tanpa kegiatan, dapat dipulihkan, tidak pernah dihapus (`BR-GROUP-9`)

**Config accept invitation (diputuskan, lihat `khatam-group.md` §5.2):**
- [ ] Join **langsung masuk** (tanpa approve host), kode **multi-pakai**
- [ ] **Window join = 7 hari pertama sejak `start_date`**; setelah itu undangan ditutup permanen & komposisi terkunci → `409 INVITE_CLOSED`
- [ ] Host kelola undangan lewat **stop/reopen** (`INVITE_CLOSED`/`INVITE_WINDOW_EXPIRED`/`INVITE_ALREADY_CLOSED`); stop undangan **tidak** mengubah `isStarted`; atomik cap anggota saat join (`GROUP_FULL`)

**Perlakuan rencana pribadi (diputuskan, lihat `khatam-group.md` §5.3 & `BR-GROUP-12`/`BR-GROUP-13`):**
- [ ] Saat join, user **pilih** `personalPlanAction`: `keep` (default) atau `pause`; jeda tunduk kuota paket (`BR-PAUSE`) + wording info di mobile
- [ ] **Isolasi data total**: kolom `scope` (`personal`/`group`) + `group_id` pada sesi; `GET /analytics` hanya `scope = personal`
- [ ] Keluar/dikeluarkan → sesi `scope = group` tetap tersimpan (kontribusi historis), tidak masuk statistik pribadi (`BR-CORE-2`)

**Config detail lain:**
- [ ] Perlakuan host keluar (alih kepemilikan / grup arsip), ubah `targetDate` (**host saja**, hari ini ke depan), endpoint **`POST /groups/:id/restore`** (`BR-GROUP-9`)
- [ ] Guard mode (disiapkan untuk Mode Bersama): endpoint estafet tetap valid; **`daily-progress`, `targetRange`, dan tabel Mode Bersama belum ada** (`khatam-group.md` §11); server menolak mode selain `estafet` → `422 GROUP_MODE_UNSUPPORTED`

- [ ] Unit test seluruh `BR-GROUP` untuk jalur estafet + config pendukung

> **Inti estafet sudah dibekukan** (kontrak, algoritma, accept invitation, perlakuan rencana pribadi, detail lain) — keputusan final tercatat di `khatam-group.md` §5.2–§5.3, §10, dan `business-rules.md` §5.5. Tahap 1 siap dikerjakan. **Notifikasi grup sengaja dikeluarkan dari tahap ini** (lihat Tahap 2).

#### 12.1.2 Tahap 2 — Notifikasi Grup (ditunda sampai UI mobile selesai)

> **DITUNDA atas permintaan produk.** Ditulis & dikerjakan **setelah UI mobile Khatam Bareng selesai**, bersamaan atau setelah penutupan Tahap 1. Kontrak notifikasi sudah dibekukan di `khatam-group.md` §5.1 & `BR-NOTIF-14`, jadi tahap ini murni eksekusi.

- [ ] Kategori pemberitahuan **`kelompok`** (kategori ke-5): tambah ke enum kategori server + Flutter (`reminder`/`pencapaian`/`hikmah`/`recap`/`kelompok`), update `api-contract.md` §5 filter/unread-count
- [ ] Config jenis notifikasi grup (`khatam-group.md` §5.1): **giliran hari ini** (pakai jam kirim pengingat user), **porsi dibuka untuk relay** (broadcast ke semua tanpa sebut nama), **anggota baru bergabung**, **undangan diterima**, **kelompok selesai**
- [ ] Sakelar preferensi **`groupEnabled`** (satu sakelar kategori, menyala bawaan, semua tier) di `GET`/`PATCH /api/v1/notifications/preferences` — bentuk field final di `khatam-group.md` §5.1
- [ ] Tunduk **jam tenang** (`BR-NOTIF-9`) & **kuota kelompok 10/hari** (`BR-NOTIF-14`); rekalkulasi porsi **tanpa push** (cukup tampil di halaman grup)
- [ ] Tidak ada notifikasi yang menyoroti anggota tertinggal (`BR-GROUP-3`)
- [ ] Unit test kanal notifikasi grup

#### 12.1.3 Tahap 3 — Mode Khatam Bersama

> Dikerjakan **setelah** Tahap 1 & 2 selesai & stabil. Reuse fondasi: grup, anggota, undangan, consent, kanal notifikasi (dari Tahap 2), perlakuan rencana pribadi.

- [ ] Migration lanjutan: tabel `group_daily_goals` + `group_daily_completions` (**skema belum ditulis** — tambahkan ke `khatam-group.md` §8 saat tahap ini dimulai; Tahap 1 sengaja belum memuatnya, §11)
- [ ] Algoritma **mode khatam bersama**: bagi rentang target host ke `D` hari jadi `daily goal`; semua anggota baca `daily goal` yang sama; progres agregat "M dari N" tanpa identitas (`BR-GROUP-3`)
- [ ] Endpoint bersama: `POST /groups` dengan `mode: bersama` + `target`; `GET /groups/:groupId/daily-progress`; response `GET /groups/:groupId` bervariasi mode
- [ ] Guard mode: mode selain `estafet` → `GROUP_MODE_UNSUPPORTED` di Tahap 1; tahap ini membuka `bersama` dan menambah `daily-progress`
- [ ] Notifikasi mode bersama: **target harian** & **grup selesai bersama** (pakai kanal yang sudah ada dari Tahap 2)
- [ ] Perlakuan anggota baru bergabung di tengah (mulai dari hari bergabung), anggota keluar, ubah `targetDate` di tengah (rekalkulasi sisa rentang)
- [ ] Unit test mode khatam bersama (rentang tepat `T_target`, tanpa relay, "M dari N" tanpa identitas)

### 12.2 Mode Ramadan

Aturan: `BR-RMD-1` … `BR-RMD-11` (`docs/core/business-rules.md` §5.1).

- [ ] Utilitas kalender Hijriah: acuan bawaan penetapan pemerintah, peralihan gratis (`BR-RMD-9`)
- [ ] Deteksi rentang Ramadan dan penawaran target satu juz per hari sebagai pilihan (`BR-RMD-1`, `BR-RMD-2`)
- [ ] Sasaran tersimpan: sasaran Ramadan tanpa batas untuk semua paket, sasaran lain sebagai kemampuan Pro (`BR-RMD-6`, `BR-RMD-7`)
- [ ] Perubahan target tidak membuat rencana kedua (`BR-RMD-4`)
- [ ] Frekuensi pengingat tidak naik selama Ramadan (`BR-RMD-5`)
- [ ] Alur pasca-Ramadan: lanjutkan atau tutup dengan baik, tanpa kehilangan apa pun (`BR-RMD-8`)
- [ ] Ringkasan Ramadan tetap dapat dibuka setelah Ramadan berakhir (`BR-RMD-11`)
- [ ] Unit test seluruh `BR-RMD`

**Exit criteria Tahap 1 (Inti Estafet):** kelompok khatam mode estafet berjalan lengkap — porsi terbagi tepat, relay berfungsi, accept invitation & perlakuan rencana pribadi aktif — tanpa satu pun tampilan yang memeringkat atau membocorkan catatan pribadi.

**Exit criteria Tahap 2 (Notifikasi Grup):** notifikasi grup aktif lewat kategori `kelompok` dengan satu sakelar `groupEnabled`, tunduk jam tenang & batas push; tidak ada notifikasi yang menyoroti anggota tertinggal.

**Exit criteria Tahap 3 (Mode Khatam Bersama):** mode khatam bersama berjalan di atas fondasi sebelumnya; host dapat menetapkan rentang target, semua anggota menyelesaikan target bersama, progres hanya "M dari N" tanpa identitas.

**Exit criteria Fase C (keseluruhan):** kedua mode Khatam Bareng berjalan tanpa satu pun tampilan yang memeringkat atau membocorkan catatan pribadi; mode Ramadan dapat dipakai dan ditinggalkan tanpa menghapus apa pun.

---

## 13. Phase 8 — Fase D: Qurafy Pro

Aturan: `MR-1` … `MR-21` (`docs/core/subscription-feature-spec.md` §4 dan §7). **Dirilis bersamaan dengan rilis perdana**, sehingga fase ini berjalan bersamaan dengan Phase 5 dan bukan setelahnya.

- [x] Dokumen kebutuhan teknis langganan: katalog paket, validasi struk toko aplikasi, siklus hidup langganan
- [x] Migration: `subscriptions`, `subscription_events`, `user_entitlements` (atau bentuk setara), `lifetime_grants` untuk kuota Anggota Pendiri — migration `0022_subscriptions.sql`
- [ ] Validasi pembelian dari toko aplikasi + penerimaan pemberitahuan pembaruan, pembatalan, dan gagal bayar — **seam siap (`internal/subscription/iap`, verifier HMAC, endpoint `POST /api/v1/subscriptions/webhook/:provider` + grant manual operator), integrasi Play/Apple asli tertunda sampai akun developer tersedia**
- [x] Pemeriksaan hak akses **per kemampuan**, bukan per peran global, sehingga kemampuan gratis tidak mungkin ikut tertutup (`MR-1` … `MR-10`, `MR-18`) — `pkg/entitlement`, `GET /api/v1/me/entitlements`
- [ ] Uji coba 7 hari, masa tenggang 7 hari, pembatalan satu langkah, pemberitahuan sebelum uji coba berakhir (`MR-13` … `MR-17`) — mesin kebijakan status (`active`/`grace`/`expired`/`refunded`/`revoked`) sudah ada; alur uji coba & pembatalan via toko menunggu integrasi store
- [x] Uji khusus: langganan berakhir di tengah rencana tidak menghentikan apa pun (`MR-11`)
- [x] Uji khusus: turun paket tidak menghapus data; catatan lama tetap dapat dibuka (`MR-12`, `MR-19`, `MR-20`)
- [x] Batas yang mengikat: jeda, pengingat, kelompok, simpanan tadabbur (`docs/core/subscription-feature-spec.md` §6.7`)
- [x] Pemeriksaan hak akses untuk wawasan mendalam dan laporan (`docs/core/subscription-feature-spec.md` §6.4`) — `422 ANALYTICS_PRO_REQUIRED`, `422 WEEKLY_RECAP_PRO_REQUIRED`
- [x] Penegakan larangan: tidak ada jalur yang menahan data pengguna karena status langganan (`MR-21`)
- [x] Unit test seluruh aturan `MR` yang bersifat teknis

**Exit criteria Fase D:** hak akses Pro berjalan tanpa satu pun kemampuan gratis ikut tertutup, dan perjalanan khatam pengguna tidak pernah terhenti karena langganan berakhir.

---

## 14. Phase 9 — Fase E: Pusat Pemberitahuan

Aturan: `BR-NOTIF-1` … `BR-NOTIF-12` (`docs/core/business-rules.md` §7). **Ketergantungan kerasnya hanya Fase A**, karena ia memakai ulang tabel perangkat, mesin jam tenang, dan kanal pengiriman yang sudah dibangun di §10.

- [x] Prasyarat: ekstraksi `Sender`, `PushMessage`, `PushResult`, dan `FCMSender` dari `internal/reminder/` ke `pkg/push/`, dengan commit sendiri sehingga job pengingat tetap hijau (`AGENTS.md` §2.5)
- [x] Migration: `notification_items` (kategori, jenis, judul, badan, `payload`, `source_id`, `dedup_key`, `read_at`, keadaan push — satu baris per pengguna per pemberitahuan), `daily_verses` (satu baris per tanggal), `notification_preferences` (sakelar dan penjadwalan hikmah — satu baris per pengguna) — migration `0018_notification_center.sql`
- [x] Proyeksi pengingat: setiap pengingat berstatus `sent` menulis satu baris daftar, best-effort, tanpa pernah menahan jalur pengiriman (`BR-NOTIF-2`) — `internal/reminder/job/projector.go`
- [x] Pemilihan mutiara ayat: kolam kandidat tersaring panjang, rotasi modulo yang menghabiskan satu putaran penuh sebelum mengulang, dan pembekuan hasil per tanggal (`BR-NOTIF-5`, `BR-NOTIF-6`) — `internal/notification/usecase/hikmah.go`
- [x] Pencapaian: emisi inline setelah commit untuk khatam selesai dan rencana pertama, lewat adapter di `cmd/api` (`BR-NOTIF-7`)
- [x] Pencapaian: pass rekonsiliasi untuk ambang rentetan hari dan juz, dibaca dari keadaan yang sudah commit (`BR-NOTIF-7`)
- [x] Batas atas push sistem satu per hari lokal, dengan pencapaian yang melewatinya tetap tercatat di daftar (`BR-NOTIF-8`)
- [x] Kuota push kelompok terpisah lima per hari lokal, tidak bersaing dengan kelas sistem (`BR-NOTIF-14`)
- [x] Jam tenang berlaku untuk seluruh push; mutiara ayat dijadwalkan ulang, pencapaian ditahan lalu dikirim (`BR-NOTIF-9`)
- [x] Job pengirim sendiri dengan dua irama dan dua kunci, diluncurkan setelah `shutdownCtx` ada (`BR-NOTIF-8`, `BR-NOTIF-9`) — `internal/notification/job/job.go`
- [x] Sakelar mutiara ayat aktif bawaan, dapat dimatikan satu langkah dari dalam pemberitahuannya sendiri (`BR-NOTIF-10`)
- [x] Lint bahasa atas seluruh katalog teks: tanpa kata menyalahkan, tanpa jumlah kegagalan, tanpa perbandingan, tanpa ajakan berlangganan (`BR-NOTIF-3`, `BR-NOTIF-11`) — `internal/notification/usecase/copy_test.go`
- [x] Retensi: pemangkasan baris pemberitahuan berumur lebih dari 90 hari, tidak pernah menyentuh catatan pengingat, riwayat bacaan, catatan, maupun refleksi (`BR-NOTIF-12`)
- [x] Endpoint `/api/v1/notifications` sesuai `docs/core/api-contract.md` §5
- [x] Unit test seluruh `BR-NOTIF`, ditambah test mesin keputusan pengingat yang belum bertes (`§10.1`)

> **Catatan keputusan:** tiga hal menyimpang dari bentuk paling sederhana, ketiganya dibahas di `docs/features/post-mvp-technical-requirements.md` §4.
>
> 1. **Job pengirim terpisah, bukan perluasan tick pengingat.** Anggaran waktu tick pengingat adalah intervalnya sendiri, sehingga menambahkan fan-out untuk seluruh pengguna ke dalamnya akan membuat pengiriman pengingat dilewati sebagai `missed_window`. Lihat §4.7.
> 2. **Batas atas frekuensi sistem sendiri.** Membebaskan pemberitahuan sistem dari jatah pengingat tanpa memberi batas baru akan menghadirkan kembali masalah notifikasi berlebihan yang `BR-REM-2` ada untuk mencegah. Lihat §4.6.
> 3. **Mutiara ayat aktif secara bawaan.** Pengecualian yang disengaja atas `BR-REM-1` dan prinsip `docs/core/prd-next-phase.md` §2.1 nomor 3, dicatat sebagai `BR-NOTIF-10` beserta tiga syarat wajibnya. Lihat §4.5, §4.6, dan §4.11.

**Exit criteria Fase E:** pusat pemberitahuan tidak pernah menampilkan satu pun baris yang tidak pernah terkirim; mutiara ayat pada satu tanggal lokal identik bagi seluruh pembaca yang menjalani tanggal itu; setiap pencapaian tiba tepat sekali; dan tidak ada push kategori apa pun yang tiba di dalam jam tenang.

---

## 15. Detail Eksekusi Langganan (Qurafy Pro)

> Bagian ini adalah gabungan dari roadmap langganan sebelumnya (`subscription-backend-roadmap.md`, kini dihapus). Ringkasan fase langganan (Phase 8/Fase D) ada di §13; detail urutan teknisnya di bawah. Aturan bisnis: `docs/core/subscription-feature-spec.md`.
>
> **Status per fase:** Phase 1–4 **selesai**. Yang tersisa hanya integrasi toko asli (Play/Apple), yang tertunda sampai akun developer tersedia: seam-nya sudah siap (`internal/subscription/iap`, verifier HMAC per provider, `POST /api/v1/subscriptions/webhook/:provider`), dan selama belum ada pembelian nyata entitlement Pro diberikan lewat endpoint operator `POST /api/v1/admin/subscriptions/grant` (di bawah basic-auth, tanpa reader JWT).

### 15.1 Phase 1 — API Contract & Error Register Freeze

**Tujuan:** Membekukan seluruh kontrak wire response/error sebelum perubahan data dan logika domain menyentuh database.

**A. Sinkronisasi Kontrak (`docs/core/api-contract.md`):** daftarkan endpoint baru ke tabel endpoint & ringkasan error — `GET /api/v1/me/entitlements`, `GET /api/v1/analytics/yearly?year=YYYY`, `GET /api/v1/recaps/weekly?weekStart=YYYY-MM-DD`, serta 9 endpoint `Khatam Groups` (wire shape lengkap: `docs/features/khatam-group.md` §6).

**B. Registrasi Error Sentinels (`pkg/apperror/errors.go`):**
```go
ErrArchiveExportProRequired          // 422 ARCHIVE_EXPORT_PRO_REQUIRED
ErrArchiveShareProRequired           // 422 ARCHIVE_SHARE_PRO_REQUIRED
ErrReminderCustomSendHourProRequired // 422 REMINDER_CUSTOM_SEND_HOUR_PRO_REQUIRED
ErrAnalyticsProRequired              // 422 ANALYTICS_PRO_REQUIRED
ErrWeeklyRecapProRequired            // 422 WEEKLY_RECAP_PRO_REQUIRED
ErrGroupHostLimitExceeded            // 422 GROUP_HOST_LIMIT_EXCEEDED (host melebihi kuota grup paketnya; Free 1 grup)
ErrGroupNotFound                     // 404 GROUP_NOT_FOUND
ErrGroupNotMember                    // 403 GROUP_NOT_MEMBER — bukan anggota grup
ErrGroupHostOnly                     // 403 GROUP_HOST_ONLY — aksi host oleh non-host
ErrGroupAlreadyStarted               // 409 GROUP_ALREADY_STARTED
ErrGroupNotArchived                  // 409 GROUP_NOT_ARCHIVED
ErrGroupNameRequired                 // 422 GROUP_NAME_REQUIRED
ErrGroupTargetDateInvalid            // 422 GROUP_TARGET_DATE_INVALID
ErrGroupModeUnsupported              // 422 GROUP_MODE_UNSUPPORTED — mode selain estafet
ErrGroupEmpty                        // 422 GROUP_EMPTY — start tanpa anggota minimum
ErrGroupFull                         // 409 GROUP_FULL — kapasitas penuh
ErrInviteCodeNotFound                // 404 INVITE_CODE_NOT_FOUND
ErrInviteClosed                      // 409 INVITE_CLOSED
ErrInviteWindowExpired               // 409 INVITE_WINDOW_EXPIRED
ErrInviteAlreadyClosed               // 409 INVITE_ALREADY_CLOSED
ErrRelaySlotAlreadyTaken             // 409 RELAY_SLOT_ALREADY_TAKEN
ErrRelaySlotNotOpen                  // 409 RELAY_SLOT_NOT_OPEN
ErrNotGroupParticipant               // 403 NOT_GROUP_PARTICIPANT
ErrPauseQuotaExceeded                // 422 PAUSE_QUOTA_EXCEEDED
```

> **Kode error Khatam Groups diselaraskan dengan UI mobile** (wire shape lengkap: `docs/features/khatam-group.md` §6/§7). Sentinel legacy `GROUP_KHATAM_HOST_PRO_REQUIRED`, `GROUP_MEMBER_LIMIT_EXCEEDED`, `GROUP_INVITATION_EXPIRED`, `GROUP_INVITATION_INVALID` **digantikan** (mis. `GROUP_MEMBER_LIMIT_EXCEEDED` → `GROUP_FULL`).

**DoD Phase 1:** `api-contract.md` dan `apperror/errors.go` selaras tanpa kontradiksi penamaan; `make check` hijau; unit test `pkg/apperror` memverifikasi pemetaan HTTP status & pesan error. — **Selesai sebagian.** Endpoint baru (`/me/entitlements`, `/analytics/yearly`, `/recaps/weekly`) sudah masuk `api-contract.md` §9. Endpoint Khatam Groups masih tercatat sebagai target karena fitur belum diimplementasikan (§12.1); daftar path & kode error di `api-contract.md` §9/§10 sudah diselaraskan dengan kontrak mobile.

### 15.2 Phase 2 — Domain Subscription & Authoritative Entitlement Engine

**A. Migrasi Database (`migrations/0022_subscriptions.sql`):**
```sql
CREATE TABLE subscriptions (
    id                  UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id             UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    tier                TEXT NOT NULL CHECK (tier IN ('free', 'pro')),
    status              TEXT NOT NULL CHECK (status IN ('active', 'grace', 'expired', 'refunded', 'revoked')),
    provider            TEXT NOT NULL, -- 'play_store', 'app_store', 'stripe', 'lifetime_founder'
    provider_sub_id     TEXT,
    started_at          TIMESTAMPTZ NOT NULL,
    expires_at          TIMESTAMPTZ,
    cancel_at_period_end BOOLEAN NOT NULL DEFAULT false,
    environment         TEXT NOT NULL DEFAULT 'production',
    created_at          TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at          TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX idx_subscriptions_user_lookup ON subscriptions(user_id, status, expires_at);

CREATE TABLE subscription_events (
    id                  UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    event_id            TEXT NOT NULL UNIQUE, -- Idempotency key eksternal dari Store
    provider            TEXT NOT NULL,
    event_type          TEXT NOT NULL,
    payload             JSONB NOT NULL,
    processed_at        TIMESTAMPTZ NOT NULL DEFAULT now()
);
```

**B. Domain `internal/subscription`:**
- **Repository:** `FindActiveByUserID(ctx, userID)` dengan prioritas status aktif/terbaru (`WHERE status IN ('active', 'grace') AND (expires_at IS NULL OR expires_at > now())`).
- **Usecase:** `ResolveTier` (fallback aman ke `TierFree` bila outage/tiada record), `GetEntitlements` (snapshot kanonis tier/status/expiresAt/`activeFeatureKeys`), `ProcessWebhookEvent` (proses pembelian/perpanjangan/pembatalan/refund atomik, dedup via constraint `subscription_events.event_id`).
- **Handler:** `GET /api/v1/me/entitlements`, `POST /api/v1/subscriptions/webhook/:provider`.

**C. Penyambungan Tier Provider Dinamis (`cmd/api/main.go`):** buat `SubscriptionTierProvider` yang mengimplementasikan `TierProvider`; ganti seluruh instansiasi `freeTierProvider` pada domain `khatam`, `reminder`, `analytics`; cache Redis `entitlement:user:<user_id>` (TTL 5–15 menit, invalidasi seketika saat webhook/pembelian masuk).

**DoD Phase 2:** unit test usecase subscription mencakup pembelian sukses, perpanjangan, kedaluwarsa otomatis, refund penuh, grace period, penolakan event duplikat; `GET /me/entitlements` respons konsisten lintas perangkat. — **Selesai.** Proses webhook kini memakai satu transaksi DB (`subscription_tx.go`): baris event dan baris langganan commit bersama, sehingga retry toko tidak pernah menemukan event tercatat tanpa entitlement berubah.

**IAP store nyata (implementasi lanjutan).** Integrasi Google Play + App Store dikerjakan: verifikasi receipt server-side (`iap/play.go` via Google Play Developer API, `iap/apple.go` via App Store Server API), endpoint klien `POST /subscriptions/verify` (`VerifyPurchase`) yang menulis entitlement dari sesi login (bukan payload), katalog `GET /subscriptions/plans`, dan verifier webhook asli (OIDC Google untuk Pub/Sub Play, rantai JWS Apple). Webhook tidak lagi menurunkan `userId` dari payload — di-resolve dari ledger `subscriptions` + `iap_verifications` (menutup SEC-WHK-1). Migrasi `0026_subscription_iap_ledger.sql` menambah `original_transaction_id`, `linked_purchase_token`, `last_verified_at`, dan tabel `iap_verifications`.

### 15.3 Phase 3 — Adaptasi & Gating Fitur Existing (Server-Side Enforcement)

1. **Smart Recovery vs Target Change (`internal/khatam`):** migrasi `smart_recovery_count` + `last_smart_recovery_at`; `operation == "smart_recovery"` **gratis tanpa kuota untuk semua paket** (tidak ada gating tier); `target_change` tidak menyentuh counter. — **Direvisi:** sebelumnya Free dibatasi 1x/rolling 7 hari; pembatasan dicabut karena pemulihan adalah hak ibadah (`MR-1`…`MR-10`) dan karena `target_change` memakai mesin jadwal yang sama sehingga kuota recovery tidak bermakna.
2. **Mode Jeda Pro (`pkg/entitlement` & `internal/khatam`):** `LimitsFor(TierPro)` → `PauseMaxDays: 0` (unmetered); limit `0` melewati cek durasi produk, tetap tunduk validasi tanggal & proteksi downgrade (MR-12).
3. **Ekspor CSV Arsip (`internal/khatam`):** handler `ExportArchives` cek tier (`422 ARCHIVE_EXPORT_PRO_REQUIRED`); list & detail arsip tetap gratis.
4. **Pengingat Send Hour (`internal/reminder`):** konfig `REMINDER_DEFAULT_SEND_HOUR` (default 20); validasi `sendHourIsCustom`, blokir custom hour Free; `storedSendHour` tetap dilaporkan terpisah agar pilihan lama tidak hilang (`MR-12`); worker `reminderjob` menyaring pengiriman bila entitlement habis — termasuk menjadwalkan ulang baris yang tersimpan pada jam custom Pro lama ke default, dan tidak mengirim pada jam itu.
5. **Retrospektif Analytics (`internal/analytics`):** injeksi `TierProvider`, tolak Free pada `GetAnalytics` (`422 ANALYTICS_PRO_REQUIRED`); `/plans/active` & `/overview` tetap Free.

**DoD Phase 3:** seluruh unit test `khatam`, `reminder`, `analytics` lulus; tidak ada regresi Free; kode galat persis `api-contract.md`. — **Selesai.**

### 15.4 Phase 4 — Fitur Baru: Analytics Tahunan & Weekly Recap

1. **Analytics Tahunan (`internal/analytics`):** `GET /api/v1/analytics/yearly?year=YYYY` (Header `X-Timezone`); agregasi sqlc per bulan kalender 1–12; `totalPagesRead`, `totalDurationSeconds`, `totalSessionsCount`, `activeDays`; bulan masa depan `isAvailable: false`.
2. **Weekly Recap In-App (`internal/recap`):** `GET /api/v1/recaps/weekly?weekStart=YYYY-MM-DD` (Header `X-Timezone`); read-model Senin pagi, dedup per `user + local week`, explicit empty state. Setiap hari dilengkapi `planName` (plus `dayNumber`/`totalDays`), `surahNameId`, `surahNameArabic`, `startPosition`/`endPosition` (dari sesi baca aktual), dan daftar `sessions`; level pekan menyertakan `planName` plan yang dominan di pekan itu. Refleksi diteruskan sebagai ciphertext E2E (`encryptedContent`/`encryptionIv`) tanpa dekripsi — backend tetap buta. Alasan jeda (`pauseReason`) tetap tidak disertakan.

**DoD Phase 4:** endpoint terdaftar di chi router `httpserver/router.go`; unit test agregasi tahunan & mingguan coverage penuh. — **Selesai** (`GET /api/v1/analytics/yearly`, `GET /api/v1/recaps/weekly`).

### 15.5 Matriks Validasi & Acceptance Test

| Fitur | Skenario Uji Validasi | Hasil yang Diharapkan |
|---|---|---|
| **Entitlement** | Purchase atau Renewal pada perangkat A, restore pada perangkat B | Snapshot entitlement identik di kedua perangkat |
| **Smart Recovery** | User Free melakukan `smart_recovery` berkali-kali dalam < 7 hari | Semua sukses — recovery gratis tanpa kuota untuk semua paket |
| **Target Change** | User Free 5x `target_change` berurutan | Semua sukses, `smart_recovery_count` tetap 0 |
| **Mode Jeda** | User Pro menjeda 45 hari berturut-turut | Berhasil tanpa `PAUSE_DURATION_EXCEEDED` |
| **Mode Jeda (Free)** | User Free menjeda 5 hari | Berhasil (batas baru); 6 hari ditolak `PAUSE_DURATION_EXCEEDED` |
| **Mode Jeda Downgrade** | Expiry Pro saat user dalam jeda 20 hari | Jeda tetap aktif hingga `paused_until`; Free limit hanya pada jeda berikutnya |
| **Arsip View vs Export** | User Free `GET /plans?status=completed` dan `/plans/archive/export` | List sukses, Export ditolak `422 ARCHIVE_EXPORT_PRO_REQUIRED` |
| **Reminder Custom Hour** | User Free set jam 22:00 (default 20:00) | Ditolak `422 REMINDER_CUSTOM_SEND_HOUR_PRO_REQUIRED` |
| **Reminder Quiet Hours** | User Free ubah jam tenang 22:00–04:30 | Berhasil tanpa penolakan tier |
| **Analytics Gate** | User Free panggil `/api/v1/analytics` | Ditolak `422 ANALYTICS_PRO_REQUIRED` |
| **Active Progress** | User Free panggil `GET /plans/active` | Berhasil menampilkan status jadwal hari ini |
| **Group Race** | 2 request join bersamaan saat grup Pro berisi 49 anggota | 1 sukses jadi anggota ke-50, 1 ditolak `409 GROUP_FULL` |
| **Group Host Free** | User Free membuat grup kedua | Ditolak `422 GROUP_HOST_LIMIT_EXCEEDED` |
| **Group Porsi Estafet** | Grup 50 anggota, targetDate 30 hari, mode estafet | Mushaf terbagi tepat 6.236 ayat tanpa memotong ayat; hari dipecah slot jam |
| **Group Mode Bersama (Tahap 2)** | Grup 10 anggota, target Juz 1–5 (±790 ayat), targetDate 30 hari, mode bersama | Setiap hari satu `daily goal` dibaca semua anggota; selesai bila 10/10 tuntas; progres hanya "M dari N" tanpa identitas |
| **Group Mode Guard** | Buat grup `mode: bersama` (ditunda) | Ditolak `422 GROUP_MODE_UNSUPPORTED` |
| **Group Consent** | Anggota belum memberi consent | Kemajuannya tersembunyi/anonim bagi anggota lain (`BR-GROUP-1`) |
| **Weekly Recap** | User Free `GET /recaps/weekly?weekStart=...` | Ditolak `422 WEEKLY_RECAP_PRO_REQUIRED` |

### 15.6 Protokol Teknis Wajib per Fase

1. **Update Kontrak & Dokumen:** sinkronkan perubahan ke dokumen terkait sebelum menulis kode migrasi.
2. **Tulis Migrasi (Goose Up/Down):** file migrasi baru tanpa mengedit yang lama; jalankan `goose up`.
3. **Generate Type-Safe Query (sqlc):** query di `db/queries/`, jalankan `sqlc generate`.
4. **Tulis Unit Test:** di `internal/<domain>/usecase/*_test.go` dengan mock repository (TDD).
5. **Implementasi Domain & Handler:** business logic di `usecase`, endpoint tipis di `handler`.
6. **Quality Gate:** `make check` (format, vet, full test) lulus 100% tanpa regresi.
7. **Handoff Mobile:** dokumentasikan perubahan payload ke tim mobile Flutter sebelum staging.

---

## 16. Utang Teknis MVP

- [ ] Integration test DB (`testcontainers-go`)
- [ ] Load test dasar untuk endpoint yang paling sering dipanggil (`today`, `quran/pages`)

Keduanya belum dikerjakan, bukan karena ditolak, melainkan karena belum diprioritaskan.

---

## 17. Definition of Done (Fase Selanjutnya)

Berlaku untuk seluruh fase di atas:

- [ ] Dokumen kebutuhan teknis fase itu tersedia sebelum kode ditulis
- [ ] Seluruh aturan bisnis fase itu punya test yang lolos pada PR yang sama
- [ ] Kasus data historis diuji: jeda, hari terlewat, ulang rencana, batal rencana, dan langganan berakhir tidak menghapus apa pun
- [ ] Batas paket Gratis dan Pro diuji, termasuk penolakan yang jelas saat batas dilampaui
- [ ] Tidak ada kemampuan gratis yang ikut bergantung pada pemeriksaan hak akses
- [ ] `make check` hijau: format, test, vet, dan validasi config
- [ ] Tidak ada data sensitif yang di-log
