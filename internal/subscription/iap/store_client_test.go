package iap_test

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"encoding/base64"
	"encoding/pem"
	"errors"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"qurafy-services/internal/subscription/iap"
)

func TestPlayClient_VerifyReceipt_ActiveSubscription(t *testing.T) {
	expiry := time.Now().Add(20 * 24 * time.Hour).UTC().Truncate(time.Second)

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{
			"subscriptionState": "SUBSCRIPTION_STATE_ACTIVE",
			"acknowledgementState": "ACKNOWLEDGEMENT_STATE_ACKNOWLEDGED",
			"lineItems": [{
				"productId": "qurafy_pro_monthly",
				"expiryTime": "` + expiry.Format(time.RFC3339) + `",
				"autoRenewingPlan": {"autoRenewEnabled": true}
			}]
		}`))
	}))
	defer server.Close()

	client, err := iap.NewPlayClient(context.Background(), iap.PlayConfig{
		PackageName: "com.qurafy.app",
		HTTPClient:  server.Client(),
		BaseURL:     server.URL,
	})
	if err != nil {
		t.Fatalf("NewPlayClient: %v", err)
	}

	receipt, err := client.VerifyReceipt(context.Background(), iap.ReceiptQuery{
		Provider:      iap.ProviderPlayStore,
		ProductID:     "qurafy_pro_monthly",
		PurchaseToken: "token-abc",
	})
	if err != nil {
		t.Fatalf("VerifyReceipt: %v", err)
	}

	if receipt.ProductID != "qurafy_pro_monthly" {
		t.Errorf("product = %q", receipt.ProductID)
	}
	if receipt.ExpiresAt == nil || !receipt.ExpiresAt.Equal(expiry) {
		t.Errorf("expiry = %v, want %v", receipt.ExpiresAt, expiry)
	}
	if !receipt.AutoRenewing {
		t.Error("expected autoRenewing true")
	}
	if receipt.TrialPeriod {
		t.Error("a plain paid period must not be reported as a trial")
	}
	if receipt.Environment != "production" {
		t.Errorf("environment = %q", receipt.Environment)
	}
}

func TestPlayClient_VerifyReceipt_AcknowledgesPending(t *testing.T) {
	ackCalled := false

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost && strings.Contains(r.URL.Path, ":acknowledge") {
			ackCalled = true
			w.WriteHeader(http.StatusOK)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{
			"subscriptionState": "SUBSCRIPTION_STATE_ACTIVE",
			"acknowledgementState": "ACKNOWLEDGEMENT_STATE_PENDING",
			"lineItems": [{"productId": "qurafy_pro_monthly"}]
		}`))
	}))
	defer server.Close()

	client, _ := iap.NewPlayClient(context.Background(), iap.PlayConfig{
		PackageName: "com.qurafy.app",
		HTTPClient:  server.Client(),
		BaseURL:     server.URL,
	})

	if _, err := client.VerifyReceipt(context.Background(), iap.ReceiptQuery{
		ProductID:     "qurafy_pro_monthly",
		PurchaseToken: "token-abc",
	}); err != nil {
		t.Fatalf("VerifyReceipt: %v", err)
	}

	if !ackCalled {
		t.Error("pending purchase was not acknowledged")
	}
}

func TestPlayClient_VerifyReceipt_NotFoundIsInvalidReceipt(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNotFound)
	}))
	defer server.Close()

	client, _ := iap.NewPlayClient(context.Background(), iap.PlayConfig{
		PackageName: "com.qurafy.app",
		HTTPClient:  server.Client(),
		BaseURL:     server.URL,
	})

	_, err := client.VerifyReceipt(context.Background(), iap.ReceiptQuery{
		ProductID:     "qurafy_pro_monthly",
		PurchaseToken: "unknown",
	})
	if !errors.Is(err, iap.ErrReceiptInvalid) {
		t.Errorf("err = %v, want ErrReceiptInvalid", err)
	}
}

func TestPlayClient_VerifyReceipt_ServerErrorIsUnavailable(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer server.Close()

	client, _ := iap.NewPlayClient(context.Background(), iap.PlayConfig{
		PackageName: "com.qurafy.app",
		HTTPClient:  server.Client(),
		BaseURL:     server.URL,
	})

	_, err := client.VerifyReceipt(context.Background(), iap.ReceiptQuery{
		ProductID:     "qurafy_pro_monthly",
		PurchaseToken: "token-abc",
	})
	if !errors.Is(err, iap.ErrStoreUnavailable) {
		t.Errorf("err = %v, want ErrStoreUnavailable", err)
	}
}

