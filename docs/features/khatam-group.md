# Spesifikasi Fitur: Khatam Bareng (Group Khatam) — Model Estafet

**Status Dokumen:** Otoritatif dan **satu-satunya dokumen kebutuhan** untuk fitur Khatam Bareng. Menggantikan seluruh deskripsi Group Khatam yang lebih lama di `subscription-feature-spec.md` §4.4, `backend-roadmap.md` §12.1, dan `docs/core/group-khatam-spec.md` (berkas lama, sudah dihapus — digantikan dokumen ini).
**Model:** **Estafet mushaf** — seluruh Al-Qur'an dibagi rata ke seluruh anggota, dibaca bergiliran mengikuti satuan **hari → slot waktu → porsi ayat**.
**Acuan Aturan Mengikat:** `docs/core/business-rules.md` §5.5 (`BR-GROUP-1` … `BR-GROUP-11`) — teks aturan bisnis tinggal di register tunggal itu, tidak disalin di sini. Aturan inti lintas fitur: `docs/core/business-rules.md` §2 (`BR-CORE-1` … `BR-CORE-9`).

**Rujukan Kontrak & Aturan:**
- `docs/core/api-contract.md` — daftar path endpoint & error register (ringkasan); wire shape lengkap ada di §6 dokumen ini
- `docs/core/backend-requirements.md` — engineering rules & Clean Architecture
- `docs/core/subscription-feature-spec.md` — matriks Free vs Pro
- `docs/core/backend-roadmap.md` — urutan eksekusi teknis (ringkasan; dokumen ini yang otoritatif untuk detail fitur)

---

## 1. Ringkasan & Tujuan

Khatam Bareng memungkinkan sekelompok pengguna **menuntaskan satu mushaf bersama-sama lebih cepat** daripada satu orang: seluruh Al-Qur'an (6.236 ayat / 604 halaman) dibagi rata ke semua anggota, lalu dibaca bergiliran menurut jadwal **hari → slot waktu → porsi ayat** yang di-generate otomatis oleh sistem.

**Tujuan produk:**
- Menambah lapisan alasan sosial untuk bertahan (retensi kelompok > retensi individu).
- Membuka pertumbuhan lewat undangan.
- **Tanpa** menimbulkan rasa diawasi: kerahasiaan sebagai bawaan, tanpa peringkat, tanpa menyoroti anggota yang tertinggal.

**Non-tujuan (v1):**
- Tidak ada leaderboard / ranking / perbandingan kecepatan antar anggota (`BR-GROUP-3`).
- Tidak ada push notification khusus grup di v1 (konsisten dengan Weekly Recap v1).
- Tidak mengubah, menjeda, atau membatalkan KhatamPlan pribadi anggota (`BR-GROUP-4`, `BR-GROUP-8`).

---

## 2. Keputusan Desain Final (hasil klarifikasi)

| # | Aspek | Keputusan |
|---|---|---|
| 1 | Satuan giliran | Estafet: seluruh mushaf dibagi rata, unit pembagian = **ayat** |
| 2 | Pembagian | Rata per ayat (`TotalVerses = 6236`), porsi dinyatakan sebagai rentang ayat `surah:ayah → surah:ayah` |
| 3 | Durasi grup | `targetDate` ditentukan host; jumlah hari = selisih hari hari-ini → `targetDate` |
| 4 | Pembagian waktu | **Hari → slot waktu (jam) → porsi ayat**. Jika anggota > hari, hari itu dipecah jadi beberapa slot jam (mis. 05:00–07:00 User A, 07:00–09:00 User B) |
| 5 | Slot jam | **Hanya penanda/label**, bukan pengikat. Anggota boleh membaca kapan saja pada hari gilirannya |
| 6 | Zona waktu | **TZ host** menjadi acuan seluruh grup (hari & slot jam) |
| 7 | Kepemilikan porsi | Porsi terikat ke **orang + hari giliran**. Porsi = milik anggota sampai tenggatnya lewat |
| 8 | Bolos & relay | Tenggat = akhir hari giliran / akhir slot jam. Setelah lewat, porsi **dibuka bebas** — siapa pun anggota boleh ambil alih |
| 9 | Sumber "selesai" | **Hanya dari sesi baca app yang tervalidasi** (kemajuan pribadi sah), sesuai `BR-GROUP-11` & `BR-CORE-5`. Klaim manual tidak dihitung sebagai kemajuan sah |
| 10 | Baca Quran fisik | Diakomodasi dengan cara **mencatat sesi di app** setelah selesai (pola sama seperti KhatamPlan pribadi via `POST /schedules/:id/complete`); jadi tetap tervalidasi |
| 11 | Host | **Free**: kelola 1 grup, maks **5 anggota**. **Pro**: maks **50 anggota**, boleh kelola beberapa grup (`BR-GROUP-7`) |
| 12 | Join | Selalu **gratis, tanpa batas** untuk semua tier (`BR-GROUP-6`) |
| 13 | Anggota baru di tengah jalan | Mengikuti **bagian tersisa**; bagian yang belum tersentuh **dihitung ulang** (`BR-GROUP-10`) |
| 14 | Visibilitas kemajuan | Anggota **harus memberi consent** sebelum kemajuannya terlihat (`BR-GROUP-1`) |
| 15 | Grup idle | Diarsipkan otomatis setelah **90 hari tanpa kegiatan**, dapat dipulihkan, tidak pernah dihapus (`BR-GROUP-9`) |
| 16 | Kapasitas | Atomik `FOR UPDATE` saat join untuk mencegah race (`GROUP_MEMBER_LIMIT_EXCEEDED`) |

