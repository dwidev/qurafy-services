-- +goose Up
-- +goose StatementBegin
ALTER TABLE khatam_plans
    ADD COLUMN smart_recovery_count INTEGER NOT NULL DEFAULT 0
    CHECK (smart_recovery_count >= 0);
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
ALTER TABLE khatam_plans
    DROP COLUMN IF EXISTS smart_recovery_count;
-- +goose StatementEnd
