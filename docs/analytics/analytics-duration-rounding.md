# Incident & Fix Roadmap: Analytics Duration Rounding Inconsistency

## 1. Problem Statement & Symptoms

- **Gejala:** User membaca selama ~7 menit 12 detik (432 detik). Di layar Analytics:
  - **Weekly Bar** menampilkan **8 menit** (dibulatkan ke atas oleh BE).
  - **Recent History** menampilkan **7 menit** (dibulatkan ke bawah oleh mobile: `432 ~/ 60 = 7`).
- Kedua angka muncul di halaman yang sama, membingungkan user.

---

## 2. Root Cause Analysis (RCA)

### RCA-1: Ceiling Division pada `WeeklyBar`, `MonthlyCalendarDay`, dan `MonthlyWeekBreakdown`

Lokasi: `internal/analytics/usecase/analytics.go`

```go
// WeeklyBar (line 260)
DurationMinutes: (durationSeconds + 59) / 60   // ceiling

// MonthlyCalendarDay (line 328)
DurationMinutes: (durSec + 59) / 60             // ceiling

// MonthlyWeekBreakdown (line 361)
DurationMinutes: (wDurationSec + 59) / 60       // ceiling
```

Rumus `(n + 59) / 60` adalah **ceiling division** — selalu membulatkan ke atas. Contoh:
- `432 detik` → `(432 + 59) / 60 = 491 / 60 = 8 menit` (padahal baru 7m 12s).
- `421 detik` → `(421 + 59) / 60 = 480 / 60 = 8 menit` (padahal baru 7m 1s).
- Hanya `420 detik` (tepat 7 menit) yang hasilnya `7`.

### RCA-2: Compound Rounding Error pada `MonthlyWeekBreakdown`

Lokasi: `internal/analytics/usecase/analytics.go` (line 354)

```go
wDurationSec += calDay.DurationMinutes * 60   // sudah ceiling, dikali 60 lagi
// ...
DurationMinutes: (wDurationSec + 59) / 60     // ceiling lagi → double-rounded
```

`calDay.DurationMinutes` sudah dibulatkan ke atas dari masing-masing hari, lalu dikalikan kembali 60 dan dijumlahkan, lalu dibulatkan ke atas lagi. Error pembulatan menumpuk: 7 hari × 59 detik overhead = potensi overshoot hingga **~7 menit** per minggu.

### RCA-3: Mobile Floor Division pada `RecentSession.durationSeconds`

`entity.RecentSession` hanya menyediakan `durationSeconds` — tidak ada `durationMinutes` dari BE. Mobile menghitung sendiri menggunakan floor division:
```dart
final minutes = durationSeconds ~/ 60;  // 432 ~/ 60 = 7
```

Hasilnya berbeda dari ceiling division yang dipakai BE untuk weekly bar.

### RCA-4: Inkonsistensi Internal BE — `CompletedPlan.TotalReadingMinutes`

Lokasi: `internal/analytics/repository/analytics_repository.go` (line 297)

```go
TotalReadingMinutes: int(row.TotalReadingSeconds / 60),  // floor division
```

Di dalam BE sendiri sudah ada 2 rumus berbeda:
- `CompletedPlan`: **floor** (`/ 60`)
- `WeeklyBar`, `MonthlyCalendarDay`, `MonthlyWeekBreakdown`: **ceiling** (`(n + 59) / 60`)

### Ringkasan Dampak

| Lokasi | Rumus | Input 432s | Hasil |
|--------|-------|------------|-------|
| Weekly Bar (BE) | `(n+59)/60` ceiling | 432 | **8 menit** |
| Monthly Calendar Day (BE) | `(n+59)/60` ceiling | 432 | **8 menit** |
| Monthly Week Breakdown (BE) | double-ceiling | compound | **lebih besar** |
| Completed Plan (BE) | `n/60` floor | 432 | **7 menit** |
| Recent Session (Mobile) | `n~/60` floor | 432 | **7 menit** |

---

## 3. Proposed Fix

> **SUPERSEDED (lihat §5).** Aturan "minimum 1 menit" di bawah sudah **dicabut**.
> Objek `Duration { seconds, minutes, hours }` kini menyertakan `seconds`, jadi
> klien bisa membedakan "tidak ada bacaan" dari "baca beberapa detik" tanpa
> memaksa menit menjadi 1. Lihat §5 untuk aturan yang berlaku sekarang.

