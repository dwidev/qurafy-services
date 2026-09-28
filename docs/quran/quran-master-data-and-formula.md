# Integrasi Master Data Al-Qur'an & Formula Preview (Flutter Mobile)

**Target:** Flutter Mobile App Repository (`qurafy-mobile`)  
**Endpoint Backend:** `GET /api/v1/quran/metadata`  
**Terkait:** `docs/core/api-contract.md` §2, `docs/mobile-ui-change-create-plan.md`  
**Tujuan:** Panduan integrasi master data Al-Qur'an dari Backend API ke Mobile (dengan strategi local caching) dan formula perhitungan real-time untuk kartu preview "Jadwal Harian" pada modal *Plan Baru*.

---

## 1. Arsitektur Integrasi Master Data

Untuk memastikan aplikasi mobile tetap fleksibel dan tidak perlu merilis update aplikasi jika di masa depan terdapat penyesuaian metadata/mushaf:

```text
[ Backend API ] 
      │
      │  GET /api/v1/quran/metadata (Dipanggil saat Splash Screen / App Launch)
      ▼
[ Mobile Local Cache ] (SharedPreferences / Hive / In-Memory State)
      │
      │  Akses instan (0 ms latency)
      ▼
[ Form Modal Plan Baru ] ──> [ KhatamPreviewCalculator ] ──> [ Card "Jadwal Harian" Preview ]
```

1. **Fetch & Cache:** Mobile memanggil `GET /api/v1/quran/metadata` saat inisialisasi aplikasi, kemudian menyimpannya di local cache.
2. **Kalkulasi Real-Time:** Saat user berinteraksi di modal *Plan Baru* (ganti Juz, ubah hari, pilih surah), mobile menghitung ringkasan secara lokal dari cache tanpa perlu request network berulang.

---

## 2. Spesifikasi Endpoint Master Data

- **Endpoint:** `GET /api/v1/quran/metadata`
- **Auth:** Client API Security Headers (`X-App-Key` & `X-App-Secret`)

### Response `200 OK`:

```json
{
  "code": "200",
  "message": "success",
  "data": {
    "totalVerses": 6236,
    "totalPages": 604,
    "totalJuz": 30,
    "totalSurahs": 114,
    "juzList": [
      {
        "juz": 1,
        "surah": 1,
        "verse": 1,
        "surahName": "Al-Fatihah",
        "startPage": 1,
        "globalVerseIndex": 1
      },
      {
        "juz": 2,
        "surah": 2,
        "verse": 142,
        "surahName": "Al-Baqarah",
        "startPage": 22,
        "globalVerseIndex": 149
      }
      // ... s/d Juz 30
    ],
    "surahList": [
      {
        "number": 1,
        "nameAr": "الفاتحة",
        "nameEn": "Al-Fatihah",
        "startPage": 1,
        "endPage": 1,
        "totalVerses": 7
      },
      {
        "number": 2,
        "nameAr": "البقرة",
        "nameEn": "Al-Baqarah",
        "startPage": 2,
        "endPage": 49,
        "totalVerses": 286
      }
      // ... s/d Surah 114
    ]
  }
}
```

---

## 3. Formula Perhitungan Preview Real-Time di Mobile

Ketika user berinteraksi pada modal *Plan Baru*, jalankan kalkulasi lokal berikut menggunakan data dari cache:

### Langkah 1: Hitung Durasi Hari (`totalDays`)
$$\text{totalDays} = (\text{targetDate} - \text{startDate}) + 1$$
*(Catatan: Jika `targetDate == startDate`, durasi minimal adalah `1` hari).*

### Langkah 2: Tentukan Titik Awal (`startVerseIndex` & `startPage`)
- **Jika Mode `Juz` (misal Juz $J$):**
  - Cari item pada `juzList` dengan `juz == J`.
  - $\text{startVerseIndex} = \text{item.globalVerseIndex}$
  - $\text{startPage} = \text{item.startPage}$
- **Jika Mode `Surah & Ayat` (misal Surah $S$, Ayat $A$):**
  - Hitung kumulatif ayat sebelum surah $S$ dari `surahList`:
    $$\text{startVerseIndex} = \left(\sum_{i=1}^{S-1} \text{surahList}[i-1].\text{totalVerses}\right) + A$$
  - $\text{startPage} = \text{surahList}[S-1].\text{startPage}$
