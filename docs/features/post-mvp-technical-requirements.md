# Kebutuhan Teknis Pasca-MVP (Backend)

Satu dokumen kebutuhan teknis untuk seluruh fitur pasca-MVP, sesuai `docs/core/backend-roadmap.md` §9.1. Setiap fitur punya satu bagian; bagian ditulis sebelum kodenya dimulai.

**Rujukan:** `docs/core/prd-next-phase.md` (PRD bisnis pasca-MVP), `docs/core/qurafy-subs-pro.md` (paket Gratis/Pro), `docs/core/backend-requirements.md` (aturan engineering), `docs/core/api-contract.md` (kontrak API).

**Isi:**

1. Mode Jeda — sudah ditulis dan dikerjakan (Fase A)
2. Pengingat Harian — sudah ditulis dan dikerjakan (Fase A). Memuat satu **keputusan yang membalik** pilihan "tidak ada scheduler" pada §1.3 dan §1.7 — lihat §2.6. Pembalikan itu berlaku **hanya untuk pengingat**; Mode Jeda tetap tanpa scheduler.
3. Arsip Khatam — belum ditulis

---

# 1. Mode Jeda

**Aturan bisnis:** `BR-PAUSE-1` … `BR-PAUSE-12` (`docs/core/prd-next-phase.md` §6.4). **Checklist kerja:** `docs/core/backend-roadmap.md` §10.2. **Kontrak:** `docs/core/api-contract.md` §3.13 & §3.14.

Dokumen ini melengkapi PRD dengan keputusan teknis: bentuk skema, semantik rentang jeda, perlakuan baris jadwal di dalam rentang jeda, mekanika pembekuan rentetan hari, dan bentuk penolakan saat batas paket dilampaui.

## 1.1 Domain Model

Jeda adalah **penanda pada rencana yang sama**, bukan status baru dan bukan rencana kedua:

- `khatam_plans.status` tetap `active` selama jeda (`BR-PAUSE-2`), sehingga partial unique index `idx_khatam_plans_one_active_per_user` tidak berubah dan pengguna tidak dapat membuat rencana kedua.
- `plan_schedules.status` tetap hanya `completed`/`missed` (`BR-CORE-4`). Hari jeda **tidak** disimpan sebagai status baru; ia dikenali dari rentang jeda dan dilaporkan sebagai status turunan `paused` pada read model.
- Riwayat lampau tidak berubah karena jeda maupun resume (`BR-PAUSE-1`, `BR-PAUSE-9`).

Entitas:

| Entitas | Makna |
| --- | --- |
| `PlanPause` | Satu peristiwa jeda: urutan, tanggal mulai, tanggal selesai, besar pergeseran. Append-only. |
| Rentang jeda | Gabungan `[start_date, end_date]` dari seluruh `PlanPause` sebuah rencana. Dipakai untuk pembekuan rentetan, pengecualian `missed`, dan label kalender. |

Penanda "sedang dijeda" ada di `khatam_plans.paused_until` (nullable, `NULL` = berjalan). Diisi saat pause, dibersihkan saat resume.

## 1.2 Skema Database

Migration `0014_plan_pauses.sql` (up + down). `db/schema.sql` disunting bersamaan karena sqlc membaca file itu, bukan direktori `migrations/`.

```sql
CREATE TABLE IF NOT EXISTS plan_pauses (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    plan_id UUID NOT NULL REFERENCES khatam_plans(id) ON DELETE CASCADE,
    sequence INTEGER NOT NULL,
    start_date DATE NOT NULL,
    end_date DATE NOT NULL,
    shift_days INTEGER NOT NULL DEFAULT 0,
    reason_code TEXT NULL,
    reason_note TEXT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT uq_plan_pauses_plan_sequence UNIQUE (plan_id, sequence),
    CONSTRAINT ck_plan_pauses_range CHECK (end_date >= start_date),
    CONSTRAINT ck_plan_pauses_reason_code
        CHECK (reason_code IS NULL OR reason_code IN ('sick', 'travel', 'work', 'menstruation', 'family', 'rest', 'other', 'postpartum')),
    CONSTRAINT ck_plan_pauses_reason_note_length
        CHECK (reason_note IS NULL OR char_length(reason_note) <= 280)
);

CREATE INDEX IF NOT EXISTS idx_plan_pauses_plan_id ON plan_pauses(plan_id);

ALTER TABLE khatam_plans ADD COLUMN paused_until DATE NULL;
```

Catatan desain:

- Tanggal memakai `DATE`, bukan `TIMESTAMPTZ`, mengikuti `plan_schedules.scheduled_date` dan `khatam_plans.start_date`/`target_date`. Hari adalah unit keputusan pengguna ("jeda sampai tanggal 20"), bukan jam.
- `shift_days` diisi saat jeda berakhir (resume), karena lama jeda aktual bergantung pada kapan pengguna kembali. Nilai 0 pada baris yang belum di-resume.
- `sequence` menjamin rentang tidak tumpang tindih dan tetap bersambung saat diperpanjang.
- `reason_code` dan `reason_note` opsional (migrasi `0015`). Jeda tetap satu langkah saat pengguna sedang dalam keadaan terburuk, dan alasan hanya pelengkap — bukan gerbang. Kode dibatasi himpunan tetap agar riwayat jeda bisa diagregasi; catatan dibatasi 280 karakter dan disimpan sebagai teks biasa. **Catatan alasan adalah tulisan pribadi pengguna (sakit, nifas) dan tidak boleh masuk log.** Bila kelak catatan ini perlu dilindungi, jalurnya sama dengan refleksi: enkripsi di klien.

## 1.3 Semantik Rentang Jeda

1. **Mulai.** Bila jadwal hari ini **belum** `completed`, `start_date` = hari ini. Bila hari ini sudah `completed`, `start_date` = besok — pengguna tidak menerima pergeseran target untuk hari yang sudah ia baca. Perilaku ini sama dengan regenerate yang sudah ada (`internal/khatam/usecase/regenerate.go`, yang memulai dari besok bila hari ini selesai).
2. **Selesai.** `end_date` wajib diisi (`BR-PAUSE-4`) dan harus `>= start_date`. Jeda tanpa tanggal selesai ditolak.
3. **Perpanjangan.** `POST pause` saat rencana sedang dijeda (`paused_until IS NOT NULL`) membuat baris baru dengan `sequence + 1` dan `start_date = end_date baris sebelumnya + 1 hari`, sehingga gabungan rentangnya bersambung tanpa celah dan tanpa tumpang tindih. Dihitung sebagai jeda baru terhadap batas `BR-PAUSE-5` (`BR-PAUSE-6`). Pause yang dinyatakan setelah jeda sebelumnya berakhir adalah jeda baru yang mulai hari ini, bukan perpanjangan.
4. **Resume lebih awal.** Bila resume dipanggil sebelum `end_date`, baris jeda **dipotong**: `end_date` diisi tanggal resume dan `shift_days` diisi lama aktual. Tanpa pemotongan, hari setelah resume tetap dianggap beku — pengguna kehilangan rentetan dan kalender menandai hari yang seharusnya ia baca sebagai `paused`. Ini metadata jeda, bukan data pengguna, jadi tidak menyentuh §2.3 PRD.
5. **Akhir jeda tanpa resume.** Bila `paused_until` sudah lewat dan pengguna belum memanggil resume, resume dijalankan **malas** pada request berikutnya (lihat §1.7). Tidak ada scheduler.
6. **Batas paket** dibaca lewat `pkg/entitlement` (`Resolver`, bawaan Gratis). Gratis: 3 hari per jeda, 2 kali per rencana (total pergeseran maksimal 6 hari). Pro: 30 hari per jeda, 6 kali per rencana, total pergeseran maksimal 90 hari. Pembekuan rentetan berlaku untuk semua paket.

### 1.3.1 Alasan Jeda

- `reasonCode` opsional, satu nilai per chip di aplikasi: `sick`, `travel`, `work`, `menstruation`, `family`, `rest`, `other`. `postpartum` diterima sebagai nilai cadangan untuk chip nifas yang belum dipakai. Nilai di luar himpunan itu ditolak `PAUSE_REASON_INVALID` (400).
- `reasonNote` opsional, maksimal 280 karakter, ditolak `PAUSE_REASON_NOTE_TOO_LONG` (400) bila lebih panjang, dan ditolak `PAUSE_REASON_INVALID` bila diisi tanpa `reasonCode`. Catatan kosong atau berisi spasi saja disimpan sebagai kosong.
- Setiap jeda menyimpan alasannya sendiri, termasuk saat memperpanjang: perpanjangan adalah baris jeda baru, jadi pengguna dapat menyebut alasan berbeda pada perpanjangan.
- Alasan tidak memengaruhi satu pun perhitungan: panjang jeda, pergeseran target, pembekuan rentetan, dan pembersihan baris berjalan sama saja dengan atau tanpa alasan.
- Alasan dikembalikan pada `pauses[]` di plan aktif, detail, overview, dan response pause, sehingga pengguna dapat melihat riwayat jedanya sendiri.

## 1.4 Perlakuan Baris Jadwal di Dalam Rentang Jeda

