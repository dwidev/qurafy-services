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

### Prinsip
1. **Single rounding rule:** Semua konversi detik → menit menggunakan **math.Round (nearest)** — pembulatan standar matematika (< 30 detik tetap, ≥ 30 detik naik).
2. **Minimum 1 menit** jika `durationSeconds > 0`, agar bar/grafik tidak menampilkan 0 padahal user sudah membaca.
3. **Single helper function** di `pkg/timeutil` agar tidak ada duplikasi rumus.
4. **BE menyediakan `durationMinutes`** di `RecentSession` agar mobile tidak perlu menghitung sendiri.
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