---

## 3. Model Estafet — Algoritma Pembagian

### 3.1 Definisi

- `T = 6236` — total ayat (`pkg/quran.TotalVerses`).
- `N` — jumlah anggota grup (termasuk host).
- `D` — jumlah hari = `date(targetDate) − date(startDate) + 1` (TZ host).
- `startDate` = tanggal grup dibuat (hari ke-1).

### 3.2 Aturan pembagian

1. **Total slot = N** (satu porsi per anggota).
2. Porsi dihitung dari pembagian rata ayat: setiap anggota mendapat `T / N` ayat (pembulatan berurutan, sisa ayat dibagikan ke porsi-porsi terakhir agar total tepat `T`).
3. Porsi ke-`i` dinyatakan sebagai rentang **global verse index** `[lo_i, hi_i]`, lalu dikonversi ke `surah:ayah` awal & akhir memakai invers `pkg/quran.GlobalVerseIndex`.
4. **Penempatan slot:**
   - Jika `N ≤ D`: satu porsi per hari. Porsi ke-`i` → hari ke-`i`.
   - Jika `N > D`: porsi disebar merata ke `D` hari, sehingga tiap hari memuat `ceil(N/D)` porsi. Jika dalam satu hari ada lebih dari satu porsi, hari itu dipecah menjadi slot jam berurutan dalam jendela **05:00–23:00** (TZ host), lebar slot = `18 jam / jumlah porsi hari itu`. Contoh: 50 anggota & 30 hari → ±2 porsi/hari → 2 slot @ 9 jam per hari.
   - **Slot jam murni label**; tenggat tetap akhir hari giliran (lihat §3.3).

### 3.3 Tenggat & Relay

- Tenggat sebuah porsi = **23:59:59 pada hari giliran (TZ host)** — berlaku baik mode harian maupun mode slot jam (tidak ada kelonggaran).
- Setelah tenggat lewat → porsi `open_for_relay = true`.
- Porsi yang `open_for_relay` dapat diklaim ulang oleh anggota mana pun lewat aksi "ambil alih"; satu porsi aktif tidak bisa diklaim dua kali (lihat UNIQUE index §8).

### 3.4 Rekalkulasi saat komposisi berubah (`BR-GROUP-10`)

- **Anggota baru bergabung:** sistem menghitung ulang pembagian **hanya untuk ayat yang belum tersentuh** (`status != completed`). Porsi yang sudah selesai tidak pernah diubah (`BR-CORE-2`, `BR-CORE-3`).
- **Anggota keluar:** porsi milik anggota keluar yang belum selesai **dibuka** (`open_for_relay = true`) dan bila perlu dibagi ulang ke sisa anggota. Porsi yang sudah selesai tetap tercatat sebagai kontribusi orang tersebut (riwayat tidak dihapus).
- **Perubahan `targetDate`:** hanya menyentuh hari ini ke depan (mengikuti semangat `BR-CORE-3`); jadwal lampau tidak diubah.

### 3.5 Contoh (sesuai ilustrasi pengguna)