1. **Tidak pernah ditandai `missed`.** `MarkPastSchedulesAsMissed` diberi pengecualian: baris yang tanggalnya di dalam rentang jeda tidak diubah statusnya. Klausa `status IS NULL` yang sudah ada tetap dipertahankan — itulah jaminan `BR-PAUSE-9`: jeda yang dinyatakan setelah sebuah hari ditandai `missed` tidak membatalkan status itu.
2. **Dilaporkan sebagai `paused`.** Read model (`overview`, `schedules`, `today`, `plans/active`) menandai baris berstatus `NULL` yang tanggalnya di dalam rentang jeda dengan status turunan `paused`. **Status persisted menang:** baris yang sudah `completed` tetap dilaporkan `completed`, termasuk bacaan lebih awal selama jeda (`BR-PAUSE-8`). Status `paused` tidak pernah ditulis ke database.
3. **Dihapus saat resume.** Penyusunan ulang jadwal saat resume menghapus baris di dalam rentang jeda yang **belum tersentuh**. Baris dianggap tersentuh dan wajib disimpan bila salah satu benar:
   - `status = 'completed'`;
   - punya baris `reading_sessions`;
   - punya baris `schedule_reflections`.

   Alasannya: hari itu ditangguhkan pengguna sehingga bukan riwayat yang pernah dijalani, dan membiarkannya membuat `total_days` menghitung hari jeda sebagai hari baca. `totalDays` yang dipakai progress adalah **jumlah hari baca**, bukan jumlah hari kalender: baris hasil penyusunan ulang dimulai dari posisi bacaan terakhir, jadi hari jeda tidak lagi punya jadwal. Guard `touched` wajib ada karena `reading_sessions.schedule_id` dan `schedule_reflections.schedule_id` keduanya `ON DELETE CASCADE` — tanpa guard, bacaan lebih awal dan refleksinya ikut terhapus (`BR-CORE-2`).
4. **Guard `touched` pada penghapusan baris ke depan.** `DeleteFutureKhatamSchedules` (dipakai regenerate, dan dipakai resume saat jeda berakhir lebih awal) juga menghapus baris `completed` yang punya sesi bacaan atau refleksi. Query diberi guard yang sama, dan `startRegenDate` dimajukan melewati baris terakhir yang disimpan agar tidak lahir dua baris dengan `scheduled_date` yang sama (`UNIQUE (plan_id, day_number)` tidak mencegah duplikasi tanggal, dan `FindTodayScheduleByPlanID` memakai `LIMIT 1` sehingga hasilnya tidak deterministik).

## 1.5 Pergeseran Target

1. Diterapkan **saat resume**, bukan saat pause (`BR-PAUSE-12`).
2. `shiftDays` = jumlah hari dalam rentang jeda aktual (`timeutil.DaysInclusive`, inklusif), dijumlahkan untuk seluruh jeda yang sudah berakhir.
3. `target_date` baru = `target_date` lama + `shiftDays`.
4. **Clamp kelayakan.** Mesin generate menolak rentang yang lebih panjang dari sisa ayat (`remainingVerses >= totalDays`). Resume di dekat akhir rencana bisa meminta rentang yang mustahil, sehingga target dijepit ke tanggal terjauh yang masih layak dan pergeseran yang benar-benar terjadi itulah yang dilaporkan. Clamp yang sama dipakai saat menghitung proyeksi pada response pause, supaya yang dijanjikan ke pengguna sama dengan yang terjadi.
5. Response pause memuat proyeksi (`projectedTargetDate`, `shiftDays`); response resume memuat pergeseran aktual (`oldTargetDate`, `newTargetDate`, `shiftDays`, `resumedFrom`).
6. Penyusunan ulang memakai mesin generate yang sama dengan regenerate (`backend-requirements.md` §2.4 — satu mesin, dua pemicu): mulai dari tanggal resume (atau sehari setelah baris tersentuh terakhir), dari posisi bacaan terakhir yang terekam, sampai `target_date` baru. Seluruh langkah berjalan dalam satu transaksi database (`backend-requirements.md` §2.5), dibuka dengan `SELECT … FOR UPDATE` pada baris rencana agar double-tap dan resume malas yang bersamaan tidak saling menimpa.
7. Penomoran hari baru memakai `MAX(day_number) + i + 1`, bukan `COUNT(*) + i + 1`. Setelah baris tengah riwayat dihapus, `day_number` tidak lagi rapat dan penomoran berbasis jumlah baris akan menabrak `UNIQUE (plan_id, day_number)`.

## 1.6 Pembekuan Rentetan Hari (`BR-PAUSE-7`)

Empat permukaan harus sepakat:

| # | Permukaan | Berkas | Perlakuan hari jeda |
| --- | --- | --- | --- |
| 1 | Rentetan pada Plan Detail | `internal/khatam/usecase/overview.go` (`computeStreakFromRows`) | Baris `paused` dilewati seperti `today`/`upcoming`: tidak menambah, tidak memutus. |
| 2 | Penghitung rentetan global (jalur tulis) | `internal/analytics/repository/analytics_repository.go` (`RecordSessionRollup`) | Celah hari yang seluruhnya di dalam rentang jeda diperlakukan seperti "kemarin": rentetan dilanjutkan dari nilai sebelum jeda, bukan direset ke 1. |
| 3 | Reset kedaluwarsa (jalur baca) | dipindah dari `analytics_repository.go` ke `internal/analytics/usecase/analytics.go` | Aturan yang sama; sekaligus memindahkan aturan bisnis ke usecase sesuai `backend-requirements.md` §2.1. |
| 4 | Kalender konsistensi | `internal/analytics/usecase/analytics.go` (`computeMonthlyOverview`) | Hari tanpa statistik bacaan yang jatuh di dalam rentang jeda diberi status `paused`, bukan `missed`. |

**Cakupan pembekuan dibatasi pada rencana aktif.** Rentang jeda hidup lebih lama dari rencananya; tanpa pembatasan, rentang milik rencana yang sudah dibatalkan akan terus membekukan rentetan rencana berikutnya. Kalender konsistensi memakai seluruh rentang milik pengguna (ia memang riwayat), sedangkan rentetan memakai rentang rencana yang sedang berjalan.

Rentang jeda mencapai layer analytics lewat interface kecil yang didefinisikan di usecase analytics dan diimplementasikan adapter di `cmd/api/main.go` (pola `scheduleAdapter`), sehingga domain khatam tetap pemilik tabel `plan_pauses`.

Cache `GET /api/v1/analytics` (TTL 1 jam, key `analytics:global:<userId>:…`) diinvalidasi setelah pause dan resume berhasil, agar pengguna tidak melihat rentetan atau kalender lama dari response cache.

## 1.7 Resume Malas

Resume malas dijalankan pada jalur baca yang memuat rencana (`/plans/active`, `/plans/:id`, `/plans/:id/overview`, `/today`) ketika `paused_until` sudah lewat tanggal. Mekanismenya sama dengan `MarkPastMissed` yang sudah berjalan di jalur baca: operasi kecil, idempoten, dan aman diulang. Setelah selesai, read model mengembalikan keadaan yang sudah di-resume.

`POST /resume` tetap ada dan tetap menjadi jalur eksplisit untuk resume lebih awal dari `end_date`.

## 1.8 Idempotency dan Konkurensi

1. Endpoint pause dan resume menerima `requestId` (`BR-CORE-8`). Nilainya **opsional**: bila kosong, kunci diturunkan dari isi permintaan, jadi mobile tidak wajib mengirim apa pun. Kunci selalu **dinamai per endpoint dan per pengguna**, bukan global — kunci global membuat `requestId` yang sama pada dua endpoint saling menimpa, dan memungkinkan satu pengguna memakai ulang `requestId` pengguna lain.
   - Kunci turunan pause = hash(`planId`, `endDate`, `reasonCode`, `reasonNote`). Keadaan rencana sengaja tidak ikut, supaya retry yang tiba setelah percobaan pertama berhasil tetap memetakan ke aksi yang sama.
   - Entri cache hanya dipercaya selama rencana memang masih memegang jeda itu (`pausedUntil` sama dengan `endDate` yang diminta). Setelah resume, permintaan yang identik adalah aksi baru, bukan pengulangan.
   - Kunci turunan resume = hash(`planId`, `pauseId`) dan diperiksa **sebelum** pemeriksaan "sedang dijeda", supaya retry setelah resume berhasil mengembalikan snapshot, bukan 409. Kunci global yang dipakai endpoint lain membuat `requestId` yang sama pada dua endpoint berbeda saling menimpa, dan memungkinkan satu pengguna memakai ulang `requestId` pengguna lain.
2. Pada hit, response dibangun ulang dari keadaan tersimpan (baris jeda terakhir dan proyeksinya), bukan dari nilai yang dihitung ulang, agar body-nya sama dengan panggilan pertama.
3. `UNIQUE (plan_id, sequence)` menjadi jaring pengaman terakhir bila dua request lolos bersamaan.
4. Kedua endpoint berada di belakang `RateLimiter` seperti `/schedules/:id/complete`.

## 1.9 Paket Gratis dan Pro

Jeda tersedia di semua paket; yang berbeda hanya batasnya. Rentetan yang dibekukan **bukan** fitur berbayar (`BR-PAUSE-7`). Batas dibaca lewat `pkg/entitlement` dengan implementasi bawaan Gratis; implementasi Pro menyusul bersama fase langganan tanpa mengubah usecase pause.

Batas total pergeseran diperiksa saat pause memakai **proyeksi** (`SUM(shift_days) + proyeksi`), bukan hanya `SUM(shift_days)`, karena nilai aktual baru tercatat saat resume. Tanpa itu batas 90 hari tidak dapat ditegakkan.

