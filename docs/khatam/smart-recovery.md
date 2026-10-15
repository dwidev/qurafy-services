# Backend Specification: Smart Recovery & Missed Schedule Handling

Dokumen ini mendefinisikan perubahan kontrak API, business logic, dan behavior database untuk penanganan jadwal tilawah terlewat (_missed schedule_) dan penyesuaian ulang jadwal (_plan regeneration_).

---

## 1. Latar Belakang & Problem Statement

Ketika seorang user melewatkan satu atau lebih hari membaca (`missed schedule`):

1. Target harian menjadi tertinggal/out-of-sync dari total target khatam.
2. User tidak boleh langsung loncat membaca jadwal hari ini tanpa penyesuaian posisi atau jadwal.
3. Streak tilawah berturut-turut (_consecutive reading days_) harus terputus (kembali ke 0).
4. Histori bacaan masa lalu (`reading_sessions` dan status `missed` pada `PlanSchedule` lama) **HARUS TETAP ADA** agar data analitik & kalender konsistensi mencatat riwayat tilawah secara akurat.

---

## 2. Perubahan Kontrak API

Catatan routing: Seluruh endpoint mengikuti base routing `/api/v1/tracker/khatam/...` sesuai `internal/httpserver/router.go` dan `docs/core/api-contract.md`.

### 2.1 `GET /api/v1/tracker/khatam/plans/active`

Melayani active plan screen di mobile app. Menambahkan indikator recovery pada `progress` dan status lock pada `currentSchedule`:

```json
{
  "code": "200",
  "message": "success",
  "data": {
    "plan": {
      "id": "f8c3b2a1-1234-5678-90ab-cdef12345678",
      "name": "Khatam Ramadhan",
      "startDate": "2026-09-06T00:00:00Z",
      "targetDate": "2026-10-06T00:00:00Z",
      "status": "active"
    },
    "currentSchedule": {
      "id": "d1c2b3a4-5678-90ab-cdef-1234567890ab",
      "dayNumber": 10,
      "scheduledDate": "2026-09-15T00:00:00Z",
      "startPosition": { "surah": 2, "verse": 142, "page": 22, "juz": 2 },
      "endPosition": { "surah": 2, "verse": 252, "page": 41, "juz": 2 },
      "verseCount": 111,
      "estimatedReading": "25 menit",
      "isToday": true,
      "status": "today",
      "isLocked": true,
      "lockReason": "MISSED_SCHEDULE_NEEDS_RECOVERY",
      "sessionSummary": null
    },
    "progress": {
      "dayNumber": 10,
      "totalDays": 30,
      "percentCompleted": 25,
      "daysRemaining": 20,
      "streak": 0,
      "exactDaysDone": 7,
      "hasMissedSchedule": true,
      "missedDaysCount": 2
    }
  }
}
```

### 2.2 `GET /api/v1/tracker/khatam/plans/:id/overview`

Melayani plan detail screen di mobile app. Menambahkan field status recovery pada `progress` serta flag locking pada `today`:

```json
{
  "code": "200",
  "message": "success",
  "data": {
    "plan": {
      "id": "f8c3b2a1-1234-5678-90ab-cdef12345678",
      "name": "Khatam Ramadhan",
      "startDate": "2026-09-06T00:00:00Z",
      "targetDate": "2026-10-06T00:00:00Z",
      "status": "active"
    },
    "progress": {
      "dayNumber": 10,
      "totalDays": 30,
      "percentCompleted": 25,
      "daysRemaining": 20,
      "streak": 0,
      "exactDaysDone": 7,
      "hasMissedSchedule": true,
      "missedDaysCount": 2
    },
    "schedulesSummary": {
      "total": 30,
      "upcoming": 18,
      "completed": 7,
      "missed": 2
    },
    "today": {
      "id": "d1c2b3a4-5678-90ab-cdef-1234567890ab",
      "dayNumber": 10,
      "scheduledDate": "2026-09-15T00:00:00Z",
      "startPosition": { "surah": 2, "verse": 142, "page": 22, "juz": 2 },
      "endPosition": { "surah": 2, "verse": 252, "page": 41, "juz": 2 },
      "verseCount": 111,
      "estimatedReading": "25 menit",
      "status": "today",
      "isLocked": true,
      "lockReason": "MISSED_SCHEDULE_NEEDS_RECOVERY",
      "sessionSummary": null
    },
    "schedules": [],
    "consistency": []
  }
}
```

#### Rincian Field Baru:

| Field                                             | Tipe             | Keterangan                                                                                                                                                       |
| ------------------------------------------------- | ---------------- | ---------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `progress.hasMissedSchedule`                      | `boolean`        | `true` jika terdapat jadwal berstatus `missed` yang belum diselesaikan melalui regenerasi (`scheduled_date >= COALESCE(last_regenerated_at::date, start_date)`). |
| `progress.missedDaysCount`                        | `int`            | Total akumulasi seluruh hari terlewat sejak awal plan dibuat.                                                                                                    |
| `progress.streak`                                 | `int`            | Reset ke `0` jika ada hari tilawah kemarin yang tidak diselesaikan.                                                                                              |
| `currentSchedule.isLocked` / `today.isLocked`     | `boolean`        | Bernilai `true` jika `progress.hasMissedSchedule == true`, mencegah pembacaan langsung sebelum dilakukan regenerasi/Smart Recovery.                              |
| `currentSchedule.lockReason` / `today.lockReason` | `string \| null` | `"MISSED_SCHEDULE_NEEDS_RECOVERY"` ketika terkunci, atau `null` jika tidak terkunci.                                                                             |

---

### 2.3 `POST /api/v1/tracker/khatam/plans/:id/regenerate`

Endpoint untuk menyesuaikan ulang sisa jadwal (Smart Recovery).

**Request Payload:**

```json
{
  "targetDate": "2026-10-09T00:00:00Z"
}
```

_(Opsional: `targetDate` boleh sama dengan `targetDate` lama jika user memilih mengejar ketertinggalan dengan meningkatkan target halaman harian)._

**Aturan Bisnis Regenerate di Backend:**

1. **Validasi Target Date**:
   - `targetDate` harus sama dengan atau setelah hari ini (`targetDate >= today`). Jika sebelum hari ini, tolak dengan error 400 (`target date must be today or in the future`).
2. **Posisi Awal Baru (`current_position`)**:
   - Ambil ayat/halaman terakhir yang sudah diselesaikan dari tabel `reading_sessions` (posisi aktual user).
   - Jika belum pernah ada session bacaan, gunakan `start_position` asli dari plan.
3. **Penanganan Schedule Lama**:
   - Schedule masa lalu bertanda `completed` $\rightarrow$ **Pertahankan** (jangan diubah).
   - Schedule masa lalu bertanda `missed` $\rightarrow$ **Pertahankan** (jangan dihapus) agar kalender tilawah tetap menampilkan hari bolong.
   - Schedule mulai hari ini (`today`) dan masa depan (`upcoming`) $\rightarrow$ **Hapus** dan gantikan dengan deretan schedule baru.
4. **Generate Schedule Baru**:
   - Mulai dari tanggal hari ini (`today`) sampai `targetDate` baru.
   - Distribusikan sisa halaman (dari posisi aktual terakhir s/d halaman 604) secara proporsional ke sisa hari.
5. **Reset State Recovery**:
   - Simpan timestamp regenerasi pada kolom `khatam_plans.last_regenerated_at = now()`.
   - Evaluasi `hasMissedSchedule` hanya memvalidasi `missed` yang tanggalnya $\ge$ tanggal regenerasi terakhir. Setelah regenerate sukses, `hasMissedSchedule` otomatis bernilai `false` dan schedule `today` langsung terbuka (`isLocked: false`).

---

## 3. Logika Perhitungan Streak

Streak dihitung berdasarkan kontinuitas hari penyelesaian (`completed`):

- Jika user membaca hari ini dan kemarin $\rightarrow$ `streak = streak + 1`.
- Jika user membaca hari ini tapi kemarin `missed` $\rightarrow$ `streak = 1`.
- Jika hari kemarin `missed` dan hari ini belum membaca $\rightarrow$ `streak = 0`.

---

## 4. Checklist Verifikasi Backend

- [ ] Kolom `last_regenerated_at` (nullable timestamptz) ditambahkan pada tabel `khatam_plans`.
- [ ] Query active plan & overview mengembalikan `hasMissedSchedule`, `missedDaysCount`, `isLocked`, dan `lockReason`.
- [ ] Streak otomatis bernilai `0` ketika ada jeda hari tanpa tilawah.
- [ ] Endpoint regenerate tidak menghapus record `reading_sessions` lama.
- [ ] Endpoint regenerate tidak menghapus record `PlanSchedule` berstatus `missed` dari hari-hari lampau.
- [ ] Schedule baru di-generate mulai dari `today` dengan start position = actual last reading position.
- [ ] Setelah regenerate berhasil, `hasMissedSchedule` bernilai `false` dan schedule hari ini tidak terkunci.
