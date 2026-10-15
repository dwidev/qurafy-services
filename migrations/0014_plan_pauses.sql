-- +goose Up
-- +goose StatementBegin
CREATE TABLE IF NOT EXISTS plan_pauses (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    plan_id UUID NOT NULL REFERENCES khatam_plans(id) ON DELETE CASCADE,
    sequence INTEGER NOT NULL,
    start_date DATE NOT NULL,
    end_date DATE NOT NULL,
    shift_days INTEGER NOT NULL DEFAULT 0,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT uq_plan_pauses_plan_sequence UNIQUE (plan_id, sequence),
    CONSTRAINT ck_plan_pauses_range CHECK (end_date >= start_date)
);

CREATE INDEX IF NOT EXISTS idx_plan_pauses_plan_id ON plan_pauses(plan_id);
-- +goose StatementEnd

-- +goose StatementBegin
ALTER TABLE khatam_plans
ADD COLUMN IF NOT EXISTS paused_until DATE NULL;
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
ALTER TABLE khatam_plans
DROP COLUMN IF EXISTS paused_until;
-- +goose StatementEnd

-- +goose StatementBegin
DROP TABLE IF EXISTS plan_pauses;
-- +goose StatementEnd
