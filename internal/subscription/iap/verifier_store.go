package iap

import (
	"context"
	"crypto/ecdsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"math/big"
	"net/http"
	"strings"
)

// ErrNoVerifier reports a provider that has no verifier wired. It is the same
// safe default as ErrUnconfigured: an unconfigured provider must never be
// trusted.
var ErrNoVerifier = errors.New("in-app purchase provider has no verifier")

// MultiVerifier routes a webhook to the verifier for its provider. It replaces
// the single shared-secret guard once the real store verifications are wired.
type MultiVerifier struct {
	verifiers map[string]Verifier
}

// NewMultiVerifier builds a router from provider name to verifier. A provider
// absent from the map is refused with ErrUnconfigured.
func NewMultiVerifier(verifiers map[string]Verifier) *MultiVerifier {
	compiled := make(map[string]Verifier, len(verifiers))
	for provider, verifier := range verifiers {
		if verifier == nil {
			continue
		}
		compiled[strings.TrimSpace(provider)] = verifier
	}

	return &MultiVerifier{verifiers: compiled}
}

// Verify dispatches to the provider's verifier, or reports it unconfigured.
func (m *MultiVerifier) Verify(provider string, r *http.Request, body []byte) error {
	verifier, ok := m.verifiers[strings.TrimSpace(provider)]
	if !ok {
		return ErrUnconfigured
	}

	return verifier.Verify(provider, r, body)
}

// PlayOIDCVerifier verifies the Google-signed OIDC token that Pub/Sub attaches
// to a push request. This is how a Play RTDN arrives: Pub/Sub posts the message
// with an Authorization: Bearer <id_token> header, and that token must be
// checked against the expected audience before the message is trusted.
type PlayOIDCVerifier struct {
	audience string
	// packageName is the Play app this deployment serves. The OIDC token proves
	// Google signed the push; it does not prove the RTDN is for our package, so
	// the developer notification's packageName is bound here. Empty disables the
	// check, which only the tests do.
	packageName string
	// serviceAccount is the email of the Pub/Sub push service account. Audience
	// alone is not proof of the sender: any Google service account can mint an
	// ID token for an arbitrary audience. The email claim is bound here.
	serviceAccount string
	// validate is the seam to Google's token verifier, swapped in tests.
	validate func(ctx context.Context, token, audience string) error
}

// NewPlayOIDCVerifier builds a verifier for the given Pub/Sub audience (the
// fully qualified endpoint URL Pub/Sub was configured with). packageName is the
// app's Play package; a non-empty value makes the verifier reject an RTDN for
// another package.
func NewPlayOIDCVerifier(audience, packageName, serviceAccount string) *PlayOIDCVerifier {
	return &PlayOIDCVerifier{
		audience:       strings.TrimSpace(audience),
		packageName:    strings.TrimSpace(packageName),
		serviceAccount: strings.TrimSpace(serviceAccount),
		validate:       defaultOIDCValidate,
	}
}

// Verify checks the bearer token on the request against the configured
// audience. An empty audience is a configuration error and refuses everything.
func (v *PlayOIDCVerifier) Verify(_ string, r *http.Request, body []byte) error {
	if v.audience == "" || v.serviceAccount == "" {
		return ErrUnconfigured
	}

	header := strings.TrimSpace(r.Header.Get("Authorization"))
	const prefix = "Bearer "
	if !strings.HasPrefix(header, prefix) {
		return ErrUnsigned
	}

	token := strings.TrimSpace(strings.TrimPrefix(header, prefix))
	if token == "" {
		return ErrUnsigned
	}

	if err := v.validate(r.Context(), token, v.audience); err != nil {
		return fmt.Errorf("%w: %v", ErrUnsigned, err)
	}

	if err := v.verifySender(token); err != nil {
		return err
	}

	if err := v.verifyPackage(body); err != nil {
		return err
	}

	return nil
}

// verifySender binds the verified token to the expected Pub/Sub push service
// account. The token's signature/audience have already been checked; this reads
// the email claim from the same token.
func (v *PlayOIDCVerifier) verifySender(token string) error {
	segments := strings.Split(token, ".")
	if len(segments) != 3 {
		return fmt.Errorf("%w: malformed OIDC token", ErrUnsigned)
	}

	raw, err := base64.RawURLEncoding.DecodeString(segments[1])
	if err != nil {
		return fmt.Errorf("%w: decode OIDC claims: %v", ErrUnsigned, err)
	}

	var claims struct {
		Email         string `json:"email"`
		EmailVerified any    `json:"email_verified"`
	}
	if err := json.Unmarshal(raw, &claims); err != nil {
		return fmt.Errorf("%w: decode OIDC claims: %v", ErrUnsigned, err)
	}

	if !strings.EqualFold(strings.TrimSpace(claims.Email), v.serviceAccount) {
		return fmt.Errorf("%w: OIDC token email is not the push service account", ErrUnsigned)
	}

	verified := false
	switch value := claims.EmailVerified.(type) {
	case bool:
		verified = value
	case string:
		verified = strings.EqualFold(value, "true")
	}

	if !verified {
		return fmt.Errorf("%w: OIDC email is not verified", ErrUnsigned)
	}

	return nil
}