func TestPlayClient_VerifyReceipt_RequiresToken(t *testing.T) {
	client, _ := iap.NewPlayClient(context.Background(), iap.PlayConfig{
		PackageName: "com.qurafy.app",
		HTTPClient:  http.DefaultClient,
		BaseURL:     "http://unused",
	})

	_, err := client.VerifyReceipt(context.Background(), iap.ReceiptQuery{ProductID: "x"})
	if !errors.Is(err, iap.ErrReceiptInvalid) {
		t.Errorf("err = %v, want ErrReceiptInvalid", err)
	}
}

// makeAppleJWS builds a three-segment JWS whose payload is the given JSON,
// with dummy header/signature segments. The client decodes the payload; the
// signature is exercised at the webhook boundary, not here.
func makeAppleJWS(t *testing.T, payload string) string {
	t.Helper()
	header := base64.RawURLEncoding.EncodeToString([]byte(`{"alg":"ES256"}`))
	body := base64.RawURLEncoding.EncodeToString([]byte(payload))
	return header + "." + body + ".signature"
}

func TestAppleClient_VerifyReceipt_ActiveSubscription(t *testing.T) {
	expiryMillis := time.Now().Add(15 * 24 * time.Hour).UnixMilli()
	transactionJWS := makeAppleJWS(t, `{
		"transactionId": "txn-1",
		"originalTransactionId": "orig-1",
		"productId": "qurafy.pro.monthly",
		"purchaseDate": 1700000000000,
		"expiresDate": `+strconv.FormatInt(expiryMillis, 10)+`,
		"type": "Auto-Renewable Subscription",
		"environment": "Production"
	}`)

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") == "" {
			t.Error("missing Authorization header")
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{
			"data": [{
				"lastTransactions": [{
					"originalTransactionId": "orig-1",
					"status": 1,
					"signedTransactionInfo": "` + transactionJWS + `"
				}]
			}]
		}`))
	}))
	defer server.Close()

	key := ecdsaTestKeyPEM(t)
	client, err := iap.NewAppleClient(iap.AppleConfig{
		BundleID:      "com.qurafy.app",
		IssuerID:      "issuer-1",
		KeyID:         "key-1",
		PrivateKeyPEM: key,
		HTTPClient:    server.Client(),
		BaseURL:       server.URL,
	})
	if err != nil {
		t.Fatalf("NewAppleClient: %v", err)
	}

	receipt, err := client.VerifyReceipt(context.Background(), iap.ReceiptQuery{
		Provider:      iap.ProviderAppStore,
		ProductID:     "qurafy.pro.monthly",
		TransactionID: "txn-1",
	})
	if err != nil {
		t.Fatalf("VerifyReceipt: %v", err)
	}

	if receipt.ProductID != "qurafy.pro.monthly" {
		t.Errorf("product = %q", receipt.ProductID)
	}
	if receipt.OriginalTransactionID != "orig-1" {
		t.Errorf("original transaction = %q", receipt.OriginalTransactionID)
	}
	if !receipt.AutoRenewing {
		t.Error("status 1 should be auto-renewing")
	}
	if receipt.Environment != "production" {
		t.Errorf("environment = %q", receipt.Environment)
	}
}

func TestAppleClient_VerifyReceipt_NoTransactionsIsInvalid(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"data": []}`))
	}))
	defer server.Close()

	client, _ := iap.NewAppleClient(iap.AppleConfig{
		BundleID:      "com.qurafy.app",
		IssuerID:      "issuer-1",
		KeyID:         "key-1",
		PrivateKeyPEM: ecdsaTestKeyPEM(t),
		HTTPClient:    server.Client(),
		BaseURL:       server.URL,
	})

	_, err := client.VerifyReceipt(context.Background(), iap.ReceiptQuery{TransactionID: "txn-1"})
	if !errors.Is(err, iap.ErrReceiptInvalid) {
		t.Errorf("err = %v, want ErrReceiptInvalid", err)
	}
}

// ecdsaTestKeyPEM generates a throwaway P-256 key in the PKCS#8 PEM shape the
// .p8 file uses, so the Apple client can be built without a real Apple key.
func ecdsaTestKeyPEM(t *testing.T) []byte {
	t.Helper()

	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatalf("generate key: %v", err)
	}

	der, err := x509.MarshalPKCS8PrivateKey(key)
	if err != nil {
		t.Fatalf("marshal key: %v", err)
	}

	return pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: der})
}

