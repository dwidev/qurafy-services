package usecase_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"qurafy-services/internal/subscription/entity"
	"qurafy-services/internal/subscription/iap"
	"qurafy-services/internal/subscription/usecase"
	"qurafy-services/pkg/apperror"
)

const verifyUserID = "user-verify-1"

func errorCode(err error) string {
	if err == nil {
		return ""
	}
	return apperror.As(err).Code
}

// fakeStoreClient is a StoreClient whose verdict the test controls, so the
// verification path is exercised without a real store call.
type fakeStoreClient struct {
	receipt iap.Receipt
	err     error
	lastQry iap.ReceiptQuery
	calls   int
}

func (f *fakeStoreClient) VerifyReceipt(_ context.Context, query iap.ReceiptQuery) (iap.Receipt, error) {
	f.calls++
	f.lastQry = query
	if f.err != nil {
		return iap.Receipt{}, f.err
	}
	return f.receipt, nil
}

func activeReceipt() iap.Receipt {
	expiry := time.Now().Add(30 * 24 * time.Hour)
	return iap.Receipt{
		Provider:              "play_store",
		ProductID:             entity.PlayProductMonthly,
		TransactionID:         "txn-001",
		OriginalTransactionID: "orig-001",
		PurchaseToken:         "token-001",
		PurchasedAt:           time.Now().Add(-time.Minute),
		ExpiresAt:             &expiry,
		Environment:           "production",
		AutoRenewing:          true,
	}
}

func newVerifyService(repo *memorySubRepo, client iap.StoreClient, provider string) *usecase.Service {
	svc := newWebhookService(repo, nil, false)
	if client != nil {
		svc.WithStoreClients(map[string]iap.StoreClient{provider: client})
	}
	return svc
}

func TestVerifyPurchase_ActivatesPro(t *testing.T) {
	repo := newMemorySubRepo()
	client := &fakeStoreClient{receipt: activeReceipt()}
	svc := newVerifyService(repo, client, "play_store")

	view, err := svc.VerifyPurchase(context.Background(), verifyUserID, usecase.VerifyPurchaseInput{
		Provider:      "play_store",
		ProductID:     entity.PlayProductMonthly,
		PurchaseToken: "token-001",
	})
	if err != nil {
		t.Fatalf("VerifyPurchase returned error: %v", err)
	}

	if view.Tier != entity.TierPro {
		t.Fatalf("tier = %q, want pro", view.Tier)
	}
	if len(view.Features) != len(entity.ProFeatures) {
		t.Errorf("features = %d, want %d", len(view.Features), len(entity.ProFeatures))
	}
	if _, ok := repo.verifications["play_store|txn-001|production"]; !ok {
		t.Error("verification row was not written")
	}
}

func TestVerifyPurchase_RejectsInvalidReceipt(t *testing.T) {
	repo := newMemorySubRepo()
	client := &fakeStoreClient{err: iap.ErrReceiptInvalid}
	svc := newVerifyService(repo, client, "play_store")

	_, err := svc.VerifyPurchase(context.Background(), verifyUserID, usecase.VerifyPurchaseInput{
		Provider:      "play_store",
		ProductID:     entity.PlayProductMonthly,
		PurchaseToken: "forged",
	})
	if err == nil {
		t.Fatal("expected an error for an invalid receipt")
	}
	if got := errorCode(err); got != "PURCHASE_RECEIPT_INVALID" {
		t.Errorf("error code = %q, want PURCHASE_RECEIPT_INVALID", got)
	}
}

func TestVerifyPurchase_UnknownProductIsRefused(t *testing.T) {
	repo := newMemorySubRepo()
	client := &fakeStoreClient{receipt: activeReceipt()}
	svc := newVerifyService(repo, client, "play_store")

	_, err := svc.VerifyPurchase(context.Background(), verifyUserID, usecase.VerifyPurchaseInput{
		Provider:      "play_store",
		ProductID:     "qurafy_pro_lifetime",
		PurchaseToken: "token-001",
	})
	if got := errorCode(err); got != "PURCHASE_PRODUCT_UNKNOWN" {
		t.Errorf("error code = %q, want PURCHASE_PRODUCT_UNKNOWN", got)
	}
	if client.calls != 0 {
		t.Error("store was queried for an unknown product; it must be refused first")
	}
}