Grup 50 anggota, `targetDate` = 30 hari kemudian:

```
Hari 1  ⏤ 05:00–07:00  User A : Al-Fatihah 1 → Al-Baqarah 20
          07:00–09:00  User B : Al-Baqarah 21 → ...
Hari 2  ⏤ 05:00–07:00  User C : ...
          ...
Hari 30 ⏤ ...          ...    : An-Nas 6  (khatam)
```

- Setiap porsi adalah rentang ayat utuh, tanpa memotong tengah ayat.
- Label jam hanya estimasi agar giliran teratur; User A tetap boleh membaca kapan saja di Hari 1.
- Jika User A tidak selesai sampai 23:59 Hari 1 → porsinya dibuka, anggota lain boleh ambil alih.

---

## 4. Model Hak Akses & Paket

| Peran | Free | Qurafy Pro | Penegakan |
|---|---|---|---|
| **Host (buat & kelola grup)** | Boleh, **1 grup**, maks **5 anggota** | Boleh, **beberapa grup**, maks **50 anggota** | `BR-GROUP-7`; cek kuota host via entitlement |
| **Join sebagai anggota** | Gratis, tanpa batas grup | Gratis, tanpa batas grup | `BR-GROUP-6`; atomik cap sesuai kapasitas grup |
| **Lihat kemajuan kolektif** | Ya (setelah consent) | Ya (setelah consent) | `BR-GROUP-1` |
| **Lihat kemajuan anggota lain** | Hanya bila anggota itu consent | Hanya bila anggota itu consent | `BR-GROUP-1` |

> **Catatan perubahan dari dokumen lama:** dokumen sebelumnya (`subscription-feature-spec.md` §2 & §4.4, roadmap lama) menyatakan *host wajib Pro tanpa kecuali*. Sesuai `BR-GROUP-7` yang otoritatif, **Free kini boleh menjadi host** dengan batas kecil (1 grup, ≤5 anggota).

**Feature key terkait:** `group_khatam_host` (sudah ada di `internal/subscription/entity/subscription.go`). Feature key ini sekarang bermakna **"memperluas host ke Pro"** (≤50 + multi-grup), bukan lagi gerbang mutlak host.

---

## 5. Prinsip Privasi & Zero-Ranking

Mengikat (`BR-GROUP-1`, `BR-GROUP-3`, `BR-GROUP-5`, `MR-21`):

1. **Consent dulu.** Kemajuan seorang anggota **tidak terlihat** anggota lain sebelum ia menyetujui (default: tersembunyi). Snapshot grup menampilkan anggota tanpa consent sebagai "tersembunyi/anonim".
2. **Yang boleh tampil:** persentase kemajuan kolektif, jumlah ayat tersisa, hitungan hari menuju `targetDate`, status porsi (`belum / giliran hari ini / selesai / dibuka untuk relay`), dan **"bila consent diberikan"** status orang tersebut.
3. **Dilarang keras:** leaderboard, daftar anggota paling lambat, perbandingan kecepatan antaranggota, notifikasi yang menyoroti anggota tertinggal.
4. **Konten pribadi tidak dibagikan** — catatan tadabbur, refleksi, pause reason tidak pernah muncul di tampilan grup (`BR-GROUP-5`).
5. **Anggota baru melihat bagian tersisa**, bukan bagian yang sudah selesai (`BR-GROUP-10`).

**Bukti wajib (DoD):** unit test yang membuktikan API grup tidak membocorkan teks refleksi/catatan, dan tidak ada query yang menghasilkan urutan/peringkat anggota (`BR-GROUP-3`).

---

## 6. Kontrak API (Wire Shape Lengkap)

Prefix: `/api/v1/tracker/khatam/groups`. Semua endpoint butuh Auth (Security Headers + Bearer Token). Wire shape di bagian ini **otoritatif**; `docs/core/api-contract.md` §9 hanya memuat daftar path ringkas.

