# Roadmap Eksekusi: Notifikasi Kelompok (Khatam Bareng)

**Status:** Rencana kerja. Turunan operasional dari `docs/features/group-notifications.md` (spec otoritatif — jangan duplikasi keputusan di sana, dokumen ini hanya urutan kerja & checklist).

**Tujuan:** Menghadirkan 4 notifikasi kategori `kelompok` di Pusat Pemberitahuan, plus sakelar `groupEnabled`, tanpa endpoint API baru.

**Cakupan yang diubah:** 0 endpoint baru · 1 field baru (`groupEnabled` di `GET`/`PATCH /notifications/preferences`) · 1 nilai filter baru (`category=kelompok`).

---

## 0. Ringkasan hasil (apa yang user lihat)

| # | Kind | Title | Penerima | Push |
|---|------|-------|----------|------|
| 1 | `group_turn_today` | `Giliranmu di {groupName}` | Anggota yang giliran hari ini | ✓ |
| 2 | `group_relay_opened` | `Porsi terbuka di {groupName}` | Semua anggota | ✓ |
| 3 | `group_member_joined` | `Anggota baru di {groupName}` | Host + anggota lain | ✓ |
| 4 | `group_completed` | `Khatam Bareng tuntas!` | Semua anggota | ✓ |

- Semua otomatis muncul di `GET /api/v1/notifications?category=kelompok`.
- Semua tunduk jam tenang + batas push sistem (flusher yang ada, **tanpa ubah kode**).
- `groupEnabled=false` → **skip total** (tidak ada row, tidak ada push).

---

## 1. Kondisi awal (hasil verifikasi kode)

### Sudah siap — tidak dikerjakan
| Prasyarat | Bukti |
|---|---|
| Pusat Pemberitahuan lengkap | `internal/notification/*` |
| **E0 penandaan grup selesai** + titik sambung | `internal/group/usecase/session.go:208` (`justCompleted`), log di `:237-244` sudah jadi jangkar `group_completed` |
| Flusher generik (kelompok lewat jalur umum) | `internal/notification/usecase/deliver.go` — hanya spesial-case `hikmah`/`recap` |
| Seam `localDateFor` / `preferencesOrDefaults` | `internal/notification/usecase/service.go` |
| Query slot hari ini / slot lewat tenggat / member IDs | `db/queries/group.sql` (`ListRelaySlotsByGroup`, `ListUserIDsInGroup`, dll) |
| Pola setter di Service grup | `internal/group/usecase/service.go:114-127` (`WithSessionRollup`, `WithAnalyticsCache`) |
| Pola job (lock Redis, safeTick, RunOnce) | `internal/notification/job/job.go` |

### Blocker
- **A1 migration** — kategori di DB masih berhenti di `('reminder','pencapaian','hikmah','recap')` (migrasi `0025`); belum ada `group_enabled`. **A1 memblokir semua.** Tanpa ini `INSERT category='kelompok'` ditolak constraint.

### Belum disentuh sama sekali
- `internal/group/job/` — belum ada
- Port `GroupNotifier` + adapter + `WithGroupNotifier`
- 4 method emission (`RecordGroup*`)
- Copy catalogue group + lint `AllCopy()`

### Dua koreksi arah (penting)
1. **`recap_enabled` tidak ada.** Recap digerbang oleh `pencapaian_enabled` (migrasi `0025`). Jangan tiru pola itu — `group_enabled` harus field mandiri (`BR-NOTIF-14`), tidak boleh terikat `pencapaian_enabled`.
2. **`defaultPreferences` wajib diubah**, bukan cuma struct: `internal/notification/usecase/service.go` hanya menyetel `HikmahEnabled` + `PencapaianEnabled`.

---

## 2. Urutan eksekusi

```
A1 migration ──► A2 queries ──► A3 sqlc ──► A4 entity item.go ──► A5 entity preferences.go + defaultPreferences
                                              │
              ┌───────────────────────────────┴───────────────────────────┐
              ▼ (paralel)                                                  ▼ (paralel)
   B copy.go + AllCopy() + lint test                C preferences (usecase + handler + mapper + query)
              │                                                              │
              └───────────────────────────────┬─────────────────────────────┘
                                              ▼
                              D1 port GroupNotifier + D2 WithGroupNotifier
                              D3 adapter NotificationGroup
                              D4 usecase group.go (4 method emission)
                                              │
                              ┌───────────────┴───────────────┐
                              ▼                               ▼
                    E1/E2/E3 trigger (join, session, job)   H tests (boleh TDD paralel)
                              ▼
                    F1/F2 group job (turn-today + relay-opened scan)
                              ▼
                    G wiring container + run.go
                              ▼
                    H7 integration test (jika testcontainers siap)
```

