package iap

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
)

// NormalizedNotification is the provider-neutral shape the service consumes.
// Every store adapter folds its raw payload into this before it reaches
// ProcessWebhookEvent, so the service never learns Play or Apple wire shapes.
type NormalizedNotification struct {
	EventID   string
	EventType string
	Payload   []byte
}

// NormalizePlayRTDN turns a Pub/Sub push envelope into a NormalizedNotification.
// The envelope wraps the real message as a base64 blob in message.data; that
// blob is a DeveloperNotification carrying a subscriptionNotification, a
// voidedPurchaseNotification, or a testNotification.
func NormalizePlayRTDN(body []byte) (NormalizedNotification, error) {
	var envelope struct {
		Message struct {
			MessageID string `json:"messageId"`
			Data      string `json:"data"`
		} `json:"message"`
	}
	if err := json.Unmarshal(body, &envelope); err != nil {
		return NormalizedNotification{}, fmt.Errorf("decode pubsub envelope: %w", err)
	}

	if strings.TrimSpace(envelope.Message.Data) == "" {
		return NormalizedNotification{}, fmt.Errorf("pubsub message has no data")
	}

	raw, err := base64.StdEncoding.DecodeString(envelope.Message.Data)
	if err != nil {
		return NormalizedNotification{}, fmt.Errorf("decode pubsub data: %w", err)
	}

	var notification struct {
		PackageName              string `json:"packageName"`
		EventTimeMillis          string `json:"eventTimeMillis"`
		SubscriptionNotification *struct {
			Version          string `json:"version"`
			NotificationType int    `json:"notificationType"`
			PurchaseToken    string `json:"purchaseToken"`
			SubscriptionID   string `json:"subscriptionId"`
		} `json:"subscriptionNotification"`
		TestNotification *struct {
			Version string `json:"version"`
		} `json:"testNotification"`
		// A refund or chargeback arrives as voidedPurchaseNotification, not as
		// a subscriptionNotification. Without this the event normalises to an
		// empty event id and the webhook rejects it, leaving Pro access on a
		// purchase Play has already taken back.
		VoidedPurchase *struct {
			PurchaseToken string `json:"purchaseToken"`
			OrderID       string `json:"orderId"`
			ProductType   int    `json:"productType"`
			RefundType    int    `json:"refundType"`
		} `json:"voidedPurchaseNotification"`
		// A one-time product has its own notification shape: it is never a
		// subscriptionNotification, so without this branch every purchase and
		// cancellation would 400 and Pub/Sub would retry forever.
		OneTimeProduct *struct {
			Version          string `json:"version"`
			NotificationType int    `json:"notificationType"`
			PurchaseToken    string `json:"purchaseToken"`
			SKU              string `json:"sku"`
		} `json:"oneTimeProductNotification"`
		// A refund under review carries no entitlement change of its own; the
		// final void arrives later. Recorded so Pub/Sub stops retrying.
		PendingRefundReview *struct {
			OrderID            string          `json:"orderId"`
			PendingRefundToken string          `json:"pendingRefundToken"`
			RefundReason       json.RawMessage `json:"refundReason"`
		} `json:"pendingRefundReviewNotification"`
	}
	if err := json.Unmarshal(raw, &notification); err != nil {
		return NormalizedNotification{}, fmt.Errorf("decode developer notification: %w", err)
	}

	if notification.VoidedPurchase != nil {
		voided := notification.VoidedPurchase

		payload, err := json.Marshal(map[string]string{
			"purchaseToken": voided.PurchaseToken,
			"providerSubId": voided.PurchaseToken,
			"orderId":       voided.OrderID,
			"productType":   strconv.Itoa(voided.ProductType),
			"refundType":    fmt.Sprintf("%d", voided.RefundType),
			"packageName":   notification.PackageName,
		})
		if err != nil {
			return NormalizedNotification{}, err
		}

		return NormalizedNotification{
			EventID: firstNonEmpty(
				envelope.Message.MessageID,
				voided.OrderID,
				notification.EventTimeMillis,
			),
			// Play voids on both full refunds and chargebacks; either way the
			// entitlement ends now, which is what "refunded" records.
			EventType: "refunded",
			Payload:   payload,
		}, nil
	}

	if notification.TestNotification != nil {
		// A test notification carries no entitlement change; treat it as a
		// no-op event so the endpoint answers 200 and Pub/Sub stops retrying.
		return NormalizedNotification{
			EventID:   firstNonEmpty(envelope.Message.MessageID, notification.EventTimeMillis, "play-test"),
			EventType: "test",
			Payload:   raw,
		}, nil
	}

	if notification.OneTimeProduct != nil {
		oneTime := notification.OneTimeProduct

		payload, err := json.Marshal(map[string]string{
			"purchaseToken":    oneTime.PurchaseToken,
			"providerSubId":    oneTime.PurchaseToken,
			"productId":        oneTime.SKU,
			"productType":      "2",
			"notificationType": fmt.Sprintf("%d", oneTime.NotificationType),
			"packageName":      notification.PackageName,
		})
		if err != nil {
			return NormalizedNotification{}, err
		}

		// 1 is purchased, 2 is canceled; a canceled one-time purchase is money
		// given back, which the ledger records as refunded.
		eventType := "purchase"
		if oneTime.NotificationType == 2 {
			eventType = "refunded"
		}

		return NormalizedNotification{
			EventID: firstNonEmpty(
				envelope.Message.MessageID,
				fmt.Sprintf("%s-%d-%s", notification.PackageName, oneTime.NotificationType, notification.EventTimeMillis),
			),
			EventType: eventType,
			Payload:   payload,
		}, nil
	}

	if notification.PendingRefundReview != nil {
		review := notification.PendingRefundReview

		payload, err := json.Marshal(map[string]any{
			"orderId":            review.OrderID,
			"pendingRefundToken": review.PendingRefundToken,
			"refundReason":       review.RefundReason,
			"packageName":        notification.PackageName,
		})
		if err != nil {
			return NormalizedNotification{}, err
		}

		return NormalizedNotification{
			EventID: firstNonEmpty(
				envelope.Message.MessageID,
				fmt.Sprintf("%s-%s", notification.PackageName, notification.EventTimeMillis),
			),
			EventType: "refund_review_pending",
			Payload:   payload,
		}, nil
	}

	if notification.SubscriptionNotification == nil {
		// A shape we do not know yet is not a bad request: Pub/Sub would retry a
		// 4xx forever. Record it as an unknown no-op instead.
		return NormalizedNotification{
			EventID: firstNonEmpty(
				envelope.Message.MessageID,
				fmt.Sprintf("%s-%s", notification.PackageName, notification.EventTimeMillis),
			),
			EventType: "unknown",
			Payload:   raw,
		}, nil
	}

	sub := notification.SubscriptionNotification

	// The purchase token identifies the subscription; the event time makes the
	// idempotency key unique per notification even when Pub/Sub reuses nothing.
	eventID := firstNonEmpty(
		envelope.Message.MessageID,
		fmt.Sprintf("%s-%d-%s", notification.PackageName, sub.NotificationType, notification.EventTimeMillis),
	)

	payload, err := json.Marshal(map[string]string{
		"purchaseToken":    sub.PurchaseToken,
		"providerSubId":    sub.PurchaseToken,
		"productId":        sub.SubscriptionID,
		"notificationType": fmt.Sprintf("%d", sub.NotificationType),
		"packageName":      notification.PackageName,
	})
	if err != nil {
		return NormalizedNotification{}, err
	}

	return NormalizedNotification{
		EventID:   eventID,
		EventType: playNotificationEventType(sub.NotificationType),
		Payload:   payload,
	}, nil
}

