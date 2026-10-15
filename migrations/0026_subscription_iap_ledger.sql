-- +goose Up
-- +goose StatementBegin
-- IAP ledger: the columns that let a real store verification land on one row
-- and let a webhook find the reader without trusting the payload.
--
-- original_transaction_id is the stable identity of a subscription at the
-- store: Apple's originalTransactionId never changes across renewals, and for
-- Play it holds the subscription's founding purchase token. Play issues a new
-- purchaseToken on every renewal, so linked_purchase_token keeps the newest one
-- while original_transaction_id stays put.
ALTER TABLE subscriptions
    ADD COLUMN IF NOT EXISTS original_transaction_id TEXT NULL;

ALTER TABLE subscriptions
    ADD COLUMN IF NOT EXISTS linked_purchase_token TEXT NULL;

ALTER TABLE subscriptions
    ADD COLUMN IF NOT EXISTS last_verified_at TIMESTAMPTZ NULL;

-- One store subscription is one row. The partial index ignores manual grants and
-- legacy rows, which carry no original transaction id.
CREATE UNIQUE INDEX IF NOT EXISTS idx_subscriptions_original_transaction
    ON subscriptions (provider, original_transaction_id)
    WHERE original_transaction_id IS NOT NULL;
-- +goose StatementEnd

-- +goose StatementBegin
-- iap_verifications records every client-initiated receipt check, both for audit
-- and as the idempotency key: a repeated verify for the same transaction is
-- absorbed rather than treated as a second purchase. SEC-WHK-1's fix relies on
-- this table plus the subscriptions row to map a store transaction to a reader
-- without reading userId out of an untrusted payload.
CREATE TABLE IF NOT EXISTS iap_verifications (
    id            UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id       UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    provider      TEXT NOT NULL,
    provider_sub_id TEXT NULL,
    transaction_id  TEXT NOT NULL,
    environment   TEXT NOT NULL DEFAULT 'production',
    status        TEXT NOT NULL CHECK (status IN ('verified', 'rejected', 'replayed')),
    request_hash  TEXT NOT NULL,
    created_at    TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE UNIQUE INDEX IF NOT EXISTS idx_iap_verifications_transaction
    ON iap_verifications (provider, transaction_id, environment);

CREATE INDEX IF NOT EXISTS idx_iap_verifications_user
    ON iap_verifications (user_id, created_at DESC);
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DROP INDEX IF EXISTS idx_iap_verifications_user;
DROP INDEX IF EXISTS idx_iap_verifications_transaction;
DROP TABLE IF EXISTS iap_verifications;
-- +goose StatementEnd

-- +goose StatementBegin
DROP INDEX IF EXISTS idx_subscriptions_original_transaction;
ALTER TABLE subscriptions DROP COLUMN IF EXISTS last_verified_at;
ALTER TABLE subscriptions DROP COLUMN IF EXISTS linked_purchase_token;
ALTER TABLE subscriptions DROP COLUMN IF EXISTS original_transaction_id;
-- +goose StatementEnd
