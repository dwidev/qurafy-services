# Mobile Implementation Guide: Mode Jeda (Pause Mode)

Dokumen ini memandu implementasi Mode Jeda di aplikasi Qurafy (Flutter): dari membuat UI, menyambung ke API, sampai menangani semua keadaan tepi. Rujukan kontrak: `docs/core/api-contract.md` §3.13 & §3.14. Rujukan aturan bisnis: `docs/core/business-rules.md` §3.2 (`BR-PAUSE-1` … `BR-PAUSE-12`).

Backend sudah selesai dan teruji. Yang dibutuhkan dari sisi mobile: satu alur jeda, satu alur lanjut, dan penyesuaian kecil di layar yang sudah ada (dashboard, plan detail, reader, kalender, analytics).

---

## 1. Konsep Utama

Jeda **bukan status rencana**. Status rencana tetap `active` selama dijeda, dan jeda bukan rencana kedua. Konsekuensi untuk mobile:

| Hal | Perilaku |
| --- | --- |
| Rencana kedua saat dijeda | Tetap ditolak (`KHATAM_PLAN_ALREADY_ACTIVE`). Jangan sembunyikan tombol "buat rencana" lalu membiarkan user menekannya. |
| Riwayat bacaan | Tidak berubah, tidak hilang, tidak bisa diubah oleh jeda maupun lanjut. |
| Hari di dalam rentang jeda | Berstatus `paused` (turunan dari server). **Bukan** `missed`, bukan hari gagal. |
| Target tanggal | **Belum** bergeser saat jeda dinyatakan. Server mengirim proyeksi; pergeseran nyata terjadi saat lanjut. |
| Membaca saat dijeda | Tetap boleh. Reader dan penyelesaian jadwal tetap berfungsi, dan bacaan itu menggeser posisi lanjutan. |
| Pengingat harian | Dihentikan selama jeda (dikerjakan di fase Pengingat, lihat §11). |

### User flow

```
[Plan Detail: menu "Jeda rencana"]
        │
        ▼
[Bottom sheet: pilih tanggal selesai + alasan (opsional)]
  - batas tanggal mengikuti paket
  - tampilkan proyeksi target setelah jeda
  - chip alasan: Sakit / Safar / Nifas / Pekerjaan / Lainnya
  - catatan bebas opsional (maks 280 karakter)
        │
        ▼
POST /plans/:id/pause   { endDate, requestId }
        │
   ┌────┴─────────────────────────┐
   │ 422 batas paket dilampaui?   │──YES──▶ [Tampilkan pesan batas + angka]
   └────┬─────────────────────────┘
        │ 200
        ▼
[Banner jeda muncul di Dashboard, Detail, dan Reader]
  plan.isPaused = true, plan.pausedUntil = tanggal selesai
        │
        ▼
[User menekan "Lanjut sekarang"]   (opsional; tanpa ini server lanjut otomatis
        │                           setelah pausedUntil lewat)
        ▼
POST /plans/:id/resume  { requestId }
        │
        ▼
[Dialog pergeseran target]
  shift.oldTargetDate → shift.newTargetDate (+N hari)
        │
        ▼
[Refresh dashboard + detail; jadwal sudah disusun ulang]
```

---

## 2. Perubahan Model Data (Dart)

### 2.1 `PlanPause`

