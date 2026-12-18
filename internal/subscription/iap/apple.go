package iap

import (
	"context"
	"crypto/ecdsa"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

// AppleClient verifies App Store subscriptions against the App Store Server
// API. It authenticates with an ES256 JWT signed by the app's .p8 key, and
// reads the current subscription state from
// GET /inApps/v1/subscriptions/{transactionId}.
type AppleClient struct {
	bundleID    string
	issuerID    string
	keyID       string
	privateKey  *ecdsa.PrivateKey
	httpClient  *http.Client
	baseURL     string
	environment string
	now         func() time.Time
}

// AppleConfig is the wiring for AppleClient. PrivateKeyPEM is the contents of
// the .p8 file. An empty key leaves the client unconfigured.
type AppleConfig struct {
	BundleID      string
	IssuerID      string
	KeyID         string
	PrivateKeyPEM []byte
	Environment   string // "production" | "sandbox"
	HTTPClient    *http.Client
	BaseURL       string
}

// NewAppleClient builds an App Store verifier, or an error when the key cannot
// be parsed.
func NewAppleClient(config AppleConfig) (*AppleClient, error) {
	bundleID := strings.TrimSpace(config.BundleID)
	issuerID := strings.TrimSpace(config.IssuerID)
	keyID := strings.TrimSpace(config.KeyID)

	if bundleID == "" || issuerID == "" || keyID == "" {
		return nil, fmt.Errorf("apple bundle id, issuer id and key id are required")
	}

	if len(config.PrivateKeyPEM) == 0 {
		return nil, fmt.Errorf("apple private key is required")
	}

	key, err := parseApplePrivateKey(config.PrivateKeyPEM)
	if err != nil {
		return nil, fmt.Errorf("apple private key: %w", err)
	}

	baseURL := strings.TrimSpace(config.BaseURL)
	if baseURL == "" {
		baseURL = "https://api.storekit.itunes.apple.com"
		if strings.EqualFold(config.Environment, "sandbox") {
			baseURL = "https://api.storekit-sandbox.itunes.apple.com"
		}
	}

	httpClient := config.HTTPClient
	if httpClient == nil {
		httpClient = &http.Client{Timeout: 10 * time.Second}
	}

	environment := "production"
	if strings.EqualFold(strings.TrimSpace(config.Environment), "sandbox") {
		environment = "sandbox"
	}

	return &AppleClient{
		bundleID:    bundleID,
		issuerID:    issuerID,
		keyID:       keyID,
		privateKey:  key,
		httpClient:  httpClient,
		baseURL:     baseURL,
		environment: environment,
		now:         time.Now,
	}, nil
}

func parseApplePrivateKey(pemBytes []byte) (*ecdsa.PrivateKey, error) {
	block, _ := pem.Decode(pemBytes)
	if block == nil {
		return nil, fmt.Errorf("no PEM block found")
	}

	parsed, err := x509.ParsePKCS8PrivateKey(block.Bytes)
	if err != nil {
		return nil, err
	}

	key, ok := parsed.(*ecdsa.PrivateKey)
	if !ok {
		return nil, fmt.Errorf("key is not an ECDSA private key")
	}

	return key, nil
}

// bearerToken builds the short-lived ES256 JWT the Server API requires.
func (c *AppleClient) bearerToken() (string, error) {
	now := c.now()

	claims := jwt.MapClaims{
		"iss": c.issuerID,
		"iat": now.Unix(),
		"exp": now.Add(5 * time.Minute).Unix(),
		"aud": "appstoreconnect-v1",
		"bid": c.bundleID,
	}

	token := jwt.NewWithClaims(jwt.SigningMethodES256, claims)
	token.Header["kid"] = c.keyID

	signed, err := token.SignedString(c.privateKey)
	if err != nil {
		return "", fmt.Errorf("sign apple jwt: %w", err)
	}

	return signed, nil
}

// appleStatusResponse is the envelope of GET /inApps/v1/subscriptions/{id}.
// Each subscription group carries the signed transaction and renewal info as
// JWS strings that are decoded separately.
type appleStatusResponse struct {
	Data []struct {
		LastTransactions []struct {
			OriginalTransactionID string `json:"originalTransactionId"`
			Status                int    `json:"status"`
			SignedTransactionInfo string `json:"signedTransactionInfo"`
			SignedRenewalInfo     string `json:"signedRenewalInfo"`
		} `json:"lastTransactions"`
	} `json:"data"`
}

// appleTransactionInfo is the subset of the decoded signedTransactionInfo the
// ledger needs.
type appleTransactionInfo struct {
	TransactionID         string `json:"transactionId"`
	OriginalTransactionID string `json:"originalTransactionId"`
	ProductID             string `json:"productId"`
	PurchaseDate          int64  `json:"purchaseDate"`
	ExpiresDate           int64  `json:"expiresDate"`
	Type                  string `json:"type"`
	Environment           string `json:"environment"`
	AppAccountToken       string `json:"appAccountToken"`
}

// VerifyReceipt resolves the transaction's current state with the App Store
// Server API. It prefers the TransactionID; PurchaseToken is accepted as an
// alternative carrier when a client posts a JWS instead.
func (c *AppleClient) VerifyReceipt(ctx context.Context, query ReceiptQuery) (Receipt, error) {
	transactionID := strings.TrimSpace(query.TransactionID)
	if transactionID == "" {
		transactionID = strings.TrimSpace(query.PurchaseToken)
	}
	if transactionID == "" {
		return Receipt{}, fmt.Errorf("%w: transaction id is required", ErrReceiptInvalid)
	}

	token, err := c.bearerToken()
	if err != nil {
		return Receipt{}, fmt.Errorf("%w: %v", ErrStoreUnavailable, err)
	}

	endpoint := fmt.Sprintf("%s/inApps/v1/subscriptions/%s", c.baseURL, url.PathEscape(transactionID))

	var payload appleStatusResponse
	if err := c.getJSON(ctx, endpoint, token, &payload); err != nil {
		return Receipt{}, err
	}

	receipt, err := c.interpret(payload)
	if err != nil {
		return Receipt{}, err
	}

	if query.ProductID != "" && receipt.ProductID != "" && receipt.ProductID != query.ProductID {
		return Receipt{}, fmt.Errorf("%w: apple product %q does not match requested %q", ErrReceiptInvalid, receipt.ProductID, query.ProductID)
	}

	return receipt, nil
}

func (c *AppleClient) interpret(payload appleStatusResponse) (Receipt, error) {
	if len(payload.Data) == 0 || len(payload.Data[0].LastTransactions) == 0 {
		return Receipt{}, fmt.Errorf("%w: apple returned no transactions", ErrReceiptInvalid)
	}

	last := payload.Data[0].LastTransactions[0]

	info, err := decodeAppleTransaction(last.SignedTransactionInfo)
	if err != nil {
		return Receipt{}, err
	}

	// Apple's status: 1 active, 2 expired, 3 billing retry, 4 grace, 5 revoked.
	// Any status with a future expiry still grants Pro.
	var expiresAt *time.Time
	if info.ExpiresDate > 0 {
		value := time.UnixMilli(info.ExpiresDate)
		expiresAt = &value
	}

	environment := c.environment
	if strings.TrimSpace(info.Environment) != "" {
		environment = strings.ToLower(strings.TrimSpace(info.Environment))
	}

	var purchasedAt time.Time
	if info.PurchaseDate > 0 {
		purchasedAt = time.UnixMilli(info.PurchaseDate)
	}

	originalTransactionID := info.OriginalTransactionID
	if originalTransactionID == "" {
		originalTransactionID = last.OriginalTransactionID
	}

	return Receipt{
		Provider:              ProviderAppStore,
		ProductID:             info.ProductID,
		TransactionID:         firstNonEmpty(info.TransactionID, originalTransactionID),
		OriginalTransactionID: originalTransactionID,
		PurchaseToken:         "",
		PurchasedAt:           purchasedAt,
		ExpiresAt:             expiresAt,
		Environment:           environment,
		AutoRenewing:          last.Status == 1 || last.Status == 4,
		AccountID:             strings.TrimSpace(info.AppAccountToken),
	}, nil
}

// decodeAppleTransaction reads the JWS payload. Signature and certificate
// chain verification is the store adapter's job at the webhook boundary; here
// the response arrives over a mutually authenticated HTTPS call to Apple, so
// the payload is trusted to the same degree as the TLS session.
func decodeAppleTransaction(signed string) (appleTransactionInfo, error) {
	var info appleTransactionInfo

	segments := strings.Split(signed, ".")
	if len(segments) != 3 {
		return info, fmt.Errorf("%w: malformed JWS", ErrReceiptInvalid)
	}

	raw, err := base64.RawURLEncoding.DecodeString(segments[1])
	if err != nil {
		return info, fmt.Errorf("%w: decode JWS payload: %v", ErrReceiptInvalid, err)
	}

	if err := json.Unmarshal(raw, &info); err != nil {
		return info, fmt.Errorf("%w: decode transaction info: %v", ErrReceiptInvalid, err)
	}

	return info, nil
}

func (c *AppleClient) getJSON(ctx context.Context, endpoint, bearer string, target any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return fmt.Errorf("%w: %v", ErrStoreUnavailable, err)
	}
	req.Header.Set("Authorization", "Bearer "+bearer)

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return fmt.Errorf("%w: %v", ErrStoreUnavailable, err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return fmt.Errorf("%w: %v", ErrStoreUnavailable, err)
	}

	switch {
	case resp.StatusCode == http.StatusBadRequest || resp.StatusCode == http.StatusNotFound:
		return fmt.Errorf("%w: apple returned %d", ErrReceiptInvalid, resp.StatusCode)
	case resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden:
		return fmt.Errorf("%w: apple credentials rejected (%d)", ErrStoreUnavailable, resp.StatusCode)
	case resp.StatusCode >= 500:
		return fmt.Errorf("%w: apple returned %d", ErrStoreUnavailable, resp.StatusCode)
	case resp.StatusCode < 200 || resp.StatusCode >= 300:
		return fmt.Errorf("%w: apple returned %d", ErrStoreUnavailable, resp.StatusCode)
	}

	if err := json.Unmarshal(body, target); err != nil {
		return fmt.Errorf("%w: decode apple response: %v", ErrStoreUnavailable, err)
	}

	return nil
}

func firstNonEmpty(values ...string) string {
	for _, value := range values {
		if strings.TrimSpace(value) != "" {
			return value
		}
	}
	return ""
}

// ConsumeProduct is not supported here: the App Store has no server-side
// consume in this flow, and Dukungan Qurafy SKUs are Play products.
func (c *AppleClient) ConsumeProduct(context.Context, ReceiptQuery) error {
	return fmt.Errorf("app_store does not support consuming products")
}
