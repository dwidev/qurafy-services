# Spesifikasi Teknis: Notifikasi Kelompok (Khatam Bareng) — Tahap 2

**Status:** Otoritatif untuk implementasi backend. Melengkapi `docs/features/khatam-group.md` §5.1 dengan keputusan teknis.

**Aturan bisnis mengikat:** `BR-NOTIF-1`, `BR-NOTIF-3`, `BR-NOTIF-4`, `BR-NOTIF-8`, `BR-NOTIF-9`, `BR-NOTIF-11`, `BR-NOTIF-14` (`docs/core/business-rules.md` §7), `BR-GROUP-3`, `BR-GROUP-5`, `BR-GROUP-6` (`docs/core/business-rules.md` §5.5).

**Rujukan:**
- `docs/features/khatam-group.md` §5.1 — tabel jenis notifikasi & penerima (otoritatif untuk kebutuhan)
- `docs/core/backend-roadmap.md` §12.1.2 — checklist kerja Tahap 2
- `docs/core/api-contract.md` §5.5/§5.6 — kontrak preferensi notifikasi
- `docs/features/post-mvp-technical-requirements.md` §4 — Pusat Pemberitahuan (prasyarat: sudah dikerjakan)

**Prasyarat terpenuhi:**
- Pusat Pemberitahuan (Fase E) sudah fully implemented — kategori, preferensi, flusher, quiet hours, system push cap.
- Khatam Bareng Tahap 1 (Mode Estafet) sudah fully implemented, **termasuk penandaan selesai (E0)** — lihat catatan di bawah.
- UI mobile untuk Khatam Bareng sudah siap.

**Catatan hasil verifikasi dokumen (diperiksa terhadap kode pada revisi ini):**
- Flusher notification job kini membedakan dua kelas frekuensi di `PreparePushBatch` (`internal/notification/usecase/deliver.go`): `kelompok` memakai kuota tersendiri (`MaxGroupPushesPerDay = 10`), sedangkan pencapaian/hikmah/recap tetap `MaxSystemPushesPerDay = 1`. Klaim lama §4 "Job flusher tidak diubah" **tidak lagi benar** — flusher diubah untuk memisahkan kuota kelompok dari sistem (lihat §3.2).
- `preferencesOrDefaults`, `localDateFor`, `locationFor`, dan `localDateOf` sudah ada sebagai seam yang dipakai §9.3.
- `defaultPreferences` (`internal/notification/usecase/service.go:179`) hanya menyetel `HikmahEnabled` dan `PencapaianEnabled`; `GroupEnabled` wajib ditambahkan di sana, bukan hanya di struct.
- `internal/group/job/` belum ada; §10.1 dan §10.2 keduanya bergantung padanya.
- **E0 sudah dikerjakan** (§10.4): `CompleteIfFinished` kini `:execrows` + mengembalikan `bool` transisi, dipanggil dari `session.go` setelah porsi terakhir tuntas, dengan penjaga `EXISTS (satu porsi)` agar grup kosong tidak ikut ditandai selesai. Trigger `group_completed` tinggal menempel pada `justCompleted` di `session.go`.

---

## 1. Lingkup

### 1.1 Jenis notifikasi yang dikerjakan (5 kind)

Dari spec `khatam-group.md` §5.1, dengan dua keputusan: (1) saat anggota bergabung ke grup yang **sudah berjalan** (join via kode, atau accept setelah grup mulai), "anggota baru bergabung" dan "undangan diterima" digabung jadi `group_member_joined` (host tidak menerima notifikasi terpisah saat anggota join); (2) saat anggota bergabung ke grup yang **belum mulai** (accept undangan atau join via kode), dipakai kind tersendiri `group_invite_accepted` yang **hanya ke host** — karena belum ada porsi, wording member-joined akan salah (lihat §10.3).

| # | Kejadian | Kind | Penerima | Push? | Catatan kunci |
|---|---------|------|----------|-------|---------------|
| 1 | Giliran hari ini (Estafet) | `group_turn_today` | Anggota yang giliran hari ini | Ya | Pakai jam kirim pengingat pengguna (pattern hikmah: row ditulis awal, flusher kirim) |
| 2 | Porsi dibuka untuk relay | `group_relay_opened` | Semua anggota | Ya | Broadcast tanpa menyebut siapa yang bolos (`BR-GROUP-3`) |
| 3 | Anggota baru bergabung | `group_member_joined` | Host + anggota lain | Ya | Join by code atau accept **setelah** grup berjalan. Teks netral, tanpa angka. Host tidak dapat notifikasi terpisah. **Body mengajak cek porsi terbaru** (lihat §7.2). |
| 4 | Undangan diterima (grup belum mulai) | `group_invite_accepted` | **Host saja** | Ya | Accept **sebelum** grup dimulai: belum ada porsi, jadi wording bicara soal kelompok bertambah, bukan porsi (§10.3) |
| 5 | Kelompok selesai | `group_completed` | Semua anggota | Ya | Nada pencapaian, tanpa perbandingan (`BR-GROUP-3`) |

### 1.2 Yang BUKAN notifikasi

Perubahan porsi (rekalkulasi) — spec eksplisit "Tidak" push. Cukup badge/tampilan di halaman grup.

### 1.3 Yang ditunda (di luar lingkup)

- Notifikasi Mode Khatam Bersama (`daily-progress`, `group-completed-together`) — menunggu Mode Bersama dikerjakan (`khatam-group.md` §11).
- Notifikasi Mode Ramadan.

---

## 2. Keputusan Desain Final

