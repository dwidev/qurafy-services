package usecase_test

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"qurafy-services/internal/subscription/entity"
	"qurafy-services/internal/subscription/iap"
	"qurafy-services/internal/subscription/usecase"
)

func trialReceipt() iap.Receipt {
	receipt := activeReceipt()
	receipt.TrialPeriod = true
	return receipt
}

func TestTrialEligible_UserWithoutHistoryIsEligible(t *testing.T) {
	svc := newVerifyService(newMemorySubRepo(), nil, "play_store")

	view, err := svc.GetEntitlements(context.Background(), verifyUserID)
	if err != nil {
		t.Fatalf("GetEntitlements: %v", err)
	}
	if !view.TrialEligible {
		t.Error("a reader with no subscription history must still be trial eligible")
	}

	// The field is always on the wire, so a client never has to guess.
	body, err := json.Marshal(view)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	if !strings.Contains(string(body), `"trialEligible":true`) {
		t.Errorf("payload missing trialEligible: %s", body)
	}
}

func TestTrialEligible_TrialVerifyMakesReaderIneligible(t *testing.T) {
	repo := newMemorySubRepo()
	svc := newVerifyService(repo, &fakeStoreClient{receipt: trialReceipt()}, "play_store")

	view, err := svc.VerifyPurchase(context.Background(), verifyUserID, usecase.VerifyPurchaseInput{
		Provider:      "play_store",
		ProductID:     entity.PlayProductMonthly,
		PurchaseToken: "token-001",
	})
	if err != nil {
		t.Fatalf("VerifyPurchase: %v", err)
	}
	if view.TrialEligible {
		t.Error("trialEligible must be false right after a trial starts")
	}

	stored := repo.latestSubs[verifyUserID]
	if stored.TrialStartedAt == nil {
		t.Fatal("the trial marker was not stored")
	}

	view, err = svc.GetEntitlements(context.Background(), verifyUserID)
	if err != nil {
		t.Fatalf("GetEntitlements: %v", err)
	}
	if view.TrialEligible {
		t.Error("a later entitlements read must still report ineligible")
	}
}

// The marker is sticky: a paid renewal has TrialPeriod false, but it must not
// make the reader eligible again.
func TestTrialEligible_StaysFalseAfterPaidRenewal(t *testing.T) {
	ctx := context.Background()
	repo := newMemorySubRepo()
	client := &fakeStoreClient{receipt: trialReceipt()}
	svc := newVerifyService(repo, client, "play_store")

	if _, err := svc.VerifyPurchase(ctx, verifyUserID, usecase.VerifyPurchaseInput{
		Provider:      "play_store",
		ProductID:     entity.PlayProductMonthly,
		PurchaseToken: "token-001",
	}); err != nil {
		t.Fatalf("VerifyPurchase: %v", err)
	}

	// The next RTDN is a paid period: Play reports no offer on the line.
	client.receipt = activeReceipt()

	raw := json.RawMessage(`{"providerSubId":"token-001"}`)
	if err := svc.ProcessWebhookEvent(ctx, "play_store", "evt-renewal", "renewal", raw); err != nil {
		t.Fatalf("ProcessWebhookEvent: %v", err)
	}

	if stored := repo.latestSubs[verifyUserID]; stored.TrialStartedAt == nil {
		t.Fatal("a paid renewal cleared the trial marker")
	}

	view, err := svc.GetEntitlements(ctx, verifyUserID)
	if err != nil {
		t.Fatalf("GetEntitlements: %v", err)
	}
	if view.TrialEligible {
		t.Error("trialEligible must stay false after the paid period starts")
	}
}

func TestTrialEligible_DirectPaidPurchaseStaysEligible(t *testing.T) {
	repo := newMemorySubRepo()
	svc := newVerifyService(repo, &fakeStoreClient{receipt: activeReceipt()}, "play_store")

	view, err := svc.VerifyPurchase(context.Background(), verifyUserID, usecase.VerifyPurchaseInput{
		Provider:      "play_store",
		ProductID:     entity.PlayProductMonthly,
		PurchaseToken: "token-001",
	})
	if err != nil {
		t.Fatalf("VerifyPurchase: %v", err)
	}
	if !view.TrialEligible {
		t.Error("a reader who paid without a trial stays trial eligible")
	}

	stored := repo.latestSubs[verifyUserID]
	if stored.TrialStartedAt != nil {
		t.Errorf("paid purchase wrote a trial marker: %v", stored.TrialStartedAt)
	}

	body, err := json.Marshal(view)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	if !strings.Contains(string(body), `"trialEligible":true`) {
		t.Errorf("payload missing trialEligible: %s", body)
	}
}
