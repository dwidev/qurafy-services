# Panduan Implementasi Mobile: Audio Murottal, Latin Transliterasi, & Font Preference

Dokumen ini adalah panduan lengkap implementasi untuk Flutter Mobile App (`qurafy-mobile`) terkait integrasi:
1. **Preferensi Font Arab (`arabicFontFamily`) & Font Size (Min: 24.0, Max: 52.0)**
2. **Preferensi Qari Murottal (`recitationId`)**
3. **Teks Latin Transliterasi (Per Ayat & Per Kata)**
4. **Audio Playback & Word Highlighting (Karaoke)**

---

## 1. Daftar Perubahan API & Endpoint

### A. User Settings (`/api/v1/settings`)
Menyimpan preferensi tampilan dan qari pilihan user. Seluruh key JSON menggunakan **`camelCase`**.

- **`GET /api/v1/settings`**
  ```json
  {
    "data": {
      "userId": "a3b8c9d0-1234-5678-90ab-cdef12345678",
      "theme": "light",
      "readerMode": "verse",
      "arabicFontSize": 36,
      "arabicFontFamily": "indopak",
      "recitationId": 7,
      "showTranslation": true,
      "showTransliteration": true,
      "showTajweed": false,
      "updatedAt": "2026-09-15T15:00:00Z"
    }
  }
  ```

- **`PATCH /api/v1/settings`**
  ```json
  {
    "arabicFontSize": 36,
    "arabicFontFamily": "uthmanic",
    "recitationId": 7,
    "showTajweed": true
  }
  ```

  **Validasi Nilai (camelCase):**
  - `arabicFontSize`: Integer range **`24` s/d `52`** (pada mobile gunakan `double` `24.0` – `52.0`, cast ke `int` saat kirim payload API).
  - `arabicFontFamily`: `"scheherazade"`, `"uthmanic"`, `"indopak"`, `"amiri"` (Default: `"indopak"`).
  - `recitationId`: Integer ID qari (Default: `7` - *Mishary Rashid al-Afasy*).
  - `readerMode`: `"verse"`, `"mushaf"`.
  - `theme`: `"light"`, `"dark"`, `"system"`.
  - `showTajweed`: Boolean (Default: `false`).

---

### B. List Qari / Reciters (`GET /api/v1/quran/recitations`)
Mengambil daftar pilihan qari untuk ditampilkan di UI Settings / Pemilihan Murottal.

- **Endpoint:** `GET /api/v1/quran/recitations?language=id`
- **Response Shape:**
  ```json
  {
    "recitations": [
      {
        "id": 7,
        "reciter_name": "Mishari Rashid al-`Afasy",
        "reciterName": "Mishari Rashid al-`Afasy",
        "style": "Murattal",
        "translated_name": {
          "name": "Mishari Rashid al-`Afasy",
          "language_name": "indonesian"
        },
        "sampleAudioUrl": "https://verses.quran.com/Alafasy/mp3/001001.mp3"
      },
      {
        "id": 1,
        "reciter_name": "AbdulBaset AbdulSamad",
        "reciterName": "Abdul Basit Abdul Samad",
        "style": "Mujawwad",
        "translated_name": {
          "name": "Abdul Basit Abdul Samad",
          "language_name": "indonesian"
        },
        "sampleAudioUrl": "https://verses.quran.com/AbdulBaset/mp3/001001.mp3"
      }
    ]
  }
  ```

---

### C. Verses Response (Per Chapter / Juz / Schedule)
Semua endpoint pengambilan ayat sudah otomatis memuat:
1. **Terjemahan Kemenag** (`resourceId: 33` / `resource_id: 33`)
2. **Teks Latin Transliterasi per Ayat** (`resourceId: 57` / `resource_id: 57`)
3. **Teks Latin per Kata** (`words[].transliteration.text`)
4. **Audio per Ayat** (`audio.url` + `audio.segments` timestamp)

- **Endpoints:**
  - `GET /api/v1/quran/chapters/{chapter}/verses?page=1&per_page=20&audio={recitationId}`
  - `GET /api/v1/quran/juz/{juz}/verses?audio={recitationId}`
  - `GET /api/v1/quran/schedules/{scheduleId}/verses?audio={recitationId}`

- **Contoh Objek Verse di Response:**
  ```json
  {
    "id": 1,
    "verse_number": 1,
    "verse_key": "1:1",
    "juz_number": 1,
    "page_number": 1,
    "text_uthmani": "بِسْمِ ٱللَّهِ ٱلرَّحْمَـٰنِ ٱلرَّحِيمِ",
    "translations": [
      {
        "id": 33,
        "resource_id": 33,
        "text": "Dengan nama Allah Yang Maha Pengasih, Maha Penyayang."
      },
      {
        "id": 57,
        "resource_id": 57,
        "text": "Bismi Allāhi ar-raḥmāni ar-raḥīmi"
      }
    ],
    "audio": {
      "url": "verses/Alafasy/mp3/001001.mp3",
      "segments": [
        [1, 0, 480],
        [2, 480, 1100],
        [3, 1100, 2500],
        [4, 2500, 4200]
      ]
    },
    "words": [
      {
        "id": 1,
        "position": 1,
        "text_uthmani": "بِسْمِ",
        "transliteration": {
          "text": "bis'mi",
          "language_name": "english"
        },
        "translation": {
          "text": "Dengan nama",
          "language_name": "indonesian"
        }
      }
    ]
  }
  ```

---

## 2. Model Data Dart (Flutter)

### A. Model `UserSettings` (`lib/data/models/user_settings_model.dart`)
```dart
class UserSettingsModel {
  final String userId;
  final String theme;
  final String readerMode;
  final double arabicFontSize; // Mobile Slider: 24.0 s/d 52.0
  final String arabicFontFamily;
  final int recitationId;
  final bool showTranslation;
  final bool showTransliteration;
  final bool showTajweed;
  final DateTime updatedAt;