func TestVerifyPurchase_UnconfiguredProviderIsUnavailable(t *testing.T) {
	repo := newMemorySubRepo()
	svc := newVerifyService(repo, nil, "play_store")

	_, err := svc.VerifyPurchase(context.Background(), verifyUserID, usecase.VerifyPurchaseInput{
		Provider:      "app_store",
		ProductID:     entity.AppleProductMonthly,
		TransactionID: "txn-001",
	})
	if got := errorCode(err); got != "PURCHASE_PROVIDER_UNAVAILABLE" {
		t.Errorf("error code = %q, want PURCHASE_PROVIDER_UNAVAILABLE", got)
	}
}

func TestVerifyPurchase_ReplayIsAbsorbed(t *testing.T) {
	repo := newMemorySubRepo()
	client := &fakeStoreClient{receipt: activeReceipt()}
	svc := newVerifyService(repo, client, "play_store")

	input := usecase.VerifyPurchaseInput{
		Provider:      "play_store",
		ProductID:     entity.PlayProductMonthly,
		PurchaseToken: "token-001",
	}

	if _, err := svc.VerifyPurchase(context.Background(), verifyUserID, input); err != nil {
		t.Fatalf("first verify failed: %v", err)
	}
	upsertsAfterFirst := len(repo.Upserted())

	if _, err := svc.VerifyPurchase(context.Background(), verifyUserID, input); err != nil {
		t.Fatalf("replayed verify failed: %v", err)
	}

	if len(repo.Upserted()) != upsertsAfterFirst {
		t.Errorf("a replayed verify wrote the subscription again: %d -> %d", upsertsAfterFirst, len(repo.Upserted()))
	}
}

func TestVerifyPurchase_StoreUnavailableIsServerError(t *testing.T) {
	repo := newMemorySubRepo()
	client := &fakeStoreClient{err: errors.New("dial tcp: timeout")}
	svc := newVerifyService(repo, client, "play_store")

	_, err := svc.VerifyPurchase(context.Background(), verifyUserID, usecase.VerifyPurchaseInput{
		Provider:      "play_store",
		ProductID:     entity.PlayProductMonthly,
		PurchaseToken: "token-001",
	})
	if got := errorCode(err); got != "PURCHASE_PROVIDER_UNAVAILABLE" {
		t.Errorf("error code = %q, want PURCHASE_PROVIDER_UNAVAILABLE", got)
	}
}

func TestVerifyPurchase_EmptyUserIsUnauthorized(t *testing.T) {
	repo := newMemorySubRepo()
	client := &fakeStoreClient{receipt: activeReceipt()}
	svc := newVerifyService(repo, client, "play_store")

	_, err := svc.VerifyPurchase(context.Background(), "  ", usecase.VerifyPurchaseInput{
		Provider:      "play_store",
		ProductID:     entity.PlayProductMonthly,
		PurchaseToken: "token-001",
	})
	if got := errorCode(err); got != "UNAUTHORIZED" {
		t.Errorf("error code = %q, want UNAUTHORIZED", got)
	}
}