// playPackageName reads the packageName out of a Pub/Sub push envelope. The
// verifier binds the notification to this deployment's package, so it needs the
// value before the envelope is normalised into a service payload. A body that
// cannot be decoded yields an error rather than an empty match.
func playPackageName(body []byte) (string, error) {
	var envelope struct {
		Message struct {
			Data string `json:"data"`
		} `json:"message"`
	}
	if err := json.Unmarshal(body, &envelope); err != nil {
		return "", fmt.Errorf("decode pubsub envelope: %w", err)
	}

	if strings.TrimSpace(envelope.Message.Data) == "" {
		return "", fmt.Errorf("pubsub message has no data")
	}

	raw, err := base64.StdEncoding.DecodeString(envelope.Message.Data)
	if err != nil {
		return "", fmt.Errorf("decode pubsub data: %w", err)
	}

	var notification struct {
		PackageName string `json:"packageName"`
	}
	if err := json.Unmarshal(raw, &notification); err != nil {
		return "", fmt.Errorf("decode developer notification: %w", err)
	}

	return strings.TrimSpace(notification.PackageName), nil
}

// playNotificationEventType maps the Play RTDN notification type codes onto the
// service's event vocabulary. Codes come from the Play Developer docs.
func playNotificationEventType(code int) string {
	switch code {
	case 1: // SUBSCRIPTION_RECOVERED
		return "renewal"
	case 2: // SUBSCRIPTION_RENEWED
		return "renewal"
	case 3: // SUBSCRIPTION_CANCELED
		return "cancelled"
	case 4: // SUBSCRIPTION_PURCHASED
		return "purchase"
	case 5: // SUBSCRIPTION_ON_HOLD
		return "grace"
	case 6: // SUBSCRIPTION_IN_GRACE_PERIOD
		return "grace"
	case 7: // SUBSCRIPTION_RESTARTED
		return "renewal"
	case 8: // SUBSCRIPTION_PRICE_CHANGE_CONFIRMED
		return "price_change"
	case 9: // SUBSCRIPTION_DEFERRED
		return "renewal"
	case 10: // SUBSCRIPTION_PAUSED
		return "paused"
	case 11: // SUBSCRIPTION_PAUSE_SCHEDULE_CHANGED
		return "paused"
	case 12: // SUBSCRIPTION_REVOKED
		return "revoked"
	case 13: // SUBSCRIPTION_EXPIRED
		return "expired"
	case 20: // SUBSCRIPTION_PENDING_PURCHASE_CANCELED
		return "cancelled"
	default:
		// A code Play adds later has no known meaning here; the service records
		// it as a no-op so the notification is not retried forever.
		return "unknown"
	}
}

