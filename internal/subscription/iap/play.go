package iap

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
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
	LineItems           []struct {
		ProductID        string `json:"productId"`
		ExpiryTime       string `json:"expiryTime"`
		AutoRenewingPlan *struct {
			AutoRenewEnabled bool `json:"autoRenewEnabled"`
		} `json:"autoRenewingPlan"`
		// OfferDetails is present only while the current period is an offer
		// (our 7-day free trial). Its absence means the reader paid for it.
		OfferDetails *struct {
			OfferID string `json:"offerId"`
		} `json:"offerDetails"`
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
	}, nil
}

// onTrialPeriod reports whether the current line item is still an offer period.
// Play exposes no "free" flag; the offer id is the only durable signal, and our
// catalogue uses an offer solely for the 7-day trial.
func (p playSubscriptionV2) onTrialPeriod() bool {
	if len(p.LineItems) == 0 {
		return false
	}

	item := p.LineItems[len(p.LineItems)-1]

	return item.OfferDetails != nil && strings.TrimSpace(item.OfferDetails.OfferID) != ""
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
	return fmt.Errorf("acknowledge status %d: %s", resp.StatusCode, strings.TrimSpace(string(body)))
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