// The verify path must map Play's state, not the expiry alone: on-hold and
// paused are not entitled even with a future expiry, and grace with an expired
// period does not grant Pro.
func TestVerifyPurchase_StateMatrix(t *testing.T) {
	now := time.Date(2026, 10, 2, 8, 0, 0, 0, time.UTC)
	future := now.Add(20 * 24 * time.Hour)
	past := now.Add(-time.Hour)

	cases := []struct {
		name       string
		state      iap.State
		expiry     *time.Time
		wantStatus entity.Status
		wantTier   entity.Tier
	}{
		{"active future", iap.StateActive, &future, entity.StatusActive, entity.TierPro},
		{"active past", iap.StateActive, &past, entity.StatusExpired, entity.TierPro},
		{"canceled future", iap.StateCanceled, &future, entity.StatusActive, entity.TierPro},
		{"canceled past", iap.StateCanceled, &past, entity.StatusExpired, entity.TierPro},
		{"grace future", iap.StateGrace, &future, entity.StatusGrace, entity.TierPro},
		{"grace past", iap.StateGrace, &past, entity.StatusExpired, entity.TierPro},
		{"on hold", iap.StateOnHold, &future, entity.StatusExpired, entity.TierPro},
		{"paused", iap.StatePaused, &future, entity.StatusExpired, entity.TierPro},
		{"pending", iap.StatePending, &future, entity.StatusExpired, entity.TierPro},
		{"expired", iap.StateExpired, &past, entity.StatusExpired, entity.TierPro},
		{"legacy empty state future", "", &future, entity.StatusActive, entity.TierPro},
		{"legacy empty state past", "", &past, entity.StatusExpired, entity.TierPro},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			repo := newMemorySubRepo()
			client := &fakeStoreClient{receipt: iap.Receipt{
				Provider:              "play_store",
				ProductID:             entity.PlayProductMonthly,
				TransactionID:         "txn-" + tc.name,
				OriginalTransactionID: "orig-" + tc.name,
				PurchaseToken:         "token-" + tc.name,
				PurchasedAt:           now.Add(-time.Hour),
				ExpiresAt:             tc.expiry,
				State:                 tc.state,
				AutoRenewing:          tc.state == iap.StateActive,
			}}

			svc := newVerifyService(repo, client, "play_store").WithClock(func() time.Time { return now })

			view, err := svc.VerifyPurchase(context.Background(), verifyUserID, usecase.VerifyPurchaseInput{
				Provider:      "play_store",
				ProductID:     entity.PlayProductMonthly,
				PurchaseToken: "token-" + tc.name,
			})
			if err != nil {
				t.Fatalf("VerifyPurchase: %v", err)
			}

			if tc.wantStatus == entity.StatusActive || tc.wantStatus == entity.StatusGrace {
				if view.Tier != tc.wantTier || view.Status != tc.wantStatus {
					t.Errorf("view tier/status = %v/%v, want %v/%v", view.Tier, view.Status, tc.wantTier, tc.wantStatus)
				}
				if _, active := repo.activeSubs[verifyUserID]; !active {
					t.Error("expected an active subscription row")
				}
				return
			}

			if view.Tier != entity.TierFree {
				t.Errorf("view tier = %v, want free for %s", view.Tier, tc.name)
			}
			if _, active := repo.activeSubs[verifyUserID]; active {
				t.Errorf("unexpected active subscription for %s", tc.name)
			}
		})
	}
}

func TestVerifyPurchase_ExpiresLinkedUpgradeToken(t *testing.T) {
	now := time.Date(2026, 10, 2, 8, 0, 0, 0, time.UTC)
	expiry := now.Add(30 * 24 * time.Hour)
	oldToken := "old-token"
	repo := newMemorySubRepo()
	repo.latestSubs[verifyUserID] = entity.Subscription{
		UserID:        verifyUserID,
		Tier:          entity.TierPro,
		Status:        entity.StatusActive,
		Provider:      entity.ProviderPlayStore,
		ProviderSubID: &oldToken,
		ExpiresAt:     &expiry,
	}

	client := &fakeStoreClient{receipt: iap.Receipt{
		Provider:              "play_store",
		ProductID:             entity.PlayProductMonthly,
		TransactionID:         "new-token",
		OriginalTransactionID: "new-token",
		PurchaseToken:         "new-token",
		LinkedPurchaseToken:   oldToken,
		PurchasedAt:           now,
		ExpiresAt:             &expiry,
		State:                 iap.StateActive,
		AutoRenewing:          true,
	}}

	svc := newVerifyService(repo, client, "play_store").WithClock(func() time.Time { return now })
	if _, err := svc.VerifyPurchase(context.Background(), verifyUserID, usecase.VerifyPurchaseInput{
		Provider:      "play_store",
		ProductID:     entity.PlayProductMonthly,
		PurchaseToken: "new-token",
	}); err != nil {
		t.Fatalf("VerifyPurchase: %v", err)
	}

	old, found, err := repo.FindByProviderSubID(context.Background(), entity.ProviderPlayStore, oldToken)
	if err != nil || !found {
		t.Fatalf("old subscription not found: %v", err)
	}

	if old.Status != entity.StatusExpired {
		t.Errorf("old token status = %q, want expired", old.Status)
	}
}

