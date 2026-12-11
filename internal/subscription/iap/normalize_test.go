package iap_test

import (
	"encoding/base64"
	"encoding/json"
	"strconv"
	"strings"
	"testing"

	"qurafy-services/internal/subscription/iap"
	"qurafy-services/internal/subscription/usecase"
)

func TestNormalizePlayRTDN_SubscriptionPurchased(t *testing.T) {
	developer := `{
		"version": "1.0",
		"packageName": "com.qurafy.app",
		"eventTimeMillis": "1700000000000",
		"subscriptionNotification": {
			"version": "1.0",
			"notificationType": 4,
			"purchaseToken": "token-abc"
		}
	}`
	envelope := `{"message":{"messageId":"msg-1","data":"` + base64.StdEncoding.EncodeToString([]byte(developer)) + `"}}`

	got, err := iap.NormalizePlayRTDN([]byte(envelope))
	if err != nil {
		t.Fatalf("NormalizePlayRTDN: %v", err)
	}

	if got.EventID != "msg-1" {
		t.Errorf("event id = %q, want msg-1", got.EventID)
	}
	if got.EventType != "purchase" {
		t.Errorf("event type = %q, want purchase", got.EventType)
	}
	if !strings.Contains(string(got.Payload), "token-abc") {
		t.Errorf("payload missing purchase token: %s", got.Payload)
	}
}

func TestNormalizePlayRTDN_VoidedPurchase(t *testing.T) {
	developer := `{
		"version": "1.0",
		"packageName": "com.qurafy.app",
		"eventTimeMillis": "1700000000000",
		"voidedPurchaseNotification": {
			"purchaseToken": "token-refund",
			"orderId": "GPA.1-2-3",
			"productType": 1,
			"refundType": 1
		}
	}`
	envelope := `{"message":{"messageId":"msg-refund","data":"` + base64.StdEncoding.EncodeToString([]byte(developer)) + `"}}`

	got, err := iap.NormalizePlayRTDN([]byte(envelope))
	if err != nil {
		t.Fatalf("NormalizePlayRTDN: %v", err)
	}

	if got.EventID != "msg-refund" {
		t.Errorf("event id = %q, want msg-refund", got.EventID)
	}
	if got.EventType != "refunded" {
		t.Errorf("event type = %q, want refunded", got.EventType)
	}
	if !strings.Contains(string(got.Payload), "token-refund") {
		t.Errorf("payload missing purchase token: %s", got.Payload)
	}
}

func TestNormalizePlayRTDN_TestNotification(t *testing.T) {
	developer := `{"version":"1.0","packageName":"com.qurafy.app","testNotification":{"version":"1.0"}}`
	envelope := `{"message":{"messageId":"msg-9","data":"` + base64.StdEncoding.EncodeToString([]byte(developer)) + `"}}`

	got, err := iap.NormalizePlayRTDN([]byte(envelope))
	if err != nil {
		t.Fatalf("NormalizePlayRTDN: %v", err)
	}

	if got.EventType != "test" {
		t.Errorf("event type = %q, want test", got.EventType)
	}
}

func TestNormalizePlayRTDN_RejectsEmptyData(t *testing.T) {
	_, err := iap.NormalizePlayRTDN([]byte(`{"message":{"messageId":"m"}}`))
	if err == nil {
		t.Fatal("expected an error for a message with no data")
	}
}

func TestPlayNotificationEventTypeMapping(t *testing.T) {
	cases := map[int]string{
		1:  "renewal",
		2:  "renewal",
		3:  "cancelled",
		4:  "purchase",
		5:  "grace",
		6:  "grace",
		12: "revoked",
		13: "expired",
	}

	for code, want := range cases {
		got, err := iap.NormalizePlayRTDN([]byte(pubSubEnvelope(t, code)))
		if err != nil {
			t.Fatalf("code %d: %v", code, err)
		}
		if got.EventType != want {
			t.Errorf("code %d mapped to %q, want %q", code, got.EventType, want)
		}
	}
}

func pubSubEnvelope(t *testing.T, code int) string {
	t.Helper()
	developer := `{"packageName":"com.qurafy.app","eventTimeMillis":"1700000000000","subscriptionNotification":{"notificationType":` + strconv.Itoa(code) + `,"purchaseToken":"token"}}`
	return `{"message":{"messageId":"msg-x","data":"` + base64.StdEncoding.EncodeToString([]byte(developer)) + `"}}`
}

