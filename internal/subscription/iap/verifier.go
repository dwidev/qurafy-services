// Package iap verifies the authenticity of an in-app-purchase notification
// before any of it is allowed to change a reader's entitlement.
//
// The seam exists ahead of the real store integrations (Google Play Developer
// API, Apple verifyReceipt) so the webhook is not a blank cheque in the
// meantime. Every provider goes through a Verifier; the interim implementation
// is a shared-secret HMAC, and swapping it for a real store call later touches
// only this package.
package iap

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"net/http"
	"strings"
)

// ErrUnsigned reports a request whose signature is missing or does not match.
// It is deliberately one error for both cases: telling a caller which of the
// two failed would help someone probing for a valid signature.
var ErrUnsigned = errors.New("in-app purchase notification is not signed with a known secret")

// ErrUnconfigured reports a provider that has no secret wired. Rejecting is the
// safe default: an unconfigured provider must never be trusted, or the store
// with no credentials becomes an open door.
var ErrUnconfigured = errors.New("in-app purchase provider is not configured")

// Verifier checks that a notification genuinely came from the store it claims.
type Verifier interface {
	// Verify returns nil when the request is authentic for the named provider,
	// and ErrUnsigned (or a wrapped error) when it is not. body is the raw
	// request body, already read, because the signature covers the exact bytes.
	// provider is passed in rather than sniffed from the path so the check does
	// not depend on which router populated the request.
	Verify(provider string, r *http.Request, body []byte) error
}

// SignatureHeader is where the store (or, for now, the store adapter) puts the
// HMAC-SHA256 hex digest of the raw body, keyed by the provider's secret.
const SignatureHeader = "X-Qurafy-Signature"

// Provider names. They match entity.Provider so the webhook path, the secret
// lookup, and the stored row all agree on one spelling.
const (
	ProviderPlayStore = "play_store"
	ProviderAppStore  = "app_store"
)

// HMACVerifier is the interim guard: a shared secret per provider. It is not a
// replacement for checking a receipt with the store — it only proves the caller
// knows the secret — but it closes the door on an unauthenticated caller
// minting itself a subscription.
type HMACVerifier struct {
	secrets map[string][]byte
}

// NewHMACVerifier builds a verifier from provider name to secret. An empty
// secret is treated as "not configured" rather than as a valid key, so a blank
// environment variable cannot silently accept an empty signature.
func NewHMACVerifier(secrets map[string]string) *HMACVerifier {
	compiled := make(map[string][]byte, len(secrets))
	for provider, secret := range secrets {
		trimmed := strings.TrimSpace(secret)
		if trimmed == "" {
			continue
		}

		compiled[strings.TrimSpace(provider)] = []byte(trimmed)
	}

	return &HMACVerifier{secrets: compiled}
}

// Verify checks the HMAC-SHA256 signature over the raw body.
func (v *HMACVerifier) Verify(provider string, r *http.Request, body []byte) error {
	secret, ok := v.secrets[strings.TrimSpace(provider)]
	if !ok {
		return ErrUnconfigured
	}

	presented := strings.TrimSpace(r.Header.Get(SignatureHeader))
	if presented == "" {
		return ErrUnsigned
	}

	provided, err := hex.DecodeString(presented)
	if err != nil {
		return ErrUnsigned
	}

	mac := hmac.New(sha256.New, secret)
	mac.Write(body)

	if !hmac.Equal(provided, mac.Sum(nil)) {
		return ErrUnsigned
	}

	return nil
}
