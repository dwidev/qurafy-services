# Audit Performa & N+1 Query

**Status:** Hasil audit · belum difix
**Tanggal audit:** (isi saat audit)
**Lingkup:** seluruh domain `internal/` — khatam, group, notification, reminder, analytics, recap, calendar, savedverse, quran, subscription.
**Rujukan:** `docs/core/backend-requirements.md` §2.9 (aturan optimasi read model), `AGENTS.md` (konvensi repo).

Dokumen ini mencatat temuan audit N+1 query dan masalah performa di `qurafy-services`. Tujuannya sebagai **sumber kebenaran tunggal** sebelum perbaikan dilakukan: setiap item di sini merujuk lokasi kode yang persis, penyebab, dampak, dan arah perbaikannya — sehingga perbaikan bisa dieksekusi terpisah (satu PR per item) tanpa perlu membaca ulang seluruh codebase.

---

## 1. Ringkasan Eksekutif

Secara keseluruhan codebase **sudah di-disain dengan sangat sadar akan N+1**. Ada pola batching yang konsisten dan terdokumentasi baik di komentar kode:

- `FindReflectionsByScheduleIDs` / `FindByScheduleIDs` (khatam) — batch reflections & sessions per halaman.
- `sessionReader` (group) — memuat seluruh sesi grup sekali lalu dibagi per porsi di memori.
- `ListActiveByGroupIDs`, `ProgressByAssigneeForGroupIDs`, `CountsByStatusForGroupIDs` (group history) — batch per kumpulan grup.
- `PreparePushBatch` (notification) — `scheduleForUsers`, `CountSystemPushesByUserAndDate`, `tokensForUsers` set-based.
- `FanOutHikmah` (notification) — insert set-based dengan chunking 500.
- Ranged query tunggal di `recap`, `analytics`, dan `yearly`.

Namun ada **dua titik panas** yang masih memuat pola N+1 di **background jobs** (loop per-reader), plus beberapa redundansi query dan satu pemborosan CPU in-memory. Karena job berjalan di dalam proses API yang sama dan tiap tick punya deadline sebesar intervalnya sendiri, N+1 di sini berisiko memperlambat tick dan menunda delivery push — bukan sekadar estetika.

### Matriks Prioritas

| Prioritas | Item | Kategori | Query ekstra per pass |
| --- | --- | --- | --- |
| 1 | `ReconcileAchievements` | N+1 (per-reader) | ~2N |
| 2 | `FanOutWeeklyRecap` | N+1 (per-reader) | ~2N |
| 3 | `evaluateReminder` | Redundansi (per-kind, user sama) | 3× per user |
| 4 | `ReconcileDormant` (reminder & hikmah) | N+1 (per-reader) | ~2N |
| 5 | `scanTurnToday` (group job) | Write per-slot | N write |
| 6 | `savedverse` write-then-read | Extra round-trip (bukan N+1 loop) | +1 per operasi |
| 7 | Calendar `Month` | O(days × slots²) in-memory | 0 (CPU murni) |

---

## 2. Temuan Detail

### 2.1 [Prioritas 1] `ReconcileAchievements` — query per-reader dalam loop

> ✅ **Selesai** — lihat §6.1.

**Lokasi:** `internal/notification/usecase/achievement.go:68-128`

```go
for _, progress := range candidates {
    enabled, err := s.pencapaianEnabled(ctx, progress.UserID) // preferences.Find per user
    ...
    localDate, err := s.localDateFor(ctx, progress.UserID, now) // schedule.Schedule per user
    ...
    for _, milestone := range milestones {
        _, created, err := s.emitMilestoneItem(...) // insert per milestone
    }
}
```

**Penyebab:** `ListMilestoneCandidates` sudah batch (satu query), tapi di dalam loop setiap kandidat memicu dua query point-lookup:

- `pencapaianEnabled` → `preferencesOrDefaults` → `preferences.Find(ctx, userID)`.
- `localDateFor` → `scheduleFor` → `ScheduleReader.Schedule` → `FindSettingsByUserID`.

**Dampak:** Untuk N kandidat = **2N query** per pass. Dengan `BatchSize` default 200, itu ±400 query tiap `ReconcileInterval` (5 menit).

