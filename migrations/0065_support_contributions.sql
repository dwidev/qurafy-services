-- +goose Up
-- +goose StatementBegin
-- Dukungan Qurafy: one-time consumable purchases that grant a badge, never Pro.
-- They are deliberately not rows in subscriptions, so no entitlement path can
-- mistake a support payment for a subscription.
CREATE TABLE support_contributions (
    id               UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id          UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    provider         TEXT NOT NULL,
    provider_sub_id  TEXT NOT NULL,
    product_id       TEXT NOT NULL,
    state            TEXT NOT NULL DEFAULT 'verified' CHECK (state IN ('verified', 'consumed', 'refunded')),
    consume_attempts INTEGER NOT NULL DEFAULT 0 CHECK (consume_attempts >= 0),
    created_at       TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at       TIMESTAMPTZ NOT NULL DEFAULT now(),
    -- One store purchase is one contribution: the pair is the idempotency key.
    CONSTRAINT uq_support_contributions_provider_sub UNIQUE (provider, provider_sub_id)
);

CREATE INDEX idx_support_contributions_user
    ON support_contributions(user_id, created_at DESC);
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DROP INDEX IF EXISTS idx_support_contributions_user;
DROP TABLE IF EXISTS support_contributions;
-- +goose StatementEnd
