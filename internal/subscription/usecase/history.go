package usecase

import (
	"context"
	"strings"

	"qurafy-services/internal/subscription/entity"
	"qurafy-services/pkg/apperror"
)

const (
	defaultSubscriptionHistoryLimit = 20
	maxSubscriptionHistoryLimit     = 50
)

// SubscriptionHistory returns the reader's billing timeline, newest first: the
// current subscription followed by the store events that led to it. It carries
// no money and no store payload, because a history screen needs the sequence of
// states, not the receipt.
//
// limit is the number of entries and is clamped to [1, 50]; a non-positive limit
// means the client did not ask, so the default applies.
func (s *Service) SubscriptionHistory(ctx context.Context, userID string, limit int) (entity.SubscriptionHistory, error) {
	if strings.TrimSpace(userID) == "" {
		return entity.SubscriptionHistory{}, apperror.ErrUnauthorized
	}

	if limit <= 0 {
		limit = defaultSubscriptionHistoryLimit
	}
	if limit > maxSubscriptionHistoryLimit {
		limit = maxSubscriptionHistoryLimit
	}

	entries := make([]entity.SubscriptionHistoryEntry, 0, limit)

	// The current row is included even for a reader with no events yet, so a
	// fresh purchase never shows an empty history.
	current, found, err := s.subscriptions.FindLatestByUserID(ctx, userID)
	if err != nil {
		return entity.SubscriptionHistory{}, err
	}
	if found {
		entries = append(entries, currentEntry(current))
	}

	events, err := s.subscriptions.ListEventsByUserID(ctx, userID, limit)
	if err != nil {
		return entity.SubscriptionHistory{}, err
	}

	for _, event := range events {
		entries = append(entries, historyEntry(event))
	}

	if len(entries) > limit {
		entries = entries[:limit]
	}

	return entity.SubscriptionHistory{Entries: entries}, nil
}

// currentEntry is the subscription that applies right now, shown first so the
// app can render the active plan without scanning the events.
func currentEntry(subscription entity.Subscription) entity.SubscriptionHistoryEntry {
	return entity.SubscriptionHistoryEntry{
		Type:              "current",
		ProductID:         subscription.ProductID,
		OccurredAt:        subscription.StartedAt,
		Status:            subscription.Status,
		ExpiresAt:         subscription.ExpiresAt,
		Environment:       subscription.Environment,
		CancelAtPeriodEnd: subscription.CancelAtPeriodEnd,
	}
}

func historyEntry(event entity.SubscriptionEvent) entity.SubscriptionHistoryEntry {
	eventType := event.EventType
	if eventType == "refund" {
		eventType = string(entity.StatusRefunded)
	}

	status := event.Status
	if status == "" {
		status = historyStatus(event.EventType)
	}

	return entity.SubscriptionHistoryEntry{
		Type:        eventType,
		ProductID:   event.ProductID,
		OccurredAt:  event.ProcessedAt,
		Status:      status,
		ExpiresAt:   event.ExpiresAt,
		Environment: event.Environment,
	}
}

// historyStatus fills in rows written before the event stored its own state.
// New rows always carry the real status; this is only for backfilled history.
func historyStatus(eventType string) entity.Status {
	switch eventType {
	case "grace":
		return entity.StatusGrace
	case "expired":
		return entity.StatusExpired
	case "refund", "refunded":
		return entity.StatusRefunded
	case "revoked":
		return entity.StatusRevoked
	default:
		// purchase, renewal, and a cancellation that still grants access until
		// the paid period ends.
		return entity.StatusActive
	}
}
