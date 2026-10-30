-- +goose Up
-- +goose StatementBegin

-- Lepas ikatan daily_verses ke public.verses, tanpa menghapus datanya.
--
-- Kenapa harus lebih dulu: selama FK ini ada, DROP TABLE public.verses (0048)
-- tidak akan bisa jalan. Constraint-nya dilepas tanpa CASCADE sesuai PRD §12.1,
-- supaya kalau ada ketergantungan lain yang tidak terduga, migrasi ini berhenti
-- dan memberi tahu — bukan diam-diam ikut menghapus sesuatu.
--
-- Kolom verse_id TETAP ADA dan sengaja TIDAK diberi FK baru ke quran.verses:
-- sync ulang dari QF dapat mengganti isi quran.verses, sehingga baris yang
-- dirujuk daily_verses bisa hilang atau berubah id-nya. Menambahkan FK baru
-- akan membuat sync gagal karena melanggar constraint, atau menghapus data
-- daily_verses kalau memakai ON DELETE CASCADE. verse_id di sini adalah
-- referensi lemah: nilainya berarti, tetapi tidak dijaga database.
ALTER TABLE daily_verses DROP CONSTRAINT daily_verses_verse_id_fkey;

-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin

-- Memasang kembali FK hanya masuk akal kalau public.verses masih ada. Kalau
-- migrasi 0048 sudah dijalankan, perintah ini akan gagal — dan itu benar:
-- rollback tidak bisa menghidupkan kembali tabel yang sudah dimusnahkan.
ALTER TABLE daily_verses
  ADD CONSTRAINT daily_verses_verse_id_fkey
  FOREIGN KEY (verse_id) REFERENCES public.verses(id);

-- +goose StatementEnd