**Arah perbaikan:**

1. Tambah `FindMany(ctx, userIDs []string) (map[string]Preferences, error)` di `PreferencesRepository`.
2. Gunakan `ScheduleReader.Schedules(ctx, userIDs)` yang **sudah ada** (dipakai `PreparePushBatch`) — jangan panggil `Schedule` satu-satu.
3. Ambil preferences + schedules untuk seluruh batch sekali di awal, teruskan sebagai map ke loop.

---

### 2.2 [Prioritas 2] `FanOutWeeklyRecap` — `tierFor` + recap per-reader

> ✅ **Selesai (Mitigasi 1 + 2)** — lihat §6.2. Mitigasi 3 (batch recap summary) masih tertunda sebagai item lanjutan.

**Lokasi:** `internal/notification/usecase/recap.go:57-95`

```go
for _, preference := range due {
    ...
    tier, tierErr := s.tierFor(ctx, userID) // ResolveTier per user → Redis GET + DB fallback
    ...
    created, sendErr := s.emitWeeklyRecap(ctx, userID, localDate) // WeeklyRecapSummary per user
}
```

**Penyebab:** `tierFor` → `ResolveTier` (`internal/subscription/usecase/service.go:96`) melakukan **Redis GET per user** (dan `FindActiveByUserID` DB query saat cache miss). `emitWeeklyRecap` → `WeeklyRecapSummary` juga per-user.

**Dampak:** Untuk N due-readers = N Redis GET + N recap query per pass.

**Arah perbaikan:**

1. Tambah `ResolveTiers(ctx, userIDs []string) (map[string]Tier, error)` — pakai Redis `MGet` untuk seluruh batch, fallback DB `WHERE user_id = ANY($1)` untuk yang miss.
2. Batch `WeeklyRecapSummary` menjadi satu query ranged (mirip `FindDailyStatsRange`).

**Catatan:** per komentar di `recap.go:35-36`, penulisan recap **memang per-reader** karena angka recap berbeda-beda tiap orang — yang perlu di-batch adalah **read** (`tierFor`, summary), bukan insert-nya.

---

### 2.3 [Prioritas 3] `evaluateReminder` — query diulang per-kind (bukan per-user)

> ✅ **Selesai** — lihat §6.3.

**Lokasi:** `internal/reminder/usecase/evaluate.go:92-171`

Reminder sudah dikelompokkan per-user (`groupByUser` → `processUserGroup`), tapi `evaluateReminder` dipanggil **per baris reminder (per kind)**, dan di dalamnya:

```go
tier, err := s.tierFor(ctx, row.Reminder.UserID)          // diulang per kind
plan, ok, err := s.activePlanState(ctx, row.Reminder.UserID) // diulang per kind
reading, hasSchedule, err := s.dayReading(ctx, ...)         // diulang per kind
```

**Penyebab:** Satu user bisa punya hingga 3 kind aktif (daily / weekend / behind), sehingga `tierFor` dan `activePlanState` dipanggil **3× untuk user yang sama** dalam satu pass `processUserGroup`.

**Dampak:** Redundansi read point-lookup di dalam satu tick. `tierFor` = Redis GET; `activePlanState` = `FindActiveByUserID` (+ `FindLatestPauseByPlanID`). `dayReading` = `FindActiveByUserID` + `FindTodayByPlanID`.

**Arah perbaikan:** Hoist `tierFor`, `activePlanState`, dan `reminderLimits` keluar dari loop kind di `processUserGroup` (deliver.go:101-192), hitung sekali per user, teruskan sebagai argumen ke `evaluateReminder`. `dayReading` memang bergantung pada `localDate` per baris, tapi `FindActiveByUserID` di dalamnya bisa di-reuse dari hasil `activePlanState`.

---

### 2.4 [Prioritas 4] `ReconcileDormant` — query per-reader

> ✅ **Selesai** — lihat §6.4.

**Lokasi:**
- `internal/reminder/usecase/deliver.go:360-386` (reminder)
- `internal/notification/usecase/hikmah.go:298-336` (hikmah verse)