func TestPlayClient_VerifyReceipt_MapsEveryState(t *testing.T) {
	expiry := time.Now().Add(24 * time.Hour).UTC().Truncate(time.Second)

	cases := map[string]iap.State{
		"SUBSCRIPTION_STATE_ACTIVE":                    iap.StateActive,
		"SUBSCRIPTION_STATE_IN_GRACE_PERIOD":           iap.StateGrace,
		"SUBSCRIPTION_STATE_ON_HOLD":                   iap.StateOnHold,
		"SUBSCRIPTION_STATE_PAUSED":                    iap.StatePaused,
		"SUBSCRIPTION_STATE_CANCELED":                  iap.StateCanceled,
		"SUBSCRIPTION_STATE_EXPIRED":                   iap.StateExpired,
		"SUBSCRIPTION_STATE_PENDING":                   iap.StatePending,
		"SUBSCRIPTION_STATE_PENDING_PURCHASE_CANCELED": iap.StateExpired,
	}

	for playState, want := range cases {
		t.Run(playState, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				_, _ = w.Write([]byte(`{
					"subscriptionState": "` + playState + `",
					"acknowledgementState": "ACKNOWLEDGEMENT_STATE_ACKNOWLEDGED",
					"startTime": "2026-01-01T00:00:00Z",
					"linkedPurchaseToken": "old-token",
					"lineItems": [{
						"productId": "qurafy_pro_monthly",
						"expiryTime": "` + expiry.Format(time.RFC3339) + `"
					}]
				}`))
			}))
			defer server.Close()

			client, _ := iap.NewPlayClient(context.Background(), iap.PlayConfig{
				PackageName: "app.qurafy.quran",
				HTTPClient:  server.Client(),
				BaseURL:     server.URL,
			})

			receipt, err := client.VerifyReceipt(context.Background(), iap.ReceiptQuery{
				ProductID:     "qurafy_pro_monthly",
				PurchaseToken: "token-abc",
			})
			if err != nil {
				t.Fatalf("VerifyReceipt: %v", err)
			}

			if receipt.State != want {
				t.Errorf("state = %q, want %q", receipt.State, want)
			}

			if receipt.LinkedPurchaseToken != "old-token" {
				t.Errorf("linked token = %q", receipt.LinkedPurchaseToken)
			}

			if receipt.PurchasedAt.Year() != 2026 || receipt.PurchasedAt.Month() != time.January {
				t.Errorf("purchasedAt = %v, want Play startTime", receipt.PurchasedAt)
			}
		})
	}
}