`BR-PAUSE-11` (pengingat dihentikan selama jeda dan diganti satu pesan saat jeda berakhir) **ditunda** karena fitur pengingat belum ada; roadmap menempatkan Pengingat (10.1) sejalur dengan Mode Jeda (10.2). Yang disiapkan sekarang: keadaan jeda dapat dibaca dari `khatam_plans.paused_until` dan `plan_pauses`, sehingga fitur pengingat tinggal menghormatinya.

## 1.10 Matriks Error

| HTTP Status | Error Code | Keterangan |
| --- | --- | --- |
| `400` | `PAUSE_END_DATE_REQUIRED` | `endDate` kosong atau bukan format `YYYY-MM-DD`. |
| `400` | `PAUSE_REASON_INVALID` | `reasonCode` tidak dikenal, atau `reasonNote` diisi tanpa `reasonCode`. |
| `400` | `PAUSE_REASON_NOTE_TOO_LONG` | `reasonNote` melampaui 280 karakter. |
| `400` | `INVALID_REQUEST` | `endDate` sebelum tanggal mulai jeda, atau payload tidak valid. |
| `404` | `KHATAM_PLAN_NOT_FOUND` | Rencana tidak ada atau bukan milik pengguna. |
| `409` | `KHATAM_PLAN_NOT_ACTIVE` | Rencana sudah `completed`/`cancelled`; jeda dan resume tidak berlaku. |
| `409` | `PLAN_NOT_PAUSED` | Resume diminta pada rencana yang tidak sedang dijeda. |
| `422` | `PAUSE_DURATION_EXCEEDED` | Panjang jeda melampaui batas paket. |
| `422` | `PAUSE_COUNT_EXCEEDED` | Jumlah jeda per rencana melampaui batas paket. |
| `422` | `PAUSE_TOTAL_SHIFT_EXCEEDED` | Total pergeseran target melampaui batas paket. |
| `500` | `INTERNAL_SERVER_ERROR` | Kesalahan internal. |

Semua pesan penolakan menyebut batas yang dilampaui beserta angkanya, tanpa bahasa yang menyalahkan pengguna.

## 1.11 Checklist Verifikasi

- [ ] Jeda tanpa `endDate` ditolak; `endDate` sebelum tanggal mulai ditolak (`BR-PAUSE-4`).
- [ ] Alasan jeda opsional; kode tak dikenal dan catatan tanpa kode ditolak 400; catatan >280 karakter ditolak 400; catatan kosong tidak tersimpan.
- [ ] Setiap chip alasan di aplikasi diterima server satu per satu (uji tabel).
- [ ] Panjang jeda dan jumlah jeda ditolak saat melampaui batas paket, dengan pesan yang menyebut batasnya (`BR-PAUSE-5`).
- [ ] Perpanjangan jeda dihitung sebagai jeda baru (`BR-PAUSE-6`).
- [ ] Rencana yang dijeda tetap satu-satunya rencana aktif; rencana kedua tetap ditolak (`BR-PAUSE-2`, `BR-CORE-1`).
- [ ] Tidak ada baris `plan_schedules` atau `reading_sessions` lampau yang berubah atau terhapus karena jeda maupun resume (`BR-PAUSE-1`, `BR-PAUSE-9`).
- [ ] Baris dalam rentang jeda yang `completed`, punya sesi, atau punya refleksi tidak ikut dibersihkan saat resume; regenerasi tidak menghapus baris yang punya sesi/refleksi.
- [ ] Resume melanjutkan dari posisi bacaan terakhir yang terekam, bukan dari posisi menurut jadwal (`BR-PAUSE-3`).
- [ ] Resume lebih awal memotong baris jeda sehingga rentetan tidak beku pada hari yang seharusnya dibaca.
- [ ] Resume di dekat akhir rencana tidak gagal: target dijepit ke tanggal yang masih layak.
- [ ] Bacaan selama jeda tetap tercatat, menggeser posisi lanjutan, dan tetap `completed` (`BR-PAUSE-8`).
- [ ] Rentetan hari tidak berkurang karena jeda, pada keempat permukaan.
- [ ] Hari jeda tidak mengunci jadwal dan tidak muncul sebagai `missed`.
- [ ] Target bergeser sebesar lama jeda aktual, dan pengguna diberi tahu (`BR-PAUSE-12`).
- [ ] Batal rencana saat dijeda berjalan dan riwayat bacaan tetap ada; rentang jeda rencana yang dibatalkan tidak membekukan rencana berikutnya (`BR-PAUSE-10`).
- [ ] `requestId` yang sama tidak memakan kuota jeda dua kali, dan tidak bentrok dengan endpoint lain (`BR-CORE-8`).
- [ ] `make check` hijau.

---

# 2. Pengingat Harian

**Aturan bisnis:** `BR-REM-1` … `BR-REM-11` (`docs/core/prd-next-phase.md` §5.4), ditambah `BR-PAUSE-11` (`docs/core/prd-next-phase.md` §6.4) yang ditunda saat Mode Jeda. **Checklist kerja:** `docs/core/backend-roadmap.md` §10.1. **Kontrak:** `docs/core/api-contract.md` §4.

Dokumen ini melengkapi PRD dengan keputusan teknis: kanal pengiriman, bentuk skema, jenis pengingat, semantik jam tenang dan pergeseran waktu kirim, cara penjadwalan, perlakuan saat rencana dijeda, isi pesan, dan cara mengukur kegunaan.

## 2.1 Domain Model

Pengingat adalah **preferensi tingkat-pengguna**, sementara **pengirimannya terikat pada rencana yang berjalan**:

- Baris `user_reminders` menyimpan sakelar per jenis. Ia milik pengguna, bukan milik rencana, sehingga rencana yang selesai dan diganti tidak menghapus pilihan pengguna (`BR-REM-1`).
- Sebaliknya, tidak ada pengingat yang pernah dikirim tanpa rencana aktif. Ikatan itu diperiksa **saat kirim**, bukan saat pengguna menyalakan pengingat (`BR-REM-8`).
- `khatam_plans.status` tidak berubah dan tidak ada status baru yang lahir dari fitur ini.
- Riwayat tidak tersentuh: tidak ada baris `plan_schedules`, `reading_sessions`, atau `schedule_reflections` yang ditulis, diubah, atau dihapus oleh fitur ini (`prd-next-phase.md` §2.3).

Entitas:

| Entitas | Makna |
| --- | --- |
| `ReminderSharedSettings` | Satu baris per pengguna: zona waktu, jam kirim, jam tenang, izin tetap diingatkan saat jeda. |
| `UserReminder` | Satu baris per (pengguna, jenis): sakelar, waktu kirim berikutnya, kursor rekonsiliasi. |
| `UserDevice` | Satu perangkat terdaftar beserta token push-nya. |
| `ReminderLog` | Satu baris per (pengguna, tanggal lokal, jenis). Catatan durable pengiriman, pelewatan, dan pembukaan. |

**Jam kirim adalah satu untuk pengguna, bukan satu per jenis.** PRD §5.3 berbunyi "Pengguna memilih **satu jam** yang paling memungkinkan untuk membaca". Karena itu `send_hour` tinggal di `user_reminder_settings`, bukan di `user_reminders`. Konsekuensinya tiga jenis pengingat tidak pernah terpisah jamnya, sehingga tabrakan antar jenis hanya mungkin terjadi pada jenis yang jatuh tempo di hari yang sama — dan itu ditangani §2.3.

## 2.2 Skema Database

Migration `0017_daily_reminders.sql` (up + down). `db/schema.sql` disunting bersamaan karena sqlc membaca file itu, bukan direktori `migrations/`.

