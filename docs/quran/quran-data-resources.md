# Direktori Sumber Data Al-Qur'an (Quran Data Resources)

Dokumen ini adalah referensi lengkap endpoint upstream, format data, spesifikasi CDN audio, dan sumber tafsir untuk proses seeding Al-Qur'an ke database PostgreSQL.

---

## 1. Master Metadata Surah (Chapters)

### 1.1 Daftar Surah (Metadata Dasar & Nama Multi-Bahasa)
- **Endpoint EN:** `GET https://api.quran.com/api/v4/chapters?language=en`
- **Endpoint ID:** `GET https://api.quran.com/api/v4/chapters?language=id`
- **Payload Penting:**
  ```json
  {
    "chapters": [
      {
        "id": 1,
        "revelation_place": "makkah",
        "revelation_order": 5,
        "bismillah_pre": false,
        "name_simple": "Al-Fatihah",
        "name_arabic": "الفاتحة",
        "verses_count": 7,
        "pages": [1, 1],
        "translated_name": {
          "language_name": "english",
          "name": "The Opener"
        }
      }
    ]
  }
  ```

---

## 2. Teks Arab & Kata-per-Kata (Word-by-Word)

Menggunakan API QDC (Quran.com Content CDN API) untuk mendapatkan teks encoding **`qpc_uthmani_hafs`** (King Fahd Complex).

- **Endpoint:** `GET https://api.qurancdn.com/api/qdc/verses/by_chapter/{chapter}?words=true&word_fields=text_qpc_hafs,location,verse_key&per_page=300`
- **Parameter:**
  - `chapter`: Nomor surah (1 - 114)
  - `words=true`: Menyertakan array kata
  - `per_page=300`: Mengambil semua ayat dalam 1 request (surah terpanjang Al-Baqarah: 286 ayat)
- **Struktur Response Ayat & Kata:**
  ```json
  {
    "verses": [
      {
        "id": 1,
        "verse_number": 1,
        "verse_key": "1:1",
        "page_number": 1,
        "juz_number": 1,
        "qpc_uthmani_hafs": "بِسْمِ ٱللَّهِ ٱلرَّحْمَـٰنِ ٱلرَّحِيمِ",
        "words": [
          {
            "position": 1,
            "char_type_name": "word",
            "qpc_uthmani_hafs": "بِسْمِ",
            "translation": {
              "text": "In (the) name",
              "language_name": "english"
            }
          }
        ]
      }
    ]
  }
  ```

---

## 3. Terjemahan Ayat (Translations)

### 3.1 Daftar Resource Translation IDs
- **Katalog:** `GET https://api.quran.com/api/v4/resources/translations`
- **Resource yang digunakan:**
  - **Bahasa Indonesia:** ID `33` (*Indonesian Islamic Affairs Ministry / Kemenag RI*)
  - **Bahasa Inggris:** ID `20` (*Saheeh International*)

### 3.2 Endpoint Fetch Terjemahan
- **Endpoint:** `GET https://api.quran.com/api/v4/verses/by_chapter/{chapter}?translations=33,20&per_page=300`
- **Catatan Pembersihan:** Teks terjemahan mengandung tag footnote seperti `<sup foot_note=195932>1</sup>` yang harus di-strip regex:
  ```go
  re := regexp.MustCompile(`<sup[^>]*>.*?</sup>`)
  cleanText := strings.TrimSpace(re.ReplaceAllString(rawText, ""))
  ```

---

## 4. Sumber Data Tafsir

### 4.1 Tafsir Bahasa Indonesia
1. **Tafsir Kemenag RI:**
   - **Endpoint:** `GET https://equran.id/api/v2/tafsir/{chapter}`
   - **Format Data:** `data.tafsir[].teks`
2. **Tafsir Al-Mukhtasar (Tafsir Center):**
   - **CDN:** `https://cdn.jsdelivr.net/gh/spa5k/tafsir_api@main/tafsir/indonesian-mokhtasar/{chapter}.json`
3. **Tafsir As-Sa'di:**
   - **CDN:** `https://cdn.jsdelivr.net/gh/spa5k/tafsir_api@main/tafsir/id-tafsir-as-saadi/{chapter}.json`

### 4.2 Tafsir Bahasa Inggris
1. **Ibn Kathir (Abridged):**
   - **Endpoint:** `GET https://api.quran.com/api/v4/tafsirs/169/by_chapter/{chapter}?per_page=300`
   - **Grouping Logic:** Ayat berurutan yang memiliki tafsir gabungan dikelompokkan ke rentang `{from, to, text}`.

---

## 5. Sumber Audio Murottal & Word Timings

### 5.1 Daftar Qari Terverifikasi (*Word-Level Segment Timings*)

| Reciter ID (QDC) | Nama Qari | Style / Karakter |
| :---: | :--- | :--- |
| **7** | Mishari Rashid al-`Afasy | Murattal |
| **6** | Mahmoud Khalil Al-Husary | Murattal |
| **12** | Mahmoud Khalil Al-Husary | Muallim (Teaching Pace) |
| **2** | AbdulBaset AbdulSamad | Murattal |
| **9** | Mohamed Siddiq al-Minshawi | Murattal |
| **4** | Abu Bakr al-Shatri | Murattal |
| **3** | Abdur-Rahman as-Sudais | Murattal |

### 5.2 Audio Surah Penuh & Karaoke Segment Timings
- **Endpoint:** `GET https://api.qurancdn.com/api/qdc/audio/reciters/{reciterId}/audio_files?chapter={chapter}&segments=true`
- **Struktur Response:**
  ```json
  {
    "audio_files": [
      {
        "audio_url": "https://download.quranicaudio.com/quran/mishaari_raashid_al_3afaasee/001.mp3",
        "format": "mp3",
        "verse_timings": [
          {
            "verse_key": "1:1",
            "timestamp_from": 0,
            "timestamp_to": 6090,
            "duration": 6090,
            "segments": [
              [1, 0, 1140],
              [2, 1140, 2400],
              [3, 2400, 3990],
              [4, 3990, 6090]
            ]
          }
        ]
      }
    ]
  }
  ```
- **Keterangan Segments:** Tuple 3 elemen: `[nomor_kata_1_based, start_ms, end_ms]`.

### 5.3 Audio Word-by-Word (Lafaz Kata Terpisah)
- Menggunakan CDN statis tanpa query database:
  ```
  Pattern: https://audio.qurancdn.com/wbw/{pad3(surah)}_{pad3(verse)}_{pad3(word)}.mp3
  Contoh:  https://audio.qurancdn.com/wbw/001_001_001.mp3  (Surah 1, Ayat 1, Kata 1)
  ```

---

## 6. Ringkasan Kebutuhan Penyimpanan Database

```
+-------------------------------------------------------------+
| PostgreSQL (Local Sub-millisecond Read)                     |
|                                                             |
|  - surahs               (114 baris)                         |
|  - verses + words JSONB (6.236 baris, ~18 MB)               |
|  - reciters             (7 baris)                           |
|  - surah_audio_timings  (7 qari x 114 surah = 798 baris)    |
|  - tafsirs              (opsional, grouped per passage)     |
+-------------------------------------------------------------+
```

