# Kebutuhan Teknis Pasca-MVP (Backend)

Satu dokumen kebutuhan teknis untuk seluruh fitur pasca-MVP, sesuai `docs/core/backend-roadmap.md` §9.1. Setiap fitur punya satu bagian; bagian ditulis sebelum kodenya dimulai.

**Rujukan:** `docs/core/prd-next-phase.md` (PRD bisnis pasca-MVP), `docs/core/subscription-feature-spec.md` (paket Gratis/Pro), `docs/core/backend-requirements.md` (aturan engineering), `docs/core/api-contract.md` (kontrak API).

**Isi:**

1. Mode Jeda — sudah ditulis dan dikerjakan (Fase A)
2. Pengingat Harian — sudah ditulis dan dikerjakan (Fase A). Memuat satu **keputusan yang membalik** pilihan "tidak ada scheduler" pada §1.3 dan §1.7 — lihat §2.6. Pembalikan itu berlaku **hanya untuk pengingat**; Mode Jeda tetap tanpa scheduler.
3. Arsip Khatam — belum ditulis
4. Pusat Pemberitahuan — sudah ditulis, belum dikerjakan. Meski bernomor terakhir, **urutan pengerjaannya lebih dulu daripada Arsip Khatam**, karena hanya bergantung pada mesin pengiriman Pengingat. Memuat satu **pengecualian yang disengaja** atas `BR-REM-1` beserta tiga syarat wajibnya — lihat §4.5, §4.6, dan §4.11.

---

# 1. Mode Jeda

**Aturan bisnis:** `BR-PAUSE-1` … `BR-PAUSE-12` (`docs/core/business-rules.md` §3.2). **Checklist kerja:** `docs/core/backend-roadmap.md` §10.2. **Kontrak:** `docs/core/api-contract.md` §3.13 & §3.14.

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
3. **Perpanjangan.** `POST pause` saat rencana sedang dijeda (`paused_until IS NOT NULL`) membuat baris baru dengan `sequence + 1` dan `start_date = end_date baris sebelumnya + 1 hari`, sehingga gabungan rentangnya bersambung tanpa celah dan tanpa tumpang tindih. Dihitung sebagai jeda baru terhadap batas `BR-PAUSE-5` (`BR-PAUSE-6`). Pause yang dinyatakan setelah jeda sebelumnya berakhir adalah jeda baru yang mulai hari ini, bukan perpanjangan. Perpanjangan **hanya** berlaku bila baris terakhir benar-benar sedang berjalan: `shift_days = 0` (belum di-resume) dan `start_date <= hari ini`. Baris yang sudah di-resume adalah riwayat, dan baris yang mulai di masa depan belum berjalan; menyambung ke salah satunya akan melahirkan jeda yang mulai di masa depan, yang tidak dapat di-resume tanpa melanggar `ck_plan_pauses_range`.
4. **Resume lebih awal.** Bila resume dipanggil sebelum `end_date`, baris jeda **dipotong**: `end_date` diisi tanggal resume dan `shift_days` diisi lama aktual. Tanpa pemotongan, hari setelah resume tetap dianggap beku — pengguna kehilangan rentetan dan kalender menandai hari yang seharusnya ia baca sebagai `paused`. Ini metadata jeda, bukan data pengguna, jadi tidak menyentuh §2.3 PRD.
5. **Resume pada hari jeda mulai.** Bila resume dipanggil pada hari yang sama dengan `start_date`, **tidak ada hari yang terlewat**, sehingga jeda **dibatalkan**, bukan dicatat sebagai jeda berdurasi nol: baris `plan_pauses` dihapus, `paused_until` dikosongkan, `target_date` tidak bergeser, kuota jeda dan kuota total pergeseran tidak terpakai, rentetan tidak dibekukan, dan jadwal tidak disusun ulang. Mencatatnya sebagai jeda satu hari akan membebani pengguna untuk hari yang tidak pernah hilang, dan ini cerminan aturan §1.3 butir 1 ("pengguna tidak menerima pergeseran target untuk hari yang sudah ia baca").
6. **Resume sebelum jeda mulai.** `resume_date < start_date` tidak pernah sah pada rencana yang sehat, karena `start_date` selalu hari ini atau besok dan tidak boleh berada di masa depan. Bila keadaan tersimpan tidak konsisten sampai kondisi ini terjadi, resume ditolak `PAUSE_NOT_STARTED` (409) dan tidak menulis apa pun — memotongnya akan menulis `end_date < start_date` dan melanggar `ck_plan_pauses_range`. Resume malas (§1.7) memperlakukan keadaan ini sebagai no-op agar jalur baca tidak gagal.
7. **Akhir jeda tanpa resume.** Bila `paused_until` sudah lewat dan pengguna belum memanggil resume, resume dijalankan **malas** pada request berikutnya (lihat §1.7). Tidak ada scheduler.
8. **Batas paket** dibaca lewat `pkg/entitlement` (`Resolver`, bawaan Gratis). Gratis: 3 hari per jeda, 2 kali per rencana (total pergeseran maksimal 6 hari). Pro: 30 hari per jeda, 6 kali per rencana, total pergeseran maksimal 90 hari. Pembekuan rentetan berlaku untuk semua paket.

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
| `400` | `PAUSE_RANGE_INVALID` | `endDate` sebelum tanggal mulai jeda. |
| `400` | `INVALID_REQUEST` | Payload tidak valid. |
| `404` | `KHATAM_PLAN_NOT_FOUND` | Rencana tidak ada atau bukan milik pengguna. |
| `409` | `KHATAM_PLAN_NOT_ACTIVE` | Rencana sudah `completed`/`cancelled`; jeda dan resume tidak berlaku. |
| `409` | `PLAN_NOT_PAUSED` | Resume diminta pada rencana yang tidak sedang dijeda. |
| `409` | `PAUSE_NOT_STARTED` | Resume diminta sebelum tanggal mulai jeda; keadaan tidak konsisten, tidak ada yang ditulis. |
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
- [ ] Resume pada hari jeda mulai membatalkan jeda: baris dihapus, target tidak bergeser, kuota tidak terpakai, jadwal tidak disusun ulang.
- [ ] Resume sebelum tanggal mulai jeda ditolak `PAUSE_NOT_STARTED` (409) tanpa menulis apa pun; resume malas melewatinya tanpa menggagalkan jalur baca.
- [ ] Perpanjangan jeda tidak menyambung ke baris yang sudah di-resume atau yang mulai di masa depan.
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

**Aturan bisnis:** `BR-REM-1` … `BR-REM-11` (`docs/core/business-rules.md` §3.1), ditambah `BR-PAUSE-11` (`docs/core/business-rules.md` §3.2) yang ditunda saat Mode Jeda. **Checklist kerja:** `docs/core/backend-roadmap.md` §10.1. **Kontrak:** `docs/core/api-contract.md` §4.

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
- `next_send_at` adalah **waktu kirim berikutnya yang sudah memperhitungkan jam tenang** (§2.4) dan **penanda dorman** ketika `NULL` (§2.6). Untuk `weekend`, nilainya menunjuk **Jumat berikutnya** pada jam kirim (bukan slot berikutnya), karena pengingat akhir pekan hanya terpicu pada hari Jumat; `daily` dan `behind` memakai slot jam kirim berikutnya.
- `last_reconciled_at` adalah kursor bergilir untuk menghidupkan kembali baris dorman. Ia tidak memakai `updated_at` karena kolom itu harus tetap berarti "pengguna mengubah ini".
- `reminder_logs.plan_id` nullable dengan `ON DELETE SET NULL`. `BR-REM-8` menuntut pengingat terikat pada rencana yang berjalan **saat kirim**, tetapi catatan pengukuran harus bertahan kalau rencana dihapus. Ikatan ditegakkan saat kirim, bukan lewat `NOT NULL`.
- `reminder_logs.pause_ended_on` hanya terisi pada baris `resume`, dijaga constraint `ck_reminder_logs_resume`. Indeks unik parsial `uq_reminder_logs_resume_pause` menjamin satu pesan kembali per jeda (`BR-PAUSE-11`). Dua rentang jeda tidak mungkin berbagi `end_date` karena `plan_pauses.sequence` unik dan perpanjangan wajib mulai sehari setelah `end_date` sebelumnya (`plan_pauses` §1.3).
- **Tidak ada token yang disimpan di `reminder_logs`.** Yang dicatat hanya `device_count`. Token hidup di `user_devices` dan tidak pernah masuk log (`BR-REM-7`).

### Pembagian penegakan batas

`AGENTS.md` §3 dan `backend-requirements.md` §2 menuntut batas ditegakkan di database **dan** di service layer. Yang ditegakkan di mana:

| Batas | Di mana | Mekanisme |
| --- | --- | --- |
| Satu pengingat per (pengguna, tanggal lokal, jenis) | **DB** | `uq_reminder_logs_slot`. Jalur kirim mengklaim slot dengan `INSERT … ON CONFLICT (user_id, local_date, kind) DO NOTHING RETURNING id`. Tidak ada baris yang kembali berarti slot sudah diambil. Aman dari balapan. |
| Satu pengingat per pengguna per hari lokal | **Service** | Langit-langit paket (`BR-REM-2`) dihitung kumulatif dari `reminder_logs` berstatus sent ditambah yang disetujui pass berjalan; jenis kontekstual (`weekend`/`behind`) tidak lagi saling meniadakan lewat prioritas (§2.3). |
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
| `behind` | Pro | Ada | Jatuh tempo setelah jam kirim harian lewat, bila hari ini ada jadwal dan belum dibaca — pengingat "jaring pengaman". |
| `resume` | Semua | **Tidak ada** | Rencana yang dijeda selesai masa jedanya, dalam jendela 72 jam (`BR-PAUSE-11`). |

**Jenis kontekstual tidak saling meniadakan.** `daily`, `weekend`, dan `behind` yang jatuh tempo pada hari yang sama **semuanya dikirim** selama masih muat di langit-langit paket (`BR-REM-2`: Free 1, Pro 3). Prioritas `resume` > `behind` > `weekend` > `daily` hanya menentukan **urutan siapa yang memakai jatah lebih dulu** ketika jatah hari itu ketat; ia tidak pernah membungkam jenis yang masih punya sisa jatah. Jenis yang melewati langit-langit dicatat `skipped` dengan `skip_reason = 'tier_limit'`.

Ini menggantikan aturan lama "satu kiriman per hari" yang memakai `higher_priority_sent`. Alasan perubahan: membiarkan `weekend` kalah dari `behind` di hari Jumat berarti pengguna Pro membayar pengingat kontekstual yang bisa diam-diam tidak pernah terkirim — persis kebalikan dari janji "pengingat tepat sasaran". Dedah ini tetap tunduk langit-langit, jadi risiko notifikasi berlebihan yang dulu dikhawatirkan tetap dijaga oleh `BR-REM-2`, bukan oleh prioritas yang saling meniadakan.