```sql
CREATE TABLE IF NOT EXISTS user_reminder_settings (
    user_id UUID PRIMARY KEY REFERENCES users(id) ON DELETE CASCADE,
    timezone TEXT NOT NULL DEFAULT 'Asia/Jakarta',
    send_hour SMALLINT NOT NULL DEFAULT 20,
    quiet_hours_enabled BOOLEAN NOT NULL DEFAULT TRUE,
    quiet_hours_start_minutes SMALLINT NOT NULL DEFAULT 1320,
    quiet_hours_end_minutes SMALLINT NOT NULL DEFAULT 270,
    remind_during_pause BOOLEAN NOT NULL DEFAULT FALSE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT ck_urs_send_hour CHECK (send_hour BETWEEN 0 AND 23),
    CONSTRAINT ck_urs_quiet_start CHECK (quiet_hours_start_minutes BETWEEN 0 AND 1439),
    CONSTRAINT ck_urs_quiet_end CHECK (quiet_hours_end_minutes BETWEEN 0 AND 1439),
    CONSTRAINT ck_urs_quiet_nonempty
        CHECK (NOT quiet_hours_enabled OR quiet_hours_start_minutes <> quiet_hours_end_minutes)
);

CREATE TABLE IF NOT EXISTS user_reminders (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    kind TEXT NOT NULL,
    is_active BOOLEAN NOT NULL DEFAULT FALSE,
    next_send_at TIMESTAMPTZ NULL,
    last_reconciled_at TIMESTAMPTZ NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT uq_user_reminders_user_kind UNIQUE (user_id, kind),
    CONSTRAINT ck_user_reminders_kind CHECK (kind IN ('daily', 'weekend', 'behind'))
);

CREATE INDEX IF NOT EXISTS idx_user_reminders_due
    ON user_reminders (next_send_at) WHERE is_active AND next_send_at IS NOT NULL;
CREATE INDEX IF NOT EXISTS idx_user_reminders_dormant
    ON user_reminders (last_reconciled_at NULLS FIRST) WHERE is_active AND next_send_at IS NULL;

CREATE TABLE IF NOT EXISTS user_devices (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    token TEXT NOT NULL,
    platform TEXT NOT NULL,
    device_id TEXT NULL,
    is_active BOOLEAN NOT NULL DEFAULT TRUE,
    last_seen_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    invalidated_at TIMESTAMPTZ NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT uq_user_devices_token UNIQUE (token),
    CONSTRAINT ck_user_devices_platform CHECK (platform IN ('android', 'ios', 'web'))
);

CREATE INDEX IF NOT EXISTS idx_user_devices_active ON user_devices (user_id) WHERE is_active;

CREATE TABLE IF NOT EXISTS reminder_logs (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    plan_id UUID NULL REFERENCES khatam_plans(id) ON DELETE SET NULL,
    kind TEXT NOT NULL,
    local_date DATE NOT NULL,
    pause_ended_on DATE NULL,
    scheduled_at TIMESTAMPTZ NULL,
    sent_at TIMESTAMPTZ NULL,
    status TEXT NOT NULL,
    skip_reason TEXT NULL,
    provider_message_id TEXT NULL,
    device_count INTEGER NOT NULL DEFAULT 0,
    attempt_count INTEGER NOT NULL DEFAULT 0,
    opened_at TIMESTAMPTZ NULL,
    open_source TEXT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT uq_reminder_logs_slot UNIQUE (user_id, local_date, kind),
    CONSTRAINT ck_reminder_logs_kind CHECK (kind IN ('daily', 'weekend', 'behind', 'resume')),
    CONSTRAINT ck_reminder_logs_status
        CHECK (status IN ('pending', 'sent', 'failed', 'cancelled', 'skipped')),
    CONSTRAINT ck_reminder_logs_skip_reason
        CHECK (skip_reason IS NULL OR skip_reason IN
            ('quiet_hours', 'no_valid_slot', 'already_read', 'tier_limit',
             'higher_priority_sent', 'missed_window')),
    CONSTRAINT ck_reminder_logs_open_source
        CHECK (open_source IS NULL OR open_source IN ('push_tap', 'app_open')),
    CONSTRAINT ck_reminder_logs_resume CHECK ((kind = 'resume') = (pause_ended_on IS NOT NULL))
);

CREATE UNIQUE INDEX IF NOT EXISTS uq_reminder_logs_resume_pause
    ON reminder_logs (user_id, pause_ended_on) WHERE kind = 'resume';

CREATE INDEX IF NOT EXISTS idx_reminder_logs_user_date ON reminder_logs (user_id, local_date DESC);
CREATE INDEX IF NOT EXISTS idx_reminder_logs_pending ON reminder_logs (created_at) WHERE status = 'pending';
CREATE INDEX IF NOT EXISTS idx_reminder_logs_sent ON reminder_logs (sent_at DESC) WHERE status = 'sent';
CREATE INDEX IF NOT EXISTS idx_reminder_logs_plan ON reminder_logs (plan_id);
```

Catatan desain:

- **Empat tabel, bukan tiga.** `docs/core/backend-roadmap.md` §10.1 menyebut `user_reminders` memuat "jam kirim, zona waktu, jam tenang, jenis pengingat, aktif". Kolom tingkat-pengguna dipisah ke `user_reminder_settings` karena menaruhnya di tiap baris jenis berarti satu nilai yang sama hidup di sampai tiga baris, dan penulisan yang hanya menyasar satu baris akan membuatnya melenceng tanpa error. Pemisahan ini juga memberi setiap field tepat satu rumah. Baris roadmap itu ikut diperbarui.
- `kind` pada `user_reminders` sengaja tidak memuat `resume`. Pesan saat jeda berakhir bersifat sistem: ia tidak pernah punya baris pengaturan, sehingga tidak dapat dimatikan dan tidak dapat dinyalakan keliru (§2.9).
- `send_hour` bertipe menit-dari-tengah-malam pada jam tenang, tetapi jam bulat pada jam kirim. Jam kirim sengaja hanya jam bulat: pengguna memilih "jam 8 malam", dan menit tidak menambah kemampuan apa pun yang diminta PRD.
- `next_send_at` adalah **waktu kirim berikutnya yang sudah memperhitungkan jam tenang** (§2.4) dan **penanda dorman** ketika `NULL` (§2.6).
- `last_reconciled_at` adalah kursor bergilir untuk menghidupkan kembali baris dorman. Ia tidak memakai `updated_at` karena kolom itu harus tetap berarti "pengguna mengubah ini".
- `reminder_logs.plan_id` nullable dengan `ON DELETE SET NULL`. `BR-REM-8` menuntut pengingat terikat pada rencana yang berjalan **saat kirim**, tetapi catatan pengukuran harus bertahan kalau rencana dihapus. Ikatan ditegakkan saat kirim, bukan lewat `NOT NULL`.
- `reminder_logs.pause_ended_on` hanya terisi pada baris `resume`, dijaga constraint `ck_reminder_logs_resume`. Indeks unik parsial `uq_reminder_logs_resume_pause` menjamin satu pesan kembali per jeda (`BR-PAUSE-11`). Dua rentang jeda tidak mungkin berbagi `end_date` karena `plan_pauses.sequence` unik dan perpanjangan wajib mulai sehari setelah `end_date` sebelumnya (`plan_pauses` §1.3).
- **Tidak ada token yang disimpan di `reminder_logs`.** Yang dicatat hanya `device_count`. Token hidup di `user_devices` dan tidak pernah masuk log (`BR-REM-7`).

### Pembagian penegakan batas

`AGENTS.md` §3 dan `backend-requirements.md` §2 menuntut batas ditegakkan di database **dan** di service layer. Yang ditegakkan di mana:

| Batas | Di mana | Mekanisme |
| --- | --- | --- |
| Satu pengingat per (pengguna, tanggal lokal, jenis) | **DB** | `uq_reminder_logs_slot`. Jalur kirim mengklaim slot dengan `INSERT … ON CONFLICT (user_id, local_date, kind) DO NOTHING RETURNING id`. Tidak ada baris yang kembali berarti slot sudah diambil. Aman dari balapan. |
| Satu pengingat per pengguna per hari lokal | **Service** | Prioritas `resume` > `behind` > `weekend` > `daily` (§2.3); yang kalah dicatat `skipped` dengan `skip_reason = 'higher_priority_sent'`. |
| Satu pesan kembali per jeda | **DB** | `uq_reminder_logs_resume_pause` (parsial). |
| Satu baris pengaturan per (pengguna, jenis) | **DB** | `uq_user_reminders_user_kind`. |
| Langit-langit frekuensi paket (`BR-REM-2`) | **Service** | `entitlement.Limits.ReminderMaxPerDay`. Indeks unik tidak dapat menyatakan angka yang berbeda per paket. Dihitung dari `reminder_logs` dengan `status IN ('sent', 'pending')` — baris `failed`/`skipped`/`cancelled` tidak sampai ke pengguna, jadi tidak memakan jatah. |
| Jenis Pro tidak tersedia di paket Gratis | **Service** | Seam tier (§2.12) → `REMINDER_TIER_REQUIRED`. |
| Jam tenang menyisakan minimal 4 jam bebas per hari | **Service** | `REMINDER_QUIET_HOURS_TOO_LONG`. |

## 2.3 Semantik Jenis Pengingat

Empat jenis, tiga di antaranya dapat dimatikan pengguna:

| Jenis | Paket | Sakelar | Pemicu |
| --- | --- | --- | --- |
| `daily` | Gratis (`MR-7`) | Ada | Jatuh tempo setiap hari lokal, kecuali pengguna sudah membaca hari itu (`BR-REM-10`). |
| `weekend` | Pro | Ada | Jatuh tempo pada hari **Jumat** lokal, yaitu sehari sebelum akhir pekan (Sabtu–Minggu). |
| `behind` | Pro | Ada | Jatuh tempo bila ada minimal **satu** hari lampau yang belum dibaca. |
| `resume` | Semua | **Tidak ada** | Rencana yang dijeda selesai masa jedanya, dalam jendela 72 jam (`BR-PAUSE-11`). |

**Satu kiriman per pengguna per hari lokal.** Bila lebih dari satu jenis jatuh tempo pada hari yang sama, hanya satu yang dikirim, dipilih menurut prioritas `resume` > `behind` > `weekend` > `daily`. Jenis yang kalah dicatat `skipped` dengan `skip_reason = 'higher_priority_sent'`.

Alasannya kutipan PRD §5.4 sendiri: *"Yang dibeli Pro adalah pengingat yang tepat sasaran, **bukan pengingat yang lebih banyak**."* Tanpa aturan ini, hari Jumat di mana pengguna juga tertinggal akan memicu tiga notifikasi pada jam yang sama — persis risiko yang PRD §5.7 sebut sebagai risiko utama. Batas tiga per hari (`BR-REM-2`, `qurafy-subs-pro.md` §6.7) tetap dijaga sebagai **langit-langit**, bukan target; membatasi diri pada satu per hari tidak pernah melanggar langit-langit.

**Ambang `behind` adalah satu hari lampau.** Angka ini tidak ada di PRD dan ditetapkan di sini. Perhitungannya **diturunkan dari jadwal, bukan dibaca dari kolom `status`**: baris dihitung tertinggal bila `scheduled_date < hari ini` dan `status IS NULL OR status = 'missed'`. Sebabnya `MarkPastSchedulesAsMissed` hanya berjalan di jalur baca aplikasi (`internal/khatam/usecase/schedule.go`, `overview.go`, `plan.go`), sehingga pengguna yang belum membuka aplikasi akan selamanya terlihat tidak tertinggal kalau kita membaca kolom `status` saja.

