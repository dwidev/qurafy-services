-- name: ListSurahs :many
SELECT id, name_arabic, name_simple, name_en, name_id, revelation_place, revelation_order, bismillah_pre, verses_count, start_page, end_page, created_at
FROM surahs
ORDER BY id ASC;

-- name: GetSurahByID :one
SELECT id, name_arabic, name_simple, name_en, name_id, revelation_place, revelation_order, bismillah_pre, verses_count, start_page, end_page, created_at
FROM surahs
WHERE id = $1
LIMIT 1;

-- name: ListVersesBySurah :many
SELECT id, surah_id, verse_number, verse_key, juz_number, page_number, text_uthmani, text_uthmani_simple, text_uthmani_tajweed, text_indopak, text_imlaei, text_imlaei_simple, text_qpc_hafs, translation_id, translation_en, transliteration, words, created_at
FROM verses
WHERE surah_id = $1
ORDER BY verse_number ASC;

-- name: ListVersesByJuz :many
SELECT id, surah_id, verse_number, verse_key, juz_number, page_number, text_uthmani, text_uthmani_simple, text_uthmani_tajweed, text_indopak, text_imlaei, text_imlaei_simple, text_qpc_hafs, translation_id, translation_en, transliteration, words, created_at
FROM verses
WHERE juz_number = $1
ORDER BY id ASC;

-- name: ListVersesByPage :many
SELECT id, surah_id, verse_number, verse_key, juz_number, page_number, text_uthmani, text_uthmani_simple, text_uthmani_tajweed, text_indopak, text_imlaei, text_imlaei_simple, text_qpc_hafs, translation_id, translation_en, transliteration, words, created_at
FROM verses
WHERE page_number = $1
ORDER BY id ASC;

-- name: ListVersesByGlobalRange :many
SELECT id, surah_id, verse_number, verse_key, juz_number, page_number, text_uthmani, text_uthmani_simple, text_uthmani_tajweed, text_indopak, text_imlaei, text_imlaei_simple, text_qpc_hafs, translation_id, translation_en, transliteration, words, created_at
FROM verses
WHERE id >= $1 AND id <= $2
ORDER BY id ASC;

-- name: GetVerseByKey :one
SELECT id, surah_id, verse_number, verse_key, juz_number, page_number, text_uthmani, text_uthmani_simple, text_uthmani_tajweed, text_indopak, text_imlaei, text_imlaei_simple, text_qpc_hafs, translation_id, translation_en, transliteration, words, created_at
FROM verses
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
SELECT id, reciter_id, surah_id, audio_url, duration_ms, verse_timings, created_at
FROM surah_audio_timings
WHERE reciter_id = $1 AND surah_id = $2
LIMIT 1;

-- name: CountHikmahVersePool :one
SELECT count(*)
FROM verses
WHERE char_length(translation_id) BETWEEN $1::int AND $2::int;

-- name: GetHikmahVersePoolEntry :one
SELECT v.id, v.verse_key, v.translation_id, v.surah_id, v.verse_number,
       s.name_id, s.name_en
FROM verses v
JOIN surahs s ON s.id = v.surah_id
WHERE char_length(v.translation_id) BETWEEN $1::int AND $2::int
ORDER BY v.id ASC
OFFSET $3
LIMIT 1;