```dart
/// Alasan jeda. Satu nilai per chip di UI; `null` berarti pengguna tidak
/// memilih alasan (diizinkan).
enum PauseReason {
  sick('sick', 'Sedang sakit'),
  travel('travel', 'Safar & perjalanan'),
  work('work', 'Pekerjaan padat'),
  menstruation('menstruation', 'Haid'),
  family('family', 'Urusan keluarga'),
  rest('rest', 'Butuh istirahat'),
  other('other', 'Lainnya');

  const PauseReason(this.code, this.label);

  final String code;
  final String label;

  static PauseReason? fromCode(String? code) {
    if (code == null) return null;
    for (final value in PauseReason.values) {
      if (value.code == code) return value;
    }
    return null; // kode baru dari server: tampilkan tanpa label chip
  }
}

class PlanPause {
  final String id;
  final String planId;
  final int sequence;
  final DateTime startDate;
  final DateTime endDate;
  final int shiftDays;
  final PauseReason? reasonCode;
  final String? reasonNote;

  PlanPause({
    required this.id,
    required this.planId,
    required this.sequence,
    required this.startDate,
    required this.endDate,
    required this.shiftDays,
    this.reasonCode,
    this.reasonNote,
  });

  factory PlanPause.fromJson(Map<String, dynamic> json) {
    return PlanPause(
      id: json['id'] as String? ?? '',
      planId: json['planId'] as String? ?? '',
      sequence: json['sequence'] as int? ?? 0,
      startDate: DateTime.parse(json['startDate'] as String),
      endDate: DateTime.parse(json['endDate'] as String),
      shiftDays: json['shiftDays'] as int? ?? 0,
      reasonCode: PauseReason.fromCode(json['reasonCode'] as String?),
      reasonNote: json['reasonNote'] as String?,
    );
  }

  /// Rentang jeda inklusif; dipakai untuk menandai hari di kalender.
  bool covers(DateTime date) {
    final day = DateTime(date.year, date.month, date.day);
    final start = DateTime(startDate.year, startDate.month, startDate.day);
    final end = DateTime(endDate.year, endDate.month, endDate.day);
    return !day.isBefore(start) && !day.isAfter(end);
  }
}
```

### 2.2 `KhatamPlan` — tiga field baru

```dart
class KhatamPlan {
  // ... field yang sudah ada
  final bool isPaused;
  final DateTime? pausedUntil;
  final List<PlanPause> pauses;

  bool get hasPauseHistory => pauses.isNotEmpty;

  factory KhatamPlan.fromJson(Map<String, dynamic> json) {
    return KhatamPlan(
      // ... field yang sudah ada
      isPaused: json['isPaused'] as bool? ?? false,
      pausedUntil: json['pausedUntil'] != null
          ? DateTime.parse(json['pausedUntil'] as String)
          : null,
      pauses: (json['pauses'] as List<dynamic>? ?? const [])
          .map((e) => PlanPause.fromJson(e as Map<String, dynamic>))
          .toList(),
    );
  }
}
```

`pausedUntil` bernilai `null` saat rencana berjalan. Jangan pakai `isPaused` dari cache lama untuk memutuskan apakah perlu memanggil resume — server yang memutuskan (§7).

### 2.3 `PlanSchedule` dan status `paused`

```dart
class PlanSchedule {
  // ... field yang sudah ada
  final bool isPaused;
  final DateTime? pausedUntil;
  // status bisa bernilai 'completed' | 'missed' | 'today' | 'upcoming' | 'paused'
}

/// Status jadwal yang dikenal. `paused` ada di sini, tetapi TIDAK PERNAH
/// disimpan server sebagai status jadwal: nilainya turunan dari rentang jeda.
enum ScheduleStatus { completed, missed, today, upcoming, paused, unknown }

ScheduleStatus scheduleStatusFrom(String? raw) {
  switch (raw) {
    case 'completed':
      return ScheduleStatus.completed;
    case 'missed':
      return ScheduleStatus.missed;
    case 'today':
      return ScheduleStatus.today;
    case 'upcoming':
      return ScheduleStatus.upcoming;
    case 'paused':
      return ScheduleStatus.paused;
    default:
      return ScheduleStatus.unknown;
  }
}
```

Aturan tampilan: `paused` **tidak boleh** diberi warna atau ikon yang sama dengan `missed`. Hari jeda bukan kegagalan.

### 2.4 `PlanSummary` (payload `GET /plans/:id/overview`)

Tambah `isPaused`, `pausedUntil`, `pauses` dengan pola yang sama seperti §2.2.

---

## 3. Integrasi API

Semua request mutasi memakai `requestId` (UUID v4) untuk idempotency. Header wajib sama seperti endpoint tracker lain: `Authorization`, `X-App-Key`, `X-App-Secret`, `X-Timezone`.

### 3.1 Jeda rencana

```http
POST /api/v1/tracker/khatam/plans/{planId}/pause
Content-Type: application/json
```

```json
{
  "endDate": "2026-09-20",
  "reasonCode": "sick",
  "reasonNote": "demam tiga hari"
}
```

