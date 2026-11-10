-- name: ListSurahs :many
SELECT id, name_arabic, name_simple, name_en, name_id, revelation_place, revelation_order, bismillah_pre, verses_count, start_page, end_page, synced_at AS created_at
FROM quran.surahs
ORDER BY id ASC;

-- name: GetSurahByID :one
SELECT id, name_arabic, name_simple, name_en, name_id, revelation_place, revelation_order, bismillah_pre, verses_count, start_page, end_page, synced_at AS created_at
FROM quran.surahs
WHERE id = $1
LIMIT 1;

-- name: ListVersesBySurah :many
SELECT id, surah_id, verse_number, verse_key, juz_number, page_number, text_uthmani, text_uthmani_tajweed, text_indopak, text_imlaei, translation_id, translation_en, transliteration, words, created_at
FROM quran.v_verses
WHERE surah_id = $1
ORDER BY verse_number ASC;

-- name: ListVersesByJuz :many
SELECT id, surah_id, verse_number, verse_key, juz_number, page_number, text_uthmani, text_uthmani_tajweed, text_indopak, text_imlaei, translation_id, translation_en, transliteration, words, created_at
FROM quran.v_verses
WHERE juz_number = $1
ORDER BY id ASC;

-- name: ListVersesByPage :many
SELECT id, surah_id, verse_number, verse_key, juz_number, page_number, text_uthmani, text_uthmani_tajweed, text_indopak, text_imlaei, translation_id, translation_en, transliteration, words, created_at
FROM quran.v_verses
WHERE page_number = $1
ORDER BY id ASC;

-- name: ListVersesByGlobalRange :many
SELECT id, surah_id, verse_number, verse_key, juz_number, page_number, text_uthmani, text_uthmani_tajweed, text_indopak, text_imlaei, translation_id, translation_en, transliteration, words, created_at
FROM quran.v_verses
WHERE id >= $1 AND id <= $2
ORDER BY id ASC;

-- name: GetVerseByKey :one
SELECT id, surah_id, verse_number, verse_key, juz_number, page_number, text_uthmani, text_uthmani_tajweed, text_indopak, text_imlaei, translation_id, translation_en, transliteration, words, created_at
FROM quran.v_verses
WHERE verse_key = $1
LIMIT 1;

-- name: ListActiveReciters :many
SELECT id, name, style, sample_audio_url, is_active, created_at
FROM reciters
WHERE is_active = true
ORDER BY id ASC;

-- name: GetReciterByID :one
SELECT id, name, style, sample_audio_url, is_active, created_at
FROM reciters
WHERE id = $1
LIMIT 1;

-- name: GetSurahAudioTiming :one
-- quran.surah_audio_timings tidak punya id maupun created_at: kuncinya adalah
-- (reciter_id, surah_id), dan yang bermakna hanya isi timing-nya. Dua kolom
-- lama tetap diproyeksikan sebagai nilai tetap supaya bentuk row tidak berubah
-- dan mapper tidak perlu bercabang. id selalu 0 karena tidak ada yang membacanya
-- (reader.go hanya memakai VerseTimings).
SELECT 0::int AS id, reciter_id, surah_id, audio_url, duration_ms, verse_timings, synced_at AS created_at
FROM quran.surah_audio_timings
WHERE reciter_id = $1 AND surah_id = $2
LIMIT 1;

-- name: CountHikmahVersePool :one
SELECT count(*)
FROM quran.v_verses
WHERE char_length(translation_id) BETWEEN $1::int AND $2::int;

-- name: GetHikmahVersePoolEntry :one
SELECT v.id, v.verse_key, v.translation_id, v.surah_id, v.verse_number,
       s.name_simple
FROM quran.v_verses v
JOIN quran.surahs s ON s.id = v.surah_id
WHERE char_length(v.translation_id) BETWEEN $1::int AND $2::int
ORDER BY v.id ASC
OFFSET $3
LIMIT 1;

-- name: GetMushafPage :one
SELECT page_number, juz_number, surahs_on_page, lines
FROM quran.mushaf_pages
WHERE page_number = $1
LIMIT 1;

-- name: ListVerseTranslationsByKeys :many
-- Dua resource yang dipakai reader: 33 (Kemenag RI) dan 20 (Saheeh
-- International). Satu query untuk seluruh ayat halaman mushaf — halaman
-- biasanya memuat 7-17 ayat, jadi ini bukan N+1.
SELECT verse_key, resource_id, text
FROM quran.translations
WHERE resource_id IN (20, 33)
  AND verse_key = ANY($1::varchar[]);

-- name: GetTafsirByVerseKey :one
-- Tafsir QF dikelompokkan per rentang ayat. Baris yang diminta bisa jadi baris
-- tanpa teks; teks sebenarnya ada di awal grup (group_verse_key_from), jadi
-- join itu yang menyediakan isi tafsir.
SELECT r.resource_id,
       r.name,
       COALESCE(r.author, '') AS author,
       COALESCE(r.language, '') AS language,
       COALESCE(r.attribution, '') AS attribution,
       s.group_verse_key_from,
       s.group_verse_key_to,
       COALESCE(s.group_verses_count, 1)::int AS group_verses_count,
       s.text
FROM quran.tafsirs t
JOIN quran.tafsirs s
  ON s.resource_id = t.resource_id
 AND s.verse_key = t.group_verse_key_from
JOIN quran.tafsir_resources r ON r.resource_id = t.resource_id
WHERE t.resource_id = 169
  AND t.verse_key = $1
LIMIT 1;