| Method | Path | Deskripsi | Gating |
|---|---|---|---|
| `POST` | `/groups` | Buat grup (host otomatis anggota ke-1) | Free ≤1 grup & ≤5 anggota; Pro ≤50 & multi-grup |
| `GET` | `/groups` | List grup yang diikuti | — |
| `GET` | `/groups/:groupId` | Detail + kemajuan kolektif | Hanya anggota grup |
| `POST` | `/groups/:groupId/invitations` | Generate token undangan | Host grup |
| `POST` | `/groups/join` | Bergabung via token | Gratis semua tier; atomik cap |
| `POST` | `/groups/:groupId/leave` | Keluar grup | Anggota |
| `GET` | `/groups/:groupId/assignments` | Papan giliran (status porsi + slot) | Anggota; tanpa identitas tanpa consent |
| `POST` | `/groups/:groupId/assignments/:assignmentId/relay` | Ambil alih porsi yang dibuka | Anggota; porsi harus `open_for_relay` |
| `POST` | `/groups/:groupId/visibility` | Beri/cabut consent visibilitas kemajuan pribadi | Anggota (diri sendiri) |

### 6.1 `POST /groups` — Buat Grup

**Request:**
```json
{
  "name": "Khatam Keluarga",
  "targetDate": "2026-12-31",
  "timezone": "Asia/Jakarta"
}
```

**Response 201:**
```json
{
  "id": "grp-001",
  "name": "Khatam Keluarga",
  "hostUserId": "usr-host-001",
  "hostTimezone": "Asia/Jakarta",
  "startDate": "2026-12-01",
  "targetDate": "2026-12-31",
  "status": "active",
  "memberCount": 1,
  "memberLimit": 5,
  "collectiveProgress": {
    "totalVerses": 6236,
    "versesCovered": 0,
    "percentComplete": 0.0,
    "daysRemaining": 30
  },
  "createdAt": "2026-12-01T08:00:00+07:00"
}
```

**Errors:** `422 GROUP_HOST_LIMIT_EXCEEDED` (host Free sudah punya 1 grup), `422 INVALID_REQUEST` (tanggal/zona waktu tidak sah).

### 6.2 `GET /groups` — List Grup yang Diikuti

**Response 200:**
```json
{
  "groups": [
    {
      "id": "grp-001",
      "name": "Khatam Keluarga",
      "role": "host",
      "status": "active",
      "targetDate": "2026-12-31",
      "memberCount": 5,
      "collectiveProgress": { "versesCovered": 1245, "percentComplete": 19.96 }
    },
    {
      "id": "grp-002",
      "name": "Majelis Subuh",
      "role": "member",
      "status": "archived",
      "targetDate": "2026-10-01",
      "memberCount": 8,
      "collectiveProgress": { "versesCovered": 6236, "percentComplete": 100.0 }
    }
  ]
}
```

### 6.3 `GET /groups/:groupId` — Detail + Kemajuan Kolektif

**Response 200:**
```json
{
  "id": "grp-001",
  "name": "Khatam Keluarga",
  "hostUserId": "usr-host-001",
  "hostTimezone": "Asia/Jakarta",
  "startDate": "2026-12-01",
  "targetDate": "2026-12-31",
  "status": "active",
  "collectiveProgress": {
    "totalVerses": 6236,
    "versesCovered": 1245,
    "versesRemaining": 4991,
    "percentComplete": 19.96,
    "daysRemaining": 24
  },
  "members": [
    {
      "userId": "usr-host-001",
      "role": "host",
      "visibility": "visible",
      "progress": { "versesCovered": 300, "percentComplete": 4.81 },
      "joinedAt": "2026-12-01T08:00:00+07:00"
    },
    {
      "userId": "usr-member-002",
      "role": "member",
      "visibility": "hidden",
      "progress": null,
      "joinedAt": "2026-12-02T09:00:00+07:00"
    }
  ]
}
```

> **Aturan privasi penting:** anggota dengan `visibility: "hidden"` **wajib** mengembalikan `progress: null` (bukan 0 atau angka). Anggota baru memakai `progress` untuk bagian tersisa saja.

**Errors:** `404 GROUP_NOT_FOUND`, `403 GROUP_MEMBERSHIP_REQUIRED`, `409 GROUP_ARCHIVED`.

### 6.4 `POST /groups/:groupId/invitations` — Generate Token Undangan

**Request:** (tanpa body; host dari token auth)

**Response 201:**
```json
{
  "invitationId": "inv-001",
  "token": "3vJ9kZ2pQx8sLmN4rT6wY1bC5dF7gH0jK2mP4qR6tV8",
  "expiresAt": "2026-12-08T08:00:00+07:00",
  "inviteUrl": "https://qurafy.app/join/3vJ9kZ2pQx8sLmN4rT6wY1bC5dF7gH0jK2mP4qR6tV8"
}
```

