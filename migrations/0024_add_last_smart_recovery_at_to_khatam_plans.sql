-- +goose Up
-- +goose StatementBegin
ALTER TABLE khatam_plans
    ADD COLUMN last_smart_recovery_at TIMESTAMPTZ NULL;
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
ALTER TABLE khatam_plans
    DROP COLUMN IF EXISTS last_smart_recovery_at;
-- +goose StatementEnd
