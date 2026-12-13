-- name: UpsertSupportContribution :one
-- A store purchase is recorded once. The conditional update refuses to move a
-- contribution between readers and leaves a refunded row refunded.
INSERT INTO support_contributions (user_id, provider, provider_sub_id, product_id, state)
VALUES ($1, $2, $3, $4, 'verified')
ON CONFLICT (provider, provider_sub_id) DO UPDATE SET
    updated_at = now()
    WHERE support_contributions.user_id = EXCLUDED.user_id
RETURNING id, user_id, provider, provider_sub_id, product_id, state, consume_attempts, created_at, updated_at;

-- name: FindSupportContribution :one
SELECT id, user_id, provider, provider_sub_id, product_id, state, consume_attempts, created_at, updated_at
FROM support_contributions
WHERE provider = $1
  AND provider_sub_id = $2;

-- name: MarkSupportContributionConsumed :exec
UPDATE support_contributions
SET state = 'consumed',
    consume_attempts = consume_attempts + 1,
    updated_at = now()
WHERE provider = $1
  AND provider_sub_id = $2
  AND state = 'verified';

-- name: RecordSupportConsumeAttempt :one
UPDATE support_contributions
SET consume_attempts = consume_attempts + 1,
    updated_at = now()
WHERE provider = $1
  AND provider_sub_id = $2
  AND state = 'verified'
RETURNING consume_attempts;

-- name: MarkSupportContributionRefunded :exec
-- The badge is revoked once the reader has no contribution left that was not
-- refunded; while any other contribution remains, it stays. A later valid
-- support awards it again.
UPDATE support_contributions
SET state = 'refunded',
    updated_at = now()
WHERE provider = $1
  AND provider_sub_id = $2;

-- name: CountActiveSupportContributions :one
-- A contribution stops counting once it is refunded; the badge is only kept
-- for readers who still have at least one that was not refunded.
SELECT COUNT(*)
FROM support_contributions
WHERE user_id = $1
  AND state <> 'refunded';