> Token **hanya ditampilkan sekali** di response ini; server menyimpan hanya `token_hash`. Token = 32 byte acak URL-safe (43 karakter base64url), TTL 7 hari.

**Errors:** `404 GROUP_NOT_FOUND`, `403 GROUP_MEMBERSHIP_REQUIRED` (bukan host), `409 GROUP_ARCHIVED`.

### 6.5 `POST /groups/join` — Bergabung via Token

**Request:**
```json
{
  "token": "3vJ9kZ2pQx8sLmN4rT6wY1bC5dF7gH0jK2mP4qR6tV8"
}
```

**Response 200:**
```json
{
  "groupId": "grp-001",
  "role": "member",
  "memberCount": 3,
  "memberLimit": 5,
  "joinedAt": "2026-12-03T10:00:00+07:00"
}
```

**Errors:** `404 GROUP_INVITATION_INVALID`, `410 GROUP_INVITATION_EXPIRED`, `422 GROUP_MEMBER_LIMIT_EXCEEDED` (grup penuh), `409 GROUP_ARCHIVED`.

> **Atomik:** pengecekan cap dan insert keanggotaan dalam satu transaksi dengan `SELECT ... FOR UPDATE` pada baris `khatam_groups`. Anggota ke-(cap+1) ditolak `GROUP_MEMBER_LIMIT_EXCEEDED`.

### 6.6 `POST /groups/:groupId/leave` — Keluar Grup

**Request:** (tanpa body)

**Response 200:**
```json
{
  "groupId": "grp-001",
  "leftAt": "2026-12-05T11:00:00+07:00",
  "assignmentsReleased": 2
}
```

> `assignmentsReleased` = jumlah porsi belum selesai milik anggota yang kini `open_for_relay = true`. Riwayat porsi yang sudah selesai tetap tersimpan. Keluar **tidak menyentuh** KhatamPlan pribadi (`BR-GROUP-2`, `BR-GROUP-4`).

**Errors:** `404 GROUP_NOT_FOUND`, `403 GROUP_MEMBERSHIP_REQUIRED`.

> **Host keluar:** bila host keluar, kepemilikan grup dialihkan ke anggota tertua (`joined_at` paling awal). Bila grup tinggal 0 anggota, grup masuk `archived`.

### 6.7 `GET /groups/:groupId/assignments` — Papan Giliran

**Query (opsional):** `?from=YYYY-MM-DD&to=YYYY-MM-DD` (default: seluruh jadwal).

**Response 200:**
```json
{
  "groupId": "grp-001",
  "timezone": "Asia/Jakarta",
  "assignments": [
    {
      "id": "asg-001",
      "dayNumber": 1,
      "scheduledDate": "2026-12-01",
      "slotStart": "05:00",
      "slotEnd": "14:00",
      "range": {
        "startSurah": 1, "startAyah": 1,
        "endSurah": 2, "endAyah": 20
      },
      "status": "completed",
      "assignee": { "userId": "usr-host-001" },
      "openForRelay": false,
      "completedAt": "2026-12-01T06:30:00+07:00"
    },
    {
      "id": "asg-002",
      "dayNumber": 1,
      "scheduledDate": "2026-12-01",
      "slotStart": "14:00",
      "slotEnd": "23:00",
      "range": {
        "startSurah": 2, "startAyah": 21,
        "endSurah": 2, "endAyah": 141
      },
      "status": "missed",
      "assignee": { "userId": null },
      "openForRelay": true,
      "completedAt": null
    }
  ]
}
```

> **Aturan privasi:** `assignee` hanya memuat `userId`. Untuk porsi milik anggota yang **belum memberi consent**, `userId` diganti `null` pada tampilan anggota lain (pemanggil tetap melihat porsi miliknya sendiri). Field catatan/refleksi **tidak pernah** ada di response ini (`BR-GROUP-5`). Urutan `assignments` selalu menurut `dayNumber` + `slotStart`, **tidak pernah** diurutkan berdasarkan anggota (`BR-GROUP-3`).

**Errors:** `404 GROUP_NOT_FOUND`, `403 GROUP_MEMBERSHIP_REQUIRED`, `409 GROUP_ARCHIVED`.