`reasonCode` dan `reasonNote` **opsional**. `reasonCode` salah satu dari `sick`, `travel`, `work`, `menstruation`, `family`, `rest`, `other` — satu nilai per chip, nilainya harus sama persis dengan yang dikirim klien. `reasonNote` maksimal 280 karakter dan hanya boleh dikirim bersama `reasonCode`.
`postpartum` juga diterima server sebagai nilai cadangan untuk chip nifas; aplikasi versi ini tidak memakainya.

`endDate` adalah **tanggal saja** dengan format `YYYY-MM-DD`. Jangan kirim ISO8601 penuh dengan jam (`2026-09-20T00:00:00Z`) — server menolaknya sebagai format salah.

Response `200 OK`:

```json
{
  "code": "200",
  "message": "Success pause the plan",
  "data": {
    "plan": {
      "id": "f8c3b2a1-1234-5678-90ab-cdef12345678",
      "status": "active",
      "isPaused": true,
      "pausedUntil": "2026-09-20T00:00:00Z",
      "pauses": [
        {
          "sequence": 1,
          "startDate": "2026-09-18T00:00:00Z",
          "endDate": "2026-09-20T00:00:00Z",
          "shiftDays": 0,
          "reasonCode": "sick",
          "reasonNote": "demam tiga hari"
        }
      ]
    },
    "projection": {
      "projectedTargetDate": "2026-10-09T00:00:00Z",
      "shiftDays": 3
    }
  }
}
```

Catatan penting:

- `projection.shiftDays` adalah **perkiraan** sebesar panjang jeda yang dijadwalkan. Bila user melanjut lebih awal, pergeseran nyata lebih kecil (§3.2).
- `pause.shiftDays` masih `0` selama jeda berjalan; nilainya terisi saat jeda berakhir.

### 3.2 Lanjut (resume)

```http
POST /api/v1/tracker/khatam/plans/{planId}/resume
Content-Type: application/json
```

```json
{ "requestId": "9d1a77c4-2b1e-4a7d-9a3b-6c5f0e2d8b44" }
```

Response `200 OK`:

```json
{
  "code": "200",
  "message": "Success resume the plan",
  "data": {
    "plan": {
      "status": "active",
      "isPaused": false,
      "pausedUntil": null,
      "pauses": [
        { "sequence": 1, "startDate": "2026-09-18T00:00:00Z", "endDate": "2026-09-18T00:00:00Z", "shiftDays": 1 }
      ]
    },
    "shift": {
      "oldTargetDate": "2026-10-06T00:00:00Z",
      "newTargetDate": "2026-10-07T00:00:00Z",
      "shiftDays": 1,
      "resumedFrom": { "page": 42, "surah": 2, "verse": 255, "juz": 3, "surahNameId": "Al-Baqarah", "surahNameArabic": "البقرة" }
    },
    "schedules": []
  }
}
```

`shift.shiftDays` inilah yang ditampilkan ke pengguna (`BR-PAUSE-12`). `schedules` berisi baris jadwal baru dari tanggal lanjut sampai target baru.

Contoh di atas sengaja memakai kasus **lanjut lebih awal**: jeda direncanakan sampai 20 Sep, tetapi pengguna melanjut pada 18 Sep, sehingga baris jeda dipotong menjadi satu hari (`shiftDays: 1`) dan target hanya bergeser satu hari. Itulah sebabnya `shift.shiftDays` bisa lebih kecil daripada `projection.shiftDays` yang ditampilkan saat jeda dinyatakan — dan alasan dialog "Jeda selesai" harus memakai angka dari `shift.*`, bukan angka proyeksi.

### 3.3 Field baru di payload yang sudah dipakai

| Payload | Field baru |
| --- | --- |
| `GET /plans/active` (`data.plan`) | `isPaused`, `pausedUntil`, `pauses[]` |
| `GET /plans/:id` (`data`) | idem |
| `GET /plans/:id/overview` (`data.plan`) | idem |
| `GET /today` (`data`) | `isPaused`, `pausedUntil` |
| `status` pada objek jadwal, `today`, `schedules[]`, `consistency[]`, `monthlyOverview.calendar[]` | nilai baru `paused` |

