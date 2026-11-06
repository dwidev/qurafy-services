# Kalender & Agenda Harian — Backend Plan

**Status:** implemented — branch `feature/calendar` (M0–M7 selesai; hanya M7.7 `EXPLAIN` manual yang tersisa)
**Pemilik:** backend (`qurafy-services`)
**Kontrak API:** §11 di `docs/core/api-contract.md`
**Aturan bisnis:** BR-CAL di `docs/core/business-rules.md`

---

## 1. Keputusan yang sudah dikunci

Seluruh isi dokumen ini mengikuti jawaban berikut. Tidak ada lagi asumsi terbuka.

| # | Topik | Keputusan |
| --- | --- | --- |
| 1 | Isi sel kalender | Personal **dan** grup sama-sama memancarkan strip `Juz N`. Tanpa titik/bullet — `bulletCount` **tidak ada**; klien memakai `isToday` dan data per tanggal |
| 2 | Plan dibatalkan (`cancelled`) | **Hilang total** dari kalender |
| 3 | Plan selesai (`completed`) | **Hilang juga**, sama seperti `cancelled` |
| 4 | Keluar grup | Grup & jadwal orang lain hilang. Porsi **`done` milikku tetap tampil** sebagai tandaku |
| 5 | Grup dihapus permanen | **Hilang total** (cascade DB sudah menangani) |
| 6 | Grup `completed` | **Hilang juga**; grup `archived` juga tidak pernah muncul |
| 7 | Hari lampau tanpa status tersimpan | **Turunkan dari tanggal** → `missed` (kalender tidak menunggu scheduler) |
| 8 | Jam slot personal | Tidak ada. Hanya `prayerWindow` — **key saja** (`subuh`…`night`), label teks milik klien |
| 9 | Jumlah endpoint | **3 endpoint**, semuanya `GET`, read-only |
| 10 | Legenda & warna | Tidak ada di API. `system` penanda jenis; warna urusan klien |
| 11 | Zona waktu | Header `X-Timezone` → `users.timezone` → `Asia/Jakarta`. **Tidak ada** param `tz` |

### Konsistensi wajib

Kalender = **peta jadwal yang masih berjalan**. Keputusan #2, #3, #4, #6 turun dari satu
prinsip: kalender hanya memuat plan `active` dan grup `active` (plus porsi `done` milikku dari
grup yang sudah kutinggalkan). Riwayat lengkap tetap tersedia di endpoint yang sudah ada:
`/tracker/khatam/plans/archive`, `/analytics`, `/groups/history`.

---

## 2. Tiga endpoint

| # | Endpoint | Dipakai layar | Untuk apa |
| --- | --- | --- | --- |
| 1 | `GET /api/v1/calendar` | Gambar 2 | Kalender bulanan: semua tanggal + strip juz per sistem |
| 2 | `GET /api/v1/calendar/day` | Gambar 1 | Agenda satu tanggal: kartu-kartu jadwal |
| 3 | `GET /api/v1/calendar/week` | Gambar 1 (strip atas) | 7 hari ringan untuk strip Sen–Min |

Ketiganya read-only, owner-scoped, tanpa tabel/kolom/status baru. Sumbernya:
`plan_schedules`, `plan_pauses`, `khatam_groups`, `group_relay_slots`, `users`,
`user_daily_reading_stats`.

**Kenapa 3, bukan 2:** strip minggu di gambar 1 selalu Sen–Min pekan berjalan, sementara
agenda memuat satu tanggal; kalender bulanan bisa 31 hari dengan payload besar. Endpoint `week`
mengembalikan 7 hari versi ringan (tanpa posisi ayat), jadi klien tidak perlu menarik sebulan
penuh hanya untuk strip.

---

## 3. Aturan data bersama (berlaku di ketiga endpoint)

### 3.1 Sumber yang diikutkan