**Ambang `behind` adalah "hari ini belum dibaca".** Pemicunya bukan "hari lampau yang tertinggal", melainkan: hari ini punya jadwal (`hasSchedule`) dan jadwal itu belum selesai dibaca (`!HasRead`) setelah jam kirim lewat. Ini menjadikannya pengingat jaring pengaman, bukan pengingat ketertinggalan historis. Perhitungannya memakai `DayReading` yang sama dengan `daily` (`BR-REM-10`), bukan kolom `status` yang dibaca terpisah.

**Konsekuensi yang perlu diketahui:** karena `behind` dan `daily` kini dapat tiba di hari yang sama (dalam batas langit-langit), pengguna yang melewatkan satu hari dapat menerima keduanya. Prioritas hanya memengaruhi urutan pengiriman saat jatah ketat, bukan membatalkan salah satunya.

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
| `ResumeSendHour` | 04:00 lokal | Jam kirim pesan kembali. Jeda berakhir di batas tanggal, jadi barisnya jatuh tempo tengah malam; ditahan sampai jam ini agar tidak melanggar jam tenang dan terbaca sebagai ajakan memulai. Tidak mengikuti `send_hour` pengguna. |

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
| Sedang dijeda | Tidak dikirim sama sekali. `next_send_at` dimajukan. Tidak ada baris log, karena pengingatnya tidak pernah menjadi kandidat. |

### Klausa kedua: satu pesan saat jeda berakhir

`BR-PAUSE-11` berbunyi lengkap: *"Selama jeda, pengingat harian dihentikan, **dan diganti satu pesan saat jeda berakhir**, kecuali pengguna memilih untuk tetap diingatkan."* Klausa pengecualian itu **dihapus**: jeda kini selalu membungkam seluruh pengingat rencana, tanpa opsi "tetap diingatkan". Catatan pengerjaan Mode Jeda (`backend-roadmap.md` §10.2) baru menutup klausa pertama. Dokumen ini menutup keduanya.

Deteksi "jeda baru berakhir" tidak memerlukan scheduler atau kolom baru. Rencana yang `paused_until`-nya sudah lewat sementara `is_paused` masih benar persis berarti jedanya baru berakhir dan resume malasnya (§1.7) belum berjalan. Dari keadaan itu:

1. Bila jeda berakhir dalam `ResumeWindow` (72 jam), jenis `resume` dikirim menggantikan pengingat harian, dan baris `reminder_logs` mencatat `pause_ended_on` = tanggal `paused_until`. Indeks unik parsial menjamin ini terjadi **tepat sekali per jeda**, walau job berjalan berkali-kali atau perangkatnya baru menyala belakangan. Pengiriman ditahan sampai `ResumeSendHour` (04:00 lokal): sebelum jam itu barisnya hanya dijadwalkan ulang, bukan dikirim. Pesan yang tertunda karena proses mati menyusul pada tick pertama setelah pukul 04:00, selama masih di dalam jendela.
2. Bila jeda sudah berakhir lebih dari 72 jam yang lalu, jenis `resume` **tidak** dikirim. Pesan "selamat datang kembali" yang tiba berhari-hari kemudian tidak lagi relevan, jadi tidak ada yang dikirim sampai rencananya benar-benar dilanjutkan.

Jenis `resume` tidak punya baris di `user_reminders` dan tidak dapat dimatikan. Ia bukan pengingat yang bisa dipilih pengguna, melainkan pemberitahuan keadaan yang dijanjikan `BR-PAUSE-11`.

Karena satu pesan `resume` hanya terkirim sekali per jeda, jeda yang diikuti tanpa pernah ada bacaan tidak akan menghasilkan pesan berulang. Pengingat harian kembali berjalan setelah resume benar-benar dijalankan.

## 2.10 Isi Pengingat (`BR-REM-5`, `BR-REM-7`)

Server menyusun judul dan badan pesan sepenuhnya; aplikasi tidak menyusun kalimat. Alasannya `BR-REM-5`: bahasa yang mengundang harus dapat ditinjau di satu tempat, dan perubahan kata tidak boleh menuntut rilis aplikasi.

- Katalog teks hidup di `internal/reminder/job/copy.go`, satu entri per jenis. Teks tidak disimpan di database, sehingga tidak ada migrasi yang dibutuhkan untuk memperbaiki kalimatnya.
- Parameter yang boleh masuk ke teks adalah **struct tertutup** berisi field non-sensitif saja: jumlah halaman hari ini, **rentang bacaan hari ini** (surah dan ayat pembuka sampai surah dan ayat penutup), jumlah hari yang tertinggal, dan tanggal jeda berakhir. Tidak ada catatan tadabbur, tidak ada refleksi, tidak ada catatan alasan jeda (`BR-REM-7`). Catatan alasan jeda adalah tulisan pribadi pengguna tentang sakit atau nifas (§1.2) dan tidak boleh muncul pada pesan.
- **Pengingat harian menyebut rentang bacaan, bukan hanya titik awalnya.** Badan pesan menyebut halaman, lalu surah dan ayat tempat bacaan hari itu dimulai dan berakhir — "Hari ini 4 halaman, dari Al-Baqarah ayat 25 sampai 28." Bila rentangnya melewati batas surah, keduanya disebut: "…dari Al-Baqarah ayat 280 sampai Ali 'Imran ayat 2." Informasi ini sudah diketahui jadwal; menyebutnya membuat pengingat menjawab pertanyaan "apa bacaanku hari ini", bukan sekadar "ada bacaan hari ini". Bila jadwalnya tidak membawa rentang yang dapat dibaca (tidak ada ayat pembuka), pesan jatuh ke kalimat umum alih-alih menyusun rentang yang setengah jadi.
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

Pengingat harian tunggal **gratis selamanya** (`MR-7`, `subscription-feature-spec.md` §1.2). Karena itu jalur `daily` **tidak boleh** melewati pemeriksaan hak akses sama sekali.

Ini diuji secara struktural, bukan dengan inspeksi: test menyuntikkan penyedia tier yang **menggagalkan test kalau metodenya pernah dipanggil**, lalu menjalankan penyalakan, penjadwalan, dan pengiriman `daily` dari ujung ke ujung. Satu test kedua memakai penyedia normal untuk membuktikan seam-nya memang hidup bagi `weekend` dan `behind`, sehingga test pertama tidak hampa.

Yang Pro tambahkan, mengikuti `subscription-feature-spec.md` §2:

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
- [ ] Selama jeda, pengingat tidak dikirim sama sekali (`BR-PAUSE-11`).
- [ ] Jeda yang berakhir dalam 72 jam menghasilkan tepat satu pesan kembali, walau job berjalan berkali-kali; jeda yang berakhir lebih lama tidak menghasilkan pesan (`BR-PAUSE-11`).
- [ ] Pengingat mengikuti zona waktu tersimpan, dan tersimpan ulang ketika header `X-Timezone` berubah; header tidak valid tidak mengubah yang tersimpan (`BR-REM-9`).
- [ ] Pengingat harian tidak dikirim bila pengguna sudah membaca hari itu; pengingat kontekstual yang dinyalakan untuk tujuan lain tetap dikirim (`BR-REM-10`).
- [ ] Pembukaan dalam 24 jam tercatat; di luar itu tidak; pencatatan ulang tidak mengubah apa pun; baris yang dilewati tidak dapat ditandai berguna (`BR-REM-11`).
- [ ] Menjalankan job dua kali pada hari lokal yang sama menghasilkan nol kiriman tambahan, termasuk ketika kunci Redis terbuang (`BR-REM-2`, §2.8).
- [ ] Jalur `daily` berjalan penuh dengan penyedia tier yang menggagalkan test bila disentuh (`MR-7`).
- [ ] Jenis Pro ditolak di paket Gratis, dan diterima saat tier Pro (`subscription-feature-spec.md` §2).
- [ ] Tidak ada baris `plan_schedules`, `reading_sessions`, atau `schedule_reflections` yang berubah karena fitur ini, pada semua kasus di atas.
- [ ] `make check` hijau.

---

# 3. Arsip Khatam

**Aturan bisnis:** `BR-ARCH-1` … `BR-ARCH-8` (`docs/core/business-rules.md` §3.3). **Checklist kerja:** `docs/core/backend-roadmap.md` §10.3. **Kontrak:** `docs/core/api-contract.md` §3.15–§3.18.

Arsip adalah read model permanen untuk setiap plan yang benar-benar selesai. Ia bukan analytics global dan tidak mengubah proses completion. Daftar, ringkasan dasar, serta ekspor CSV gratis tanpa batas; payload ringkasan untuk berbagi adalah kemampuan Pro. Akses arsip milik pengguna tetap ada setelah Pro berakhir.

## 3.1 Domain Model dan Sumber Data

`KhatamArchive` dibangun dari `khatam_plans` yang statusnya `completed`, schedule dan sesi bacaan yang terhubung melalui plan, serta metadata Quran lokal. Tidak ada tabel arsip salinan: baris plan yang selesai adalah sumber kebenaran dan tidak boleh dihapus oleh alur aplikasi biasa (`BR-ARCH-1`, `BR-ARCH-7`). Setiap query list/detail wajib membatasi hasil dengan `user_id` dari JWT; ID plan saja tidak cukup.

Read model memuat:

- ID plan, judul (dengan judul bawaan bila nama kosong), posisi awal, sumber posisi awal, tanggal mulai, dan tanggal selesai;
- jumlah hari dan total detik membaca yang disimpan ketika completion;
- jumlah halaman mushaf **unik** yang disentuh rentang sesi plan. Union halaman dihitung dari posisi awal/akhir sesi memakai metadata lokal; sesi yang menyentuh halaman sama lebih dari sekali hanya menambah satu halaman;
- jumlah penyesuaian plan.

Jumlah penyesuaian adalah penghitung aksi perubahan yang berhasil pada plan, bukan penghitung perubahan nilai target. Regenerate yang berhasil dan aksi pause/resume yang berhasil dihitung sebagai penyesuaian; operasi gagal dan retry yang tidak melakukan aksi baru tidak dihitung. Plan baru mulai dari `0`. Untuk plan yang sudah ada saat migration, nilai tetap `NULL` karena `last_regenerated_at` hanya menyimpan waktu terakhir dan tidak cukup untuk merekonstruksi jumlah historis. Nilai `NULL` berarti tidak diketahui, bukan nol.

Tidak ada refleksi, catatan tadabbur, atau alasan jeda di query arsip/ekspor/share. Hanya status plan `completed` yang mendapat cap khatam; `active` dan `cancelled` tidak disertakan (`BR-ARCH-4`, `BR-ARCH-6`). `completed_at IS NULL` pada baris completed diperlakukan sebagai data tidak valid untuk arsip: jangan menggantinya dengan `now()` atau tanggal perkiraan; keluarkan entri dari hasil dan catat anomali secara internal tanpa data sensitif.

## 3.2 Skema dan SQL