```go
for _, row := range dormant {
    tier, tierErr := s.tierFor(ctx, row.Reminder.UserID)          // Redis GET per user
    if _, ok, stateErr := s.activePlanState(ctx, row.Reminder.UserID); ... // DB per user
    ...
    s.reminders.UpdateNextSendAt(...) // write per row
}
```

**Penyebab:** Dua read point-lookup per user di dalam loop (`tierFor` + `activePlanState` untuk reminder; `UpdateNextSendAt` per row untuk hikmah).

**Dampak:** Untuk N dormant rows = ~2N read + N write per pass.

**Arah perbaikan:** Sama dengan §2.3 — batch `tierFor` dan `activePlanState`. Untuk hikmah, `UpdateNextSendAt` bisa jadi batch `UpdateNextSendAtBatch` (pola `NextSendAt` yang sudah dipakai `FanOutWeeklyRecap`).

---

### 2.5 [Prioritas 5] Group job `scanTurnToday` — write per-slot

> ✅ **Selesai** — lihat §6.5.

**Lokasi:** `internal/group/job/job.go:227-257`

```go
for _, group := range groups {
    slots, err := j.relaySlots.ListSlotsScheduledOnDate(ctx, group.ID, today) // per group
    for _, slot := range slots {
        j.notifier.RecordGroupTurn(ctx, *slot.AssigneeID, ...) // write per slot
    }
}
```

**Penyebab:** `ListSlotsScheduledOnDate` per group (sudah dibatasi `TurnScanBatchSize`), tapi `RecordGroupTurn` adalah **satu write per slot**, bukan per group.

**Dampak:** Ini write, bukan read N+1. Namun untuk grup dengan banyak porsi pada tanggal yang sama, ini menjadi burst write. Dampak rendah karena dibatasi batch size, tapi layak dicatat untuk skala.

**Arah perbaikan:** Tambah batch insert di notification domain (mirip `CreateDailyVerseRows` dengan chunking), atau terima sebagai acceptable karena batch size membatasinya.

---

### 2.6 [Prioritas 6] `savedverse` — write lalu read-back (extra round-trip)

> ✅ **Selesai** — lihat §6.6.

**Lokasi:** `internal/savedverse/repository/saved_verse_repository.go`

`UpsertBookmark` (baris 125-152), `InsertFavorite` (154-175), `UpdateNote` (215-236) semuanya menulis lalu membaca ulang:

```go
row, err := generated.New(r.pool).UpsertSavedVerseBookmark(...)
...
v, _, err := r.FindByID(ctx, verse.UserID, uuid.UUID(row.ID.Bytes).String()) // query ke-2
return v, err
```

**Penyebab:** Query sqlc tidak memakai `RETURNING` untuk seluruh kolom, sehingga kode harus `FindByID` lagi untuk mengembalikan entity lengkap (termasuk `textUthmani`, `translation`, dst. yang di-join dari tabel ayat).

**Dampak:** **+1 query per operasi tulis** — bukan N+1 dalam arti loop, tapi round-trip ekstra yang mudah dihilangkan.

**Arah perbaikan:** Tambahkan `RETURNING ...` di query SQL (`db/queries/saved_verses.sql`) dan ubah `:exec` menjadi `:one`, lalu map langsung dari row hasil write. Ini juga menghilangkan potensi race (baris diubah/dihapus antara write dan read).

---

### 2.7 [Prioritas 7] Calendar `Month` — O(days × slots²) in-memory

> ✅ **Selesai** — lihat §6.7.

**Lokasi:** `internal/calendar/usecase/month.go:41-93`

Di dalam loop `for _, slot := range slots` ada panggilan:

```go
slotsForDay := filterSlotsByDate(slots, d) // scan ulang seluruh slots per slot!
```

**Penyebab:** `filterSlotsByDate` (day.go:360) memindai seluruh `slots` lagi — dipanggil di dalam loop slot yang sudah berada di dalam loop hari. Kompleksitas menjadi **O(days × slots²)** meski seluruh data sudah di memori.

