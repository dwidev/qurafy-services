-- +goose Up
-- +goose StatementBegin
-- Satukan bentuk posisi baca di JSONB dengan tipe bersama quran.Position.
-- Sebelumnya posisi menyimpan nama surah di `surahName` (tanpa nama Arab).
-- Kini `surahNameId` + `surahNameArabic`. Idempoten: hanya menyentuh baris yang
-- masih punya key `surahName`.
--
-- Nama Arab diambil dari tabel master `surahs` (migrasi 0008), jadi tak perlu
-- diisi manual. Kolom lain (surah, verse, juz, page) tidak berubah.

-- Helper inline per kolom: ganti key, tambah nama Arab via join ke surahs.
-- khatam_plans.start_position
UPDATE khatam_plans t SET start_position =
    (t.start_position - 'surahName')
    || jsonb_build_object(
        'surahNameId',     t.start_position->>'surahName',
        'surahNameArabic', COALESCE(s.name_arabic, ''))
FROM surahs s
WHERE (t.start_position->>'surah')::int = s.id
  AND t.start_position ? 'surahName';

-- plan_schedules.start_position
UPDATE plan_schedules t SET start_position =
    (t.start_position - 'surahName')
    || jsonb_build_object(
        'surahNameId',     t.start_position->>'surahName',
        'surahNameArabic', COALESCE(s.name_arabic, ''))
FROM surahs s
WHERE (t.start_position->>'surah')::int = s.id
  AND t.start_position ? 'surahName';

-- plan_schedules.end_position
UPDATE plan_schedules t SET end_position =
    (t.end_position - 'surahName')
    || jsonb_build_object(
        'surahNameId',     t.end_position->>'surahName',
        'surahNameArabic', COALESCE(s.name_arabic, ''))
FROM surahs s
WHERE (t.end_position->>'surah')::int = s.id
  AND t.end_position ? 'surahName';

-- reading_sessions.start_position
UPDATE reading_sessions t SET start_position =
    (t.start_position - 'surahName')
    || jsonb_build_object(
        'surahNameId',     t.start_position->>'surahName',
        'surahNameArabic', COALESCE(s.name_arabic, ''))
FROM surahs s
WHERE (t.start_position->>'surah')::int = s.id
  AND t.start_position ? 'surahName';

-- reading_sessions.end_position (nullable)
UPDATE reading_sessions t SET end_position =
    (t.end_position - 'surahName')
    || jsonb_build_object(
        'surahNameId',     t.end_position->>'surahName',
        'surahNameArabic', COALESCE(s.name_arabic, ''))
FROM surahs s
WHERE (t.end_position->>'surah')::int = s.id
  AND t.end_position IS NOT NULL
  AND t.end_position ? 'surahName';
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
-- Balik `surahNameId` -> `surahName`, buang `surahNameArabic`.
-- (Nama Arab hilang saat down; itu memang tak ada di bentuk lama.)

UPDATE khatam_plans t SET start_position =
    (t.start_position - 'surahNameId' - 'surahNameArabic')
    || jsonb_build_object('surahName', t.start_position->>'surahNameId')
WHERE t.start_position ? 'surahNameId';

UPDATE plan_schedules t SET start_position =
    (t.start_position - 'surahNameId' - 'surahNameArabic')
    || jsonb_build_object('surahName', t.start_position->>'surahNameId')
WHERE t.start_position ? 'surahNameId';

UPDATE plan_schedules t SET end_position =
    (t.end_position - 'surahNameId' - 'surahNameArabic')
    || jsonb_build_object('surahName', t.end_position->>'surahNameId')
WHERE t.end_position IS NOT NULL AND t.end_position ? 'surahNameId';

UPDATE reading_sessions t SET start_position =
    (t.start_position - 'surahNameId' - 'surahNameArabic')
    || jsonb_build_object('surahName', t.start_position->>'surahNameId')
WHERE t.start_position ? 'surahNameId';

UPDATE reading_sessions t SET end_position =
    (t.end_position - 'surahNameId' - 'surahNameArabic')
    || jsonb_build_object('surahName', t.end_position->>'surahNameId')
WHERE t.end_position IS NOT NULL AND t.end_position ? 'surahNameId';
-- +goose StatementEnd
