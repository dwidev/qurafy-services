-- +goose Up
-- +goose StatementBegin
-- trial_started_at menandai pembaca yang pernah memakai trial gratis. Sifatnya
-- sticky: diisi sekali, tidak pernah dikosongkan oleh periode berbayar,
-- renewal, atau perubahan status. NULL berarti belum pernah trial, termasuk
-- semua baris lama.
ALTER TABLE subscriptions
    ADD COLUMN trial_started_at TIMESTAMPTZ NULL;
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
ALTER TABLE subscriptions
    DROP COLUMN IF EXISTS trial_started_at;
-- +goose StatementEnd