**Dampak:** Pemborosan CPU murni (bukan query DB). Semakin banyak porsi grup, makin terasa. Nilai `slotsForDay` sebenarnya hanya dipakai untuk `groupStatus` yang sudah bisa dihitung sekali per hari.

**Arah perbaikan:** Hoist `filterSlotsByDate(slots, d)` ke level per-hari (sebelum loop slot), bukan per-slot. Atau precompute `slotsByDate` map sekali di awal.

---

## 3. Anti-Pola yang Sudah Benar (Jangan Diubah)

Berikut area yang **sudah** memakai pola anti-N+1 dengan benar — dicantumkan agar tidak di-"perbaiki" ulang tanpa sengaja:

| Lokasi | Pola yang dipakai |
| --- | --- |
| `internal/khatam/usecase/overview.go` | `FindReflectionsByScheduleIDs` + `FindByScheduleIDs` batch |
| `internal/khatam/usecase/schedule.go` | reflections batch via `FindReflectionsByScheduleIDs` |
| `internal/group/usecase/detail.go` | `sessionReader` (satu query, dibagi per porsi) |
| `internal/group/usecase/history.go` | `ListActiveByGroupIDs`, `ProgressByAssigneeForGroupIDs`, `CountsByStatusForGroupIDs` |
| `internal/notification/usecase/deliver.go` (`PreparePushBatch`) | `scheduleForUsers`, `CountSystemPushesByUserAndDate`, `tokensForUsers` set-based |
| `internal/notification/usecase/hikmah.go` (`FanOutHikmah`) | insert set-based, chunking 500 |
| `internal/recap/usecase/recap.go` | ranged query tunggal |
| `internal/analytics/usecase/{analytics,yearly}.go` | ranged query tunggal + cache |

Pola-pola ini sekaligus jadi **referensi** untuk memperbaiki item-item di §2 (mis. `sessionReader` adalah template yang bagus untuk batch read di notification/reminder).

---

## 4. Panduan Umum Perbaikan (Konvensi)

Saat mengimplementasikan perbaikan, ikuti konvensi berikut agar konsisten dengan codebase:

1. **Batch read di repository layer, bukan di usecase loop.** Tambah method `FindMany`/`List...ByIDs` di contract repository, lalu implementasi pakai `WHERE ... = ANY($1)` (pgx array).
2. **Gunakan `MGet` Redis untuk tier/token batch** — jangan loop `GET`.
3. **Jangan ubah kontrak API** (`docs/core/api-contract.md`) — perbaikan ini murni internal query, tidak menyentuh shape response.
4. **Jaga sifat best-effort** pada path background job: kegagalan satu reader tetap di-skip, bukan menggagalkan pass (pola yang sudah dipakai di `ReconcileAchievements` dan `ProcessDue`).
5. **Satu PR per item** — setiap temuan §2 independen dan bisa di-review terpisah. Tambahkan unit test yang membuktikan jumlah query tidak tumbuh terhadap N (mis. hitung pemanggilan mock repository).
6. **Update dokumen ini** dengan mencoret item yang sudah selesai (ubah `Status` dan tambah tanggal/PR).

---

## 5. Checklist Penyelesaian

- [x] §2.1 — Batch preferences + schedules di `ReconcileAchievements`
- [x] §2.2 — Batch tier + hapus redundansi tier di `FanOutWeeklyRecap` (Mitigasi 1+2; Mitigasi 3 tertunda)
- [x] §2.3 — Hoist tier/plan/reading state di `evaluateReminder`
- [x] §2.4 — Batch tier/plan di `ReconcileDormant` (reminder + hikmah)
- [x] §2.5 — Batch insert `RecordGroupTurn`
- [x] §2.6 — `RETURNING` di `savedverse`
- [x] §2.7 — Hoist/pre-index `filterSlotsByDate` di calendar `Month`

---

## 6. Log Perbaikan

### 6.1 §2.1 — Batch read di `ReconcileAchievements`

**Perubahan:**

