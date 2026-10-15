package iap_test

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"qurafy-services/internal/subscription/iap"
)

func sign(secret string, body []byte) string {
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write(body)

	return hex.EncodeToString(mac.Sum(nil))
}

func newRequest(body []byte, signature string) *http.Request {
	req := httptest.NewRequest(http.MethodPost, "/api/v1/subscriptions/webhook/play_store", nil)
	if signature != "" {
		req.Header.Set(iap.SignatureHeader, signature)
	}

	return req
}

func TestHMACVerifier_Accept(t *testing.T) {
	body := []byte(`{"eventId":"evt-1"}`)
	verifier := iap.NewHMACVerifier(map[string]string{
		iap.ProviderPlayStore: "play-secret",
		iap.ProviderAppStore:  "apple-secret",
	})

	req := newRequest(body, sign("play-secret", body))
	if err := verifier.Verify(iap.ProviderPlayStore, req, body); err != nil {
		t.Fatalf("expected a valid signature to pass, got %v", err)
	}
}

func TestHMACVerifier_Reject(t *testing.T) {
	body := []byte(`{"eventId":"evt-1"}`)

	cases := []struct {
		name      string
		provider  string
		signature string
		want      error
	}{
		{
			name:      "wrong secret",
			provider:  iap.ProviderPlayStore,
			signature: sign("not-the-secret", body),
			want:      iap.ErrUnsigned,
		},
		{
			name:      "missing signature header",
			provider:  iap.ProviderPlayStore,
			signature: "",
			want:      iap.ErrUnsigned,
		},
		{
			name:      "malformed hex signature",
			provider:  iap.ProviderPlayStore,
			signature: "not-hex",
			want:      iap.ErrUnsigned,
		},
		{
			name:      "unknown provider",
			provider:  "epic_games",
			signature: sign("play-secret", body),
			want:      iap.ErrUnconfigured,
		},
	}

	verifier := iap.NewHMACVerifier(map[string]string{
		iap.ProviderPlayStore: "play-secret",
	})

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			req := newRequest(body, tc.signature)
			err := verifier.Verify(tc.provider, req, body)
			if !errors.Is(err, tc.want) {
				t.Fatalf("expected %v, got %v", tc.want, err)
			}
		})
	}
}

// A blank secret is a misconfiguration, not an accepted empty key: it must
// behave as an unconfigured provider rather than let an empty signature pass.
func TestHMACVerifier_BlankSecretIsUnconfigured(t *testing.T) {
	body := []byte(`{}`)
	verifier := iap.NewHMACVerifier(map[string]string{
		iap.ProviderPlayStore: "   ",
	})

	req := newRequest(body, "")
	if err := verifier.Verify(iap.ProviderPlayStore, req, body); !errors.Is(err, iap.ErrUnconfigured) {
		t.Fatalf("expected ErrUnconfigured for a blank secret, got %v", err)
	}
}

// The signature covers the raw bytes, so a body that was tampered with after
// signing must be rejected.
func TestHMACVerifier_BodyTamper(t *testing.T) {
	original := []byte(`{"eventId":"evt-1","payload":{"userId":"attacker"}}`)
	tampered := []byte(`{"eventId":"evt-1","payload":{"userId":"victim"}}`)

	verifier := iap.NewHMACVerifier(map[string]string{
		iap.ProviderPlayStore: "play-secret",
	})

	req := newRequest(tampered, sign("play-secret", original))
	if err := verifier.Verify(iap.ProviderPlayStore, req, tampered); !errors.Is(err, iap.ErrUnsigned) {
		t.Fatalf("expected ErrUnsigned for a tampered body, got %v", err)
	}
}