Migration baru menambahkan `khatam_plans.adjustment_count INTEGER NULL CHECK (adjustment_count IS NULL OR adjustment_count >= 0)`. Plan yang dibuat sesudah migration ditulis dengan nilai `0`; plan existing dibiarkan `NULL`. Semua perubahan skema dibuat dalam migration baru up/down dan dicerminkan ke `db/schema.sql`.

Query sqlc di `db/queries/khatam.sql` menyediakan:

- list completed milik user, diurutkan `completed_at DESC, id DESC`, paginated dengan limit/offset, serta hitung total;
- detail satu arsip berdasarkan `user_id` + `plan_id` + `status = 'completed'`, beserta semua schedule dan sesi plan dalam satu read query tanpa N+1;
- ekspor semua arsip completed milik user sebagai CSV flattened: satu row per sesi, metadata plan/schedule diulang, dan schedule tanpa sesi tetap menghasilkan row dengan kolom sesi kosong;
- agregat halaman unik per plan dari sesi, tanpa membaca tabel statistik pengguna yang dapat menghitung bacaan di luar plan atau halaman yang sama berulang.

Detail arsip mengembalikan seluruh schedule yang masih tersimpan, termasuk schedule tanpa sesi (`sessions: []`). `status` adalah nilai persisted (`completed`, `missed`, atau `null`); status turunan `paused` tidak ditambahkan ke history. Null pada `endPosition`, `endedAt`, atau `durationSeconds` dipertahankan. Reflection dan alasan jeda tidak diproyeksikan ke detail maupun export.

Semua raw SQL tetap berada di query sqlc dan hasil `sqlc generate` dikomit. Query arsip hanya membaca plan completed; ia tidak menjalankan auto-missed, resume malas, regenerate, atau efek samping lain.

Penambahan `adjustment_count` pada SQL harus atomik bersama aksi yang dihitung:

- `Regenerate`: naik satu di dalam transaksi yang membangun ulang jadwal;
- `Pause`: naik satu ketika event pause baru tercatat dalam transaksi;
- `Resume` eksplisit atau resume malas: naik satu hanya ketika aksi resume benar-benar mengubah keadaan, di transaksi yang sama dengan penyusunan ulang.

Retry idempoten tidak boleh menambah hitungan lagi. Jalur otomatis yang memanggil logika resume wajib menggunakan update kondisional/lock plan yang sudah ada; `NULL` pada plan lama tetap `NULL` karena histori sebelumnya tidak diketahui.

## 3.3 API, Ekspor, dan Paket

Semua endpoint arsip dilindungi API security headers + Bearer Token. Endpoint list menerima `page` (default 1) dan `limit` (default 10, max 50); response memakai standar pagination API. Daftar selalu mengembalikan array langsung di `data`, termasuk saat kosong. Detail mengembalikan `404 KHATAM_ARCHIVE_NOT_FOUND` untuk ID tidak ada, bukan milik pemanggil, belum completed, atau tanpa completion timestamp, agar kepemilikan tidak dapat ditebak.

CSV diekspor langsung sebagai `text/csv; charset=utf-8` dengan `Content-Disposition: attachment`. CSV diratakan menjadi satu row per sesi, dengan metadata arsip dan schedule diulang. Schedule tanpa sesi tetap menghasilkan row dengan kolom sesi kosong; arsip tanpa schedule menghasilkan row ringkasan saja. `adjustmentCount` dapat kosong bila tidak diketahui. CSV boleh memuat posisi dan waktu sesi, tetapi tidak memuat reflection, catatan tadabbur, alasan jeda, atau teks bebas privat. Escaping CSV memakai writer standar Go; nilai teks yang berawalan `=`, `+`, `-`, atau `@` harus dinetralisasi untuk mencegah formula spreadsheet saat dibuka.

Endpoint share hanya mengembalikan payload ringkasan angka/tanggal/surah untuk plan completed milik pengguna. Ia tidak menerima teks tambahan dan tidak memasukkan nama plan, refleksi, catatan tadabbur, alasan jeda, atau data bebas lain. Mobile merender dan menggunakan native share sheet; server tidak membuat gambar atau tautan publik. Endpoint share memerlukan tier Pro dan gagal tertutup bila tier tidak dapat dipastikan. Karena resolver langganan belum tersedia, wiring sekarang tetap default Free; akses Pro baru hidup ketika adapter langganan dipasang. Akses list, detail, serta CSV tidak memanggil TierProvider.

## 3.4 Uji Wajib

- Hanya plan completed milik user pemanggil masuk ke list, detail, export, dan share; plan aktif/batal serta plan user lain tidak mendapat cap khatam.
- `completed_at` null tidak menjadi waktu saat ini; array kosong tetap `[]`; urutan dan pagination deterministik.
- Union halaman tidak menggandakan halaman yang disentuh beberapa sesi dan tidak memasukkan sesi plan lain.
- `adjustment_count` plan baru dimulai nol; aksi berhasil menambah sekali; gagal/retry tidak menambah; legacy tetap null.
- Durasi/hari berasal dari completion snapshot; detail/CSV/share tidak memuat refleksi, catatan tadabbur, atau alasan jeda.
- Detail memuat semua schedule tersimpan beserta sesi dalam urutan deterministik; schedule tanpa sesi tetap ada dan null pada sesi tetap null.
- CSV memuat satu row per sesi (atau satu row kosong sesi untuk schedule tanpa sesi), dengan metadata plan/schedule berulang, MIME/disposition benar, escaping dan formula neutralization.
- List/detail/CSV gratis dan tidak memanggil TierProvider; share ditolak untuk Free/error resolver dan diterima untuk Pro.
- Tidak ada query Arsip yang mengubah plan, schedule, session, atau reflection. `make check` hijau.

---

# 4. Pusat Pemberitahuan

**Aturan bisnis:** `BR-NOTIF-1` … `BR-NOTIF-12` (`docs/core/business-rules.md` §7). **Checklist kerja:** `docs/core/backend-roadmap.md` §14. **Kontrak:** `docs/core/api-contract.md` §5.

Dokumen ini melengkapi PRD dengan keputusan teknis: bentuk skema, cara memilih dan membekukan mutiara ayat, cara mendeteksi pencapaian, batas atas frekuensi sistem, perlakuan jam tenang, arsitektur job pengirim, retensi, dan cara mengukur kegunaannya.

> **Catatan urutan.** Meski bernomor 4, bagian ini dikerjakan **sebelum** Arsip Khatam. Ketergantungannya hanya pada Pengingat Harian (§2), karena ia memakai ulang tabel perangkat, mesin jam tenang, dan kanal pengiriman yang sudah dibangun di sana.

## 4.1 Domain Model

Pusat pemberitahuan adalah **catatan yang menghadap pengguna**: apa saja yang pernah dikatakan Qurafy kepada seseorang, kapan, dan sudah dibaca atau belum. Ia bukan mesin penjadwalan — penjadwalan tetap milik Pengingat.

Lima kategori (`BR-NOTIF-1`):

| Kategori | Isi | Pemicu | Aktif bawaan |
| --- | --- | --- | --- |
| `reminder` | Riwayat pengingat yang benar-benar terkirim | Mesin Pengingat (§2) | Mengikuti sakelar pengingat |
| `pencapaian` | Rencana pertama, khatam selesai, rentetan hari, ambang juz | Tindakan pengguna | Ya, satu sakelar untuk seluruh kategori |
| `hikmah` | Satu ayat per tanggal lokal | Penjadwal harian | Ya, satu sakelar sendiri (`BR-NOTIF-10`) |
| `recap` | Ringkasan bacaan minggu sebelumnya | Penjadwal mingguan (Senin 06:00 lokal) | Pro saja; mengikuti sakelar `pencapaian` |
| `kelompok` | Kegiatan kelompok khatam (giliran, relay, anggota baru, undangan, kelompok selesai) | Mesin Grup Khatam | Satu sakelar kategori `groupEnabled` (`BR-NOTIF-14`) |

`recap` menjadi kategori sendiri, bukan bagian dari `pencapaian`, karena dua alasan. Pertama, hanya Pro yang menerimanya, dan memisahkannya membuat filter di aplikasi dapat menyembunyikannya untuk pengguna Gratis tanpa menyembunyikan pencapaian. Kedua, pengguna Pro dapat mematikan pencapaian dan tetap ingin recap; keduanya berbagi satu sakelar hari ini, tetapi kategorinya tetap berbeda agar pemisahan itu mungkin tanpa migrasi.

`kelompok` menjadi kategori sendiri karena ia menyangkut kegiatan bersama: pengguna harus dapat mematikannya tanpa mematikan pengingat bacaan pribadinya. Seluruh pemberitahuan kelompok tunduk jam tenang (`BR-NOTIF-9`) dan kuota kelompok tersendiri (`BR-NOTIF-14`, max 10/hari), serta tidak pernah menyoroti anggota yang tertinggal (`BR-GROUP-3`). Rincian ada di `docs/features/khatam-group.md` §5.1.

### Tiga tabel, bukan satu

**`notification_items`** — baris per pengguna. Ini yang dibaca aplikasi.
**`daily_verses`** — satu baris per tanggal. Isi mutiara ayat disimpan **sekali**, bukan disalin ke tiap pengguna.
**`notification_preferences`** — satu baris per pengguna. Sakelar dan keadaan penjadwalan hikmah **dan** recap (dua kursor terpisah, satu per jadwal).

### Mengapa `reminder_logs` tidak dipakai ulang sebagai daftar

`reminder_logs` sudah memuat setiap pengingat, jadi tampak murah untuk membacanya lewat `UNION` dan tidak menyalin apa pun. Itu ditolak, dan alasannya satu hal konkret:

**`reminder_logs.opened_at` bukan fakta yang sama dengan "sudah dibaca".** `opened_at` adalah pengukuran kegunaan `BR-REM-11`, dan `RecordReminderLogOpen` (`db/queries/reminders.sql:161`) hanya mengubahnya bila pembukaan terjadi **dalam 24 jam** setelah `sent_at`. Pada desain `UNION`, pengguna yang membuka pengingat berumur tiga hari dari daftar akan melihatnya **tetap belum dibaca selamanya** — lencananya tidak pernah bersih. Daftar membutuhkan "sudah dilihat pengguna"; `BR-REM-11` membutuhkan "apakah pengingat ini berguna". Keduanya fakta berbeda dan memang boleh berbeda.

Menyatukannya memaksa salah satunya salah, atau memaksa kolom `read_at` baru di `reminder_logs` — penulisan yang sama, dengan bentuk yang lebih buruk. Selain itu `read-all` dan hitungan belum dibaca menjadi operasi dua sumber yang harus dijaga selaras.

Pembagiannya karena itu:

| | `reminder_logs` | `notification_items` |
| --- | --- | --- |
| Perannya | Catatan pengiriman dan sumber metrik `BR-REM-11` | Model baca yang menghadap pengguna |
| Status | `status`, `skip_reason` | — |
| Dibaca | `opened_at` (jendela 24 jam) | `read_at` (kapan saja) |
| Otoritas dedup | `uq_reminder_logs_slot` | `uq_notification_items_dedup` |

Baris pengingat pada `notification_items` adalah **proyeksi**, ditulis saat pengiriman berhasil. Hanya baris berstatus `sent` yang diproyeksikan — pengingat yang dilewati karena jam tenang, batas paket, atau sudah dibaca tidak pernah sampai ke pengguna dan tidak boleh muncul di daftar.

Penulisan proyeksi bersifat **best-effort**: kegagalannya dicatat sebagai galat dan tick tetap lanjut. Push-nya sudah terkirim; baris daftar yang hilang adalah kegagalan lunak, sedangkan tick yang mati karena proyeksi gagal jauh lebih buruk.

## 4.2 Skema Database

Migration `0018_notification_center.sql` (up + down), diperluas `0025_weekly_recap_notification.sql` untuk kategori `recap`, kind `weekly_recap`, dan kursor `recap_next_send_at`. `db/schema.sql` disunting bersamaan karena sqlc membaca berkas itu.

```sql
CREATE TABLE IF NOT EXISTS notification_items (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    category TEXT NOT NULL,
    kind TEXT NOT NULL,
    local_date DATE NOT NULL,
    title TEXT NOT NULL,
    body TEXT NOT NULL,
    payload JSONB NOT NULL DEFAULT '{}'::jsonb,
    source_id UUID NULL,
    dedup_key TEXT NOT NULL,
    read_at TIMESTAMPTZ NULL,
    push_status TEXT NOT NULL DEFAULT 'not_applicable',
    pushed_at TIMESTAMPTZ NULL,
    provider_message_id TEXT NULL,
    device_count INTEGER NOT NULL DEFAULT 0,
    attempt_count INTEGER NOT NULL DEFAULT 0,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT uq_notification_items_dedup UNIQUE (user_id, dedup_key),
    CONSTRAINT ck_notification_items_category
        CHECK (category IN ('reminder', 'pencapaian', 'hikmah', 'recap')),
    CONSTRAINT ck_notification_items_kind CHECK (kind IN (
        'daily', 'weekend', 'behind', 'resume',
        'first_plan', 'khatam_completed',
        'streak_7', 'streak_30', 'streak_100',
        'juz_5', 'juz_10', 'juz_15',
        'daily_verse',
        'weekly_recap'
    )),
    CONSTRAINT ck_notification_items_push_status CHECK (push_status IN (
        'not_applicable', 'pending', 'sent', 'failed', 'skipped', 'suppressed'
    )),
    CONSTRAINT ck_notification_items_source
        CHECK ((category = 'reminder') = (source_id IS NOT NULL))
);

CREATE INDEX IF NOT EXISTS idx_notification_items_feed
    ON notification_items (user_id, created_at DESC, id DESC);
CREATE INDEX IF NOT EXISTS idx_notification_items_feed_category
    ON notification_items (user_id, category, created_at DESC, id DESC);
CREATE INDEX IF NOT EXISTS idx_notification_items_unread
    ON notification_items (user_id) WHERE read_at IS NULL;
CREATE INDEX IF NOT EXISTS idx_notification_items_pending_push
    ON notification_items (local_date, created_at) WHERE push_status = 'pending';
CREATE INDEX IF NOT EXISTS idx_notification_items_pushed_cap
    ON notification_items (user_id, local_date) WHERE push_status = 'sent';
CREATE INDEX IF NOT EXISTS idx_notification_items_source
    ON notification_items (source_id) WHERE source_id IS NOT NULL;
CREATE INDEX IF NOT EXISTS idx_notification_items_prune
    ON notification_items (created_at);

CREATE TABLE IF NOT EXISTS daily_verses (
    verse_date DATE PRIMARY KEY,
    verse_id SMALLINT NOT NULL REFERENCES verses(id),
    selection_algo TEXT NOT NULL DEFAULT 'rotation_v1',
    push_title TEXT NOT NULL,
    push_body TEXT NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_verses_hikmah_pool
    ON verses (id) WHERE char_length(translation_id) BETWEEN 40 AND 300;

CREATE TABLE IF NOT EXISTS notification_preferences (
    user_id UUID PRIMARY KEY REFERENCES users(id) ON DELETE CASCADE,
    hikmah_enabled BOOLEAN NOT NULL DEFAULT TRUE,
    pencapaian_enabled BOOLEAN NOT NULL DEFAULT TRUE,
    hikmah_next_send_at TIMESTAMPTZ NULL,
    recap_next_send_at TIMESTAMPTZ NULL,
    last_reconciled_at TIMESTAMPTZ NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_notification_preferences_due
    ON notification_preferences (hikmah_next_send_at)
    WHERE hikmah_enabled AND hikmah_next_send_at IS NOT NULL;
CREATE INDEX IF NOT EXISTS idx_notification_preferences_dormant
    ON notification_preferences (last_reconciled_at NULLS FIRST)
    WHERE hikmah_enabled AND hikmah_next_send_at IS NULL;
CREATE INDEX IF NOT EXISTS idx_notification_preferences_recap_due
    ON notification_preferences (recap_next_send_at)
    WHERE pencapaian_enabled AND recap_next_send_at IS NOT NULL;

INSERT INTO notification_preferences (user_id)
SELECT id FROM users
ON CONFLICT (user_id) DO NOTHING;
```

Catatan desain:

- **`dedup_key` adalah otoritas idempotensi**, dan sengaja dapat dibaca manusia. `UNIQUE (user_id, dedup_key)` membuat primitifnya menjadi `INSERT … ON CONFLICT (user_id, dedup_key) DO NOTHING RETURNING *` — bentuk yang sama persis dengan `ClaimReminderLogSlot`. Baris yang kembali berarti emisinya baru dan push-nya boleh diantrekan; tidak ada baris berarti emisinya sudah pernah terjadi dan push-nya tidak boleh diulang.
- **`source_id` adalah rujukan lunak tanpa foreign key.** Ia polimorfik (hari ini `reminder_logs.id`, kelak mungkin `khatam_plans.id`), dan foreign key polimorfik menuntut trigger atau check constraint per kategori yang tidak dapat dimodelkan sqlc. Jaminan integritas yang benar-benar penting — tidak ada emisi ganda — dibawa `dedup_key`, bukan foreign key.
- **`local_date`** adalah tanggal lokal pengguna saat baris dibuat, mencerminkan `reminder_logs.local_date`. Ia ada untuk batas atas push sistem (`BR-NOTIF-8`) dan kuota kelompok (`BR-NOTIF-14`); tanpa itu query batas harus memakai rentang `created_at` dan kehilangan indeks kesetaraan.
- **`payload`** memuat peta `data` yang sama dengan yang dibawa FCM, sehingga aplikasi memiliki satu kontrak tautan dalam untuk daftar dan push sekaligus. Isinya hanya pengenal (`BR-NOTIF-4`).
- **`push_status = 'not_applicable'`** untuk kategori `reminder` membuat indeks `idx_notification_items_pushed_cap` bebas dari pengingat; query batas kini memakai predikat kategori (`<> 'kelompok'` untuk sistem, `= 'kelompok'` untuk kelompok) untuk memisahkan dua kelas frekuensi.
- **Jam kirim mutiara ayat tetap pukul 05:00 waktu lokal untuk semua pengguna.** Ia **bukan** pengaturan per pengguna, jadi `hikmah_send_hour` sudah dihapus (migrasi `0019`). Jam tenang **dibaca dari `user_reminder_settings`, tidak pernah diduplikasi** — jendela tenang yang disalin dijamin akan melenceng — dan tetap dapat menggeser kiriman keluar jendela.

### Garis merah pada `ck_reminder_logs_kind`

`ck_reminder_logs_kind` **tidak pernah dilonggarkan** untuk menerima `daily_verse` atau jenis pencapaian. Melonggarkannya akan membuat `CountSentReminderLogsOnDate` ikut menghitung pemberitahuan sistem, yang diam-diam merusak `BR-NOTIF-8` dan `BR-REM-2`. Pemisahan kelas frekuensi ditegakkan oleh identitas tabel, bukan oleh penyaring, dan itulah sebabnya ia tidak bisa terlupa.

Konsekuensi yang perlu diketahui: `ck_notification_items_kind` menduplikasi daftar jenis pengingat dari `ck_reminder_logs_kind`. Menambah jenis pengingat berarti menyentuh keduanya. Alternatifnya — membiarkan `kind` tanpa constraint — berarti salah ketik menghasilkan baris yang tidak dapat dirender aplikasi. Dua constraint adalah kegagalan yang lebih murah.

### Pembagian penegakan batas

| Batas | Di mana | Mekanisme |
| --- | --- | --- |
| Satu emisi per (pengguna, kunci) | **DB** | `uq_notification_items_dedup`. Jalur emisi memakai `ON CONFLICT DO NOTHING RETURNING *`; tidak ada baris yang kembali berarti sudah pernah terjadi. |
| Satu ayat per tanggal | **DB** | `daily_verses.verse_date` sebagai primary key. |
| Satu baris preferensi per pengguna | **DB** | `notification_preferences.user_id` sebagai primary key. |
| Batas atas push sistem (`BR-NOTIF-8`) | **Service** | Dihitung dari `notification_items` dengan `push_status = 'sent'` dan `category <> 'kelompok'`. Angka ini tidak dapat dinyatakan indeks unik. |
| Kuota push kelompok (`BR-NOTIF-14`) | **Service** | Dihitung dari `notification_items` dengan `push_status = 'sent'` dan `category = 'kelompok'`. |
| Jam tenang (`BR-NOTIF-9`) | **Service** | `ResolveSendSlot`/`NextSendSlot` untuk hikmah; penahanan untuk pencapaian. |
| Larangan tawaran dan perbandingan (`BR-NOTIF-11`) | **Service** | Katalog teks tertutup ditambah lint bahasa (lihat §4.11). |

## 4.3 Pemilihan Mutiara Ayat (`BR-NOTIF-5`, `BR-NOTIF-6`)

### Kolam kandidat

Ayat dipilih dari `verses` dengan penyaring panjang terjemahan:

```sql
-- name: ListHikmahVersePool :many
SELECT id, surah_id, verse_number, verse_key, juz_number, page_number,
       text_uthmani, translation_id
FROM verses
WHERE char_length(translation_id) BETWEEN $1 AND $2
ORDER BY id ASC;
```

`HikmahMinTranslationChars = 40` dan `HikmahMaxTranslationChars = 300` adalah konstanta bernama di `entity`. Panjang adalah satu-satunya proksi yang tersedia untuk "dapat dibaca dalam lima belas detik"; skema tidak punya kolom tema maupun tingkat kesulitan, dan menciptakannya di luar cakupan.