// An acknowledgement failure must not reject a paid purchase; the receipt is
// returned flagged so the next verify/RTDN retries it.
func TestPlayClient_VerifyReceipt_AckFailureKeepsReceipt(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.Contains(r.URL.Path, ":acknowledge") {
			w.WriteHeader(http.StatusForbidden)
			return
		}

		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{
			"subscriptionState": "SUBSCRIPTION_STATE_ACTIVE",
			"acknowledgementState": "ACKNOWLEDGEMENT_STATE_PENDING",
			"lineItems": [{"productId": "qurafy_pro_monthly"}]
		}`))
	}))
	defer server.Close()

	client, _ := iap.NewPlayClient(context.Background(), iap.PlayConfig{
		PackageName: "app.qurafy.quran",
		HTTPClient:  server.Client(),
		BaseURL:     server.URL,
	})

	receipt, err := client.VerifyReceipt(context.Background(), iap.ReceiptQuery{
		ProductID:     "qurafy_pro_monthly",
		PurchaseToken: "token-abc",
	})
	if err != nil {
		t.Fatalf("VerifyReceipt returned an error for a real purchase: %v", err)
	}

	if !receipt.AckPending {
		t.Error("expected AckPending after a failed acknowledgement")
	}
}

// A one-time product is read and acknowledged through purchases.products, not
// subscriptionsv2: it has no subscription state and no expiry.
func TestPlayClient_VerifyReceipt_OneTimeProduct(t *testing.T) {
	ackCalled := false
	productPath := ""

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost && strings.HasSuffix(r.URL.Path, ":acknowledge") {
			ackCalled = true
			w.WriteHeader(http.StatusOK)
			return
		}

		productPath = r.URL.Path
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{
			"purchaseState": 0,
			"acknowledgementState": 0,
			"orderId": "GPA.1111-2222-3333",
			"purchaseTimeMillis": "1700000000000"
		}`))
	}))
	defer server.Close()

	client, err := iap.NewPlayClient(context.Background(), iap.PlayConfig{
		PackageName: "com.qurafy.app",
		HTTPClient:  server.Client(),
		BaseURL:     server.URL,
	})
	if err != nil {
		t.Fatalf("NewPlayClient: %v", err)
	}

	receipt, err := client.VerifyReceipt(context.Background(), iap.ReceiptQuery{
		Provider:      iap.ProviderPlayStore,
		ProductID:     "qurafy_pro_lifetime",
		PurchaseToken: "token-life",
		ProductType:   iap.ProductTypeOneTime,
	})
	if err != nil {
		t.Fatalf("VerifyReceipt: %v", err)
	}

	if strings.Contains(productPath, "subscriptionsv2") {
		t.Errorf("one-time product must not be read through subscriptionsv2: %s", productPath)
	}
	if !strings.Contains(productPath, "/purchases/products/qurafy_pro_lifetime/tokens/token-life") {
		t.Errorf("unexpected product path: %s", productPath)
	}
	if !ackCalled {
		t.Error("pending one-time purchase was not acknowledged")
	}
	if receipt.AckPending {
		t.Error("acknowledgement succeeded, so AckPending must be false")
	}
	if !receipt.OneTime || receipt.State != iap.StateActive {
		t.Errorf("receipt = %+v, want an active one-time product", receipt)
	}
	if receipt.ExpiresAt != nil {
		t.Errorf("expiry = %v, want none", receipt.ExpiresAt)
	}
	if receipt.TransactionID != "GPA.1111-2222-3333" {
		t.Errorf("transaction = %q, want the order id", receipt.TransactionID)
	}
	if receipt.PurchasedAt.UnixMilli() != 1700000000000 {
		t.Errorf("purchased at = %v, want purchaseTimeMillis", receipt.PurchasedAt)
	}
	if receipt.Environment != "production" {
		t.Errorf("environment = %q, want production", receipt.Environment)
	}
}

func TestPlayClient_VerifyReceipt_TrialFromOfferPhase(t *testing.T) {
	expiry := time.Now().Add(7 * 24 * time.Hour).UTC().Truncate(time.Second)

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{
			"subscriptionState": "SUBSCRIPTION_STATE_ACTIVE",
			"acknowledgementState": "ACKNOWLEDGEMENT_STATE_ACKNOWLEDGED",
			"lineItems": [{
				"productId": "qurafy_pro_monthly",
				"expiryTime": "` + expiry.Format(time.RFC3339) + `",
				"autoRenewingPlan": {"autoRenewEnabled": true},
				"offerDetails": {"basePlanId": "monthly-base", "offerId": "monthly-trial-7d"},
				"offerPhase": {"freeTrial": {}}
			}]
		}`))
	}))
	defer server.Close()

	client, err := iap.NewPlayClient(context.Background(), iap.PlayConfig{
		PackageName: "com.qurafy.app",
		HTTPClient:  server.Client(),
		BaseURL:     server.URL,
	})
	if err != nil {
		t.Fatalf("NewPlayClient: %v", err)
	}

	receipt, err := client.VerifyReceipt(context.Background(), iap.ReceiptQuery{
		Provider:      iap.ProviderPlayStore,
		ProductID:     "qurafy_pro_monthly",
		PurchaseToken: "token-trial",
	})
	if err != nil {
		t.Fatalf("VerifyReceipt: %v", err)
	}
	if !receipt.TrialPeriod {
		t.Error("a free-trial offerPhase must set TrialPeriod")
	}
}

// Play keeps offerDetails attached after the trial ends; only offerPhase says
// the current period is paid, which is what unlocks the badge.
func TestPlayClient_VerifyReceipt_TrialEndedWhileOfferDetailsRemain(t *testing.T) {
	expiry := time.Now().Add(30 * 24 * time.Hour).UTC().Truncate(time.Second)

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{
			"subscriptionState": "SUBSCRIPTION_STATE_ACTIVE",
			"acknowledgementState": "ACKNOWLEDGEMENT_STATE_ACKNOWLEDGED",
			"lineItems": [{
				"productId": "qurafy_pro_monthly",
				"expiryTime": "` + expiry.Format(time.RFC3339) + `",
				"autoRenewingPlan": {"autoRenewEnabled": true},
				"offerDetails": {"basePlanId": "monthly-base", "offerId": "monthly-trial-7d"},
				"offerPhase": {"basePrice": {}}
			}]
		}`))
	}))
	defer server.Close()

	client, err := iap.NewPlayClient(context.Background(), iap.PlayConfig{
		PackageName: "com.qurafy.app",
		HTTPClient:  server.Client(),
		BaseURL:     server.URL,
	})
	if err != nil {
		t.Fatalf("NewPlayClient: %v", err)
	}

	receipt, err := client.VerifyReceipt(context.Background(), iap.ReceiptQuery{
		Provider:      iap.ProviderPlayStore,
		ProductID:     "qurafy_pro_monthly",
		PurchaseToken: "token-paid",
	})
	if err != nil {
		t.Fatalf("VerifyReceipt: %v", err)
	}
	if receipt.TrialPeriod {
		t.Error("a basePrice phase is paid, so TrialPeriod must be false")
	}
}

