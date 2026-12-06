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

-- name: ListVersesByKeys :many
-- Dipakai katalog inspirasi: 10 key acak dalam satu query, bukan N+1.
SELECT id, surah_id, verse_number, verse_key, juz_number, page_number, text_uthmani, text_uthmani_tajweed, text_indopak, text_imlaei, translation_id, translation_en, transliteration, words, created_at
FROM quran.v_verses
WHERE verse_key = ANY($1::varchar[])
ORDER BY id ASC;

-- name: GetVerseByKey :one
SELECT id, surah_id, verse_number, verse_key, juz_number, page_number, text_uthmani, text_uthmani_tajweed, text_indopak, text_imlaei, translation_id, translation_en, transliteration, words, created_at
FROM quran.v_verses
WHERE verse_key = $1
LIMIT 1;

-- name: ListActiveReciters :many
-- has_chapter_audio memisahkan qari yang punya audio full-surah dari qari yang
-- hanya tersedia untuk audio per ayat. Client memakai flag ini untuk tidak
-- membuka halaman album yang kosong.
--
-- Filter opsional (nil = tanpa filter):
--   has_ayah_audio     -> qari per ayat vs qari full-surah saja
--   has_chapter_audio  -> qari yang punya track full-surah
--   murattal_only      -> hanya style Murattal (dipakai saat has_ayah_audio=false)
--
-- Urutan mengikuti popularity_rank (kecil = populer). id jadi pemecah seri
-- supaya urutan stabil untuk qari yang belum dinilai (default 1000).
--
-- EXISTS memakai unique index (reciter_id, surah_id) di quran.surah_audio_timings,
-- jadi biayanya satu index probe per baris, bukan scan tabel.
WITH daftar AS (
    SELECT r.id, r.name, r.style, r.sample_audio_url, r.is_active, r.created_at,
           r.has_ayah_audio, r.popularity_rank,
           EXISTS (
               SELECT 1 FROM quran.surah_audio_timings sat WHERE sat.reciter_id = r.id
           ) AS has_chapter_audio
    FROM reciters r
    WHERE r.is_active = true
)
SELECT id, name, style, sample_audio_url, is_active, created_at,
       has_ayah_audio, has_chapter_audio
FROM daftar
WHERE (sqlc.narg('has_ayah_audio')::boolean IS NULL
       OR has_ayah_audio = sqlc.narg('has_ayah_audio')::boolean)
  AND (sqlc.narg('has_chapter_audio')::boolean IS NULL
       OR has_chapter_audio = sqlc.narg('has_chapter_audio')::boolean)
  AND (sqlc.narg('murattal_only')::boolean IS NOT TRUE
       OR LOWER(style) = 'murattal')
ORDER BY popularity_rank ASC, id ASC;

-- name: GetReciterByID :one
SELECT id, name, style, sample_audio_url, is_active, has_ayah_audio, created_at
FROM reciters
WHERE id = $1
LIMIT 1;

-- name: ListReciterAudioChapters :many
-- Daftar track satu qari. Sengaja tidak menyertakan verse_timings: daftar 114
-- surah tidak membutuhkannya, dan payload timing bisa ratusan entri per surah.
SELECT sat.reciter_id,
       r.name AS reciter_name,
       r.style,
       sat.surah_id,
       s.name_simple AS chapter_name,
       s.name_arabic AS chapter_name_arabic,
       COALESCE(s.name_en, '') AS chapter_name_en,
       COALESCE(s.name_id, '') AS chapter_name_id,
       COALESCE(s.revelation_place, '') AS revelation_place,
       s.verses_count,
       sat.audio_url,
       sat.duration_ms
FROM quran.surah_audio_timings sat
JOIN quran.surahs s ON s.id = sat.surah_id
JOIN reciters r ON r.id = sat.reciter_id
WHERE sat.reciter_id = $1
ORDER BY sat.surah_id ASC;

-- name: GetAudioTrackDetail :one
SELECT sat.reciter_id,
       r.name AS reciter_name,
       r.style,
       sat.surah_id,
       s.name_simple AS chapter_name,
       s.name_arabic AS chapter_name_arabic,
       COALESCE(s.name_en, '') AS chapter_name_en,
       COALESCE(s.name_id, '') AS chapter_name_id,
       COALESCE(s.revelation_place, '') AS revelation_place,
       s.verses_count,
       sat.audio_url,
       sat.duration_ms,
       sat.verse_timings
FROM quran.surah_audio_timings sat
JOIN quran.surahs s ON s.id = sat.surah_id
JOIN reciters r ON r.id = sat.reciter_id
WHERE sat.reciter_id = $1 AND sat.surah_id = $2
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

-- name: ListTranslationResources :many
-- Metadata atribusi untuk entri translations[] di respons ayat. Hanya resource
-- yang enabled; urutannya tetap supaya 33 lalu 20 seperti sebelumnya.
SELECT resource_id,
       name,
       language,
       COALESCE(author, '') AS author,
       COALESCE(attribution, '') AS attribution
FROM quran.translation_resources
WHERE enabled = true
ORDER BY resource_id ASC;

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
