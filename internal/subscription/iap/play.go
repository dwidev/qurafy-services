package iap

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"golang.org/x/oauth2"
	"golang.org/x/oauth2/google"
)

// PlayClient verifies Google Play subscriptions against the Play Developer API.
//
// It talks to purchases.subscriptionsv2.get for the subscription state and
// purchases.subscriptions.acknowledge to confirm the purchase. Acknowledgement
// is mandatory: Play auto-refunds any purchase not acknowledged within three
// days, so the first successful verification acknowledges as well as records.
type PlayClient struct {
	packageName string
	httpClient  *http.Client
	// baseURL is the API root; it is a field so a test can point the client at a
	// local server instead of Google.
	baseURL string
}

// PlayConfig is the wiring for PlayClient. ServiceAccountJSON is the raw JSON
// of a service account with the androidpublisher scope; an empty value leaves
// the client unconfigured and it must not be registered.
type PlayConfig struct {
	PackageName        string
	ServiceAccountJSON []byte
	// HTTPClient, when set, is used as-is (tests). Otherwise one is built from
	// the service account.
	HTTPClient *http.Client
	BaseURL    string
}

// NewPlayClient builds a Play verifier, or an error when the service account
// cannot be parsed. The caller decides whether an unconfigured provider is a
// startup failure (see config validation).
func NewPlayClient(ctx context.Context, config PlayConfig) (*PlayClient, error) {
	packageName := strings.TrimSpace(config.PackageName)
	if packageName == "" {
		return nil, fmt.Errorf("play package name is required")
	}

	baseURL := strings.TrimSpace(config.BaseURL)
	if baseURL == "" {
		baseURL = "https://androidpublisher.googleapis.com/androidpublisher/v3"
	}

	httpClient := config.HTTPClient
	if httpClient == nil {
		if len(config.ServiceAccountJSON) == 0 {
			return nil, fmt.Errorf("play service account json is required")
		}

		creds, err := google.CredentialsFromJSON(ctx, config.ServiceAccountJSON, "https://www.googleapis.com/auth/androidpublisher")
		if err != nil {
			return nil, fmt.Errorf("play service account: %w", err)
		}

		httpClient = oauth2.NewClient(ctx, creds.TokenSource)
	}

	return &PlayClient{packageName: packageName, httpClient: httpClient, baseURL: baseURL}, nil
}

// playSubscriptionV2 mirrors the fields of purchases.subscriptionsv2.get that
// the ledger needs. Only a subset is decoded; the API returns much more.
type playSubscriptionV2 struct {
	SubscriptionState   string    `json:"subscriptionState"`
	StartTime           string    `json:"startTime"`
	LinkedPurchaseToken string    `json:"linkedPurchaseToken"`
	TestPurchase        *struct{} `json:"testPurchase"`
	ExternalAccountIDs  *struct {
		ObfuscatedExternalAccountID string `json:"obfuscatedExternalAccountId"`
	} `json:"externalAccountIdentifiers"`
	LineItems []struct {
		ProductID        string `json:"productId"`
		ExpiryTime       string `json:"expiryTime"`
		AutoRenewingPlan *struct {
			AutoRenewEnabled bool `json:"autoRenewEnabled"`
		} `json:"autoRenewingPlan"`
		// OfferDetails records the offer the subscription was bought with. Play
		// keeps it attached after the offer ends, so it cannot say whether the
		// reader is on a trial right now.
		OfferDetails *struct {
			OfferID string `json:"offerId"`
		} `json:"offerDetails"`
		// OfferPhase is the phase running right now. Only freeTrial is a trial;
		// basePrice and introductoryPrice are paid periods.
		OfferPhase *struct {
			FreeTrial *struct{} `json:"freeTrial"`
		} `json:"offerPhase"`
	} `json:"lineItems"`
	AcknowledgementState string `json:"acknowledgementState"`
}