1. `db/queries/notifications.sql` — tambah query `FindManyNotificationPreferences :many` (`WHERE user_id = ANY($1::uuid[])`), lalu `sqlc generate`.
2. `internal/notification/repository/contracts.go` — tambah method `FindMany(ctx, userIDs []string) (map[string]entity.Preferences, error)` ke `PreferencesRepository`.
3. `internal/notification/repository/preferences_repository.go` — implementasi `FindMany` (batch read, keyed by reader).
4. `internal/notification/usecase/service.go` — tambah helper `preferencesOrDefaultsBatch` (fallback default per reader, satu read untuk seluruh batch).
5. `internal/notification/usecase/achievement.go` — `ReconcileAchievements` kini:
   - memanggil `preferencesOrDefaultsBatch` + `scheduleForUsers` **sekali** sebelum loop,
   - menghitung `localDate` dari `schedules[userID].Timezone` di memori (tanpa `scheduleFor` per user),
   - memakai `preferences[userID].PencapaianEnabled` langsung (tanpa `pencapaianEnabled` per user).
   - Method `pencapaianEnabled` yang sudah tidak dipakai dihapus.
6. `internal/notification/usecase/mocks_test.go` — tambah `FindMany` pada `fakePreferencesRepo`, plus counter `findCalls`/`findManyCalls` dan `scheduleCalls`/`schedulesCalls`.
7. `internal/notification/usecase/achievement_batch_test.go` — **unit test baru** yang membuktikan read tetap flat:
   - `TestReconcileAchievementsReadsOncePerBatch` — N kandidat → `FindMany` & `Schedules` dipanggil sekali, `Find`/`Schedule` per-user **nol kali**.
   - `TestReconcileAchievementsBatchReadIsIndependentOfCandidateCount` — read count flat untuk N ∈ {1, 3, 200}.
   - `TestReconcileAchievementsBatchStillHonoursTheSwitch` — switch per-user tetap dihormati pada jalur batch.

**Hasil:** jumlah query berubah dari **1 + 2N** menjadi **3 query tetap** (1 kandidat + 2 batch), berapa pun jumlah kandidat.

**Batasan (read vs write):** yang di-batch adalah **read** (preferences + schedule). Insert milestone (`emitMilestoneItem`) **tetap per-milestone** karena tiap milestone punya dedup key & teks berbeda — ini wajar dan bukan target prioritas 1 (lihat §3).

### 6.2 §2.2 — Batch tier + hapus redundansi di `FanOutWeeklyRecap`

**Scope:** Mitigasi 1 (batch `tierFor`) + Mitigasi 2 (hapus tier check redundan). Mitigasi 3 (batch recap summary `FindDailyStatsRange`/`FindSchedulesForRecap`/`FindPauseRanges`) **belum** dikerjakan — layak item lanjutan.

**Perubahan:**

1. `pkg/redis/client.go` — tambah interface opsional `MGetter` + method `MGet` di `Client` (1 round-trip untuk N key).
2. `pkg/entitlement/provider.go` — tambah `BatchProvider` (opsional) + `Resolver.Tiers` (fallback ke `Tier` per reader jika provider tidak mendukung batch).
3. `internal/subscription/usecase/service.go` — tambah `ResolveTiers` (MGet via type-assert `MGetter`, miss → `ResolveTier` per reader + warm cache).
4. `internal/adapter/subscription.go` — tambah `Tiers`.
5. `internal/notification/usecase/service.go` — tambah `tiersFor` (batch); `tierFor` single dihapus.
6. `internal/notification/usecase/recap.go` — `FanOutWeeklyRecap` resolve tier sekali untuk seluruh batch (`dueUserIDs`), bukan per reader.
7. `internal/recap/usecase/recap.go` — extract `buildWeeklyRecap`; tambah `WeeklyRecapForPro` (skip tier check, khusus fan-out). `GetWeeklyRecap` (HTTP) tetap dengan tier check.
8. `internal/adapter/notification_recap.go` — `WeeklyRecapSummary` memanggil `WeeklyRecapForPro` (skip tier redundan).

**Hasil:** Redis `GET` tier berubah dari **N kali** menjadi **1× `MGet`** (+ `ResolveTier` per cache-miss). Tier check redundan di `GetWeeklyRecap` dihapus (1 read per user Pro hilang).