| # | Aspek | Keputusan | Alasan |
|---|-------|-----------|--------|
| 1 | Redundansi E3+E4 | **Join digabung** — saat anggota bergabung ke grup **sudah berjalan**, host + anggota lain sama-sama dapat `group_member_joined`. Saat bergabung ke grup **belum mulai**, dipakai kind tersendiri `group_invite_accepted` **hanya ke host** (lihat §10.3). | Spec §5.1 menempatkan sebagai baris terpisah. Untuk group berjalan, host akan terima keduanya — redundan, jadi digabung. Untuk grup belum mulai, belum ada porsi sehingga wording member-joined salah, jadi dipisah. |
| 2 | Scheduler pattern | **Pattern hikmah** — group job tulis row dengan `localDate` anggota, flusher notification job yang sudah ada mengirimkan. | Tidak butuh scheduler per-user. Flusher yang sudah ada handle quiet-hours & kuota kelompok (10/hari). |
| 3 | `groupEnabled=false` | **Skip total** — tidak ada row, tidak ada push. | Sama seperti `pencapaianEnabled=false`. Spec: "mematikan seluruh kategori". |
| 4 | `local_date` broadcast TZ | **TZ member** — setiap anggota dapat `local_date` di TZ mereka sendiri. | Push cap & quiet hours konsisten per-member. Sama seperti hikmah. |
| 5 | Job location | **Job terpisah** — `internal/group/job/` baru, lock Redis sendiri. | Separation of concerns. Group event tidak real-time critical. |
| 6 | Bahasa copy | **Bahasa Indonesia** | Konsisten dengan copy catalogue yang sudah ada (achievement, hikmah, recap). |
| 7 | Frekuensi group job tick | **5 menit** (bukan 60 detik) | Group event tidak real-time critical. Turn-today ditulis sekali per hari per anggota; relay-opened sekali per hari per anggota (batch). |

### 2.1 Catatan tentang "pakai jam kirim pengingat pengguna"

Spec §5.1 mengatakan notifikasi giliran hari ini "Pakai jam kirim pengingat pengguna (bukan jam baru)". Interpretasi yang diterapkan:

- **Bukan:** row ditahan sampai jam pengingat user, lalu dikirim tepat di jam itu (seperti hikmah yang punya `send_hour`).
- **Melainkan:** row ditulis di awal hari TZ member. Flusher notification job yang sudah ada mengirimkan mengikuti quiet-hours (`BR-NOTIF-9`) dan kuota kelompok (`BR-NOTIF-14`, max 10/hari). Jika push tertahan quiet hours, dikirim setelah quiet hours berakhir — di jam yang sama dengan pengingat bacaan user.

Tidak perlu `send_hour` khusus untuk group. Flusher yang sudah ada cukup.

---

## 3. Aturan Mengikat

### 3.1 Privasi & zero-ranking (`BR-GROUP-3`, `BR-NOTIF-14`)

- **Tidak pernah** menyebut siapa yang belum membaca.
- **Tidak pernah** menyoroti anggota tertinggal.
- **Tidak ada** perbandingan antar anggota.
- Broadcast `relay-opened`: teks netral, **tidak menyebut nama pemegang asli** yang bolos.
- `group_member_joined`: tidak menyebut nama anggota baru, cukup "seseorang telah bergabung".

### 3.2 Batasan push (`BR-NOTIF-9`, `BR-NOTIF-14`)

- Semua push group tunduk **jam tenang** pengguna.
- Semua push group tunduk **kuota kelompok tersendiri** (max 10/hari lokal), terpisah dari batas push sistem `BR-NOTIF-8`.
- Yang tertahan tetap **tercatat di daftar** (list row tetap dibuat, hanya push yang ditahan).

### 3.3 Data sensitif (`BR-NOTIF-4`, `BR-GROUP-5`)

- Tidak memuat catatan tadabbur, refleksi, pause reason.
- Nama grup = teks bebas pengguna → boleh tampil di lock screen (seperti nama plan khatam, `BR-NOTIF-4` pengecualian nama rencana).
- **Tidak** boleh memuat data pribadi selain yang sudah disepakati.

### 3.4 Bahasa (`BR-NOTIF-3`, `BR-NOTIF-11`)

- Tunduk `ForbiddenTerms` di `internal/notification/usecase/copy.go`.
- Tidak ada tawaran langganan.
- Tidak ada perbandingan.
- Tidak ada kata menyalahkan/menakut-nakuti.

### 3.5 Sakelar kategori (`BR-NOTIF-14`)

- `groupEnabled` (boolean, bawaan `true`, **semua tier**).
- Satu sakelar untuk seluruh kategori `kelompok` — bukan per jenis event.
- Mematikan kategori `kelompok` **tidak** mematikan pengingat bacaan pribadi.
- **`groupEnabled=false` → skip emission total** (tidak ada row, tidak ada push).

### 3.6 Bukti wajib (DoD)

Unit test yang membuktikan:
- Body `group_relay_opened` tidak menyebut nama anggota manapun.
- Body `group_completed` tidak menyebut peringkat/perbandingan.
- Body `group_member_joined` tidak menyebut nama anggota baru (hanya "seseorang"), sementara tetap memuat ajakan cek porsi terbaru.
- Walk semua group copy terhadap `ForbiddenTerms`.
- `groupEnabled=false` → tidak ada row yang ditulis.

---

## 4. Surface Area yang Sudah Ada (di-extend, bukan dari nol)

Domain notification sudah fully implemented. Berikut yang di-extend:

| Komponen | Lokasi | Cara extend |
|----------|--------|-------------|
| Entity `Category` | `internal/notification/entity/item.go` | Tambah `CategoryKelompok` |
| Entity `Kind` | same file | Tambah 4 kind baru (Tahap 2), lalu +1 `group_invite_accepted` belakangan (migration `0039`) |
| `CategoryOf` / `IsValidKind` / `IsValidCategory` | same file | Update switch |
| `FilterableCategories()` | same file | Tambah `CategoryKelompok` |
| `Preferences` struct | `internal/notification/entity/preferences.go` | Tambah `GroupEnabled bool` |
| Copy catalogue | `internal/notification/usecase/copy.go` | Tambah 4 message renderer (Tahap 2), lalu +1 `group_invite_accepted` |
| `ForbiddenTerms` | same file | Sudah ada, group copy otomatis ter-lint |
| `AllCopy()` | same file | Tambahkan group copy untuk lint |
| DB check constraint | `migrations/0018_notification_center.sql` | Butuh migration baru |
| `notification_preferences` table | same migration | Butuh kolom `group_enabled` |
| Handler preferences | `internal/notification/handler/handler.go` | Tambah `groupEnabled` ke request/response |
| Adapter pattern | `internal/adapter/notification.go` | Tambah `NotificationGroup` adapter |
| Job flusher | `internal/notification/job/job.go` | **Tidak diubah** — sudah handle `CategoryKelompok` via generic `PreparePushBatch` |
| Container wiring | `internal/container/services.go` | Wire adapter group → notification |

---

## 5. Skema Database

### 5.1 Migration `002X_group_notifications.sql`

```sql
-- +goose Up
-- Perluas check constraint category: tambah 'kelompok' (BR-NOTIF-1, BR-NOTIF-14)
ALTER TABLE notification_items DROP CONSTRAINT IF EXISTS ck_notification_items_category;
ALTER TABLE notification_items ADD CONSTRAINT ck_notification_items_category
    CHECK (category IN ('reminder', 'pencapaian', 'hikmah', 'recap', 'kelompok'));

-- Perluas check constraint kind: tambah 4 kind group
-- (group_invite_accepted menyusul di migration 0039 — lihat §10.3)
ALTER TABLE notification_items DROP CONSTRAINT IF EXISTS ck_notification_items_kind;
ALTER TABLE notification_items ADD CONSTRAINT ck_notification_items_kind CHECK (kind IN (
    'daily', 'weekend', 'behind', 'resume',
    'first_plan', 'khatam_completed',
    'streak_7', 'streak_30', 'streak_100',
    'juz_5', 'juz_10', 'juz_15',
    'daily_verse',
    'weekly_recap',
    'group_turn_today', 'group_relay_opened',
    'group_member_joined', 'group_completed'
));

-- Relax source_id constraint: kelompok juga boleh punya source_id (group_id)
-- Constraint lama: (category = 'reminder') = (source_id IS NOT NULL)
-- Constraint baru: (category IN ('reminder', 'kelompok')) = (source_id IS NOT NULL)
ALTER TABLE notification_items DROP CONSTRAINT IF EXISTS ck_notification_items_source;
ALTER TABLE notification_items ADD CONSTRAINT ck_notification_items_source
    CHECK ((category IN ('reminder', 'kelompok')) = (source_id IS NOT NULL));

-- Sakelar kategori kelompok (BR-NOTIF-14)
ALTER TABLE notification_preferences
    ADD COLUMN IF NOT EXISTS group_enabled BOOLEAN NOT NULL DEFAULT TRUE;

-- +goose Down
ALTER TABLE notification_preferences DROP COLUMN IF EXISTS group_enabled;

ALTER TABLE notification_items DROP CONSTRAINT IF EXISTS ck_notification_items_source;
ALTER TABLE notification_items ADD CONSTRAINT ck_notification_items_source
    CHECK ((category = 'reminder') = (source_id IS NOT NULL));

ALTER TABLE notification_items DROP CONSTRAINT IF EXISTS ck_notification_items_kind;
ALTER TABLE notification_items ADD CONSTRAINT ck_notification_items_kind CHECK (kind IN (
    'daily', 'weekend', 'behind', 'resume',
    'first_plan', 'khatam_completed',
    'streak_7', 'streak_30', 'streak_100',
    'juz_5', 'juz_10', 'juz_15',
    'daily_verse',
    'weekly_recap'
));

ALTER TABLE notification_items DROP CONSTRAINT IF EXISTS ck_notification_items_category;
ALTER TABLE notification_items ADD CONSTRAINT ck_notification_items_category
    CHECK (category IN ('reminder', 'pencapaian', 'hikmah', 'recap'));
```

### 5.2 Catatan desain

- **`source_id` untuk kelompok** = `group_id`. Constraint lama hanya mengizinkan `source_id` non-null untuk kategori `reminder` (merujuk `reminder_log_id`). Kategori `kelompok` juga merujuk `group_id`, jadi constraint perlu di-relax.
- **`group_enabled` bawaan `true`** — konsisten dengan `BR-NOTIF-14` (menyala bawaan, semua tier).
- **Tidak perlu index baru** — index `idx_notification_items_pending_push` dan `idx_notification_items_pushed_cap` sudah generic (berdasarkan `push_status` dan `local_date`), tidak filter per kategori.

---

## 6. Entity

### 6.1 `internal/notification/entity/item.go`

```go
// Tambah ke const Category:
CategoryKelompok Category = "kelompok"

// Tambah ke const Kind:
KindGroupTurnToday      Kind = "group_turn_today"
KindGroupRelayOpened    Kind = "group_relay_opened"
KindGroupMemberJoined   Kind = "group_member_joined"
KindGroupCompleted      Kind = "group_completed"
```

