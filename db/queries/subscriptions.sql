-- name: FindActiveSubscriptionByUserID :one
SELECT id, user_id, tier, status, provider, provider_sub_id, started_at, expires_at, cancel_at_period_end, environment, created_at, updated_at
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
SELECT id, user_id, tier, status, provider, provider_sub_id, started_at, expires_at, cancel_at_period_end, environment, created_at, updated_at
FROM subscriptions
WHERE user_id = $1
ORDER BY created_at DESC
LIMIT 1;

-- name: InsertSubscription :one
INSERT INTO subscriptions (
    user_id,
    tier,
    status,
    provider,
    provider_sub_id,
    started_at,
    expires_at,
    cancel_at_period_end,
    environment
) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
RETURNING id, user_id, tier, status, provider, provider_sub_id, started_at, expires_at, cancel_at_period_end, environment, created_at, updated_at;

-- name: UpdateSubscriptionStatus :one
UPDATE subscriptions
SET status = $2,
    expires_at = $3,
    cancel_at_period_end = $4,
    updated_at = now()
WHERE id = $1
RETURNING id, user_id, tier, status, provider, provider_sub_id, started_at, expires_at, cancel_at_period_end, environment, created_at, updated_at;

-- name: UpsertSubscriptionByProviderSubID :one
INSERT INTO subscriptions (
    user_id,
    tier,
    status,
    provider,
    provider_sub_id,
    started_at,
    expires_at,
    cancel_at_period_end,
    environment
) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
ON CONFLICT (provider, provider_sub_id) DO UPDATE SET
    tier = EXCLUDED.tier,
    status = EXCLUDED.status,
    provider = EXCLUDED.provider,
    started_at = EXCLUDED.started_at,
    expires_at = EXCLUDED.expires_at,
    cancel_at_period_end = EXCLUDED.cancel_at_period_end,
    environment = EXCLUDED.environment,
    updated_at = now()
RETURNING id, user_id, tier, status, provider, provider_sub_id, started_at, expires_at, cancel_at_period_end, environment, created_at, updated_at;

-- name: InsertSubscriptionEvent :one
INSERT INTO subscription_events (event_id, provider, event_type, payload)
VALUES ($1, $2, $3, $4)
ON CONFLICT (event_id) DO NOTHING
RETURNING id, event_id, provider, event_type, payload, processed_at;
