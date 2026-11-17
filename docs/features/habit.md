# Spesifikasi Backend: Habit Tracker

**Status:** TARGET backend specification. Belum ada endpoint habit di `docs/api-contract.md` (kata kunci `habit` di kalender §11 hanya _dicadangkan_). Dokumen ini adalah panduan teknis bagi tim backend untuk membangun fitur **Habit Tracker** (checklist kebiasaan harian) beserta **checklist sholat fardhu 5 waktu/hari**.

**Dokumen handoff backend kanonis:** file ini. **Wire baseline:** `docs/api-contract.md` (tim backend memperbaruinya setelah menyepakati wire schema dari spesifikasi ini).

**Sumber domain yang mengikat:**

1. **Habit Tracker adalah fitur gratis** untuk semua pengguna — tidak ada tier Free/Pro, tidak ada gating entitlement, tidak ada batas jumlah habit. Berbeda dari fitur lain yang di-gating lewat `pkg/entitlement` / `internal/subscription`.

---

## 1. Tujuan dan status kebenaran

Dokumen ini mendefinisikan tanggung jawab backend: skema database, endpoint + wire shape, aturan bisnis, habit turunan, katalog sholat fardhu, timezone, idempotency, dan arsitektur Go. Dokumen ini **tidak** menggantikan `api-contract.md` sebagai tempat definisi endpoint final — perubahan di bawah ditandai TARGET sampai backend mengimplementasikannya dan wire schema masuk kontrak.

Label yang dipakai:

- **CURRENT:** sudah ada di kontrak/dokumen sekarang.
- **TARGET:** policy/shape yang disetujui untuk perubahan berikutnya; implementasi masih diperlukan.
- **UNVERIFIED:** belum ada source backend di workspace ini untuk membuktikan status implementasi.

**Dua konsep yang sengaja dipisah:**

| Konsep | Model | Dibuat oleh |
| --- | --- | --- |
| Habit | Tabel `habits` + `habit_entries` | Pengguna (`POST /habits`) |
| Sholat fardhu | Katalog tetap di kode + tabel `prayer_logs` | Tidak ada pembuatan; 5 key selalu ada |

---

## 2. Domain model & skema database

### 2.1 Field domain & tipe

Entitas `Habit` memakai field berikut. Wire schema backend harus mengembalikan field ini (camelCase):

| Field            | Tipe                   | Keterangan                                                                                            |
| ---------------- | ---------------------- | ----------------------------------------------------------------------------------------------------- |
| `id`             | string (UUID)          | PK                                                                                                    |
| `title`          | string                 | nama habit                                                                                            |
| `iconKey`        | string                 | kunci ikon Lucide **tanpa prefiks** (`sunrise`, `bookOpen`, dst.)                                     |
| `category`       | enum                   | `prayer` \| `worship` \| `quran` \| `selfCare` \| `learning` \| `other` \| `exercise` \| `health` \| `sleep` \| `family` \| `work` \| `social` \| `morning` \| `night` \| `food` \| `finance` \| `hobby` \| `household` \| `creativity` \| `writing` \| `music` \| `hygiene` \| `reflection` \| `productivity` \| `cooking` \| `language` |
| `mode`           | enum                   | `done` \| `increment`                                                                                 |
| `scheduleLabel`  | string                 | teks bebas waktu (`"Setelah Subuh"`, `"04:30"`), boleh kosong                                         |
| `reminderEnabled`| bool                   | `true` bila alarm pengingat habit aktif; default `false`                                              |
| `reminderTime`   | string \| null         | jam wall-clock `HH:mm` (24 jam) untuk alarm lokal; `null` bila belum diatur                           |
| `target`         | int \| null            | kuota harian untuk mode `increment`; `null` untuk mode `done`                                         |
| `targetUnit`     | string                 | satuan target (`"halaman"`, `"menit"`), hanya bila `target` terisi                                    |
| `isPinned`       | bool                   | habit prioritas, tampil paling atas                                                                   |
| `startDate`      | string `yyyy-MM-dd`    | tanggal lokal pertama habit bisa dicentang; default hari ini saat dibuat                              |
| `status`         | enum                   | `active` \| `archived` (persisted); `upcoming` diturunkan saat `startDate` > hari ini                |
| `completedDates` | set `yyyy-MM-dd`       | riwayat mode `done`                                                                                   |
| `progressPerDay` | map `yyyy-MM-dd` → int | hitungan mode `increment`                                                                             |

`completedDates` dan `progressPerDay` **direkonstruksi dari `entries`** (lihat §3.2), bukan disimpan sebagai objek besar. Logika streak (`streakAsOf`, `last7Days`, `doneThisMonth`) dihitung dari `entries` — server mengembalikan `streak` sebagai nilai otoritatif.

Entitas sholat (`PrayerLog`) hanya menyimpan **penanda selesai**, tidak menyimpan title/icon (itu katalog di kode — §5.2):

| Field        | Tipe      | Keterangan                                  |
| ------------ | --------- | ------------------------------------------- |
| `userId`     | UUID      | pemilik                                     |
| `prayerDate` | DATE      | tanggal lokal user (`X-Timezone`)           |
| `prayerKey`  | enum      | `subuh` \| `dzuhur` \| `ashar` \| `maghrib` \| `isya` |
| `completedAt`| TIMESTAMPTZ | waktu centang                             |

### 2.2 Skema SQL

