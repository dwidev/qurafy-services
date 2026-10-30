-- +goose Up
-- +goose StatementBegin

-- Musnahkan tabel quran legacy yang sudah digantikan schema quran.*.
--
-- Tanpa CASCADE, dengan sengaja. Kalau masih ada tabel atau view lain yang
-- bergantung pada salah satu tabel di bawah, migrasi ini akan gagal dan
-- berhenti — itu perilaku yang diinginkan. CASCADE di sini berarti menghapus
-- data yang tidak kita periksa lebih dulu.
--
-- public.reciters TIDAK dihapus: masih dipakai quran.build untuk memetakan
-- qari ke chapter recitation QF (lihat internal/quran/build/chapters.go).
--
-- IF EXISTS dipakai supaya migrasi ini aman diulang. Tanpa itu, rollback lalu
-- deploy ulang (Down kosong, Up dijalankan lagi) akan gagal karena tabelnya
-- sudah tidak ada — kegagalan yang tidak menandakan masalah apa pun dan hanya
-- membuat deploy berhenti tanpa alasan.
DROP TABLE IF EXISTS public.surah_audio_timings;
DROP TABLE IF EXISTS public.verses;
DROP TABLE IF EXISTS public.surahs;

-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin

-- Sengaja kosong.
--
-- Isi ketiga tabel ini berasal dari sync QF dan dari seeder yang sudah dihapus
-- di Langkah 9. Rollback tidak bisa membangunnya kembali, dan membuat tabel
-- kosong dengan struktur yang sama hanya akan menyesatkan: aplikasi akan
-- membaca tabel kosong tanpa error apa pun.
--
-- Kalau benar-benar perlu kembali ke keadaan sebelum migrasi ini, satu-satunya
-- jalan adalah restore dari backup yang diambil sebelum 0048 dijalankan.

-- +goose StatementEnd
