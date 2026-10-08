# Prompt untuk Mobile (Flutter) — Satukan Model `Position`

> Tempelkan ke sesi coding di repo Flutter. Backend sudah berubah; app harus mengikuti.

---

## Konteks

Backend baru saja menyatukan **semua** objek posisi baca (khatam personal, khatam bareng, analytics, recap, dan response ayat) menjadi **satu bentuk wire yang seragam**. Sebelumnya app memakai beberapa model berbeda untuk hal yang sama.

**Tugas:** buat **satu** model `Position` di Flutter dan pakai di **semua** tempat yang sebelumnya punya model posisi sendiri-sendiri.

## Bentuk wire baru (WAJIB sama persis)

```json
{
  "page": 5,
  "surah": 2,
  "verse": 41,
  "juz": 1,
  "surahNameId": "Al-Baqarah",
  "surahNameArabic": "البقرة"
}
```

- Keenam field **selalu ada** (tidak ada `omitempty`). Jangan pakai nullable untuk `juz`/`page` — keduanya kini **wajib** `int`.
- Acuan resmi: `docs/core/api-contract.md` §3.1.

## Yang berubah (BREAKING)

| Sebelum | Sesudah |
|---|---|
| `surahName` | **`surahNameId`** (transliterasi Latin, mis. `"Al-Baqarah"`) |
| (tidak ada) | **`surahNameArabic`** (mis. `"البقرة"`) — field baru, untuk tampilan RTL |
| Recap memakai `surahNameAr` | **`surahNameArabic`** |
| `juz`/`page` bisa `null` (khusus grup/recap) | **selalu ada**, tipe `int` |

`page`, `surah`, `verse`, `juz` **tidak berubah** makna.

## Langkah

1. Cari semua model posisi yang ada (kemungkinan bernama `ReadingPosition`, `VersePosition`, `RecapPosition`, `StartPosition`/`EndPosition` inline).
2. Ganti dengan **satu** model `Position`:

```dart
class Position {
  final int page;
  final int surah;
  final int verse;
  final int juz;
  final String surahNameId;
  final String surahNameArabic;

  const Position({
    required this.page,
    required this.surah,
    required this.verse,
    required this.juz,
    required this.surahNameId,
    required this.surahNameArabic,
  });

  factory Position.fromJson(Map<String, dynamic> json) => Position(
        page: json['page'] as int? ?? 0,
        surah: json['surah'] as int? ?? 0,
        verse: json['verse'] as int? ?? 0,
        juz: json['juz'] as int? ?? 0,
        surahNameId: json['surahNameId'] as String? ?? '',
        surahNameArabic: json['surahNameArabic'] as String? ?? '',
      );

  Map<String, dynamic> toJson() => {
        'page': page,
        'surah': surah,
        'verse': verse,
        'juz': juz,
        'surahNameId': surahNameId,
        'surahNameArabic': surahNameArabic,
      };
}
```

3. Pakai model ini di **setiap** field posisi pada response/request: `startPosition`, `endPosition`, `resumeFrom`, `lastReadPosition`, `sessionSummary.lastReadPosition`, `mySlot.start`/`end`, `relaySlots[].start`/`end`, dan posisi di `recap.dailyBreakdown`.
4. Ubah setiap pembacaan `surahName` → `surahNameId`, dan `surahNameAr` → `surahNameArabic`.
5. Di UI, tampilkan `surahNameId` (Latin) dan, bila perlu, `surahNameArabic` (RTL).

## PENTING — jangan diubah

`verses[]` dan `nextVerse` di `GET /quran/schedules/{id}/verses` (dan `.../relay-slots/.../verses`) adalah **daftar ayat**, BUKAN objek posisi. Item ayat tetap memakai `surahName` + `surahNameArabic` + `verseKey`/`pageNumber`/`juzNumber`. **Jangan** ganti model item ayat.

Begitu juga `juzList[].surahName`, `surahList[].nameAr/nameEn`, dan `surahName` di saved-verses/notifikasi — bukan posisi, biarkan.

## Catatan request

- `POST /tracker/khatam/plans`: `startPosition` tetap boleh dikirim ringkas — `{"surah":2,"verse":142}` atau `{"juz":2}` atau `{"page":22}`. Server melengkapi `page`/`juz`/nama surah. Jangan kirim `surahNameId`/`surahNameArabic` di request.
- `POST /khatam/groups/{groupId}/sessions`: body tetap `{"surah":..,"verse":..}`. Server mengisi sisanya.

## Verifikasi

- Tidak ada lagi referensi `surahNameAr` atau `surahName` pada **model posisi**.
- Parsing semua endpoint berposisi tidak error (khatam plan/schedule/session/archive, grup detail/relay-slots/take, analytics recent sessions, recap).
- Tampilan nama surah benar (Latin + Arab).