**Test baru:**
- `internal/notification/usecase/recap_batch_test.go` — `TestFanOutWeeklyRecapReadsTierOncePerBatch` (N due → 1 `Tiers`, 0 `Tier`), `TestFanOutWeeklyRecapBatchTierFallsBackToFree`.
- `internal/subscription/usecase/service_test.go` — `TestService_ResolveTiers` (1 `MGet`, 0 `Get`; cache miss → DB + warm).
- `internal/recap/usecase/recap_test.go` — `TestWeeklyRecapForPro_SkipsTierRead` (Mitigasi 2: `WeeklyRecapForPro` 0× `Tier`, `GetWeeklyRecap` tetap 1× `Tier`, empty user tetap ditolak).

**Belum dikerjakan (Mitigasi 3):** batch `FindDailyStatsRange` + `FindSchedulesForRecap` + `FindPauseRanges` di dalam `GetWeeklyRecap` — ini yang benar-benar menghilangkan N+1 bertingkat, tapi kompleks (harus compose recap per-user dari data batch) dan berisiko, jadi dipisah.

### 6.3 §2.3 — Hoist tier/plan/reading di `evaluateReminder`

**Perubahan:**

1. `internal/reminder/usecase/evaluate.go` — tambah struct `reminderUserState` (tier + plan + lazy reading) dan method `resolveReading` (lazy, cache-once). Ubah `evaluateReminder` menjadi menerima `state *reminderUserState` + closure `resolveReading`, sehingga tidak lagi memanggil `tierFor`/`activePlanState`/`dayReading` per baris.
2. `internal/reminder/usecase/deliver.go` — `processUserGroup` kini:
   - resolve `tier` sekali (`s.tierFor`), hitung `limits` dari `entitlement.LimitsFor(tier)` (menggantikan `reminderLimits` yang tadinya resolve tier lagi),
   - resolve `plan`/`hasPlan` sekali (`s.activePlanState`),
   - membangun `resolveReading` closure yang me-resolve reading **lazily** sekali per user.

**Hasil:** satu reader dengan 3 kind (daily/weekend/behind) berubah dari **~4 tier read (1 limits + 3 per-kind) + 3 plan read + 3 reading read** menjadi **1 tier + 1 plan + ≤1 reading** per user.

**Test baru (`internal/reminder/usecase/hoist_test.go`):**
- `TestProcessDue_ReadsPerReaderStateOncePerUser` — 3 kind due → `ActivePlanState` 1×, `DayReading` 1×, `Tier` 1×.
- `TestProcessDue_ReadingIsResolvedLazily` — paused plan → `DayReading` 0× (reading tidak dibaca jika tidak pernah dibutuhkan).

**Catatan korektness:** `entitlement.LimitsFor(tier)` identik dengan `Resolver.Limits` (yang sama-sama `LimitsFor(Tier(userID))`), jadi tidak ada perubahan perilaku pada ceiling harian.

### 6.4 §2.4 — Batch tier/plan di `ReconcileDormant` + batch write di hikmah

**Bagian (a) hikmah — batch write:**
1. `internal/notification/usecase/hikmah.go` — `ReconcileHikmahDormant` kini mengumpulkan `[]repository.NextSendAt` lalu memanggil `UpdateNextSendAtBatch` sekali (method sudah ada, sebelumnya tidak dipakai), bukan `UpdateNextSendAt` per reader.

**Bagian (b+c) reminder — batch read tier + plan:**
1. `db/queries/khatam.sql` — tambah query `FindActiveKhatamPlansByUserIDs :many` (`WHERE user_id = ANY($1::uuid[]) AND status = 'active'`), lalu `sqlc generate`.
2. `internal/khatam/repository/contracts.go` — tambah `FindActiveByUserIDs` ke `PlanRepository`.
3. `internal/khatam/repository/plan_repository.go` — implementasi `FindActiveByUserIDs` (1 statement, keyed by reader).
4. `internal/reminder/usecase/service.go` — tambah `HasActivePlans` ke `PlanStateReader` (hanya boolean "punya plan aktif", tanpa pause lookup).
5. `internal/adapter/reminder.go` — implementasi `HasActivePlans` (map userID → bool).
6. `internal/reminder/usecase/evaluate.go` — tambah helper nil-safe `hasActivePlans`.
7. `internal/reminder/usecase/deliver.go` — `ReconcileDormant` resolve tier (`s.tiers.Tiers`) dan plan (`s.hasActivePlans`) sekali untuk seluruh batch, bukan per row.

