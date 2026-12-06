-- +goose Up
-- Bahasa antarmuka pembaca untuk teks yang digenerate server (push, reminder,
-- inbox). Baris lama otomatis menjadi 'id' lewat DEFAULT.
ALTER TABLE user_settings
ADD COLUMN language TEXT NOT NULL DEFAULT 'id' CHECK (language IN ('id', 'en'));

-- +goose Down
ALTER TABLE user_settings
DROP COLUMN language;
