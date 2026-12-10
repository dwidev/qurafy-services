-- +goose Up
-- +goose StatementBegin
-- Riwayat langganan per pembaca. subscription_events sebelumnya hanya mencatat
-- id event dan payload mentah, jadi tidak bisa difilter per user. user_id diisi
-- saat webhook memproses event: hasil resolusi ledger, bukan payload.
ALTER TABLE subscription_events
    ADD COLUMN user_id UUID NULL REFERENCES users(id) ON DELETE CASCADE,
    ADD COLUMN product_id TEXT NULL,
    ADD COLUMN status TEXT NULL,
    ADD COLUMN expires_at TIMESTAMPTZ NULL,
    ADD COLUMN environment TEXT NULL;

CREATE INDEX idx_subscription_events_user
    ON subscription_events(user_id, processed_at DESC);

ALTER TABLE subscriptions
    ADD COLUMN product_id TEXT NULL;

-- Backfill baris lama: providerSubId di payload satu-satunya kaitan ke ledger.
-- Baris yang tidak cocok dibiarkan user_id NULL dan tidak pernah ditampilkan.
UPDATE subscription_events e
SET user_id = s.user_id
FROM subscriptions s
WHERE e.user_id IS NULL
  AND e.provider = s.provider
  AND e.payload->>'providerSubId' = s.provider_sub_id;

UPDATE subscription_events e
SET user_id = v.user_id
FROM iap_verifications v
WHERE e.user_id IS NULL
  AND e.provider = v.provider
  AND e.payload->>'providerSubId' = v.provider_sub_id;

UPDATE subscription_events e
SET environment = s.environment
FROM subscriptions s
WHERE e.environment IS NULL
  AND e.user_id IS NOT NULL
  AND e.provider = s.provider
  AND e.payload->>'providerSubId' = s.provider_sub_id;

UPDATE subscription_events
SET product_id = NULLIF(payload->>'productId', '')
WHERE product_id IS NULL;

UPDATE subscriptions s
SET product_id = latest.product_id
FROM (
    SELECT DISTINCT ON (provider, payload->>'providerSubId')
        provider,
        payload->>'providerSubId' AS provider_sub_id,
        product_id
    FROM subscription_events
    WHERE product_id IS NOT NULL
      AND payload->>'providerSubId' IS NOT NULL
    ORDER BY provider, payload->>'providerSubId', processed_at DESC
) latest
WHERE s.product_id IS NULL
  AND s.provider = latest.provider
  AND s.provider_sub_id = latest.provider_sub_id;
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
ALTER TABLE subscriptions
    DROP COLUMN IF EXISTS product_id;

DROP INDEX IF EXISTS idx_subscription_events_user;

ALTER TABLE subscription_events
    DROP COLUMN IF EXISTS environment,
    DROP COLUMN IF EXISTS expires_at,
    DROP COLUMN IF EXISTS status,
    DROP COLUMN IF EXISTS product_id,
    DROP COLUMN IF EXISTS user_id;
-- +goose StatementEnd