// VerifyReceipt checks a Play purchase token. It returns ErrReceiptInvalid when
// Play rejects the token and ErrStoreUnavailable when the API cannot be
// reached, so the caller can tell the reader's mistake from ours.
func (c *PlayClient) VerifyReceipt(ctx context.Context, query ReceiptQuery) (Receipt, error) {
	if strings.TrimSpace(query.PurchaseToken) == "" {
		return Receipt{}, fmt.Errorf("%w: purchase token is required", ErrReceiptInvalid)
	}

	if query.ProductType == ProductTypeOneTime {
		return c.verifyOneTimeProduct(ctx, query)
	}

	endpoint := fmt.Sprintf("%s/applications/%s/purchases/subscriptionsv2/tokens/%s",
		c.baseURL, url.PathEscape(c.packageName), url.PathEscape(query.PurchaseToken))

	var payload playSubscriptionV2
	if err := c.getJSON(ctx, endpoint, &payload); err != nil {
		return Receipt{}, err
	}

	state, autoRenewing, expiry, productID, err := payload.interpret()
	if err != nil {
		return Receipt{}, err
	}

	ackPending := false
	if payload.AcknowledgementState == "ACKNOWLEDGEMENT_STATE_PENDING" && productID != "" {
		if ackErr := c.acknowledge(ctx, query.PurchaseToken, productID); ackErr != nil {
			// The purchase is real; refusing it would leave a paid reader with
			// nothing. Record it and retry the acknowledgement on the next verify
			// or RTDN, before Play's three-day refund window closes.
			ackPending = true
		}
	}

	startedAt := time.Now()
	if strings.TrimSpace(payload.StartTime) != "" {
		if parsed, err := time.Parse(time.RFC3339, payload.StartTime); err == nil {
			startedAt = parsed
		}
	}

	environment := "production"
	if payload.TestPurchase != nil {
		environment = "sandbox"
	}

	return Receipt{
		Provider:              ProviderPlayStore,
		ProductID:             productID,
		TransactionID:         query.PurchaseToken,
		OriginalTransactionID: query.PurchaseToken,
		PurchaseToken:         query.PurchaseToken,
		PurchasedAt:           startedAt,
		ExpiresAt:             expiry,
		Environment:           environment,
		AutoRenewing:          autoRenewing,
		State:                 state,
		LinkedPurchaseToken:   strings.TrimSpace(payload.LinkedPurchaseToken),
		AckPending:            ackPending,
		TrialPeriod:           payload.onTrialPeriod(),
		AccountID:             playAccountID(payload.ExternalAccountIDs),
	}, nil
}

// playProductPurchase mirrors the fields of purchases.products.get that the
// ledger needs. The API returns much more.
type playProductPurchase struct {
	PurchaseState        int    `json:"purchaseState"`
	AcknowledgementState int    `json:"acknowledgementState"`
	OrderID              string `json:"orderId"`
	PurchaseTimeMillis   string `json:"purchaseTimeMillis"`
	ObfuscatedAccountID  string `json:"obfuscatedExternalAccountId"`
	// PurchaseType is only set outside the standard purchase flow: 0 test,
	// 1 promo, 2 rewarded. Absent means a normal purchase.
	PurchaseType *int `json:"purchaseType"`
}

// verifyOneTimeProduct checks a non-renewing product through
// purchases.products, a different API from subscriptionsv2. Such a purchase has
// no expiry: the receipt is active until the store voides it.
func (c *PlayClient) verifyOneTimeProduct(ctx context.Context, query ReceiptQuery) (Receipt, error) {
	endpoint := fmt.Sprintf("%s/applications/%s/purchases/products/%s/tokens/%s",
		c.baseURL, url.PathEscape(c.packageName), url.PathEscape(query.ProductID), url.PathEscape(query.PurchaseToken))

	var payload playProductPurchase
	if err := c.getJSON(ctx, endpoint, &payload); err != nil {
		return Receipt{}, err
	}

	state, err := payload.interpret()
	if err != nil {
		return Receipt{}, err
	}

	ackPending := false
	if state == StateActive && payload.AcknowledgementState == 0 {
		if ackErr := c.acknowledgeProduct(ctx, query.PurchaseToken, query.ProductID); ackErr != nil {
			// The purchase is real; refusing it would take away something the
			// reader paid for. Record it and retry on the next verify.
			ackPending = true
		}
	}

	transactionID := strings.TrimSpace(payload.OrderID)
	if transactionID == "" {
		transactionID = query.PurchaseToken
	}

	environment := "production"
	if payload.PurchaseType != nil && *payload.PurchaseType == 0 {
		environment = "sandbox"
	}

	purchasedAt := time.Now()
	if strings.TrimSpace(payload.PurchaseTimeMillis) != "" {
		if millis, err := strconv.ParseInt(strings.TrimSpace(payload.PurchaseTimeMillis), 10, 64); err == nil {
			purchasedAt = time.UnixMilli(millis)
		}
	}

	return Receipt{
		Provider:      ProviderPlayStore,
		ProductID:     query.ProductID,
		TransactionID: transactionID,
		PurchaseToken: query.PurchaseToken,
		PurchasedAt:   purchasedAt,
		Environment:   environment,
		State:         state,
		AckPending:    ackPending,
		OneTime:       true,
		AccountID:     strings.TrimSpace(payload.ObfuscatedAccountID),
	}, nil
}