### 3.4 Error yang mungkin diterima

| HTTP | Code | Arti untuk UI |
| --- | --- | --- |
| `400` | `PAUSE_END_DATE_REQUIRED` | Tanggal selesai belum dipilih atau formatnya bukan `YYYY-MM-DD`. |
| `400` | `PAUSE_REASON_INVALID` | Kode alasan di luar daftar, atau catatan diisi tanpa kode alasan. |
| `400` | `PAUSE_REASON_NOTE_TOO_LONG` | Catatan alasan lebih dari 280 karakter. |
| `400` | `INVALID_REQUEST` | Tanggal selesai sebelum tanggal mulai jeda. |
| `404` | `KHATAM_PLAN_NOT_FOUND` | Rencana tidak ada atau bukan milik user ini. |
| `409` | `KHATAM_PLAN_NOT_ACTIVE` | Rencana sudah selesai atau dibatalkan; jeda tidak berlaku. |
| `409` | `PLAN_NOT_PAUSED` | Tombol lanjut ditekan saat rencana tidak dijeda (biasanya sudah lanjut otomatis). Perlakukan sebagai sukses: refresh state. |
| `422` | `PAUSE_DURATION_EXCEEDED` | Panjang jeda melampaui batas paket. Pesan server sudah memuat angkanya — tampilkan apa adanya. |
| `422` | `PAUSE_COUNT_EXCEEDED` | Jumlah jeda per rencana sudah habis. |
| `422` | `PAUSE_TOTAL_SHIFT_EXCEEDED` | Total pergeseran target sudah mencapai batas paket. |

Semua pesan 422 dari server sudah berbahasa Indonesia dan menyebut angkanya. **Tampilkan pesan server, jangan menggantinya sendiri** — supaya angka batas selalu konsisten dengan backend.

---

## 4. Lapisan Data di Mobile

```dart
abstract class KhatamRepository {
  Future<PauseResult> pausePlan({
    required String planId,
    required DateTime endDate,
    required String requestId,
  });

  Future<ResumeResult> resumePlan({
    required String planId,
    required String requestId,
  });
}
```

```dart
class PauseResult {
  final KhatamPlan plan;
  final DateTime projectedTargetDate;
  final int projectedShiftDays;
}

class ResumeResult {
  final KhatamPlan plan;
  final DateTime oldTargetDate;
  final DateTime newTargetDate;
  final int shiftDays;
  final ReadingPosition resumedFrom;
  final List<PlanSchedule> schedules;
}
```

Implementasi Dio:

```dart
@override
Future<PauseResult> pausePlan({
  required String planId,
  required DateTime endDate,
  required String requestId,
}) async {
  final response = await _dio.post(
    '/api/v1/tracker/khatam/plans/$planId/pause',
    data: {
      'endDate': _dateOnly(endDate), // yyyy-MM-dd
      'requestId': requestId,
    },
  );

  final data = response.data['data'] as Map<String, dynamic>;
  final projection = data['projection'] as Map<String, dynamic>;

  return PauseResult(
    plan: KhatamPlan.fromJson(data['plan'] as Map<String, dynamic>),
    projectedTargetDate: DateTime.parse(projection['projectedTargetDate'] as String),
    projectedShiftDays: projection['shiftDays'] as int? ?? 0,
  );
}

String _dateOnly(DateTime value) =>
    '${value.year.toString().padLeft(4, '0')}-'
    '${value.month.toString().padLeft(2, '0')}-'
    '${value.day.toString().padLeft(2, '0')}';
```

**`requestId` tidak wajib dikirim.** Server menurunkan kunci idempotency dari isi permintaan, jadi pengiriman ulang yang identik — double-tap, atau retry setelah response hilang — tidak membuat jeda kedua dan tidak memakan kuota. Resume juga aman: pengulangan mengembalikan hasil yang sama, bukan menyusun ulang jadwal dua kali.

Kalau tetap ingin mengirim `requestId`, ikuti aturan: satu `requestId` per aksi, dipakai ulang saat retry, dan **baru** saat aksinya memang berbeda (mis. memperpanjang jeda).

