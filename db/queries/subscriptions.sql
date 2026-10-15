-- name: FindActiveSubscriptionByUserID :one
SELECT id, user_id, tier, status, provider, provider_sub_id, original_transaction_id, linked_purchase_token, last_verified_at, started_at, expires_at, cancel_at_period_end, environment, created_at, updated_at
FROM subscriptions
WHERE user_id = $1
  AND status IN ('active', 'grace')
  AND (expires_at IS NULL OR expires_at > now())
ORDER BY
  CASE status WHEN 'active' THEN 0 WHEN 'grace' THEN 1 ELSE 2 END,
  expires_at DESC NULLS LAST,
  created_at DESC
LIMIT 1;

-- name: FindLatestSubscriptionByUserID :one
SELECT id, user_id, tier, status, provider, provider_sub_id, original_transaction_id, linked_purchase_token, last_verified_at, started_at, expires_at, cancel_at_period_end, environment, created_at, updated_at
FROM subscriptions
WHERE user_id = $1
ORDER BY created_at DESC
LIMIT 1;

-- name: FindSubscriptionByProviderSubID :one
SELECT id, user_id, tier, status, provider, provider_sub_id, original_transaction_id, linked_purchase_token, last_verified_at, started_at, expires_at, cancel_at_period_end, environment, created_at, updated_at
FROM subscriptions
WHERE provider = $1
  AND provider_sub_id = $2
LIMIT 1;

-- name: FindSubscriptionByOriginalTransactionID :one
SELECT id, user_id, tier, status, provider, provider_sub_id, original_transaction_id, linked_purchase_token, last_verified_at, started_at, expires_at, cancel_at_period_end, environment, created_at, updated_at
FROM subscriptions
WHERE provider = $1
  AND original_transaction_id = $2
LIMIT 1;

-- name: InsertSubscription :one
INSERT INTO subscriptions (
    user_id,
    tier,
    status,
    provider,
    provider_sub_id,
    original_transaction_id,
    linked_purchase_token,
    last_verified_at,
    started_at,
    expires_at,
    cancel_at_period_end,
    environment
) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12)
RETURNING id, user_id, tier, status, provider, provider_sub_id, original_transaction_id, linked_purchase_token, last_verified_at, started_at, expires_at, cancel_at_period_end, environment, created_at, updated_at;

-- name: UpdateSubscriptionStatus :one
UPDATE subscriptions
SET status = $2,
    expires_at = $3,
    cancel_at_period_end = $4,
    updated_at = now()
WHERE id = $1
RETURNING id, user_id, tier, status, provider, provider_sub_id, original_transaction_id, linked_purchase_token, last_verified_at, started_at, expires_at, cancel_at_period_end, environment, created_at, updated_at;

-- name: UpsertSubscriptionByProviderSubID :one
INSERT INTO subscriptions (
    user_id,
    tier,
    status,
    provider,
    provider_sub_id,
    original_transaction_id,
    linked_purchase_token,
    last_verified_at,
    started_at,
    expires_at,
    cancel_at_period_end,
    environment
) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12)
ON CONFLICT (provider, provider_sub_id) DO UPDATE SET
    user_id = EXCLUDED.user_id,
    tier = EXCLUDED.tier,
    status = EXCLUDED.status,
    original_transaction_id = EXCLUDED.original_transaction_id,
    linked_purchase_token = EXCLUDED.linked_purchase_token,
    last_verified_at = EXCLUDED.last_verified_at,
    started_at = EXCLUDED.started_at,
    expires_at = EXCLUDED.expires_at,
    cancel_at_period_end = EXCLUDED.cancel_at_period_end,
    environment = EXCLUDED.environment,
    updated_at = now()
RETURNING id, user_id, tier, status, provider, provider_sub_id, original_transaction_id, linked_purchase_token, last_verified_at, started_at, expires_at, cancel_at_period_end, environment, created_at, updated_at;

-- name: InsertSubscriptionEvent :one
INSERT INTO subscription_events (event_id, provider, event_type, payload)
VALUES ($1, $2, $3, $4)
ON CONFLICT (event_id) DO NOTHING
RETURNING id, event_id, provider, event_type, payload, processed_at;

-- name: InsertIAPVerification :one
INSERT INTO iap_verifications (
    user_id,
    provider,
    provider_sub_id,
    transaction_id,
    environment,
    status,
    request_hash
) VALUES ($1, $2, $3, $4, $5, $6, $7)
ON CONFLICT (provider, transaction_id, environment) DO NOTHING
RETURNING id, user_id, provider, provider_sub_id, transaction_id, environment, status, request_hash, created_at;
