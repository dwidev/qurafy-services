-- name: FindActiveSubscriptionByUserID :one
SELECT id, user_id, tier, status, provider, provider_sub_id, original_transaction_id, linked_purchase_token, last_verified_at, started_at, expires_at, cancel_at_period_end, environment, product_id, trial_started_at, created_at, updated_at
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
SELECT id, user_id, tier, status, provider, provider_sub_id, original_transaction_id, linked_purchase_token, last_verified_at, started_at, expires_at, cancel_at_period_end, environment, product_id, trial_started_at, created_at, updated_at
FROM subscriptions
WHERE user_id = $1
ORDER BY created_at DESC
LIMIT 1;

-- name: FindSubscriptionByProviderSubID :one
SELECT id, user_id, tier, status, provider, provider_sub_id, original_transaction_id, linked_purchase_token, last_verified_at, started_at, expires_at, cancel_at_period_end, environment, product_id, trial_started_at, created_at, updated_at
FROM subscriptions
WHERE provider = $1
  AND provider_sub_id = $2
LIMIT 1;

-- name: FindSubscriptionByOriginalTransactionID :one
SELECT id, user_id, tier, status, provider, provider_sub_id, original_transaction_id, linked_purchase_token, last_verified_at, started_at, expires_at, cancel_at_period_end, environment, product_id, trial_started_at, created_at, updated_at
FROM subscriptions
WHERE provider = $1
  AND original_transaction_id = $2
LIMIT 1;

-- name: HasSubscriptionTrialStarted :one
SELECT EXISTS (
    SELECT 1
    FROM subscriptions
    WHERE user_id = $1
      AND trial_started_at IS NOT NULL
);

-- name: HasUserPurchases :one
-- EXISTS lets each half use its own user_id index; COUNT would scan every row.
SELECT EXISTS (
    SELECT 1 FROM subscriptions s WHERE s.user_id = $1
) OR EXISTS (
    SELECT 1 FROM iap_verifications v WHERE v.user_id = $1
);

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
    environment,
    product_id,
    trial_started_at
) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14)
RETURNING id, user_id, tier, status, provider, provider_sub_id, original_transaction_id, linked_purchase_token, last_verified_at, started_at, expires_at, cancel_at_period_end, environment, product_id, trial_started_at, created_at, updated_at;

-- name: UpdateSubscriptionStatus :one
UPDATE subscriptions
SET status = $2,
    expires_at = $3,
    cancel_at_period_end = $4,
    updated_at = now()
WHERE id = $1
RETURNING id, user_id, tier, status, provider, provider_sub_id, original_transaction_id, linked_purchase_token, last_verified_at, started_at, expires_at, cancel_at_period_end, environment, product_id, trial_started_at, created_at, updated_at;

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
    environment,
    product_id,
    trial_started_at
) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14)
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
    product_id = EXCLUDED.product_id,
    -- Sticky: once a trial was seen, a later paid period cannot clear it.
    trial_started_at = COALESCE(subscriptions.trial_started_at, EXCLUDED.trial_started_at),
    updated_at = now()
    -- A store identity belongs to the reader who bought it. A conflicting
    -- upsert from another account updates nothing and returns no row.
    WHERE subscriptions.user_id = EXCLUDED.user_id
RETURNING id, user_id, tier, status, provider, provider_sub_id, original_transaction_id, linked_purchase_token, last_verified_at, started_at, expires_at, cancel_at_period_end, environment, product_id, trial_started_at, created_at, updated_at;

-- name: ClaimPurchaseEventUser :exec
UPDATE subscription_events
SET user_id = sqlc.arg(user_id)
WHERE event_id = sqlc.arg(event_id)
  AND event_type = 'purchase'
  AND user_id IS NULL;

-- name: InsertSubscriptionEvent :one
INSERT INTO subscription_events (event_id, provider, event_type, payload, user_id, product_id)
VALUES ($1, $2, $3, $4, $5, $6)
ON CONFLICT (event_id) DO NOTHING
RETURNING id, event_id, provider, event_type, payload, user_id, product_id, status, expires_at, environment, processed_at;

-- name: SetSubscriptionEventState :exec
UPDATE subscription_events
SET status = $2,
    expires_at = $3,
    environment = $4
WHERE event_id = $1;

-- name: ListSubscriptionEventsByUserID :many
SELECT event_id, provider, event_type, product_id, status, expires_at, environment, processed_at
FROM subscription_events
WHERE user_id = $1
  -- test/price_change/paused and the no-op refund-review/unknown events do not
  -- change entitlement; they are audit noise here.
  AND event_type NOT IN ('test', 'price_change', 'paused', 'refund_review_pending', 'unknown')
ORDER BY processed_at DESC, id DESC
LIMIT sqlc.arg(row_limit)::bigint;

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