```dart
final requestId = const Uuid().v4();
// Simpan di state aksi; kalau request gagal karena jaringan, kirim ulang
// dengan requestId yang sama.
```

Yang tetap perlu diperhatikan tanpa `requestId`: **nonaktifkan tombol selama request berjalan**. Kunci idempotency menjaga data tetap benar, tetapi dua request paralel dari dua aksi berbeda (mis. jeda lalu perpanjang dalam waktu yang sama) tetap diproses berurutan oleh server.

---

## 5. UI: Membedakan Tiga Keadaan

Plan Detail dan Dashboard punya tiga keadaan yang harus terlihat berbeda:

| Keadaan | Sumber data | Tampilan |
| --- | --- | --- |
| Berjalan | `isPaused == false` | Seperti sekarang. |
| Dijeda | `isPaused == true` | Banner jeda, tombol baca tetap aktif, CTA "Lanjut sekarang". |
| Jeda berakhir menunggu lanjut | `isPaused == true && pausedUntil < hari ini` | Banner "Masa jeda sudah selesai" + CTA "Lanjut". Server akan melanjutkan otomatis pada request berikutnya, jadi keadaan ini biasanya hanya muncul sekali. |

### 5.1 Entry point jeda

Tempatkan di Plan Detail, bukan di Dashboard: jeda adalah keputusan tentang perjalanan, bukan aksi harian.

```
[Plan Detail]
  AppBar: ⋮ → "Jeda rencana"
  atau kartu di bawah progress: "Sedang tidak bisa membaca rutin? Jeda rencanamu"
```

Jangan tampilkan tombol jeda saat `plan.status != active`, dan jangan tampilkan saat `isPaused == true` (yang tersedia saat itu adalah "Lanjut" dan "Perpanjang", §5.4).

### 5.2 Bottom sheet jeda

```
┌─────────────────────────────────────────────┐
│  Jeda rencana                               │
│                                             │
│  Sampai kapan?                              │
│  [ 20 Sep 2026            ▾ ]               │
│                                             │
│  Hari ini 18 Sep → 20 Sep = 3 hari          │
│                                             │
│  Alasan (opsional)                          │
│  [Sakit] [Safar] [Nifas] [Pekerjaan] [Lain] │
│  Catatan (opsional, 0/280)                  │
│  ┌───────────────────────────────────────┐  │
│  │                                       │  │
│  └───────────────────────────────────────┘  │
│                                             │
│  Selama jeda:                               │
│  • Rentetan harianmu dibekukan              │
│  • Tidak ada bacaan yang hilang             │
│  • Target khatam bergeser jadi 9 Okt 2026   │
│                                             │
│  Sisa jeda di paketmu: 1 dari 2             │
│                                             │
│          [ Batal ]   [ Jeda sekarang ]      │
└─────────────────────────────────────────────┘
```

Batas tanggal di date picker:

- Angka batas **tidak** di-hardcode di klien. Baca dari `GET /api/v1/me/entitlements` → `limits`: `maxDaysPerPause`, `maxPausesPerPlan`, `maxTotalShiftDays` (nilai `0` = tanpa batas, yaitu Pro). Paket Gratis saat ini `5 / 2 / 10`.
- Tanggal mulai jeda = hari ini, kecuali jadwal hari ini sudah `completed` — saat itu mulai besok, sehingga batas atasnya bergeser satu hari. Ambil ini dari `today.status == 'completed'` pada data yang sudah dimuat.
- Berhenti menawarkan jeda saat kuota habis; tampilkan alasannya, bukan tombol yang selalu gagal.

```dart
/// Batas jeda datang dari server, bukan konstanta di aplikasi.
/// Nilai 0 berarti tier tersebut tanpa batas (Pro).
final limits = entitlements.limits; // dari GET /me/entitlements

bool canPause = limits.maxPausesPerPlan == 0
    || plan.pauses.length < limits.maxPausesPerPlan;
```

Perhitungan proyeksi di sisi klien harus memakai rumus server:

```dart
/// target baru = target lama + seluruh hari jeda (shift tercatat + rentang berjalan)
DateTime projectedTarget(KhatamPlan plan) {
  final totalShift = plan.pauses.fold<int>(0, (sum, pause) {
    if (pause.shiftDays > 0) return sum + pause.shiftDays;
    return sum + pause.endDate.difference(pause.startDate).inDays + 1;
  });

  return plan.targetDate.add(Duration(days: totalShift));
}
```

