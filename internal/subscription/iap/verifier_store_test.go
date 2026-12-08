package iap_test

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"errors"
	"math/big"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"qurafy-services/internal/subscription/iap"
)

func TestMultiVerifier_RoutesByProvider(t *testing.T) {
	playVerifier := &stubVerifier{err: nil}
	appleVerifier := &stubVerifier{err: iap.ErrUnsigned}

	multi := iap.NewMultiVerifier(map[string]iap.Verifier{
		iap.ProviderPlayStore: playVerifier,
		iap.ProviderAppStore:  appleVerifier,
	})

	req := httptest.NewRequest(http.MethodPost, "/", nil)

	if err := multi.Verify(iap.ProviderPlayStore, req, nil); err != nil {
		t.Errorf("play should pass: %v", err)
	}
	if err := multi.Verify(iap.ProviderAppStore, req, nil); !errors.Is(err, iap.ErrUnsigned) {
		t.Errorf("apple should reject: %v", err)
	}
	if err := multi.Verify("epic", req, nil); !errors.Is(err, iap.ErrUnconfigured) {
		t.Errorf("unknown provider should be unconfigured: %v", err)
	}
}

const testPushServiceAccount = "push@example.iam.gserviceaccount.com"

// oidcToken builds the three-segment token shape the verifier reads. The test
// validator skips the signature; only the claims are relevant here.
func oidcToken(email string, verified bool) string {
	payload, _ := json.Marshal(map[string]any{
		"email":          email,
		"email_verified": verified,
	})

	return "header." + base64.RawURLEncoding.EncodeToString(payload) + ".signature"
}

func TestPlayOIDCVerifier_RejectsMissingBearer(t *testing.T) {
	verifier := iap.NewPlayOIDCVerifier("https://example.com/webhook", "", testPushServiceAccount)

	req := httptest.NewRequest(http.MethodPost, "/", nil)
	if err := verifier.Verify(iap.ProviderPlayStore, req, nil); !errors.Is(err, iap.ErrUnsigned) {
		t.Errorf("expected ErrUnsigned, got %v", err)
	}
}

func TestPlayOIDCVerifier_EmptyAudienceIsUnconfigured(t *testing.T) {
	verifier := iap.NewPlayOIDCVerifier("", "", testPushServiceAccount)

	req := httptest.NewRequest(http.MethodPost, "/", nil)
	req.Header.Set("Authorization", "Bearer whatever")

	if err := verifier.Verify(iap.ProviderPlayStore, req, nil); !errors.Is(err, iap.ErrUnconfigured) {
		t.Errorf("expected ErrUnconfigured, got %v", err)
	}
}

func TestPlayOIDCVerifier_AcceptsValidatedToken(t *testing.T) {
	verifier := iap.NewPlayOIDCVerifier("https://example.com/webhook", "", testPushServiceAccount)
	token := oidcToken(testPushServiceAccount, true)
	verifier.SetValidatorForTest(func(_ context.Context, presented, audience string) error {
		if presented != token || audience != "https://example.com/webhook" {
			return errors.New("unexpected token or audience")
		}
		return nil
	})

	req := httptest.NewRequest(http.MethodPost, "/", nil)
	req.Header.Set("Authorization", "Bearer "+token)

	if err := verifier.Verify(iap.ProviderPlayStore, req, nil); err != nil {
		t.Errorf("expected the token to pass, got %v", err)
	}
}

func TestPlayOIDCVerifier_RejectsWrongOrUnverifiedSender(t *testing.T) {
	cases := map[string]string{
		"another service account": oidcToken("other@example.iam.gserviceaccount.com", true),
		"unverified email":        oidcToken(testPushServiceAccount, false),
	}

	for name, token := range cases {
		t.Run(name, func(t *testing.T) {
			verifier := iap.NewPlayOIDCVerifier("https://example.com/webhook", "", testPushServiceAccount)
			verifier.SetValidatorForTest(func(context.Context, string, string) error { return nil })

			req := httptest.NewRequest(http.MethodPost, "/", nil)
			req.Header.Set("Authorization", "Bearer "+token)

			if err := verifier.Verify(iap.ProviderPlayStore, req, nil); !errors.Is(err, iap.ErrUnsigned) {
				t.Fatalf("expected ErrUnsigned, got %v", err)
			}
		})
	}
}

func TestAppleNotificationVerifier_RejectsWithoutRoots(t *testing.T) {
	verifier, err := iap.NewAppleNotificationVerifier(nil, "")
	if err != nil {
		t.Fatalf("build verifier: %v", err)
	}

	if err := verifier.Verify(iap.ProviderAppStore, nil, []byte(`{"signedPayload":"a.b.c"}`)); !errors.Is(err, iap.ErrUnconfigured) {
		t.Errorf("expected ErrUnconfigured without roots, got %v", err)
	}
}

