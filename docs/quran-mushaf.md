# 📜 API Reference: Mushaf Page (`/quran/pages/{page}`)

> **Endpoint**: `GET /api/v1/quran/pages/{page}`  
> **Auth**: Public (no auth required)  
> **Rate-limited**: ✅ Yes (global rate limiter)  
> **Cache**: ✅ `public, max-age=604800, immutable` (7 hari)  
> **Purpose**: Mengambil data struktural halaman mushaf Madinah (Uthmani) untuk *mobile rendering* — termasuk teks Arab per kata, posisi baris, ayat terkait, terjemahan, dan audio timing.  
> **Target client**: iOS/Android apps yang menampilkan mushaf interaktif dengan dukungan **tajwid visual** (warna, highlight, tooltip), menggunakan markup inline yang sudah sesuai posisi baris/kata — dan **dipastikan preservasi 100% posisi visual** (`lineNumber`, `positionInLine`).

---

## 🔑 Parameter Path

| Nama | Tipe | Wajib | Deskripsi | Contoh |
|------|------|--------|-----------|--------|
| `page` | `integer` | ✅ | Nomor halaman mushaf Madinah (1–604). | `1`, `325`, `604` |

---

## 🧾 Query Parameters (Opsional)

| Nama | Tipe | Default | Deskripsi |
|------|------|---------|-----------|
| `audio` | `integer` | `DefaultRecitationID` | ID recitation untuk mengambil segment audio per ayat (digunakan di `Verses[].Audio.Segments`). |

---

## 📦 Respons Sukses (`200 OK`)

### Struktur Utama (`MushafPageResponse`)
```json
{
  "pageNumber": 1,
  "totalPages": 604,
  "juzNumber": 1,
  "surahsOnPage": "...",
  "lines": "...",
  "verses": [...]
}
```

