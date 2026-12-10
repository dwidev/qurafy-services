-- +goose Up
-- +goose StatementBegin
-- notified_at menandai badge yang sudah dilihat app. NULL berarti belum
-- dilaporkan lewat GET /me/entitlements; baris lama otomatis NULL sehingga
-- pemilik badge yang sudah ada melihatnya sekali lagi setelah rilis ini.
ALTER TABLE user_special_trophies
    ADD COLUMN notified_at TIMESTAMPTZ NULL;
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
ALTER TABLE user_special_trophies
    DROP COLUMN IF EXISTS notified_at;
-- +goose StatementEnd
