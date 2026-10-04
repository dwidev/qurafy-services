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
