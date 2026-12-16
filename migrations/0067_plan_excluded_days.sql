-- +goose Up
-- +goose StatementBegin
-- Hari dikecualikan (mis. haid): hari yang tidak ditagih dan menggeser target.
-- Sengaja tanpa kolom alasan; server tidak perlu tahu sebabnya.
CREATE TABLE IF NOT EXISTS plan_excluded_days (
    id         UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    plan_id    UUID NOT NULL REFERENCES khatam_plans(id) ON DELETE CASCADE,
    start_date DATE NOT NULL,
    end_date   DATE NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT ck_plan_excluded_range CHECK (end_date >= start_date),
    CONSTRAINT ck_plan_excluded_length CHECK (end_date - start_date <= 13)
);

CREATE INDEX IF NOT EXISTS idx_plan_excluded_plan_id
    ON plan_excluded_days(plan_id, start_date);
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DROP TABLE IF EXISTS plan_excluded_days;
-- +goose StatementEnd