**Hasil:**
- Hikmah: N write → 1 batch write.
- Reminder: N tier read + N plan read → 1 `Tiers` + 1 `HasActivePlans`.

**Test baru:**
- `internal/reminder/usecase/dormant_batch_test.go` — `TestReconcileDormant_ReadsOncePerBatch` (N dormant → 1 `Tiers` + 1 `HasActivePlans`, 0 `Tier`), `TestReconcileDormant_NoPlanKeepsRowDormant`.
- `internal/notification/usecase/hikmah_dormant_test.go` — `TestReconcileHikmahDormant_WritesOncePerBatch` (N dormant → 1 `UpdateNextSendAtBatch`).

**Catatan desain:** `HasActivePlans` sengaja mengembalikan `map[string]bool` (bukan `PlanState` penuh) karena `ReconcileDormant` hanya butuh tahu apakah ada plan aktif — ini menghindari `FindLatestPauseByPlanID` per plan yang tidak dibutuhkan di jalur ini (interface segregation + best performance).

### 6.5 §2.5 — Batch insert `RecordGroupTurn`

**Penyebab:** `scanTurnToday` memanggil `RecordGroupTurn` sekali per slot; group dengan N porsi pada tanggal yang sama = N insert.

**Perbaikan:**
1. `db/queries/notifications.sql` — tambah `CreateGroupTurnRows :execrows` dengan `unnest` tiga array paralel (`user_ids`, `local_dates`, `dedup_keys`) pakai `WITH ORDINALITY`, sama seperti `UpdateHikmahNextSendAtBatch`. Lalu `sqlc generate`.
2. `internal/notification/repository/contracts.go` — tambah `CreateGroupTurnRows` + tipe `GroupTurnRow` & `CreateGroupTurnRowsParams`.
3. `internal/notification/repository/item_repository.go` — implementasi `CreateGroupTurnRows`.
4. `internal/notification/usecase/group.go` — tambah `RecordGroupTurns`: resolve preferences (`preferencesOrDefaultsBatch`) + schedules (`scheduleForUsers`) sekali, hitung local date per member, lalu satu `CreateGroupTurnRows`.
5. `internal/group/usecase/service.go` — tambah `RecordGroupTurns` ke `GroupNotifier`.
6. `internal/group/job/job.go` — `scanTurnToday` kumpulkan holder lalu panggil `RecordGroupTurns` sekali per group.
7. `internal/adapter/notification_group.go` — delegasi `RecordGroupTurns`.

**Pembersihan dead parameter:** `dayNumber` pada `RecordGroupTurn` tidak pernah dipakai (tidak disimpan, tidak dirender) — dihapus dari seluruh stack (`GroupNotifier`, notification `Service`, adapter, dan semua fake/test), karena batch method tidak meneruskannya.

**Hasil:** N insert per group → 1 `INSERT ... SELECT ... unnest(...)`, plus 2 batch read (preferences + schedules).

**Test baru:**
- `internal/notification/usecase/group_test.go` — `TestRecordGroupTurnsWritesOneBatch` (N member → 1 `CreateGroupTurnRows`), `TestRecordGroupTurnsSkipsDisabledAndStampsLocalDate` (disabled skip + per-member timezone).
- `internal/group/job/job_test.go` — `TestTurnTodayScanBatchesHolders` (N slot → 1 `RecordGroupTurns`).

**Catatan desain:** `RecordGroupTurns` tetap menghormati BR-NOTIF-14 (per-member `groupEnabled`) dan per-member timezone (local date dihitung dari `schedules[userID].Timezone`), sama persis dengan jalur single — hanya round-trip storage yang menyatu.

### 6.6 §2.6 — `RETURNING` + join di `savedverse` (hapus read-back)