```sql
CREATE TABLE habits (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    title TEXT NOT NULL CHECK (char_length(title) BETWEEN 1 AND 100),
    icon_key TEXT NOT NULL DEFAULT 'star',
    category TEXT NOT NULL DEFAULT 'other'
        CHECK (category IN (
            'prayer','worship','quran','self_care','learning','other',
            'exercise','health','sleep','family','work','social',
            'morning','night','food','finance',
            'hobby','household','creativity','writing','music','hygiene',
            'reflection','productivity','cooking','language'
        )),
    mode TEXT NOT NULL DEFAULT 'done'
        CHECK (mode IN ('done','increment')),
    schedule_label TEXT NOT NULL DEFAULT '',
    target INTEGER,                          -- NULL untuk mode done; >= 1 untuk increment
    target_unit TEXT NOT NULL DEFAULT '',
    is_pinned BOOLEAN NOT NULL DEFAULT false,
    source TEXT NOT NULL DEFAULT 'manual'
        CHECK (source IN ('manual','derived_tilawah')),
    status TEXT NOT NULL DEFAULT 'active'
        CHECK (status IN ('active','archived')),
    start_date DATE NOT NULL DEFAULT CURRENT_DATE,
    reminder_enabled BOOLEAN NOT NULL DEFAULT false,
    reminder_time TEXT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT chk_habit_target
        CHECK (mode = 'increment' OR target IS NULL),
    CONSTRAINT chk_habit_increment_target
        CHECK (mode <> 'increment' OR (target IS NOT NULL AND target >= 1)),
    CONSTRAINT chk_habit_reminder_time
        CHECK (reminder_time IS NULL OR reminder_time ~ '^([01][0-9]|2[0-3]):[0-5][0-9]$'),
    CONSTRAINT chk_habit_reminder_enabled
        CHECK (NOT reminder_enabled OR reminder_time IS NOT NULL)
);

CREATE INDEX idx_habits_user_status ON habits(user_id, status);
```

Catatan pemetaan enum: wire memakai token camelCase (`selfCare`), kolom DB memakai `self_care`. Pemetaan nama dilakukan di lapisan repository (mapper.go), bukan di handler.

```sql
CREATE TABLE habit_entries (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    habit_id UUID NOT NULL REFERENCES habits(id) ON DELETE CASCADE,
    entry_date DATE NOT NULL,               -- tanggal lokal user (timezone-aware, lihat §7)
    value INTEGER NOT NULL CHECK (value >= 0),
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT uq_habit_entry UNIQUE (habit_id, entry_date)
);

CREATE INDEX idx_habit_entries_habit_date ON habit_entries(habit_id, entry_date);
```

Satu baris per `(habit_id, entry_date)`:

- Mode `done`: `value = 1` berarti selesai; baris **dihapus** saat dicentang ulang (toggle off).
- Mode `increment`: `value` = hitungan hari itu; baris dihapus saat hitungan kembali ke `0`.

**Streak tidak disimpan** — dihitung saat read dari `habit_entries` (hindari job kron/staleness). Entri mode `increment` dianggap "done" pada tanggal itu bila `value >= target` (atau `value > 0` bila `target` null).

```sql
-- Checklist sholat fardhu: baris hanya ada bila sholat ditandai selesai.
-- Tidak ada provisi: 5 key selalu ada dari katalog kode (§5.2).
CREATE TABLE prayer_logs (
    user_id      UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    prayer_date  DATE NOT NULL,             -- tanggal lokal user (timezone-aware, lihat §7)
    prayer_key   TEXT NOT NULL
        CHECK (prayer_key IN ('subuh','dzuhur','ashar','maghrib','isya')),
    completed_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    PRIMARY KEY (user_id, prayer_date, prayer_key)
);
```

PK `(user_id, prayer_date, prayer_key)` sudah meng-cover query "semua sholat user pada satu tanggal" dan menjamin satu sholat satu baris per hari. "Jatah 5/hari" dijamin oleh katalog 5 key di kode, bukan oleh baris DB — tidak mungkin kurang dari 5 atau lebih dari 5.

---

## 3. API contract (TARGET)

Base path: `/api/v1/habits`. Semua endpoint: **Auth:** API Security Headers + Bearer Token. Semua payload `camelCase`, envelope standar `{"code","message","data"}` (dan `pagination` untuk daftar berpaginasi).

### 3.1 `GET /api/v1/habits` — Daftar habit + checklist sholat hari ini (screen utama)

- **Query Params:**
  - `status` (optional, default `active`): `active` | `archived`
  - `from` (optional, `YYYY-MM-DD`, default: hari pertama bulan sebelumnya)
  - `to` (optional, `YYYY-MM-DD`, default: hari ini menurut `X-Timezone`)

`prayers` selalu untuk **hari ini** (`X-Timezone`); gunakan §3.6 untuk tanggal lain.

**Response `200 OK`:**

```json
{
  "code": "200",
  "message": "success",
  "data": {
    "prayers": {
      "date": "2026-11-05",
      "total": 5,
      "doneCount": 2,
      "items": [
        { "prayerKey": "subuh", "title": "Subuh", "iconKey": "sunrise", "done": true },
        { "prayerKey": "dzuhur", "title": "Dzuhur", "iconKey": "sun", "done": true },
        { "prayerKey": "ashar", "title": "Ashar", "iconKey": "cloudSun", "done": false },
        { "prayerKey": "maghrib", "title": "Maghrib", "iconKey": "sunset", "done": false },
        { "prayerKey": "isya", "title": "Isya", "iconKey": "moon", "done": false }
      ]
    },
    "habits": [
      {
        "id": "6d1a9c2e-1111-4a2b-8c3d-000000000001",
        "title": "Tilawah Al-Qur'an",
        "iconKey": "bookOpen",
        "category": "quran",
        "mode": "increment",
        "scheduleLabel": "Setelah Subuh",
        "target": 5,
        "targetUnit": "halaman",
        "isPinned": true,
        "source": "manual",
        "status": "active",
        "reminderEnabled": true,
        "reminderTime": "05:00",
        "streak": 12,
        "doneToday": false,
        "entries": [
          { "date": "2026-11-05", "value": 3 },
          { "date": "2026-11-04", "value": 5 },
          { "date": "2026-11-03", "value": 5 }
        ]
      },
      {
        "id": "6d1a9c2e-2222-4a2b-8c3d-000000000002",
        "title": "Tilawah hari ini",
        "iconKey": "bookOpen",
        "category": "quran",
        "mode": "done",
        "scheduleLabel": "",
        "target": null,
        "targetUnit": "",
        "isPinned": false,
        "source": "derived_tilawah",
        "status": "active",
        "reminderEnabled": false,
        "reminderTime": null,
        "streak": 3,
        "doneToday": true,
        "entries": [
          { "date": "2026-11-05", "value": 1 },
          { "date": "2026-11-04", "value": 1 }
        ]
      }
    ]
  }
}
```

