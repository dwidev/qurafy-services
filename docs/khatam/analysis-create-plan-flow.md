# Analisis Flow & Kontrak Create Khatam Plan

**Status:** Proposed Architecture & Validation RFC  
**Terkait:** `docs/core/prd-core.md` §6.4, `docs/core/api-contract.md` §3.2, `docs/core/backend-requirements.md` §2.7–§2.8  

---

## 1. Latar Belakang & Masalah Saat Ini

Saat membuat rencana khatam (`POST /api/v1/tracker/khatam/plans`), user di aplikasi mobile memilih titik awal bacaan (_starting position_). Sesuai PRD §5.2, user dapat memilih salah satu dari 3 mode:
1. **Berdasarkan Halaman** (contoh: Halaman 235)
2. **Berdasarkan Surah & Ayat** (contoh: Al-Baqarah 2:120)
3. **Berdasarkan Juz** (contoh: Juz 12)

### Permasalahan yang Ditemukan di Kode Saat Ini:

1. **Kontradiksi Data / Nonsen Input:**
   Jika klien mengirim `{ "page": 10, "surah": 1, "verse": 1 }`, terjadi kontradiksi logis. Halaman 10 mushaf Madani berisi **QS. Al-Baqarah [2]: 62–69**, sedangkan Surah 1 adalah **Al-Fatihah**. Kode saat ini di `resolveStartPosition` memprioritaskan `surah+verse` dan mengabaikan `page` tanpa memberikan peringatan/validasi error ke klien.

2. **False Requirement di Handler:**
   Pada `internal/khatam/handler/handler.go`, terdapat validasi kaku:
   ```go
   if request.StartPosition.Page <= 0 {
       httpresponse.AppError(w, apperror.WithMessage(apperror.ErrInvalidRequest, "startPosition.page is required"))
       return
   }
   ```
   Validasi ini memaksa klien harus selalu mengisi `page`, sehingga user yang memilih memulai dari Juz (misal `{ "juz": 30 }`) atau Surah/Ayat (misal `{ "surah": 2, "verse": 142 }`) akan di-reject dengan error `startPosition.page is required`.

3. **Ambigu Casing & Kontrak Data:**
   Struktur `ReadingPosition` adalah objek serbaguna yang menampung `page`, `surah`, `verse`, `juz`, `surahNameId`, dan `surahNameArabic`. Klien tidak memiliki panduan validasi yang jelas mana field yang wajib diisi untuk masing-masing skenario input.

---

## 2. Flow Bisnis Khatam Al-Qur'an yang Ideal

Dalam aplikasi Khatam Qur'an, user membaca secara sekuensial dari titik awal sampai akhir Al-Qur'an (QS. An-Nas [114]: 6).

### 4 Skenario Pemilihan Titik Mulai (Start Position):

| Mode | Input Pengguna di UI | Derivasi Server (Kanonik: Surah & Ayat) | Output Schedules |
| :--- | :--- | :--- | :--- |
| **1. Mulai dari Awal (Default)** | Tanpa input spesifik (atau tombol "Mulai dari Awal") | `Surah: 1, Verse: 1` (Al-Fatihah:1, Page: 1, Juz: 1) | Hari 1 mulai 1:1 s/d selesai |
| **2. Pilih Halaman** | Input Nomor Halaman `page` (1–604) | Lookup tabel `pageStart[page-1]` &rarr; ambil ayat pertama di halaman tsb | Hari 1 mulai dari ayat awal halaman tsb |
| **3. Pilih Surah & Ayat** | Dropdown Surah `surah` (1–114) + Nomor Ayat `verse` (1–maxAyah) | Digunakan langsung sebagai titik awal presisi | Hari 1 mulai dari `surah:verse` tsb |
| **4. Pilih Juz** | Dropdown Juz `juz` (1–30) | Lookup tabel `juzStart[juz-1]` &rarr; ambil ayat pertama di juz tsb | Hari 1 mulai dari ayat awal juz tsb |

---

## 3. Desain Solusi Teknis & Kontrak API

Ada 2 pendekatan arsitektur untuk menyelesaikan masalah ini:

### Opsi A: Mode Eksplisit (Discriminated / Tagged Pattern) — *Direkomendasikan untuk Jangka Panjang*

Klien secara eksplisit mengirimkan `mode` bersama dengan payload yang sesuai.

**Contoh Payload Request:**