**Konsekuensi yang perlu diketahui:** karena `behind` berprioritas di atas `daily`, pengguna yang melewatkan satu hari akan menerima pesan `behind`, bukan `daily`. Itu memang tujuannya — `behind` lebih informatif daripada `daily` — tetapi berarti isi `daily` tidak selalu tiba setiap hari.

## 2.4 Jam Tenang dan Waktu Kirim Terdekat (`BR-REM-4`)

Kontrak: *"Pengingat yang jatuh pada jam tenang digeser ke waktu terdekat yang diizinkan, atau dibatalkan bila tidak ada waktu yang layak."*

### Bentuk jendela

Jendela `[StartMinutes, EndMinutes)` dihitung dalam menit dari tengah malam lokal, dan boleh membelit tengah malam:

- **Membelit** saat `StartMinutes > EndMinutes` (mis. 22:00 → 270, yaitu `[1320, 270)`): `isQuiet(m) = m >= StartMinutes || m < EndMinutes`.
- **Tidak membelit** saat `StartMinutes < EndMinutes`: `isQuiet(m) = StartMinutes <= m && m < EndMinutes`.
- `StartMinutes == EndMinutes` dengan `Enabled = true` ditolak saat validasi (`REMINDER_QUIET_HOURS_INVALID`). Jendela berpanjang nol ambigu — tidak ada jam tenang, atau sepanjang hari? — jadi ia ditolak daripada ditebak. `Enabled = false` adalah cara pengguna menyatakan "tidak ada jam tenang".

Nilai bawaan: 22:00 sampai 04:30, aktif. Dipilih karena mencakup jam tidur lazim tanpa menelan waktu setelah Isya.

### Arti "waktu yang layak"

| Konstanta | Nilai | Alasan |
| --- | --- | --- |
| `MaxShift` | 120 menit | Dorongan dalam dua jam dari jam pilihan masih terbaca sebagai "sekitar jam yang saya minta". Di luar itu pengingatnya bukan lagi yang dipilih pengguna, dan semangat `BR-REM-5` rusak. |
| Satu hari lokal yang sama | syarat keras | Menggeser melewati tengah malam akan merusak dedup `local_date`, pemeriksaan "sudah baca hari ini" (`BR-REM-10`), dan hitungan harian (`BR-REM-2`). Tidak pernah melewati tengah malam. |
| `MinAllowedWindow` | 240 menit | Penjaga validasi: jam tenang tidak boleh menyisakan kurang dari empat jam bebas per hari. Ini menutup jendela patologis berdurasi hampir 24 jam yang membuat hampir semua jam kirim tak terpecahkan. |
| `ResumeWindow` | 72 jam | Berapa lama setelah jeda berakhir pesan kembali masih relevan (§2.9). |

### Algoritma

`ResolveSendSlot(localDay time.Time, sendHour int, quiet QuietHours, loc *time.Location) (time.Time, bool)` — fungsi murni, tanpa I/O:

1. Bila jam tenang tidak aktif, kembalikan tengah malam lokal + `sendHour`.
2. Hitung `target = time.Date(tahun, bulan, hari, sendHour, 0, 0, 0, loc)`.
3. Bila `target` tidak di dalam jam tenang, kembalikan `target`.
4. Bila `target` di dalam jam tenang, dua kandidat dihitung: **maju** = ujung jendela tenang, dan **mundur** = awal jendela tenang dikurangi satu menit.
5. Buang kandidat yang jatuh di hari lokal berbeda atau berjarak lebih dari `MaxShift` dari `target`.
6. Bila tidak ada kandidat tersisa, kembalikan `ok = false` — pengingat **dibatalkan**.
7. Selain itu kembalikan kandidat dengan jarak terkecil ke `target`.

Contoh yang harus jadi test tabel, dengan **ekspektasi diturunkan tangan saat menulis test**, bukan dipercaya dari prosa ini. Jam tenang 22:00–04:30 kecuali disebut lain:

| `sendHour` | Jam tenang | Hasil | Sebab |
| --- | --- | --- | --- |
| 20:00 | mati | 20:00 | jelas diizinkan. |
| 20:00 | 22:00–04:30 | 20:00 | di luar jendela. |
| 21:00 | 22:00–04:30 | 21:00 | di luar jendela. |
| 22:00 | 22:00–04:30 | 21:59 | mundur 1 menit menang; maju jatuh 04:30 besok, ditolak karena lewat tengah malam. |
| 23:00 | 22:00–04:30 | 21:59 | mundur 61 menit; maju ditolak karena lewat tengah malam. |
| 04:00 | 22:00–04:30 | 04:30 | mundur jatuh di hari sebelumnya, jadi hanya maju yang tersisa dan ia berjarak 30 menit. |
| 02:00 | 22:00–04:30 | dibatalkan | maju berjarak 150 menit, mundur 241 menit; keduanya melewati `MaxShift`. |
| 00:00 | 22:00–04:30 | dibatalkan | maju berjarak 270 menit; mundur jatuh di hari sebelumnya. |
| 12:00 | 11:00–14:00 | 10:59 | mundur 61 menit menang atas maju 120 menit, walau keduanya di dalam batas. |
| 13:00 | 11:00–14:00 | 14:00 | mundur berjarak 121 menit dan ditolak, jadi maju 60 menit menang. |
| 12:00 | 11:00–14:01 | 10:59 | maju 121 menit ditolak; mundur 61 menit menang. |
| 23:00 | 23:00–23:45 | 22:59 | mundur 1 menit menang atas maju 45 menit. |

**Kandidat terdekat yang menang, bukan kandidat yang searah.** Karena itu jam kirim yang jatuh persis di tepi jendela bergeser satu menit ke belakang, bukan ke ujung jendela: itulah waktu terdekat yang diizinkan. Saat test tabel ini pertama ditulis, dua baris ekspektasinya keliru justru pada titik ini — perilaku yang wajar diasumsikan salah. Tabel ini ada karena alasan itu.

### Dua lapis penegakan

1. **Saat tulis.** Bila `sendHour` dan jam tenang yang diminta membuat slot tidak terpecahkan untuk hari lokal pengguna, `PATCH /reminders` ditolak `422 REMINDER_SEND_HOUR_CONFLICTS_QUIET_HOURS`. Lapis inilah yang menghasilkan pengalaman baik, dan karena itu **pesan penolakannya memuat seluruh angka yang dibutuhkan aplikasi**: jam yang dipilih, jendela jam tenang, batas pergeseran, dan dua jam terdekat yang akan diterima. Tanpa batas pergeseran pada pesannya, penolakan akan terlihat seperti bug — tepi jendelanya terlihat dekat, padahal di luar yang diizinkan aturan. Aplikasi menawarkan dua jam itu sebagai pilihan, bukan menyusun ulang kalimatnya sendiri.
2. **Saat kirim.** Sebelum mengirim, slot dihitung ulang untuk hari lokal itu. Bila tidak terpecahkan (jam tenang diubah setelah penjadwalan, atau batas bergeser karena DST), slot diklaim dengan `status = 'cancelled'` dan `skip_reason = 'no_valid_slot'`, lalu `next_send_at` dimajukan.

Kriteria penerimaan *"Pengingat tidak pernah tiba pada jam tenang yang pengguna tetapkan"* bersandar pada lapis kedua, karena lapis pertama hanya memvalidasi pada saat penulisan.

### Menampilkan pergeseran

Karena server dapat menggeser diam-diam (baris 23:00 di atas), `GET /reminders` tidak boleh menampilkan jam yang tidak akan dialami pengguna. Read model mengembalikan `sendHour` (pilihan pengguna), `effectiveSendTime` (jam yang benar-benar akan dipakai hari ini), `shifted` (penanda bahwa keduanya berbeda), dan `nextSendAt`. `shifted` menjelaskan **mengapa** angkanya berbeda, sehingga aplikasi tidak perlu menebak.

## 2.5 Zona Waktu (`BR-REM-9`)

Zona waktu pengingat **disimpan** di `user_reminder_settings.timezone`, dan menjadi otoritas saat menghitung `next_send_at`. Ia tidak bisa mengandalkan header `X-Timezone` saja, karena pengiriman terjadi di latar belakang tanpa request dari pengguna — tidak ada header yang bisa dibaca pada saat itu.

Sumbernya tetap header yang sudah dikontrak di `docs/core/api-contract.md` §0.4:

- Pada `GET /reminders` dan `PATCH /reminders`, bila header `X-Timezone` ada, dapat diresolusi `time.LoadLocation`, dan berbeda dari nilai tersimpan, nilai tersimpan **diperbarui**. Ini membuat `BR-REM-9` terpenuhi saat pengguna berpindah zona waktu: perangkat mengirim header baru pada request berikutnya.
- Bila header tidak ada atau tidak dapat diresolusi, yang tersimpan **dipertahankan**. Header tidak valid tidak pernah menghasilkan error — zona waktu yang salah lebih buruk daripada zona waktu lama, tetapi menolak request karena header opsional akan melanggar kontrak header itu sendiri.
- Bila pengguna belum punya baris pengaturan, bawaan `Asia/Jakarta` dipakai, sama dengan `pkg/timeutil.DefaultLocation()`.

