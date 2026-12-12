package usecase_test

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"qurafy-services/internal/subscription/entity"
	"qurafy-services/internal/subscription/usecase"
)

func TestHasPurchases_NoHistoryIsFalse(t *testing.T) {
	svc := newVerifyService(newMemorySubRepo(), nil, "play_store")

	view, err := svc.GetEntitlements(context.Background(), verifyUserID)
	if err != nil {
		t.Fatalf("GetEntitlements: %v", err)
	}
	if view.HasPurchases {
		t.Error("a reader with no subscription or receipt rows must report hasPurchases false")
	}

	body, err := json.Marshal(view)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	if !strings.Contains(string(body), `"hasPurchases":false`) {
		t.Errorf("payload missing hasPurchases: %s", body)
	}
}

func TestHasPurchases_RefundedOrExpiredSubscriptionIsTrue(t *testing.T) {
	for _, status := range []entity.Status{entity.StatusRefunded, entity.StatusExpired} {
		t.Run(string(status), func(t *testing.T) {
			repo := newMemorySubRepo()
			repo.latestSubs[verifyUserID] = entity.Subscription{
				UserID:    verifyUserID,
				Tier:      entity.TierPro,
				Status:    status,
				StartedAt: time.Now().Add(-48 * time.Hour),
			}

			view, err := usecase.New(repo, nil, nil).GetEntitlements(context.Background(), verifyUserID)
			if err != nil {
				t.Fatalf("GetEntitlements: %v", err)
			}
			if !view.HasPurchases {
				t.Errorf("status %q must still count as a purchase", status)
			}
		})
	}
}

func TestHasPurchases_ReceiptRowIsTrue(t *testing.T) {
	repo := newMemorySubRepo()
	repo.verifications["play_store|txn-1|production"] = entity.IAPVerification{
		UserID:    verifyUserID,
		Provider:  entity.ProviderPlayStore,
		Status:    entity.VerificationRejected,
		CreatedAt: time.Now(),
	}

	view, err := usecase.New(repo, nil, nil).GetEntitlements(context.Background(), verifyUserID)
	if err != nil {
		t.Fatalf("GetEntitlements: %v", err)
	}
	if !view.HasPurchases {
		t.Error("an iap_verifications row must count as a purchase")
	}
}

func TestHasPurchases_FirstVerifyReportsTrue(t *testing.T) {
	repo := newMemorySubRepo()
	svc := newVerifyService(repo, &fakeStoreClient{receipt: activeReceipt()}, "play_store")
	ctx := context.Background()

	before, err := svc.GetEntitlements(ctx, verifyUserID)
	if err != nil {
		t.Fatalf("GetEntitlements before verify: %v", err)
	}
	if before.HasPurchases {
		t.Error("hasPurchases must be false before the first purchase")
	}

	view, err := svc.VerifyPurchase(ctx, verifyUserID, usecase.VerifyPurchaseInput{
		Provider:      "play_store",
		ProductID:     entity.PlayProductMonthly,
		PurchaseToken: "token-001",
	})
	if err != nil {
		t.Fatalf("VerifyPurchase: %v", err)
	}
	if !view.HasPurchases {
		t.Error("the verify response must report hasPurchases true")
	}

	body, err := json.Marshal(view)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	if !strings.Contains(string(body), `"hasPurchases":true`) {
		t.Errorf("payload missing hasPurchases: %s", body)
	}
}

// A failed lookup must not fail the snapshot; offering restore is the safe
// direction because it can recover a purchase the app would otherwise miss.
func TestHasPurchases_LookupFailureFallsBackToTrue(t *testing.T) {
	repo := newMemorySubRepo()
	repo.hasPurchasesErr = errors.New("db down")

	view, err := usecase.New(repo, nil, nil).GetEntitlements(context.Background(), verifyUserID)
	if err != nil {
		t.Fatalf("GetEntitlements must not fail when the lookup does: %v", err)
	}
	if !view.HasPurchases {
		t.Error("a failed lookup must answer hasPurchases true")
	}
}