- **Jika Mode `Halaman` (misal Halaman $P$):**
  - $\text{startPage} = P$
  - $\text{startVerseIndex} = \left\lfloor (P - 1) \times \frac{\text{totalVerses}}{\text{totalPages}} \right\rfloor + 1$

### Langkah 3: Hitung Sisa Ayat & Sisa Halaman
$$\text{remainingVerses} = \text{totalVerses} - \text{startVerseIndex} + 1$$
$$\text{remainingPages} = \text{totalPages} - \text{startPage} + 1$$

### Langkah 4: Hitung Rata-Rata Target Harian
$$\text{pagesPerDay} = \frac{\text{remainingPages}}{\text{totalDays}} \quad (\text{Format: 1 desimal, misal } 10.1)$$
$$\text{versesPerDay} = \left\lceil \frac{\text{remainingVerses}}{\text{totalDays}} \right\rceil \quad (\text{Pembulatan ke atas / ceil, misal } 104)$$

---

## 4. Implementasi Kode Siap Pakai di Mobile (Dart / Flutter)

### A. Data Model (`lib/data/models/quran_metadata_model.dart`)

```dart
class QuranMetadata {
  final int totalVerses;
  final int totalPages;
  final int totalJuz;
  final int totalSurahs;
  final List<QuranJuzItem> juzList;
  final List<QuranSurahItem> surahList;

  QuranMetadata({
    required this.totalVerses,
    required this.totalPages,
    required this.totalJuz,
    required this.totalSurahs,
    required this.juzList,
    required this.surahList,
  });

  factory QuranMetadata.fromJson(Map<String, dynamic> json) {
    return QuranMetadata(
      totalVerses: json['totalVerses'] ?? 6236,
      totalPages: json['totalPages'] ?? 604,
      totalJuz: json['totalJuz'] ?? 30,
      totalSurahs: json['totalSurahs'] ?? 114,
      juzList: (json['juzList'] as List<dynamic>? ?? [])
          .map((e) => QuranJuzItem.fromJson(e as Map<String, dynamic>))
          .toList(),
      surahList: (json['surahList'] as List<dynamic>? ?? [])
          .map((e) => QuranSurahItem.fromJson(e as Map<String, dynamic>))
          .toList(),
    );
  }
}

class QuranJuzItem {
  final int juz;
  final int surah;
  final int verse;
  final String surahName;
  final int startPage;
  final int globalVerseIndex;

  QuranJuzItem({
    required this.juz,
    required this.surah,
    required this.verse,
    required this.surahName,
    required this.startPage,
    required this.globalVerseIndex,
  });

  factory QuranJuzItem.fromJson(Map<String, dynamic> json) {
    return QuranJuzItem(
      juz: json['juz'],
      surah: json['surah'],
      verse: json['verse'],
      surahName: json['surahName'] ?? '',
      startPage: json['startPage'] ?? 1,
      globalVerseIndex: json['globalVerseIndex'] ?? 1,
    );
  }
}

class QuranSurahItem {
  final int number;
  final String nameAr;
  final String nameEn;
  final int startPage;
  final int endPage;
  final int totalVerses;

  QuranSurahItem({
    required this.number,
    required this.nameAr,
    required this.nameEn,
    required this.startPage,
    required this.endPage,
    required this.totalVerses,
  });

  factory QuranSurahItem.fromJson(Map<String, dynamic> json) {
    return QuranSurahItem(
      number: json['number'],
      nameAr: json['nameAr'] ?? '',
      nameEn: json['nameEn'] ?? '',
      startPage: json['startPage'] ?? 1,
      endPage: json['endPage'] ?? 1,
      totalVerses: json['totalVerses'] ?? 1,
    );
  }
}
```

---

### B. Helper Kalkulasi Preview Real-Time (`lib/core/utils/khatam_preview_calculator.dart`)