Update fungsi:
- `FilterableCategories()` — tambah `CategoryKelompok`.
- `IsValidCategory` — tambah case `CategoryKelompok`.
- `IsValidKind` — tambah case group (`group_invite_accepted` termasuk).
- `CategoryOf` — kind group → `CategoryKelompok`.

### 6.2 `internal/notification/entity/preferences.go`

```go
type Preferences struct {
    // ... existing fields
    GroupEnabled bool
}

const DefaultGroupEnabled = true // BR-NOTIF-14: bawaan menyala, semua tier
```

Update `defaultPreferences()` di `service.go` — set `GroupEnabled: entity.DefaultGroupEnabled`.

---

## 7. Copy Catalogue (Wording)

### 7.1 `internal/notification/usecase/copy.go`

```go
// Icon untuk group — simbol kolektif, bukan pohon/pucuk (itu individu)
const (
    iconPeople  = "👥"
    iconHandoff = "🤝"
    iconDoor    = "🚪"
    iconParty   = "🎉" // reuse untuk completed
)
```

### 7.2 Teks notifikasi (Bahasa Indonesia)

| Kind | Icon | Title | Body |
|------|------|-------|------|
| `group_turn_today` | 👥 | `Giliranmu di {groupName}` | `Hari ini porsi estafetmu. Baca kapan saja hari ini — yang penting selesai sebelum hari berganti.` |
| `group_relay_opened` | 🤝 | `Porsi terbuka di {groupName}` | `Ada {count} porsi estafet yang siap diambil alih. Bila kamu sempat, ambillah — bantu kelompokmu melangkah.` |
| `group_member_joined` | 🚪 | `Anggota baru di {groupName}` | `Seseorang telah bergabung. Porsi bacaan kelompokmu sudah diperbarui — cek porsi terbarumu, ya.` |
| `group_invite_accepted` | 🚪 | `Undanganmu diterima` | `Seseorang bergabung ke {groupName}. Kelompokmu bertambah satu anggota — saat waktunya tiba, perjalanan akan dibagi bersama.` |
| `group_completed` | 🎉 | `Khatam Bareng tuntas!` | `Kelompokmu menuntaskan bacaan bersama. Terima kasih sudah menempuh perjalanan ini selangkah demi selangkah.` |

### 7.3 Aturan wording khusus group

- **Tidak** sebut nama anggota lain di body.
- **Tidak** sebut siapa yang bolos (relay-opened: "ada porsi terbuka", bukan "X belum baca").
- **Tidak** sebut peringkat/kecepatan.
- `{groupName}` = nama grup (teks bebas pengguna, boleh tampil di lock screen — sama seperti nama plan khatam, `BR-NOTIF-4` pengecualian).
- `group_member_joined` tidak menyebut nama anggota baru — cukup "seseorang telah bergabung". Lebih aman secara privasi.
- `group_member_joined` mengajak penerima **cek porsi terbaru** ("Porsi bacaan kelompokmu sudah diperbarui — cek porsi terbarumu, ya."). Ajakan ini **tidak melanggar** `BR-GROUP-3`/`BR-NOTIF-14`: tidak menyebut nama, tidak membandingkan, tidak menyoroti siapa tertinggal. Ini juga selaras dengan §1.2 — perubahan porsi tidak dijadikan notifikasi terpisah, melainkan hanya **konteks di dalam** notifikasi anggota-baru. Ajakan ini bermakna karena rekalkulasi porsi memang mengikuti komposisi anggota terkini (lihat `khatam-group.md` §3.A.4 butir 4): saat anggota bertambah, jumlah porsi per hari bisa berubah, jadi porsi penerima memang benar-benar diperbarui.

### 7.4 Lint

- Update `AllCopy()` — tambah group copy + render sample dengan nama grup dummy (mis. `"Grup Khatam Ramadhan"`) agar `ForbiddenTerms` lint otomatis cek.
- Tambah test di `copy_test.go` — pastikan group copy lolos `ForbiddenTerms`.

---

## 8. Preferensi (Sakelar `groupEnabled`)

### 8.1 `internal/notification/usecase/preferences.go`

- `PreferencesView` → tambah `GroupEnabled bool`.
- `UpdatePreferencesInput` → tambah `GroupEnabled *bool`.
- `GetPreferences` → baca `preferences.GroupEnabled`.
- `UpdatePreferences` → patch `preferences.GroupEnabled`.
- `buildPreferencesView` → set `GroupEnabled`.

### 8.2 `internal/notification/handler/handler.go`

- `preferencesResponse` → tambah `GroupEnabled bool \`json:"groupEnabled"\``.
- `updatePreferencesRequest` → tambah `GroupEnabled *bool \`json:"groupEnabled"\``.
- `toPreferencesResponse` → set field.

### 8.3 `internal/notification/repository/mapper.go`

- `mapPreferences` → include `GroupEnabled`.

### 8.4 `db/queries/notifications.sql`

- Query `UpsertPreferences` / `FindPreferences` perlu include `group_enabled`.
- `sqlc generate` setelah update.

---

## 9. Emission Usecase

### 9.1 Port di group domain

`internal/group/usecase/service.go`:

```go
// GroupNotifier is the seam onto the notification domain. The group domain
// never writes notification_items directly: it hands over the fact, and the
// notification domain decides whether to record, push, or suppress.
// When groupEnabled is false, emission is skipped entirely (no row, no push).
type GroupNotifier interface {
    // RecordGroupTurn records "giliran hari ini" for one member.
    // Called by the group scheduler/job, once per member per day.
    // localDate is the member's local date (TZ member, not host).
    RecordGroupTurn(ctx context.Context, userID, groupID, groupName string, dayNumber int) error

    // RecordRelayOpened records "porsi dibuka untuk relay" broadcast.
    // Called once per batch with the count of newly-opened portions (ONE
    // notification per member, not one per portion); fans out to all members.
    // Each member gets local_date in their own TZ.
    RecordRelayOpened(ctx context.Context, groupID, groupName string, openedCount int, memberIDs []string) error

    // RecordMemberJoined records "anggota baru bergabung".
    // Called on a join-by-code, or an invitation accepted AFTER the group started;
    // notified to host + other members.
    RecordMemberJoined(ctx context.Context, groupID, groupName, newMemberID string, notifyUserIDs []string) error

    // RecordInviteAccepted records "undangan diterima" to the HOST only.
    // Called when an invitation is accepted BEFORE the group starts (no portions
    // yet, so the member-joined body would be false).
    RecordInviteAccepted(ctx context.Context, groupID, groupName, newMemberID, hostUserID string) error

    // RecordGroupCompleted records "kelompok selesai" to all members.
    // Called once when the last verse is completed.
    RecordGroupCompleted(ctx context.Context, groupID, groupName string, memberIDs []string) error
}
```

`WithGroupNotifier` method di group `Service`.

### 9.2 Adapter

`internal/adapter/notification_group.go` (file baru):

```go
type NotificationGroup struct {
    notifications *notificationusecase.Service
}

func NewNotificationGroup(notifications *notificationusecase.Service) *NotificationGroup { ... }
```

### 9.3 Method emission di notification usecase

`internal/notification/usecase/group.go` (file baru):

```go
func (s *Service) RecordGroupTurn(ctx context.Context, userID, groupID, groupName string, dayNumber int) error
func (s *Service) RecordRelayOpened(ctx context.Context, groupID, groupName string, openedCount int, memberIDs []string) (int, error)
func (s *Service) RecordMemberJoined(ctx context.Context, groupID, groupName, newMemberID string, notifyUserIDs []string) (int, error)
func (s *Service) RecordInviteAccepted(ctx context.Context, groupID, groupName, newMemberID, hostUserID string) (int, error)
func (s *Service) RecordGroupCompleted(ctx context.Context, groupID, groupName string, memberIDs []string) (int, error)
```