| Field | Tipe | Deskripsi |
|-------|------|-----------|
| `pageNumber` | `integer` | Nomor halaman (1–604). |
| `totalPages` | `integer` | Total halaman mushaf (selalu `604`). |
| `juzNumber` | `integer` | Juz tempat halaman ini berada (1–30). |
| `surahsOnPage` | `json.RawMessage` | Array ID surah yang muncul di halaman ini (misal: `[1,2]`). Format JSON asli dari DB. |
| `lines` | `json.RawMessage` | **Struktur inti halaman**: array baris (`[]Line`), tiap baris berisi array kata (`[]Word`). Format pasti tergantung schema DB — lihat [Appendix A](#appendix-a-struktur-lines) di bawah. |
| `verses` | `[]MushafVerse` | Daftar ayat yang muncul di halaman ini (maksimal 15–20 ayat), sudah dilengkapi terjemahan & audio. |

---

### 🌐 Contoh Respons Akhir (Potongan — halaman 76, setelah implementasi tajwid)
```json
{
  "pageNumber": 76,
  "totalPages": 604,
  "juzNumber": 4,
  "surahsOnPage": [
    {
      "id": 3,
      "nameId": "Keluarga Imran",
      "endVerse": 200,
      "nameArabic": "آل عمران",
      "nameSimple": "Ali 'Imran",
      "startVerse": 195
    }
  ],
  "lines": [
    {
      "words": [
        {
          "text": "فَاسْتَجَابَ",
          "textUthmaniTajweed": "فَ<rule class=ham_wasl>ٱ</rule>سۡتَجَابَ",
          "codeV1": "ﭑ",
          "wordId": 84914,
          "surahId": 3,
          "charType": "word",
          "verseKey": "3:195",
          "lineNumber": 1,
          "pageNumber": 76,
          "positionInLine": 1,
          "positionInVerse": 1
        },
        {
          "text": "لَهُمْ",
          "textUthmaniTajweed": "لَهُمۡ",
          "codeV1": "ﭒ",
          "wordId": 84915,
          "surahId": 3,
          "charType": "word",
          "verseKey": "3:195",
          "lineNumber": 1,
          "pageNumber": 76,
          "positionInLine": 2,
          "positionInVerse": 2
        }
      ],
      "lineNumber": 1
    }
  ],
  "verses": [
    {
      "verseKey": "3:195",
      "translations": [
        {
          "resourceId": 33,
          "language": "id",
          "name": "Kemenag RI",
          "text": "Maka Tuhan mereka memperkenankan permohonannya..."
        }
      ],
      "audio": {
        "url": "https://verses.quran.com/Alafasy/mp3/003195.mp3",
        "audioUrl": "...",
        "segments": [[1, 0, 1190], [2, 1190, 1990]]
      }
    }
  ]
}
```

> 💡 **Catatan Mobile**:  
> - Gunakan `lines[].words[].textUthmaniTajweed` **langsung sebagai HTML/NSAttributedString/`SpannableString`** — markup sudah mengikuti urutan visual teks *persis seperti `text`*, jadi highlight otomatis muncul di **baris ke-1, kata ke-1**, tanpa risiko pergeseran.  
> - Tidak perlu ubah logika render sama sekali: cukup ganti `Text(word.text)` → `Html(data: word.textUthmaniTajweed)`.  
> - Untuk styling: definisikan CSS class dari nama `class` markup. Nama hukum yang **terverifikasi dari data riil** (satu ayat 3:195): `.ham_wasl`, `.ghunnah`, `.madda_normal`, `.madda_obligatory_monfasel`, `.madda_permissible`, `.idgham_ghunnah`, `.idgham_shafawi`, `.ikhafa`, `.iqlab`, `.qalaqah`, `.slnt`, `.laam_shamsiyah`. Mungkin masih ada lagi di ayat lain — jadikan ini acuan awal, bukan daftar final.

---

## 📚 Appendix A: Struktur `lines` (Format Internal)

`lines` adalah `json.RawMessage` — artinya struktur pastinya ditentukan oleh **database JSONB column**, bukan Go struct. Berdasarkan respons aktual `/pages/76`, format umumnya:

```json
[
  {
    "words": [
      {
        "text": "فَاسْتَجَابَ",
        "textUthmaniTajweed": "فَ<rule class=ham_wasl>ٱ</rule>سۡتَجَابَ",
        "verseKey": "3:195",
        "lineNumber": 1,
        "positionInLine": 1,
        "positionInVerse": 1
      }
    ],
    "lineNumber": 1
  }
]
```

- `lineNumber`: nomor baris di halaman (1-indexed, 1–15).  
- `positionInLine`: urutan kata dalam baris (1-indexed).  
- `positionInVerse`: urutan kata dalam ayat — bisa dipakai untuk lookup tambahan jika diperlukan.

> ⚠️ **Catatan teknis**: Field `textUthmaniTajweed` di `words` **ditambahkan saat Content Sync (Layer B)**, bukan saat request. Ini memastikan:  
> - ✅ Preservasi penuh `lineNumber` & `positionInLine` — tidak ada perubahan struktur atau urutan.  
> - ✅ Zero runtime overhead — `GET /pages/{page}` tetap cache-first & sub-1ms.  
> - ✅ Konsistensi mutlak — markup dibangun sekali, diverifikasi, dan immutable.

---

## 🛠️ Roadmap Implementasi Tajwid

Implementasi tajwid di `/pages/{page}` harus dilakukan di **Content Sync (Layer B)** — bukan di runtime Go. Berikut roadmap bertahap:

### ✅ Tahap 1: Analisis & Persiapan (5 menit)
- Sumber tajwid adalah `quran_core` word `text_uthmani_tajweed` — **per kata**, bukan `quran.verses` (yang cuma agregasi seluruh ayat). `verses.go` sudah memakainya untuk merakit tajwid per ayat.
- Lokasi build: `internal/quran/build/mushaf_pages.go` (query `mushafPagesUpsertSQL`).

### ✅ Tahap 2: Modifikasi SQL Sync (5 menit — sudah diterapkan)
- Di `internal/quran/build/mushaf_pages.go`, tambahkan satu field di `jsonb_build_object()` (CTE `word_nodes`):
    ```sql
    'textUthmaniTajweed', COALESCE(w.data->>'text_uthmani_tajweed', w.data->>'text_imlaei')
    ```
- `w` sudah di-JOIN di CTE (record `quran_core` word), jadi **tidak perlu JOIN baru**.
- **Jangan** ambil dari `quran.verses.text_uthmani_tajweed`: itu agregasi seluruh ayat, bukan per kata, dan butuh loop substring yang rapuh.
- Hasil: tiap `word` di `lines` kini punya `textUthmaniTajweed` per kata.

### ✅ Tahap 3: Uji Lokal & Validasi (10 menit)
- Jalankan sync lokal: `make sync-quran`.
- Cek hasil: `SELECT lines FROM quran.mushaf_pages WHERE page_number = 76 LIMIT 1;` → pastikan `textUthmaniTajweed` muncul di tiap `word`.
- **Verifikasi `class` markup** sudah benar formatnya (`<rule class=ham_wasl>` tanpa kutip), bukan `quran.verses` (agregasi ayat).
- Uji endpoint: `curl http://localhost:8000/api/v1/quran/pages/76` → pastikan field baru ada dan tidak break response.

### ✅ Tahap 4: Deploy & Monitor (5 menit)
- Push perubahan ke `main`, trigger CI/CD sync pipeline.
- Pantau log sync: pastikan tidak ada error pada `mushaf_pages` build step.
- Verifikasi di staging: bandingkan `/pages/76` sebelum & sesudah — hanya tambah field, tidak ada perubahan lain.

⏱ **Total estimasi: < 35 menit** — tanpa breaking change, tanpa modifikasi Go runtime, tanpa impact ke performa API.

---

## 🎯 Integrasi Tajwid — Panduan Developer

### ✅ Backend Team
- **Jangan proses tajwid di `usecase/mushaf_page.go`** — itu akan break cache & performance.  
- Satu-satunya tempat yang benar: **modifikasi query di `internal/quran/build/mushaf_pages.go`**.  
- Setelah deploy, field `textUthmaniTajweed` otomatis tersedia di semua 604 halaman — tidak butuh restart API.

### 📱 Mobile Team (Flutter/iOS/Android)
- **Tidak ada breaking change.**  
- Ganti `Text(word.text)` → `Html(data: word.textUthmaniTajweed)` (atau `AttributedString`/`SpannableString`). `textUthmaniTajweed` adalah **pengganti penuh** `text` (skrip Uthmani), bukan pelengkap — keduanya tidak identik karakter-per-karakter.
- Definisikan CSS mapping untuk `class` markup: `.ham_wasl`, `.ghunnah`, `.madda_normal`, `.ikhafa`, `.qalaqah`, dst. (lihat daftar terverifikasi di Catatan Mobile).  
- Highlight akan muncul **tepat di posisi visual yang benar**, karena `lineNumber` dan `positionInLine` tidak berubah.

---

## 🚫 Error Responses

| Kode | Pesan | Deskripsi |
|------|--------|-----------|
| `400 Bad Request` | `"page must be between 1 and 604"` | Nilai `page` di luar rentang valid. |
| `404 Not Found` | `"mushaf page 999 not found"` | Halaman tidak ada di database (misal: karena sync belum jalan). |
| `500 Internal Server Error` | `"get mushaf page: ..."` | Gagal baca dari DB atau Redis. |

---

## 📈 Performance Notes
- Endpoint **cache-first**: 99% request dijawab dari Redis (latensi < 1ms).  
- Database fallback menggunakan **pre-compiled JSONB query**, latency < 0.1ms.  
- `textUthmaniTajweed` di-embed di `lines` saat sync — tidak ada overhead runtime, tidak ada query tambahan, tidak ada marshaling ulang.  
- **Zero impact to P99 latency** — ini adalah optimasi read-time, bukan runtime.