// verifyPackage rejects an RTDN whose developer notification names a different
// Play package. The token is trusted at this point: validate has already run.
func (v *PlayOIDCVerifier) verifyPackage(body []byte) error {
	if v.packageName == "" {
		return nil
	}

	got, err := playPackageName(body)
	if err != nil {
		return fmt.Errorf("%w: %v", ErrUnsigned, err)
	}
	if got == "" {
		return fmt.Errorf("%w: developer notification carries no packageName", ErrUnsigned)
	}
	if got != v.packageName {
		return fmt.Errorf("%w: notification packageName %q does not match %q", ErrUnsigned, got, v.packageName)
	}

	return nil
}

// SetValidatorForTest swaps the OIDC validator. It exists for tests, which must
// not reach Google; production wiring leaves the default in place.
func (v *PlayOIDCVerifier) SetValidatorForTest(validate func(ctx context.Context, token, audience string) error) {
	if validate != nil {
		v.validate = validate
	}
}

// AppleNotificationVerifier verifies an App Store Server Notification V2. The
// body carries a signedPayload JWS whose x5c chain must lead to Apple's root CA
// and whose signature must cover the payload.
type AppleNotificationVerifier struct {
	// roots are the trusted Apple root certificates (DER). An empty set means
	// the chain cannot be anchored, so verification is refused rather than
	// skipped.
	roots []*x509.Certificate
	// bundleID is the app this deployment serves. A notification whose signed
	// payload names a different bundle is validly signed but is not ours, so it
	// is refused. Empty disables the check, which only the tests do.
	bundleID string
	// verifyChain and verifySignature are seams for tests.
	verifyChain     func(leaf *x509.Certificate, intermediates []*x509.Certificate) error
	verifySignature func(leaf *x509.Certificate, signingInput, signature []byte) error
}

// NewAppleNotificationVerifier builds a verifier anchored on the given Apple
// root CA certificates in PEM form. Without at least one root, every
// notification is refused. bundleID is the app's bundle identifier; a non-empty
// value makes the verifier reject a signed notification for another app.
func NewAppleNotificationVerifier(rootPEM []byte, bundleID string) (*AppleNotificationVerifier, error) {
	roots, err := parseCertificates(rootPEM)
	if err != nil {
		return nil, err
	}

	verifier := &AppleNotificationVerifier{roots: roots, bundleID: strings.TrimSpace(bundleID)}
	verifier.verifyChain = verifier.defaultVerifyChain
	verifier.verifySignature = defaultVerifySignature

	return verifier, nil
}

// Verify decodes the signedPayload from the body and checks its JWS.
func (v *AppleNotificationVerifier) Verify(_ string, _ *http.Request, body []byte) error {
	if len(v.roots) == 0 {
		return ErrUnconfigured
	}

	var envelope struct {
		SignedPayload string `json:"signedPayload"`
	}
	if err := json.Unmarshal(body, &envelope); err != nil {
		return fmt.Errorf("%w: notification body is not JSON", ErrUnsigned)
	}
	if strings.TrimSpace(envelope.SignedPayload) == "" {
		return fmt.Errorf("%w: notification has no signedPayload", ErrUnsigned)
	}

	if err := v.verifyJWS(envelope.SignedPayload); err != nil {
		return err
	}

	// The signature proves Apple authored the payload; it does not prove the
	// payload is for this app. Any validly signed notification from any app
	// carries a chain to the same roots, so the bundle must be bound here or a
	// notification meant for another app would be accepted.
	if err := v.verifyBundle(envelope.SignedPayload); err != nil {
		return err
	}

	return nil
}

// verifyBundle rejects a signed notification whose data.bundleId names a
// different app. The payload is trusted at this point: verifyJWS has already run.
func (v *AppleNotificationVerifier) verifyBundle(signed string) error {
	if v.bundleID == "" {
		return nil
	}

	claims, err := decodeJWSPayload(signed)
	if err != nil {
		return fmt.Errorf("%w: %v", ErrUnsigned, err)
	}

	var payload struct {
		Data struct {
			BundleID string `json:"bundleId"`
		} `json:"data"`
	}
	if err := json.Unmarshal(claims, &payload); err != nil {
		return fmt.Errorf("%w: decode notification payload: %v", ErrUnsigned, err)
	}

	got := strings.TrimSpace(payload.Data.BundleID)
	if got == "" {
		return fmt.Errorf("%w: notification carries no bundleId", ErrUnsigned)
	}
	if got != v.bundleID {
		return fmt.Errorf("%w: notification bundleId %q does not match %q", ErrUnsigned, got, v.bundleID)
	}

	return nil
}