Perhitungan `next_send_at` memakai `time.Date(…, loc)` sehingga peralihan DST ditangani waktu itu sendiri — digeser atau dilompati sesuai aturan zona waktunya. Indonesia tidak menerapkan DST, tetapi algoritmanya tetap benar dan diuji dengan satu kasus DST (§2.14).

Zona waktu sengaja tidak ditambahkan ke `user_settings`: ia hanya dibutuhkan pengingat, dan `user_settings` tidak pernah punya kolom waktu. Menambahkannya di sana akan membuat domain settings ikut memiliki konsep yang bukan miliknya.

## 2.6 Penjadwalan: `next_send_at`, Ticker, dan Pemulihan

> **Catatan keputusan: pembalikan "tidak ada scheduler".**
>
> §1.3 poin 5 dan §1.7 dokumen ini menyatakan "Tidak ada scheduler", dan `backend-requirements.md` §2.3 memberi pilihan "Job/cron harian **atau** lazy-check saat query". Fitur pengingat **membalik pilihan itu untuk dirinya sendiri**: ia memakai penjadwal. Alasan pembalikannya:
>
> 1. Pengingat harus tiba pada jam yang dipilih pengguna. Lazy-check hanya berjalan saat pengguna membuka aplikasi — yaitu tepat pada saat pengingatnya tidak lagi dibutuhkan. Tidak ada jalur baca yang bisa menggantikannya.
> 2. Penjadwalnya berjalan **di dalam proses `cmd/api`** sebagai goroutine `time.Ticker`, bukan sebagai binary atau container terpisah. Jadi tidak ada perubahan `Dockerfile`, `docker-compose.yaml`, `deploy/uat/docker-compose.yaml`, maupun alur deploy UAT.
> 3. Proses `api` sudah berada di `public-net`, sehingga egress ke FCM sudah tersedia tanpa perubahan jaringan.
> 4. Saat ini hanya ada satu replika, jadi tidak ada pengiriman ganda antar-instance. Kunci tick (§2.8) tetap ditulis sebagai pertahanan, bukan sebagai beban.
>
> **Syarat keluar:** begitu ada replika `api` kedua, atau job latar kedua, logika job pindah dari goroutine di `cmd/api` ke binary `cmd/worker` tersendiri, dan kunci tick berubah dari pertahanan menjadi syarat kebenaran.
>
> Pembalikan ini **hanya berlaku untuk pengingat**. Mode Jeda tetap tanpa scheduler: resume-nya tetap malas di jalur baca (§1.7), dan klaim §1.3 poin 5 tetap benar apa adanya.

### Mengapa waktu kirim berikutnya disimpan

Pendekatan naif — memuat semua pengingat aktif lalu menghitung jam lokal tiap pengguna di Go — adalah pemindaian penuh setiap tick, dan tidak dapat diindeks karena waktu lokal adalah fungsi dari zona waktu dan waktu sekarang, sementara zona waktu adalah nilai per baris.

Karena itu `user_reminders.next_send_at` disimpan sebagai `TIMESTAMPTZ` dan diindeks parsial. Query jatuh tempo menjadi pemindaian indeks terbatas:

```sql
SELECT … FROM user_reminders r
WHERE r.is_active AND r.next_send_at IS NOT NULL AND r.next_send_at <= $1
ORDER BY r.next_send_at LIMIT $2;
```

Konsekuensinya:

- Beban tiap tick sebanding dengan jumlah yang jatuh tempo, bukan jumlah pengguna.
- **Pergeseran jam tenang dihitung sekali saat tulis**, bukan tiap tick. Setiap kali jam kirim, zona waktu, jam tenang, atau sakelar berubah, dan setelah setiap percobaan kirim, `next_send_at` dihitung ulang lewat `ResolveSendSlot`. `BR-REM-4` menjadi fungsi murni ber-test tabel, bukan aritmetika saat jalan.
- **Tahan restart.** Setelah proses hidup kembali, `next_send_at <= now()` tetap memilih barisnya. Batas kejar-kejaran `REMINDER_CATCHUP_WINDOW_SECONDS` (bawaan 7200) mencegah pengingat basi tiba pukul tiga pagi setelah gangguan panjang: bila `next_send_at` lebih tua dari batas itu, job tidak mengirim terlambat, melainkan mencatat `skipped` dengan `skip_reason = 'missed_window'` dan memajukan `next_send_at`.
- `next_send_at IS NULL` menjadi penanda dorman (§2.9).

### Statistik dan urutan satu tick

Bawaan: interval 5 menit, `BatchSize` 200, `Concurrency` 8, `CatchUpWindow` 2 jam. Seluruhnya dapat diatur lewat environment dan berdefault, sehingga `cmd/migrate` dan `cmd/seed_quran` yang juga memanggil `config.Load()` tidak terpengaruh.

Ticker berjalan di dalam goroutine yang diluncurkan **setelah** `shutdownCtx` dibuat di `cmd/api/main.go`. Urutannya penting: `shutdownCtx` dibuat setelah goroutine server HTTP diluncurkan, jadi job yang diluncurkan di dekat konstruksi dependensi lain akan mengabaikan shutdown. Urutan satu tick:

1. **Kunci tick.** `Incr` pada kunci `reminder:tick:<nomor bucket>` dengan TTL sepanjang interval. `pkg/redis` mengimplementasikan `Incr` sebagai pipeline `INCR` + `ExpireNX`, sehingga pemanggil pertama menerima nilai `1` dan memiliki bucket; TTL yang kedaluwarsa sendiri berarti `EXPIRE` yang hilang tidak dapat menyumbat job selamanya. Primitif yang sama sudah dipakai rate limiter.
2. **Pemulihan baris `pending` basi.** Baris `pending` yang lebih tua dari 10 menit diubah ke `failed`. Tanpanya, proses yang mati di tengah pengiriman meninggalkan baris `pending` selamanya dan pengukuran §2.11 salah lapor.
3. **Rekonsiliasi baris dorman.** `ListDormant` mengembalikan baris aktif dengan `next_send_at IS NULL`, diurutkan `last_reconciled_at NULLS FIRST` untuk keadilan bergilir, dibatasi `BatchSize` per tick. Untuk tiap baris, keadaan rencana diperiksa: bila sekarang ada rencana aktif, `next_send_at` dihitung dan disimpan. `last_reconciled_at` lalu dimajukan.
4. **Pengiriman.** Baris jatuh tempo dievaluasi satu per satu oleh pekerja terbatas (§2.8).

Langkah ketiga yang membuat desainnya menyembuhkan diri: setiap penyimpangan `next_send_at` — perhitungan ulang yang terlewat, perubahan zona waktu, kunci Redis yang terbuang — diperbaiki dalam satu siklus bergilir.

Pembalikan pada `docs/core/backend-roadmap.md` §10.1 yang berbunyi "Scheduler pengirim harian **per zona waktu**" juga perlu dicatat: pengelompokan berdasarkan `next_send_at` dipilih karena sekaligus menyerap pergeseran jam tenang dan jam kirim per pengguna, yang tidak dapat dilakukan pengelompokan per zona waktu.

## 2.7 Perangkat dan Pengiriman Push

Kanal pengiriman adalah **FCM dari server**, memakai Firebase Admin SDK yang sudah menjadi dependensi proyek (`firebase.google.com/go/v4`, modul `messaging`). Tidak ada library baru yang ditambahkan.

- **Pendaftaran.** `POST /reminders/devices` melakukan upsert berdasarkan token. Constraint `UNIQUE (token)` cukup untuk menangani pemasangan ulang, rotasi token, dan perpindahan akun sekaligus: token FCM menandai satu pemasangan aplikasi, jadi ia milik tepat satu pengguna pada satu waktu, dan upsert memindahkan `user_id` saat perangkat berganti akun.
- **Pencabutan.** `DELETE /reminders/devices` menerima token pada body dan menonaktifkan barisnya.
- **Token tidak valid.** Hasil per token dari FCM diperiksa; token yang dilaporkan tidak terdaftar ditandai tidak aktif lewat `invalidated_at`, sehingga pengiriman berikutnya tidak lagi menyertakannya.
- **Fan-out.** Seluruh token aktif milik satu pengguna dikirim dalam satu panggilan multicast, yang menerima sampai 500 token.
- **Tanpa perangkat aktif, slot tidak diklaim.** Bila pengguna tidak punya perangkat aktif, job hanya memajukan `next_send_at` dan tidak menulis baris `reminder_logs`. Slotnya dibiarkan bebas untuk hari perangkatnya muncul kembali.
- **Satu percobaan per slot.** Kiriman harian yang gagal **tidak dicoba ulang**. Dorongan yang gagal lalu muncul kembali pada jam acak akan melanggar semangat `BR-REM-4` dan `BR-REM-10`, dan SDK FCM sudah mencoba ulang galat transport sementara di dalam. `attempt_count` tetap dicatat untuk observabilitas.
- **Isi pesan disusun server** (§2.10). Payload memuat teks lengkap pada `notification`, dan pada `data` memuat `kind`, `reminderLogId`, dan `planId`. `reminderLogId` itulah yang dikirim balik aplikasi untuk pengukuran §2.11, dan `kind` yang membuat aksi matikan satu langkah (§2.10) bekerja tanpa perlu membaca server lebih dulu.
- **Tidak ada token di log.** Galat per token dari FCM kadang memantulkan tokennya sendiri, jadi job mencatat hasil `IsUnregistered` sebagai boolean beserta jumlahnya, tidak pernah pesan galat mentahnya.

## 2.8 Idempotency, Dedup, dan Konkurensi