  UserSettingsModel({
    required this.userId,
    required this.theme,
    required this.readerMode,
    required this.arabicFontSize,
    required this.arabicFontFamily,
    required this.recitationId,
    required this.showTranslation,
    required this.showTransliteration,
    required this.updatedAt,
  });

  factory UserSettingsModel.fromJson(Map<String, dynamic> json) {
    return UserSettingsModel(
      userId: json['userId'] as String,
      theme: json['theme'] as String? ?? 'light',
      readerMode: json['readerMode'] as String? ?? 'verse',
      arabicFontSize: (json['arabicFontSize'] as num?)?.toDouble().clamp(24.0, 52.0) ?? 36.0,
      arabicFontFamily: json['arabicFontFamily'] as String? ?? 'indopak',
      recitationId: json['recitationId'] as int? ?? 7,
      showTranslation: json['showTranslation'] as bool? ?? true,
      showTransliteration: json['showTransliteration'] as bool? ?? true,
      showTajweed: json['showTajweed'] as bool? ?? false,
      updatedAt: DateTime.parse(json['updatedAt'] as String),
    );
  }

  Map<String, dynamic> toJson() => {
    'theme': theme,
    'readerMode': readerMode,
    'arabicFontSize': arabicFontSize.round(), // cast to integer for API
    'arabicFontFamily': arabicFontFamily,
    'recitationId': recitationId,
    'showTranslation': showTranslation,
    'showTransliteration': showTransliteration,
    'showTajweed': showTajweed,
  };
}
```

---

### B. Helper Transliterasi & Audio pada `VerseModel`
```dart
class VerseModel {
  final int id;
  final int verseNumber;
  final String verseKey;
  final int pageNumber;
  final int juzNumber;
  final String textUthmani;
  final List<TranslationItem> translations;
  final VerseAudio? audio;
  final List<WordItem> words;

  VerseModel({
    required this.id,
    required this.verseNumber,
    required this.verseKey,
    required this.pageNumber,
    required this.juzNumber,
    required this.textUthmani,
    required this.translations,
    this.audio,
    required this.words,
  });

  // Ambil terjemahan Kemenag (ID 33)
  String get translationIndo {
    final t = translations.firstWhere(
      (e) => e.resourceId == 33,
      orElse: () => TranslationItem(id: 0, resourceId: 0, text: ''),
    );
    return t.text;
  }

  // Ambil transliterasi Latin per ayat (ID 57)
  String get latinTransliteration {
    final t = translations.firstWhere(
      (e) => e.resourceId == 57,
      orElse: () => TranslationItem(id: 0, resourceId: 0, text: ''),
    );
    return t.text;
  }

  // Full streaming URL untuk audio per ayat (backend sudah menormalisasi URL menjadi absolute)
  String? get fullAudioUrl {
    if (audio == null || audio!.url.isEmpty) return null;
    return audio!.url;
  }
}
```

---

## 3. Slider Font Size & Font Style di Flutter

### Slider Font Size (Min: 24.0, Max: 52.0)
```dart
Slider(
  value: settings.arabicFontSize.clamp(24.0, 52.0),
  min: 24.0,
  max: 52.0,
  divisions: 14,
  label: '${settings.arabicFontSize.round()} pt',
  onChanged: (newSize) {
    // Update local state & debounce PATCH /api/v1/settings
    settingsBloc.add(UpdateArabicFontSize(newSize));
  },
)
```

---

## 4. Audio Murottal Player (`just_audio`)

```dart
import 'package:just_audio/just_audio.dart';

class QuranAudioController {
  final AudioPlayer _player = AudioPlayer();

  Future<void> playVerseList(List<VerseModel> verses, {int startIndex = 0}) async {
    final playlist = ConcatenatingAudioSource(
      children: verses.where((v) => v.fullAudioUrl != null).map((v) {
        return AudioSource.uri(
          Uri.parse(v.fullAudioUrl!),
          tag: v,
        );
      }).toList(),
    );

    await _player.setAudioSource(playlist, initialIndex: startIndex);
    await _player.play();
  }

  Stream<int?> listenWordHighlight(VerseModel currentVerse) {
    return _player.positionStream.map((pos) {
      final currentMs = pos.inMilliseconds;
      if (currentVerse.audio == null) return null;

      for (var segment in currentVerse.audio!.segments) {
        if (currentMs >= segment.startMs && currentMs <= segment.endMs) {
          return segment.wordPosition;
        }
      }
      return null;
    });
  }

  void dispose() {
    _player.dispose();
  }
}
```