| Field            | Keterangan                                                                                                                         |
| ---------------- | ---------------------------------------------------------------------------------------------------------------------------------- |
| `prayers.date`   | tanggal lokal user yang dipakai untuk `done`                                                                                       |
| `prayers.total`  | selalu `5` (katalog)                                                                                                               |
| `prayers.doneCount` | jumlah `done=true` hari itu                                                                                                     |
| `prayers.items[]`| selalu 5 item, urut `subuh`→`isya`; `title`/`iconKey` dari katalog server                                                          |
| `habits[]`       | urut: `isPinned` desc, lalu `createdAt`                                                                                            |
| `streak`         | streak beruntun berakhir kemarin (hari ini yang belum selesai **tidak** memutus streak)                                            |
| `doneToday`      | status selesai hari ini menurut `X-Timezone`                                                                                       |
| `reminderEnabled`| konfigurasi alarm lokal; `false` default                                                                                           |
| `reminderTime`   | `HH:mm` wall-clock perangkat, atau `null`; tetap terisi walau `reminderEnabled=false`                                              |
| `entries[]`      | hanya tanggal dalam rentang `from`–`to`, urut menurun. `value` untuk mode `done` selalu `0`/`1`; untuk `increment` adalah hitungan |

`completedDates` (mode `done`: tanggal dengan `value=1`) dan `progressPerDay` (mode `increment`: tanggal → `value`) direkonstruksi dari `entries[]`.

**Error:** `401 UNAUTHORIZED` · `400 INVALID_REQUEST` (`from`/`to` tidak sah, `from > to`, atau rentang melebihi 366 hari). Rentang lebih panjang dibaca lewat `GET /habits/:id/entries` yang berpaginasi. `streak`/`doneToday` dihitung sebagai agregasi SQL, bukan di memori.

### 3.2 `POST /api/v1/habits` — Buat habit

- **Body field `requestId`** (opsional) — dedupe create saat retry. Dijamin atomik oleh unique index `(user_id, request_id)`: retry mengembalikan habit yang sama, bukan membuat baris kedua.

**Request Body:**

```json
{
  "requestId": "f3b2c1a0-1111-2222-3333-444455556666",
  "title": "Tadabbur 1 ayat",
  "iconKey": "book",
  "category": "quran",
  "mode": "done",
  "scheduleLabel": "Setelah Maghrib",
  "target": null,
  "targetUnit": "",
  "isPinned": false,
  "source": "manual",
  "startDate": "2026-11-10",
  "reminderEnabled": true,
  "reminderTime": "05:00"
}
```

- `startDate` opsional (`yyyy-MM-dd`, default hari ini menurut `X-Timezone`). Bila di masa depan, habit berstatus turunan `upcoming`: tidak bisa dicentang sampai tanggal itu tiba, lalu otomatis terbaca `active` tanpa job transisi.

- `target`/`targetUnit` wajib bila `mode = "increment"` (`target >= 1`), ditolak bila `mode = "done"`.
- `reminderEnabled` opsional, default `false`; `reminderTime` opsional, default `null`. `reminderTime` wajib berformat `HH:mm` 24 jam. `reminderEnabled = true` mewajibkan `reminderTime` terisi, jika tidak → `400 INVALID_REQUEST`.
- `iconKey` harus salah satu dari katalog tetap: `sunrise`, `sun`, `cloudSun`, `sunset`, `moon`, `star`, `bookOpen`, `book`, `heart`, `handHeart`, `activity`, `droplet`, `bed`. Nilai lain ditolak `400 INVALID_REQUEST`.
- `scheduleLabel` maksimal 100 karakter; `targetUnit` maksimal 40 karakter.
- `category` harus salah satu dari 26 nilai: `prayer`, `worship`, `quran`, `selfCare`, `learning`, `other`, `exercise`, `health`, `sleep`, `family`, `work`, `social`, `morning`, `night`, `food`, `finance`, `hobby`, `household`, `creativity`, `writing`, `music`, `hygiene`, `reflection`, `productivity`, `cooking`, `language`. Checklist sholat fardhu tetap memakai katalog `prayers` (§3.6/§3.7); `category: "prayer"` pada habit hanyalah label, bukan checklist sholat.
- `source` opsional, default `manual`. Hanya `manual` dan `derived_tilawah` yang diterima. Habit `derived_tilawah` (mis. "Tilawah hari ini") dipaksa `mode = "done"`, `target = null`, `targetUnit = ""`, `reminderEnabled = false`, `reminderTime = null`; maksimal **satu per user**.
- Judul harus unik di antara habit aktif pengguna (tanpa membedakan huruf besar/kecil). Habit yang sudah diarsipkan atau dihapus membebaskan judulnya.

**Response `201 Created`:** objek habit (bentuk sama dengan elemen `habits[]` di §3.1, `entries` kosong).

**Error:**

| HTTP  | Code              | Kapan                                                                                                |
| ----- | ----------------- | ---------------------------------------------------------------------------------------------------- |
| `400` | `INVALID_REQUEST` | `title`/`scheduleLabel` terlalu panjang, `category`/`mode`/`iconKey`/`source` tak dikenal, `target` invalid untuk mode, `reminderTime` tidak berformat `HH:mm`, atau `reminderEnabled=true` tanpa jam |
| `422` | `HABIT_DUPLICATE` | User sudah punya habit aktif dengan judul yang sama (tanpa membedakan huruf besar/kecil), atau sudah punya habit `source = "derived_tilawah"` |