Berbeda dari Mode Jeda (§1.8), **tidak ada endpoint pengingat yang menerima `requestId`**, dan mekanisme kunci idempotensi di `internal/khatam/usecase/pause.go` sengaja **tidak** dipakai ulang. Alasannya:

- Setiap penulisan pengingat sudah idempoten secara alami. `PATCH /reminders` menulis boolean dan angka; `POST /reminders/devices` adalah upsert pada token unik; `POST /reminders/{id}/opened` adalah `UPDATE … WHERE opened_at IS NULL`.
- Pola yang ada memakai `Exists` lalu `Set`, yang punya jendela TOCTOU dan memerlukan kunci turunan `uuid.NewSHA1`. Menyalinnya untuk keseremonian menambah permukaan bug tanpa manfaat.

Pengaman yang benar-benar dibutuhkan ada dua, dan keduanya punya peran berbeda:

1. **Redis sebagai penyaring murah.** Kunci klaim slot `reminder:slot:<userId>:<YYYY-MM-DD>:<kind>` diklaim dengan `Incr` dan TTL 26 jam. Angka 26 jam dipilih karena harus melewati hari lokal pengguna ditambah pergeseran jam tenang, sehingga perubahan zona waktu dan selisih jam tidak membuat kunci kedaluwarsa terlalu cepat. `plan_id` **tidak** ikut pada kunci: memasukkannya akan membolehkan pengguna menerima dua pengingat `daily` dalam satu hari kalender dengan membatalkan rencana lalu membuat rencana baru — pelanggaran langsung `BR-REM-2` — dan indeks unik database juga sudah mengecualikannya, sehingga kunci per-rencana justru lebih longgar daripada otoritasnya.
2. **Database sebagai otoritas durable.** `INSERT … ON CONFLICT (user_id, local_date, kind) DO NOTHING RETURNING id` adalah penentu akhir. Tidak ada baris yang kembali berarti slot sudah diambil, dan kiriman dibatalkan sebelum FCM dipanggil.

Redis sengaja tidak dipercaya sebagai otoritas: `docker-compose.yaml` menjalankan Redis dengan `allkeys-lru`, sehingga kunci dedup dapat terbuang kapan saja. Kalau itu terjadi, indeks unik database tetap mencegah kiriman ganda; kerugian terburuknya hanya satu evaluasi yang terbuang.

Kunci klaim slot diambil **sebelum** perangkat aktif diperiksa hanya bila perangkatnya ada; bila tidak ada, tidak ada klaim sama sekali (§2.7).

`UNIQUE (user_id, local_date, kind)` juga yang membuat penjadwal boleh dijalankan ulang kapan saja tanpa efek samping: menjalankan job dua kali pada hari yang sama menghasilkan nol kiriman tambahan.

## 2.9 Hubungan dengan Rencana dan Mode Jeda (`BR-REM-8`, `BR-PAUSE-11`)

`BR-REM-8` berbunyi: pengingat selalu terikat pada rencana yang berjalan; bila rencana dijeda pengingat mengikuti keadaan jeda, dan bila rencana selesai atau dibatalkan pengingat berhenti. Keadaan rencana diperiksa **saat kirim**, bukan saat pengguna menyalakan pengingat, karena keadaan itu bisa berubah di antara keduanya.

Perlakuan tiap keadaan:

| Keadaan rencana | Perlakuan |
| --- | --- |
| Ada rencana aktif, tidak dijeda | Pengingat berjalan normal. |
| Tidak ada rencana aktif (selesai, dibatalkan, atau belum pernah ada) | `next_send_at` disetel `NULL`. Tidak ada pengingat, tidak ada baris log. Sakelar pengguna tetap `is_active = true`, sehingga memulai rencana baru menghidupkannya kembali lewat rekonsiliasi (§2.6). |
| Sedang dijeda, `remind_during_pause = false` | Tidak dikirim. `next_send_at` dimajukan. Tidak ada baris log, karena pengingatnya tidak pernah menjadi kandidat. |
| Sedang dijeda, `remind_during_pause = true` | Pengingat berjalan seperti biasa. Ini klausa ketiga `BR-PAUSE-11`. |

### Klausa kedua: satu pesan saat jeda berakhir

`BR-PAUSE-11` berbunyi lengkap: *"Selama jeda, pengingat harian dihentikan, **dan diganti satu pesan saat jeda berakhir**, kecuali pengguna memilih untuk tetap diingatkan."* Catatan pengerjaan Mode Jeda (`backend-roadmap.md` §10.2) baru menutup klausa pertama. Dokumen ini menutup ketiganya.

Deteksi "jeda baru berakhir" tidak memerlukan scheduler atau kolom baru. Rencana yang `paused_until`-nya sudah lewat sementara `is_paused` masih benar persis berarti jedanya baru berakhir dan resume malasnya (§1.7) belum berjalan. Dari keadaan itu:

1. Bila jeda berakhir dalam `ResumeWindow` (72 jam), jenis `resume` dikirim menggantikan pengingat harian, dan baris `reminder_logs` mencatat `pause_ended_on` = tanggal `paused_until`. Indeks unik parsial menjamin ini terjadi **tepat sekali per jeda**, walau job berjalan berkali-kali atau perangkatnya baru menyala belakangan.
2. Bila jeda sudah berakhir lebih dari 72 jam yang lalu, jenis `resume` **tidak** dikirim. Pesan "selamat datang kembali" yang tiba berhari-hari kemudian tidak lagi relevan, jadi tidak ada yang dikirim sampai rencananya benar-benar dilanjutkan.

Jenis `resume` tidak punya baris di `user_reminders` dan tidak dapat dimatikan. Ia bukan pengingat yang bisa dipilih pengguna, melainkan pemberitahuan keadaan yang dijanjikan `BR-PAUSE-11`.

Karena satu pesan `resume` hanya terkirim sekali per jeda, jeda yang diikuti tanpa pernah ada bacaan tidak akan menghasilkan pesan berulang. Pengingat harian kembali berjalan setelah resume benar-benar dijalankan.

## 2.10 Isi Pengingat (`BR-REM-5`, `BR-REM-7`)

Server menyusun judul dan badan pesan sepenuhnya; aplikasi tidak menyusun kalimat. Alasannya `BR-REM-5`: bahasa yang mengundang harus dapat ditinjau di satu tempat, dan perubahan kata tidak boleh menuntut rilis aplikasi.

- Katalog teks hidup di `internal/reminder/job/copy.go`, satu entri per jenis. Teks tidak disimpan di database, sehingga tidak ada migrasi yang dibutuhkan untuk memperbaiki kalimatnya.
- Parameter yang boleh masuk ke teks adalah **struct tertutup** berisi field non-sensitif saja: jumlah halaman hari ini, nama surah, jumlah hari yang tertinggal, dan tanggal jeda berakhir. Tidak ada catatan tadabbur, tidak ada refleksi, tidak ada catatan alasan jeda (`BR-REM-7`). Catatan alasan jeda adalah tulisan pribadi pengguna tentang sakit atau nifas (§1.2) dan tidak boleh muncul pada pesan.
- Teks tidak pernah menyebut jumlah hari kegagalan, tidak membandingkan pengguna dengan orang lain, dan tidak memakai kata yang menyalahkan. Ini diuji sebagai lint bahasa atas seluruh entri katalog, bukan sekadar ditinjau manusia.
- **Matikan satu langkah** (`BR-REM-6`): payload memuat `kind` dan `reminderLogId`, sehingga aksi pada notifikasi dapat langsung memanggil `POST /reminders/disable` tanpa membaca keadaan lebih dulu. Bila body memuat `kind`, hanya jenis itu yang dimatikan; bila body kosong, seluruh jenis dimatikan. Endpoint ini idempoten.

## 2.11 Pengukuran Kegunaan (`BR-REM-11`)

`BR-REM-11` menuntut setiap pengingat mencatat apakah ia berguna, "agar kualitas isi dan jam kirim dapat dievaluasi tanpa mengganggu pengguna". `prd-next-phase.md` §3.3 menambahkan bahwa fitur yang tidak dapat diukur tidak boleh masuk rilis.

- **Sinyalnya adalah ketukan, bukan pengiriman.** Aturan menyebut "dibaca dalam waktu wajar setelah dikirim"; membaca bukan menerima, jadi yang dicatat adalah pembukaan notifikasi.
- **Jendelanya 24 jam.** Pengingatnya harian, jadi pertanyaan yang dijawab metrik adalah "apakah dorongan hari ini berhasil hari ini". Jendela yang lebih panjang akan mengaburkan dua hari pengiriman dan membuat perbandingan jam kirim tak terjawab. Angka ini ditetapkan di sini dan tidak ada di PRD, jadi ia konstanta bernama yang dapat disetel tanpa menyentuh query.
- **Jalurnya** `POST /reminders/{id}/opened`. Aplikasi memakainya saat notifikasi diketuk, dan boleh memakainya dengan `source = "app_open"` bila aplikasi menyadari dibuka selama pengingatnya masih segar.
- **Penjagaannya** ada pada satu pernyataan `UPDATE`: baris harus milik pengguna yang memanggil, `opened_at` harus masih `NULL`, barisnya harus benar-benar terkirim (`sent_at IS NOT NULL`), dan waktunya tidak melewati jendela. Endpoint mengembalikan `204` baik barisnya berubah maupun tidak, sehingga tidak ada oracle keberadaan dan aplikasi tidak perlu menangani galat "terlambat".
- **Id yang bukan UUID diperlakukan sebagai "tidak ada yang dicatat", bukan sebagai galat.** `204` dijanjikan tanpa syarat, dan menolaknya akan melanggar janji itu sekaligus membiarkan input pengguna menghasilkan galat server: `400` membocorkan bahwa id-nya tidak mungkin ada, sedangkan galat parser yang tidak dipetakan muncul sebagai `500`.
- **Tidak ada permukaan untuk pengguna.** Catatannya dapat diquery sebagai agregat langsung dari database — jumlah terkirim, jumlah dibuka, rasio, dan jam kirim lokal — tetapi tidak ada endpoint untuknya, dan tidak ada `GET /reminders/history`. Dua alasan, keduanya disengaja:
  1. `BR-REM-5` melarang bahasa yang menyalahkan atau menyebut jumlah kegagalan. Permukaan apa pun untuk pengguna yang diturunkan dari tabel ini akan dengan sendirinya membeberkan "Anda melewatkan sekian pengingat" — persis nada yang dilarang. Aturannya sendiri menyebut catatan ini ada agar evaluasinya "tanpa mengganggu pengguna".
  2. Domain `internal/analytics` yang ada bersifat menghadap-pengguna dan tidak boleh mendapat permukaan kegagalan pengingat.