**Blocking merge:** A1, B lint (`ForbiddenTerms`), H4 zero-ranking test.

---

## 3. Checklist eksekusi

### Fase A — Fondasi data & entity

- [ ] **A1 · Migration `migrations/0034_group_notifications.sql`**
  - SQL literal tersedia di spec §5.1. Isi:
    - relax `ck_notification_items_category` → +`'kelompok'`
    - relax `ck_notification_items_kind` → +4 kind group
    - relax `ck_notification_items_source` → `(category IN ('reminder','kelompok')) = (source_id IS NOT NULL)`
    - `ALTER TABLE notification_preferences ADD COLUMN group_enabled BOOLEAN NOT NULL DEFAULT TRUE`
  - Tulis blok `-- +goose Down` yang mengembalikan persis ke bentuk `0025`.
  - **Tidak perlu index baru** (index pending-push & cap sudah generic).
  - Verifikasi: `make migrate-up` lalu `migrate-down` bersih.

- [ ] **A2 · `db/queries/notifications.sql`**
  - `FindNotificationPreferences` (baris 148) + `UpsertNotificationPreferences` (baris 151) → sertakan `group_enabled`.
  - **Catatan:** `UpsertNotificationPreferences` saat ini **tidak** punya cabang patch parsial untuk group — tambahkan `group_enabled = EXCLUDED.group_enabled` di `DO UPDATE`.

- [ ] **A3 · `sqlc generate`**
  - Cek `db/sqlc` (atau path output di `sqlc.yaml`) ter-regenerate.

- [ ] **A4 · `internal/notification/entity/item.go`**
  - `CategoryKelompok Category = "kelompok"`
  - `KindGroupTurnToday`, `KindGroupRelayOpened`, `KindGroupMemberJoined`, `KindGroupCompleted`
  - Update `FilterableCategories()` — **urutan tampil penting** (filter UI), tambahkan di akhir
  - Update `IsValidCategory()`, `IsValidKind()`, `CategoryOf()`
  - `CategoryOf` default saat ini jatuh ke `CategoryPencapaian` — tambahkan 4 case group sebelum `default`.

- [ ] **A5 · `internal/notification/entity/preferences.go` + `usecase/service.go`**
  - `Preferences.GroupEnabled bool` + `const DefaultGroupEnabled = true`
  - **Wajib:** `defaultPreferences()` di `service.go` set `GroupEnabled: entity.DefaultGroupEnabled`.

### Fase B — Copy catalogue (boleh paralel dengan C)

- [ ] **B1 · `internal/notification/usecase/copy.go`**
  - Konstanta icon: `iconPeople 👥`, `iconHandoff 🤝`, `iconDoor 🚪`, `iconParty 🎉`
  - 4 renderer `RenderGroupTurnToday` / `RenderGroupRelayOpened` / `RenderGroupMemberJoined` / `RenderGroupCompleted` — teks persis spec §7.2.
  - Aturan wording §7.3: tanpa nama anggota, tanpa "siapa bolos", tanpa peringkat; `{groupName}` boleh tampil.

- [ ] **B2 · `AllCopy()`**
  - Tambahkan 4 copy group dengan nama grup dummy (mis. `"Grup Khatam Ramadhan"`) supaya lint otomatis jalan.

- [ ] **B3 · `copy_test.go` (BLOCKING MERGE)**
  - Walk group copy terhadap `ForbiddenTerms`.
  - Assert: body relay-opened **tidak** memuat nama anggota; body completed **tidak** memuat angka perbandingan/peringkat; body member-joined memuat "seseorang" + ajakan cek porsi, **tanpa** nama anggota baru.

### Fase C — Preferensi (boleh paralel dengan B)

- [ ] **C1 · `internal/notification/usecase/preferences.go`**
  - `PreferencesView.GroupEnabled`, `UpdatePreferencesInput.GroupEnabled *bool`, `GetPreferences`, `UpdatePreferences` (patch), `buildPreferencesView`.

