-- +goose Up
-- +goose StatementBegin
CREATE TABLE subscriptions (
    id                   UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id              UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    tier                 TEXT NOT NULL CHECK (tier IN ('free', 'pro')),
    status               TEXT NOT NULL CHECK (status IN ('active', 'grace', 'expired', 'refunded', 'revoked')),
    provider             TEXT NOT NULL,
    provider_sub_id      TEXT,
    started_at           TIMESTAMPTZ NOT NULL,
    expires_at           TIMESTAMPTZ,
    cancel_at_period_end BOOLEAN NOT NULL DEFAULT false,
    environment          TEXT NOT NULL DEFAULT 'production',
    created_at           TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at           TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX idx_subscriptions_user_lookup ON subscriptions(user_id, status, expires_at);

-- A provider subscription id uniquely identifies one subscription at its store,
-- so a replayed webhook lands on the same row rather than creating a duplicate.
CREATE UNIQUE INDEX idx_subscriptions_provider_sub
    ON subscriptions(provider, provider_sub_id);

CREATE TABLE subscription_events (
    id           UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    event_id     TEXT NOT NULL UNIQUE,
    provider     TEXT NOT NULL,
    event_type   TEXT NOT NULL,
    payload      JSONB NOT NULL,
    processed_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX idx_subscription_events_provider ON subscription_events(provider, processed_at);
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DROP TABLE IF EXISTS subscription_events;
DROP TABLE IF EXISTS subscriptions;
-- +goose StatementEnd