// fakeAwarder records badge awards so the test can assert what billing asked
// the milestone domain to store.
type fakeAwarder struct {
	calls    int
	userID   string
	code     string
	inserted bool
}

func (f *fakeAwarder) AwardSpecial(_ context.Context, userID, code string) (bool, error) {
	f.calls++
	f.userID = userID
	f.code = code
	return f.inserted, nil
}

func TestVerifyPurchase_AwardsProBadgeOnFirstPaidPeriod(t *testing.T) {
	repo := newMemorySubRepo()
	client := &fakeStoreClient{receipt: activeReceipt()}
	awarder := &fakeAwarder{inserted: true}
	svc := newVerifyService(repo, client, "play_store").WithTrophyAwarder(awarder)

	view, err := svc.VerifyPurchase(context.Background(), verifyUserID, usecase.VerifyPurchaseInput{
		Provider:      "play_store",
		ProductID:     entity.PlayProductMonthly,
		PurchaseToken: "token-001",
	})
	if err != nil {
		t.Fatalf("VerifyPurchase returned error: %v", err)
	}

	if awarder.calls != 1 {
		t.Fatalf("badge award calls = %d, want 1", awarder.calls)
	}
	if awarder.code != "first_pro_member" || awarder.userID != verifyUserID {
		t.Errorf("awarded %q to %q, want first_pro_member to %q", awarder.code, awarder.userID, verifyUserID)
	}
	if len(view.NewlyUnlocked) != 1 || view.NewlyUnlocked[0] != "first_pro_member" {
		t.Errorf("newlyUnlocked = %v, want [first_pro_member]", view.NewlyUnlocked)
	}
}

func TestVerifyPurchase_DoesNotAwardDuringTrial(t *testing.T) {
	repo := newMemorySubRepo()
	trial := activeReceipt()
	trial.TrialPeriod = true
	awarder := &fakeAwarder{inserted: true}
	svc := newVerifyService(repo, &fakeStoreClient{receipt: trial}, "play_store").
		WithTrophyAwarder(awarder)

	view, err := svc.VerifyPurchase(context.Background(), verifyUserID, usecase.VerifyPurchaseInput{
		Provider:      "play_store",
		ProductID:     entity.PlayProductMonthly,
		PurchaseToken: "token-001",
	})
	if err != nil {
		t.Fatalf("VerifyPurchase returned error: %v", err)
	}

	if awarder.calls != 0 {
		t.Errorf("badge awarded during a trial; calls = %d, want 0", awarder.calls)
	}
	if len(view.NewlyUnlocked) != 0 {
		t.Errorf("newlyUnlocked = %v, want empty", view.NewlyUnlocked)
	}
}

func TestVerifyPurchase_DoesNotRepeatExistingBadge(t *testing.T) {
	repo := newMemorySubRepo()
	awarder := &fakeAwarder{inserted: false}
	svc := newVerifyService(repo, &fakeStoreClient{receipt: activeReceipt()}, "play_store").
		WithTrophyAwarder(awarder)

	view, err := svc.VerifyPurchase(context.Background(), verifyUserID, usecase.VerifyPurchaseInput{
		Provider:      "play_store",
		ProductID:     entity.PlayProductMonthly,
		PurchaseToken: "token-001",
	})
	if err != nil {
		t.Fatalf("VerifyPurchase returned error: %v", err)
	}

	if len(view.NewlyUnlocked) != 0 {
		t.Errorf("newlyUnlocked = %v, want empty for an already earned badge", view.NewlyUnlocked)
	}
}
