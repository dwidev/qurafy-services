package entity

// Catalog of purchasable plans exposed to clients.
//
// The catalog is code, not a table: the set of plans changes only when a new SKU
// ships to the stores, which already requires an app release and a store
// configuration change. Keeping it here means there is no migration to run and
// no admin surface to secure for something that changes at release cadence.
//
// Prices are deliberately absent. Under store billing the price the user sees
// must come from the store SDK (Play Billing / StoreKit), because it varies by
// region, currency, and local tax, and a stale server-side number would be
// rejected in review. The backend supplies identity, features, and SKUs; the
// client supplies the price.

// BillingPeriod is how often a plan renews. An empty period is the free plan.
type BillingPeriod string

const (
	BillingNone    BillingPeriod = ""
	BillingMonthly BillingPeriod = "monthly"
	BillingYearly  BillingPeriod = "yearly"
)

// Plan is one row in the purchase catalogue.
type Plan struct {
	ID            string            `json:"id"`
	Tier          Tier              `json:"tier"`
	DisplayName   string            `json:"displayName"`
	BillingPeriod BillingPeriod     `json:"billingPeriod"`
	ProductIDs    map[string]string `json:"productIds,omitempty"`
	Features      []string          `json:"features"`
	SortOrder     int               `json:"sortOrder"`
	Highlighted   bool              `json:"highlighted"`
}

// Store product identifiers. They must match the SKUs configured in Play
// Console and App Store Connect exactly; a mismatch makes verification reject a
// genuine purchase, so they are named constants rather than inline strings.
const (
	PlayProductMonthly  = "qurafy_pro_monthly"
	PlayProductYearly   = "qurafy_pro_yearly"
	AppleProductMonthly = "qurafy.pro.monthly"
	AppleProductYearly  = "qurafy.pro.yearly"
)

// Catalog returns the plans a client may offer, ordered for display. The free
// row carries no product ids and no features because it grants nothing beyond
// the always-free content; it exists so the client can render the comparison
// table without inventing a row of its own.
func Catalog() []Plan {
	proFeatures := append([]string(nil), ProFeatures...)

	return []Plan{
		{
			ID:            "free",
			Tier:          TierFree,
			DisplayName:   "Gratis",
			BillingPeriod: BillingNone,
			Features:      []string{},
			SortOrder:     0,
		},
		{
			ID:            "pro_monthly",
			Tier:          TierPro,
			DisplayName:   "Qurafy Pro Bulanan",
			BillingPeriod: BillingMonthly,
			ProductIDs: map[string]string{
				string(ProviderPlayStore): PlayProductMonthly,
				string(ProviderAppStore):  AppleProductMonthly,
			},
			Features:    append([]string(nil), proFeatures...),
			SortOrder:   1,
			Highlighted: false,
		},
		{
			ID:            "pro_yearly",
			Tier:          TierPro,
			DisplayName:   "Qurafy Pro Tahunan",
			BillingPeriod: BillingYearly,
			ProductIDs: map[string]string{
				string(ProviderPlayStore): PlayProductYearly,
				string(ProviderAppStore):  AppleProductYearly,
			},
			Features:    append([]string(nil), proFeatures...),
			SortOrder:   2,
			Highlighted: true,
		},
	}
}

// KnownProductID reports whether a SKU belongs to the catalogue, so a
// verification for an unknown product is rejected before it can write
// entitlement.
func KnownProductID(productID string) bool {
	for _, plan := range Catalog() {
		for _, sku := range plan.ProductIDs {
			if sku == productID {
				return true
			}
		}
	}

	return false
}