func TestAppleNotificationVerifier_VerifiesSignedPayload(t *testing.T) {
	rootPEM, leafKey := makeAppleTestChain(t)

	verifier, err := iap.NewAppleNotificationVerifier(rootPEM, "")
	if err != nil {
		t.Fatalf("build verifier: %v", err)
	}
	// The test chain's leaf is self-signed under our root, so the chain check is
	// stubbed to accept it; the signature check runs for real.
	verifier.SetChainVerifierForTest(func(*x509.Certificate, []*x509.Certificate) error { return nil })

	signed := signAppleJWS(t, leafKey, `{"notificationType":"DID_RENEW"}`)

	body, _ := json.Marshal(map[string]string{"signedPayload": signed})
	if err := verifier.Verify(iap.ProviderAppStore, nil, body); err != nil {
		t.Fatalf("expected the signed payload to verify, got %v", err)
	}
}

func TestAppleNotificationVerifier_RejectsTamperedPayload(t *testing.T) {
	rootPEM, leafKey := makeAppleTestChain(t)

	verifier, _ := iap.NewAppleNotificationVerifier(rootPEM, "")
	verifier.SetChainVerifierForTest(func(*x509.Certificate, []*x509.Certificate) error { return nil })

	// Sign one payload, then present a different one with the same signature.
	signed := signAppleJWS(t, leafKey, `{"notificationType":"DID_RENEW"}`)
	segments := splitJWS(signed)
	tampered := segments[0] + "." + base64.RawURLEncoding.EncodeToString([]byte(`{"notificationType":"REFUND"}`)) + "." + segments[2]

	body, _ := json.Marshal(map[string]string{"signedPayload": tampered})
	if err := verifier.Verify(iap.ProviderAppStore, nil, body); !errors.Is(err, iap.ErrUnsigned) {
		t.Fatalf("expected a tampered payload to be rejected, got %v", err)
	}
}

type stubVerifier struct{ err error }

func (s *stubVerifier) Verify(string, *http.Request, []byte) error { return s.err }

// TestAppleNotificationVerifier_BindsBundleID guards that a validly signed
// notification is only accepted when its payload names this app's bundle. The
// signature and chain are genuine here; only the bundleId differs, which is
// exactly the case a signature check alone would let through.
func TestAppleNotificationVerifier_BindsBundleID(t *testing.T) {
	rootPEM, leafKey := makeAppleTestChain(t)

	cases := []struct {
		name     string
		bundleID string
		payload  string
		wantErr  bool
	}{
		{
			name:     "matching bundle is accepted",
			bundleID: "com.qurafy.app",
			payload:  `{"notificationType":"DID_RENEW","data":{"bundleId":"com.qurafy.app"}}`,
		},
		{
			name:     "another app's bundle is rejected",
			bundleID: "com.qurafy.app",
			payload:  `{"notificationType":"DID_RENEW","data":{"bundleId":"com.other.app"}}`,
			wantErr:  true,
		},
		{
			name:     "missing bundle is rejected when a bundle is required",
			bundleID: "com.qurafy.app",
			payload:  `{"notificationType":"DID_RENEW"}`,
			wantErr:  true,
		},
		{
			name:     "empty configured bundle disables the check",
			bundleID: "",
			payload:  `{"notificationType":"DID_RENEW","data":{"bundleId":"anything"}}`,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			verifier, err := iap.NewAppleNotificationVerifier(rootPEM, tc.bundleID)
			if err != nil {
				t.Fatalf("build verifier: %v", err)
			}
			verifier.SetChainVerifierForTest(func(*x509.Certificate, []*x509.Certificate) error { return nil })

			signed := signAppleJWS(t, leafKey, tc.payload)

			body, _ := json.Marshal(map[string]string{"signedPayload": signed})
			err = verifier.Verify(iap.ProviderAppStore, nil, body)

			if tc.wantErr && err == nil {
				t.Fatal("expected the notification to be rejected, got nil")
			}
			if !tc.wantErr && err != nil {
				t.Fatalf("expected the notification to be accepted, got %v", err)
			}
		})
	}
}

