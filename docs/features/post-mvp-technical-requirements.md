# Kebutuhan Teknis Pasca-MVP (Backend)

Satu dokumen kebutuhan teknis untuk seluruh fitur pasca-MVP, sesuai `docs/core/backend-roadmap.md` §9.1. Setiap fitur punya satu bagian; bagian ditulis sebelum kodenya dimulai.

**Rujukan:** `docs/core/prd-next-phase.md` (PRD bisnis pasca-MVP), `docs/core/qurafy-subs-pro.md` (paket Gratis/Pro), `docs/core/backend-requirements.md` (aturan engineering), `docs/core/api-contract.md` (kontrak API).

**Isi:**

1. Mode Jeda — sudah ditulis, dikerjakan lebih dulu (Fase A)
2. Pengingat Harian — belum ditulis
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

Belum ditulis. Aturan bisnis: `BR-REM-1` … `BR-REM-11` (`docs/core/prd-next-phase.md` §5.4). Menunggu keputusan pengiriman push dan penjadwalan.

---

# 3. Arsip Khatam

Belum ditulis. Aturan bisnis: `BR-ARCH-1` … `BR-ARCH-8` (`docs/core/prd-next-phase.md` §8.4).