### Prinsip
1. **Single rounding rule:** Semua konversi detik → menit menggunakan **math.Round (nearest)** — pembulatan standar matematika (< 30 detik tetap, ≥ 30 detik naik).
2. ~~**Minimum 1 menit** jika `durationSeconds > 0`, agar bar/grafik tidak menampilkan 0 padahal user sudah membaca.~~ **(dicabut — lihat §5)**
3. **Single helper function** di `pkg/timeutil` agar tidak ada duplikasi rumus. **(helper `SecondsToMinutes` kini dihapus; aturan hidup di `entity.NewDuration`)**
4. **BE menyediakan `durationMinutes`** di `RecentSession` agar mobile tidak perlu menghitung sendiri. **(diganti objek `Duration`)**
5. **`MonthlyWeekBreakdown` dihitung dari raw seconds**, bukan dari `DurationMinutes * 60` (menghilangkan compound rounding).

### Proposed Helper

```go
// pkg/timeutil/timeutil.go
func SecondsToMinutes(seconds int) int {
    if seconds <= 0 {
        return 0
    }
    m := int(math.Round(float64(seconds) / 60.0))
    if m == 0 {
        return 1
    }
    return m
}
```

---

## 4. Roadmap Perbaikan

### Phase 1: Code Fix (Backend)
- [x] Tambahkan helper `timeutil.SecondsToMinutes(seconds int) int` dengan rule nearest-round + minimum 1 menit.
- [x] Ganti semua `(n + 59) / 60` dan `n / 60` di `internal/analytics/` menjadi `timeutil.SecondsToMinutes(n)`.
- [x] Fix compound rounding di `MonthlyWeekBreakdown`: hitung dari raw seconds per hari (bukan `calDay.DurationMinutes * 60`).
- [x] Tambahkan field `durationMinutes int` di `entity.RecentSession` dan isi dari BE.
- [x] Tambahkan field `durationMinutes int` di `entity.CompletedPlan` (fix `TotalReadingMinutes` pakai `SecondsToMinutes`) (atau ubah `totalReadingMinutes` agar pakai helper yang sama).
- [x] Unit test: verifikasi `SecondsToMinutes` untuk edge cases (0, 1, 29, 30, 59, 60, 432, 420, 479, 480).
- [x] Unit test: verifikasi weekly bar dan recent session menghasilkan menit yang sama untuk input detik yang sama.

### Phase 2: Mobile Alignment
- [ ] Mobile menggunakan `durationMinutes` dari response BE (bukan menghitung sendiri dari `durationSeconds`) di semua tampilan analytics.
- [ ] Pastikan mobile tetap bisa menggunakan `durationSeconds` untuk tampilan detail `"7m 12s"` jika dibutuhkan.

> **Tambahan (insiden kedua — analytics grup):** gejala serupa muncul di Analitik
> grup: "Durasi baca" (kartu Waktu Tilawah) menampilkan **4 menit** sementara bar
> "Aktivitas mingguan" menampilkan **3 menit** untuk 202 detik yang sama.
> Penyebabnya sama: `prayerDistribution` hanya mengirim `totalSeconds`, sehingga
> mobile menghitung sendiri (ceil → 4) sementara `weeklyActivity` memakai
> `timeutil.SecondsToMinutes` dari BE (round → 3).
>
> Fix: `PrayerDistribution` kini **juga mengirim `totalMinutes`** (memakai helper
> `timeutil.SecondsToMinutes` yang sama). Mobile harus memakai `totalMinutes` itu,
> bukan menghitung dari `totalSeconds`.

### Phase 3: Verifikasi & QA
- [ ] Verifikasi di analytics screen: weekly bar dan recent history menampilkan angka menit yang sama untuk sesi yang sama.
- [ ] Verifikasi monthly calendar day dan week breakdown tidak memiliki compound rounding error.

---

## 5. Aturan Berlaku Sekarang (menggantikan §3)

Seluruh metrik durasi di API memakai **satu objek yang sama**:

```json
{ "seconds": 1500, "minutes": 25, "hours": 0.4 }
```

