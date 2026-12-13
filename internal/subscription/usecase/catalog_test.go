package usecase_test

import (
	"strings"
	"testing"

	"qurafy-services/internal/subscription/entity"
	"qurafy-services/internal/subscription/usecase"
	"qurafy-services/pkg/entitlement"
)

func TestListPlans_ReturnsFreeMonthlyYearly(t *testing.T) {
	svc := usecase.New(nil, nil, nil)

	plans := svc.ListPlans()

	if len(plans) != 3 {
		t.Fatalf("expected 3 plans, got %d", len(plans))
	}

	wantIDs := []string{"free", "pro_monthly", "pro_yearly"}
	for i, want := range wantIDs {
		if plans[i].ID != want {
			t.Errorf("plan %d ID = %q, want %q", i, plans[i].ID, want)
		}
		if plans[i].SortOrder != i {
			t.Errorf("plan %d SortOrder = %d, want %d", i, plans[i].SortOrder, i)
		}
	}
}

func TestListPlans_FreeHasNoProductsOrFeatures(t *testing.T) {
	svc := usecase.New(nil, nil, nil)

	free := svc.ListPlans()[0]

	if free.Tier != entitlement.TierFree {
		t.Errorf("free tier = %q, want %q", free.Tier, entitlement.TierFree)
	}
	if len(free.ProductIDs) != 0 {
		t.Errorf("free plan must carry no product ids, got %v", free.ProductIDs)
	}
	if len(free.Features) != 0 {
		t.Errorf("free plan must carry no feature keys, got %v", free.Features)
	}
	if free.BillingPeriod != entity.BillingNone {
		t.Errorf("free billing period = %q, want empty", free.BillingPeriod)
	}
	// The free row still carries display copy so the comparison table renders.
	if len(free.FeatureItems) == 0 {
		t.Error("free plan must carry display feature items")
	}
}

func TestListPlans_FeatureItemsAreDisplayReady(t *testing.T) {
	svc := usecase.New(nil, nil, nil)

	plans := svc.ListPlans()

	for _, plan := range plans {
		if len(plan.FeatureItems) == 0 {
			t.Errorf("%s carries no display feature items", plan.ID)
			continue
		}

		for i, item := range plan.FeatureItems {
			if strings.TrimSpace(item.Title) == "" {
				t.Errorf("%s item %d has an empty title", plan.ID, i)
			}
			// The subtitle is optional, but when present it must not be blank
			// whitespace pretending to be copy.
			if item.Subtitle != "" && strings.TrimSpace(item.Subtitle) == "" {
				t.Errorf("%s item %d has a blank subtitle", plan.ID, i)
			}
		}
	}
}

func TestListPlans_ProFeatureItemsMatchPaywallCopy(t *testing.T) {
	svc := usecase.New(nil, nil, nil)

	plans := svc.ListPlans()
	monthly := plans[1]
	yearly := plans[2]

	if len(monthly.FeatureItems) != 6 {
		t.Fatalf("monthly feature items = %d, want 6", len(monthly.FeatureItems))
	}

	wantFirst := entity.PlanFeatureItem{
		Title:    "Seluruh akses paket Free",
		Subtitle: "Termasuk 30 Juz & audio qari",
	}
	if monthly.FeatureItems[0] != wantFirst {
		t.Errorf("first pro item = %+v, want %+v", monthly.FeatureItems[0], wantFirst)
	}

	// Monthly and yearly differ in price, not in capability: the copy matches.
	if len(yearly.FeatureItems) != len(monthly.FeatureItems) {
		t.Errorf("yearly feature items = %d, want %d", len(yearly.FeatureItems), len(monthly.FeatureItems))
	}
	for i := range monthly.FeatureItems {
		if yearly.FeatureItems[i] != monthly.FeatureItems[i] {
			t.Errorf("yearly item %d = %+v, want %+v", i, yearly.FeatureItems[i], monthly.FeatureItems[i])
		}
	}
}

