package entitlement

import "context"

// Provider resolves the package a user is entitled to. Every domain that gates
// a capability depends on this one contract, so the subscription domain's
// authoritative implementation plugs in without the domains knowing about each
// other or about subscriptions.
type Provider interface {
	Tier(ctx context.Context, userID string) (Tier, error)
}

// freeProvider is the null implementation: every user is treated as free.
type freeProvider struct{}

func (freeProvider) Tier(context.Context, string) (Tier, error) {
	return TierFree, nil
}

// Free returns the provider that answers TierFree for everyone. Services
// default to it so a missing dependency degrades to the free package instead of
// a nil panic.
func Free() Provider {
	return freeProvider{}
}

// Resolver wraps a Provider with the fallback and the Limits mapping that every
// domain used to repeat by hand: an absent provider means free, and a resolved
// tier maps through LimitsFor. A nil provider is normalised at construction, so
// callers never have to nil-check before asking.
type Resolver struct {
	provider Provider
}

// NewResolver builds a Resolver. A nil provider becomes Free().
func NewResolver(provider Provider) Resolver {
	if provider == nil {
		provider = Free()
	}

	return Resolver{provider: provider}
}

// Tier resolves the user's package.
func (r Resolver) Tier(ctx context.Context, userID string) (Tier, error) {
	return r.provider.Tier(ctx, userID)
}

// Limits resolves the user's package and maps it to its binding numbers.
func (r Resolver) Limits(ctx context.Context, userID string) (Limits, error) {
	tier, err := r.provider.Tier(ctx, userID)
	if err != nil {
		return Limits{}, err
	}

	return LimitsFor(tier), nil
}
