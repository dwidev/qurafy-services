# Spesifikasi UI Mobile: Form & Ketentuan Create Khatam Plan

**Target:** Flutter Mobile App Repository (`qurafy-mobile`)  
**Tujuan Dokumen:** Panduan lengkap daftar field, komponen antarmuka, aturan validasi, dan integrasi payload API untuk pembuatan rencana khatam baru (*Create Plan*).

---

## 1. Daftar Field yang Wajib Ada di UI

| No | Label di UI | Field API | Tipe Input | Sifat | Nilai Default |
| :- | :--- | :--- | :--- | :--- | :--- |
| 1 | **NAMA PLAN** | `name` | `TextField` (Text) | Opsional | `"Ramadan Challenge"` / `"Khatam Qur'an"` |
| 2 | **TANGGAL MULAI** | `startDate` | Date Picker / Selector | Opsional | Tanggal hari ini (`Today`) |
| 3 | **MULAI DARI** (Mode) | `startPosition` | Segmented Control (3 Tab) | Wajib (Pilih 1) | Tab `Juz` (Juz 1) |
| 3a | &bull; *Sub-field Tab Juz* | `startPosition.juz` | Horizontal Scroll Pills (1–30) | Kondisional | `1` |
| 3b | &bull; *Sub-field Tab Surah:Ayat* | `startPosition.surah` + `verse` | Dropdown Surah (1–114) + Number Ayat | Kondisional | Surah 1 (Al-Fatihah), Ayat 1 |
| 3c | &bull; *Sub-field Tab Halaman* | `startPosition.page` | Numeric Input / Stepper (1–604) | Kondisional | `1` |
| 4 | **TARGET WAKTU** | `targetDate` | Preset Chips + Date Picker | Wajib | Preset `30 hari` (`startDate + 29 hari`) |
| 5 | *Start Source (Hidden)* | `startSource` | Hidden / Constant | Otomatis | `"manual"` |

---

## 2. Rincian Ketentuan per Komponen UI

### A. Field 1: Nama Plan (`name`)
- **Penempatan:** Paling atas setelah judul modal.
- **Tipe Komponen:** `TextFormField` bertema gelap.
- **Ketentuan & Validasi:**
  - Karakter maksimal: 100 karakter.
  - Jika pengguna mengosongkan field, kirim `null` atau default string `"Khatam Qur'an"`.

---

### B. Field 2: Tanggal Mulai (`startDate`)
- **Penempatan:** Di atas atau menyatu dengan bagian rentang waktu.
- **Tipe Komponen:** Date Selector / Picker dialog.
- **Ketentuan & Validasi:**
  - **Default:** Hari ini (`DateTime.now()`).
  - **Fleksibilitas:** Pengguna dapat mengganti tanggal mulai jika rencana khatam baru akan dijalankan di masa depan (misal: awal bulan depan atau awal Ramadhan).
  - **Validasi:** Tanggal mulai **tidak boleh** tanggal masa lalu (harus `>= Today`).
  - **Format Payload:** `YYYY-MM-DD` (contoh: `"2026-09-11"`).

---

### C. Field 3: Titik Mulai Bacaan (`MULAI DARI`)
Menggunakan **Segmented Control** dengan 3 tab eksklusif:

```
[       Juz       |      Surah:Ayat     |     Halaman     ]
```

#### 1. Tab `Juz` (Default Aktif)
- **Label Sub-field:** `Pilih Juz Awal:`
- **Komponen:** Horizontal number scrollable selector `[ 1 ] [ 2 ] [ 3 ] ... [ 30 ]`.
  - Item aktif: Warna background hijau terang (`#22C55E`), teks hitam bold.
  - Item tidak aktif: Background abu-abu gelap, teks putih.
- **Validasi:** Integer 1 s/d 30.
- **Aturan Payload:**
  ```json
  "startPosition": {
    "juz": 1
  }
  ```

#### 2. Tab `Surah:Ayat`
- **Label Sub-field:** `Pilih Surah & Ayat Awal:`
- **Komponen:**
  1. **Selector Surah:** Searchable Bottom Sheet / Modal berisi daftar 114 Surah (nomor surah, nama latin, nama arab, dan jumlah ayat).
  2. **Selector Ayat:** Number field / stepper dengan batas maksimum otomatis mengikuti surah yang sedang dipilih.
- **Helper Text Dinamis:** Menampilkan teks panduan jumlah ayat, contoh: `"Maksimal 286 ayat untuk Surah Al-Baqarah"`.
- **Validasi:**
  - Surah harus dipilih antara 1–114.
  - Ayat harus `>= 1` dan `<= totalAyah(surah)`.
- **Aturan Payload:**
  ```json
  "startPosition": {
    "surah": 2,
    "verse": 142
  }
  ```

#### 3. Tab `Halaman`
- **Label Sub-field:** `Pilih Halaman Awal:`
- **Komponen:** `TextFormField` numeric dengan tombol stepper `-` / `+` (rentang 1–604).
- **Helper Preview:** Menampilkan informasi ayat awal pada halaman tsb, contoh: `"Halaman 10: QS. Al-Baqarah [2]: 62"`.
- **Validasi:** Integer antara 1 s/d 604.
- **Aturan Payload:**
  ```json
  "startPosition": {
    "page": 10
  }
  ```