### 6.8 `POST /groups/:groupId/assignments/:assignmentId/relay` — Ambil Alih Porsi

**Request:** (tanpa body; pemanggil dari token auth)

**Response 200:**
```json
{
  "assignmentId": "asg-002",
  "assignee": { "userId": "usr-member-003" },
  "openForRelay": false,
  "status": "in_progress",
  "claimedAt": "2026-12-02T07:15:00+07:00"
}
```

**Errors:** `404 GROUP_NOT_FOUND`, `404 GROUP_ASSIGNMENT_NOT_FOUND`, `403 GROUP_ASSIGNMENT_FORBIDDEN` (porsi belum dibuka untuk relay), `403 GROUP_MEMBERSHIP_REQUIRED`, `409 GROUP_ARCHIVED`.

> Satu porsi aktif tidak bisa diklaim dua kali (dijaga UNIQUE index §8).

### 6.9 `POST /groups/:groupId/visibility` — Consent Visibilitas

**Request:**
```json
{
  "progressVisible": true
}
```

**Response 200:**
```json
{
  "groupId": "grp-001",
  "progressVisible": true,
  "updatedAt": "2026-12-03T12:00:00+07:00"
}
```

> Hanya berlaku untuk **pemanggil sendiri** (tidak bisa mengubah consent anggota lain). Default: `false` (tersembunyi).

**Errors:** `404 GROUP_NOT_FOUND`, `403 GROUP_MEMBERSHIP_REQUIRED`, `409 GROUP_ARCHIVED`.

### 6.10 Sumber penyelesaian porsi (`BR-GROUP-11`)

Porsi ditandai `completed` **hanya** bila ada kemajuan pribadi yang sah:
- Anggota mencatat sesi baca di app untuk rentang ayat porsi-nya (pola sama dengan `POST /api/v1/tracker/khatam/schedules/:id/sessions` / `.../complete` pada KhatamPlan pribadi).
- Sistem mencocokkan rentang ayat sesi dengan rentang porsi → bila **seluruh porsi tercakup**, porsi `completed`.
- **Baca Quran fisik**: pengguna tetap mencatatnya sebagai sesi di app setelah selesai (mis. sesi manual dengan `startPosition`/`endPosition` porsi tsb). Ini menjaga `BR-GROUP-11` & `BR-CORE-5` (penyelesaian divalidasi sistem, bukan klaim tombol kosong).
- **Klaim manual murni (tombol "selesai" tanpa sesi) tidak dihitung sebagai kemajuan sah.**

---

## 7. Error Register

Sentinel yang **sudah ada** (`pkg/apperror/errors.go`):
- `GROUP_KHATAM_HOST_PRO_REQUIRED` (422) — **dipensiunkan** untuk fitur grup (tidak direferensikan runtime; boleh tetap ada demi kompatibilitas).
- `GROUP_MEMBER_LIMIT_EXCEEDED` (422)
- `GROUP_INVITATION_EXPIRED` (410)
- `GROUP_INVITATION_INVALID` (404)

Sentinel **baru yang perlu ditambahkan** (di `pkg/apperror/errors.go`):

```go
ErrGroupHostLimitExceeded        // 422 GROUP_HOST_LIMIT_EXCEEDED  — host melebihi kuota grup paketnya (Free: 1 grup)
ErrGroupAssignmentForbidden      // 403 GROUP_ASSIGNMENT_FORBIDDEN — mengambil porsi yang belum dibuka untuk relay
ErrGroupAssignmentNotFound       // 404 GROUP_ASSIGNMENT_NOT_FOUND
ErrGroupNotFound                 // 404 GROUP_NOT_FOUND
ErrGroupMembershipRequired       // 403 GROUP_MEMBERSHIP_REQUIRED — bukan anggota grup
ErrGroupArchived                 // 409 GROUP_ARCHIVED — grup terarsip, perlu dipulihkan dulu
```

> **Keputusan final (lihat §10 butir 1):** kasus host melebihi kuota **hanya** memakai `GROUP_HOST_LIMIT_EXCEEDED`. `GROUP_KHATAM_HOST_PRO_REQUIRED` tidak dipakai lagi untuk fitur grup, sehingga tidak ada ambiguitas kode ganda.

---

## 8. Skema Database (Target)

Nama tabel: `khatam_groups`, `group_members`, `group_assignments`, `group_invites`.

