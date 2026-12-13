package entity

import "strings"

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

// PlanFeatureItem is one line of the plan's feature list, already shaped for
// display: a bold title and an optional supporting subtitle. The client can
// render these directly without mapping keys to copy, so copy changes ship in a
// backend deploy rather than an app release.
type PlanFeatureItem struct {
	Title    string `json:"title"`
	Subtitle string `json:"subtitle,omitempty"`
}

// Plan is one row in the purchase catalogue.
type Plan struct {
	ID            string            `json:"id"`
	Tier          Tier              `json:"tier"`
	DisplayName   string            `json:"displayName"`
	BillingPeriod BillingPeriod     `json:"billingPeriod"`
	ProductIDs    map[string]string `json:"productIds,omitempty"`
	Features      []string          `json:"features"`
	FeatureItems  []PlanFeatureItem `json:"featureItems"`
	SortOrder     int               `json:"sortOrder"`
	Highlighted   bool              `json:"highlighted"`
}

// Store product identifiers. They must match the SKUs configured in Play
// Console and App Store Connect exactly; a mismatch makes verification reject a
// genuine purchase, so they are named constants rather than inline strings.
const (
	PlayProductMonthly = "qurafy_pro_monthly"
	PlayProductYearly  = "qurafy_pro_yearly"
	// PlayProductLifetime is a one-time purchase that grants Pro with no expiry.
	// It is deliberately absent from Catalog(): the paywall must not offer it,
	// but a buyer must still verify and keep the entitlement.
	PlayProductLifetime = "qurafy_pro_lifetime"
	AppleProductMonthly = "qurafy.pro.monthly"
	AppleProductYearly  = "qurafy.pro.yearly"
)

// oneTimeProductIDs are valid purchases that are not sold through the paywall
// catalogue, so KnownProductID must accept them without Catalog listing them.
var oneTimeProductIDs = []string{PlayProductLifetime}

// Support SKUs ("Dukungan Qurafy") are consumable one-time products. They buy a
// thank-you badge, never Pro, so they are absent from Catalog() too.
const (
	SupportProduct19K  = "qurafy_support_19k"
	SupportProduct39K  = "qurafy_support_39k"
	SupportProduct79K  = "qurafy_support_79k"
	SupportProduct149K = "qurafy_support_149k"
	SupportProduct299K = "qurafy_support_299k"
	SupportProduct499K = "qurafy_support_499k"
)

var supportProductIDs = []string{
	SupportProduct19K,
	SupportProduct39K,
	SupportProduct79K,
	SupportProduct149K,
	SupportProduct299K,
	SupportProduct499K,
}

// IsSupportProduct reports whether a SKU is a Dukungan Qurafy purchase.
func IsSupportProduct(productID string) bool {
	productID = strings.TrimSpace(productID)
	for _, sku := range supportProductIDs {
		if sku == productID {
			return true
		}
	}

	return false
}

// IsOneTimeProduct reports whether a SKU is bought once instead of renewed. The
// store call and the cancellation path differ for these, so the distinction is
// made from the catalogue rather than from a client hint.
func IsOneTimeProduct(productID string) bool {
	productID = strings.TrimSpace(productID)
	if IsSupportProduct(productID) {
		return true
	}

	for _, sku := range oneTimeProductIDs {
		if sku == productID {
			return true
		}
	}

	return false
}

// proFeatureItems is the display copy for the Pro plan feature list. It is the
// same for the monthly and yearly rows: the difference between them is price
// and billing period, not capability.
//
// The copy is Indonesian, ready for the paywall, and lives here so it can be
// tuned without an app release. It is intentionally a separate list from
// ProFeatures: the keys drive server-side gating, this drives the on-screen
// comparison, and the two should be free to change independently.
var proFeatureItems = []PlanFeatureItem{
	{Title: "Seluruh akses paket Free", Subtitle: "Termasuk 30 Juz & audio qari"},
	{Title: "Jeda tanpa batas", Subtitle: "Durasi, jumlah, dan pergeseran bebas"},
	{Title: "Analitik tilawah mendalam", Subtitle: "Grafik mingguan, bulanan & tahunan"},
	{Title: "Pengingat cerdas tilawah", Subtitle: "Otomatis saat weekend & tertinggal"},
	{Title: "Kustom jam notifikasi", Subtitle: "Fleksibel sesuai waktu luangmu"},
	{Title: "Ekspor riwayat ke CSV", Subtitle: "Simpan & bagikan pencapaian"},
}

// freeFeatureItems is the display copy for the Free plan. It states what the
// reader already has so the comparison table renders from the server like the
// Pro column, instead of the client inventing its own row.
var freeFeatureItems = []PlanFeatureItem{
	{Title: "Baca mushaf & audio qari", Subtitle: "Seluruh qari & terjemahan"},
	{Title: "Khatam tracker", Subtitle: "Satu rencana aktif & progres harian"},
	{Title: "Smart Recovery", Subtitle: "Pulihkan jadwal tanpa batas"},
	{Title: "Pengingat harian", Subtitle: "Satu pengingat setiap hari"},
}

// Catalog returns the plans a client may offer, ordered for display. The free
// row carries no product ids because it is not purchased; it exists so the
// client can render the comparison table without inventing a row of its own.
func Catalog() []Plan {
	proFeatures := append([]string(nil), ProFeatures...)

	return []Plan{
		{
			ID:            "free",
			Tier:          TierFree,
			DisplayName:   "Gratis",
			BillingPeriod: BillingNone,
			Features:      []string{},
			FeatureItems:  cloneFeatureItems(freeFeatureItems),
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
			Features:     append([]string(nil), proFeatures...),
			FeatureItems: cloneFeatureItems(proFeatureItems),
			SortOrder:    1,
			Highlighted:  false,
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
			Features:     append([]string(nil), proFeatures...),
			FeatureItems: cloneFeatureItems(proFeatureItems),
			SortOrder:    2,
			Highlighted:  true,
		},
	}
}

// cloneFeatureItems copies the list so a caller mutating the returned slice
// cannot corrupt the catalogue shared by every request.
func cloneFeatureItems(items []PlanFeatureItem) []PlanFeatureItem {
	return append([]PlanFeatureItem(nil), items...)
}

// KnownProductID reports whether a SKU belongs to the catalogue, so a
// verification for an unknown product is rejected before it can write
// entitlement.
func KnownProductID(productID string) bool {
	if IsOneTimeProduct(productID) {
		return true
	}

	for _, plan := range Catalog() {
		for _, sku := range plan.ProductIDs {
			if sku == productID {
				return true
			}
		}
	}

	return false
}