> **Catatan Kritis Payload:** Jangan pernah mengirim field campuran (misal mengirim `page` dan `surah` bersamaan). Hanya kirim object `startPosition` sesuai tab yang aktif.

---

### D. Field 4: Target Waktu & Tanggal Selesai (`targetDate`)
- **Komponen Pilihan Cepat (Preset Chips):**
  - Opsi: `[ 30 hari ]`, `[ 60 hari ]`, `[ 90 hari ]`, `[ 180 hari ]`.
  - Chip aktif: Background putih, teks hitam bold.
  - Chip tidak aktif: Background abu-abu gelap.
  - **Aksi:** Saat chip preset ditekan, otomatis hitung dan set `targetDate = startDate + N hari - 1`.
- **Komponen Input Tanggal Manual (`Atau tanggal:`):**
  - Tampilan box picker tanggal dengan icon kalender `📅`.
  - Saat tanggal diubah manual melalui kalender &rarr; preset chip otomatis berstatus _unselected_ dan durasi hari dikalkulasi ulang.
- **Validasi:** `targetDate` harus sama dengan atau setelah `startDate`.
- **Format Payload:** `YYYY-MM-DD` (contoh: `"2026-10-11"`).

---

### E. Komponen Dinamis: Card "RINGKASAN PLAN"
Card container berwarna hijau gelap (`#064E3B`) dengan border hijau yang mengkalkulasi jadwal harian secara real-time di sisi client:
- **Judul Card:** `Jadwal Harian`
- **Rumus Kalkulasi Ringkas:**
  - `Sisa Hari = TargetDate - StartDate + 1`
  - `Estimasi Halaman per Hari = Sisa Halaman / Sisa Hari`
  - `Estimasi Ayat per Hari = Sisa Ayat / Sisa Hari`
- **Format Teks Deskripsi:**  
  `"Rencana ini menjadwalkan khatam dari [Titik Mulai] sampai 30 selama [N] hari. Target bacaan harian Anda adalah sekitar [X] halaman per hari (~[Y] ayat/hari)."`

---

### F. Komponen Aksi: Tombol "Mulai Plan"
- **Komponen:** Button full-width dengan background putih, teks hitam bold.
- **Interaksi:**
  - Lakukan validasi form lokal terlebih dahulu.
  - Tampilkan _loading spinner_ dan disable tombol saat proses request berlangsung.
  - Jika sukses (`201 Created`) &rarr; Tutup modal dan navigasikan user ke Home/Tracker Screen dengan active plan baru.
  - Jika gagal `409 Conflict` (`KHATAM_PLAN_ALREADY_ACTIVE`) &rarr; Tampilkan dialog bahwa user masih memiliki rencana khatam aktif.

---

## 3. Struktur State Model & Payload Mapper (Dart / Flutter)

```dart
enum StartMode { juz, surahAyat, halaman }

class CreatePlanFormState {
  final String planName;
  final DateTime startDate;
  final DateTime targetDate;
  final StartMode startMode;

  // Nilai per mode
  final int selectedJuz;
  final int selectedSurah;
  final int selectedVerse;
  final int selectedPage;

  CreatePlanFormState({
    this.planName = 'Ramadan Challenge',
    required this.startDate,
    required this.targetDate,
    this.startMode = StartMode.juz,
    this.selectedJuz = 1,
    this.selectedSurah = 1,
    this.selectedVerse = 1,
    this.selectedPage = 1,
  });

  Map<String, dynamic> toRequestPayload() {
    Map<String, dynamic> startPosition = {};

    switch (startMode) {
      case StartMode.juz:
        startPosition = {'juz': selectedJuz};
        break;
      case StartMode.surahAyat:
        startPosition = {
          'surah': selectedSurah,
          'verse': selectedVerse,
        };
        break;
      case StartMode.halaman:
        startPosition = {'page': selectedPage};
        break;
    }

    return {
      'name': planName.trim().isEmpty ? null : planName.trim(),
      'startDate': startDate.toIso8601String().substring(0, 10), // "YYYY-MM-DD"
      'targetDate': targetDate.toIso8601String().substring(0, 10), // "YYYY-MM-DD"
      'startPosition': startPosition,
      'startSource': 'manual',
    };
  }
}
```

---

## 4. Contoh Request Body ke Backend API

```http
POST /api/v1/tracker/khatam/plans
Content-Type: application/json
Authorization: Bearer <accessToken>
X-App-Key: qurafy_server
X-App-Secret: qurafy_secret
```

### Opsi 1: Mulai dari Juz
```json
{
  "name": "Ramadan Challenge",
  "startDate": "2026-09-11",
  "targetDate": "2026-10-11",
  "startPosition": {
    "juz": 1
  },
  "startSource": "manual"
}
```

### Opsi 2: Mulai dari Surah & Ayat
```json
{
  "name": "Ramadan Challenge",
  "startDate": "2026-09-11",
  "targetDate": "2026-10-11",
  "startPosition": {
    "surah": 2,
    "verse": 142
  },
  "startSource": "manual"
}
```

### Opsi 3: Mulai dari Halaman
```json
{
  "name": "Ramadan Challenge",
  "startDate": "2026-09-11",
  "targetDate": "2026-10-11",
  "startPosition": {
    "page": 10
  },
  "startSource": "manual"
}
```
