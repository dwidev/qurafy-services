-- +goose Up
CREATE TABLE IF NOT EXISTS surahs (
    id SMALLINT PRIMARY KEY,
    name_arabic VARCHAR(100) NOT NULL,
    name_simple VARCHAR(100) NOT NULL,
    name_en VARCHAR(150) NOT NULL,
    name_id VARCHAR(150) NOT NULL,
    revelation_place VARCHAR(20) NOT NULL,
    revelation_order SMALLINT NOT NULL,
    bismillah_pre BOOLEAN NOT NULL DEFAULT TRUE,
    verses_count SMALLINT NOT NULL,
    start_page SMALLINT NOT NULL,
    end_page SMALLINT NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE IF NOT EXISTS verses (
    id SMALLINT PRIMARY KEY,
    surah_id SMALLINT NOT NULL REFERENCES surahs(id) ON DELETE CASCADE,
    verse_number SMALLINT NOT NULL,
    verse_key VARCHAR(10) NOT NULL UNIQUE,
    juz_number SMALLINT NOT NULL,
    page_number SMALLINT NOT NULL,
    text_uthmani TEXT NOT NULL,
    translation_id TEXT NOT NULL,
    translation_en TEXT NOT NULL,
    words JSONB NOT NULL DEFAULT '[]'::jsonb,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- Index optimasi query reader & khatam schedule
CREATE INDEX IF NOT EXISTS idx_verses_surah_verse ON verses (surah_id, verse_number);
CREATE INDEX IF NOT EXISTS idx_verses_page_number ON verses (page_number);
CREATE INDEX IF NOT EXISTS idx_verses_juz_number ON verses (juz_number);

CREATE TABLE IF NOT EXISTS reciters (
    id SMALLINT PRIMARY KEY,
    name VARCHAR(150) NOT NULL,
    style VARCHAR(100) NOT NULL,
    sample_audio_url TEXT NOT NULL DEFAULT '',
    is_active BOOLEAN NOT NULL DEFAULT TRUE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE IF NOT EXISTS surah_audio_timings (
    id SERIAL PRIMARY KEY,
    reciter_id SMALLINT NOT NULL REFERENCES reciters(id) ON DELETE CASCADE,
    surah_id SMALLINT NOT NULL REFERENCES surahs(id) ON DELETE CASCADE,
    audio_url TEXT NOT NULL,
    duration_ms INTEGER NOT NULL DEFAULT 0,
    verse_timings JSONB NOT NULL DEFAULT '[]'::jsonb,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT uq_reciter_surah UNIQUE (reciter_id, surah_id)
);

-- +goose Down
DROP TABLE IF EXISTS surah_audio_timings;
DROP TABLE IF EXISTS reciters;
DROP TABLE IF EXISTS verses;
DROP TABLE IF EXISTS surahs;