### 3.3 `PATCH /api/v1/habits/:id` — Ubah / arsipkan habit

**Request Body** (semua field opsional, hanya yang dikirim yang berubah):

```json
{
  "title": "Tadabbur 1 ayat",
  "iconKey": "book",
  "target": 3,
  "targetUnit": "ayat",
  "isPinned": true,
  "status": "archived",
  "startDate": "2026-11-10",
  "reminderEnabled": true,
  "reminderTime": "04:30"
}
```

- `status` hanya boleh berpindah `active ↔ archived` (arsip lunak; history `habit_entries` **tidak dihapus**). Untuk menghapus permanen, gunakan §3.8. `upcoming` adalah status turunan, bukan nilai input.
- `startDate` boleh diubah selama tidak melewati entry yang sudah ada (entry pada tanggal sebelum `startDate` baru → `400 INVALID_REQUEST`).
- Perubahan `target` tidak mengubah `habit_entries` masa lalu; hanya memengaruhi penilaian "done" ke depan.
- `category` tidak dapat diubah lewat PATCH.
- `reminderEnabled`/`reminderTime` adalah partial update. Field yang tidak dikirim tidak berubah; `reminderTime: null` menghapus jam sekaligus memaksa `reminderEnabled = false`.
- `reminderEnabled: true` tanpa `reminderTime` memakai jam lama; bila belum ada jam → `400 INVALID_REQUEST`.
- `reminderEnabled: true` bersama `reminderTime: null` dalam satu request → `400 INVALID_REQUEST`.
- Request PATCH untuk habit `derived_tilawah` yang memuat field reminder apa pun ditolak **seluruhnya** (`422 HABIT_DERIVED_READ_ONLY`), termasuk `false`/`null`.
- Mengarsipkan habit **tidak** menghapus konfigurasi reminder; aplikasi membatalkan alarm lokalnya.

**Response `200 OK`:** objek habit terbaru.

**Error:** `404 HABIT_NOT_FOUND` · `400 INVALID_REQUEST` (termasuk format `reminderTime` tidak sah atau `reminderEnabled=true` tanpa jam) · `422 HABIT_DUPLICATE` (judul bertabrakan dengan habit aktif lain) · `422 HABIT_DERIVED_READ_ONLY` (mengubah habit `derived_tilawah` selain `status`/`isPinned`, termasuk field reminder apa pun).

### 3.4 `PUT /api/v1/habits/:id/entries/:date` — Set progres absolut (idempoten)

- **Auth:** Bearer Token
- **Path:** `:date` = `YYYY-MM-DD` tanggal lokal user
- **Semantik:** nilai **absolut**, bukan delta — menjadikan retry/double-tap aman tanpa drift.

**Request Body:**

```json
{ "value": 1 }
```

- Mode `done`: `value` hanya `0` (batalkan) atau `1` (selesai). `0` = hapus baris entry.
- Mode `increment`: `value >= 0` = hitungan hari itu. `0` = hapus baris.

**Response `200 OK`:**

```json
{
  "code": "200",
  "message": "success",
  "data": {
    "id": "6d1a9c2e-1111-4a2b-8c3d-000000000001",
    "date": "2026-11-05",
    "value": 1,
    "done": true,
    "streak": 12
  }
}
```

**Error:**

| HTTP  | Code                      | Kapan                                                               |
| ----- | ------------------------- | ------------------------------------------------------------------- |
| `400` | `INVALID_REQUEST`         | `date` bukan `YYYY-MM-DD` atau di masa depan (menurut `X-Timezone`) |
| `404` | `HABIT_NOT_FOUND`         | Habit tidak ada / bukan milik pemanggil / berstatus `archived`      |
| `422` | `HABIT_DERIVED_READ_ONLY` | Menulis entry pada habit `derived_tilawah`                          |
| `422` | `INVALID_REQUEST`         | `value` negatif, atau mode `done` dengan `value` di luar `0`/`1`    |

### 3.5 `GET /api/v1/habits/:id/entries` — Riwayat per habit (berpaginasi)

- **Query Params:** `from` (wajib), `to` (wajib), `page` (default 1), `limit` (default 31, max 366)
- **Response `200 OK`:** envelope berpaginasi standar, `data` = array `{ "date", "value", "done" }`.

**Error:** `400 INVALID_REQUEST` · `404 HABIT_NOT_FOUND`.

### 3.6 `GET /api/v1/habits/prayers` — Checklist sholat 5 waktu (tanggal tertentu)

- **Query Params:** `date` (optional, `YYYY-MM-DD`, default hari ini menurut `X-Timezone`)
- **Response `200 OK`:** bentuk `prayers` yang sama dengan §3.1, selalu 5 item.

```json
{
  "code": "200",
  "message": "success",
  "data": {
    "date": "2026-11-04",
    "total": 5,
    "doneCount": 5,
    "items": [
      { "prayerKey": "subuh", "title": "Subuh", "iconKey": "sunrise", "done": true },
      { "prayerKey": "dzuhur", "title": "Dzuhur", "iconKey": "sun", "done": true },
      { "prayerKey": "ashar", "title": "Ashar", "iconKey": "cloudSun", "done": true },
      { "prayerKey": "maghrib", "title": "Maghrib", "iconKey": "sunset", "done": true },
      { "prayerKey": "isya", "title": "Isya", "iconKey": "moon", "done": true }
    ]
  }
}
```

**Error:** `401 UNAUTHORIZED` · `400 INVALID_REQUEST` (`date` bukan `YYYY-MM-DD` atau di masa depan).

### 3.7 `PUT /api/v1/habits/prayers/:prayerKey/entries/:date` — Tandai/batalkan sholat (idempoten)

- **Path:** `:prayerKey` = `subuh|dzuhur|ashar|maghrib|isya`; `:date` = `YYYY-MM-DD` tanggal lokal user
- **Semantik:** status **absolut** `done` (bukan toggle buta) — retry/double-tap aman.