Penyaring ini membuang Al-Baqarah 282 — ayat satu halaman, kasus yang paling jelas tidak layak jadi badan notifikasi — sekaligus membuang potongan satu kata yang tidak berdiri sendiri. `char_length` bersifat immutable sehingga predikatnya sah pada indeks parsial, dan `ORDER BY id` membuat indeksnya menjadi pemindaian lurus.

### Algoritma

    dayIndex := jumlah hari antara 1970-01-01 dan tanggal lokal, dinormalkan ke tengah malam UTC
    pilihan  := pool[dayIndex % len(pool)]

Rotasi modulo atas kolam yang terurut kanonik **menjamin seluruh kolam habis sebelum ada ayat yang terpilih kembali**. Hash tanggal tidak memberi jaminan itu: tumbukan menghasilkan pengulangan nyaris, dan efek ulang tahun membuatnya sering terjadi jauh sebelum kolam habis. Untuk produk ibadah, pengulangan adalah kegagalan yang langsung terlihat, jadi cakupan satu putaran penuh adalah sifat yang menentukan.

Normalisasi ke tengah malam UTC dari **tanggal kalender** itulah yang membuat pilihannya tidak bergantung lokasi: `2026-09-29` menghasilkan indeks yang sama baik di Jakarta maupun Kairo. Yang berbeda antar zona waktu hanyalah tanggal mana yang sedang dijalani (`BR-NOTIF-6`).

### Aturan pembekuan

**Algoritma dipakai tepat sekali per tanggal. Hasilnya dibekukan di `daily_verses` dan tidak pernah dihitung ulang.**

Tanpa aturan ini, perubahan apa pun pada penyaring kolam atau konstanta rotasi akan mengubah "ayat hari ini" di tengah hari untuk seluruh pengguna, dan membuat `payload.verseKey` berbeda dari yang sudah tampil di aplikasi. `selection_algo` mencatat algoritma mana yang menghasilkan sebuah baris, sehingga `rotation_v2` kelak dapat hidup berdampingan dengan baris `rotation_v1` yang sudah beku.

`ResolveDailyVerse` adalah *klaim-atau-baca*: `INSERT … ON CONFLICT (verse_date) DO NOTHING RETURNING *`, dan bila konflik, baca baris yang ada. Sesudah pengguna pertama pada tanggal itu memicunya, jalur baca adalah jalur normalnya.

`PickDailyVerse` adalah fungsi murni atas sebuah slice — tanpa jam, tanpa basis data, tanpa ketergantungan zona waktu. Itu yang dituntut `AGENTS.md` §2.4 agar aturannya dapat diuji.

`push_title` dan `push_body` dirender **sekali per tanggal**, bukan sekali per pengguna. Pesannya identik untuk semua orang, jadi merendernya per pengguna murni pemborosan.

### Kolam diakses lewat adapter, bukan lewat query domain

Domain pemberitahuan tidak menulis query yang membaca tabel `verses`. Kolam datang lewat interface `HikmahVerseReader` yang dideklarasikan di usecase pemberitahuan dan diimplementasikan adapter di `cmd/api`, mengikuti pola `reminderPlanAdapter`. Isolasi domain di repo ini ditegakkan di lapisan Go, dan berkas query pemberitahuan yang membaca `verses` akan melanggarnya justru di tempat yang paling mudah dilanggar.

## 4.4 Deteksi Pencapaian (`BR-NOTIF-7`)

### Empat pemicu, dua sifat

Pembagiannya bukan soal selera, melainkan soal **jenis benda** yang dipicu:

| Pemicu | Sifat | Titik pengamatan | Mekanisme |
| --- | --- | --- | --- |
| Khatam selesai | peristiwa diskret | `internal/khatam/usecase/schedule.go:332-350` dan `regenerate.go:37` | inline, setelah commit |
| Rencana pertama dibuat | peristiwa diskret | `internal/khatam/usecase/plan.go` setelah `Create` | inline, setelah commit |
| Rentetan hari 7/30/100 | **pencacah turunan** | `user_reading_streaks.current_streak` | pass rekonsiliasi |
| Ambang juz | **pencacah turunan** | `user_reading_streaks.total_pages_read` | pass rekonsiliasi |

### Mengapa rentetan hari tidak inline

Jawaban yang tampak jelas — "pasang di tempat rentetannya ditulis" — justru salah, dan alasannya konkret.

Rentetan dihitung di dalam `analytics_repository.RecordSessionRollup`, yang merupakan metode pada `KhatamTx` dan berjalan **di dalam transaksi khatam**. Kedua pemanggilnya membuang galatnya dengan sengaja (`_ = ktx.RecordSessionRollup(...)`).

Jadi kait inline untuk rentetan harus memilih salah satu dari dua hal buruk: mengubah signature `RecordSessionRollup` agar mengembalikan rentetan baru — yang menjalar ke interface `repository.KhatamTx`, kedua pemanggilnya, dan mock-nya, sekaligus menaruh kebijakan pencapaian di tengah jalur baca — atau menanam ketergantungan pemberitahuan di dalam transaksi yang galatnya memang diabaikan.

Pencacah adalah **keadaan**, bukan peristiwa. "Apakah `current_streak` berada pada ambang yang belum pernah diberitahukan" adalah query murni atas tabel yang sudah ada, dan menjawabnya dari keadaan yang sudah commit membuatnya tahan terhadap pemanggil yang membuang galat, mampu memulihkan pemberitahuan yang hilang, dan idempoten tanpa usaha tambahan.

Biaya yang biasanya dilekatkan pada deteksi latar — kelambatan — **tidak ada di sini**, karena push-nya tetap dikirim oleh flusher (§4.7) pada kedua jalur. Yang berbeda hanyalah kapan baris daftarnya muncul, dan untuk sebuah pencacah tidak ada yang menatap daftar pemberitahuan dalam tiga ratus milidetik setelah sesi baca berakhir.

### Jalur inline dan batasan transaksi

Batasannya mutlak: **push tidak pernah dikirim di dalam transaksi khatam**, dan kegagalan pemberitahuan tidak pernah membatalkan penyelesaian.

Jalur inline karena itu melakukan tepat dua hal, keduanya setelah `txn.Commit(ctx)` kembali:

1. Memanggil `AchievementRecorder` yang disuntikkan dengan struct lokal kecil.
2. Recorder itu menyisipkan satu baris `notification_items` dengan `push_status = 'pending'`. Tidak ada I/O ke pihak ketiga, tidak ada push, tidak ada yang memblokir.

Bila penyisipan gagal, catat sebagai galat lalu kembali. Kegagalan itu **tidak boleh** naik ke handler dan **tidak boleh** mengubah respons penyelesaian. Ini yang menjaga `BR-CORE-7` utuh: pemberitahuan adalah efek samping, bukan bagian dari penyelesaian.

Perlu dicatat bahwa `schedule.go` sudah memanggil `_ = ktx.RecordTargetMet(...)` dan `_ = ktx.CompletePlanWithStats(...)` dengan galat yang dibuang di dalam transaksi — preseden bahwa penulisan semacam ini tidak fatal sudah ada. Kait pemberitahuan berbeda hanya karena ia berjalan **setelah** commit, sehingga tidak mungkin menahan transaksi tetap terbuka.

Ada dua titik pemanggil untuk khatam selesai, dan keduanya tidak boleh menyimpang. Emisinya keluar dari satu helper privat bersama, sehingga kunci dedup dan faktanya didefinisikan sekali.

### Bentuk interface yang disuntikkan

Mengikuti pola isolasi domain yang sudah ada (`reminderPlanAdapter` di `cmd/api/main.go:294`, dan `WithTierProvider` pada service khatam):

```go
type AchievementRecorder interface {
    RecordKhatamCompleted(ctx context.Context, userID, planID string) error
    // RecordFirstPlan reports the first-plan celebration's server-authored text,
    // or nil when this was not the reader's first plan.
    RecordFirstPlan(ctx context.Context, userID string) (*entity.Notification, error)
}
```

`entity.Notification` adalah struct lokal kecil (pengenal, kategori, jenis, judul, isi) yang dikembalikan ke handler create-plan, sehingga aplikasi dapat menampilkan momen plan pertama secara lokal tanpa menyusun kalimatnya sendiri. Pesan **tidak pernah memuat nama rencana**: nama rencana adalah teks bebas yang ditulis pengguna dan akan tampil di layar kunci, sehingga ia dikecualikan oleh `BR-NOTIF-4`.

`AnalyticsCacheInvalidator` pada service yang sama adalah preseden yang lebih dekat: kolaborator pasca-tindakan yang opsional, dipasang lewat metode `With*`, dan kegagalannya tidak fatal. Bentuk itu dipakai persis.

### Kunci dedup per pemicu

| Pemicu | `dedup_key` | Alasan |
| --- | --- | --- |
| Khatam selesai | `achievement:khatam_completed:<planId>` | Sekali per rencana. Rencana yang sudah selesai tidak dapat selesai lagi. |
| Rencana pertama | `achievement:first_plan` | Tanpa pengenal sama sekali, sehingga `UNIQUE (user_id, dedup_key)` menyatakan "sekali seumur hidup" sebagai constraint, bukan sebagai query hitung. |
| Rentetan hari | `achievement:streak_<N>:<lastActiveDate>` | Sekali per ambang per **rentetan yang sedang berjalan**. Pengguna yang rentetannya putus lalu membangunnya kembali ke tujuh berhak mendapat pemberitahuan kedua. Tanggal itulah yang membedakan rentetannya. |
| Ambang juz | `achievement:juz_<N>` | Tanpa tanggal. `total_pages_read` adalah jumlah yang menaik terus, sehingga melewati lima juz terjadi sekali dan tidak pernah batal. |
| Proyeksi pengingat | `reminder:<logId>` | Berbeda tiap pengiriman; prefiksnya mencegah tumbukan dengan kunci pencapaian. |
| Mutiara ayat | `hikmah:<verseDate>` | Satu baris per pengguna per tanggal, sehingga fan-out yang terduplikasi tidak berbahaya. |

Ambangnya: rentetan `{7, 30, 100}`, juz `{5, 10, 15}`. Ambang juz dihitung sebagai batas halaman `ceil(N × 604 / 30)` dan dipicu hanya pada hari batas itu terlewati, bukan setiap hari sesudahnya:

    pages_before := total_pages_read - pages_today
    terpicu bila pages_before < boundary <= total_pages_read

Rentetan yang putus **tidak menghasilkan pemberitahuan apa pun** (`BR-NOTIF-7`). Tidak ada jenis `streak_lost`, dan constraint `ck_notification_items_kind` adalah penegakannya: jenis yang tidak ada tidak dapat diemisikan.

### Pass rekonsiliasi

Dijalankan pada irama lambat job pemberitahuan, dijaga kunci Redis `notification:reconcile:<bucket>` yang meniru `reminder:tick:<bucket>`.