// SetChainVerifierForTest swaps the certificate-chain check. It exists for
// tests, which use a throwaway chain rather than Apple's; production wiring
// leaves the default anchored on the configured roots.
func (v *AppleNotificationVerifier) SetChainVerifierForTest(verify func(leaf *x509.Certificate, intermediates []*x509.Certificate) error) {
	if verify != nil {
		v.verifyChain = verify
	}
}

func (v *AppleNotificationVerifier) verifyJWS(signed string) error {
	segments := strings.Split(signed, ".")
	if len(segments) != 3 {
		return fmt.Errorf("%w: malformed signedPayload", ErrUnsigned)
	}

	headerBytes, err := base64.RawURLEncoding.DecodeString(segments[0])
	if err != nil {
		return fmt.Errorf("%w: decode header: %v", ErrUnsigned, err)
	}

	var header struct {
		Alg string   `json:"alg"`
		X5C []string `json:"x5c"`
	}
	if err := json.Unmarshal(headerBytes, &header); err != nil {
		return fmt.Errorf("%w: decode header json: %v", ErrUnsigned, err)
	}
	if len(header.X5C) == 0 {
		return fmt.Errorf("%w: signedPayload has no certificate chain", ErrUnsigned)
	}

	chain, err := decodeX5C(header.X5C)
	if err != nil {
		return fmt.Errorf("%w: %v", ErrUnsigned, err)
	}

	leaf := chain[0]
	intermediates := chain[1:]

	if err := v.verifyChain(leaf, intermediates); err != nil {
		return fmt.Errorf("%w: %v", ErrUnsigned, err)
	}

	signature, err := base64.RawURLEncoding.DecodeString(segments[2])
	if err != nil {
		return fmt.Errorf("%w: decode signature: %v", ErrUnsigned, err)
	}

	signingInput := []byte(segments[0] + "." + segments[1])
	if err := v.verifySignature(leaf, signingInput, signature); err != nil {
		return fmt.Errorf("%w: %v", ErrUnsigned, err)
	}

	return nil
}

func (v *AppleNotificationVerifier) defaultVerifyChain(leaf *x509.Certificate, intermediates []*x509.Certificate) error {
	pool := x509.NewCertPool()
	for _, root := range v.roots {
		pool.AddCert(root)
	}

	intermediatePool := x509.NewCertPool()
	for _, intermediate := range intermediates {
		intermediatePool.AddCert(intermediate)
	}

	_, err := leaf.Verify(x509.VerifyOptions{
		Roots:         pool,
		Intermediates: intermediatePool,
		KeyUsages:     []x509.ExtKeyUsage{x509.ExtKeyUsageAny},
	})

	return err
}

func defaultVerifySignature(leaf *x509.Certificate, signingInput, signature []byte) error {
	publicKey, ok := leaf.PublicKey.(*ecdsa.PublicKey)
	if !ok {
		return errors.New("leaf certificate is not an ECDSA key")
	}

	// ES256 is ECDSA over P-256 with SHA-256, in the JWS raw r||s form.
	digest := sha256.Sum256(signingInput)
	if len(signature)%2 != 0 {
		return errors.New("signature has an odd length")
	}

	half := len(signature) / 2
	r := new(big.Int).SetBytes(signature[:half])
	s := new(big.Int).SetBytes(signature[half:])

	if !ecdsa.Verify(publicKey, digest[:], r, s) {
		return errors.New("signature does not match the certificate key")
	}

	return nil
}

func decodeX5C(entries []string) ([]*x509.Certificate, error) {
	certs := make([]*x509.Certificate, 0, len(entries))
	for _, entry := range entries {
		der, err := base64.StdEncoding.DecodeString(entry)
		if err != nil {
			return nil, fmt.Errorf("decode x5c entry: %w", err)
		}

		cert, err := x509.ParseCertificate(der)
		if err != nil {
			return nil, fmt.Errorf("parse x5c certificate: %w", err)
		}

		certs = append(certs, cert)
	}

	return certs, nil
}

func parseCertificates(pemBytes []byte) ([]*x509.Certificate, error) {
	var certs []*x509.Certificate

	rest := pemBytes
	for {
		block, remainder := pem.Decode(rest)
		if block == nil {
			break
		}
		rest = remainder

		if block.Type != "CERTIFICATE" {
			continue
		}

		cert, err := x509.ParseCertificate(block.Bytes)
		if err != nil {
			return nil, fmt.Errorf("parse root certificate: %w", err)
		}

		certs = append(certs, cert)
	}

	return certs, nil
}