func TestListPlans_ProPlansCarrySKUsAndFeatures(t *testing.T) {
	svc := usecase.New(nil, nil, nil)

	plans := svc.ListPlans()
	proPlans := []entity.Plan{plans[1], plans[2]}

	for _, plan := range proPlans {
		if plan.Tier != entitlement.TierPro {
			t.Errorf("%s tier = %q, want pro", plan.ID, plan.Tier)
		}
		if plan.ProductIDs[string(entity.ProviderPlayStore)] == "" {
			t.Errorf("%s is missing a Play SKU", plan.ID)
		}
		if plan.ProductIDs[string(entity.ProviderAppStore)] == "" {
			t.Errorf("%s is missing an App Store SKU", plan.ID)
		}
		if len(plan.Features) != len(entity.ProFeatures) {
			t.Errorf("%s features = %d, want %d", plan.ID, len(plan.Features), len(entity.ProFeatures))
		}
	}
}

func TestListPlans_FeaturesAreCopiesNotShared(t *testing.T) {
	svc := usecase.New(nil, nil, nil)

	first := svc.ListPlans()
	first[1].Features[0] = "mutated"
	first[1].FeatureItems[0].Title = "mutated"

	second := svc.ListPlans()
	if second[1].Features[0] == "mutated" {
		t.Fatal("catalog feature keys leak between calls: a caller can corrupt the catalogue")
	}
	if second[1].FeatureItems[0].Title == "mutated" {
		t.Fatal("catalog feature items leak between calls: a caller can corrupt the catalogue")
	}
}

func TestKnownProductID(t *testing.T) {
	cases := []struct {
		productID string
		want      bool
	}{
		{entity.PlayProductMonthly, true},
		{entity.PlayProductYearly, true},
		{entity.AppleProductMonthly, true},
		{entity.AppleProductYearly, true},
		{entity.PlayProductLifetime, true},
		{"qurafy_pro_weekly", false},
		{"", false},
	}

	for _, tc := range cases {
		if got := entity.KnownProductID(tc.productID); got != tc.want {
			t.Errorf("KnownProductID(%q) = %v, want %v", tc.productID, got, tc.want)
		}
	}
}

// Lifetime is sold outside the paywall: verify must accept it, but the plan
// catalogue must not offer it.
func TestLifetimeIsNotInThePaywallCatalogue(t *testing.T) {
	if !entity.IsOneTimeProduct(entity.PlayProductLifetime) {
		t.Error("lifetime must be classified as a one-time product")
	}

	for _, plan := range usecase.New(nil, nil, nil).ListPlans() {
		for provider, sku := range plan.ProductIDs {
			if sku == entity.PlayProductLifetime {
				t.Errorf("lifetime leaked into plan %q for %s", plan.ID, provider)
			}
		}
	}
}

// Support SKUs are accepted by verify but never offered on the paywall.
func TestSupportProductsAreKnownButNotInPaywall(t *testing.T) {
	skus := []string{
		entity.SupportProduct19K,
		entity.SupportProduct39K,
		entity.SupportProduct79K,
		entity.SupportProduct149K,
		entity.SupportProduct299K,
		entity.SupportProduct499K,
	}

	for _, sku := range skus {
		if !entity.IsSupportProduct(sku) {
			t.Errorf("%q is not classified as support", sku)
		}
		if !entity.IsOneTimeProduct(sku) {
			t.Errorf("%q must use the one-time product path", sku)
		}
		if !entity.KnownProductID(sku) {
			t.Errorf("%q must be accepted by verify", sku)
		}
	}

	for _, plan := range usecase.New(nil, nil, nil).ListPlans() {
		for provider, productID := range plan.ProductIDs {
			if entity.IsSupportProduct(productID) {
				t.Errorf("support SKU leaked into plan %q for %s", plan.ID, provider)
			}
		}
	}
}
