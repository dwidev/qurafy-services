-- +goose Up
-- +goose StatementBegin
ALTER TABLE khatam_plans
    ADD COLUMN adjustment_count INTEGER NULL
    CHECK (adjustment_count IS NULL OR adjustment_count >= 0);

ALTER TABLE khatam_plans ALTER COLUMN adjustment_count SET DEFAULT 0;
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
ALTER TABLE khatam_plans DROP COLUMN IF EXISTS adjustment_count;
-- +goose StatementEnd
