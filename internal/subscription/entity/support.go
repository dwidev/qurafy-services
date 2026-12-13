package entity

import (
	"errors"
	"time"
)

// ErrSupportOwnedByOther reports that a store purchase already belongs to
// another reader. The upsert refuses to move it between accounts.
var ErrSupportOwnedByOther = errors.New("support contribution belongs to another user")

// SupportState is the lifecycle of a Dukungan Qurafy purchase.
type SupportState string

const (
	// SupportVerified means the purchase was recorded and still needs consuming
	// at the store, so the reader can buy the same SKU again.
	SupportVerified SupportState = "verified"
	// SupportConsumed means the store accepted the consume call.
	SupportConsumed SupportState = "consumed"
	// SupportRefunded means Play voided the purchase. If it was the reader's last
	// contribution that was not refunded, the supporter badge is revoked; a later
	// valid support awards it again.
	SupportRefunded SupportState = "refunded"
)

// SupportContribution is one Dukungan Qurafy purchase. It is deliberately not a
// Subscription: support never changes the reader's tier.
type SupportContribution struct {
	ID              string
	UserID          string
	Provider        Provider
	ProviderSubID   string
	ProductID       string
	State           SupportState
	ConsumeAttempts int
	CreatedAt       time.Time
	UpdatedAt       time.Time
}
