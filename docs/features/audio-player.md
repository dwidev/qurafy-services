# Spesifikasi Teknis — Katalog Audio Murottal (MVP)

**Status:** Diimplementasikan (MVP)
**Tanggal:** 11 November 2026
**Konteks:** Fitur audio player ala Spotify di aplikasi Flutter. Satu track = **satu surah penuh** (bukan per ayat).
**Dokumen terkait:** `docs/core/api-contract.md` §2.6, §2.7, §2.12

---

## 0. Keputusan MVP

MVP hanya menyediakan **katalog audio**:

1. Daftar qari.
2. Daftar track (surah) per qari.
3. Detail satu track + `verseTimings` untuk highlight ayat.

**Tidak ada** penyimpanan state di server: tidak ada save, favorite, resume, riwayat dengar, playlist,
atau analitik. Semua itu ditunda sampai ada kebutuhan produk yang jelas.

Akibat yang perlu disadari:

- Posisi putar terakhir hanya bisa disimpan **lokal di perangkat** (mis. `shared_preferences`) dan
  hilang saat reinstall atau pindah perangkat.
- Favorit hanya lokal; tidak ada sinkronisasi lintas perangkat.
- Server tidak menulis apa pun saat audio diputar. Tidak ada tabel baru.

---

## 1. Yang Sudah Ada di Backend

| Endpoint | Isi |
| --- | --- |
| `GET /api/v1/quran/recitations` | Daftar qari + `hasChapterAudio` |
| `GET /api/v1/quran/recitations/:recitationId/chapters` | 114 track satu qari (baru) |
| `GET /api/v1/quran/recitations/:recitationId/chapters/:chapter` | Detail track + `verseTimings` |

Sumber data: `quran.surah_audio_timings` (7 qari × 114 surah), `quran.surahs`, dan `public.reciters`.
Tidak ada perubahan schema database untuk MVP ini.

### 1.1 Mengapa katalog saja

- Audio full-surah sudah tersedia; yang tidak ada hanyalah cara membacanya per qari.
- Player dasar bisa berjalan sepenuhnya di client: queue, shuffle, repeat, speed, sleep timer,
  unduhan, dan posisi terakhir lokal.
- State di server menambah tabel, endpoint tulis, rate limit, dan kasus multi-perangkat. Itu biaya
  yang belum terbukti dibutuhkan.

---

## 2. Kontrak API

Base: `/api/v1`. Response mengikuti standar `{"code":"200","message":"success","data":…}`.

### 2.1 `GET /quran/recitations`

Tiap qari membawa `hasAyahAudio` dan `hasChapterAudio`. Field lama tidak berubah.