- [ ] **C2 · `internal/notification/handler/handler.go`**
  - `preferencesResponse` (baris 69) → `GroupEnabled bool \`json:"groupEnabled"\``
  - `updatePreferencesRequest` (baris 90) → `GroupEnabled *bool \`json:"groupEnabled"\``
  - `toPreferencesResponse` set field.

- [ ] **C3 · `internal/notification/repository/mapper.go`**
  - `mapPreferences` → sertakan `GroupEnabled`.

- [ ] **C4 · Update `docs/core/api-contract.md` §5.5/§5.6**
  - Tambah `groupEnabled: true` ke contoh response & request. (§5.1/§5.3 sudah menyebut `kelompok`, jadi tidak perlu diubah.)

### Fase D — Emission

- [ ] **D1 · Port `GroupNotifier` di `internal/group/usecase/service.go`**
  - Interface 4 method (spec §9.1). Group domain **tidak pernah** menulis `notification_items` langsung.
  - Signature `RecordRelayOpened`/`RecordMemberJoined`/`RecordGroupCompleted` mengembalikan `(int, error)`; `RecordGroupTurn` → `error`.

- [ ] **D2 · `WithGroupNotifier`** — setter pola sama `WithAnalyticsCache`; simpan di struct `Service` (baris 52).

- [ ] **D3 · `internal/adapter/notification_group.go`** (file baru)
  - `NotificationGroup` membungkus `*notificationusecase.Service`.

- [ ] **D4 · `internal/notification/usecase/group.go`** (file baru)
  - 4 method `RecordGroup*` dengan pola §9.3: resolve `groupEnabled` (skip total bila false) → `localDateFor` per-member → render → `items.Create` → return count.
  - Dedup key persis spec §9.4:
    | Kind | DedupKey |
    |---|---|
    | turn_today | `group_turn:{groupID}:{userID}:{localDate}` |
    | relay_opened | `group_relay_opened:{groupID}:{slotID}:{userID}:{localDate}` |
    | member_joined | `group_member_joined:{groupID}:{newMemberID}:{recipientUserID}` |
    | completed | `group_completed:{groupID}:{userID}` |
  - Payload §9.5; `SourceID` = group ID.

### Fase E — Trigger points

- [ ] **E1 · `group_member_joined`** — di usecase join/membership, **setelah commit**, best-effort `go func(){}`, jangan block join. `notifyUserIDs` = host + anggota aktif lain (kecuali `newMemberID`).
- [ ] **E2 · `group_relay_opened`** — dipanggil dari group job (F1).
- [ ] **E3 · `group_turn_today`** — dipanggil dari group job (F1).
- [ ] **E4 · `group_completed`** — tempel di `session.go` blok `if justCompleted` (baris 237). Best-effort, jangan block transaksi. **E0 sudah siap.**

### Fase F — Group job (scheduler terpisah)

- [ ] **F1 · `internal/group/job/job.go`** (package baru)
  - Tiru `internal/notification/job/job.go`: `Options{FlushInterval: 5m, TurnScanBatchSize, RelayScanBatchSize}`, `Run`, `safeTick` (recover), `RunOnce(ctx, now)`, `WithClock`, `acquireLock` (key `group:notification:{name}:{bucket}` — **lock terpisah**, tidak saling block dengan notification job).
  - `RunOnce` dua pass:
    1. **turn-today:** scan grup `active` + `is_started`; slot `scheduled_date == hari ini di TZ HOST` & `status IN ('scheduled','running')`; per slot → `RecordGroupTurn(holder, ...)`.
    2. **relay-opened:** slot `scheduled_date < hari ini (TZ host)` & `status NOT IN ('done')` → `RecordRelayOpened(group, memberIDs)`.
  - **DUA ZONA WAKTU — jangan tertukar** (spec §10.1): **pemilihan slot pakai TZ host**, **penstempelan `local_date` pakai TZ member** (di dalam domain notifikasi via `localDateFor`).

- [ ] **F2 · Test `internal/group/job/job_test.go`**
  - Turn-today menulis row untuk holder; relay-opened menulis broadcast; lock Redis cegah dobel-tick; member `groupEnabled=false` → skip.

### Fase G — Wiring