// NormalizeAppleV2 turns an App Store Server Notification V2 into a
// NormalizedNotification. The body's signedPayload is verified separately by
// the verifier; here it is decoded to read the notification type and the
// transaction it concerns.
func NormalizeAppleV2(body []byte) (NormalizedNotification, error) {
	var envelope struct {
		SignedPayload string `json:"signedPayload"`
	}
	if err := json.Unmarshal(body, &envelope); err != nil {
		return NormalizedNotification{}, fmt.Errorf("decode apple notification: %w", err)
	}
	if strings.TrimSpace(envelope.SignedPayload) == "" {
		return NormalizedNotification{}, fmt.Errorf("apple notification has no signedPayload")
	}

	outer, err := decodeJWSPayload(envelope.SignedPayload)
	if err != nil {
		return NormalizedNotification{}, err
	}

	var notification struct {
		NotificationType string `json:"notificationType"`
		Subtype          string `json:"subtype"`
		NotificationUUID string `json:"notificationUUID"`
		Data             struct {
			SignedTransactionInfo string `json:"signedTransactionInfo"`
			SignedRenewalInfo     string `json:"signedRenewalInfo"`
			BundleID              string `json:"bundleId"`
			Environment           string `json:"environment"`
		} `json:"data"`
	}
	if err := json.Unmarshal(outer, &notification); err != nil {
		return NormalizedNotification{}, fmt.Errorf("decode apple notification payload: %w", err)
	}

	var transaction struct {
		TransactionID         string `json:"transactionId"`
		OriginalTransactionID string `json:"originalTransactionId"`
		ProductID             string `json:"productId"`
		ExpiresDate           int64  `json:"expiresDate"`
	}
	if strings.TrimSpace(notification.Data.SignedTransactionInfo) != "" {
		inner, err := decodeJWSPayload(notification.Data.SignedTransactionInfo)
		if err != nil {
			return NormalizedNotification{}, err
		}
		if err := json.Unmarshal(inner, &transaction); err != nil {
			return NormalizedNotification{}, fmt.Errorf("decode apple transaction info: %w", err)
		}
	}

	payload, err := json.Marshal(map[string]any{
		"providerSubId":         firstNonEmpty(transaction.TransactionID, transaction.OriginalTransactionID),
		"originalTransactionId": transaction.OriginalTransactionID,
		"productId":             transaction.ProductID,
		"subtype":               notification.Subtype,
		"environment":           notification.Data.Environment,
		"expiresDate":           transaction.ExpiresDate,
	})
	if err != nil {
		return NormalizedNotification{}, err
	}

	return NormalizedNotification{
		EventID:   firstNonEmpty(notification.NotificationUUID, transaction.TransactionID),
		EventType: appleNotificationEventType(notification.NotificationType),
		Payload:   payload,
	}, nil
}

// appleNotificationEventType maps App Store notification types onto the
// service's event vocabulary.
func appleNotificationEventType(notificationType string) string {
	switch strings.ToUpper(strings.TrimSpace(notificationType)) {
	case "SUBSCRIBED", "DID_RENEW", "DID_CHANGE_RENEWAL_STATUS", "RENEWAL_EXTENDED":
		return "renewal"
	case "DID_FAIL_TO_RENEW", "GRACE_PERIOD_EXPIRED":
		return "grace"
	case "EXPIRED", "DID_CHANGE_RENEWAL_PREF":
		return "expired"
	case "REFUND":
		return "refund"
	case "REVOKE":
		return "revoked"
	case "CONSUMPTION_REQUEST", "TEST":
		return "test"
	default:
		return strings.ToLower(strings.TrimSpace(notificationType))
	}
}

func decodeJWSPayload(signed string) ([]byte, error) {
	segments := strings.Split(signed, ".")
	if len(segments) != 3 {
		return nil, fmt.Errorf("malformed JWS")
	}

	raw, err := base64.RawURLEncoding.DecodeString(segments[1])
	if err != nil {
		return nil, fmt.Errorf("decode JWS payload: %w", err)
	}

	return raw, nil
}
