package iap

import (
	"context"
	"errors"
	"time"
)

// Errors returned by StoreClient.VerifyReceipt. They are sentinels so the
// usecase can map each to a distinct client error without inspecting strings.
var (
	// ErrReceiptInvalid means the store refused the receipt: it is forged,
	// already refunded, or belongs to a different app. The reader is not
	// entitled to anything, so the caller must not write Pro.
	ErrReceiptInvalid = errors.New("purchase receipt was rejected by the store")

	// ErrStoreUnavailable means the store could not be reached or the provider
	// is not configured. It is a transient/server condition, never the
	// reader's fault, so it must not be reported as a bad receipt.
	ErrStoreUnavailable = errors.New("purchase store is unavailable")
)

// ProductType tells the store client which Play API family reads this SKU. A
// subscription is renewed and has expiry; a one-time product is read from
// purchases.products and never expires.
type ProductType string

const (
	ProductTypeSubscription ProductType = "subscription"
	ProductTypeOneTime      ProductType = "one_time"
)

// ErrAlreadyConsumed means the store refused to consume a purchase because it
// was consumed before. For a consumable product that is the desired end state.
var ErrAlreadyConsumed = errors.New("purchase is already consumed")

// ReceiptQuery is what a client presents for verification. Exactly which field
// carries the proof depends on the store: Play uses PurchaseToken; the App
// Store uses either TransactionID (looked up server-side) or a JWS blob.
type ReceiptQuery struct {
	Provider      string
	ProductID     string
	PurchaseToken string
	TransactionID string
	ProductType   ProductType
}

// State is the store-neutral subscription state. It exists so the usecase can
// decide entitlement from the store's state rather than from the expiry alone:
// ON_HOLD and PAUSED are not entitled even with a future expiry, while CANCELED
// keeps access until the period ends.
type State string

const (
	StateActive   State = "active"
	StateGrace    State = "grace"
	StateOnHold   State = "on_hold"
	StatePaused   State = "paused"
	StateExpired  State = "expired"
	StateCanceled State = "canceled"
	StatePending  State = "pending"
)

// Receipt is the canonical, store-neutral result of a successful verification.
// It is what the subscription domain writes from, so it must not leak any
// store-specific shape.
type Receipt struct {
	Provider              string
	ProductID             string
	TransactionID         string
	OriginalTransactionID string
	// PurchaseToken is the newest store token (Play rotates it each renewal).
	// For the App Store it is empty.
	PurchaseToken string
	PurchasedAt   time.Time
	ExpiresAt     *time.Time
	Environment   string // "production" | "sandbox"
	AutoRenewing  bool
	// State is the store's subscription state. Empty for stores that do not
	// expose one; the usecase then falls back to the expiry.
	State State
	// LinkedPurchaseToken is the previous Play token when this purchase is an
	// upgrade/downgrade of an existing subscription.
	LinkedPurchaseToken string
	// AckPending reports that Play still needs an acknowledgement: the ack call
	// failed, but the purchase is real and must be recorded so the reader is
	// not charged for nothing. The next verify/RTDN retries it.
	AckPending bool
	// AccountID is the store-bound account identifier from the receipt:
	// Play's obfuscatedExternalAccountId or Apple's appAccountToken. Empty on
	// purchases made before the client started binding the account.
	AccountID string
	// OneTime marks a purchase that is bought once and never renews. It has no
	// expiry, so the entitlement is Pro without an end date.
	OneTime bool
	// TrialPeriod is true when the current billing period is an offer period
	// (a free trial or an introductory offer). Play sells the trial as an offer
	// on the base plan, so an offer on the current line means the reader has
	// not paid for this period yet.
	TrialPeriod bool
}

// StoreClient verifies a purchase against a real store. One implementation per
// provider; the usecase picks by ReceiptQuery.Provider.
type StoreClient interface {
	// VerifyReceipt verifies the purchase with the store and returns its
	// canonical state, or ErrReceiptInvalid / ErrStoreUnavailable.
	VerifyReceipt(ctx context.Context, query ReceiptQuery) (Receipt, error)
	// ConsumeProduct marks a consumable one-time product as used, so the reader
	// can buy it again. A failure is not fatal: the caller retries later.
	ConsumeProduct(ctx context.Context, query ReceiptQuery) error
}