Pola tiap method:
1. Resolve `groupEnabled` via `preferencesOrDefaults` — bila false, return nil (skip total, no row).
2. Resolve `localDate` per-member via `localDateFor` (TZ member — keputusan #4).
3. Render message via `RenderGroup*` (di copy.go).
4. `s.items.Create(...)` dengan `DedupKey` per-event, `PushStatus: PushPending`.
5. Return count created (untuk broadcast).

### 9.4 Dedup keys

| Kind | DedupKey | Catatan |
|------|----------|---------|
| `group_turn_today` | `group_turn:{groupID}:{userID}:{localDate}` | Per member per hari. |
| `group_relay_opened` | `group_relay_opened:{groupID}:{userID}:{localDate}` | Per member per hari (tanpa slot). Batch N porsi = satu notif; batch berbeda di hari lain diumumkan lagi. `localDate` per-member (TZ member). |
| `group_member_joined` | `group_member_joined:{groupID}:{newMemberID}:{recipientUserID}` | Per recipient per join event. |
| `group_invite_accepted` | `group_invite_accepted:{groupID}:{newMemberID}:{hostUserID}` | Per host per accept event (accept sebelum grup mulai). |
| `group_completed` | `group_completed:{groupID}:{userID}` | Per member, once. |

### 9.5 Payload

```json
{
  "category": "kelompok",
  "kind": "group_turn_today",
  "groupId": "<uuid>",
  "groupName": "<nama grup>"
}
```

`SourceID` = group ID (nullable UUID, sesuai constraint `ck_notification_items_source` yang sudah di-relax).

---

## 10. Trigger Points

### 10.1 Giliran hari ini (`group_turn_today`) — group job

Logika (di group job, pattern hikmah — keputusan #2):
1. Setiap tick (default 5 menit), scan group aktif (`status = 'active'`, `is_started = true`).
2. Untuk setiap group, cari `relay_slots` yang `scheduled_date == hari ini` **di TZ host** dan `status IN ('scheduled', 'taken')`.
3. Untuk setiap slot, cari `holder_user_id` (member yang memegang porsi).
4. Panggil `notifier.RecordGroupTurn(ctx, userID, groupID, groupName, dayNumber)`.
5. Row ditulis dengan `localDate` = hari ini di **TZ member** (bukan TZ host).
6. Flusher notification job yang sudah ada akan mengirimkan mengikuti quiet-hours & kuota kelompok (10/hari).

**Dua zona waktu dalam satu pass — jangan tertukar.** Langkah 2 memilih porsi **berdasarkan tanggal host**: porsi terjadwal "hari ini" menurut grup. Langkah 5 menstempel barisnya **berdasarkan tanggal member**, karena dedup key, batas atas push, dan quiet hours semuanya per-member (keputusan #4). Keduanya berbeda dan sengaja: mengubah langkah 2 ke TZ member akan membuat anggota yang tanggalnya bergeser melihat slot hari yang berbeda, sedangkan mengubah langkah 5 ke TZ host akan membuat dua anggota di zona berbeda berbagi satu tanggal dan saling menekan batas push. Group job memuat TZ host dari record grup; TZ member diselesaikan di dalam domain notifikasi lewat `localDateFor`.

### 10.2 Porsi dibuka untuk relay (`group_relay_opened`)

**Dua jalur pemicu — keduanya memakai `RecordRelayOpened` yang sama; dedup key (§9.4) mencegah dobel.**

**(a) Job harian — porsi lewat tenggat:**
1. Job scan slot yang `scheduled_date < hari ini` (TZ host) dan `status NOT IN ('done')`.
2. Ambil semua `memberIDs` group.
3. Panggil `notifier.RecordRelayOpened(ctx, groupID, groupName, len(slots), memberIDs)` — **sekali** dengan jumlah porsi, bukan sekali per slot.
4. Dedup key (per member per hari, §9.4) mencegah dobel-notif untuk batch yang sama.

**(b) Inline — porsi dibuka karena anggota keluar:**
`internal/group/usecase/notify.go::notifyRelayOpened`, dipanggil dari `Leave` (setelah `OpenSlotsByAssignee`), best-effort dalam goroutine sehingga tak menahan perubahan keanggotaan.

- Job (a) **tidak bisa** melihat porsi ini: porsi dibuka `Leave` berstatus `scheduled` dengan `scheduled_date >= hari ini`, sedangkan scan job hanya `scheduled_date < hari ini`. Tanpa jalur inline, porsi masa depan yang ditinggal anggota keluar terbuka **diam-diam**.
- Hanya porsi yang **BARU** terbuka yang dihitung: usecase mengambil jumlah porsi terbuka (`CountOpen`) **sebelum vs sesudah** `OpenSlotsByAssignee`; selisihnya = jumlah yang baru terbuka. Karena `OpenSlotsByAssignee` hanya membuka (monoton), selisih count sudah cukup dan tak perlu menarik daftar ID.
- **Satu notif per anggota ("N porsi terbuka"), bukan satu per porsi.** Bila 31 porsi terbuka sekaligus, tiap anggota menerima **satu** notif dengan count 31, bukan 31 notif identik.
- **`RegenerateRelay` tidak memicu notif ini:** regenerate mengganti porsi future dengan grid baru yang seluruhnya `open_for_relay=false` (`assignFutureVerses`), jadi ia tak pernah membuka porsi baru.
- Penerima = seluruh anggota aktif (`ListActiveUserIDs`), tidak termasuk anggota yang keluar.

### 10.3 Anggota baru bergabung (`group_member_joined`) & undangan diterima (`group_invite_accepted`) — inline

Ada **dua** notifikasi terkait masuknya anggota, dibedakan oleh **kapan** anggota masuk. Aturan yang sama berlaku untuk **kedua pintu masuk** — menerima undangan (`AcceptInvitation`) **dan** join via kode (`Join`):

- grup **BELUM mulai** (`!record.IsStarted`) → `group_invite_accepted` (host saja);
- grup **SUDAH berjalan** (`record.IsStarted`) → `group_member_joined` (host + anggota lain).

**(a) `group_member_joined` — grup SUDAH berjalan.**
Di `internal/group/usecase/` (file join/membership/invitations), setelah commit:

```go
if s.notifier != nil {
    // notify host + other members
    go func() {
        _ = s.notifier.RecordMemberJoined(ctx, groupID, groupName, newMemberID, notifyUserIDs)
    }()
}
```

Best-effort, never blocks join (sama seperti achievement recorder untuk khatam).

`notifyUserIDs` = host + semua anggota aktif lain (bukan `newMemberID`).

**(b) `group_invite_accepted` — grup BELUM mulai (host saja).**
Dipicu dari `internal/group/usecase/invitations.go::AcceptInvitation` **dan** `internal/group/usecase/invite.go::Join` hanya ketika `!record.IsStarted`:

```go
if record.IsStarted {
    s.notifyMemberJoined(ctx, record, userID)   // (a) host + anggota lain
} else {
    s.notifyInviteAccepted(ctx, record, userID) // (b) host saja
}
```

**Kenapa dipisah:** saat grup belum dimulai **belum ada porsi**, sehingga body
`group_member_joined` ("porsi bacaan kelompokmu sudah diperbarui — cek porsi
terbarumu") **tidak benar** — tidak ada yang diperbarui. Selain itu, roster
sebelum hari pertama hanya perlu diketahui **host** yang menunggu konfirmasi,
bukan seluruh anggota. Jadi `group_invite_accepted`:
- penerima = **host saja** (`record.HostUserID`); bila `newMemberID == hostUserID` (host re-join) tidak ada notif sama sekali;
- judul = `"Undanganmu diterima"` (tetap, tanpa nama grup);
- body = `"Seseorang bergabung ke {groupName}. Kelompokmu bertambah satu anggota — saat waktunya tiba, perjalanan akan dibagi bersama."` (bicara soal kelompok bertambah, bukan porsi; "seseorang bergabung" netral karena pintunya adalah kode undangan, yang bisa berupa undangan personal maupun tautan yang dibagikan);
- kind & dedup key tersendiri, sehingga app/analitik bisa membedakannya dari join biasa.

**Push langsung (pengecualian tunggal).** Berbeda dari semua notifikasi kelompok lain, `group_invite_accepted` **tidak menunggu notification job**: begitu baris ditulis, `RecordInviteAccepted` (`internal/notification/usecase/group.go`) memanggil `deliverImmediate`, yang mengirim push FCM ke perangkat host pada panggilan yang sama — tanpa jam tenang, tanpa kuota kelompok. Host sedang menunggu taker pertama, jadi jeda flush 60 detik terasa seperti undangan yang rusak. `groupEnabled=false` tetap dihormati (tidak ada baris & push). Status push diselesaikan saat itu juga (`sent` / `skipped` / `failed`; tidak pernah `pending`) supaya job tidak mengirim ulang — gagal berarti gagal, tapi barisnya tetap ada di list.

Begitu grup sudah berjalan, baik accept maupun join kembali memakai `group_member_joined` (a) — karena kini porsi memang dibagi ulang, jadi wordingnya kembali benar.

### 10.4 Kelompok selesai (`group_completed`) — inline

**Prasyarat (E0): penandaan selesai — SUDAH DIKERJAKAN.**

Titik "selesai" kini ada. `collectiveProgressPercent` tetap nilai turunan yang dihitung saat response dibangun, tetapi transisi keadaan yang dulu hilang sudah ditambahkan:

- `internal/group/usecase/session.go` — setelah `relaySlots.MarkDone` melaporkan porsi **baru saja** tuntas (`ok == true`), grup dipanggil `s.groups.CompleteIfFinished(ctx, groupID)`. Penjaga `ok == true` penting: tanpa itu, tiap sesi berikutnya pada grup yang sudah selesai akan mencoba memicunya lagi.
- `CompleteIfFinished` (`internal/group/repository/group_repository.go`) menjalankan `CompleteKhatamGroupIfFinished` (`:execrows`) dan mengembalikan `bool` = "transisi benar-benar terjadi sekarang" (`rows > 0`). Query-nya sekali jalan secara alami: `WHERE status = 'active' AND EXISTS (satu porsi) AND NOT EXISTS (porsi <> 'done')`. Dua sesi bersamaan hanya menghasilkan satu transisi.
- Syarat `EXISTS (satu porsi)` mencegah grup yang belum pernah di-start (nol porsi) ikut ditandai selesai — jebakan `NOT EXISTS` yang kosong.
- Nilai `justCompleted` saat ini dipakai untuk **log** (`s.logger.InfoContext`); trigger notifikasi `group_completed` di bawah akan menempel tepat di titik itu.

E0 adalah perubahan pada domain grup, bukan domain notifikasi.

Setelah E0 ada, trigger `group_completed`:

```go
// Dipanggil hanya pada transisi menuju selesai (lihat E0), bukan setiap kali
// persen bernilai 100.
if s.notifier != nil && justCompleted {
    go func() {
        _ = s.notifier.RecordGroupCompleted(ctx, groupID, groupName, allMemberIDs)
    }()
}
```

Best-effort, never blocks completion transaction.

---

## 11. Group Job (Scheduler Terpisah)

### 11.1 `internal/group/job/job.go` (file baru, package baru)

Mengikuti pola `internal/notification/job/job.go`:

```go
type Job struct {
    notifier    GroupNotifier
    groups      repository.GroupRepository
    members     repository.MemberRepository
    relaySlots  repository.RelaySlotRepository
    cache       redispkg.Store
    logger      *slog.Logger
    clock       func() time.Time
    opts        Options
}

type Options struct {
    FlushInterval       time.Duration  // default 5 menit
    TurnScanBatchSize   int            // default 100
    RelayScanBatchSize  int            // default 50
}

func DefaultOptions() Options {
    return Options{
        FlushInterval:      5 * time.Minute,
        TurnScanBatchSize:   100,
        RelayScanBatchSize:  50,
    }
}
```

### 11.2 `RunOnce(ctx, now)` — dua pass

1. **Turn-today scan:** cari slot yang giliran hari ini, panggil `RecordGroupTurn` per holder.
2. **Relay-opened scan:** cari slot yang lewat tenggat & belum done, panggil `RecordRelayOpened`.

### 11.3 Lock Redis

```go
func (j *Job) acquireLock(ctx context.Context, name string, window time.Duration, now time.Time) bool
```

Pola sama dengan notification job, key `group:notification:{name}:{bucket}`. Lock terpisah dari notification job (tidak saling block).

### 11.4 Registrasi di container

Job tidak diluncurkan dengan `go job.Run(ctx)` mentah. Proses api memakai `jobGroup` supaya shutdown menunggu job berhenti dengan batas waktu (`cmd/api/run.go:66-98`): `launchJobs` memanggil `group.start(ctx, job.Run)` untuk tiap job yang aktif, dan `waitForJobs` menunggu mereka, tetapi tidak selamanya — job yang menggantung di satu panggilan jaringan tidak boleh menahan seluruh proses.

Karena itu penambahan group job mengikuti tiga titik yang sama dengan `ReminderJob`/`NotificationJob`, bukan satu baris `go`:

1. `internal/container/jobs.go` (`buildJobs`): tambah `groupFn func(*groupjob.Job)`, bangun job dari `svc.group`, repo grup, `redis`, `logger`, dan `groupjob.DefaultOptions()`.
2. `internal/container/services.go`: expose accessor `GroupJob()` dan flag `GroupJobEnabled` (pola sama dengan `ReminderJob()`/`NotificationJob()`).
3. `cmd/api/run.go` (`launchJobs`): `if app.GroupJobEnabled { group.start(ctx, app.GroupJob().Run) }`.

```go
// internal/container/jobs.go
groupFn: func() *groupjob.Job {
    return groupjob.New(
        adapter.NewNotificationGroup(svc.notification),
        svc.groupRepo, svc.groupMemberRepo, svc.groupRelaySlotRepo,
        redis, logger, groupjob.DefaultOptions(),
    )
},
```

Clock tetap disuntik lewat `WithClock(clock)` seperti job lain, sehingga test dapat mematok waktu, dan gerbang pembukaan job cukup lewat flag `GroupJobEnabled`.

---

## 12. Container Wiring

`internal/container/services.go`:

```go
// Setelah notificationService dibangun, sebelum return:
groupService.WithGroupNotifier(adapter.NewNotificationGroup(notificationService))
```

Selain notifier, group job (§11.4) butuh tiga titik wiring yang sama dengan job lain: `buildJobs` di `internal/container/jobs.go`, accessor `GroupJob()` + flag `GroupJobEnabled` di `internal/container/services.go`, dan cabang `if app.GroupJobEnabled` di `launchJobs` (`cmd/api/run.go`). Lihat §11.4.

`groupService` juga perlu menyimpan `notifier` dengan setter `WithGroupNotifier`, sama seperti `WithAnalyticsCache`/`WithSessionRollup` yang sudah ada, sehingga job dan trigger inline memakai seam yang sama.

---

## 13. Tests (TDD)

Mengikuti `backend-roadmap.md` §17 Definition of Done.

### 13.1 Copy lint test (`copy_test.go`)

Group copy lolos `ForbiddenTerms`. Termasuk sample dengan nama grup dummy.

### 13.2 Emission tests (`internal/notification/usecase/group_test.go`)

- `RecordGroupTurn` dengan `groupEnabled=true` → row dibuat, `push_status=pending`, `category=kelompok`, `source_id=groupID`.
- `RecordGroupTurn` dengan `groupEnabled=false` → **tidak ada row** (skip total).
- `RecordGroupTurn` dobel (same dedup key) → hanya 1 row.
- `RecordRelayOpened` → 1 row per member, dedup per-member.
- `RecordRelayOpened` dengan salah satu member `groupEnabled=false` → member tersebut tidak dapat row, yang lain dapat.
- `RecordMemberJoined` → 1 row per recipient, dedup per-recipient.
- `RecordGroupCompleted` → 1 row per member, dedup per-member.
- Semua row: `Category=kelompok`, `SourceID=groupID`, payload benar.
- `localDate` per-member di TZ member masing-masing.

### 13.3 Preferences tests (`preferences_test.go`)

- `GetPreferences` default → `GroupEnabled=true`.
- `UpdatePreferences` dengan `GroupEnabled=false` → tersimpan.
- `UpdatePreferences` tanpa `GroupEnabled` → tidak mengubah field lain.

### 13.4 Privacy/zero-ranking test (DoD `BR-GROUP-3`)

- Body `group_relay_opened` tidak menyebut nama anggota manapun.
- Body `group_completed` tidak menyebut peringkat/perbandingan.
- Walk semua group copy terhadap `ForbiddenTerms`.

### 13.5 Handler test

`GET/PATCH /notifications/preferences` memuat `groupEnabled`.

### 13.6 Group job test (`internal/group/job/job_test.go`)

- Turn-today scan menulis row untuk holder yang giliran hari ini.
- Relay-opened scan menulis broadcast untuk slot lewat tenggat.
- Lock Redis mencegah dobel-tick.
- `groupEnabled=false` member → skip.

### 13.7 Integration test (jika testcontainers sudah ada)

End-to-end: group join → host + members terima notifikasi.

---

## 14. Urutan Eksekusi

```
A1 migration → A2 queries → A3 sqlc → A4/A5 entity
    ↓                                          ↗ (paralel)
B1 copy + B2 AllCopy + B3 lint test          C1/C2/C3 preferences
    ↓
D1 port + D2 WithNotifier + D3 adapter + D4 usecase methods
    ↓
H1/H2/H3/H4/H5 tests (TDD — boleh paralel dengan D)
    ↓
E0 penandaan GroupStatusCompleted + transisi sekali jalan (§10.4)  ← SELESAI
    ↓
E1/E2/E3 trigger points
    ↓
E4 trigger group_completed (E0 sudah siap — tinggal menempel pada justCompleted)
    ↓
F1/F2 group job
    ↓
H6 group job test
    ↓
G1 wiring: WithGroupNotifier + GroupJob/GroupJobEnabled + launchJobs (§11.4, §12)
    ↓
H7 integration test (jika testcontainers ready)
```

**Yang bisa paralel:** B (copy) dan C (preferences) independen, boleh jalan bersama. D butuh A+B. E1-E3 butuh D. E4 butuh E0 (sudah selesai). F butuh D+E. H tests boleh paralel dengan D (TDD).

**Yang blocking:** A1 (migration) blocking semua. B3 (lint) blocking merge. H4 (zero-ranking) blocking merge.

**E0 (SELESAI):** transisi keadaan baru pada domain grup (dari `active` ke `completed`) beserta penanda "baru saja selesai" sudah terpasang. `CompleteIfFinished` mengembalikan `bool` transisi, `session.go` memanggilnya setelah porsi terakhir tuntas, dan `justCompleted` siap menjadi titik sambung trigger `group_completed`. Lihat §10.4.

---

## 15. Out of Scope

- **Mode Khatam Bersama** (Stage 3) — notifikasi `daily-progress` dan `group-completed-together` (spec §11, ditunda).
- **Ramadan mode** — notifikasi terkait Ramadan.
- **Share cards** (Fase B) — notifikasi terkait share.
- **Mobile UI** — dokumen ini backend saja (mobile sudah siap, tapi implementasi UI bukan scope dokumen ini).
- **Real Play/Apple IAP** — tidak relevan untuk group notifikasi.