```sql
-- name: ListNotificationMilestoneCandidates :many
SELECT s.user_id, s.current_streak, s.total_pages_read, s.last_active_date,
       COALESCE(d.total_pages_read, 0) AS pages_today
FROM user_reading_streaks s
LEFT JOIN user_daily_reading_stats d
    ON d.user_id = s.user_id AND d.activity_date = $1
WHERE s.last_active_date = $1;
```

Dipersempit ke `last_active_date = $1` sehingga pemindaiannya adalah "pengguna yang aktif hari ini", bukan "seluruh pengguna". Query ini tinggal di `db/queries/analytics.sql`, karena berkas itulah pemilik `user_reading_streaks`, dan disodorkan ke domain pemberitahuan lewat interface `ProgressReader` yang dideklarasikan di usecase pemberitahuan dan diimplementasikan adapter di `cmd/api`.

**Ketidaktepatan yang diketahui, dicatat supaya menjadi keputusan dan bukan bug:** `total_pages_read` adalah jumlah halaman per sesi, sehingga pengguna yang membaca ulang satu halaman ikut memajukan perkiraan juz. Perkiraan ini akurat untuk kasus normal rencana yang berjalan berurutan. Alternatif yang lebih tepat — menurunkan juz dari posisi jadwal selesai terjauh lewat domain khatam — menuntut bacaan lintas domain demi satu detail teks pemberitahuan, dan tidak sepadan.

## 4.5 Jam Tenang untuk Semua Push (`BR-NOTIF-9`)

`BR-REM-4` dirumuskan tentang pengingat, tetapi tujuannya — dinyatakan pada skenario PRD sebagai "tidak ada pengingat yang tiba pada jam tenang" — adalah agar Qurafy tidak pernah membangunkan orang yang sedang tidur. Pencapaian pukul tiga pagi menimbulkan kerusakan yang persis sama, dan pengguna tidak akan membedakan "pengingat" dari "pencapaian" pada pukul tiga pagi. Karena itu aturannya diperluas ke seluruh push.

Yang berbeda hanyalah mekanismenya, dan perbedaan itu disengaja:

- **Baris `notification_items` selalu ditulis, tanpa memandang jam tenang.** Daftarnya pasif dan tidak pernah membangunkan siapa pun. Inilah yang membuat penahanan menjadi anggun alih-alih menghilangkan — pengguna menemukan pencapaiannya menunggu saat ia bangun.
- **Push yang tidak dapat dikirim di dalam jendela yang diizinkan dicatat `push_status = 'suppressed'` dan tidak pernah dicoba ulang.** Mencoba lagi nanti akan mendaratkannya pada jam acak, penalaran yang sudah tertulis untuk pengiriman pengingat yang gagal.
- **Mutiara ayat dijadwalkan ulang, bukan ditahan.** Karena ayat harian punya identitas "hari ini", menundanya melewati tengah malam akan menampilkan ayat kemarin sebagai ayat hari ini. Karena itu hikmah memakai `ResolveSendSlot`/`NextSendSlot` yang sudah ada untuk memilih waktu kirim di luar jam tenang, persis seperti pengingat, dan slot yang tidak dapat ditempatkan dalam `MaxShiftMinutes` menandai hari itu `skipped`.
- **Pencapaian ditahan, bukan dibuang.** Pass rekonsiliasi dan flusher tidak mengirim selama `IsQuietAt` benar, dan barisnya tetap `pending` sampai jendelanya berakhir. Ini aman karena pencapaian tidak punya identitas "hari ini" — ia sama benarnya besok. Indeks `pending_push` membuat penantian itu gratis.

Kegagalan menempatkan slot hikmah tidak boleh meninggalkan barisnya `pending` selamanya: begitu tanggal lokalnya lewat, flusher menandainya `suppressed` dengan alasan `no_valid_slot`.

## 4.6 Batas Atas Frekuensi Sistem (`BR-NOTIF-8`)

`BR-NOTIF-8` membebaskan pemberitahuan sistem dari jatah pengingat. Dibaca harfiah, seorang pengguna dapat menerima **lima push dalam sehari**: tiga pengingat, satu mutiara ayat, dan rentetan pencapaian yang kebetulan jatuh bersamaan — menyelesaikan khatam biasanya bertepatan dengan ambang juz, dan rentetan panjang bisa mendarat di hari yang sama.

Itu risiko produk yang nyata, dan risiko yang sama persis dengan yang `BR-REM-2` ada untuk mencegah. Dibiarkan tanpa batas, `pencapaian` diam-diam menghadirkan kembali masalah notifikasi berlebihan yang sudah dipecahkan.

Karena itu `BR-NOTIF-8` memberi kelas ini batasnya sendiri: **paling banyak satu push sistem per hari lokal**, di luar pengingat. Artinya paling banyak satu mutiara ayat ditambah satu pencapaian dalam sehari. Kategori **kelompok** tidak ikut batas ini — ia punya kuota tersendiri (`BR-NOTIF-14`, max 10/hari lokal), karena beberapa kejadian kelompok yang berbeda (giliran, porsi dibuka, anggota bergabung) dapat sah mendarat di hari yang sama tanpa bersaing dengan pencapaian/mutiara ayat.

Pencapaian yang melewati batas **tetap membuat baris daftarnya**, dicatat dengan `push_status = 'suppressed'`, dan tidak pernah di-push. Daftar bersifat pasif dan tidak berbiaya; push-lah yang mengganggu.

Urutan prioritas ketika beberapa pencapaian jatuh pada hari yang sama, meniru `entity.Priority` pada pengingat:

    khatam_completed 4  >  streak_100 3  >  streak_30 3  >  streak_7 2  >  juz_* 2  >  first_plan 1

Query batasnya kini dua query batch untuk seluruh pembaca dalam satu tick — satu untuk kelas sistem, satu untuk kelas kelompok — bukan satu query per pembaca, dan tetap memakai `idx_notification_items_pushed_cap`:

```sql
-- name: CountSystemPushesByUserAndDate :many
SELECT user_id, local_date, count(*) FROM notification_items
WHERE push_status = 'sent' AND category <> 'kelompok' AND user_id = ANY($1::uuid[]) AND local_date >= $2
GROUP BY user_id, local_date;

-- name: CountGroupPushesByUserAndDate :many
SELECT user_id, local_date, count(*) FROM notification_items
WHERE push_status = 'sent' AND category = 'kelompok' AND user_id = ANY($1::uuid[]) AND local_date >= $2
GROUP BY user_id, local_date;
```

Baris pengingat berstatus `not_applicable` sehingga tidak masuk hitungan mana pun; predikat kategori kini diperlukan untuk memisahkan kelas sistem dari kelas kelompok.

## 4.7 Penjadwalan: Job Sendiri, Dua Irama, Dua Kunci

### Mengapa job terpisah, bukan memperluas tick pengingat

Jawaban yang tampak hemat — "tempelkan saja ke tick yang sudah ada" — ditolak karena satu alasan konkret dan menentukan: **anggaran waktu tick pengingat adalah intervalnya sendiri.** `safeTick` (`internal/reminder/job/job.go:139`) membungkus seluruh pass dengan `context.WithTimeout(ctx, j.opts.Interval)`. Menambahkan fan-out mutiara ayat untuk seluruh pengguna ke dalam anggaran lima menit yang sama berarti kedua bagian berebut jam yang sama, dan fan-out yang lambat akan membuat pengiriman pengingat dilewati sebagai `missed_window` — padahal jalur itulah satu-satunya yang punya janji waktu nyata.

Tiga alasan lain yang menguatkan:

1. **Irama yang berbeda.** Tick pengingat ada untuk menangkap `next_send_at` pada granularitas lima menit. Flusher pencapaian menginginkan tiga puluh sampai enam puluh detik. Satu interval tidak dapat melayani keduanya tanpa membuat query pengingat sepuluh kali lebih sering tanpa manfaat.
2. **Radius ledakan yang berbeda.** Sebuah panic ditangkap `safeTick`, tetapi query hikmah yang lambat atau menggantung akan mendorong tick bersama melewati tenggatnya. Job yang terpisah gagal secara terpisah.
3. **Kunci tick kehilangan maknanya.** `reminder:tick:<bucket>` sekarang berarti "pass pengingat ini eksklusif". Berbaginya berarti ada dua alasan tidak berhubungan untuk memegangnya, dan kegagalan separuh meninggalkan keadaan yang ambigu.

Bentuk kode dan peluncurannya meniru job pengingat: `time.Ticker` di dalam proses `cmd/api`, diluncurkan **setelah `shutdownCtx` ada** dengan alasan urutan yang sama (`cmd/api/main.go:186-208`), dan dijaga `config.NotificationEnabled` yang bawaannya `false` seperti `ReminderEnabled`.

Konfigurasi baru: `NOTIFICATION_ENABLED`, `NOTIFICATION_FLUSH_SECONDS` (bawaan 60), `NOTIFICATION_RECONCILE_SECONDS` (bawaan 300), `NOTIFICATION_BATCH_SIZE`, `NOTIFICATION_DELIVERY_CONCURRENCY`.

### Dua irama di dalam satu goroutine

| Irama | Kunci | Pekerjaan |
| --- | --- | --- |
| 60 detik | `notification:flush:<bucket>` | Fan-out hikmah yang jatuh tempo dan fan-out recap mingguan, lalu flush baris `push_status = 'pending'` |
| 5 menit | `notification:reconcile:<bucket>` | Rekonsiliasi dorman recap, lalu pass ambang pencapaian |

Kunci rekonsiliasi diklaim **di dalam** tick flush, bukan oleh ticker kedua. Hasilnya satu goroutine dan satu jalur shutdown, tetapi pemindaian mahal tetap berjalan paling sering lima menit sekali. Ini meniru desain ticker tunggal pada job pengingat dan memakai ulang idiom bucket `Incr` apa adanya.

Urutan satu tick flush:

1. Klaim kunci flush.
2. Rekonsiliasi preferensi dorman — baris `hikmah_enabled` dengan `hikmah_next_send_at IS NULL` mendapat slotnya, meniru `ReconcileDormant`.
3. Fan-out hikmah — untuk setiap baris preferensi yang jatuh tempo: selesaikan tanggal lokalnya, `ResolveDailyVerse`, sisipkan baris `notification_items` dengan `ON CONFLICT DO NOTHING`, lalu majukan `hikmah_next_send_at`.
4. Klaim kunci rekonsiliasi; bila didapat, jalankan rekonsiliasi dorman recap, lalu pass ambang pencapaian.
5. Fan-out recap mingguan — untuk setiap baris preferensi recap yang jatuh tempo: lewati bila bukan Pro, hitung ringkasan minggu sebelumnya, lewati bila minggu kosong, sisipkan baris `notification_items` dengan `ON CONFLICT DO NOTHING`, lalu majukan `recap_next_send_at`.
6. Flush push — baris `pending` terlama lebih dulu, batch terbatas, kolam pekerja terbatas.