// interpret maps Play's product purchase state. Canceled and pending grant no
// entitlement; the caller decides what to store.
func (p playProductPurchase) interpret() (State, error) {
	switch p.PurchaseState {
	case 0:
		return StateActive, nil
	case 1:
		return StateCanceled, nil
	case 2:
		return StatePending, nil
	default:
		return "", fmt.Errorf("%w: unknown product purchase state %d", ErrReceiptInvalid, p.PurchaseState)
	}
}

// onTrialPeriod reports whether the current line item is in a free-trial phase.
// offerDetails survives the trial — Play keeps the purchased offer attached —
// so it only says which offer was bought. offerPhase says what runs now, and
// an introductory price is a paid period, not a trial.
func (p playSubscriptionV2) onTrialPeriod() bool {
	if len(p.LineItems) == 0 {
		return false
	}

	item := p.LineItems[len(p.LineItems)-1]

	return item.OfferPhase != nil && item.OfferPhase.FreeTrial != nil
}

// interpret maps the Play subscription state onto the pieces the ledger stores.
// EXPIRED and CANCELED both mean the subscription no longer grants Pro, but the
// caller decides the stored status from the expiry, so an expired-but-renewing
// grace window is not mistaken for a dead subscription.
func (p playSubscriptionV2) interpret() (State, bool, *time.Time, string, error) {
	if len(p.LineItems) == 0 {
		return "", false, nil, "", fmt.Errorf("%w: no line items in play subscription", ErrReceiptInvalid)
	}

	item := p.LineItems[len(p.LineItems)-1]

	var expiry *time.Time
	if strings.TrimSpace(item.ExpiryTime) != "" {
		parsed, err := time.Parse(time.RFC3339, item.ExpiryTime)
		if err != nil {
			return "", false, nil, "", fmt.Errorf("%w: bad expiry time", ErrReceiptInvalid)
		}
		expiry = &parsed
	}

	autoRenewing := false
	if item.AutoRenewingPlan != nil {
		autoRenewing = item.AutoRenewingPlan.AutoRenewEnabled
	}

	switch p.SubscriptionState {
	case "SUBSCRIPTION_STATE_ACTIVE":
		return StateActive, autoRenewing, expiry, item.ProductID, nil
	case "SUBSCRIPTION_STATE_IN_GRACE_PERIOD":
		return StateGrace, autoRenewing, expiry, item.ProductID, nil
	case "SUBSCRIPTION_STATE_ON_HOLD":
		return StateOnHold, autoRenewing, expiry, item.ProductID, nil
	case "SUBSCRIPTION_STATE_PAUSED":
		return StatePaused, autoRenewing, expiry, item.ProductID, nil
	case "SUBSCRIPTION_STATE_CANCELED":
		// Cancelled means auto-renew is off, not that access ended. The expiry
		// decides whether the reader still has Pro.
		return StateCanceled, autoRenewing, expiry, item.ProductID, nil
	case "SUBSCRIPTION_STATE_EXPIRED", "SUBSCRIPTION_STATE_PENDING_PURCHASE_CANCELED":
		return StateExpired, autoRenewing, expiry, item.ProductID, nil
	case "SUBSCRIPTION_STATE_PENDING":
		return StatePending, autoRenewing, expiry, item.ProductID, nil
	default:
		return "", false, nil, "", fmt.Errorf("%w: unknown subscription state %q", ErrReceiptInvalid, p.SubscriptionState)
	}
}

func (c *PlayClient) acknowledge(ctx context.Context, purchaseToken, productID string) error {
	endpoint := fmt.Sprintf("%s/applications/%s/purchases/subscriptions/%s/tokens/%s:acknowledge",
		c.baseURL, url.PathEscape(c.packageName), url.PathEscape(productID), url.PathEscape(purchaseToken))

	return c.postNoBody(ctx, endpoint)
}

func (c *PlayClient) acknowledgeProduct(ctx context.Context, purchaseToken, productID string) error {
	endpoint := fmt.Sprintf("%s/applications/%s/purchases/products/%s/tokens/%s:acknowledge",
		c.baseURL, url.PathEscape(c.packageName), url.PathEscape(productID), url.PathEscape(purchaseToken))

	return c.postNoBody(ctx, endpoint)
}

