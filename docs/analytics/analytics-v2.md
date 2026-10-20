# Backend Analytics V2 Specification & API Contract

Dokumen ini mendefinisikan spesifikasi penyempurnaan endpoint `GET /api/v1/analytics` agar kalkulasi agregasi data dilakukan di sisi backend (Single Source of Truth), sehingga aplikasi mobile (Flutter) tidak perlu melakukan komputasi berat di memori.

---

## 1. Problem Statement

Saat ini respons `GET /api/v1/analytics` hanya menyediakan array mentah `dailyStats` dan `comparison` sederhana. Akibatnya, client Flutter harus:

1. Memotong array `dailyStats` secara manual untuk menghasilkan bar mingguan (`weeklyBars`).
2. Menghitung manual total detik, halaman, estimasi juz, dan persentase untuk `monthlyOverview`.
3. Membagi tanggal menjadi 4 bucket manual (Minggu 1 s/d Minggu 4) untuk `monthlyBreakdown`.
4. Melakukan kalkulasi tanggal kalender (`leadDays`, padding hari, status per tanggal) untuk kalender konsistensi.
5. Terbatas pada `days: 35` dan belum bisa memfilter analitik bulan/tahun tertentu secara spesifik.

---

## 2. API Contract Update

- **Endpoint:** `GET /api/v1/analytics`
- **Auth:** Bearer Token (JWT)
- **Headers:** `X-Timezone: Asia/Jakarta` (opsional, default: `Asia/Jakarta`)
- **Query Parameters:**
  - `month` (integer, opsional, `1-12`, default: bulan berjalan)
  - `year` (integer, opsional, default: tahun berjalan)
  - `weekOffset` (integer, opsional, default: `0`; `0` = minggu ini, `1` = minggu lalu, dst. Nilai negatif di-clamp ke `0`. Menggeser `weeklyOverview` dan `comparison.thisWeek/lastWeek`)
  - `days` (integer, opsional, default: `35`, min: `7`, max: `90`)
  - `recentLimit` (integer, opsional, default: `5`, max: `20`)

> **Backdate:** `month` + `year` menavigasi `monthlyOverview`/`comparison.thisMonth/lastMonth` ke bulan lampau (dirender sebagai bulan penuh); `weekOffset` menavigasi `weeklyOverview`/`comparison.thisWeek/lastWeek` ke minggu lampau (Senin–Minggu penuh). Keduanya boleh digabung.

---

## 3. JSON Response Schema (`200 OK`)

```json
{
  "code": "200",
  "message": "success",
  "data": {
    "summary": {
      "totalReadingSeconds": 259200,
      "totalPagesRead": 1812,
      "totalVersesRead": 15400,
      "totalSessionsCount": 148,
      "totalKhatamCompleted": 3,
      "totalActiveDays": 104,
      "currentStreak": 7,
      "longestStreak": 14,
      "lastActiveDate": "2026-09-18"
    },
    "weeklyOverview": {
      "weekRange": "15 - 21 Sep 2026",
      "totalDurationSeconds": 15480,
      "totalPagesRead": 70,
      "dailyTargetMinutes": 20,
      "bars": [
        {
          "day": "Sen",
          "date": "2026-09-15",
          "durationMinutes": 25,
          "pagesRead": 10,
          "isTargetMet": true,
          "isToday": false
        },
        {
          "day": "Sel",
          "date": "2026-09-16",
          "durationMinutes": 20,
          "pagesRead": 8,
          "isTargetMet": true,
          "isToday": false
        },
        {
          "day": "Rab",
          "date": "2026-09-17",
          "durationMinutes": 0,
          "pagesRead": 0,
          "isTargetMet": false,
          "isToday": false
        },
        {
          "day": "Kam",
          "date": "2026-09-18",
          "durationMinutes": 45,
          "pagesRead": 18,
          "isTargetMet": true,
          "isToday": false
        },
        {
          "day": "Jum",
          "date": "2026-09-19",
          "durationMinutes": 30,
          "pagesRead": 12,
          "isTargetMet": true,
          "isToday": false
        },
        {
          "day": "Sab",
          "date": "2026-09-20",
          "durationMinutes": 15,
          "pagesRead": 6,
          "isTargetMet": false,
          "isToday": false
        },
        {
          "day": "Min",
          "date": "2026-09-21",
          "durationMinutes": 20,
          "pagesRead": 8,
          "isTargetMet": true,
          "isToday": true
        }
      ]
    },
    "monthlyOverview": {
      "month": "September",
      "year": 2026,
      "monthLabel": "1 - 30 September 2026",
      "totalDurationSeconds": 66600,
      "totalPagesRead": 255,
      "totalVersesRead": 1820,
      "juzEstimate": 12.8,
      "completionPercentage": 42,
      "weeksBreakdown": [
        {
          "weekNumber": 1,
          "label": "1 - 7 Sep",
          "pagesRead": 60,
          "durationMinutes": 180,
          "activeDays": 7
        },
        {
          "weekNumber": 2,
          "label": "8 - 14 Sep",
          "pagesRead": 55,
          "durationMinutes": 165,
          "activeDays": 6
        },
        {
          "weekNumber": 3,
          "label": "15 - 21 Sep",
          "pagesRead": 70,
          "durationMinutes": 210,
          "activeDays": 6
        },
        {
          "weekNumber": 4,
          "label": "22 - 30 Sep",
          "pagesRead": 70,
          "durationMinutes": 210,
          "activeDays": 5
        }
      ],
      "calendar": [
        {
          "date": "2026-09-01",
          "dayNumber": 1,
          "status": "completed",
          "durationMinutes": 25,
          "pagesRead": 8
        },
        {
          "date": "2026-09-02",
          "dayNumber": 2,
          "status": "missed",
          "durationMinutes": 0,
          "pagesRead": 0
        },
        {
          "date": "2026-09-21",
          "dayNumber": 21,
          "status": "today",
          "durationMinutes": 20,
          "pagesRead": 8
        },
        {
          "date": "2026-09-22",
          "dayNumber": 22,
          "status": "upcoming",
          "durationMinutes": 0,
          "pagesRead": 0
        }
      ]
    },
    "speedInsight": {
      "averageMinutesPerPage": 3.5,
      "primeTimeWindow": "Ba'da Subuh",
      "timeDistribution": {
        "subuh": 40,
        "dhuha": 15,
        "dzuhur": 10,
        "ashar": 5,
        "maghrib": 15,
        "isya": 10,
        "night": 5
      }
    },
    "comparison": {
      "thisWeek": {
        "durationSeconds": 15480,
        "pagesRead": 70,
        "sessionCount": 9
      },
      "lastWeek": {
        "durationSeconds": 13320,
        "pagesRead": 60,
        "sessionCount": 7
      },
      "thisMonth": {
        "durationSeconds": 66600,
        "pagesRead": 255,
        "sessionCount": 38
      },
      "lastMonth": {
        "durationSeconds": 54720,
        "pagesRead": 210,
        "sessionCount": 31
      }
    },
    "recentSessions": [
      {
        "id": "c1f729b8-18e9-4e5a-9092-75d3154be201",
        "scope": "personal",
        "planId": "e44d3209-4081-424b-b27b-fb3eefcf2301",
        "scheduleId": "s1234567-1234-5678-90ab-cdef12345678",
        "title": "Target Khatam Ramadhan #1",
        "dayNumber": 12,
        "startedAt": "2026-09-18T06:15:00+07:00",
        "endedAt": "2026-09-18T07:00:00+07:00",
        "durationSeconds": 2700,
        "startPosition": {
          "page": 120,
          "surah": 5,
          "verse": 82,
          "juz": 7,
          "surahNameId": "Al-Ma'idah",
          "surahNameArabic": "المائدة"
        },
        "endPosition": {
          "page": 130,
          "surah": 6,
          "verse": 35,
          "juz": 7,
          "surahNameId": "Al-An'am",
          "surahNameArabic": "الأنعام"
        },
        "isCompleted": true
      }
    ],
    "completedPlans": [
      {
        "id": "plan-completed-001",
        "title": "Khatam Ramadhan 1447H",
        "totalDays": 30,
        "totalReadingMinutes": 750,
        "completedAt": "2026-03-20T18:00:00+07:00"
      }
    ]
  }
}
```

