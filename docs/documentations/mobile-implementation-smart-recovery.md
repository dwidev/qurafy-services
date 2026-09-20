# Mobile Implementation Guide: Smart Recovery & Missed Schedule Handling

Dokumen ini memandu implementasi mobile app (Flutter) untuk menangani jadwal tilawah yang terlewat (*missed schedule*), penguncian tilawah hari ini (*schedule lock*), serta alur pemulihan jadwal (*Smart Recovery / Plan Regeneration*).

---

## 1. Konsep Utama & User Flow

```
[User Buka App / Detail Plan]
          │
          ▼
GET /api/v1/tracker/khatam/plans/active (atau /overview)
          │
     ┌────┴──────────────────────────┐
     │ hasMissedSchedule == true?    │
     └────┬──────────────────────────┘
          ├─────────────── YES ────────────────────────┐
          ▼                                            ▼
[Today Card / Button Terkunci]              [Tampilkan Banner / Modal]
  - isLocked: true                            "Jadwal tilawah kemarin terlewat"
  - lockReason: MISSED_SCHEDULE...            CTA: [Atur Ulang Jadwal (Recovery)]
          │                                            │
          │                                            ▼
          │                                 [User Pilih Target Date Baru]
          │                                            │
          │                                            ▼
          │                             POST /plans/:id/regenerate
          │                                            │
          │                                            ▼
          └─────────────── SUKSES ◄────────────────────┘
                          │
                          ▼
            [Plan Berhasil Di-regenerate]
            - hasMissedSchedule -> false
            - isLocked -> false
            - User lanjut tilawah hari ini
```

---

## 2. Perubahan Model Data di Mobile (Dart)

### 2.1 OverviewProgress Model

Tambahkan field `hasMissedSchedule` dan `missedDaysCount`:

```dart
class OverviewProgress {
  final int dayNumber;
  final int totalDays;
  final int percentCompleted;
  final int daysRemaining;
  final int streak;
  final int exactDaysDone;
  final bool hasMissedSchedule;
  final int missedDaysCount;

  OverviewProgress({
    required this.dayNumber,
    required this.totalDays,
    required this.percentCompleted,
    required this.daysRemaining,
    required this.streak,
    required this.exactDaysDone,
    required this.hasMissedSchedule,
    required this.missedDaysCount,
  });

  factory OverviewProgress.fromJson(Map<String, dynamic> json) {
    return OverviewProgress(
      dayNumber: json['dayNumber'] as int? ?? 1,
      totalDays: json['totalDays'] as int? ?? 0,
      percentCompleted: json['percentCompleted'] as int? ?? 0,
      daysRemaining: json['daysRemaining'] as int? ?? 0,
      streak: json['streak'] as int? ?? 0,
      exactDaysDone: json['exactDaysDone'] as int? ?? 0,
      hasMissedSchedule: json['hasMissedSchedule'] as bool? ?? false,
      missedDaysCount: json['missedDaysCount'] as int? ?? 0,
    );
  }
}
```

### 2.2 Schedule / CurrentSchedule Model

Tambahkan field `isLocked` dan `lockReason`:

```dart
class CurrentScheduleOverview {
  final String id;
  final int dayNumber;
  final DateTime scheduledDate;
  final ReadingPosition startPosition;
  final ReadingPosition endPosition;
  final int verseCount;
  final String estimatedReading;
  final bool isToday;
  final String status;
  final bool isLocked;
  final String? lockReason;
  final SessionSummary? sessionSummary;

  CurrentScheduleOverview({
    required this.id,
    required this.dayNumber,
    required this.scheduledDate,
    required this.startPosition,
    required this.endPosition,
    required this.verseCount,
    required this.estimatedReading,
    required this.isToday,
    required this.status,
    required this.isLocked,
    this.lockReason,
    this.sessionSummary,
  });

  factory CurrentScheduleOverview.fromJson(Map<String, dynamic> json) {
    return CurrentScheduleOverview(
      id: json['id'] as String,
      dayNumber: json['dayNumber'] as int? ?? 0,
      scheduledDate: DateTime.parse(json['scheduledDate'] as String),
      startPosition: ReadingPosition.fromJson(json['startPosition']),
      endPosition: ReadingPosition.fromJson(json['endPosition']),
      verseCount: json['verseCount'] as int? ?? 0,
      estimatedReading: json['estimatedReading'] as String? ?? '',
      isToday: json['isToday'] as bool? ?? false,
      status: json['status'] as String? ?? '',
      isLocked: json['isLocked'] as bool? ?? false,
      lockReason: json['lockReason'] as String?,
      sessionSummary: json['sessionSummary'] != null
          ? SessionSummary.fromJson(json['sessionSummary'])
          : null,
    );
  }
}
```

---

## 3. UI/UX Behavior & State Handling

### 3.1 State Terkunci (Locked State)

Ketika `currentSchedule.isLocked == true` atau `progress.hasMissedSchedule == true`:

1. **Tombol "Mulai Baca" / Card Hari Ini**:
   - Tampilkan visual terkunci (misal icon gembok atau badge "Perlu Penyesuaian").
   - Saat card/tombol ditekan, cegah navigasi ke Reader Screen. Tampilkan modal dialog: **"Jadwal Terlewat Ditemukan"**.
2. **Action Banner di Dashboard / Detail Screen**:
   - Tampilkan banner peringatan di atas Today Card: *"Ada jadwal tilawah yang terlewat. Sesuaikan jadwalmu agar target khatam tetap tercapai."*
   - CTA Button: **"Atur Ulang Jadwal (Smart Recovery)"**.

### 3.2 Alur Recovery (Regenerate Modal / Screen)

1. Buka bottom sheet / dialog konfirmasi penyesuaian jadwal.
2. Tampilkan informasi:
   - Sisa ayat/halaman yang belum dibaca.
   - Posisi aktual terakhir yang sudah dibaca user.
   - Pilihan Target Selesai (`targetDate`):
     - **Opsi A (Porsi Tetap Santai):** Menambah hari / mengundurkan `targetDate`.
     - **Opsi B (Target Tetap):** Mempertahankan `targetDate` lama dengan konsekuensi porsi bacaan harian bertambah.
3. Saat user klik simpan/konfirmasi, panggil API regenerate:

```http
POST /api/v1/tracker/khatam/plans/{planId}/regenerate
Content-Type: application/json
Authorization: Bearer <token>

{
  "targetDate": "2026-10-15T00:00:00Z"
}
```

4. Setelah sukses:
   - Refresh state dashboard (`GET /api/v1/tracker/khatam/plans/active` atau panggil event BLoC/Provider terkait).
   - Tampilkan snackbar sukses: *"Jadwal berhasil disesuaikan!"*.
   - Tombol baca hari ini otomatis terbuka (`isLocked: false`).

---

## 4. Endpoint Checklist

| Endpoint | Kegunaan | Header Wajib |
| --- | --- | --- |
| `GET /api/v1/tracker/khatam/plans/active` | Mendapatkan plan aktif, `progress.hasMissedSchedule`, dan status `currentSchedule.isLocked`. | `Authorization`, `X-Timezone` |
| `GET /api/v1/tracker/khatam/plans/:id/overview` | Mendapatkan ringkasan detail plan, status lock pada objek `today`, dan riwayat konsistensi. | `Authorization`, `X-Timezone` |
| `POST /api/v1/tracker/khatam/plans/:id/regenerate` | Melakukan smart recovery jadwal. Payload: `{"targetDate": "<ISO8601>"}`. | `Authorization`, `X-Timezone` |