**Request Body:**

```json
{ "done": true }
```

- `done: true` → `INSERT ... ON CONFLICT (user_id, prayer_date, prayer_key) DO NOTHING` (tidak menimpa `completed_at`).
- `done: false` → `DELETE` baris bila ada (idempoten).

**Response `200 OK`:**

```json
{
  "code": "200",
  "message": "success",
  "data": {
    "date": "2026-11-05",
    "prayerKey": "subuh",
    "done": true,
    "doneCount": 3,
    "total": 5
  }
}
```

**Error:**

| HTTP  | Code              | Kapan                                                                 |
| ----- | ----------------- | --------------------------------------------------------------------- |
| `400` | `INVALID_REQUEST` | `prayerKey` tak dikenal, `date` bukan `YYYY-MM-DD` atau di masa depan |
| `401` | `UNAUTHORIZED`    | Tak ada Bearer token                                                  |

### 3.8 `DELETE /api/v1/habits/:id` — Hapus permanen habit

- **Description:** Menghapus habit **permanen** beserta seluruh `habit_entries`-nya (cascade). Berbeda dari arsip (`PATCH status:"archived"`) yang mempertahankan history. Menghapus habit `derived_tilawah` membebaskan slot sehingga habit turunan baru bisa dibuat.
- **Auth:** Bearer Token.

**Response `204 No Content`** (tanpa body).

**Error:**

| HTTP  | Code              | Kapan                                             |
| ----- | ----------------- | ------------------------------------------------- |
| `401` | `UNAUTHORIZED`    | Tak ada Bearer token                              |
| `404` | `HABIT_NOT_FOUND` | Habit tidak ada / bukan milik pemanggil           |

---

## 4. Business rules & validations

1. **Ownership wajib** pada setiap read/mutation habit; habit milik akun lain dijawab `404 HABIT_NOT_FOUND` (tidak membocorkan keberadaan). `prayer_logs` selalu di-scope `user_id` pemanggil.
2. **Idempotency:** `PUT entries/:date` bersifat absolut → aman retry. `POST habits` memakai `requestId` yang dijamin atomik oleh unique index `(user_id, request_id)` — retry mengembalikan habit yang sama. `PUT prayers/.../:date` absolut `done` → aman retry.
3. **Boundary tanggal:** `entry_date`/`prayer_date` memakai tanggal lokal user (header `X-Timezone` → `users.timezone` → `Asia/Jakarta`). Menulis tanggal masa depan atau sebelum `startDate` habit ditolak. `upcoming` tidak disimpan: status diturunkan saat read dari `start_date`, sehingga tidak butuh job transisi.
4. **Habit turunan tidak bisa ditulis manual** (`422 HABIT_DERIVED_READ_ONLY`); nilainya dihitung server.
5. **Arsip lunak:** `archived` menyembunyikan habit dari daftar aktif tanpa menghapus history. Restore = `PATCH status: "active"`.
6. **Backend source of truth:** status "done" dan `streak` dihitung server; completion tidak pernah dipercaya dari input request tanpa validasi (konsisten dengan PRD rule 10).
7. **Sholat adalah katalog tetap, bukan habit:** tidak ada `POST`/`PATCH`/`DELETE` sholat; pengguna hanya menandai selesai. Jatah 5/hari dijamin katalog, bukan baris database (`prayer_logs` sparse).
8. **Hard delete hanya untuk habit:** `DELETE /habits/:id` menghapus habit + entries permanen. Tidak ada hard delete untuk sholat (katalog tetap).
9. **Reminder habit adalah alarm lokal:** backend hanya menyimpan `reminderEnabled` + `reminderTime`. Tidak ada push server, job penjadwal, log pengiriman, atau gating tier untuk fitur ini.
10. **Quiet hours tidak berlaku untuk alarm habit:** alarm berbunyi sesuai `reminderTime` perangkat, terlepas dari `quietHours` di `/reminders`. Mobile tidak boleh menyiratkan sebaliknya di UI.

---

## 5. Habit khusus (turunan & katalog sholat)

### 5.1 Habit turunan otomatis (`source = derived_tilawah`)

Ini pembeda dari to-do list biasa: "tilawah hari ini" tergores otomatis dari sesi bacaan.

- **Derivasi:** habit `derived_tilawah` dianggap `done` pada tanggal `D` bila user punya **≥1 reading session** pada tanggal itu (`sessionCount > 0` — sumber: `reading_sessions`, atau read model `sessionSummary.sessionCount` yang sudah ada di `plans/active`).
- **Penyimpanan:** tidak ada baris `habit_entries` untuk habit turunan. `entries[]` pada response **disintesis** saat read dari `reading_sessions`.
- **Aturan derivasi persis masih TARGET** (lihat §11 open decisions): apakah "done" = ada sesi apa pun, atau = sesi yang benar-benar membaca ayat (posisi berubah), atau = jadwal `completed`. Rekomendasi v1: `sessionCount > 0`.
- **Pembuatan:** pengguna menambahkan habit turunan lewat `POST /habits` dengan `source = "derived_tilawah"` (maksimal satu per user, `422 HABIT_DUPLICATE` bila sudah ada). Server memaksa `mode = done` dan mengabaikan `target`.

### 5.2 Katalog sholat fardhu (`prayer_logs`)

Sholat fardhu **bukan** habit yang dibuat pengguna. Katalog 5 key tetap di kode; yang disimpan hanya status selesai.

**Daftar kanonik (FIXED di kode):**

| `prayerKey` | `title` | `iconKey` | Urutan |
| ----------- | ------- | --------- | ------ |
| `subuh`     | Subuh   | `sunrise` | 1      |
| `dzuhur`    | Dzuhur  | `sun`     | 2      |
| `ashar`     | Ashar   | `cloudSun`| 3      |
| `maghrib`   | Maghrib | `sunset`  | 4      |
| `isya`      | Isya    | `moon`    | 5      |