Hanya langkah keenam yang berbicara dengan FCM. Langkah dua sampai lima hanya menulis baris. Urutan itu memastikan tumpukan push tidak pernah memblokir deteksi pencapaian.

### Recap mingguan: Senin 06:00 waktu lokal, Pro saja

Recap adalah satu-satunya jenis sistem selain hikmah yang **dijadwalkan**, dan ia memakai kursor sendiri `recap_next_send_at` supaya jadwalnya tidak dapat mengganggu jadwal ayat. Aturannya:

- **Waktu kirim tetap Senin 06:00 waktu lokal**, bukan pengaturan per pengguna, karena recap merangkum pekan kalender bersama. Jam tenang tetap berlaku dan dapat menggeser instant-nya (meski 06:00 biasanya di luar jendela bawaan). Ia memakai `ResolveSendSlot` yang sama dengan hikmah, sehingga pergeseran tidak pernah melewati tengah malam dan tidak pernah berpindah hari.
- **Pekan yang dicakup adalah pekan yang berakhir kemarin.** Karena kiriman jatuh pada Senin, itu adalah pekan yang dimulai Senin tujuh hari sebelumnya. Kunci dedup adalah tanggal Senin itu (`recap:<YYYY-MM-DD>`), jadi pass yang berjalan dua kali menulis satu baris dan pengguna tidak pernah menerima pekan yang sama dua kali.
- **Pro saja.** Fan-out memanggil `tierFor`. Pengguna Gratis yang berbagi sakelar `pencapaian` dilewati, tetapi kursornya tetap dimajukan supaya tidak ditinjau berulang tiap tick; bila ia berlangganan Pro nanti, pekan berikutnya sudah menunggu.
- **Minggu kosong tidak dikirim.** Bila ringkasan minggu sebelumnya memiliki nol hari aktif, tidak ada baris dan tidak ada push. Ini yang membedakan recap dari pengingat: recap melaporkan apa yang terjadi, dan bila tidak ada yang terjadi memang tidak ada laporan. Sebuah pesan Senin tentang pekan yang tidak dibaca akan terasa menegur, dan itu dilarang `BR-NOTIF-3`.
- **Sakelar mengikuti `pencapaian`.** Tidak ada sakelar ketiga, mengikuti keputusan bahwa recap adalah pesan kelas pencapaian. Filter kategori tetap terpisah (`recap`), sehingga aplikasi dapat menyembunyikannya untuk pengguna Gratis tanpa menyembunyikan pencapaian.

Ringkasan yang dioper lintas domain bersifat **angka saja** — jumlah hari aktif, halaman, menit, dan hari target terpenuhi (`BR-NOTIF-4`). Tidak ada nama rencana, nama surah, atau refleksi. Adapter `NotificationRecap` mempersempit model baca recap penuh menjadi irisan itu, sama seperti adapter lain di `internal/adapter`.

### Aturan satu pengingat per hari tidak berubah

`ProcessDue`, `processUserGroup`, dan `beats` di `internal/reminder/usecase/deliver.go` **tidak disentuh**. Aturan satu per hari dan prioritas jenis adalah sifat kategori `reminder` dan `uq_reminder_logs_slot`. Job pemberitahuan tidak pernah menyentuh `reminder_logs` maupun `user_reminders`.

Yang berubah hanyalah janji yang terlihat pengguna. Hari ini aplikasi dapat berkata jujur "maksimal satu pengingat per hari". Setelah fitur ini, pengguna dapat menerima sejumlah pengingat **ditambah** pemberitahuan sistem, dan itulah yang diatur `BR-NOTIF-8`. Perubahannya ada pada teks, bukan pada kode: aplikasi harus berkata "pengingat", bukan "notifikasi", di setiap tempat jatah itu ditampilkan.

## 4.8 Perangkat dan Pengiriman Push

### Prasyarat: ekstraksi ke `pkg/push`

`PushMessage`, `PushResult`, dan `Sender` saat ini tinggal di `internal/reminder/job/sender.go`, dan `FCMSender` di `internal/reminder/push/fcm.go` mengembalikan tipe-tipe itu. Job pemberitahuan membutuhkan abstraksi yang identik.

Tiga pilihan: menduplikasi interface dan klien FCM (dua klien provider — lebih buruk), membiarkan domain pemberitahuan mengimpor `internal/reminder/job` demi tipenya (ketergantungan antar domain — lebih buruk), atau **memindahkannya ke `pkg/push/`**. `AGENTS.md` §2.5 menyatakan hal yang genuinely dipakai bersama masuk ke `pkg/`, dan ini memang dipakai bersama.

Refaktornya mekanis: pindahkan ketiga tipe dan `FCMSender` ke `pkg/push/{sender.go,fcm.go}`, lalu perbarui rujukan `reminderjob.Sender` di `internal/reminder/job/job.go` dan perakitan di `cmd/api`. Ini adalah langkah prasyarat dengan commitnya sendiri, sebelum job pemberitahuan ditulis, sehingga job pengingat tetap dapat dikompilasi dan tesnya tetap lulus.

### Perlakuan perangkat

Pencarian token, multicast, penonaktifan token mati, dan larangan mencatat token mengikuti `§2.7` apa adanya, karena kanal dan tabelnya sama.

Satu perbedaan yang disengaja: **pengguna tanpa perangkat aktif tetap mendapat baris `notification_items`**, dan push-nya dilewati dengan `push_status = 'skipped'`. Ini berbeda dari jalur pengingat, di mana `claimForDelivery` mencari perangkat **lebih dulu** dan tidak mengklaim slot sama sekali bila tidak ada. Aturan pengingat itu ada untuk menghindari membakar satu-satunya slot hari itu pada pengiriman yang tidak mungkin; hikmah tidak punya slot dan tidak punya jatah untuk dibakar, jadi alasannya tidak ikut pindah. Baris daftarlah produknya — pengguna yang membaca ayatnya di aplikasi alih-alih dari push tetap menerima fiturnya.

Konsekuensi praktisnya: baris hikmah dibuat untuk "semua pengguna", bukan "semua pengguna yang dapat di-push". Itulah sebabnya `notification_preferences` di-backfill untuk setiap pengguna di migrasi, bukan dibuat hanya saat pendaftaran perangkat.

## 4.9 Idempotency, Dedup, dan Konkurensi (`BR-NOTIF-5`, `BR-NOTIF-7`)

Berbeda dari Mode Jeda (`§1.8`), tidak ada endpoint pemberitahuan yang menerima `requestId`. Alasannya sama dengan Pengingat: setiap penulisan sudah idempoten secara alami, dan pola `Exists` lalu `Set` di `pause.go` punya jendela TOCTOU yang tidak perlu ditambahkan.

Pengamannya dua, dengan peran berbeda:

1. **Kunci bucket Redis** pada tick flush dan tick rekonsiliasi, dengan `Incr` dan TTL sepanjang iramanya. Ini mencegah dua tick tumpang tindih dan mencegah replika kedua menjalankan pass yang sama. Gagal terbuka bila Redis bermasalah, karena klaim di basis data tetap penentu akhirnya.
2. **`UNIQUE (user_id, dedup_key)` sebagai otoritas durable.** `INSERT … ON CONFLICT DO NOTHING RETURNING *` adalah penentu akhir untuk setiap emisi, dan baris `daily_verses.verse_date` untuk pemilihan ayat.

Karena keduanya ada, menjalankan job dua kali pada hari yang sama menghasilkan nol emisi tambahan dan nol push tambahan. Itu juga yang membuat pass rekonsiliasi boleh dijalankan sesering apa pun.

## 4.10 Hubungan dengan Pengingat, Rencana, dan Mode Jeda

### `BR-REM-10` tidak berlaku untuk hikmah dan pencapaian

Pengingat biasa tidak dikirim bila pengguna sudah membaca hari itu. Aturan itu **tidak boleh diterapkan secara analogi** ke dua kategori baru, dan dokumen ini menyatakannya supaya tidak ada yang melakukannya:

- Mutiara ayat adalah isi baru, bukan dorongan. Menahannya karena pengguna sudah membaca rencananya akan menghapus fitur ini justru dari pengguna yang paling rajin.
- Pencapaian menurut definisinya tentang sesuatu yang **sudah** dikerjakan.

Untuk pengingat, `BR-REM-10` tidak berubah dan tetap dievaluasi di `evaluateReminder`.

### Mode jeda tidak membungkam pemberitahuan sistem

`BR-PAUSE-11` berlingkup pengingat ("pengingat harian dihentikan") dan teksnya tetap sah. Klarifikasi yang perlu ditulis adalah sisi negatifnya: **jeda tidak membungkam pemberitahuan sistem.** Pengguna yang dijeda tetap menerima mutiara ayat — ia isi, bukan dorongan, dan membungkamnya membuat jeda terasa seperti hukuman — dan tetap menerima pencapaian.

Secara praktik pengguna yang dijeda tidak akan melewati ambang rentetan, karena `RecordSessionRollup` membekukan celah rentetan selama jeda. Tetapi itu konsekuensi, bukan aturannya.

Selain itu, jeda **tidak boleh** membungkam hikmah: hikmah tidak membaca keadaan jeda sama sekali, dan membacanya dari jalur pemberitahuan adalah bug. Keduanya perlu tes.

### Rencana selesai: perayaan, lalu senyap

Ketika sebuah rencana selesai, `ReconcileDormant` menyetel `next_send_at = NULL` dan pengingat menjadi dorman — dan pada saat yang sama pencapaian `khatam_completed` terpicu. Pengguna menerima perayaan dan tidak menerima pengingat lagi. Gabungan itu memang perilaku yang benar, dan ia masuk skenario wajib lulus.

## 4.11 Isi (`BR-NOTIF-3`, `BR-NOTIF-4`, `BR-NOTIF-11`)

Katalog teks hidup di `internal/notification/usecase/copy.go`, meniru `internal/reminder/job/copy.go`: `RenderAchievement(milestone) → Message{Title, Body}` dengan `facts` sebagai struct tertutup — `milestone` hanya membawa nilai ambangnya, dan untuk khatam satu fakta tambahan (di mana rencananya mulai). Teks tidak disimpan di basis data.

**Khatam penuh vs khatam lanjut.** Notifikasi `khatam_completed` punya dua bentuk badan, dipilih dari titik mulai rencana. "Penuh" berarti rencana dimulai tepat di Al-Fatihah 1:1, satu-satunya titik mulai yang berarti pembaca menuntaskan seluruh Al-Qur'an; kalimat penuhnya ("dari halaman pertama sampai halaman terakhir Al-Qur'an") hanya benar untuk kasus itu. Rencana yang dimulai di surah lain — atau bahkan di ayat lain Al-Fatihah — menuntaskan jadwalnya sendiri, bukan seluruh Al-Qur'an, jadi badannya menyebut nama surah mulai ("dari An-Nas sampai halaman terakhir Al-Qur'an") dan tidak pernah mengklaim halaman pertama. Bila nama surah mulai tidak ada (mungkin pada baris lama yang ditulis sebelum nama diperkaya), badan jatuh ke kalimat umum "dari titik awalmu..." yang tetap benar tanpa menyebut surah. Judul kedua bentuk identik — hanya badannya yang berbeda — sehingga push yang terlipat selalu menampilkan judul yang sama.