Angka dari server (`projection.projectedTargetDate`) tetap yang dipakai setelah response diterima — pakai fungsi di atas hanya untuk pratinjau sebelum mengirim.

### 5.2.1 Alasan jeda (opsional)

Alasan dirancang sebagai **pelengkap, bukan gerbang**: pengguna yang sedang sakit atau nifas tidak boleh dipaksa menjawab sebelum jedanya berlaku, dan jeda tetap sah tanpa alasan.

- Chip alasan memakai satu pilihan saja (single select), bisa dibatalkan dengan menekan chip terpilih. `null` adalah keadaan awal yang normal.
- Tujuh chip dan kode yang dikirim:

| Chip | Ikon (Lucide) | `reasonCode` |
| --- | --- | --- |
| Sedang sakit | `heart-pulse` | `sick` |
| Safar & perjalanan | `plane` | `travel` |
| Pekerjaan padat | `briefcase` | `work` |
| Haid | `moon` | `menstruation` |
| Urusan keluarga | `users` | `family` |
| Butuh istirahat | `battery-low` | `rest` |
| Lainnya (custom) | `pencil` | `other` |

  Chip `Lainnya` adalah satu-satunya yang membuka kolom catatan; chip lain tidak menampilkan kolom catatan sama sekali, sehingga pengguna tidak perlu mengetik apa pun kecuali ia memang ingin.
- Catatan bebas muncul setelah chip dipilih, tidak sebelum: `reasonNote` tanpa `reasonCode` ditolak server dengan `PAUSE_REASON_INVALID`.
- Batas 280 karakter dihitung di klien (`maxLength`) supaya pengguna tidak pernah bertemu error panjang teks; batas server tetap ada sebagai jaring pengaman.
- **Catatan ini disimpan server sebagai teks biasa, bukan terenkripsi.** Karena itu: jangan pernah menuliskan alasan ke log, analytics event, atau crash report, dan jangan menampilkannya di ringkasan yang bisa dibagikan (kartu share, laporan tahunan). Chip alasan aman untuk diagregasi; catatan tidak ikut ke mana-mana selain kembali ke pengguna sendiri.
- Riwayat jeda menampilkan alasan bila ada: `Jeda 18–20 Sep · Sakit`. Bila kode tidak dikenali versi aplikasi ini (`PauseReason.fromCode` mengembalikan `null`), tampilkan tanggalnya saja tanpa label — jangan menampilkan kode mentah.

### 5.3 Banner saat dijeda

Tampilkan di Dashboard, Plan Detail, dan Reader:

```
┌─────────────────────────────────────────────┐
│  ⏸  Perjalananmu dijeda sampai 20 Sep       │
│     Target khatam bergeser ke 9 Okt 2026    │
│                        [ Lanjut sekarang ]  │
└─────────────────────────────────────────────┘
```

Aturan bahasa (`BR-REM-5` dan §7.4 PRD berlaku untuk semua tampilan yang menyentuh hari tidak dibaca):

- Dilarang: "gagal", "terlambat", "malas", "ketinggalan", "kamu tidak membaca".
- Boleh: "dijeda", "menunggu", "berhenti sebentar", "lanjut kapan saja".
- Hitungan hari tidak dibaca tidak ditampilkan dengan nada menghakimi.

### 5.4 Perpanjang jeda

Selama `isPaused == true`, aksi "Jeda" berubah menjadi "Perpanjang jeda". Perpanjangan **dihitung server sebagai jeda baru** (`BR-PAUSE-6`), jadi kuota dan panjangnya ikut aturan yang sama. Jangan menampilkan "perpanjang" sebagai aksi gratis tanpa batas.

Saat memperpanjang, `requestId` harus **baru** (aksi berbeda), sementara retry dari aksi yang gagal memakai `requestId` yang sama.

### 5.5 Kalender dan daftar perjalanan

Hari dengan status `paused`:

- Ikon/netral, bukan merah.
- Tooltip atau label: "Dijeda".
- Tidak dihitung sebagai hari gagal pada ringkasan konsistensi.