func TestNormalizeAppleV2(t *testing.T) {
	transaction := makeAppleJWS(t, `{"transactionId":"txn-1","originalTransactionId":"orig-1","productId":"qurafy.pro.monthly","expiresDate":1700000000000}`)
	notification := makeAppleJWS(t, `{"notificationType":"DID_RENEW","subtype":"BILLING_RECOVERY","notificationUUID":"uuid-1","data":{"bundleId":"com.qurafy.app","environment":"Production","signedTransactionInfo":"`+transaction+`"}}`)

	got, err := iap.NormalizeAppleV2([]byte(`{"signedPayload":"` + notification + `"}`))
	if err != nil {
		t.Fatalf("NormalizeAppleV2: %v", err)
	}

	if got.EventID != "uuid-1" {
		t.Errorf("event id = %q, want uuid-1", got.EventID)
	}
	if got.EventType != "renewal" {
		t.Errorf("event type = %q, want renewal", got.EventType)
	}
	if !strings.Contains(string(got.Payload), "orig-1") {
		t.Errorf("payload missing original transaction id: %s", got.Payload)
	}
}

func TestNormalizeAppleV2_RejectsMissingPayload(t *testing.T) {
	if _, err := iap.NormalizeAppleV2([]byte(`{"signedPayload":""}`)); err == nil {
		t.Fatal("expected an error for a missing signedPayload")
	}
}

func TestNormalizePlayRTDN_VoidedOneTimeCarriesProductType(t *testing.T) {
	developer := `{
		"version": "1.0",
		"packageName": "com.qurafy.app",
		"eventTimeMillis": "1700000000000",
		"voidedPurchaseNotification": {
			"purchaseToken": "token-lifetime",
			"orderId": "GPA.9-9-9",
			"productType": 2,
			"refundType": 1
		}
	}`
	envelope := `{"message":{"messageId":"msg-void-life","data":"` + base64.StdEncoding.EncodeToString([]byte(developer)) + `"}}`

	got, err := iap.NormalizePlayRTDN([]byte(envelope))
	if err != nil {
		t.Fatalf("NormalizePlayRTDN: %v", err)
	}

	if got.EventType != "refunded" {
		t.Errorf("event type = %q, want refunded", got.EventType)
	}
	if !strings.Contains(string(got.Payload), `"productType":2`) {
		t.Errorf("payload must mark the one-time product type: %s", got.Payload)
	}
}

func TestNormalizePlayRTDN_OneTimeProductPurchased(t *testing.T) {
	developer := `{
		"version": "1.0",
		"packageName": "com.qurafy.app",
		"eventTimeMillis": "1700000000000",
		"oneTimeProductNotification": {
			"version": "1.0",
			"notificationType": 1,
			"purchaseToken": "token-lifetime",
			"sku": "qurafy_pro_lifetime"
		}
	}`
	envelope := `{"message":{"messageId":"msg-one-time","data":"` + base64.StdEncoding.EncodeToString([]byte(developer)) + `"}}`

	got, err := iap.NormalizePlayRTDN([]byte(envelope))
	if err != nil {
		t.Fatalf("NormalizePlayRTDN: %v", err)
	}

	if got.EventType != "purchase" {
		t.Errorf("event type = %q, want purchase", got.EventType)
	}
	payload := string(got.Payload)
	if !strings.Contains(payload, `"productId":"qurafy_pro_lifetime"`) || !strings.Contains(payload, `"productType":2`) {
		t.Errorf("payload missing sku or product type: %s", payload)
	}
}

func TestNormalizePlayRTDN_OneTimeProductCanceledIsRefunded(t *testing.T) {
	developer := `{
		"version": "1.0",
		"packageName": "com.qurafy.app",
		"eventTimeMillis": "1700000000000",
		"oneTimeProductNotification": {
			"version": "1.0",
			"notificationType": 2,
			"purchaseToken": "token-lifetime",
			"sku": "qurafy_pro_lifetime"
		}
	}`
	envelope := `{"message":{"messageId":"msg-one-time-cancel","data":"` + base64.StdEncoding.EncodeToString([]byte(developer)) + `"}}`

	got, err := iap.NormalizePlayRTDN([]byte(envelope))
	if err != nil {
		t.Fatalf("NormalizePlayRTDN: %v", err)
	}

	if got.EventType != "refunded" {
		t.Errorf("event type = %q, want refunded", got.EventType)
	}
}