// TestPlayOIDCVerifier_BindsPackageName guards that a Google-signed push is only
// accepted when its developer notification names this app's package. The OIDC
// token is stubbed to pass, so only the package binding decides the outcome.
func TestPlayOIDCVerifier_BindsPackageName(t *testing.T) {
	envelope := func(packageName string) []byte {
		inner := `{"packageName":"` + packageName + `","subscriptionNotification":{"version":"1.0","notificationType":2,"purchaseToken":"tok"}}`
		wrapped, _ := json.Marshal(map[string]any{
			"message": map[string]string{
				"messageId": "msg-1",
				"data":      base64.StdEncoding.EncodeToString([]byte(inner)),
			},
		})

		return wrapped
	}

	cases := []struct {
		name        string
		packageName string
		body        []byte
		wantErr     bool
	}{
		{"matching package is accepted", "com.qurafy.app", envelope("com.qurafy.app"), false},
		{"another package is rejected", "com.qurafy.app", envelope("com.other.app"), true},
		{"missing package is rejected when required", "com.qurafy.app", []byte(`{"message":{"data":""}}`), true},
		{"empty configured package disables the check", "", envelope("com.other.app"), false},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			verifier := iap.NewPlayOIDCVerifier("https://example.com/webhook", tc.packageName, testPushServiceAccount)
			verifier.SetValidatorForTest(func(context.Context, string, string) error { return nil })

			req := httptest.NewRequest(http.MethodPost, "/", nil)
			req.Header.Set("Authorization", "Bearer "+oidcToken(testPushServiceAccount, true))

			err := verifier.Verify(iap.ProviderPlayStore, req, tc.body)

			if tc.wantErr && err == nil {
				t.Fatal("expected the notification to be rejected, got nil")
			}
			if !tc.wantErr && err != nil {
				t.Fatalf("expected the notification to be accepted, got %v", err)
			}
		})
	}
}

func splitJWS(signed string) [3]string {
	var out [3]string
	start := 0
	idx := 0
	for i := 0; i < len(signed); i++ {
		if signed[i] == '.' {
			out[idx] = signed[start:i]
			idx++
			start = i + 1
		}
	}
	out[idx] = signed[start:]
	return out
}

// signAppleJWS builds a real ES256 JWS over the payload, with the leaf
// certificate in the x5c header, so the verifier's signature check is exercised.
func signAppleJWS(t *testing.T, key *ecdsa.PrivateKey, payload string) string {
	t.Helper()

	header := map[string]any{"alg": "ES256", "x5c": []string{leafCertB64}}
	headerJSON, _ := json.Marshal(header)

	headerSegment := base64.RawURLEncoding.EncodeToString(headerJSON)
	payloadSegment := base64.RawURLEncoding.EncodeToString([]byte(payload))
	signingInput := headerSegment + "." + payloadSegment

	digest := sha256.Sum256([]byte(signingInput))
	r, s, err := ecdsa.Sign(rand.Reader, key, digest[:])
	if err != nil {
		t.Fatalf("sign: %v", err)
	}

	rBytes := r.Bytes()
	sBytes := s.Bytes()
	signature := make([]byte, 64)
	copy(signature[32-len(rBytes):32], rBytes)
	copy(signature[64-len(sBytes):], sBytes)

	return signingInput + "." + base64.RawURLEncoding.EncodeToString(signature)
}

// leafCertB64 is set by makeAppleTestChain; the JWS header must carry the exact
// certificate whose key signed it.
var leafCertB64 string

func makeAppleTestChain(t *testing.T) ([]byte, *ecdsa.PrivateKey) {
	t.Helper()

	rootKey, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	rootTemplate := &x509.Certificate{
		SerialNumber:          big.NewInt(1),
		Subject:               pkix.Name{CommonName: "Test Root CA"},
		NotBefore:             time.Now().Add(-time.Hour),
		NotAfter:              time.Now().Add(24 * time.Hour),
		IsCA:                  true,
		KeyUsage:              x509.KeyUsageCertSign | x509.KeyUsageDigitalSignature,
		BasicConstraintsValid: true,
	}
	rootDER, _ := x509.CreateCertificate(rand.Reader, rootTemplate, rootTemplate, &rootKey.PublicKey, rootKey)
	rootCert, _ := x509.ParseCertificate(rootDER)

	leafKey, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	leafTemplate := &x509.Certificate{
		SerialNumber: big.NewInt(2),
		Subject:      pkix.Name{CommonName: "Test Leaf"},
		NotBefore:    time.Now().Add(-time.Hour),
		NotAfter:     time.Now().Add(24 * time.Hour),
		KeyUsage:     x509.KeyUsageDigitalSignature,
	}
	leafDER, _ := x509.CreateCertificate(rand.Reader, leafTemplate, rootCert, &leafKey.PublicKey, rootKey)

	leafCertB64 = base64.StdEncoding.EncodeToString(leafDER)

	rootPEM := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: rootDER})
	return rootPEM, leafKey
}