Blok jeda berlabel di kalender bisa digambar dari `plan.pauses[]`:

```dart
bool isPausedDay(DateTime day, List<PlanPause> pauses) =>
    pauses.any((pause) => pause.covers(day));
```

Di daftar perjalanan (`schedules[]`), hari jeda tetap muncul dengan rentang bacaan yang sudah dijadwalkan. Bacaan lebih awal pada hari itu tetap boleh dan tetap tercatat (`BR-PAUSE-8`).

### 5.6 Reader saat dijeda

Tidak ada penguncian. Yang berubah hanya tampilan: banner jeda kecil di atas, dan tombol selesai tetap aktif. Jangan menambahkan `isLocked` untuk hari jeda — `isLocked` hanya untuk `MISSED_SCHEDULE_NEEDS_RECOVERY`.

### 5.7 Dialog setelah lanjut

```
┌─────────────────────────────────────────────┐
│  Jeda selesai                               │
│                                             │
│  Target khatammu bergeser dari 6 Okt        │
│  menjadi 7 Okt 2026 (1 hari lebih panjang). │
│                                             │
│  Lanjut membaca dari Al-Baqarah 255         │
│                                             │
│                    [ Mulai baca ]           │
└─────────────────────────────────────────────┘
```

Ambil angka dari `shift.*`, bukan dari hitungan klien. Inilah pemenuhan `BR-PAUSE-12`: tidak ada pergeseran target tanpa sepengetahuan pengguna.

---

## 6. Wording Paket

Angka di tabel ini **diambil dari `limits` di `GET /me/entitlements`**, bukan konstanta di aplikasi; tabel hanya menggambarkan nilai saat ini.

| Keadaan | Paket Gratis | Paket Pro |
| --- | --- | --- |
| Panjang satu jeda | maksimal 5 hari | tanpa batas |
| Jumlah jeda per rencana | 2 kali | tanpa batas |
| Total pergeseran target | 10 hari | tanpa batas |
| Rentetan dibekukan | ya | ya (bukan fitur berbayar) |

Saat kuota habis, tampilkan penjelasan dan arahkan ke halaman paket — bukan tombol mati tanpa alasan _(angka berikut disisipkan dari `limits`, jangan ditulis mati)_:

> "Jeda pada paket Gratis maksimal {maxDaysPerPause} hari dan {maxPausesPerPlan} kali per rencana. Kuotamu sudah terpakai."

---

## 7. Jeda yang Berakhir Sendiri

Server melanjutkan jeda secara **malas**: saat `pausedUntil` sudah lewat dan ada request baru masuk (mis. `GET /plans/active`), jadwal langsung disusun ulang dan target bergeser penuh. Tidak ada scheduler, dan tidak ada endpoint yang perlu dipanggil mobile untuk ini.

Implikasi untuk mobile:

1. Jangan mengunci UI berdasarkan `isPaused` dari cache. Setiap kali membuka Dashboard atau Plan Detail, ambil data baru; `isPaused` bisa berubah tanpa aksi pengguna.
2. Saat `isPaused == true && pausedUntil < hari ini`, tampilkan keadaan "masa jeda selesai, siap lanjut" alih-alih banner jeda biasa.
3. Setelah data baru diterima, bandingkan `targetDate` dengan yang tersimpan; bila bergeser tanpa aksi user, tampilkan notifikasi lembut sekali: "Perjalananmu lanjut lagi. Target khatam bergeser ke 9 Okt 2026."
4. `409 PLAN_NOT_PAUSED` saat menekan "Lanjut" berarti server sudah lebih dulu melakukannya: perlakukan sebagai sukses (refresh, tampilkan hasil lanjut), bukan sebagai error.

---

## 8. Cache dan Refresh

Setelah `pause` atau `resume` berhasil, segarkan minimal: plan aktif, plan detail/overview, today, daftar schedules, dan analytics. Backend sudah membatalkan cache analytics-nya sendiri, jadi cukup pastikan mobile tidak menyajikan salinan lokal.

---

## 9. Kasus Tepi

