-- +goose Up
-- +goose StatementBegin
-- Pemetaan qari internal ke resource QF chapter_recitations.
--
-- Untuk tujuh qari yang dipakai sekarang, ID qari internal KEBETULAN sama
-- dengan ID resource chapter_recitations QF:
--
--   reciter 12 = chapter_recitations:12  Al-Husary Muallim
--   reciter  2 = chapter_recitations:2   AbdulBaset Murattal
--   ...
--
-- Tapi itu kebetulan, bukan jaminan. Kalau QF menambah qari di awal daftar,
-- penyamaan ID akan membuat audio menempel ke qari yang salah tanpa error.
-- Karena itu pemetaan ditulis eksplisit di sini, dan builder memakai kolom
-- ini — bukan menyamakan angka.
--
-- Diverifikasi dari audio_url chapter 1 tiap resource saat sinkronisasi
-- (dokumentasi lengkap: plan §0.3).
UPDATE public.reciters AS r
SET qf_chapter_recitation_id = m.recitation_id
FROM (VALUES
    (2,  2),   -- AbdulBaset AbdulSamad      / Murattal
    (3,  3),   -- Abdur-Rahman as-Sudais     / Murattal
    (4,  4),   -- Abu Bakr al-Shatri         / Murattal
    (6,  6),   -- Mahmoud Khalil Al-Husary   / Murattal
    (7,  7),   -- Mishari Rashid al-Afasy    / Murattal
    (9,  9),   -- Mohamed Siddiq al-Minshawi / Murattal
    (12, 12)   -- Mahmoud Khalil Al-Husary   / Muallim
) AS m(reciter_id, recitation_id)
WHERE r.id = m.reciter_id
  AND r.qf_chapter_recitation_id IS DISTINCT FROM m.recitation_id;
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
UPDATE public.reciters
SET qf_chapter_recitation_id = NULL
WHERE id IN (2, 3, 4, 6, 7, 9, 12);
-- +goose StatementEnd