**Cara kerja:**

1. `GET /habits` dan `GET /habits/prayers` **selalu** menyusun 5 item dari katalog; `done` di-join dari `prayer_logs` pada tanggal itu. Tidak ada provisi, tidak ada penulisan di read path.
2. `PUT /habits/prayers/:key/entries/:date` menulis/menghapus satu baris `prayer_logs`. `done=true` idempoten via PK; `completed_at` **tidak** ditimpa bila sudah ada.
3. **Tidak ada operasi buat/ubah/hapus/arsip** untuk sholat. `title`/`iconKey` read-only dari katalog. Karena katalog tetap, jatah 5/hari tidak bisa berkurang atau bertambah.
4. **Jam tampil** tidak disimpan: `title`/`iconKey` statis; jam sholat per lokasi & tanggal dihitung terpisah memakai tanggal lokal user (`X-Timezone`). `terbit` **bukan** sholat fardhu, jadi tidak ikut checklist.

**Mengapa bukan 5 baris `habits`:** provisi lewat read endpoint mudah bocor/duplikat, sholat bisa terarsip/ter-rename sehingga jatah 5 hilang, dan tabel generik jadi bercabang (kolom `prayer_key`, partial unique index). Katalog + tabel sparse menghapus seluruh kelas masalah itu.

---

## 6. Entitlement & tier

Habit Tracker dan checklist sholat adalah **fitur gratis** untuk semua pengguna — tidak ada tier Free/Pro di domain ini.

- Semua operasi (habit & sholat) tersedia untuk semua pengguna tanpa syarat langganan.
- **Tidak ada batas** jumlah habit aktif maupun jumlah sholat (sholat selalu 5).
- **Tidak ada entitlement key baru** (`habit_streak_detail`, `habit_calendar_integration`, `habit_reminder`, dst.) — tidak ditambahkan ke katalog `internal/subscription/entity`.
- `tier` tidak dikembalikan di response. Backend tetap otoritas validasi ownership/timezone, tetapi **tanpa** gating entitlement.

---

## 7. Timezone & idempotency

- Semua tanggal memakai **tanggal lokal user** (`X-Timezone`, fallback `users.timezone`, lalu `Asia/Jakarta`). Header invalid **diabaikan**, bukan `400` (konsisten dengan kalender §11).
- `entry_date`/`prayer_date` disimpan `DATE` lokal; tidak ada konversi UTC pada boundary harian.
- `reminderTime` adalah wall-clock `HH:mm` tanpa zona. Backend tidak mengonversi atau memvalidasinya terhadap `X-Timezone`/`users.timezone`; alarm mengikuti zona perangkat saat dijadwalkan.
- `PUT entries/:date` idempoten alami (nilai absolut). `PUT prayers/.../:date` idempoten karena `done` absolut + PK `(user_id, prayer_date, prayer_key)`. `POST habits` memakai `requestId` untuk dedupe create saat network timeout.
- Mutasi `increment`/`decrement` yang pernah jadi delta **diganti** set absolut di wire untuk menghindari drift pada retry — request mengirim hitungan akhir, bukan `±1`.

---

## 8. Arsitektur backend (Go)

Ikuti pola clean architecture domain-based yang sudah dipakai `internal/auth`, `internal/khatam`, `internal/settings` (lihat `docs/core/backend-requirements.md` §3.1):

```
/internal
    /habit
        /handler        (HTTP: bind request, validasi format, kirim response)
        /usecase        (aturan bisnis: toggle/set, streak, derivasi tilawah, checklist sholat)
        /repository     (Postgres: habits, habit_entries, prayer_logs; interface dipakai usecase)
        /entity         (struct domain: Habit, HabitEntry, PrayerLog, PrayerCatalog)
/pkg
    /database           (pgx pool, migration)
    /redis              (cache streak/read model — belum dipakai v1; idempotency create via DB)
    /apperror           (sentinel error HABIT_NOT_FOUND, HABIT_DERIVED_READ_ONLY, dst.)
```

SQL ditulis di `db/queries/habit.sql` dan di-generate lewat `sqlc generate` (bukan raw `pgx.Query`/`Scan`), konsisten dengan aturan AGENTS.md §2. Error sentinel didefinisikan terpusat di `pkg/apperror/errors.go`, bukan tersebar di handler/usecase.

Alur read screen utama (`GET /habits`):

```
Handler → UseCase.GetDashboard
  → UseCase.ListHabits (entries sesuai from/to)
  → UseCase.ListPrayers(today)  // join prayer_logs ke katalog
  → response { prayers, habits }
```

Alur centang sholat (`PUT prayers/:key/entries/:date`):

```
Handler → auth → UseCase.SetPrayerDone
  → validasi prayerKey (katalog) + date (bukan masa depan)
  → done=true  → INSERT prayer_logs ON CONFLICT DO NOTHING
  → done=false → DELETE prayer_logs (user_id,date,key)
  → hitung doneCount hari itu
  → invalidasi cache habit:user:<id>
  → response { date, prayerKey, done, doneCount, total }
```

Alur create habit (`POST /habits`):

```
Handler → UseCase.CreateHabit
  → cek idempotensi requestId (Redis idempotency:<request_id>)
  → validasi input (title, category != prayer, mode, target, iconKey)
  → INSERT habits
  → response objek habit (entries kosong)
```

**Prinsip arsitektur (wajib, konsisten dengan `AGENTS.md` §2):**

- `usecase` murni: tidak import HTTP/framework atau driver DB; mengembalikan error domain.
- Validasi trust boundary (ownership, timezone, katalog sholat) di **use case**, bukan handler.
- `repository/` interface didefinisikan dekat usecase; implementasi Postgres di sub-package terpisah, swappable untuk test.
- Katalog sholat adalah konstanta di `entity` (bukan tabel, bukan input request), sehingga "5/hari" tidak bergantung pada data.

---

## 9. Indexes, cache, privacy, jobs

