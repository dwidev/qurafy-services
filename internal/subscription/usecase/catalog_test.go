package usecase_test

import (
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
		t.Errorf("free plan must carry no features, got %v", free.Features)
	}
	if free.BillingPeriod != entity.BillingNone {
		t.Errorf("free billing period = %q, want empty", free.BillingPeriod)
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

	second := svc.ListPlans()
	if second[1].Features[0] == "mutated" {
		t.Fatal("catalog features leak between calls: a caller can corrupt the catalogue")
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
		{"qurafy_pro_weekly", false},
		{"", false},
	}

	for _, tc := range cases {
		if got := entity.KnownProductID(tc.productID); got != tc.want {
			t.Errorf("KnownProductID(%q) = %v, want %v", tc.productID, got, tc.want)
		}
	}
}