**Plan personal** hanya bila `khatam_plans.status = 'active'`. Plan `cancelled` dan `completed`
tidak pernah dipancarkan (#2, #3). Plan aktif maksimal satu per pengguna
(`idx_khatam_plans_one_active_per_user`), jadi selalu 0 atau 1.

**Grup** diikutkan bila lolos **semua** syarat:

1. `khatam_groups.status = 'active'` — `completed` & `archived` tidak pernah muncul (#6)
2. **dan** salah satu:
   - pemanggil = `host_user_id`, **atau**
   - pemanggil anggota dengan `membership_status = 'active'`, **atau**
   - pemanggil pemegang porsi `done` (`group_relay_slots.status = 'done'`) — inilah yang membuat
     riwayat porsiku tetap tampil setelah keluar grup (#4)

Porsi yang dipancarkan per grup:

| Kondisi porsi | Dipancarkan? |
| --- | --- |
| `assignee_id = aku` (`done` / `taken` / `missed`) | ya |
| `status = 'done'` dan `assignee_id = aku` **walau sudah keluar grup** | ya (#4) |
| `assignee_id = aku`, `status = 'scheduled'`, aku sudah keluar grup | **tidak** (sudah dilepas lewat `OpenSlotsByAssignee`) |
| `open_for_relay = true` (porsi terbuka, siapa pun pemegangnya) | ya — cermin `openRelayCount` §3.20.3 |
| porsi milik anggota lain, tidak terbuka | tidak |

**Habit** diikutkan bila `habits.status = 'active'` dan `source = 'manual'`, dan muncul di **setiap**
tanggal sejak `created_at`-nya (tanggal lokal user; tanggal sebelum habit dibuat tidak dibawa) — satu
baris per habit per tanggal. Habit tanpa entry tetap tampil dengan `value: 0`. Tanggal lampau yang
belum tuntas berstatus `missed`; hari ini/depan yang belum disentuh `pending`, sebagian `inProgress`.
Habit `derived_tilawah` tidak dipancarkan: nilainya disintesis dari sesi baca, dan sesi baca sudah
tampil sebagai jadwal / statistik harian. Agregasi (`generate_series` tanggal × habit, `LEFT JOIN`
entry, penentuan `done`) dilakukan di SQL, bukan di memori.

### 3.2 Status harian (turunan, tidak dipersist)

| Nilai | Arti |
| --- | --- |
| `completed` | semua slot hari itu tuntas |
| `partial` | sebagian tuntas |
| `missed` | tanggal lampau, ada yang belum tuntas |
| `today` | tanggal hari ini |
| `upcoming` | setelah hari ini |
| `paused` | dalam rentang jeda (personal) atau grup belum dimulai |

Personal: status tersimpan `completed`/`missed` dipakai apa adanya; bila belum tersimpan
diturunkan dari tanggal — lampau → `missed` (#7), hari ini → `today`, depan → `upcoming`.
Tanggal dalam `plan_pauses` → `paused` dan **menimpa** `missed`.

Grup: belum `is_started` → `paused`; semua porsi hari itu `done` → `completed`; sebagian →
`partial`; lampau → `missed`; hari ini → `today`; depan → `upcoming`.

### 3.3 Strip juz

Strip menunjuk **juz yang memuat ayat awal slot** (`quran.JuzForVerse`), untuk ayat mana pun —
tidak harus ayat pertama sebuah juz:

```json
{ "label": "Juz 2", "juz": 2 }
```

Berlaku untuk personal (`plan_schedules.start_position`) dan grup
(`group_relay_slots.start_surah/start_ayah`) — keputusan #1.

`juz` bernilai `null` **hanya** bila posisi tidak diketahui: porsi grup yang belum dibagi ayat
(`start_surah = 0`), atau ayat di luar mushaf.

> **Catatan riwayat:** semula strip hanya muncul bila slot dimulai *tepat* di ayat pertama sebuah
> juz (`quran.JuzStart`). Aturan itu dilepas karena plan yang dibagi per halaman/ayat hampir tidak
> pernah memulai hari di batas juz — pada satu plan nyata, 20 hari pertama semuanya menghasilkan
> `juz: null`, termasuk hari yang jelas-jelas berada di Juz 28 (66:1).

### 3.4 Timezone

Dari middleware `Timezone` (`X-Timezone` / `Time-Zone` → `users.timezone` → `Asia/Jakarta`),
masuk context lewat `timeutil.WithLocation`. Header invalid **diabaikan**, bukan `400`.
"Hari ini" = hari ini di zona itu. Tanggal porsi grup mengikuti kalender host grup.

### 3.5 Kepemilikan

Setiap query di-scope ke pemanggil. Tidak ada endpoint yang bisa membaca plan/grup orang lain,
termasuk dengan menebak id. Porsi milik anggota lain hanya muncul bila `open_for_relay`.

---

## 4. `GET /api/v1/calendar` — Kalender Bulanan

- **Auth:** Bearer token
- **Headers:** `X-Timezone` (opsional)
- **Query params:**

| Param | Tipe | Default | Keterangan |
| --- | --- | --- | --- |
| `month` | `YYYY-MM` | bulan berjalan (zona efektif) | |
| `from` / `to` | `YYYY-MM-DD` | awal/akhir bulan | Bila dikirim, `month` diabaikan. Maks **42 hari** |

**Response `200 OK`:**

```json
{
  "code": "200",
  "message": "success",
  "data": {
    "from": "2026-10-01",
    "to": "2026-10-31",
    "timezone": "Asia/Jakarta",
    "days": [
      {
        "date": "2026-10-12",
        "isToday": true,
        "schedules": [
          {
            "system": "personalPlan",
            "sourceId": "0f1c9b7e-1111-4a2b-8c3d-000000000001",
            "sourceName": "Khatam Ramadhan",
            "status": "today",
            "dayNumber": 7,
            "juz": { "label": "Juz 2", "juz": 2 }
          },
          {
            "system": "group",
            "sourceId": "9a3e5c2d-2222-4b3c-9d4e-000000000002",
            "sourceName": "Juz 4 Bareng",
            "status": "today",
            "dayNumber": 2,
            "juz": { "label": "Juz 2", "juz": 2 }
          }
        ],
        "totals": { "seconds": 900, "minutes": 15, "hours": 0.3, "pagesRead": 4, "isTargetMet": true }
      },
      {
        "date": "2026-10-13",
        "isToday": false,
        "schedules": [],
        "totals": { "seconds": 0, "minutes": 0, "hours": 0, "pagesRead": 0, "isTargetMet": false }
      }
    ]
  }
}
```

**_Catatan response:_**

- `days` **selalu lengkap**: setiap tanggal `from`…`to`, tanpa lubang, urut naik. Tanggal tanpa
  jadwal → `schedules: []`.
- `schedules` **tidak pernah `null`**; kosong = `[]`.
- `juz` bernilai `null` bila slot tidak mulai di awal juz.
- `schedules` di sini hanya **penanda hari**, bukan kartu: tanpa posisi ayat, `startTime`,
  `member`, atau `deepLink`. Detail ada di `/calendar/day`.
- `totals` memakai bentuk `Duration` analitik (§8.1). Diambil dari `user_daily_reading_stats`
  scope `personal` + `group`; hari tanpa rollup → nol. `isTargetMet` hanya dari segmen personal
  (§8.1, BR-GROUP-12).
- `days[].habits` berisi baris habit pada tanggal itu (lihat §6.2); selalu `[]` bila tidak ada,
  tidak pernah `null`. Habit tidak memengaruhi `totals` maupun `schedules`.

**Error:**

| HTTP | Code | Kapan |
| --- | --- | --- |
| `400` | `INVALID_DATE_RANGE` | `month`/`from`/`to` bukan format sah, atau `from` > `to` |
| `400` | `CALENDAR_RANGE_TOO_WIDE` | rentang > 42 hari |
| `401` | `UNAUTHORIZED` | token tidak ada/tidak sah |
| `429` | `TOO_MANY_REQUESTS` | rate limit |
| `500` | `INTERNAL_SERVER_ERROR` | query/DB gagal |

---

## 5. `GET /api/v1/calendar/week` — Strip Mingguan

- **Auth:** Bearer token
- **Headers:** `X-Timezone` (opsional)
- **Query params:**

| Param | Tipe | Default | Keterangan |
| --- | --- | --- | --- |
| `date` | `YYYY-MM-DD` | hari ini | Pekan yang memuat tanggal ini |
| `weekOffset` | integer | `0` | `1` = pekan lalu, `-1` = pekan depan |

**Response `200 OK`:**

```json
{
  "code": "200",
  "message": "success",
  "data": {
    "weekStart": "2026-10-12",
    "weekEnd": "2026-10-18",
    "timezone": "Asia/Jakarta",
    "days": [
      {
        "date": "2026-10-12",
        "dayName": "Sen",
        "isToday": true,
        "hasContent": true,
        "systems": ["personalPlan", "group"],
        "juz": { "label": "Juz 2", "juz": 2 }
      },
      {
        "date": "2026-10-13",
        "dayName": "Sel",
        "isToday": false,
        "hasContent": true,
        "systems": ["personalPlan"],
        "juz": { "label": "Juz 2", "juz": 2 }
      },
      {
        "date": "2026-10-14",
        "dayName": "Rab",
        "isToday": false,
        "hasContent": false,
        "systems": [],
        "juz": null
      }
    ]
  }
}
```

**_Catatan response:_**

- `days` **selalu tepat 7 entri**; `weekStart` selalu Senin, `weekEnd` selalu Minggu.
- `dayName` teks siap tampil (`Sen`…`Min`) — server yang menentukan indeks Senin, bukan locale klien.
- `systems` unik dari sistem yang punya jadwal hari itu; `[]` bila tidak ada. `habit` ikut bila
  ada habit entry pada hari itu.
- `juz` adalah strip **pertama** hari itu (personal diutamakan, lalu grup) karena strip hanya
  punya satu baris. Daftar strip lengkap ada di `/calendar`.
- `hasContent` = `len(systems) > 0` — pengganti `bulletCount` yang dihapus (#1). Habit ikut
  membuat `hasContent` menjadi `true`.

**Error:** sama dengan §4 (`INVALID_DATE_RANGE` untuk `date`/`weekOffset` tidak sah).

---

## 6. `GET /api/v1/calendar/day` — Agenda Harian

- **Auth:** Bearer token
- **Headers:** `X-Timezone` (opsional)
- **Query params:**

| Param | Tipe | Default | Keterangan |
| --- | --- | --- | --- |
| `date` | `YYYY-MM-DD` | hari ini | Tanggal agenda |

**Response `200 OK`:**

```json
{
  "code": "200",
  "message": "success",
  "data": {
    "date": "2026-10-12",
    "weekStart": "2026-10-12",
    "timezone": "Asia/Jakarta",
    "schedules": [
      {
        "id": "5b7d1e40-3333-4c5f-8a6b-000000000003",
        "system": "personalPlan",
        "sourceId": "0f1c9b7e-1111-4a2b-8c3d-000000000001",
        "sourceName": "Khatam Ramadhan",
        "title": "Hal. 25–28",
        "subtitle": "QS. Al-Baqarah: 142–176 · Juz 2",
        "status": "today",
        "dayNumber": 7,
        "startTime": null,
        "endTime": null,
        "prayerWindow": "subuh",
        "startedAt": "2026-10-12T05:04:00+07:00",
        "endedAt": "2026-10-12T05:19:00+07:00",
        "completedAt": null,
        "start": { "page": 29, "surah": 2, "verse": 142, "juz": 2, "surahNameId": "Al-Baqarah", "surahNameArabic": "البقرة" },
        "end": { "page": 32, "surah": 2, "verse": 176, "juz": 2, "surahNameId": "Al-Baqarah", "surahNameArabic": "البقرة" },
        "verseCount": 35,
        "estimatedReading": "15 mnt",
        "juz": { "label": "Juz 2", "juz": 2 },
        "isMine": true,
        "isOpenForRelay": false,
        "isOverdue": false,
        "member": null,
        "resumeFrom": { "page": 30, "surah": 2, "verse": 153, "juz": 2, "surahNameId": "Al-Baqarah", "surahNameArabic": "البقرة" },
        "deepLink": { "kind": "personalSchedule", "scheduleId": "5b7d1e40-3333-4c5f-8a6b-000000000003" }
      },
      {
        "id": "c1a2f3b4-4444-4d6a-9e7c-000000000004",
        "system": "group",
        "sourceId": "9a3e5c2d-2222-4b3c-9d4e-000000000002",
        "sourceName": "Juz 4 Bareng",
        "title": "Porsi 3",
        "subtitle": "QS. Al-Baqarah: 176–200 · Juz 2",
        "status": "taken",
        "dayNumber": 2,
        "startTime": "20:00",
        "endTime": "20:30",
        "prayerWindow": "isya",
        "startedAt": null,
        "endedAt": null,
        "completedAt": null,
        "start": { "page": 32, "surah": 2, "verse": 176, "juz": 2, "surahNameId": "Al-Baqarah", "surahNameArabic": "البقرة" },
        "end": { "page": 36, "surah": 2, "verse": 200, "juz": 2, "surahNameId": "Al-Baqarah", "surahNameArabic": "البقرة" },
        "verseCount": 25,
        "estimatedReading": "10 mnt",
        "juz": null,
        "isMine": true,
        "isOpenForRelay": false,
        "isOverdue": false,
        "member": { "id": "d9f0a1b2-5555-4e7b-8c9d-000000000005", "name": "Faru", "image": "https://storage.example.com/avatars/faru.jpg" },
        "resumeFrom": null,
        "deepLink": { "kind": "groupSlot", "groupId": "9a3e5c2d-2222-4b3c-9d4e-000000000002", "slotId": "c1a2f3b4-4444-4d6a-9e7c-000000000004" }
      }
    ],
    "counts": { "total": 2, "completed": 0, "remaining": 2, "missed": 0 },
    "groupInfo": { "groupId": "9a3e5c2d-2222-4b3c-9d4e-000000000002", "memberCount": 30, "dailyTargetPages": 4 },
    "plans": [
      { "system": "personalPlan", "sourceId": "0f1c9b7e-1111-4a2b-8c3d-000000000001", "sourceName": "Khatam Ramadhan", "status": "today", "hasSchedulesToday": true }
    ],
    "totals": { "seconds": 900, "minutes": 15, "hours": 0.3, "pagesRead": 4, "isTargetMet": true }
  }
}
```

### 6.1 Field `schedules[]`

| Field | personal | group | Keterangan |
| --- | --- | --- | --- |
| `id` | `scheduleId` | `slotId` | |
| `system` | `personalPlan` | `group` | `habit` dipancarkan lewat array `habits[]` (§6.2), bukan `schedules[]` |
| `sourceId` / `sourceName` | `planId` / nama plan | `groupId` / nama grup | |
| `title` | `Hal. 25–28` | `Porsi 3` | Diturunkan, bukan teks bebas |
| `subtitle` | `QS. Al-Baqarah: 142–176 · Juz 2` | sama | |
| `status` | `completed`/`missed`/`today`/`upcoming`/`paused` | `scheduled`/`taken`/`done`/`missed`, plus `paused` bila grup belum mulai | Label harian |
| `dayNumber` | nomor hari plan | nomor hari porsi | |
| `startTime` / `endTime` | **selalu `null`** (#8) | `HH:mm` bila porsi punya jam | |
| `prayerWindow` | key `subuh`…`night` atau `null` | sama | **Key saja**, tanpa label (#8) |
| `startedAt` / `endedAt` / `completedAt` | dari sesi baca | dari porsi | |
| `start` / `end` | `Position` | `Position` | `surah: 0` bila porsi belum dibagi |
| `verseCount` / `estimatedReading` | dari rentang | dari rentang | estimasi, `0` / `""` bila belum dibagi |
| `readingDuration` | `{seconds,minutes,hours}` baca **aktual** | selalu nol | `SUM(duration_seconds)`, bukan selisih timestamp; nol bila belum dibaca |
| `juz` | juz dari ayat awal, atau `null` bila posisi tak diketahui | idem | §3.3 |
| `isMine` | `true` | `assignee_id == aku` | Klien wajib memakai ini untuk "giliranmu", bukan `status` |
| `isOpenForRelay` | `false` | `open_for_relay` | Bisa `true` bersamaan `isMine` |
| `isOverdue` | `false` | tanggal < hari ini & belum `done` | cermin §3.20 |
| `member` | `null` | `{ id, name, image }` atau `null` | |
| `resumeFrom` | `Position` atau `null` | `null` | |
| `deepLink` | `{ kind: "personalSchedule", scheduleId }` | `{ kind: "groupSlot", groupId, slotId }` | |

**Urutan `schedules[]`:** yang punya `startTime` dulu (naik), lalu personal by `startedAt`, lalu
`sourceId` + `id` naik. Deterministik.

**`prayerWindow`** dari satu waktu acuan: `startedAt` → `completedAt` → `startTime` porsi grup →
`null`, dipetakan `timeutil.PrayerWindowKey`.

**`plans[]`** memuat plan/grup aktif pada tanggal itu yang **tidak menghasilkan** `schedules`
(mis. hari jeda, grup belum dimulai), supaya klien bisa menampilkan "Hari jeda" alih-alih hari
kosong.

**`counts`:** `total` = `len(schedules)`; `completed` = status `done`/`completed`;
`missed` = `missed`; `remaining` = `total − completed − missed`. Habit **tidak** ikut dihitung.

### 6.2 Field `habits[]`

Habit harian dipancarkan terpisah dari `schedules[]` — bentuknya bukan posisi ayat, jadi ia punya
array sendiri. **Setiap** habit aktif (`source = "manual"`) muncul di **setiap** tanggal sejak
`created_at`-nya (tanggal lokal user); tanggal sebelum habit dibuat tidak dibawa. Habit tanpa entry
tampil dengan `value: 0`. Habit `derived_tilawah` tidak muncul (sudah tercermin sebagai jadwal baca /
statistik harian).

| Field | Tipe | Keterangan |
| --- | --- | --- |
| `id` | string | ID habit |
| `title` | string | Nama habit |
| `iconKey` | string | Kunci ikon katalog habit |
| `mode` | string | `done` \| `increment` |
| `value` | int | Hitungan hari itu; `0` bila belum disentuh |
| `target` | int \| null | Kuota mode `increment`; `null` untuk mode `done` |
| `status` | string | `done` \| `inProgress` \| `pending` \| `missed` |

Agregasi dilakukan **di SQL** (`CalendarListHabitEntries`): `generate_series` tanggal × habit aktif
di-`LEFT JOIN` ke `habit_entries`, dan penentuan `done` ada di `CASE` SQL. Habit hanya ikut sejak
`created_at`-nya (dikonversi ke zona waktu user). Server hanya membentuk response — tidak ada N+1
atau penghitungan status di memori. `status` = `done` bila target tercapai (`mode done` dan
`value >= 1`, atau `mode increment` dan `value >= target`); `missed` bila tanggal sudah lewat dan
target tidak tercapai; `inProgress` bila hari ini/depan dan `0 < value < target`; `pending` bila
hari ini/depan dan `value = 0`.

Di `/calendar` (bulanan) dan `/calendar/week`, habit hanya menandai hari: `days[].habits[]` per
tanggal, `systems` memuat `"habit"`, dan `hasContent` menjadi `true`. Habit tidak menyumbang strip
`juz`.

**Error:** `400 INVALID_DATE_RANGE`, `401 UNAUTHORIZED`, `429 TOO_MANY_REQUESTS`,
`500 INTERNAL_SERVER_ERROR`.

---

## 7. Matriks kemungkinan (perilaku yang dijanjikan)

Semua baris di bawah **wajib** punya test.

### 7.1 Plan personal

| Kejadian | Kalender bulanan | Agenda harian |
| --- | --- | --- |
| Tidak punya plan | Tanggal tanpa entri personal | `schedules` hanya grup / `[]` |
| Plan aktif | Strip juz per tanggal terjadwal | Kartu per jadwal |
| Plan **dibatalkan** (`cancelled`) | **Hilang total** (#2) | — |
| Plan **selesai** (`completed`) | **Hilang total** (#3) | — |
| Plan dijeda (`plan_pauses`) | `status: paused`, `juz: null` | Entri `paused` di `plans[]` |
| Hari lampau, scheduler belum jalan | `status: missed` (#7) | `status: missed` |
| Hari ini belum dibaca | `status: today` | `status: today` |
| Jadwal mulai di tengah juz | `juz: null` | `juz: null`, kartu tetap ada |
| Plan berganti (tutup lalu buat baru) | Hanya plan aktif yang muncul | — |

### 7.2 Grup

| Kejadian | Kalender bulanan | Agenda harian |
| --- | --- | --- |
| Grup aktif, aku anggota | Strip juz porsi milikku + porsi terbuka | Kartu porsi milikku |
| Grup belum mulai (`isStarted:false`) | `status: paused` | Porsi `scheduled`, `paused` di `plans[]` |
| Grup **selesai** (`completed`) | **Hilang** (#6) | — |
| Grup **arsip** (`archived`) | **Hilang** (#6) | — |
| Grup **dihapus permanen** | **Hilang** — baris & porsi ter-cascade (#5) | — |
| Aku **keluar grup**, punya porsi `done` | Porsi `done`-ku **tetap tampil** (#4) | Kartu tetap ada (`isMine: true`) |
| Aku **keluar grup**, porsi `taken`/`scheduled`/`missed` | **Hilang** (dilepas via `OpenSlotsByAssignee`) | — |
| Aku host lalu grup selesai | Grup hilang; alur host menutup grup tidak diubah di sini | — |
| Porsi pemegang lain, **terbuka** | Tampil, `isMine:false` | Kartu "ambil porsi" |
| Porsi pemegang lain, tidak terbuka | Tidak tampil | Tidak tampil |
| Porsi tanpa pemegang, terbuka | Tampil, `member: null` | Kartu `member: null` |
| Porsi belum dibagi ayat | `juz: null` | `start.surah: 0` — "belum dibagi" |
| Aku di banyak grup | Semua grup tampil (tidak ada aturan satu-grup) | Semua porsi gabung dalam satu `schedules[]` |

### 7.3 Lintas sistem

| Kejadian | Perilaku |
| --- | --- |
| Personal & grup di tanggal sama | Dua entri `schedules` terpisah — inti fitur |
| Personal & grup, `juz` berbeda | Kalender menampilkan dua strip |
| Tidak ada plan & grup | `200`, `days` tetap lengkap dengan `schedules: []` |
| Tanggal masa depan tanpa jadwal | `schedules: []`, `isToday: false` |
| `X-Timezone` invalid | Fallback profil → `Asia/Jakarta`, bukan error |
| Bulan tanpa data | `200`, 28–31 entri kosong |

---

## 8. Rencana kerja

| # | Langkah | Catatan |
| --- | --- | --- |
| 1 | **Kontrak §11** di `api-contract.md` + BR-CAL di `business-rules.md` | Dokumen ini sumbernya |
| 2 | `db/queries/calendar.sql` | 6 query read-only, filter tanggal di SQL |
| 3 | `internal/calendar/entity` | Tipe response + port `Source` |
| 4 | `internal/calendar/repository` | Adapter Postgres |
| 5 | `internal/calendar/entity` | Aturan turunan (`ShouldEmit`, `JuzLabelFor`, `PersonalDayStatus`, `GroupDayStatus`) |
| 6 | `internal/calendar/usecase` | 3 method: `Month`, `Week`, `Day` |
| 7 | `internal/calendar/handler` | 3 handler + route |
| 8 | Test | Matriks §7 + wire shape |
| 9 | Migrasi indeks | `plan_schedules(scheduled_date)` |

> **Catatan struktur:** tidak ada package `domain` terpisah, dan tidak ada file kecil-kecil di
> `usecase`. Modul ini mengikuti pola yang sama dengan 16 modul lain: `entity / handler /
> repository / usecase`.
>
> Aturan yang **dipakai lebih dari satu perakit** tinggal di `entity`, sebagai method pada tipe
> yang bersangkutan — `GroupSlot.ShouldEmit` (BR-CAL-6), `JuzLabelFor` (BR-CAL-7),
> `PersonalDayStatus` (BR-CAL-3/5), `GroupDayStatus` (BR-CAL-4). Alasannya: `day.go`, `month.go`,
> dan `week.go` semuanya memakainya, jadi menaruhnya di salah satu perakit akan memaksa dua
> lainnya mengimpor file yang bukan urusannya.
>
> Aturan yang **hanya dipakai satu perakit** tinggal bersama pemakainya: `VerseSpan` dan
> `SortDaySchedules` ada di `usecase/day.go`. Kalau nanti `month`/`week` ikut memakainya,
> pindahkan ke `entity` — bukan menyalinnya.
>
> Tidak ada `time.Now()` di `entity` maupun di fungsi murni `day.go`: `today` selalu parameter,
> disuntikkan lewat `Service.WithToday`. Dijaga test `entity/rules_test.go` dan
> `usecase/matrix_test.go`.

**Query rencana** (semua owner-scoped, satu query per sumber per request):

- `FindActivePlanByUser`
- `ListCalendarSchedulesByUserRange` — personal, rentang
- `ListCalendarGroupsForUser` — grup aktif + porsi `done`-ku
- `ListCalendarGroupSlotsByGroupIDsRange` — porsi, rentang
- `ListCalendarPausesByUserRange`
- `ListCalendarDailyStatsByUserRange`

**Indeks:** satu-satunya indeks `plan_schedules` adalah `(plan_id, scheduled_date)`, sedangkan
kalender memfilter `scheduled_date` lintas plan. `group_relay_slots` sudah punya
`(group_id, scheduled_date)`.

---

## 9. Aturan bisnis (BR-CAL)

| Kode | Aturan |
| --- | --- |
| **BR-CAL-1** | Kalender hanya memetakan plan `active` dan grup `active`. Plan `cancelled`/`completed` dan grup `completed`/`archived` tidak pernah dipancarkan |
| **BR-CAL-2** | Setelah keluar grup, porsi `done` milik pembaca tetap tampil; porsi belum selesai tidak (sudah dilepas ke anggota lain) |
| **BR-CAL-3** | Status personal diturunkan dari tanggal bila belum tersimpan: lampau → `missed`, hari ini → `today`, depan → `upcoming`. Kalender tidak menunggu scheduler |
| **BR-CAL-4** | Status grup: belum mulai → `paused`; semua `done` → `completed`; sebagian → `partial`; lampau → `missed` |
| **BR-CAL-5** | Tanggal dalam `plan_pauses` → `paused`, menimpa `missed` |
| **BR-CAL-6** | `isMine` = `assignee_id == user`. Porsi tampil bila milik pembaca atau `open_for_relay` |
| **BR-CAL-7** | Strip juz menunjuk juz yang memuat ayat awal slot, untuk ayat mana pun; `null` hanya bila posisi tidak diketahui |
| **BR-CAL-8** | Kalender tidak mengirim jam untuk slot personal dan tidak mengirim label interval; `prayerWindow` hanya key |
| **BR-CAL-9** | Kalender tidak pernah menulis. `Idempotency-Key` tidak diberi efek |
| **BR-CAL-10** | Zona waktu dari header → profil → default; header invalid tidak menghasilkan error |

---

## 10. Yang masih di luar cakupan

| Elemen | Alasan | Keputusan |
| --- | --- | --- |
| Judul kustom (`Al-Kahfi`, `Juz 4 Bareng`) | Tidak ada kolom nama per jadwal/porsi | v1 turunan; kolom baru = keputusan terpisah |
| Jam sholat | Butuh falak + koordinat | Klien |
| Label interval (`Ba'da Subuh`) | Keputusan #8 | Klien |
| Hijriah (`Muharram 1448 H`) | Konversi | Klien |
| Menit per kartu | Hanya ada rollup harian | `estimatedReading` = estimasi, `readingDuration` = menit baca aktual per kartu, `totals` = rollup harian |

---

## 11. Roadmap implementasi

Delapan milestone, masing-masing **meninggalkan repo hijau** (`go build ./...` + `go test ./...`
lulus) dan bisa di-merge sendiri. Tidak ada milestone yang meninggalkan kode setengah jadi.

**Cara pakai:** centang `[x]` saat selesai. Satu milestone = satu PR. Jangan lompat ke M5 sebelum
M4 hijau — `Month` dan `Week` memakai ulang perakit `Day`, jadi bug M3 akan menggandakan bug.

> **Status: M0–M7 SELESAI.** Branch `feature/calendar`. `go build ./...`, `go vet ./...` lulus;
> `go test ./...` hijau (42 paket). R1 sudah diputuskan (lihat tabel risiko).

### Ringkasan milestone

- [x] **M0 — Fondasi** · migrasi + kontrak · *selesai*
- [x] **M1 — Query & entity** · `db/queries` + `entity` · *selesai*
- [x] **M2 — Domain** · aturan murni + test · *selesai*
- [x] **M3 — Adapter + usecase `Day`** · `repository` + `usecase` · *selesai*
- [x] **M4 — Delivery `GET /calendar/day`** · handler + wiring · *selesai*
- [x] **M5 — `GET /calendar`** · perakit bulanan · *selesai*
- [x] **M6 — `GET /calendar/week`** · perakit mingguan · *selesai*
- [x] **M7 — Penutup** · matriks §7 + sinkron dokumen · *selesai*

---

### M0 — Fondasi

> Tidak ada perilaku baru. Hanya fondasi.

- [x] **M0.1** Migrasi baru `migrations/0040_plan_schedules_date_idx.sql` (nomor terakhir `0039`)

  ```sql
  -- +goose Up
  CREATE INDEX IF NOT EXISTS idx_plan_schedules_scheduled_date
      ON plan_schedules(scheduled_date);

  -- +goose Down
  DROP INDEX IF EXISTS idx_plan_schedules_scheduled_date;
  ```
- [x] **M0.2** Salin indeks itu ke `db/schema.sql` — file ini sumber `sqlc generate`, bukan hasil otomatis dari `migrations/`
- [x] **M0.3** Tambah §11 ke `docs/core/api-contract.md` (bentuk dari §4–§6 dokumen ini) + entri §9 Endpoint Summary + tabel error §10
- [x] **M0.4** Tambah BR-CAL-1…10 ke `docs/core/business-rules.md`
- [x] **M0.5** **Putuskan R1** (`dailyTargetPages` tidak punya kolom) → **diputuskan: diturunkan dari target ayat ÷ jumlah porsi ÷ 10 ayat/halaman, dibulatkan ke atas, minimal 1, dan `0` bila target belum diisi.** Tidak ada kolom baru. Implementasi: `entity.GroupInfoRow.DailyTargetPages()`
- [x] **M0.6** Verifikasi helper yang akan dipakai — **jangan bikin ulang**, semuanya sudah ada:

  | Helper | Lokasi |
  | --- | --- |
  | `ParseDate`, `TodayIn`, `IsToday`, `IsPast`, `IsFuture` | `pkg/timeutil/timeutil.go` |
  | `WeekRangeFor`, `WeekRangeOffset`, `MonthRange` | `pkg/timeutil/timeutil.go` |
  | `WithLocation`, `LocationFromContext` | `pkg/timeutil/timeutil.go` |
  | `PrayerWindowKey`, `SecondsToMinutes` | `pkg/timeutil/timeutil.go` |
  | `JuzStart`, `VersesBetween`, `EstimatedReading` | `pkg/quran/metadata.go` |

- [x] **M0.7** Pastikan `appmiddleware.Timezone` tetap terpasang di root router (`router.go:60`) — TZ tidak di-parse di handler

**DoD M0**
- [x] `goose up` jalan, `goose down` bersih
- [x] `sqlc generate` tidak menghasilkan diff
- [x] R1 sudah diputuskan dan dicatat di dokumen ini
- [x] Kontrak §11 sudah direview

---

### M1 — Query & entity

> Data mentah tersedia, bentuk response beku.

**Query — `db/queries/calendar.sql`, semua owner-scoped, filter tanggal di SQL:**

- [x] **M1.1** `CalendarFindActivePlanByUser` — `khatam_plans` `status='active'` milik user
- [x] **M1.2** `CalendarListPersonalSchedules` — rentang tanggal, join `reading_sessions` untuk sesi paling awal/akhir
- [x] **M1.3** `CalendarListGroupSlots` — `group_relay_slots` rentang tanggal, filter `group_id` milik user
- [x] **M1.4** `CalendarListPauses` — `plan_pauses` rentang jeda milik plan user
- [x] **M1.5** `CalendarListDailyStats` — `user_daily_reading_stats` rentang, `scope` ikut dikembalikan
- [x] **M1.6** `FindCalendarGroupCompletedAt` — **tidak dibuat**: `completedAt` grup tidak dipakai di wire shape mana pun (§4–§6); status grup diturunkan dari porsi (`BR-CAL-4`), jadi query ini tidak dibutuhkan
- [x] **M1.7** `CalendarListGroupInfos` — `khatam_groups` + `group_members`: `member_count`, `slot_count`, `target_date`, `start_date`, `host_timezone`, `is_started`, `target_start_*`/`target_end_*` (untuk R1)
- [x] **M1.8** `sqlc generate`, commit `db/generated/calendar.sql.go`

**Entity — `internal/calendar/entity/calendar.go`:**

- [x] **M1.9** Struct response: `MonthResponse`, `DayResponse`, `WeekResponse`, `MonthDay`, `WeekDay`, `DaySchedule`, `DayTotals`, `JuzLabel`, `Position`, `Member`, `DeepLink`, `PlanInfo`, `GroupInfo`, `Counts`
- [x] **M1.10** Tag JSON **hanya** pada struct response; struct query memakai tipe generated
- [x] **M1.11** Port `Source` di package entity (bukan usecase): `FindActivePlan`, `ListPersonalSchedules`, `ListGroupSlots`, `ListPauses`, `ListDailyStats`, `ListGroupInfos` — mengembalikan entity, **bukan** row generated
- [x] **M1.12** Test marshal/unmarshal `Position` — enam field selalu hadir (`handler_test.go`: `TestDaySchedule_PositionShape`)
- [x] **M1.13** `GroupInfoRow.DailyTargetPages()` + test tabel (R1) — `entity/calendar_test.go`

**Catatan wajib**

- `khatam_groups.target_date` itu `DATE`, **bukan** `dailyTargetPages` (R1 → diturunkan di Go)
- `plan_schedules` **tidak punya** `completed_at`; ambil dari `reading_sessions.ended_at` (R2)
- `plan_schedules.status` hanya `completed`/`missed` (CHECK); sisanya turunan §3.2
- Posisi ayat disimpan `JSONB` — pakai bentuk `Position` terpadu (§3.1 `api-contract.md`)

**DoD M1**
- [x] `sqlc generate` bersih, `go build ./...` lulus
- [x] `go test ./internal/calendar/entity/...` hijau
- [x] Tidak ada query yang menarik seluruh tabel lalu memotong di memori

---

### M2 — Aturan turunan (murni)

> Semua keputusan bisnis di sini. Tanpa DB, tanpa `time.Now()`.

- [x] **M2.1** `entity.PersonalDayStatus(storedStatus *string, date, today time.Time, paused bool) string` (BR-CAL-3, BR-CAL-5)
- [x] **M2.2** `entity.GroupDayStatus(isStarted bool, slots []GroupSlot, date, today time.Time) string` (BR-CAL-4)
- [x] **M2.3** `entity.JuzLabelFor(surah, ayah int) *JuzLabel` pakai `quran.JuzStart` (BR-CAL-7)
- [x] **M2.4** `entity.GroupSlot.ShouldEmit(userID) bool` (BR-CAL-6)
- [x] **M2.5** Filter plan/grup `active` ditegakkan di SQL (`db/queries/calendar.sql`), bukan di Go — BR-CAL-1, BR-CAL-2
- [x] **M2.6** `usecase/day.go` — `SortDaySchedules(items []entity.DaySchedule)` sesuai urutan §6.1
- [x] **M2.7** `usecase/day.go` — `VerseSpan(startSurah, startAyah, endSurah, endAyah int) (count int, estimated string)`

**Test wajib M2** (`entity/rules_test.go`)

- [x] **M2.8** Batas hari: kemarin → `missed`, hari ini → `today`, besok → `upcoming` (tanggal tetap, tanpa `time.Now()`)
- [x] **M2.9** `paused` menimpa `missed`
- [x] **M2.10** Grup belum mulai → `paused` walau tanggal lampau
- [x] **M2.11** Slot di tengah juz tetap dapat strip juz yang benar; ayat di luar mushaf → `nil`
- [x] **M2.12** `GroupSlot.ShouldEmit`: milikku / terbuka / milik orang lain / sudah keluar grup

**DoD M2**

- [x] `go test ./internal/calendar/usecase/...` hijau
- [x] Tidak ada import `database/sql`, `pgx`, atau panggilan `time.Now()` di package ini

---

### M3 — Adapter Postgres + usecase `Day`

> Satu endpoint bisa dirakit penuh, dites tanpa DB.

- [x] **M3.1** `repository/calendar_repository.go` — implement `entity.Source` di atas `db/generated`
- [x] **M3.2** Mapping row → entity di `calendar_repository.go` (termasuk decode posisi & `int4` nullable)
- [x] **M3.3** `usecase/service.go` — `New(repo entity.Source) *Service` + seam `todayFunc`/`WithToday` (R6)
- [x] **M3.4** `usecase/day.go` — `Day(ctx, userID, date, loc)` merakit `schedules`, `counts`, `prayerWindow`, `plans`, `groupInfo`, `totals` (perakit ini dipakai ulang M5/M6)
- [x] **M3.5** `buildTotals` di `usecase/day.go` — `totals` dari stats `personal`+`group`; `Duration{seconds,minutes,hours}` aturan §8.1 via `timeutil.SecondsToMinutes`
- [x] **M3.6** `usecase/day_test.go` dengan `fakeSource`

**Test wajib M3**

- [x] **M3.7** Personal + grup **bersamaan** dalam satu `schedules[]` — `TestCalendar_PersonalAndGroupSameDay`
- [x] **M3.8** Hari jeda → `plans[]` berisi `paused`, `schedules` kosong — `TestCalendar_PausedPlan_StatusPaused`
- [x] **M3.9** Grup belum mulai → `paused` — `TestCalendar_GroupNotStarted_StatusPaused`
- [x] **M3.10** Porsi terbuka (`isMine:false`) ikut tampil — `TestCalendar_OpenRelaySlot_OtherOwner`
- [x] **M3.11** `startTime` personal **selalu `nil`** (BR-CAL-8)
- [x] **M3.12** `schedules` kosong → `[]`, bukan `null` — `TestGetDay_SuccessShape`

**DoD M3**

- [x] Satu query per sumber per request — dilarang N+1
- [x] `go test ./internal/calendar/...` hijau

---

### M4 — Delivery `GET /api/v1/calendar/day`

- [x] **M4.1** `handler/handler.go` — `New(svc *usecase.Service)`; `appmiddleware.UserID(r.Context())` kosong → `apperror.ErrUnauthorized`
- [x] **M4.2** `parseDate` lokal: kosong → `s.today(loc)`; gagal → `apperror.ErrInvalidDateRange` (`400 INVALID_DATE_RANGE`)
- [x] **M4.3** `container/services.go` — `calendarRepo := calendarrepo.New(dbPool)`, `calendarService := calendarusecase.New(calendarRepo)`
- [x] **M4.4** `container/http.go` — `calendar: calendarhandler.New(svc.calendar)`
- [x] **M4.5** `httpserver/router.go` — `api.Route("/calendar", ...)` + `Use(dependencies.AuthMiddleware)` + `Get("/day", ...)`
- [x] **M4.6** Tambah field ke `Dependencies` struct, kompilasi lulus

**Test wajib M4** (`handler/handler_test.go`)

- [x] **M4.7** Tanpa token → `401` — `TestGetDay_RequiresAuth`
- [x] **M4.8** `date` invalid → `400 INVALID_DATE_RANGE` — `TestGetDay_InvalidDate`
- [x] **M4.9** Sukses → wire shape persis §6 — `TestGetDay_SuccessShape`

**DoD M4**

- [x] Endpoint hidup; user tanpa data → `200` dengan `schedules: []`
- [x] TZ diambil dari `timeutil.LocationFromContext`, **tidak** di-parse ulang di handler

---

### M5 — `GET /api/v1/calendar` (bulanan)

- [x] **M5.1** `usecase/month.go` — `Month(ctx, userID, from, to, loc)`; satu set query untuk seluruh rentang lalu kelompokkan per tanggal
- [x] **M5.2** `days` **selalu lengkap** `from`…`to`, tanpa lubang, urut naik
- [x] **M5.3** Validasi `to < from` → `400 INVALID_DATE_RANGE` — `TestCalendar_ReversedRange_Rejected` / `TestGetCalendar_ReversedRange`
- [x] **M5.4** Rentang > 42 hari → `400 CALENDAR_RANGE_TOO_WIDE` (kode baru di `apperror`) — `TestCalendar_RangeTooWide_Rejected` / `TestGetCalendar_RangeTooWide`
- [x] **M5.5** `month` (`YYYY-MM`) lewat `timeutil.MonthRange`; `from`/`to` menang bila dikirim
- [x] **M5.6** Handler `GetCalendar` + route `Get("/", ...)`

**Test wajib M5**

- [x] **M5.7** Bulan 31 hari lengkap, tanggal tanpa data tetap muncul dengan `schedules: []` — `TestCalendar_NoPlanNoGroup_DaysStillComplete`
- [x] **M5.8** Bulan tanpa data → `200`, 28–31 entri kosong — `TestCalendar_EmptyMonth_StillFullGrid`
- [x] **M5.9** Rentang 43 hari ditolak
- [x] **M5.10** `from > to` ditolak

**DoD M5**

- [x] Tidak ada query per tanggal (R4) — review wajib

---

### M6 — `GET /api/v1/calendar/week` (mingguan)

- [x] **M6.1** `usecase/week.go` — `Week(ctx, userID, date, weekOffset, loc)`
- [x] **M6.2** `weekStart` selalu Senin (`timeutil.WeekRangeFor`), `days` **tepat 7**
- [x] **M6.3** `systems` unik per hari; `juz` = strip pertama (personal dulu); `hasContent` = `len(systems)>0`
- [x] **M6.4** `dayName` dari indeks Senin server, bukan locale klien
- [x] **M6.5** Handler `GetWeek` + route `Get("/week", ...)`
- [x] **M6.6** `weekOffset` negatif = pekan depan. **Bug ditemukan test:** `timeutil.WeekRangeOffset` meng-clamp nilai negatif ke `0` (parameternya `weeksAgo`), sehingga `weekOffset=-1` diam-diam mengembalikan pekan berjalan. Diperbaiki: pergeseran dihitung dari `weekStart`

**Test wajib M6**

- [x] **M6.6** `weekOffset` `-1` / `0` / `1` — `TestCalendar_WeekOffset_Navigates`
- [x] **M6.7** Pekan menyeberang bulan — `TestCalendar_Week_CrossesMonthBoundary`
- [x] **M6.8** Pekan tanpa data → 7 entri, semua `hasContent:false` — `TestCalendar_Week_EmptyWeek_NoContent`

**DoD M6**

- [x] `days` selalu 7, tidak pernah 6 atau 8

---

### M7 — Penutup

- [x] **M7.1** Tutup matriks §7.1 — plan personal (9 baris). **7 dari 9** terbukti unit test
- [x] **M7.2** Tutup matriks §7.2 — grup (13 baris). **10 dari 13** terbukti unit test
- [x] **M7.3** Tutup matriks §7.3 — lintas sistem (6 baris). Semua 6 terbukti
- [x] **M7.4** Nama test menyebut kode keputusan, mis. `TestCalendar_LeftGroup_KeepsDoneSlots`
- [x] **M7.5** Test anti-`time.Now()`: geser `today` ±1 hari, status harus ikut bergeser (R6) — `TestCalendar_StatusShiftsWithToday`, `TestCalendar_TodayFlagFollowsClock`
- [x] **M7.6** Test grup `completed`/`archived` **tidak pernah** muncul (R3) — `TestCalendar_GroupCompleted_NeverEmitted`, `TestCalendar_GroupArchived_NeverEmitted`
- [ ] **M7.7** Cek `EXPLAIN` `CalendarListPersonalSchedules` memakai `idx_plan_schedules_scheduled_date` — **manual, butuh DB hidup**, tidak dijalankan di sesi ini
- [x] **M7.8** Review akhir: §11 `api-contract.md` **persis** sama dengan response nyata

**DoD M7**

- [x] `go build ./...` + `go test ./...` hijau (42 paket)
- [ ] **Setiap baris §7 punya test yang benar-benar meng-assert perilakunya** — 5 baris di bawah
      belum bisa dibuktikan unit test (lihat catatan M7)
- [x] Dokumen kontrak, BR-CAL, dan kode tidak saling bertentangan

**Catatan M7 — kejujuran cakupan.** Audit akhir menemukan bahwa "semua baris §7 punya test"
terlalu kuat. Yang benar:

*Baris yang **tidak** terbukti unit test* (5 dari 28):

| Baris §7 | Kenapa tidak terbukti |
| --- | --- |
| §7.1 plan `cancelled` | Difilter di SQL (`status='active'`). Test usecase memakai `fakeSource` kosong, jadi hanya membuktikan usecase tidak mengarang entri — kalau `WHERE`-nya salah, test tetap hijau |
| §7.1 plan `completed` | idem |
| §7.2 grup `completed` | idem |
| §7.2 grup `archived` | idem |
| §7.2 grup dihapus permanen | idem (cascade DB) |

Jaminan sesungguhnya untuk kelima baris itu ada di `WHERE` clause `db/queries/calendar.sql` dan
hanya bisa dibuktikan lewat **test integrasi DB**, yang tidak ada di CI repo ini. Karena itu M7.7
(cek `EXPLAIN`) juga masih terbuka.

*Celah yang **sudah ditutup*** setelah audit — sebelumnya nama test menjanjikan lebih dari yang
di-assert:

| Test baru | Menutup |
| --- | --- |
| `TestCalendar_FutureDay_IsTodayFalse` | §7.3 `isToday: false` (sebelumnya hanya sisi `true` yang diuji) |
| `TestCalendar_PausedPlan_PlanInfoPaused` | §7.1 kolom `plans[]` berisi `paused` |
| `TestCalendar_GroupNotStarted_PlanInfoPaused` | §7.2 kolom `plans[]` berisi `paused` |
| `TestCalendar_GroupNotStarted_SlotStillEmitted` | §7.2 porsi grup belum mulai tetap muncul |

Seluruh test matriks ada di `internal/calendar/usecase/matrix_test.go`; aturan murni di
`internal/calendar/entity/rules_test.go`.

---

### Urutan commit

- [x] `feat(calendar): add plan_schedules scheduled_date index` — M0.1–M0.2
- [x] `docs(calendar): contract §11 + BR-CAL` — M0.3–M0.4
- [x] `feat(calendar): sqlc queries + entity types` — M1
- [x] `feat(calendar): pure rules (status, juz, filtering, order) in usecase` — M2
- [x] `feat(calendar): postgres adapter + Day usecase` — M3
- [x] `feat(calendar): GET /calendar/day` — M4
- [x] `feat(calendar): GET /calendar (month)` — M5
- [x] `feat(calendar): GET /calendar/week` — M6
- [x] `test(calendar): cover §7 matrix + docs sync` — M7

---

### Risiko & keputusan tertunda

| # | Risiko | Dampak | Mitigasi | Status |
| --- | --- | --- | --- | --- |
| R1 | **`dailyTargetPages` tidak punya kolom** — `khatam_groups` hanya punya `target_date`/`target_start_*`/`target_end_*` | `groupInfo.dailyTargetPages` di §6 tidak bisa diisi tanpa mengarang | Turunkan dari target ayat ÷ jumlah porsi ÷ 10 ayat/halaman, bulat ke atas, minimal 1, `0` bila target kosong. **Tanpa kolom baru** | **SELESAI** — `GroupInfoRow.DailyTargetPages()` + 6 test tabel |
| R2 | `plan_schedules` tidak punya `completed_at` | `completedAt` personal harus dari sesi terakhir | Pakai `reading_sessions.ended_at` — masuk M1.2 | selesai |
| R3 | Filter grup `active` bisa terlupa | Melanggar BR-CAL-1, ketahuan di produksi | Filter `status='active'` **di SQL** + test M7.6 | selesai |
| R4 | `week`/`month` gampang jadi N+1 | 31 query per request | Query rentang sekali + kelompokkan di memori | selesai |
| R5 | `Position` JSONB bisa berbentuk lama | Response beda bentuk | Reuse mapper posisi terpadu + test M1.12 | selesai |
| R6 | `time.Now()` menyelinap ke domain | Test flaky, bug pergeseran hari | `today` jadi parameter di fungsi murni **dan** seam `Service.WithToday` + test M7.5 | selesai |
| R7 | `timeutil.WeekRangeOffset` meng-clamp `weeksAgo` negatif ke `0` | `weekOffset=-1` (pekan depan) diam-diam mengembalikan pekan berjalan | Ditemukan test M6.6; pergeseran dihitung dari `weekStart` di `usecase/week.go` (helper tidak diubah agar pemakai lain tidak terpengaruh) | selesai |

---

### Estimasi kasar

| M | Ukuran | Isi |
| --- | --- | --- |
| M0 | XS | migrasi + dokumen + putuskan R1 |
| M1 | S | 6 query + entity |
| M2 | M | aturan murni, paling banyak test |
| M3 | L | adapter + perakit `Day` |
| M4 | S | handler + wiring |
| M5 | M | perakit bulanan |
| M6 | S | perakit mingguan |
| M7 | M | menutup matriks |

Urutan pengerjaan **wajib M0 → M1 → M2 → M3**, karena M2 dan M3 bergantung pada bentuk entity
di M1. M5 dan M6 baru boleh mulai setelah M4 hijau.