Fakta "penuh atau lanjut" **tidak disimpan sebagai kolom.** Ia diturunkan dari `khatam_plans.start_position` (yang sudah memuat `surah`, `verse`, dan `surah_name`) di titik emisi, saat `plan.StartPosition` sudah ada di memori di `schedule.go`. Kolom boolean turunan seperti `is_full_khatam` hanya akan menyalin kesimpulan dari `start_position` ke kolom kedua: setiap baris lama harus di-backfill, dan setiap jalur yang kelak menyunting `start_position` harus ingat memperbaruinya juga. Menyimpan fakta turunan adalah cara paling andal membuatnya melenceng dari sumbernya.

Recap tidak memakai `RenderAchievement`: bentuknya berbeda (ia merangkum pekan, bukan menandai ambang), jadi ia punya perender sendiri `RenderWeeklyRecap(summary) → Message{Title, Body}`. Isinya hanya angka — hari aktif, halaman, menit — dan tidak pernah menyebut hari yang tidak dibaca. Menit dihilangkan bila pekan tidak mencatat waktu, supaya pembaca yang membaca tanpa timer tidak diberi tahu "0 menit".

**Ikon: tepat satu per pesan, hanya di judul.** Push yang terlipat di layar kunci hampir hanya menampilkan judulnya, jadi ikon itulah yang memberi tahu pembaca lebih dulu apakah ini ayat atau pencapaian. Ikon di badan sekaligus mengubah pesan dari "bertanda" menjadi "berhias", dan badan mutiara ayat adalah teks Al-Qur'an — ia tidak diberi ikon apa pun selain penanda pesannya. Tangganya disengaja: 🌱 untuk langkah pertama dan sepekan, 🌿 sebulan, 🌳 seratus hari, 📖 ambang juz, 🏅 separuh perjalanan, 🎉 hanya untuk khatam selesai, 🌙 untuk mutiara ayat, dan 📈 untuk recap mingguan. Memakai tanda paling meriah untuk semuanya akan menghabiskan tandanya. Anggaran judul adalah 40 karakter **termasuk ikon dan spasinya**; yang terpanjang saat ini 36.

**Anggaran panjang badan: 130–175 karakter, dua kalimat.** Bukan soal selera: Android dan iOS memotong badan push yang terlipat di sekitar 180 karakter, dan pesan yang kalimat keduanya terpotong terbaca lebih buruk daripada pesan pendek. Kalimat penutup pada badan mutiara ayat karena itu tidak ditambahkan — terjemahan ayat sudah memenuhi anggaran itu sendiri (`entity.HikmahMaxTranslationChars` = 300, dan badan push memakai versi utuh).

`BR-NOTIF-3` adalah aturan paling berisiko di fitur ini, karena teks pencapaian adalah tempat bahasa "rentetanmu hampir putus" dan "tertinggal tiga hari" paling mudah menyelinap masuk. Persyaratan konkretnya:

- **Rentetan yang putus tidak menghasilkan pemberitahuan apa pun.** Tidak ada jenis `streak_lost`, dan constraint `kind` adalah penegakannya.
- **Pemberitahuan rentetan menyatakan pencapaiannya dan tidak menyebut kelangkaan.** "Sepekan penuh, tanpa putus", bukan "jangan putus sekarang".
- **Ambang juz tidak pernah menyebut sisa juz, sisa halaman, atau tenggat.** Struct `facts` tertutup dan hanya memuat nilai ambangnya, sehingga teksnya secara fisik tidak dapat merujuk angka kegagalan.
- **Badan mutiara ayat adalah teks Al-Qur'an beserta terjemahannya dan tidak lain.** Tidak ada "kamu belum membuka aplikasi selama empat hari".

Perangkap `BR-NOTIF-4` yang perlu disebut khusus: isi refleksi dan tadabbur disimpan terenkripsi di `schedule_reflections.encrypted_content`, dan **tidak boleh** disalin ke `notification_items.body` maupun `payload`, karena itu memindahkan data terenkripsi ke kolom teks biasa. Nama rencana khatam adalah vektor kebocoran yang tidak kentara — ia teks bebas yang ditulis pengguna dan akan tampil di layar kunci, sehingga ia dikecualikan dari `AchievementEvent.Facts`.

Penegakannya melampaui tinjauan manusia: sebuah tes menyebutkan setiap jenis di katalog dan memeriksa teks yang dihasilkan terhadap daftar frasa terlarang. Inilah tes untuk `BR-NOTIF-3` dan `BR-NOTIF-11` yang dituntut `AGENTS.md` §2.4.

**Matikan satu langkah.** Mengikuti pola `BR-REM-6`: payload push memuat `category`, sehingga aksi pada notifikasi dapat langsung memanggil `PATCH /api/v1/notifications/preferences` dengan `{"hikmahEnabled": false}` tanpa membaca keadaan lebih dulu. Tanpa ini, push harian ke semua pengguna tanpa pembisuan di tempat adalah cara paling mungkin fitur ini menghasilkan uninstalasi permanen.

## 4.12 Retensi (`BR-NOTIF-12`)

Langkah `PruneNotificationItems`, dibatch, berjalan paling sering sekali sehari di tick flush: hapus baris `notification_items` yang lebih tua dari **90 hari**.

Ia **tidak pernah** menyentuh `reminder_logs` — tabel itu adalah pengukuran `BR-REM-11`, dan memangkasnya akan menghancurkan data kegunaan. `BR-CORE-2` ("riwayat bacaan tidak pernah dihapus") tidak mencakup baris pemberitahuan: ia catatan pengiriman, bukan riwayat bacaan, dan riwayat bacaan yang sesungguhnya hidup di `reading_sessions` dan `user_daily_reading_stats` yang tidak tersentuh.

`daily_verses` **tidak dipangkas.** Ia kecil (satu baris per hari, sekitar 365 baris per tahun), ia catatan beku atas apa yang pernah diterbitkan, dan menghapusnya akan membuat payload hikmah historis tidak dapat diselesaikan.

## 4.13 Matriks Error

| HTTP Status | Error Code | Keterangan |
| --- | --- | --- |
| `400` | `INVALID_REQUEST` | Payload tidak valid, atau `isRead` bukan boolean. |
| `400` | `NOTIFICATION_CATEGORY_INVALID` | `category` di luar `reminder`, `pencapaian`, `hikmah`. |
| `401` | `UNAUTHORIZED` | Header keamanan atau access token tidak sah. |
| `429` | `TOO_MANY_REQUESTS` | Rate limit terlampaui. |
| `500` | `INTERNAL_SERVER_ERROR` | Kesalahan internal. |

**Tidak ada kode `NOTIFICATION_NOT_FOUND`, dan ketiadaannya disengaja.** `PATCH /notifications/{id}` menjawab `204` tanpa syarat, termasuk untuk id yang tidak ada, bukan milik pemanggil, atau bukan UUID. Alasannya sama dengan `POST /reminders/{id}/opened`: aplikasi tidak punya cara memakai perbedaan itu, dan `404` versus `204` akan membuat endpoint ini dapat dipakai untuk menyelidiki id pemberitahuan milik orang lain.

## 4.14 Checklist Verifikasi

- [ ] Pusat pemberitahuan kosong sebelum ada pengiriman sungguhan, termasuk pada pemasangan baru (`BR-NOTIF-2`).
- [ ] Pemberitahuan yang push-nya ditahan atau tidak mungkin dikirim tetap muncul di daftar (`BR-NOTIF-2`).
- [ ] Setiap entri katalog teks lolos lint bahasa: tidak ada kata menyalahkan, tidak ada jumlah kegagalan, tidak ada perbandingan (`BR-NOTIF-3`).
- [ ] Tidak ada isi refleksi, tadabbur, alasan jeda, atau nama rencana yang masuk ke judul, badan, `payload`, maupun `source_id` (`BR-NOTIF-4`).
- [ ] Pada satu tanggal lokal, seluruh pembaca menerima ayat yang identik, dan ayat yang sama tidak terpilih lagi sampai kolam kandidat habis (`BR-NOTIF-5`).
- [ ] Pilihan ayat yang sudah terbit tidak berubah walau penyaring kolam atau konstanta rotasinya diubah (`BR-NOTIF-5`).
- [ ] Pengguna di dua zona waktu berbeda menerima ayat menurut tanggal lokalnya masing-masing (`BR-NOTIF-6`).
- [ ] Setiap pencapaian terkirim tepat satu kali, walau job berjalan berkali-kali; rentetan yang putus tidak menghasilkan pemberitahuan (`BR-NOTIF-7`).
- [ ] Pencapaian dan mutiara ayat tidak pernah menambah atau mengurangi hitungan `CountSentReminderLogsOnDate` (`BR-NOTIF-8`).
- [ ] Tidak ada pengguna yang menerima lebih dari satu push sistem per hari lokal; pencapaian yang melewati batas tetap muncul di daftar (`BR-NOTIF-8`).
- [ ] Tidak ada push kategori apa pun yang tiba di dalam jam tenang; pencapaian yang tertahan terkirim setelah jendelanya berakhir, bukan dibuang (`BR-NOTIF-9`).
- [ ] Mutiara ayat tidak pernah tiba pada jam tenang walau jam kirimnya diubah setelah penjadwalan (`BR-NOTIF-9`).
- [ ] Mutiara ayat aktif tanpa diminta, dan dapat dimatikan satu langkah dari dalam pemberitahuannya sendiri (`BR-NOTIF-10`).
- [ ] Tidak ada ajakan berlangganan dan tidak ada angka yang memeringkat pada pemberitahuan sistem (`BR-NOTIF-11`).
- [ ] Menandai terbaca tidak mengubah apa pun bagi pengguna lain; `read-all` aman diulang (`BR-NOTIF-12`).
- [ ] Pemangkasan tidak pernah menghapus `reminder_logs`, `reading_sessions`, `user_daily_reading_stats`, `schedule_reflections`, atau `daily_verses` (`BR-NOTIF-12`).
- [ ] Pengingat berumur lebih dari 24 jam tetap dapat ditandai terbaca pada daftar (`§4.1`).
- [ ] Jeda tidak membungkam hikmah maupun pencapaian (`§4.10`).
- [ ] Rencana selesai menghasilkan perayaan dan tidak menghasilkan pengingat berikutnya (`§4.10`).
- [ ] `ck_reminder_logs_kind` tidak pernah dilonggarkan (`§4.2`).
- [ ] Unit test seluruh `BR-NOTIF`, dan unit test tambahan untuk mesin pengingat yang belum bertes (`§2.14`).
- [ ] `make check` hijau.