`reminder_logs` memuat kolom non-sensitif saja, jadi pengukuran tidak pernah memerlukan data pribadi. Tidak ada token perangkat, tidak ada isi catatan, tidak ada isi pesan yang disimpan di sana.

## 2.12 Paket Gratis dan Pro

Pengingat harian tunggal **gratis selamanya** (`MR-7`, `qurafy-subs-pro.md` §4). Karena itu jalur `daily` **tidak boleh** melewati pemeriksaan hak akses sama sekali.

Ini diuji secara struktural, bukan dengan inspeksi: test menyuntikkan penyedia tier yang **menggagalkan test kalau metodenya pernah dipanggil**, lalu menjalankan penyalakan, penjadwalan, dan pengiriman `daily` dari ujung ke ujung. Satu test kedua memakai penyedia normal untuk membuktikan seam-nya memang hidup bagi `weekend` dan `behind`, sehingga test pertama tidak hampa.

Yang Pro tambahkan, mengikuti `qurafy-subs-pro.md` §6.2:

| Kemampuan | Gratis | Pro |
| --- | --- | --- |
| Pengingat harian | 1 per hari | 1 per hari |
| Pengingat kontekstual (`weekend`, `behind`) | — | Tersedia, wajib dinyalakan satu per satu |
| Batas atas per hari | 1 | 3 |
| Jam tenang | Berlaku | Berlaku sama |
| Nada dan tampilan | Bawaan | Pilihan — **ditunda** (§2.13) |

Batas dibaca lewat `pkg/entitlement` dengan implementasi bawaan Gratis, mengikuti pola Mode Jeda §1.9. Batas Pro sudah ada dan teruji, tetapi belum ada cara pengguna menjadi Pro sampai fase langganan (`backend-roadmap.md` §13). Pemeriksaan tetap **per kemampuan**, bukan per peran global, sesuai `backend-roadmap.md` §9 poin 6.

Pengingat kontekstual Pro dikerjakan sekarang walau belum ada pengguna Pro, karena mesin pengirimannya sama dengan pengingat harian dan memisahkannya justru menambah pekerjaan. Yang belum: pilihan nada, yang menuntut katalog teks kedua untuk tiap jenis dan karenanya menunggu fase langganan.

## 2.13 Matriks Error

| HTTP Status | Error Code | Keterangan |
| --- | --- | --- |
| `400` | `INVALID_REQUEST` | Payload tidak valid. |
| `400` | `REMINDER_SEND_HOUR_INVALID` | `sendHour` di luar 0–23 atau bukan bilangan bulat. |
| `400` | `REMINDER_TIMEZONE_INVALID` | `timezone` bukan nama IANA yang dapat diresolusi. |
| `400` | `REMINDER_QUIET_HOURS_INVALID` | Jam tenang tidak valid, atau awal dan akhirnya sama saat jam tenang aktif. |
| `400` | `REMINDER_KIND_INVALID` | `kind` tidak dikenal, atau menunjuk jenis yang bukan milik pengguna. |
| `409` | `REMINDER_PLAN_REQUIRED` | Pengingat dinyalakan sebelum pengguna pernah membuat rencana (`BR-REM-1`). |
| `422` | `REMINDER_QUIET_HOURS_TOO_LONG` | Jam tenang menyisakan kurang dari empat jam bebas per hari. |
| `422` | `REMINDER_SEND_HOUR_CONFLICTS_QUIET_HOURS` | Jam kirim jatuh di dalam jam tenang dan tidak ada waktu layak dalam 120 menit. |
| `422` | `REMINDER_TIER_REQUIRED` | Jenis pengingat ini memerlukan Qurafy Pro. |
| `422` | `REMINDER_DAILY_LIMIT_EXCEEDED` | Jumlah jenis yang dinyalakan melampaui batas paket. |
| `422` | `REMINDER_DEVICE_LIMIT_EXCEEDED` | Jumlah perangkat yang terdaftar melampaui batas. |
| `429` | `TOO_MANY_REQUESTS` | Rate limit terlampaui. |
| `500` | `INTERNAL_SERVER_ERROR` | Kesalahan internal. |

Semua pesan penolakan menyebut batas yang dilampaui beserta angkanya, tanpa bahasa yang menyalahkan pengguna. `POST /reminders/{id}/opened` tidak pernah mengembalikan `404`: id yang tidak dikenal atau sudah kedaluwarsa tetap dijawab `204`, karena aplikasi tidak punya cara memakai informasi itu.

## 2.14 Checklist Verifikasi

- [ ] Pengingat tidak pernah aktif dengan sendirinya: tidak ada jalur kode selain `PATCH /reminders` yang membuat baris pengingat (`BR-REM-1`).
- [ ] Penawaran pengingat belum tersedia sebelum pengguna pernah membuat rencana, dan menyalakannya ditolak `409 REMINDER_PLAN_REQUIRED` (`BR-REM-1`).
- [ ] Paket Gratis tidak pernah menerima lebih dari satu pengingat per hari; Pro tidak pernah lebih dari tiga, dan penolakannya menyebut batasnya (`BR-REM-2`).
- [ ] Menyalakan satu jenis pengingat Pro tidak mengubah keadaan jenis lain (`BR-REM-3`).
- [ ] Pengingat tidak pernah tiba pada jam tenang, termasuk ketika jam tenang diubah setelah penjadwalan (`BR-REM-4`).
- [ ] Jam kirim yang tidak punya waktu layak dalam 120 menit ditolak saat penulisan, dengan menyebut kandidat terdekatnya (`BR-REM-4`).
- [ ] Jam tenang yang menyisakan kurang dari empat jam bebas per hari ditolak (`BR-REM-4`).
- [ ] Setiap entri katalog teks lolos lint bahasa: tidak ada kata menyalahkan, tidak ada jumlah hari kegagalan, tidak ada perbandingan dengan orang lain (`BR-REM-5`).
- [ ] Memadamkan pengingat dari dalam notifikasi berjalan satu langkah, dan idempoten (`BR-REM-6`).
- [ ] Tidak ada catatan tadabbur, refleksi, atau catatan alasan jeda yang masuk ke isi pesan maupun ke `reminder_logs` (`BR-REM-7`).
- [ ] Token perangkat tidak pernah muncul di log; yang dicatat hanya jumlahnya (`BR-REM-7`).
- [ ] Rencana yang selesai atau dibatalkan menghentikan pengingat tanpa mematikan sakelar pengguna, dan memulai rencana baru menghidupkannya kembali (`BR-REM-8`).
- [ ] Selama jeda, pengingat tidak dikirim kecuali `remindDuringPause` menyala (`BR-PAUSE-11`).
- [ ] Jeda yang berakhir dalam 72 jam menghasilkan tepat satu pesan kembali, walau job berjalan berkali-kali; jeda yang berakhir lebih lama tidak menghasilkan pesan (`BR-PAUSE-11`).
- [ ] Pengingat mengikuti zona waktu tersimpan, dan tersimpan ulang ketika header `X-Timezone` berubah; header tidak valid tidak mengubah yang tersimpan (`BR-REM-9`).
- [ ] Pengingat harian tidak dikirim bila pengguna sudah membaca hari itu; pengingat kontekstual yang dinyalakan untuk tujuan lain tetap dikirim (`BR-REM-10`).
- [ ] Pembukaan dalam 24 jam tercatat; di luar itu tidak; pencatatan ulang tidak mengubah apa pun; baris yang dilewati tidak dapat ditandai berguna (`BR-REM-11`).
- [ ] Menjalankan job dua kali pada hari lokal yang sama menghasilkan nol kiriman tambahan, termasuk ketika kunci Redis terbuang (`BR-REM-2`, §2.8).
- [ ] Jalur `daily` berjalan penuh dengan penyedia tier yang menggagalkan test bila disentuh (`MR-7`).
- [ ] Jenis Pro ditolak di paket Gratis, dan diterima saat tier Pro (`qurafy-subs-pro.md` §6.2).
- [ ] Tidak ada baris `plan_schedules`, `reading_sessions`, atau `schedule_reflections` yang berubah karena fitur ini, pada semua kasus di atas.
- [ ] `make check` hijau.

---

# 3. Arsip Khatam

Belum ditulis. Aturan bisnis: `BR-ARCH-1` … `BR-ARCH-8` (`docs/core/prd-next-phase.md` §8.4).