// ConsumeProduct marks a consumable one-time purchase as used, which is what
// lets the reader buy the same support SKU again.
func (c *PlayClient) ConsumeProduct(ctx context.Context, query ReceiptQuery) error {
	if strings.TrimSpace(query.PurchaseToken) == "" {
		return fmt.Errorf("%w: purchase token is required", ErrReceiptInvalid)
	}

	endpoint := fmt.Sprintf("%s/applications/%s/purchases/products/%s/tokens/%s:consume",
		c.baseURL, url.PathEscape(c.packageName), url.PathEscape(query.ProductID), url.PathEscape(query.PurchaseToken))

	err := c.postNoBody(ctx, endpoint)
	if err != nil && isAlreadyConsumed(err) {
		// The client SDK consumed it already; treat it as done.
		return fmt.Errorf("%w: %v", ErrAlreadyConsumed, err)
	}

	return err
}

func (c *PlayClient) postNoBody(ctx context.Context, endpoint string) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, nil)
	if err != nil {
		return err
	}

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	if resp.StatusCode >= 200 && resp.StatusCode < 300 {
		return nil
	}

	body, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<16))
	return &playRequestError{Status: resp.StatusCode, Body: strings.TrimSpace(string(body))}
}

// playRequestError keeps the store's status and body so a caller can tell an
// expected refusal (e.g. an already consumed product) from a real failure.
type playRequestError struct {
	Status int
	Body   string
}

func (e *playRequestError) Error() string {
	return fmt.Sprintf("play request status %d: %s", e.Status, e.Body)
}

// isAlreadyConsumed reports Play's refusal when the product was consumed before
// (the in-app purchase SDK auto-consumes by default). That is the end state we
// want, not a failure to retry forever.
//
// Play does not say so: a consumed one-time product answers HTTP 400 with the
// generic body
//
//	{"error":{"code":400,"message":"Invalid Value","errors":[{"reason":"invalid"}]}}
//
// The same body is also used for a token the store does not recognise, so the
// match is only safe where the token was just proven valid: verify has just had
// a 200 from purchases.products.get for it, and the RTDN retry only runs for a
// contribution recorded from such a verify. Checking consumptionState cannot
// help — GET on a consumed one-time product also answers 400 "Invalid Value".
func isAlreadyConsumed(err error) bool {
	var requestErr *playRequestError
	if !errors.As(err, &requestErr) || requestErr.Status != http.StatusBadRequest {
		return false
	}

	body := strings.ToLower(requestErr.Body)
	return strings.Contains(body, "invalid value") ||
		strings.Contains(body, "already been consumed") ||
		strings.Contains(body, "already consumed") ||
		strings.Contains(body, "purchasealreadyconsumed")
}

// PlayErrorDetails exposes the status and raw body a Play request error carries,
// so a caller can log why a call failed without parsing the formatted message.
func PlayErrorDetails(err error) (status int, body string, ok bool) {
	var requestErr *playRequestError
	if !errors.As(err, &requestErr) {
		return 0, "", false
	}

	return requestErr.Status, requestErr.Body, true
}

func (c *PlayClient) getJSON(ctx context.Context, endpoint string, target any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return fmt.Errorf("%w: %v", ErrStoreUnavailable, err)
	}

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
	case resp.StatusCode == http.StatusNotFound || resp.StatusCode == http.StatusBadRequest:
		// Play answers 404/400 for a token it does not recognise: that is a bad
		// receipt, not a service outage.
		return fmt.Errorf("%w: play returned %d", ErrReceiptInvalid, resp.StatusCode)
	case resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden:
		return fmt.Errorf("%w: play credentials rejected (%d)", ErrStoreUnavailable, resp.StatusCode)
	case resp.StatusCode >= 500:
		return fmt.Errorf("%w: play returned %d", ErrStoreUnavailable, resp.StatusCode)
	case resp.StatusCode < 200 || resp.StatusCode >= 300:
		return fmt.Errorf("%w: play returned %d", ErrStoreUnavailable, resp.StatusCode)
	}

	if err := json.Unmarshal(body, target); err != nil {
		return fmt.Errorf("%w: decode play response: %v", ErrStoreUnavailable, err)
	}

	return nil
}

func playAccountID(external *struct {
	ObfuscatedExternalAccountID string `json:"obfuscatedExternalAccountId"`
}) string {
	if external == nil {
		return ""
	}
	return strings.TrimSpace(external.ObfuscatedExternalAccountID)
}
