-- +goose Up
CREATE TYPE saved_verse_type AS ENUM ('favorite', 'bookmark');

CREATE TABLE user_saved_verses (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    surah_number INT NOT NULL CHECK (surah_number BETWEEN 1 AND 114),
    verse_number INT NOT NULL CHECK (verse_number >= 1),
    verse_key VARCHAR(16) NOT NULL,
    page_number INT NOT NULL CHECK (page_number BETWEEN 1 AND 604),
    juz_number INT NOT NULL CHECK (juz_number BETWEEN 1 AND 30),
    surah_name VARCHAR(100) NOT NULL,
    type saved_verse_type NOT NULL DEFAULT 'favorite',
    note TEXT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),

    CONSTRAINT uq_user_verse_type UNIQUE (user_id, surah_number, verse_number, type)
);

CREATE INDEX idx_user_saved_verses_user_type_created ON user_saved_verses(user_id, type, created_at DESC);
CREATE INDEX idx_user_saved_verses_lookup ON user_saved_verses(user_id, surah_number, verse_number);

-- +goose Down
DROP TABLE IF EXISTS user_saved_verses;
DROP TYPE IF EXISTS saved_verse_type;
