package entity

import (
	"time"

	"qurafy-services/pkg/entitlement"
)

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
	FeatureUnlimitedRecovery     = "unlimited_recovery"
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
	FeatureUnlimitedRecovery,
	FeatureGroupKhatamHost,
	FeatureWeeklyRecap,
	FeatureBackgroundAudio,
	FeatureShareCardStyles,
	FeatureProBadge,
	FeaturePriorityFeatureReview,
}

type Subscription struct {
	ID                string
	UserID            string
	Tier              Tier
	Status            Status
	Provider          Provider
	ProviderSubID     *string
	StartedAt         time.Time
	ExpiresAt         *time.Time
	CancelAtPeriodEnd bool
	Environment       string
	CreatedAt         time.Time
	UpdatedAt         time.Time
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

type SubscriptionEvent struct {
	ID          string
	EventID     string
	Provider    Provider
	EventType   string
	Payload     []byte
	ProcessedAt time.Time
}

type EntitlementsView struct {
	Tier              Tier       `json:"tier"`
	Status            Status     `json:"status"`
	ExpiresAt         *time.Time `json:"expiresAt"`
	CancelAtPeriodEnd bool       `json:"cancelAtPeriodEnd"`
	Features          []string   `json:"features"`
}
