package iap

import (
	"context"

	"google.golang.org/api/idtoken"
)

// defaultOIDCValidate verifies a Google ID token offline against the expected
// audience. It is the real check behind PlayOIDCVerifier; it is a package-level
// function so tests can swap it through the verifier's seam.
func defaultOIDCValidate(ctx context.Context, token, audience string) error {
	_, err := idtoken.Validate(ctx, token, audience)
	return err
}