func TestPlayClient_ConsumeProduct(t *testing.T) {
	consumed := false
	consumePath := ""

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost && strings.HasSuffix(r.URL.Path, ":consume") {
			consumed = true
			consumePath = r.URL.Path
			w.WriteHeader(http.StatusOK)
			return
		}
		w.WriteHeader(http.StatusNotFound)
	}))
	defer server.Close()

	client, err := iap.NewPlayClient(context.Background(), iap.PlayConfig{
		PackageName: "com.qurafy.app",
		HTTPClient:  server.Client(),
		BaseURL:     server.URL,
	})
	if err != nil {
		t.Fatalf("NewPlayClient: %v", err)
	}

	if err := client.ConsumeProduct(context.Background(), iap.ReceiptQuery{
		Provider:      iap.ProviderPlayStore,
		ProductID:     "qurafy_support_19k",
		PurchaseToken: "token-support",
		ProductType:   iap.ProductTypeOneTime,
	}); err != nil {
		t.Fatalf("ConsumeProduct: %v", err)
	}

	if !consumed {
		t.Fatal("the consume endpoint was not called")
	}
	if !strings.Contains(consumePath, "/purchases/products/qurafy_support_19k/tokens/token-support:consume") {
		t.Errorf("consume path = %q", consumePath)
	}
}

// The in-app purchase SDK consumes by default, so Play refuses a second consume.
// That refusal is the desired end state, not a failure to retry.
func TestPlayClient_ConsumeProduct_AlreadyConsumedIsReported(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost && strings.HasSuffix(r.URL.Path, ":consume") {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusBadRequest)
			// The body Play actually returned when reproducing against the store.
			_, _ = w.Write([]byte(`{"error":{"code":400,"message":"Invalid Value","errors":[{"message":"Invalid Value","domain":"global","reason":"invalid"}]}}`))
			return
		}
		w.WriteHeader(http.StatusNotFound)
	}))
	defer server.Close()

	client, err := iap.NewPlayClient(context.Background(), iap.PlayConfig{
		PackageName: "com.qurafy.app",
		HTTPClient:  server.Client(),
		BaseURL:     server.URL,
	})
	if err != nil {
		t.Fatalf("NewPlayClient: %v", err)
	}

	err = client.ConsumeProduct(context.Background(), iap.ReceiptQuery{
		Provider:      iap.ProviderPlayStore,
		ProductID:     "qurafy_support_19k",
		PurchaseToken: "token-support",
		ProductType:   iap.ProductTypeOneTime,
	})
	if !errors.Is(err, iap.ErrAlreadyConsumed) {
		t.Fatalf("error = %v, want ErrAlreadyConsumed", err)
	}
}

// A different 400 must stay a failure: only the generic "Invalid Value" answer
// is inferred as already-consumed, and only because the token was just verified.
func TestPlayClient_ConsumeProduct_OtherBadRequestIsFailure(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusBadRequest)
		_, _ = w.Write([]byte(`{"error":{"code":400,"message":"The purchase token is not owned by the user.","errors":[{"reason":"invalidOwner"}]}}`))
	}))
	defer server.Close()

	client, err := iap.NewPlayClient(context.Background(), iap.PlayConfig{
		PackageName: "com.qurafy.app",
		HTTPClient:  server.Client(),
		BaseURL:     server.URL,
	})
	if err != nil {
		t.Fatalf("NewPlayClient: %v", err)
	}

	err = client.ConsumeProduct(context.Background(), iap.ReceiptQuery{
		Provider:      iap.ProviderPlayStore,
		ProductID:     "qurafy_support_19k",
		PurchaseToken: "token-other",
		ProductType:   iap.ProductTypeOneTime,
	})
	if err == nil {
		t.Fatal("expected an error for a real consume failure")
	}
	if errors.Is(err, iap.ErrAlreadyConsumed) {
		t.Errorf("a different 400 was mistaken for an already consumed purchase: %v", err)
	}
}