- **Indexes:** `habits(user_id, status)`; `habit_entries(habit_id, entry_date)` + unique `(habit_id, entry_date)`; `prayer_logs` PK `(user_id, prayer_date, prayer_key)` sudah cukup untuk read per tanggal. Untuk derivasi tilawah, pakai index `reading_sessions` yang sudah ada (`schedule_id`, `created_at`).
- **Cache:** read model daftar habit + streak + ringkasan sholat per user di Redis (`habit:user:<id>`, TTL pendek, invalidasi saat mutasi). Bukan source of truth — selalu bisa direkonstruksi dari DB.
- **Privacy:** `title`, `iconKey`, `scheduleLabel`, `targetUnit`, dan status sholat adalah data pribadi pengguna — jangan dikirim ke analytics, recap, export, share, atau log. `habit_entries`/`prayer_logs` tidak dipakai untuk analytics tanpa izin.
- **Jobs:** tidak ada job kron untuk v1. Streak dihitung on-demand. Reminder habit adalah alarm lokal perangkat, jadi tidak memakai job reminder server.
- **Anti-guilt (wajib):** tidak ada status `missed`, tidak ada push/peringatan menghukum, tidak ada skor "reputasi" streak. Hari yang tidak dicentang hanya "belum selesai", tidak pernah dipidana oleh sistem.

---

## 10. Acceptance & test matrix

- Pengguna dapat membuat habit tanpa batas jumlah; tidak ada error `HABIT_LIMIT_EXCEEDED` di path mana pun.
- Toggle done mode: `value=1` → baris ada; `value=0` → baris terhapus. Increment: set absolut tidak drift saat retry.
- `PUT entries` tanggal masa depan ditolak; tanggal memakai timezone user (uji DST/pergantian hari).
- Streak tidak terputus oleh hari ini yang belum selesai; hari kemarin yang selesai tetap dihitung.
- Habit milik user lain → `404 HABIT_NOT_FOUND` di semua endpoint (tidak bocor).
- Habit `derived_tilawah` → entry tersintesis dari sesi bacaan; write manual ditolak `422 HABIT_DERIVED_READ_ONLY`.
- Arsip tidak menghapus history; restore mengembalikan habit beserta entry lama.
- Idempotency create (`requestId`) dan set absolut tidak membuat duplikat.
- `GET /habits` dan `GET /habits/prayers` **selalu** mengembalikan tepat 5 item sholat dengan urutan `subuh`→`isya`, tanpa menulis DB.
- `PUT prayers/...` `done=true` dua kali → tetap satu baris (`completed_at` tidak berubah); `done=false` dua kali → tetap tanpa baris.
- `PUT prayers/...` `prayerKey` tak dikenal / tanggal masa depan → `400 INVALID_REQUEST`.
- `POST /habits` dengan `category = "prayer"` ditolak `400 INVALID_REQUEST`.
- Sholat tidak punya jalur create/archive/rename; akses ke sana tidak ada.
- Reminder default `false`/`null`; `reminderEnabled=true` tanpa jam ditolak; format selain `HH:mm` ditolak.
- `PATCH` membedakan field reminder tidak dikirim vs `null`; `null` mematikan reminder dan menghapus jam.
- `derived_tilawah` selalu `reminderEnabled=false`/`reminderTime=null`, dan PATCH field reminder apa pun ditolak `422 HABIT_DERIVED_READ_ONLY`.
- Arsip habit mempertahankan konfigurasi reminder.

---

## 11. Open implementation decisions

Harus diselesaikan sebelum implementasi; spesifikasi ini sengaja tidak mengarangnya:

- **Aturan derivasi tilawah persis** — "done" = ada sesi apa pun (`sessionCount > 0`), posisi berubah, atau jadwal `completed`.
- ~~**Katalog `iconKey` habit final**~~ — **selesai**: allowlist 13 ikon ditegakkan di server (§3.2).
- **Definisi streak sholat** — hari "lengkap" = 5/5, atau streak per `prayerKey`? Belum ditambahkan ke response v1; tentukan sebelum menambah field `streak` di §3.6.
- ~~**Reminder habit**~~ — **selesai**: alarm lokal perangkat, bukan push server. Backend hanya menyimpan `reminderEnabled` + `reminderTime`; tidak ada kind baru di `/reminders`. Quiet hours diabaikan untuk alarm habit.
- ~~**Integrasi kalender**~~ — **selesai**: habit dipancarkan lewat array `habits[]` (wire: `docs/core/api-contract.md` §11.3; perilaku: `docs/features/calendar.md` §6.2). Setiap habit aktif muncul sejak tanggal `start_date`-nya; yang belum disentuh tampil `value: 0`, dan tanggal lampau yang belum tuntas berstatus `missed`. Satu query agregat `CalendarListHabitEntries` — `generate_series` tanggal × habit (habit difilter `start_date`), `LEFT JOIN` entry, dan penentuan `done` semuanya di SQL, tanpa N+1 atau agregasi di memori. Hanya habit `source = 'manual'`; `derived_tilawah` tidak dipancarkan karena sudah tercermin sebagai jadwal baca/statistik.
- **Apakah `GET /plans/active` menambah ringkasan habit/sholat** untuk kartu Home, atau kartu Home membaca `GET /habits` terpisah.

---

## 12. Roadmap pengerjaan (persiapan → selesai)

Urutan fase disusun supaya tiap fase bisa diverifikasi sebelum lanjut. Centang setelah deliverable benar-benar lolos verifikasi.

### Fase 0 — Persiapan & keputusan kontrak