```json
// Skenario 1: Berdasarkan Halaman
{
  "name": "Khatam Ramadhan",
  "startDate": "2026-09-10",
  "targetDate": "2026-10-10",
  "startMode": "page",
  "startPage": 10
}

// Skenario 2: Berdasarkan Surah & Ayat
{
  "name": "Khatam Ramadhan",
  "startDate": "2026-09-10",
  "targetDate": "2026-10-10",
  "startMode": "verse",
  "startSurah": 2,
  "startVerse": 142
}

// Skenario 3: Berdasarkan Juz
{
  "name": "Khatam Ramadhan",
  "startDate": "2026-09-10",
  "targetDate": "2026-10-10",
  "startMode": "juz",
  "startJuz": 30
}
```

*Kelebihan:* Sangat jelas, tidak mungkin terjadi ambigu atau kontradiksi data di level payload.

---

### Opsi B: Flexible Single Object dengan Strict Mutual Exclusion Validation — *Backward Compatible & Praktis*

Tetap menggunakan objek `startPosition`, namun server memvalidasi bahwa hanya **satu skema input valid** yang dikirimkan.

**Struktur Request:**

```json
{
  "name": "Khatam Ramadhan",
  "startDate": "2026-09-10",
  "targetDate": "2026-10-10",
  "startPosition": {
    "page": 10
  }
}
```
atau:
```json
{
  "name": "Khatam Ramadhan",
  "startDate": "2026-09-10",
  "targetDate": "2026-10-10",
  "startPosition": {
    "surah": 2,
    "verse": 142
  }
}
```
atau:
```json
{
  "name": "Khatam Ramadhan",
  "startDate": "2026-09-10",
  "targetDate": "2026-10-10",
  "startPosition": {
    "juz": 30
  }
}
```

#### Aturan Validasi Server (Strict Rule):
1. Jika mengirim `surah` & `verse`:
   - Validasi `surah` antara 1–114.
   - Validasi `verse` antara 1–`totalAyah(surah)`.
   - Jika `page` atau `juz` juga dikirim dan nilainya tidak cocok dengan hasil derivasi `(surah, verse)`, kembalikan error `400 Bad Request` (`AMBIGUOUS_START_POSITION`).
2. Jika mengirim `page`:
   - Validasi `page` antara 1–604.
   - Derivasi otomatis `surah` & `verse` awal halaman dari tabel `pageStart`.
3. Jika mengirim `juz`:
   - Validasi `juz` antara 1–30.
   - Derivasi otomatis `surah` & `verse` awal juz dari tabel `juzStart`.
4. Jika tidak mengirim satupun, atau mengirim `page <= 0` tanpa `surah`/`juz`:
   - Default ke `1:1` (Al-Fatihah ayat 1, Halaman 1, Juz 1).

---

## 4. Response Standardization

Apapun mode input yang dipilih pengguna saat Create Plan, backend selalu mengembalikan objek `ReadingPosition` yang telah di-enrich secara lengkap (*canonical & derived fields*):

```json
{
  "code": "201",
  "message": "success",
  "data": {
    "plan": {
      "id": "f8c3b2a1-1234-5678-90ab-cdef12345678",
      "userId": "a3b8c9d0-1234-5678-90ab-cdef12345678",
      "name": "Khatam Ramadhan",
      "startPosition": {
        "page": 10,
        "surah": 2,
        "verse": 62,
        "juz": 1,
        "surahNameId": "Al-Baqarah",
        "surahNameArabic": "البقرة"
      },
      "startSource": "manual",
      "startDate": "2026-09-10T00:00:00Z",
      "targetDate": "2026-10-10T00:00:00Z",
      "status": "active"
    },
    "schedules": [ ... ]
  }
}
```

---

## 5. Rekomendasi Langkah Eksekusi (Action Items)

1. **Perbaiki Validasi di Handler (`internal/khatam/handler/handler.go`):**
   Hapus validasi `request.StartPosition.Page <= 0` yang keliru, gantikan dengan delegasi parsing ke usecase.
2. **Perkuat Resolver & Validator di Usecase (`internal/khatam/usecase/helper.go`):**
   Implementasikan deteksi konflik input pada `resolveStartPosition`. Jika input saling bertentangan, kembalikan `apperror.WithMessage(apperror.ErrInvalidRequest, "ambiguous start position: specify only one of (surah+verse), juz, or page")`.
3. **Dokumentasikan di Kontrak API (`docs/core/api-contract.md` §3.2):**
   Berikan 3 contoh payload request alternatif (by Page, by Surah+Verse, by Juz) agar tim frontend Flutter memiliki acuan yang jelas.