### Satu tipe, satu fungsi

Tipe dan konstruktornya hidup di **satu tempat**: `pkg/timeutil/duration.go`.

```go
// pkg/timeutil/duration.go — satu-satunya definisi
type Duration struct {
    Seconds int     `json:"seconds"`
    Minutes int     `json:"minutes"`
    Hours   float64 `json:"hours"`
}

func NewDuration(seconds int) Duration
```

Domain lain memakai **alias**, bukan salinan:

```go
// internal/{analytics,group,calendar}/entity
type Duration = timeutil.Duration
var NewDuration = timeutil.NewDuration
```

> **Jangan** menambah `type Duration struct` atau `func NewDuration` di package
> lain. Sebelumnya ada 3 salinan identik; begitu satu salinan diubah, analytics
> personal, grup, dan kalender bisa melaporkan angka berbeda untuk sesi yang sama.
> Aturan ini dikunci oleh `TestNoDuplicateDurationDefinition` di
> `pkg/timeutil/duration_test.go`, yang memindai seluruh modul dan gagal bila
> menemukan duplikat.

| Satuan | Cara hitung | Jaminan |
| --- | --- | --- |
| `seconds` | nilai mentah dari DB | **selalu akurat**; `total.seconds` = jumlah `daily[].seconds` |
| `minutes` | `round(seconds / 60)` | tanpa minimum 1 menit |
| `hours` | `round(minutes / 60, 1 desimal)` | diturunkan dari `minutes`, bukan `seconds` |

### Kenapa "minimum 1 menit" dicabut

Aturan lama ada karena grafik akan menampilkan 0 padahal user sudah membaca. Dengan
`seconds` tersedia, klien tidak perlu lagi menebak: `seconds > 0` menandakan ada
aktivitas. Sebaliknya, aturan minimum justru menciptakan angka palsu:

| Kasus | Aturan lama | Aturan sekarang |
| --- | --- | --- |
| 1 sesi 6 detik | 1 menit | 0 menit (6 detik) |
| 7 hari × 6 detik (42s) | **7 menit** | 1 menit (42 detik) |
| 7 hari × 29 detik (203s) | 7 menit | 3 menit |
| 30 hari × 29 detik (870s) | **30 menit** | 14 menit |

Baris kedua adalah alasan utama: 42 detik dilaporkan sebagai 7 menit — tujuh kali
lipat. Angka itu juga membuat `total` pekan tidak bisa dijumlah ulang oleh klien.
Perhatikan bahwa aturan lama **tidak** salah untuk satu sesi; ia hanya salah saat
dijumlahkan lintas hari, karena kesalahan pembulatan ikut terakumulasi.

### Implikasi untuk mobile

- Pakai `minutes` untuk label ringkas, `seconds` untuk presisi ("7m 12s").
- **Jangan** menjumlahkan `minutes` harian lalu membandingkannya dengan `total.minutes`
  dan menganggapnya bug: membulatkan per baris lalu menjumlahkan bisa berbeda
  kurang dari 1 menit dari pembulatan total. Itu aritmetika, bukan data hilang.
  Bandingkan `seconds` bila butuh pemeriksaan silang.
- Karena `hours` hanya 1 desimal, rentang 57–62 menit tampil sebagai `1.0`. Jangan
  memakai `hours` untuk nilai di bawah ~3 menit (akan tampil `0`).

### Perubahan pada objek yang sudah ada

**Analytics & recap:**

- `WeeklyRecap`: `totalDurationMinutes` → `totalReading`; `DailyRecap.durationMinutes` → `duration`; `RecapSession.durationSeconds` → `duration` (blok dihilangkan bila sesi tidak punya durasi).

**Khatam (BREAKING, belum rilis):**

- `KhatamArchiveSession.durationSeconds` → `duration` (objek; `null` bila sesi tak bertimer).
- `SessionSummary.totalDurationSeconds` → `totalDuration`.
- `CreateSessionResult.durationSeconds` → `duration`.
- `SessionHistoryItem.durationSeconds` → `duration`.
- `ScheduleSessionHistory.totalDurationSeconds` → `totalDuration`.
- `KhatamArchive.totalReadingSeconds` → `totalReading`.
- `KhatamArchiveShareSummary.totalReadingSeconds` → `totalReading`.
- `KhatamArchiveTotals.readingSeconds` → `totalReading`.
- `KhatamArchiveTotals.avgSessionSeconds` → `avgSession`.
- `KhatamArchiveTotals.longestSessionSeconds` → `longestSession`.