```json
{
  "id": 7,
  "reciterName": "Mishari Rashid al-`Afasy",
  "style": "Murattal",
  "hasAyahAudio": true,
  "hasChapterAudio": true,
  "sampleAudioUrl": "https://verses.quran.com/Alafasy/mp3/001001.mp3"
}
```

- `hasAyahAudio=true` → qari boleh dipakai untuk audio bacaan per ayat.
- `hasAyahAudio=false` → qari hanya punya audio full-surah; mobile memakainya untuk media player.
- `hasChapterAudio` = `false` berarti qari tidak punya audio full-surah; client tidak membuka halaman album.

Filter query opsional (tri-state, tidak dikirim = tanpa filter):

| Param | Efek |
| --- | --- |
| `hasAyahAudio=true` | daftar qari bacaan |
| `hasChapterAudio=true` | daftar qari media player (termasuk qari lama yang punya keduanya) |
| `hasAyahAudio=false` | qari full-surah saja, dibatasi style `Murattal` |

Nilai selain `true`/`false` → `400 INVALID_REQUEST`. Di-cache Redis 24 jam dengan key yang memuat filter (`quran:recitations:lang:{language}:ayah:{true|false|any}:chapter:{true|false|any}`).

Urutan daftar mengikuti `popularity_rank` (kecil = populer), `id` sebagai pemecah seri. Mengubah urutan berarti mengubah kolom itu di database, bukan kode.

### 2.2 `GET /quran/recitations/:recitationId/chapters`

Daftar track milik satu qari, urut `chapterId` naik, **tanpa** `verseTimings`.

```json
{
  "code": "200",
  "message": "success",
  "data": [
    {
      "recitationId": 7,
      "reciterName": "Mishari Rashid al-`Afasy",
      "style": "Murattal",
      "chapterId": 1,
      "chapterName": "Al-Fatihah",
      "chapterNameArabic": "الفاتحة",
      "chapterNameEn": "The Opening",
      "chapterNameId": "Pembukaan",
      "revelationPlace": "makkah",
      "versesCount": 7,
      "audioUrl": "https://download.quranicaudio.com/quran/mishaari_raashid_al_3afaasee/001.mp3",
      "durationMs": 35000,
      "format": "mp3",
      "fileSize": 0
    }
  ]
}
```

Perilaku:

- Qari dikenal tetapi tidak punya audio full-surah → `200` dengan `data: []`.
- Qari tidak ada / tidak aktif → `404 RECITER_NOT_FOUND`.
- `fileSize` bernilai `0` karena raw QF belum menyediakan ukuran file. Client harus menganggapnya
  "tidak diketahui", bukan file kosong.
- Di-cache Redis 24 jam (`quran:audio:chapters:recitation:{recitationId}`).

### 2.3 `GET /quran/recitations/:recitationId/chapters/:chapter`

Detail satu track, termasuk metadata surah dan `verseTimings` untuk highlight ayat.

Field modern: `recitationId`, `reciterName`, `style`, `chapterId`, `chapterName`,
`chapterNameArabic`, `chapterNameEn`, `chapterNameId`, `revelationPlace`, `versesCount`,
`audioUrl`, `durationMs`, `format`, `fileSize`, `verseTimings`.

Field lama yang dipertahankan: `id` (selalu `0`) dan `duration` (detik). Keduanya **deprecated**.

```json
{
  "code": "200",
  "message": "success",
  "data": {
    "recitationId": 7,
    "reciterName": "Mishari Rashid al-`Afasy",
    "style": "Murattal",
    "chapterId": 1,
    "chapterName": "Al-Fatihah",
    "chapterNameArabic": "الفاتحة",
    "chapterNameEn": "The Opening",
    "chapterNameId": "Pembukaan",
    "revelationPlace": "makkah",
    "versesCount": 7,
    "audioUrl": "https://download.quranicaudio.com/quran/mishaari_raashid_al_3afaasee/001.mp3",
    "durationMs": 35000,
    "format": "mp3",
    "fileSize": 0,
    "id": 0,
    "duration": 35,
    "verseTimings": [
      { "verseKey": "1:1", "timestampFrom": 0, "timestampTo": 4500, "segments": [[0, 4500]] }
    ]
  }
}
```

`verseTimings` hanya untuk highlight ayat; pemutaran tetap satu file per surah.

---

## 3. Yang Ditunda (Future)

Semua item berikut **tidak** masuk MVP dan tidak ada kodenya di server. Jangan menambahkannya tanpa
keputusan produk baru.

| Fitur | Catatan bila nanti dibangun |
| --- | --- |
| Resume / lanjutkan mendengarkan | Butuh tabel `audio_progress` per (user, qari, surah) dan endpoint beacon. Sementara: simpan posisi di perangkat. |
| Riwayat dengar | Bisa memakai tabel progress yang sama; perlu batas retensi. |
| Favorit | Butuh `audio_favorites` + endpoint idempoten. |
| Playlist / koleksi | Butuh desain tersendiri; queue lokal cukup untuk MVP. |
| Analitik listen | Butuh event pipeline terpisah; jangan dicampur dengan progress. |
| Proxy audio | Tidak dianjurkan: bandwidth besar, tanpa manfaat keamanan karena konten publik. |

### 3.1 Batasan MVP yang harus dijelaskan ke pengguna

- Posisi terakhir hilang setelah reinstall atau ganti perangkat.
- Tidak ada favorit lintas perangkat.
- Tidak ada "Lanjutkan Mendengarkan" yang tersinkron; client boleh menampilkannya dari data lokal.

---

## 4. Aturan yang Tetap Berlaku

1. Unit pemutaran adalah satu surah penuh. Player tidak memakai endpoint audio per ayat.
2. Mendengarkan audio tidak mengubah `KhatamPlan`, `PlanSchedule`, `ReadingSession`, streak, atau
   analytics.
3. API tidak memproksikan audio; client streaming langsung ke CDN QF. URL selalu dinormalisasi ke
   `https://`.
4. Background playback tetap fitur Pro (`background_audio`) yang ditegakkan di client native.
5. Katalog bersifat publik dan read-only; tidak ada data pribadi yang disimpan.

---

## 5. Rencana Bila State Dibutuhkan Lagi

Urutan yang disarankan agar tidak membangun terlalu banyak sekaligus:

1. Progress + continue listening (satu tabel, satu endpoint tulis).
2. Riwayat dengar (memakai tabel progress).
3. Favorit.
4. Playlist/koleksi.

Setiap langkah harus menambah test usecase sendiri dan tidak menyentuh data khatam.

---

## 6. Verifikasi

- `GET /quran/recitations` mengembalikan `hasChapterAudio`.
- `GET /quran/recitations/7/chapters` mengembalikan 114 track dengan `durationMs > 0` dan `audioUrl` https.
- `GET /quran/recitations/7/chapters/1` mengembalikan metadata surah dan `verseTimings`.
- Qari tanpa audio → `data: []`; qari tidak dikenal → `404 RECITER_NOT_FOUND`.
- `HEAD`/`GET` pada `audioUrl` mendukung `Range` (seek) dan `Content-Length` (unduhan).