func TestPlayClient_VerifyReceipt_DecodesObfuscatedAccountID(t *testing.T) {
	expiry := time.Now().Add(24 * time.Hour).UTC().Truncate(time.Second)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{
			"subscriptionState": "SUBSCRIPTION_STATE_ACTIVE",
			"acknowledgementState": "ACKNOWLEDGEMENT_STATE_ACKNOWLEDGED",
			"externalAccountIdentifiers": {"obfuscatedExternalAccountId": "account-hash-123"},
			"lineItems": [{"productId": "qurafy_pro_monthly", "expiryTime": "` + expiry.Format(time.RFC3339) + `"}]
		}`))
	}))
	defer server.Close()
	client, _ := iap.NewPlayClient(context.Background(), iap.PlayConfig{
		PackageName: "com.qurafy.app", HTTPClient: server.Client(), BaseURL: server.URL,
	})
	receipt, err := client.VerifyReceipt(context.Background(), iap.ReceiptQuery{
		ProductID: "qurafy_pro_monthly", PurchaseToken: "token-abc",
	})
	if err != nil {
		t.Fatalf("VerifyReceipt: %v", err)
	}
	if receipt.AccountID != "account-hash-123" {
		t.Errorf("AccountID = %q, want account-hash-123", receipt.AccountID)
	}
}

func TestPlayClient_VerifyReceipt_OneTimeAccountID(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{
			"purchaseState": 0,
			"acknowledgementState": 1,
			"orderId": "GPA.1",
			"obfuscatedExternalAccountId": "account-hash-life"
		}`))
	}))
	defer server.Close()
	client, _ := iap.NewPlayClient(context.Background(), iap.PlayConfig{
		PackageName: "com.qurafy.app", HTTPClient: server.Client(), BaseURL: server.URL,
	})
	receipt, err := client.VerifyReceipt(context.Background(), iap.ReceiptQuery{
		Provider: "play_store", ProductID: "qurafy_pro_lifetime", PurchaseToken: "token-life", ProductType: iap.ProductTypeOneTime,
	})
	if err != nil {
		t.Fatalf("VerifyReceipt: %v", err)
	}
	if receipt.AccountID != "account-hash-life" {
		t.Errorf("AccountID = %q, want account-hash-life", receipt.AccountID)
	}
}

func TestAppleClient_VerifyReceipt_DecodesAppAccountToken(t *testing.T) {
	expiryMillis := time.Now().Add(15 * 24 * time.Hour).UnixMilli()
	transactionJWS := makeAppleJWS(t, `{
		"transactionId": "txn-acc", "originalTransactionId": "orig-acc",
		"productId": "qurafy.pro.monthly", "purchaseDate": 1700000000000,
		"expiresDate": `+strconv.FormatInt(expiryMillis, 10)+`,
		"environment": "Production", "appAccountToken": "12345678-1234-1234-1234-123456789abc"
	}`)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"data":[{"lastTransactions":[{"originalTransactionId":"orig-acc","status":1,"signedTransactionInfo":"` + transactionJWS + `"}]}]}`))
	}))
	defer server.Close()
	client, _ := iap.NewAppleClient(iap.AppleConfig{
		BundleID: "com.qurafy.app", IssuerID: "issuer-1", KeyID: "key-1",
		PrivateKeyPEM: ecdsaTestKeyPEM(t), HTTPClient: server.Client(), BaseURL: server.URL,
	})
	receipt, err := client.VerifyReceipt(context.Background(), iap.ReceiptQuery{TransactionID: "txn-acc"})
	if err != nil {
		t.Fatalf("VerifyReceipt: %v", err)
	}
	if receipt.AccountID != "12345678-1234-1234-1234-123456789abc" {
		t.Errorf("AccountID = %q", receipt.AccountID)
	}
}