- [ ] **G1 · `internal/container/services.go`** — setelah `notificationService` dibangun: `groupService.WithGroupNotifier(adapter.NewNotificationGroup(notificationService))`.
- [ ] **G2 · `internal/container/jobs.go`** — tambah `groupFn` di struct `jobs` + `buildJobs`: `groupjob.New(adapter.NewNotificationGroup(svc.notification), svc.groupRepo, svc.groupMemberRepo, svc.groupRelaySlotRepo, redis, logger, groupjob.DefaultOptions())`.
  - **Perlu cek:** apakah `groupRepo` sudah diekspos di `services` (baris 78-80 hanya mengekspos `groupMemberRepo` + `groupRelaySlotRepo`). Bila belum, tambahkan aksesornya.
- [ ] **G3 · `internal/container/container.go`** — accessor `GroupJob()` + flag `GroupJobEnabled` (pola `ReminderJob()` baris 110 / `NotificationJob()` baris 115).
- [ ] **G4 · `cmd/api/run.go`** — di `launchJobs` (baris 100): `if app.GroupJobEnabled { group.start(ctx, app.GroupJob().Run) }`.
- [ ] **G5 · Konfigurasi** — flag/env `GroupJobEnabled` + `GroupFlushInterval` mengikuti pola reminder/notification yang ada (`.env.example`).

### Fase H — Tests (TDD; sebagian boleh paralel dengan D)

- [ ] **H1 · `internal/notification/usecase/group_test.go`** — emission: enabled → row pending/category kelompok/source_id=groupID; disabled → **nol row**; dobel → 1 row; relay-opened 1 row per member; satu member disabled → member itu skip; member-joined 1 row per recipient; completed 1 row per member; `localDate` per-member TZ masing-masing.
- [ ] **H2 · Preferences test** — default `GroupEnabled=true`; patch `false` tersimpan; tanpa field → tidak mengubah yang lain.
- [ ] **H3 · Handler test** — `GET`/`PATCH /notifications/preferences` memuat `groupEnabled`.
- [ ] **H4 · Privacy/zero-ranking (BLOCKING MERGE)** — lihat B3.
- [ ] **H5 · Filter test** — `GET /notifications?category=kelompok` tidak error; `category=garbage` → `NOTIFICATION_CATEGORY_INVALID`.
- [ ] **H6 · Group job test** — lihat F2.
- [ ] **H7 · Integration (jika testcontainers siap)** — join grup → host + members terima row.

---

## 4. Definition of Done

- [ ] Semua checklist A–H selesai; `make test` hijau.
- [ ] `make migrate-up` → `make migrate-down` bersih; DB lama tidak kehilangan data.
- [ ] `groupEnabled=false` terbukti **tidak menulis row** (test, bukan asumsi).
- [ ] Lint `ForbiddenTerms` untuk seluruh group copy lolos.
- [ ] `docs/core/api-contract.md` §5.5/§5.6 diperbarui; §5.1/§5.3 sudah menyebut `kelompok`.
- [ ] Flusher notification **tidak berubah** — dibuktikan `git diff` menyentuh 0 baris di `internal/notification/job/job.go`.
- [ ] Tidak ada endpoint baru.

---

## 5. Risiko & jebakan

| Risiko | Mitigasi |
|---|---|
| Tukar TZ host ↔ TZ member di group job | Dua pass dipisah fungsi; komentar tegas; test pin clock + dua TZ berbeda |
| `defaultPreferences` lupa diubah → `groupEnabled` false padahal harusnya true | A5 eksplisit; H2 assert default `true` |
| `UpsertNotificationPreferences` tidak patch `group_enabled` → nilainya tak pernah tersimpan | A2 eksplisit; H2 assert persist |
| Dobel row saat dua replica jalan | Lock Redis group (key terpisah) + dedup key DB |
| `groupRepo` belum diekspos di container | Cek di G2 sebelum menulis wiring |
| Copy membocorkan nama anggota (langgar `BR-GROUP-3`) | H4 blocking merge |
| Job baru menahan shutdown | Pakai `group.start(ctx, ...)` di `launchJobs`, bukan `go` mentah |

---

## 6. Estimasi relatif (bukan komitmen waktu)

| Fase | Beban | Bisa paralel dengan |
|---|---|---|
| A | Sedang (migration + sqlc + entity) | — (blocking) |
| B | Kecil | C |
| C | Kecil | B |
| D | Sedang | H |
| E | Kecil | — |
| F | Besar (job baru + test) | — |
| G | Kecil | — |
| H | Sedang | D |

**Jalur kritis:** A → B/C → D → F → G → H7.
