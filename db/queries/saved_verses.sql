-- name: GetSavedVerseByID :one
SELECT 
    sv.id,
    sv.user_id,
    sv.surah_number,
    sv.verse_number,
    sv.verse_key,
    sv.page_number,
    sv.juz_number,
    sv.surah_name,
    sv.type,
    sv.note,
    sv.created_at,
    sv.updated_at,
    v.text_uthmani,
    v.text_indopak,
    v.text_imlaei,
    v.text_uthmani_simple,
    v.text_uthmani_tajweed,
    v.translation_id,
    v.translation_en,
    v.transliteration
FROM user_saved_verses sv
LEFT JOIN verses v ON v.verse_key = sv.verse_key
WHERE sv.id = $1 AND sv.user_id = $2;

-- name: GetSavedVerseByTypeAndVerse :one
SELECT 
    sv.id,
    sv.user_id,
    sv.surah_number,
    sv.verse_number,
    sv.verse_key,
    sv.page_number,
    sv.juz_number,
    sv.surah_name,
    sv.type,
    sv.note,
    sv.created_at,
    sv.updated_at,
    v.text_uthmani,
    v.text_indopak,
    v.text_imlaei,
    v.text_uthmani_simple,
    v.text_uthmani_tajweed,
    v.translation_id,
    v.translation_en,
    v.transliteration
FROM user_saved_verses sv
LEFT JOIN verses v ON v.verse_key = sv.verse_key
WHERE sv.user_id = $1 AND sv.surah_number = $2 AND sv.verse_number = $3 AND sv.type = $4;

-- name: ListSavedVerses :many
SELECT 
    sv.id,
    sv.user_id,
    sv.surah_number,
    sv.verse_number,
    sv.verse_key,
    sv.page_number,
    sv.juz_number,
    sv.surah_name,
    sv.type,
    sv.note,
    sv.created_at,
    sv.updated_at,
    v.text_uthmani,
    v.text_indopak,
    v.text_imlaei,
    v.text_uthmani_simple,
    v.text_uthmani_tajweed,
    v.translation_id,
    v.translation_en,
    v.transliteration
FROM user_saved_verses sv
LEFT JOIN verses v ON v.verse_key = sv.verse_key
WHERE sv.user_id = $1
  AND (sqlc.narg('type')::saved_verse_type IS NULL OR sv.type = sqlc.narg('type')::saved_verse_type)
ORDER BY sv.created_at DESC
LIMIT $2 OFFSET $3;

-- name: CountSavedVerses :one
SELECT COUNT(*) FROM user_saved_verses
WHERE user_id = $1
  AND (sqlc.narg('type')::saved_verse_type IS NULL OR type = sqlc.narg('type')::saved_verse_type);

-- name: UpsertSavedVerseBookmark :one
-- The write is wrapped in a CTE so the row can be joined to its verse text in
-- the same statement. A bare RETURNING only sees the saved row, which would
-- force a second read-back to fill the verse columns.
WITH upserted AS (
    INSERT INTO user_saved_verses (
        user_id,
        surah_number,
        verse_number,
        verse_key,
        page_number,
        juz_number,
        surah_name,
        type,
        note
    ) VALUES (
        $1, $2, $3, $4, $5, $6, $7, 'bookmark', $8
    )
    ON CONFLICT (user_id, surah_number, verse_number, type)
    DO UPDATE SET
        note = EXCLUDED.note,
        page_number = EXCLUDED.page_number,
        juz_number = EXCLUDED.juz_number,
        surah_name = EXCLUDED.surah_name,
        updated_at = NOW()
    RETURNING *
)
SELECT
    sv.id,
    sv.user_id,
    sv.surah_number,
    sv.verse_number,
    sv.verse_key,
    sv.page_number,
    sv.juz_number,
    sv.surah_name,
    sv.type,
    sv.note,
    sv.created_at,
    sv.updated_at,
    v.text_uthmani,
    v.text_indopak,
    v.text_imlaei,
    v.text_uthmani_simple,
    v.text_uthmani_tajweed,
    v.translation_id,
    v.translation_en,
    v.transliteration
FROM upserted sv
LEFT JOIN verses v ON v.verse_key = sv.verse_key;

-- name: InsertSavedVerseFavorite :one
WITH inserted AS (
    INSERT INTO user_saved_verses (
        user_id,
        surah_number,
        verse_number,
        verse_key,
        page_number,
        juz_number,
        surah_name,
        type
    ) VALUES (
        $1, $2, $3, $4, $5, $6, $7, 'favorite'
    )
    RETURNING *
)
SELECT
    sv.id,
    sv.user_id,
    sv.surah_number,
    sv.verse_number,
    sv.verse_key,
    sv.page_number,
    sv.juz_number,
    sv.surah_name,
    sv.type,
    sv.note,
    sv.created_at,
    sv.updated_at,
    v.text_uthmani,
    v.text_indopak,
    v.text_imlaei,
    v.text_uthmani_simple,
    v.text_uthmani_tajweed,
    v.translation_id,
    v.translation_en,
    v.transliteration
FROM inserted sv
LEFT JOIN verses v ON v.verse_key = sv.verse_key;

-- name: DeleteSavedVerseByID :exec
DELETE FROM user_saved_verses
WHERE id = $1 AND user_id = $2;

-- name: DeleteSavedVerseByVerse :exec
DELETE FROM user_saved_verses
WHERE user_id = $1 
  AND surah_number = $2 
  AND verse_number = $3 
  AND (sqlc.narg('type')::saved_verse_type IS NULL OR type = sqlc.narg('type')::saved_verse_type);

-- name: UpdateSavedVerseNote :one
WITH updated AS (
    UPDATE user_saved_verses target
    SET note = $3, updated_at = NOW()
    WHERE target.id = $1 AND target.user_id = $2 AND target.type = 'bookmark'
    RETURNING target.*
)
SELECT
    sv.id,
    sv.user_id,
    sv.surah_number,
    sv.verse_number,
    sv.verse_key,
    sv.page_number,
    sv.juz_number,
    sv.surah_name,
    sv.type,
    sv.note,
    sv.created_at,
    sv.updated_at,
    v.text_uthmani,
    v.text_indopak,
    v.text_imlaei,
    v.text_uthmani_simple,
    v.text_uthmani_tajweed,
    v.translation_id,
    v.translation_en,
    v.transliteration
FROM updated sv
LEFT JOIN verses v ON v.verse_key = sv.verse_key;

-- name: ListSavedVersesStatusBySurah :many
SELECT verse_number, type
FROM user_saved_verses
WHERE user_id = $1 AND surah_number = $2;