func TestNormalizePlayRTDN_PendingRefundReview(t *testing.T) {
	developer := `{
		"version": "1.0",
		"packageName": "com.qurafy.app",
		"eventTimeMillis": "1700000000000",
		"pendingRefundReviewNotification": {
			"orderId": "GPA.3328-2841-1138-40122",
			"pendingRefundToken": "prt-1",
			"refundReason": 1
		}
	}`
	envelope := `{"message":{"messageId":"msg-refund-review","data":"` + base64.StdEncoding.EncodeToString([]byte(developer)) + `"}}`

	got, err := iap.NormalizePlayRTDN([]byte(envelope))
	if err != nil {
		t.Fatalf("NormalizePlayRTDN: %v", err)
	}

	if got.EventID != "msg-refund-review" {
		t.Errorf("event id = %q, want msg-refund-review", got.EventID)
	}
	if got.EventType != "refund_review_pending" {
		t.Errorf("event type = %q, want refund_review_pending", got.EventType)
	}
	payload := string(got.Payload)
	if !strings.Contains(payload, "GPA.3328-2841-1138-40122") || !strings.Contains(payload, "prt-1") {
		t.Errorf("payload missing the review fields: %s", payload)
	}
}

func TestNormalizePlayRTDN_UnknownShapeIsNoOp(t *testing.T) {
	developer := `{
		"version": "1.0",
		"packageName": "com.qurafy.app",
		"eventTimeMillis": "1700000000000",
		"somethingNewNotification": {"orderId": "GPA.1"}
	}`
	envelope := `{"message":{"messageId":"msg-new-shape","data":"` + base64.StdEncoding.EncodeToString([]byte(developer)) + `"}}`

	got, err := iap.NormalizePlayRTDN([]byte(envelope))
	if err != nil {
		t.Fatalf("NormalizePlayRTDN: %v", err)
	}

	if got.EventID != "msg-new-shape" {
		t.Errorf("event id = %q, want msg-new-shape", got.EventID)
	}
	if got.EventType != "unknown" {
		t.Errorf("event type = %q, want unknown", got.EventType)
	}
	if !strings.Contains(string(got.Payload), "somethingNewNotification") {
		t.Errorf("payload must keep the developer notification: %s", got.Payload)
	}
}

func TestNormalizePlayRTDN_UnknownSubscriptionCodeIsNoOp(t *testing.T) {
	got, err := iap.NormalizePlayRTDN([]byte(pubSubEnvelope(t, 99)))
	if err != nil {
		t.Fatalf("NormalizePlayRTDN: %v", err)
	}

	if got.EventType != "unknown" {
		t.Errorf("event type = %q, want unknown", got.EventType)
	}
	if got.EventID != "msg-x" {
		t.Errorf("event id = %q, want msg-x", got.EventID)
	}
}

func TestNormalizePlayRTDN_RejectsBrokenBodies(t *testing.T) {
	cases := map[string]string{
		"bad base64":    `{"message":{"messageId":"m","data":"%%%not-base64%%%"}}`,
		"bad developer": `{"message":{"messageId":"m","data":"` + base64.StdEncoding.EncodeToString([]byte(`not json`)) + `"}}`,
	}

	for name, body := range cases {
		if _, err := iap.NormalizePlayRTDN([]byte(body)); err == nil {
			t.Errorf("%s: expected an error", name)
		}
	}
}

// The payload goes straight into usecase.WebhookPayload, whose ProductType is
// *int. Sending it as a string made every voided/one-time notification fail to
// decode, so the refund was retried forever and never applied.
func TestNormalizePlayRTDN_ProductTypeIsNumeric(t *testing.T) {
	cases := []struct {
		name      string
		developer string
		want      int
	}{
		{
			name: "voided subscription",
			developer: `{
				"packageName": "com.qurafy.app",
				"eventTimeMillis": "1700000000000",
				"voidedPurchaseNotification": {
					"purchaseToken": "token-void",
					"orderId": "GPA.3387-7888-7191-54631",
					"productType": 1,
					"refundType": 1
				}
			}`,
			want: 1,
		},
		{
			name: "one-time product purchase",
			developer: `{
				"packageName": "com.qurafy.app",
				"eventTimeMillis": "1700000000000",
				"oneTimeProductNotification": {
					"notificationType": 1,
					"purchaseToken": "token-life",
					"sku": "qurafy_pro_lifetime"
				}
			}`,
			want: 2,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			envelope := `{"message":{"messageId":"msg-num","data":"` + base64.StdEncoding.EncodeToString([]byte(tc.developer)) + `"}}`

			got, err := iap.NormalizePlayRTDN([]byte(envelope))
			if err != nil {
				t.Fatalf("NormalizePlayRTDN: %v", err)
			}

			var payload usecase.WebhookPayload
			if err := json.Unmarshal(got.Payload, &payload); err != nil {
				t.Fatalf("normalised payload must decode into WebhookPayload: %v", err)
			}
			if payload.ProductType == nil || *payload.ProductType != tc.want {
				t.Errorf("productType = %v, want %d", payload.ProductType, tc.want)
			}
		})
	}
}