**Penyebab:** Tiga operasi tulis (`UpsertBookmark`, `InsertFavorite`, `UpdateNote`) memakai `RETURNING *` yang hanya mengembalikan kolom `user_saved_verses`, bukan kolom ayat (`text_uthmani`, `translation`, dst). Kode lalu `FindByID` lagi untuk melengkapi entity — satu round-trip ekstra per operasi. `UpdateNote` bahkan melakukannya dua kali (`FindByID` di usecase untuk validasi tipe + `FindByID` di repo untuk return entity).

**Perbaikan (Opsi A — CTE + join):**
1. `db/queries/saved_verses.sql` — ubah ketiga query menjadi `WITH <write> AS (INSERT/UPDATE ... RETURNING *) SELECT sv.*, v.<kolom ayat> FROM <write> sv LEFT JOIN verses v ON v.verse_key = sv.verse_key`. Lalu `sqlc generate`.
2. `internal/savedverse/repository/saved_verse_repository.go` — pakai row hasil CTE langsung, hapus panggilan `FindByID` sesudah tulis. Tiga mapper (`savedVerseFromUpsertBookmarkRow`, `savedVerseFromInsertFavoriteRow`, `savedVerseFromUpdateNoteRow`) memusat ke `assembleSavedVerse`. `UpdateNote` menangani `pgx.ErrNoRows` (CTE kosong) sebagai entity kosong — setara `found=false` lama.

**Hasil:** 2 query per operasi tulis → **1 query**. Kontrak `SavedVerseRepository` tidak berubah (return `entity.SavedVerse`), sehingga usecase/mock tidak tersentuh.

**Verifikasi:** Ketiga CTE dijalankan langsung terhadap Postgres lokal (`qurafy-postgres`) dalam transaksi yang di-rollback:
- upsert bookmark → 1 baris, `text_uthmani` & `translation_id` terisi (`has_text=t, has_trans=t`).
- insert favorite → 1 baris, verse text terisi.
- update note happy-path → note baru + verse text terisi.
- update note not-found → 0 baris (dipetakan ke `pgx.ErrNoRows`).

**Test:** regression guard ditambahkan di `TestSavedVerse_BookmarkUpsertAndUpdate` (entity update tetap membawa `VerseKey`/`SurahName`).

### 6.7 §2.7 — Pre-index per tanggal di calendar `Month` (hapus O(days×slots²))

**Penyebab:** `filterSlotsByDate(slots, d)` dipanggil di dalam loop slot yang sudah di dalam loop hari, sehingga seluruh `slots` dipindai ulang per slot → **O(days × slots²)**. Nilai `slotsForDay` konstan per hari.

**Perbaikan (pre-index + hoist):**
1. `internal/calendar/usecase/day.go` — tambah `groupSlotsByDate` dan `groupSchedulesByDate`: bucket `slots`/`schedules` ke `map[YYYY-MM-DD][]…` sekali di awal. Key memakai `timeutil.FormatDate` (berbasis `DateOnly`), yaitu pembanding yang **sama** dengan `EqualDate` lama, sehingga isi bucket identik dengan hasil scan per-hari sebelumnya.
2. `internal/calendar/usecase/month.go` — `Month` membangun kedua bucket sekali, lalu tiap hari tinggal `O(1)` lookup. `slotsForDay` (dipakai `GroupDayStatus`) diambil sekali per hari, bukan per slot. `planName` juga di-hoist keluar loop.

**Hasil:** **O(days × slots²) → O(days + slots + schedules)**. Murni in-memory; tidak ada perubahan SQL, signature, atau kontrak entity. `filterSlotsByDate` tetap ada karena masih dipakai `Day`.

**Test:** `internal/calendar/usecase/month_index_test.go` — `TestMonth_MultiSlotPerDay_BucketsByIdentity`: 3 hari, beberapa slot grup per hari lintas assignee + multi-hari; memverifikasi (a) tiap hari hanya melihat slotnya sendiri, (b) `GroupDayStatus` menerima set lengkap sehari (status `completed`/`partial`/`upcoming` benar), (c) hanya slot `ShouldEmit` yang tampil. Mutation-check: mengubah `GroupDayStatus` agar menerima satu slot (bukan `slotsForDay`) membuat test gagal — jadi test benar-benar menjaga semantik.