- [ ] Selesaikan open decisions §11 (derivasi tilawah, katalog `iconKey`, definisi streak sholat, reminder, kalender).
- [x] Tetapkan katalog sholat tetap: `subuh→sunrise`, `dzuhur→sun`, `ashar→cloudSun`, `maghrib→sunset`, `isya→moon` (tabel §5.2).
- [x] Putuskan model sholat: katalog tetap di kode + `prayer_logs` sparse, **tanpa** provisi (§5.2).
- [ ] Konfirmasi sumber jam sholat: habit hanya menyimpan status; jam tampil dihitung terpisah dari tanggal lokal user.
- [ ] Tambahkan seksi Habit + Sholat ke `docs/core/api-contract.md` (wire shape §3), tetap ditandai TARGET sampai live.
- [x] Daftarkan sentinel error baru di `pkg/apperror/errors.go` (`HABIT_NOT_FOUND`, `HABIT_DERIVED_READ_ONLY`, `HABIT_DUPLICATE`).

### Fase 1 — Database & sqlc

- [x] Migration baru `migrations/0050_create_habits.sql`: `habits`, `habit_entries`, `prayer_logs`, seluruh constraint, `idx_habits_user_status`, `idx_habit_entries_habit_date`, PK `prayer_logs`.
- [x] Verifikasi constraint: `chk_habit_target`, `chk_habit_increment_target`, unique `(habit_id, entry_date)`, `prayer_key` CHECK, PK `(user_id, prayer_date, prayer_key)`.
- [x] `db/queries/habit.sql`: `ListHabits`, `GetHabit`, `InsertHabit`, `UpdateHabit`, `ListEntries`, `UpsertEntry`, `DeleteEntry`, `ListPrayerLogsByDate`, `InsertPrayerLog` (`ON CONFLICT DO NOTHING`), `DeletePrayerLog`, `ListReadingActivityDates` (derivasi dari `user_daily_reading_stats`).
- [x] `sqlc generate`; commit `db/generated/habit.sql.go`.

### Fase 2 — Entity & repository

- [x] `internal/habit/entity`: `Habit`, `Entry`, `PrayerChecklist`/`PrayerCatalog` (5 key tetap + title/icon), enum `Category`/`Mode`/`Source`/`Status`.
- [x] `repository/contracts.go`: interface yang dikonsumsi usecase.
- [x] `repository/habit_repository.go`, `mapper.go` (pemetaan `selfCare` ↔ `self_care`, null `target`); query entri & sholat berada di file yang sama (repo tipis).
- [ ] Unit test mapper + katalog sholat (tepat 5, urutan benar).

### Fase 3 — Usecase

- [x] `service.go` (struct + `New`), lalu dipecah: `list.go`, `create.go`, `update.go`, `entry.go`, `prayer.go`, `validation.go`, `view.go`.
- [x] Implementasi seluruh business rule §4 + §5: ownership `404`, tanggal masa depan ditolak, validasi mode, set absolut, arsip lunak, habit turunan read-only, idempotency `requestId`, toggle sholat absolut & idempoten.
- [x] Streak habit dihitung on-demand dari `habit_entries`; sholat merakit 5 item dari katalog + `prayer_logs`.
- [x] Unit test per rule dengan mock repository (`habit_test.go`) — termasuk toggle sholat dobel, `prayerKey` invalid, streak, ownership.

### Fase 4 — Handler, route, wiring

- [x] `internal/habit/handler/handler.go`: bind → validate format → panggil usecase → `httpresponse` (envelope + pagination §3.5).
- [x] Registrasi route: `GET /habits`, `POST /habits`, `PATCH /habits/:id`, `PUT /habits/:id/entries/:date`, `GET /habits/:id/entries`, `GET /habits/prayers`, `PUT /habits/prayers/:prayerKey/entries/:date`.
- [x] Wiring di `internal/container/services.go` + `http.go`.
- [x] Pastikan error domain terpetakan ke kode/HTTP §10.

### Fase 5 — Integrasi lintas domain

- [x] Derivasi tilawah dibaca dari read model `user_daily_reading_stats` (`session_count > 0`) via query sendiri — tidak perlu adapter lintas domain dan tidak ada import domain lain.
- [x] Timezone: `X-Timezone` → context `timeutil` (`Asia/Jakarta` fallback), konsisten dengan kalender.
- [ ] Putuskan & implementasi sumber jam sholat (server menyuplai, atau tegaskan habit tidak menyimpan jam sama sekali).
- [x] Integrasi `/calendar`: habit dipancarkan lewat `habits[]` (day/month), `systems: "habit"` (week), satu query agregat SQL. Ringkasan di `/plans/active` tetap opsional.

### Fase 6 — Observability & dokumentasi

- [ ] Cache `habit:user:<id>` + invalidasi di setiap mutasi (belum; v1 membaca DB langsung).
- [x] Structured log (userID, endpoint, durasi) lewat `RequestLogger` yang sudah ada; tidak ada data pribadi habit/sholat yang dilog.
- [ ] Finalisasi `docs/core/api-contract.md`; keluarkan Habit dari daftar "di luar scope" di `backend-requirements.md` §1; update `backend-roadmap.md`.
- [ ] Update Postman collection (opsional).

### Fase 7 — Verifikasi & selesai

- [x] Unit test matrix inti §10 (sholat selalu 5, toggle idempoten, ownership, tanggal masa depan, streak, derived read-only) — `internal/habit/usecase/habit_test.go`.
- [x] `gofmt`, `go build ./...`, `go test ./...` hijau.
- [ ] Smoke test manual end-to-end: list (5 sholat + habit) → centang sholat → batalkan → cek riwayat tanggal lain.
- [ ] Build image Docker + deploy + jalankan migration di staging lalu production.
- [ ] Ubah status dokumen dan bagian TARGET → CURRENT/implemented setelah terverifikasi di lingkungan nyata.

**Definition of Done:** semua endpoint §3 live dan sesuai kontrak; checklist sholat selalu 5 item per hari tanpa provisi; seluruh business rule §4/§5 punya unit test hijau; migration reversible; tidak ada regresi domain lain.

---

Jangan tandai dokumen ini atau bagian TARGET-nya sebagai implemented sampai backend teruji, terdeploy, dan kontrak final terintegrasi.