---

## 4. Field Definitions & Business Logic

### A. `weeklyOverview`

1. `weekRange`: String label rentang tanggal minggu berjalan (Senin s/d Minggu).
2. `bars`: Selalu berisi **7 item** (Senin s/d Minggu).
3. `isTargetMet`: `true` jika `durationMinutes >= dailyTargetMinutes` atau ada sesi tilawah yang diselesaikan hari itu.
4. `isToday`: `true` khusus untuk hari ini (berdasarkan timezone user).

### B. `monthlyOverview`

1. `monthLabel`: Label rentang tanggal bulan (contoh: `"1 - 30 September 2026"`).
2. `juzEstimate`: Nilai float estimasi juz (`totalPagesRead / 20.0`).
3. `completionPercentage`: Persentase tilawah terhadap total halaman mushaf (`(totalPagesRead / 604) * 100`).
4. `weeksBreakdown`: Array 4 minggu agregat dalam bulan tersebut (Minggu 1: tgl 1-7, Minggu 2: tgl 8-14, Minggu 3: tgl 15-21, Minggu 4: tgl 22-akhir bulan).
5. `calendar`: Array seluruh hari dalam bulan tersebut (28 - 31 hari) dengan `status`:
   - `"completed"`: Ada riwayat tilawah (`durationMinutes > 0` atau `pagesRead > 0`).
   - `"missed"`: Tanggal sudah lewat dan tidak ada aktivitas tilawah.
   - `"today"`: Tanggal hari ini.
   - `"upcoming"`: Tanggal masa depan pada bulan tersebut.

---

## 5. Manfaat Integrasi Backend

| Skenario                 | Sebelum (Kalkulasi Client)                                    | Sesudah (Backend Provided)              |
| ------------------------ | ------------------------------------------------------------- | --------------------------------------- |
| **Weekly Bar Chart**     | Flutter filter `dailyStats`, kalkulasi hari & timezone manual | Langsung render array `bars` 7 item     |
| **Monthly Hero Stats**   | Flutter loop `dailyStats` menjumlahkan detik & halaman        | Langsung ambil nilai `monthlyOverview`  |
| **Weekly Breakdown**     | Flutter kalkulasi rumus pembagian 4 bucket                    | Langsung iterate `weeksBreakdown`       |
| **Consistency Calendar** | Flutter looping matriks kalender & cek status per tanggal     | Langsung consume array `calendar`       |
| **Timezone Sensitivity** | Rentan salah tanggal saat pergantian hari/lintas tengah malam | Akurat sesuai server query per timezone |
