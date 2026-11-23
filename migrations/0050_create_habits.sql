-- +goose Up
-- Habit Tracker: habit buatan pengguna (habits + habit_entries) dan checklist
-- sholat fardhu yang katalognya tetap di kode (prayer_logs).

CREATE TABLE IF NOT EXISTS habits (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    -- Client-supplied create idempotency key. Unique per user so a retry does
    -- not create a second row; NULL for habits created without one.
    request_id TEXT,
    title TEXT NOT NULL CHECK (char_length(title) BETWEEN 1 AND 100),
    icon_key TEXT NOT NULL DEFAULT 'star',
    category TEXT NOT NULL DEFAULT 'other'
        CHECK (category IN (
            'prayer','worship','quran','self_care','learning','other',
            'exercise','health','sleep','family','work','social',
            'morning','night','food','finance',
            'hobby','household','creativity','writing','music','hygiene',
            'reflection','productivity','cooking','language'
        )),
    mode TEXT NOT NULL DEFAULT 'done'
        CHECK (mode IN ('done','increment')),
    schedule_label TEXT NOT NULL DEFAULT '',
    target INTEGER,
    target_unit TEXT NOT NULL DEFAULT '',
    is_pinned BOOLEAN NOT NULL DEFAULT false,
    source TEXT NOT NULL DEFAULT 'manual'
        CHECK (source IN ('manual','derived_tilawah')),
    status TEXT NOT NULL DEFAULT 'active'
        CHECK (status IN ('active','archived')),
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT chk_habit_target
        CHECK (mode = 'increment' OR target IS NULL),
    CONSTRAINT chk_habit_increment_target
        CHECK (mode <> 'increment' OR (target IS NOT NULL AND target >= 1))
);

-- Re-apply the category constraint so an already-created table gets the new
-- enum when this migration is re-run (goose does not re-run edited migrations).
ALTER TABLE habits DROP CONSTRAINT IF EXISTS habits_category_check;

UPDATE habits SET category = CASE category
    WHEN 'ibadah' THEN 'worship'
    WHEN 'olahraga' THEN 'exercise'
    WHEN 'kesehatan' THEN 'health'
    WHEN 'tidur' THEN 'sleep'
    WHEN 'keluarga' THEN 'family'
    WHEN 'kerja' THEN 'work'
    WHEN 'sosial' THEN 'social'
    WHEN 'pagi' THEN 'morning'
    WHEN 'malam' THEN 'night'
    WHEN 'makan' THEN 'food'
    WHEN 'keuangan' THEN 'finance'
    ELSE category
END
WHERE category IN (
    'ibadah','olahraga','kesehatan','tidur','keluarga','kerja','sosial',
    'pagi','malam','makan','keuangan'
);

ALTER TABLE habits ADD CONSTRAINT habits_category_check
    CHECK (category IN (
        'prayer','worship','quran','self_care','learning','other',
        'exercise','health','sleep','family','work','social',
        'morning','night','food','finance',
        'hobby','household','creativity','writing','music','hygiene',
        'reflection','productivity','cooking','language'
    ));

CREATE INDEX IF NOT EXISTS idx_habits_user_status ON habits(user_id, status);
CREATE UNIQUE INDEX IF NOT EXISTS uq_habits_user_request
    ON habits(user_id, request_id) WHERE request_id IS NOT NULL;
-- At most one derived-tilawah habit per user.
CREATE UNIQUE INDEX IF NOT EXISTS uq_habits_one_derived
    ON habits(user_id) WHERE source = 'derived_tilawah';

CREATE TABLE IF NOT EXISTS habit_entries (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    habit_id UUID NOT NULL REFERENCES habits(id) ON DELETE CASCADE,
    entry_date DATE NOT NULL,
    value INTEGER NOT NULL CHECK (value >= 0),
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT uq_habit_entry UNIQUE (habit_id, entry_date)
);

CREATE INDEX IF NOT EXISTS idx_habit_entries_habit_date ON habit_entries(habit_id, entry_date);

-- Checklist sholat fardhu: baris hanya ada bila sholat ditandai selesai.
-- Tidak ada provisi: 5 key selalu ada dari katalog kode.
CREATE TABLE IF NOT EXISTS prayer_logs (
    user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    prayer_date DATE NOT NULL,
    prayer_key TEXT NOT NULL
        CHECK (prayer_key IN ('subuh','dzuhur','ashar','maghrib','isya')),
    completed_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    PRIMARY KEY (user_id, prayer_date, prayer_key)
);

-- +goose Down
DROP TABLE IF EXISTS prayer_logs;
DROP TABLE IF EXISTS habit_entries;
DROP TABLE IF EXISTS habits;
