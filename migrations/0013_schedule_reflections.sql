-- +goose Up
-- +goose StatementBegin
CREATE TABLE IF NOT EXISTS schedule_reflections (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    schedule_id UUID NOT NULL REFERENCES plan_schedules(id) ON DELETE CASCADE,
    plan_id UUID NOT NULL REFERENCES khatam_plans(id) ON DELETE CASCADE,
    user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    feeling_emoji VARCHAR(32) NOT NULL,
    feeling_label VARCHAR(100) NOT NULL,
    encrypted_content TEXT NOT NULL,
    encryption_iv TEXT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT uq_schedule_reflections_schedule_id UNIQUE (schedule_id)
);

CREATE INDEX IF NOT EXISTS idx_schedule_reflections_plan_id ON schedule_reflections(plan_id);
CREATE INDEX IF NOT EXISTS idx_schedule_reflections_user_id ON schedule_reflections(user_id);
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DROP TABLE IF EXISTS schedule_reflections;
-- +goose StatementEnd