```sql
-- khatam_groups
CREATE TABLE khatam_groups (
    id             UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    host_user_id   UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    name           TEXT NOT NULL,
    host_timezone  TEXT NOT NULL,           -- IANA tz host, acuan hari & slot
    start_date     DATE NOT NULL,
    target_date    DATE NOT NULL,
    status         TEXT NOT NULL DEFAULT 'active'
                     CHECK (status IN ('active', 'completed', 'archived')),
    created_at     TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at     TIMESTAMPTZ NOT NULL DEFAULT now(),
    last_activity_at TIMESTAMPTZ NOT NULL DEFAULT now()  -- untuk arsip 90 hari (BR-GROUP-9)
);

-- group_members
CREATE TABLE group_members (
    id                  UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    group_id            UUID NOT NULL REFERENCES khatam_groups(id) ON DELETE CASCADE,
    user_id             UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    role                TEXT NOT NULL DEFAULT 'member' CHECK (role IN ('host', 'member')),
    progress_visible    BOOLEAN NOT NULL DEFAULT false,  -- consent (BR-GROUP-1)
    joined_at           TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (group_id, user_id)
);

-- group_assignments  (porsi estafet)
CREATE TABLE group_assignments (
    id             UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    group_id       UUID NOT NULL REFERENCES khatam_groups(id) ON DELETE CASCADE,
    assignee_id    UUID REFERENCES users(id) ON DELETE SET NULL, -- NULL saat dibuka untuk relay
    day_number     INT NOT NULL,
    scheduled_date DATE NOT NULL,
    slot_start     TIME,          -- label jam (opsional, bila N > D)
    slot_end       TIME,
    start_surah    INT NOT NULL,  start_ayah INT NOT NULL,
    end_surah      INT NOT NULL,  end_ayah   INT NOT NULL,
    status         TEXT NOT NULL DEFAULT 'pending'
                     CHECK (status IN ('pending', 'in_progress', 'completed', 'relayed', 'missed')),
    open_for_relay BOOLEAN NOT NULL DEFAULT false,
    completed_at   TIMESTAMPTZ,
    created_at     TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at     TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX idx_group_assignments_group_date ON group_assignments(group_id, scheduled_date);
-- Satu porsi aktif tidak boleh diklaim dua kali:
CREATE UNIQUE INDEX uq_group_assignments_active_claim
    ON group_assignments(group_id, day_number, slot_start)
    WHERE assignee_id IS NOT NULL;

-- group_invites
CREATE TABLE group_invites (
    id             UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    group_id       UUID NOT NULL REFERENCES khatam_groups(id) ON DELETE CASCADE,
    token_hash     TEXT NOT NULL UNIQUE,   -- hash dari token 32 byte URL-safe
    expires_at     TIMESTAMPTZ NOT NULL,   -- created_at + 7 hari
    is_revoked     BOOLEAN NOT NULL DEFAULT false,
    created_at     TIMESTAMPTZ NOT NULL DEFAULT now()
);
```

- **Token undangan:** 32 byte acak URL-safe (43 karakter base64url), TTL **7 hari**; hanya hash (`token_hash`) yang disimpan (§10 butir 4).

- **Nomor migration:** `0024` sudah terpakai (`0024_add_last_smart_recovery_at_to_khatam_plans.sql`). Grup memakai **`0025_khatam_groups.sql`** (atau nomor berikutnya yang bebas saat eksekusi).
- Group membership cap dicek & di-insert dalam **satu transaksi** dengan `SELECT ... FOR UPDATE` pada baris `khatam_groups` untuk mencegah race (anggota ke-(cap+1) ditolak `GROUP_MEMBER_LIMIT_EXCEEDED`).

---

## 9. Definition of Done

1. **Kontrak dibekukan:** wire shape lengkap §6 sudah final (dokumen ini) dan tercermin di `docs/core/api-contract.md` §9 (daftar path) + §10 (error register).
2. **Migration 0025** (Up/Down) tanpa mengedit migrasi lama; `goose up` bersih.
3. **sqlc generate** untuk query di `db/queries/`.
4. **Unit test** mencakup: pembagian rata ayat tepat `6236` & tidak memotong ayat; penempatan slot hari→jam; rekalkulasi anggota baru (`BR-GROUP-10`); relay porsi; consent visibilitas; race konkurensi cap (anggota ke-(cap+1) ditolak); **bukti tidak ada kebocoran konten pribadi**; **bukti tidak ada query peringkat** (`BR-GROUP-3`); job arsip 90 hari (`BR-GROUP-9`).
5. `make check` (format, vet, full test) hijau tanpa regresi.
6. Handoff payload ke tim mobile Flutter didokumentasikan sebelum staging.