**Group (BREAKING, belum rilis):**

- `GroupSession.durationSeconds` → `duration`.
- `RelaySlotSessionSummary.totalDurationSeconds` → `totalDuration`.

**Khatam — sengaja dibiarkan `int`:** `PrayerWindowStat.seconds` (+ `secondsPct`)
pada `totals.prayerDistribution` tetap detik mentah karena grafik memakainya
untuk menghitung porsi dan mengurutkan window. Membungkusnya menjadi objek tidak
menambah informasi apa pun dan memaksa klien mengekstrak `seconds` lagi.
`totals.totalReading` sudah menyediakan bentuk objek bila butuh minutes/hours.

**Yang sengaja TIDAK berubah:** field `durationSeconds` pada *request body*
(`POST /khatam/sessions`, `POST /groups/{id}/sessions`) tetap `int`. Input adalah
satu angka dari klien — tidak ada objek yang perlu diuangkan balik.

- `timeutil.SecondsToMinutes` **dihapus**. Semua jalur memakai
  `timeutil.NewDuration` (analytics, calendar, group, recap, khatam).

### §6. Recap mingguan kini sepakat dengan tab Week analytics

Sebelum perbaikan ini, keduanya **berbeda** untuk data yang sama — bukan karena
pembulatan, tapi karena pemilihan baris.

Sumber datanya `user_daily_reading_stats`, yang menyimpan **satu baris per
`(activity_date, scope)`**. Jadi satu hari yang diisi bacaan personal *dan*
Khatam Bareng menghasilkan **dua baris dengan tanggal sama**.

| | Sebelum | Sesudah |
| --- | --- | --- |
| Analytics week | pisahkan `personal`/`group`, jumlahkan keduanya | tidak berubah (sudah benar) |
| Recap weekly | map `date → stat`, baris kedua **menimpa** pertama | pisahkan `personal`/`group` seperti analytics |

Akibatnya, user yang membaca sendiri *dan* ikut grup di hari yang sama kehilangan
salah satu porsi durasinya di recap: 300s personal + 300s grup dilaporkan **300s**
oleh recap, sementara analytics melaporkan **600s**.

Perbaikannya:

- `internal/recap/entity.DailyStat` membawa `Scope`; adapter analytics meneruskannya
  (sebelumnya dibuang).
- Recap memakai dua map (`personalByDate`, `groupByDate`) alih-alih satu map
  per tanggal.
- `DailyRecap` mendapat `groupDuration` + `groupPagesRead`, `WeeklyRecap` mendapat
  `totalPersonalReading`/`totalGroupReading` + total halaman per scope.
- Total gabungan tetap dijumlah dari **detik mentah** lalu dibulatkan sekali,
  sehingga `totalPersonalReading + totalGroupReading == totalReading` persis.

Klasifikasi hari mengikuti disiplin personal: hari yang hanya berisi bacaan grup
**tidak** dihitung `missed` (grup tetap aktivitas), tetapi `isTargetMet` tetap
`false` karena target harian adalah disiplin pribadi.

Dikunci oleh test di `internal/recap/usecase/parity_test.go`:
`TestWeeklyRecap_KeepsPersonalAndGroupOnSameDay`,
`TestWeeklyRecap_DayOnlyInGroupIsNotMissed`, dan
`TestWeeklyRecap_ScopeTotalsReaddToCombined`.
### §7. Status harian diperiksa per scope (bukan dari total gabungan)

Setelah §6, `status` masih dihitung dari **total gabungan** detik personal +
grup. Akibatnya bacaan 25 detik dari grup membuat hari berstatus `completed`,
padahal angka itu tampil sebagai `minutes: 0` dan grafik tidak menggambar
bar-nya sama sekali. Grafik "benar" (tidak ada bar), daftar sesi "salah"
(hari terlihat selesai) — keduanya membaca data yang sama.

Sekarang `status` diperiksa **per scope**:

| Kondisi | `status` |
| --- | --- |
| Semua scope beraktivitas & memenuhi ambang | `completed` |
| Ada aktivitas, tapi ada scope di bawah ambang | `incomplete` |
| Tidak ada aktivitas, hari lampau | `missed` |
| Tidak ada aktivitas, hari ini / mendatang / pause | `today` / `upcoming` / `paused` |

- Scope **tanpa** aktivitas tidak dianggap gagal: user yang hanya membaca
  personal, atau hanya ikut grup, tetap bisa `completed` dari satu scope saja.
  Hari yang memuat keduanya baru `completed` bila keduanya memenuhi ambang.
- **Ambang: `seconds >= 30`** — angka pertama yang dibulatkan menjadi
  `minutes: 1`. Jadi ambang ini tidak bisa lepas dari aturan tampilan:
  selama klien melihat "0 menit", status tidak boleh bilang "selesai".
- Sesi dengan `pagesRead > 0` tapi `seconds == 0` (timer tak tercatat) tetap
  dianggap memenuhi ambang.

`activeDays` sengaja tetap menghitung aktivitas apa pun (termasuk 25 detik),
karena headline notifikasi "X hari membaca" mengukur keterlibatan, bukan
penyelesaian. Hari yang benar-benar `completed` dihitung terpisah di field
baru `completedDays`.

Biaya query **tidak bertambah**: pemisahan scope tetap dikerjakan di memori
dari satu query rentang (`FindUserDailyReadingStatsRange`, memakai index
`idx_user_daily_stats_range`), bukan satu query per hari atau per scope.

Dikunci oleh `internal/recap/usecase/status_test.go`
(`TestWeeklyRecap_StatusIsDecidedPerScope` mencakup 9 kombinasi scope,
termasuk kasus 25 detik dan batas tepat 30 detik) dan
`perf_test.go` (`TestWeeklyRecap_UsesConstantNumberOfQueries` menolak
regresi N+1).
### §8. `sessions[]` memuat personal DAN grup sebagai item terpisah

Daftar sesi harian pada recap sebelumnya hanya berisi sesi personal. Query
`FindKhatamSessionsForRecap` memakai `JOIN plan_schedules` lewat
`rs.schedule_id`, sedangkan constraint `chk_reading_sessions_scope_target`
memaksa sesi grup punya `schedule_id IS NULL`. Hasilnya sesi grup tidak pernah
muncul — `groupDuration`/`groupPagesRead` berisi angkanya, tetapi daftar sesi
kosong untuk scope itu.

Sekarang query memakai `UNION ALL` dengan dua cabang:

- personal: `plan_schedules.scheduled_date`, difilter ke plan milik user;
- grup: `group_relay_slots.scheduled_date`, difilter `assignee_id = user`
  sehingga hanya porsi milik user itu yang terkirim (aktivitas anggota lain
  tidak bocor).

Tetap **satu query**, bukan dua round-trip. Tanggal sesi grup diambil dari
tanggal porsi (`scheduled_date`), bukan `started_at`, supaya sesi yang
dikerjakan lewat tengah malam tetap menempel ke hari porsinya.

Tiap `RecapSession` kini membawa `sessionId` dan `scope` (`personal`/`group`).
`scope` selalu ada agar klien tidak perlu menebak jenis sesi dari field yang
hilang, dan `sessionId` memberi kunci list yang stabil. `duration` pada tiap
item adalah durasi sesi itu sendiri, bukan total harian.

Urutan hasil kronologis (`started_at` naik), sehingga satu hari bisa tampil
sebagai beberapa baris: personal pagi, personal siang, grup malam.

Dikunci oleh test di `internal/adapter/recap_sessions_test.go`
(`TestFindSchedulesForRecap_KeepsScopeAndSessionIDPerRow` — membuktikan
adapter tidak membuang `scope`/`sessionId`) dan
`internal/recap/usecase/sessions_test.go`
(`TestWeeklyRecap_DayListsPersonalAndGroupSessionsSeparately` menolak kedua
scope digabung, serta `TestWeeklyRecap_GroupOnlyDayStillListsItsSession` untuk
pembaca yang hanya ikut grup). Sabotase — menghapus `Scope` atau `SessionID`
dari adapter — membuat kedua test gagal.
