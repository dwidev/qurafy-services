-- +goose Up
-- +goose StatementBegin
-- Urutan tampil qari di GET /quran/recitations. Angka kecil = lebih populer.
-- Default 1000 supaya qari baru yang belum dinilai tampil paling akhir, bukan
-- menyelip di antara qari populer.
ALTER TABLE public.reciters
    ADD COLUMN IF NOT EXISTS popularity_rank smallint NOT NULL DEFAULT 1000;

UPDATE public.reciters
   SET popularity_rank = v.urutan
  FROM (VALUES
      (7,   1),  -- Mishari Rashid al-`Afasy
      (3,   2),  -- Abdur-Rahman as-Sudais
      (10,  3),  -- Sa`ud ash-Shuraym
      (159, 4),  -- Maher al-Muaiqly
      (97,  5),  -- Yasser ad-Dussary
      (104, 6),  -- Nasser Al Qatami
      (2,   7),  -- AbdulBaset AbdulSamad
      (4,   8),  -- Abu Bakr al-Shatri
      (13,  9),  -- Sa`d al-Ghamidi
      (22, 10),  -- Muhammad Ayyoob
      (6,  11),  -- Mahmoud Khalil Al-Husary (Murattal)
      (9,  12),  -- Mohamed Siddiq al-Minshawi
      (12, 13),  -- Mahmoud Khalil Al-Husary (Muallim)
      (5,  14),  -- Hani ar-Rifai
      (15, 15),  -- AbdulBari ath-Thubaity
      (11, 16),  -- AbdulMuhsin al-Qasim
      (17, 17),  -- Sahl Yasin
      (18, 18),  -- Salah Bukhatir
      (161, 19)  -- Khalifah Al Tunaiji
  ) AS v(id, urutan)
 WHERE public.reciters.id = v.id;
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
ALTER TABLE public.reciters DROP COLUMN IF EXISTS popularity_rank;
-- +goose StatementEnd