| Kasus | Perilaku yang benar di mobile |
| --- | --- |
| Double-tap "Jeda sekarang" | Satu `requestId` untuk seluruh percobaan; tombol dinonaktifkan selama request berjalan. |
| Aplikasi ditutup saat jeda | Saat dibuka lagi, state diambil ulang dari server; tidak ada yang perlu dihitung lokal. |
| User membaca dan menyelesaikan bacaan saat dijeda | Diizinkan; setelah selesai, refresh progress. Hari itu tetap tercatat sebagai `completed`, bukan `paused`. |
| User membatalkan rencana saat dijeda | Diizinkan (`BR-PAUSE-10`). Riwayat bacaan tetap ada; jeda yang berjalan ditutup server pada tanggal pembatalan. |
| Jeda sampai tanggal yang sudah lampau | Ditolak `INVALID_REQUEST`; date picker tidak boleh mengizinkannya sejak awal. |
| Rencana mencapai ayat terakhir saat jeda | Server menjepit target ke tanggal yang masih layak; dialog "Jeda selesai" memakai `shift.newTargetDate` dari server. |
| `pauses[]` kosong pada rencana yang pernah dijeda | Tidak terjadi pada rencana aktif; pada rencana yang sudah selesai/dibatalkan `pauses[]` tetap dikirim untuk riwayat. |

---

## 10. Checklist QA Mobile

- [ ] Jeda tanpa memilih tanggal selesai: tombol nonaktif, tidak ada request terkirim.
- [ ] Jeda tanpa alasan berhasil; chip tidak wajib dipilih.
- [ ] Memilih chip "Lainnya" lalu mengosongkan catatan tetap boleh disimpan.
- [ ] Setiap chip terkirim sebagai kode yang benar (`haid` → `menstruation`, bukan `haid` mentah).
- [ ] Catatan 281 karakter tidak dapat diketik (batas `maxLength`).
- [ ] Riwayat jeda menampilkan "Jeda 18–20 Sep · Sakit"; kode tak dikenal ditampilkan tanpa label.
- [ ] Alasan dan catatan tidak muncul di log, analytics event, maupun kartu share.
- [ ] Jeda 5 hari pada paket Gratis berhasil; hari ke-6 tidak dapat dipilih.
- [ ] Jeda ke-3 pada paket Gratis ditolak dengan pesan yang menyebut batas.
- [ ] Setelah jeda: banner muncul di Dashboard, Plan Detail, dan Reader.
- [ ] Hari di dalam rentang jeda tampil netral sebagai "Dijeda" — tidak merah, tidak berbunyi "terlambat".
- [ ] Rentetan pada Plan Detail dan Analytics tidak berkurang karena jeda.
- [ ] Reader tetap dapat membuka hari jeda dan menyelesaikan bacaan; setelah selesai, hari itu menjadi `completed`.
- [ ] Tombol "Lanjut sekarang" menampilkan dialog pergeseran target dengan angka dari `shift.*`.
- [ ] Menekan "Lanjut" dua kali tidak menghasilkan dua pergeseran target.
- [ ] Mengirim jeda dua kali dengan isi identik (tanpa `requestId`) hanya menghasilkan satu baris jeda dan tidak memakan kuota.
- [ ] Menjeda lagi dengan isi identik setelah resume tetap membuat jeda baru.
- [ ] Setelah `pausedUntil` lewat, membuka Dashboard tidak lagi menampilkan banner jeda; target sudah bergeser dan user diberi tahu sekali.
- [ ] Rencana kedua tetap tidak dapat dibuat selama rencana dijeda.
- [ ] Membatalkan rencana saat dijeda berhasil dan riwayat bacaan tetap tampil.
- [ ] Tidak ada teks yang menyalahkan pengguna pada seluruh alur jeda.

---

## 11. Di Luar Cakupan Versi Ini

- **Pengingat selama jeda** (`BR-PAUSE-11`): backend belum punya fitur pengingat. Saat fase Pengingat dikerjakan, aturannya sudah ditetapkan — pengingat harian berhenti selama jeda dan diganti satu pesan saat jeda berakhir, kecuali pengguna memilih tetap diingatkan.
- **Editor riwayat jeda**: baris jeda bersifat catatan permanen; mobile tidak menawarkan ubah atau hapus.