```dart
class PlanPreviewResult {
  final int totalDays;
  final double pagesPerDay;
  final int versesPerDay;
  final String summaryText;

  PlanPreviewResult({
    required this.totalDays,
    required this.pagesPerDay,
    required this.versesPerDay,
    required this.summaryText,
  });
}

class KhatamPreviewCalculator {
  static PlanPreviewResult calculate({
    required QuranMetadata metadata,
    required DateTime startDate,
    required DateTime targetDate,
    required String mode, // 'juz', 'surahAyat', 'halaman'
    int? selectedJuz,
    int? selectedSurah,
    int? selectedVerse,
    int? selectedPage,
  }) {
    // 1. Hitung durasi hari
    final start = DateTime(startDate.year, startDate.month, startDate.day);
    final target = DateTime(targetDate.year, targetDate.month, targetDate.day);
    int totalDays = target.difference(start).inDays + 1;
    if (totalDays <= 0) totalDays = 1;

    int startVerseIndex = 1;
    int startPage = 1;
    String startDescription = 'Juz 1';

    // 2. Tentukan titik mulai dari metadata API
    if (mode == 'juz') {
      final juzNumber = (selectedJuz != null && selectedJuz >= 1 && selectedJuz <= metadata.totalJuz) ? selectedJuz : 1;
      final juzItem = metadata.juzList.firstWhere(
        (j) => j.juz == juzNumber,
        orElse: () => metadata.juzList.first,
      );
      startVerseIndex = juzItem.globalVerseIndex;
      startPage = juzItem.startPage;
      startDescription = 'Juz $juzNumber';
    } else if (mode == 'surahAyat') {
      final surahNumber = (selectedSurah != null && selectedSurah >= 1 && selectedSurah <= metadata.totalSurahs) ? selectedSurah : 1;
      final surahItem = metadata.surahList.firstWhere(
        (s) => s.number == surahNumber,
        orElse: () => metadata.surahList.first,
      );
      
      final verseNumber = (selectedVerse != null && selectedVerse >= 1 && selectedVerse <= surahItem.totalVerses) ? selectedVerse : 1;

      // Hitung kumulatif ayat sebelum surah ini
      int cumulativeVerses = 0;
      for (final s in metadata.surahList) {
        if (s.number < surahNumber) {
          cumulativeVerses += s.totalVerses;
        } else {
          break;
        }
      }
      startVerseIndex = cumulativeVerses + verseNumber;
      startPage = surahItem.startPage;
      startDescription = 'QS. ${surahItem.nameEn} ayat $verseNumber';
    } else if (mode == 'halaman') {
      startPage = (selectedPage != null && selectedPage >= 1 && selectedPage <= metadata.totalPages) ? selectedPage : 1;
      startVerseIndex = ((startPage - 1) * (metadata.totalVerses / metadata.totalPages)).floor() + 1;
      startDescription = 'Halaman $startPage';
    }

    // 3. Hitung sisa dan target harian
    int remainingVerses = metadata.totalVerses - startVerseIndex + 1;
    int remainingPages = metadata.totalPages - startPage + 1;

    double pagesPerDay = remainingPages / totalDays;
    int versesPerDay = (remainingVerses / totalDays).ceil();

    final formattedPages = pagesPerDay.toStringAsFixed(1);
    final summaryText = mode == 'juz'
        ? 'Rencana ini menjadwalkan khatam dari $startDescription sampai 30 selama $totalDays hari. Target bacaan harian Anda adalah sekitar $formattedPages halaman per hari (~$versesPerDay ayat/hari).'
        : 'Rencana ini menjadwalkan khatam dari $startDescription sampai akhir selama $totalDays hari. Target bacaan harian Anda adalah sekitar $formattedPages halaman per hari (~$versesPerDay ayat/hari).';

    return PlanPreviewResult(
      totalDays: totalDays,
      pagesPerDay: double.parse(formattedPages),
      versesPerDay: versesPerDay,
      summaryText: summaryText,
    );
  }
}
```

---

## 5. Verifikasi Kasus Screenshot UI

- **Input Pengguna:** `Juz: 1`, `Target: 60 hari` (StartDate: 11 Sep 2026, TargetDate: 9 Nov 2026).
- **Data dari API:** `totalVerses: 6236`, `totalPages: 604`, `Juz 1 startPage: 1`, `Juz 1 globalVerseIndex: 1`.
- **Hasil Kalkulasi:**
  - $\text{totalDays} = 60$
  - $\text{pagesPerDay} = \frac{604 - 1 + 1}{60} = \frac{604}{60} = \mathbf{10.066\dots} \rightarrow \mathbf{10.1}$
  - $\text{versesPerDay} = \lceil \frac{6236 - 1 + 1}{60} \rceil = \lceil 103.93\dots \rceil = \mathbf{104}$
- **Teks Ringkasan:**  
  `"Rencana ini menjadwalkan khatam dari Juz 1 sampai 30 selama 60 hari. Target bacaan harian Anda adalah sekitar 10.1 halaman per hari (~104 ayat/hari)."` *(100% Identik dengan screenshot aplikasi).*