---

## 10. Keputusan Final Parameter Teknis

Seluruh pertanyaan terbuka sudah diputuskan:

| # | Parameter | Keputusan |
|---|---|---|
| 1 | Error kuota host | **Satu kode**: `GROUP_HOST_LIMIT_EXCEEDED` (422). `GROUP_KHATAM_HOST_PRO_REQUIRED` dipensiunkan/tidak dipakai untuk kasus ini |
| 2 | Jendela slot jam | **05:00–23:00** (18 jam), dibagi rata ke jumlah porsi hari itu (TZ host). Di luar jendela tidak ada giliran |
| 3 | Tenggat relay | **Tepat akhir hari giliran** (23:59:59 TZ host). Langsung `open_for_relay = true`, tanpa kelonggaran |
| 4 | Token undangan | **32 byte acak URL-safe** (43 karakter base64url), **TTL 7 hari**, disimpan sebagai hash (`token_hash`) |
| 5 | Cache kuota host | Pakai **cache entitlement existing** `entitlement:user:<id>` (TTL 5–15 menit). Tanpa cache baru |
| 6 | Job arsip grup idle | **Worker baru `internal/group/job`** mengikuti pola `reminderjob`/`notificationjob`: ticker **harian**, di-start dari `cmd/api/main.go`. Murni housekeeping DB — tanpa push/notifikasi |

### 10.1 Catatan konsekuensi keputusan

- **Error:** karena hanya satu kode, tabel error §7 disederhanakan — hapus `ErrGroupKhatamHostProRequired` dari daftar error grup yang dipakai runtime (boleh tetap ada di `pkg/apperror` demi kompatibilitas, tapi tidak direferensikan). Pastikan `api-contract.md` & `subscription-feature-spec.md` §6 hanya menyebut `GROUP_HOST_LIMIT_EXCEEDED`.
- **Jendela jam:** lebar slot = `18 jam / jumlah porsi hari itu`. Contoh 2 porsi/hari → 2 slot @ 9 jam (05:00–14:00, 14:00–23:00). Angka ini murni label; tenggat tetap akhir hari.
- **Worker arsip:** jalankan sekali sehari (mis. 03:00 TZ server), batch query grup dengan `last_activity_at < now() - interval '90 days' AND status = 'active'`, ubah `status = 'archived'`. Tidak menghapus baris apa pun (`BR-CORE-2`, `BR-GROUP-9`).

---

## 11. Sinkronisasi Dokumen

Dokumen ini adalah **satu-satunya sumber otoritatif** untuk Khatam Bareng. Dokumen lain hanya boleh memuat ringkasan + rujukan ke sini, tidak boleh menduplikasi detail teknis:

| Dokumen | Peran | Aturan |
|---|---|---|
| `docs/core/business-rules.md` §5.5 | **Register aturan bisnis (`BR-GROUP-1..11`)** | Sumber otoritatif teks aturan bisnis; dokumen ini merujuk, tidak menyalin |
| `docs/core/prd-next-phase.md` §10 | PRD bisnis (masalah, tujuan, kriteria, metrik) | Latar & kriteria; teks aturan merujuk `business-rules.md` §5.5 |
| `docs/core/backend-roadmap.md` §12.1 | Ringkasan eksekusi teknis | Ringkas + rujukan ke dokumen ini; tidak menduplikasi skema/wire shape |
| `docs/core/api-contract.md` §9/§10 | Daftar path & error register | Hanya path + baris error; wire shape lengkap ada di §6 dokumen ini |
| `docs/core/subscription-feature-spec.md` §4.4 | Matriks Free vs Pro | Hanya aspek paket; detail merujuk ke dokumen ini |
| `docs/core/group-khatam-spec.md` | **DIHAPUS** | Digantikan sepenuhnya oleh dokumen ini |
| `docs/core/subscription-backend-roadmap.md` | **DIHAPUS** | Digabung ke `docs/core/backend-roadmap.md` (satu-satunya roadmap backend) |
