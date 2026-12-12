package entity

import (
	"errors"
	"time"

	"qurafy-services/pkg/entitlement"
)

// ErrSubscriptionOwnedByOther reports that a store identity already belongs to
// another reader. The upsert refuses to move a purchase between accounts.
var ErrSubscriptionOwnedByOther = errors.New("subscription belongs to another user")

type Tier = entitlement.Tier

const (
	TierFree = entitlement.TierFree
	TierPro  = entitlement.TierPro
)

type Status string

const (
	StatusActive   Status = "active"
	StatusGrace    Status = "grace"
	StatusExpired  Status = "expired"
	StatusRefunded Status = "refunded"
	StatusRevoked  Status = "revoked"
)

type Provider string

const (
	ProviderPlayStore       Provider = "play_store"
	ProviderAppStore        Provider = "app_store"
	ProviderStripe          Provider = "stripe"
	ProviderLifetimeFounder Provider = "lifetime_founder"
)

// Feature keys exposed to clients (docs/core/subscription-feature-spec.md §5).
const (
	FeatureAnalyticsHistory      = "analytics_history"
	FeatureArchiveExport         = "archive_export"
	FeatureArchiveShare          = "archive_share"
	FeatureReminderWeekend       = "reminder_weekend"
	FeatureReminderBehind        = "reminder_behind"
	FeatureReminderCustomSend    = "reminder_custom_send_hour"
	FeatureUnlimitedPause        = "unlimited_pause"
	FeatureGroupKhatamHost       = "group_khatam_host"
	FeatureWeeklyRecap           = "weekly_recap"
	FeatureBackgroundAudio       = "background_audio"
	FeatureShareCardStyles       = "share_card_styles"
	FeatureProBadge              = "pro_badge"
	FeaturePriorityFeatureReview = "priority_feature_review"
)

var ProFeatures = []string{
	FeatureAnalyticsHistory,
	FeatureArchiveExport,
	FeatureArchiveShare,
	FeatureReminderWeekend,
	FeatureReminderBehind,
	FeatureReminderCustomSend,
	FeatureUnlimitedPause,
	FeatureGroupKhatamHost,
	FeatureWeeklyRecap,
	FeatureBackgroundAudio,
	FeatureShareCardStyles,
	FeatureProBadge,
	FeaturePriorityFeatureReview,
}

type Subscription struct {
	ID                    string
	UserID                string
	Tier                  Tier
	Status                Status
	Provider              Provider
	ProviderSubID         *string
	OriginalTransactionID *string
	LinkedPurchaseToken   *string
	LastVerifiedAt        *time.Time
	StartedAt             time.Time
	ExpiresAt             *time.Time
	CancelAtPeriodEnd     bool
	Environment           string
	// ProductID is the store SKU the subscription was bought as. It is empty
	// for rows written before the column existed.
	ProductID string
	// TrialStartedAt is set once, when a free trial period was first seen. It is
	// sticky: a later paid period never clears it.
	TrialStartedAt *time.Time
	CreatedAt      time.Time
	UpdatedAt      time.Time
}

func (s Subscription) IsActive(now time.Time) bool {
	if s.Tier != TierPro {
		return false
	}
	if s.Status != StatusActive && s.Status != StatusGrace {
		return false
	}
	if s.ExpiresAt != nil && !s.ExpiresAt.After(now) {
		return false
	}
	return true
}

// SubscriptionEvent is one processed store notification. It is also the source
// of the reader's billing timeline, which is why the user and the state at that
// moment are stored on the row: the raw payload is never served to a client.
type SubscriptionEvent struct {
	ID          string
	EventID     string
	Provider    Provider
	EventType   string
	Payload     []byte
	UserID      string
	ProductID   string
	Status      Status
	ExpiresAt   *time.Time
	Environment string
	ProcessedAt time.Time
}

// SubscriptionHistoryEntry is one row of the billing timeline. It carries no
// money and no store payload: only what happened, when, and the state it left.
type SubscriptionHistoryEntry struct {
	Type              string     `json:"type"`
	ProductID         string     `json:"productId,omitempty"`
	OccurredAt        time.Time  `json:"occurredAt"`
	Status            Status     `json:"status"`
	ExpiresAt         *time.Time `json:"expiresAt"`
	Environment       string     `json:"environment,omitempty"`
	CancelAtPeriodEnd bool       `json:"cancelAtPeriodEnd"`
}

// SubscriptionHistory is the wire shape of the timeline. Entries is always a
// list so a reader with no history still gets a renderable response.
type SubscriptionHistory struct {
	Entries []SubscriptionHistoryEntry `json:"entries"`
}

// VerificationStatus is the outcome recorded for one client receipt check.
type VerificationStatus string

const (
	VerificationVerified VerificationStatus = "verified"
	VerificationRejected VerificationStatus = "rejected"
	VerificationReplayed VerificationStatus = "replayed"
)

// IAPVerification is the audit row for a client-initiated verification. Its
// uniqueness key (provider, transaction, environment) is what makes a repeated
// verify idempotent.
type IAPVerification struct {
	ID            string
	UserID        string
	Provider      Provider
	ProviderSubID *string
	TransactionID string
	Environment   string
	Status        VerificationStatus
	RequestHash   string
	CreatedAt     time.Time
}

// PauseLimits carries the pause-and-resume ceilings of the reader's tier, so a
// client can shape its UI (disable buttons, bound a date picker) and phrase a
// rejection without keeping its own copy of the numbers. A zero value means the
// capability is unmetered, which is why Pro reports zeros across the board.
//
// These mirror pkg/entitlement.Limits, which is the source of truth the server
// enforces. They travel in the entitlement snapshot rather than the plan
// catalogue because they depend on the reader's actual tier, not on the plan.
type PauseLimits struct {
	MaxDaysPerPause    int `json:"maxDaysPerPause"`
	MaxPausesPerPlan   int `json:"maxPausesPerPlan"`
	MaxTotalShiftDays  int `json:"maxTotalShiftDays"`
	MaxRemindersPerDay int `json:"maxRemindersPerDay"`
}

type EntitlementsView struct {
	Tier              Tier        `json:"tier"`
	Status            Status      `json:"status"`
	ExpiresAt         *time.Time  `json:"expiresAt"`
	CancelAtPeriodEnd bool        `json:"cancelAtPeriodEnd"`
	Features          []string    `json:"features"`
	Limits            PauseLimits `json:"limits"`
	// NewlyUnlocked carries special badge codes the app has not acknowledged
	// yet, from the same pending set on both the entitlements read and verify.
	// Acknowledging them clears it.
	NewlyUnlocked []string `json:"newlyUnlocked,omitempty"`
	// TrialEligible is false once the reader has ever started a free trial, so
	// the app can keep the paywall button neutral for them. A missing field
	// means the same as true for older clients.
	TrialEligible bool `json:"trialEligible"`
	// HasPurchases is true when the reader has any subscription row or receipt
	// check, whatever its status. The app calls restore only when it is true.
	HasPurchases bool `json:"hasPurchases"`
}
