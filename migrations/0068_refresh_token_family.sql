-- +goose Up
-- +goose StatementBegin
-- Reuse detection keluarga refresh token: rotasi mewarisi family_id dari token
-- sebelumnya, sehingga pemakaian token lama yang sudah dicabut dapat mencabut
-- seluruh keluarga token aktif.
ALTER TABLE refresh_tokens
    ADD COLUMN IF NOT EXISTS family_id UUID NULL;

UPDATE refresh_tokens
SET family_id = id
WHERE family_id IS NULL;

ALTER TABLE refresh_tokens
    ALTER COLUMN family_id SET NOT NULL;

CREATE INDEX IF NOT EXISTS idx_refresh_tokens_family_id
    ON refresh_tokens(family_id);
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DROP INDEX IF EXISTS idx_refresh_tokens_family_id;
ALTER TABLE refresh_tokens
    DROP COLUMN IF EXISTS family_id;
-- +goose StatementEnd
