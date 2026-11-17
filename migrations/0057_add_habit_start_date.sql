-- +goose Up
-- Habits can be scheduled to begin on a future local date. Before start_date
-- the habit is "upcoming": it cannot be checked. Existing habits start on the
-- local date they were created, preserving today's calendar behaviour.
ALTER TABLE habits ADD COLUMN IF NOT EXISTS start_date DATE;

UPDATE habits h
SET start_date = (h.created_at AT TIME ZONE u.timezone)::date
FROM users u
WHERE u.id = h.user_id AND h.start_date IS NULL;

UPDATE habits
SET start_date = (created_at AT TIME ZONE 'Asia/Jakarta')::date
WHERE start_date IS NULL;

ALTER TABLE habits ALTER COLUMN start_date SET NOT NULL;

-- +goose Down
ALTER TABLE habits DROP COLUMN IF EXISTS start_date;
