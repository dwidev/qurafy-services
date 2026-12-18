package usecase_test

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"net/http"
	"strings"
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
	receipt      iap.Receipt
	err          error
	lastQry      iap.ReceiptQuery
	calls        int
	consumeErr   error
	consumeCalls int
	lastConsume  iap.ReceiptQuery
}

func (f *fakeStoreClient) VerifyReceipt(_ context.Context, query iap.ReceiptQuery) (iap.Receipt, error) {
	f.calls++
	f.lastQry = query
	if f.err != nil {
		return iap.Receipt{}, f.err
	}
	return f.receipt, nil
}

func (f *fakeStoreClient) ConsumeProduct(_ context.Context, query iap.ReceiptQuery) error {
	f.consumeCalls++
	f.lastConsume = query
	return f.consumeErr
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
		ProductID:     "qurafy_pro_not_a_sku",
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
	calls     int
	userID    string
	code      string
	inserted  bool
	pending   map[string][]string
	awarded   map[string]map[string]bool
	revokeErr error
}

func (f *fakeAwarder) AwardSpecial(_ context.Context, userID, code string) (bool, error) {
	f.calls++
	f.userID = userID
	f.code = code
	if !f.inserted {
		return false, nil
	}

	if f.awarded == nil {
		f.awarded = make(map[string]map[string]bool)
	}
	if f.awarded[userID] == nil {
		f.awarded[userID] = make(map[string]bool)
	}
	if f.awarded[userID][code] {
		return false, nil
	}
	f.awarded[userID][code] = true

	if f.pending == nil {
		f.pending = make(map[string][]string)
	}
	f.pending[userID] = append(f.pending[userID], code)

	return true, nil
}

func (f *fakeAwarder) PendingSpecial(_ context.Context, userID string) ([]string, error) {
	return f.pending[userID], nil
}

// RevokeSpecial mirrors the store: the badge disappears from both the shelf and
// the pending set.
func (f *fakeAwarder) RevokeSpecial(_ context.Context, userID, code string) (bool, error) {
	if f.revokeErr != nil {
		return false, f.revokeErr
	}

	removed := false
	if f.awarded != nil && f.awarded[userID][code] {
		delete(f.awarded[userID], code)
		removed = true
	}

	if f.pending != nil {
		kept := make([]string, 0, len(f.pending[userID]))
		for _, existing := range f.pending[userID] {
			if existing == code {
				removed = true
				continue
			}
			kept = append(kept, existing)
		}
		f.pending[userID] = kept
	}

	return removed, nil
}

func (f *fakeAwarder) AcknowledgeSpecial(_ context.Context, userID string, codes []string) error {
	if f.pending == nil {
		return nil
	}

	acked := make(map[string]struct{}, len(codes))
	for _, code := range codes {
		acked[code] = struct{}{}
	}

	pending := make([]string, 0, len(f.pending[userID]))
	for _, code := range f.pending[userID] {
		if _, seen := acked[code]; seen {
			continue
		}
		pending = append(pending, code)
	}
	f.pending[userID] = pending

	return nil
}

// pendingAwarder is a fake whose pending badges belong to named readers, so a
// test can prove one reader's acknowledgement does not clear another's.
type pendingAwarder struct {
	pending map[string][]string
	acked   map[string][]string
}

func (f *pendingAwarder) AwardSpecial(context.Context, string, string) (bool, error) {
	return false, nil
}

func (f *pendingAwarder) PendingSpecial(_ context.Context, userID string) ([]string, error) {
	return f.pending[userID], nil
}

func (f *pendingAwarder) AcknowledgeSpecial(_ context.Context, userID string, codes []string) error {
	if f.acked == nil {
		f.acked = make(map[string][]string)
	}

	acked := make(map[string]struct{}, len(codes))
	for _, code := range codes {
		acked[code] = struct{}{}
	}

	remaining := make([]string, 0, len(f.pending[userID]))
	for _, code := range f.pending[userID] {
		if _, seen := acked[code]; seen {
			f.acked[userID] = append(f.acked[userID], code)
			continue
		}
		remaining = append(remaining, code)
	}
	f.pending[userID] = remaining

	return nil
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

// The app learns about badges from the entitlements read, not only from the
// verify response: a badge awarded by an RTDN renewal must still arrive.
func TestGetEntitlements_ReturnsPendingBadgesUntilAcknowledged(t *testing.T) {
	repo := newMemorySubRepo()
	awarder := &pendingAwarder{pending: map[string][]string{
		verifyUserID: {"first_pro_member"},
	}}
	svc := newVerifyService(repo, nil, "play_store").WithTrophyAwarder(awarder)

	view, err := svc.GetEntitlements(context.Background(), verifyUserID)
	if err != nil {
		t.Fatalf("GetEntitlements: %v", err)
	}
	if len(view.NewlyUnlocked) != 1 || view.NewlyUnlocked[0] != "first_pro_member" {
		t.Fatalf("newlyUnlocked = %v, want [first_pro_member]", view.NewlyUnlocked)
	}

	if err := svc.AcknowledgeEntitlements(context.Background(), verifyUserID, []string{"first_pro_member"}); err != nil {
		t.Fatalf("AcknowledgeEntitlements: %v", err)
	}

	view, err = svc.GetEntitlements(context.Background(), verifyUserID)
	if err != nil {
		t.Fatalf("GetEntitlements after ack: %v", err)
	}
	if len(view.NewlyUnlocked) != 0 {
		t.Fatalf("newlyUnlocked after ack = %v, want empty", view.NewlyUnlocked)
	}

	// Idempotent: acknowledging again succeeds and changes nothing.
	if err := svc.AcknowledgeEntitlements(context.Background(), verifyUserID, []string{"first_pro_member"}); err != nil {
		t.Fatalf("second AcknowledgeEntitlements: %v", err)
	}
}

func TestAcknowledgeEntitlements_IgnoresUnknownAndOtherReadersCodes(t *testing.T) {
	awarder := &pendingAwarder{
		pending: map[string][]string{
			"user-a": {"first_pro_member"},
			"user-b": {"pioneer_qurafy"},
		},
		acked: map[string][]string{},
	}
	svc := newVerifyService(newMemorySubRepo(), nil, "play_store").WithTrophyAwarder(awarder)

	// Unknown code and a code belonging to user-a are both ignored for user-b.
	if err := svc.AcknowledgeEntitlements(context.Background(), "user-b", []string{"unknown", "first_pro_member"}); err != nil {
		t.Fatalf("AcknowledgeEntitlements: %v", err)
	}

	view, err := svc.GetEntitlements(context.Background(), "user-a")
	if err != nil {
		t.Fatalf("GetEntitlements user-a: %v", err)
	}
	if len(view.NewlyUnlocked) != 1 || view.NewlyUnlocked[0] != "first_pro_member" {
		t.Errorf("user-a newlyUnlocked = %v, want its own badge untouched", view.NewlyUnlocked)
	}

	view, err = svc.GetEntitlements(context.Background(), "user-b")
	if err != nil {
		t.Fatalf("GetEntitlements user-b: %v", err)
	}
	if len(view.NewlyUnlocked) != 1 || view.NewlyUnlocked[0] != "pioneer_qurafy" {
		t.Errorf("user-b newlyUnlocked = %v, want pioneer_qurafy untouched", view.NewlyUnlocked)
	}

	if err := svc.AcknowledgeEntitlements(context.Background(), "user-b", []string{"pioneer_qurafy"}); err != nil {
		t.Fatalf("AcknowledgeEntitlements user-b own code: %v", err)
	}

	view, err = svc.GetEntitlements(context.Background(), "user-b")
	if err != nil {
		t.Fatalf("GetEntitlements user-b after ack: %v", err)
	}
	if len(view.NewlyUnlocked) != 0 {
		t.Errorf("user-b newlyUnlocked after ack = %v, want empty", view.NewlyUnlocked)
	}
}

// Verify and the plain entitlements read must report the same pending set, so
// the app cannot see a badge in one response and miss it in the other.
func TestVerifyAndGetEntitlementsSharePendingBadges(t *testing.T) {
	repo := newMemorySubRepo()
	awarder := &fakeAwarder{inserted: true}
	svc := newVerifyService(repo, &fakeStoreClient{receipt: activeReceipt()}, "play_store").
		WithTrophyAwarder(awarder)

	verified, err := svc.VerifyPurchase(context.Background(), verifyUserID, usecase.VerifyPurchaseInput{
		Provider:      "play_store",
		ProductID:     entity.PlayProductMonthly,
		PurchaseToken: "token-001",
	})
	if err != nil {
		t.Fatalf("VerifyPurchase: %v", err)
	}

	got, err := svc.GetEntitlements(context.Background(), verifyUserID)
	if err != nil {
		t.Fatalf("GetEntitlements: %v", err)
	}

	if len(verified.NewlyUnlocked) != 1 || len(got.NewlyUnlocked) != 1 {
		t.Fatalf("verified = %v, get = %v, want the same single badge", verified.NewlyUnlocked, got.NewlyUnlocked)
	}
	if verified.NewlyUnlocked[0] != got.NewlyUnlocked[0] {
		t.Errorf("verified %v != get %v", verified.NewlyUnlocked, got.NewlyUnlocked)
	}
}

// A lifetime purchase is a one-time product: Pro with no expiry and no
// "cancels at period end" marker.
func TestVerifyPurchase_LifetimeGrantsProWithoutExpiry(t *testing.T) {
	repo := newMemorySubRepo()
	client := &fakeStoreClient{receipt: iap.Receipt{
		Provider:      "play_store",
		ProductID:     entity.PlayProductLifetime,
		TransactionID: "GPA.1111-2222-3333",
		PurchaseToken: "token-lifetime",
		PurchasedAt:   time.Now().Add(-time.Minute),
		Environment:   "production",
		State:         iap.StateActive,
		OneTime:       true,
	}}
	svc := newVerifyService(repo, client, "play_store")

	view, err := svc.VerifyPurchase(context.Background(), verifyUserID, usecase.VerifyPurchaseInput{
		Provider:      "play_store",
		ProductID:     entity.PlayProductLifetime,
		PurchaseToken: "token-lifetime",
	})
	if err != nil {
		t.Fatalf("VerifyPurchase: %v", err)
	}

	if client.lastQry.ProductType != iap.ProductTypeOneTime {
		t.Errorf("store query type = %q, want one_time", client.lastQry.ProductType)
	}
	if view.Tier != entity.TierPro || view.ExpiresAt != nil {
		t.Fatalf("view = %+v, want Pro with no expiry", view)
	}

	stored := repo.latestSubs[verifyUserID]
	if stored.ProductID != entity.PlayProductLifetime {
		t.Errorf("stored product = %q, want lifetime", stored.ProductID)
	}
	if stored.Status != entity.StatusActive {
		t.Errorf("stored status = %q, want active", stored.Status)
	}
	if stored.ExpiresAt != nil {
		t.Errorf("stored expiry = %v, want none", stored.ExpiresAt)
	}
	if stored.CancelAtPeriodEnd {
		t.Error("a one-time purchase never cancels at a period end")
	}
}

// Verify is the first moment the reader is known, so it writes the canonical
// purchase event that the early, readerless RTDN could not.
func TestVerifyPurchase_WritesCanonicalPurchaseEvent(t *testing.T) {
	repo := newMemorySubRepo()
	svc := newVerifyService(repo, &fakeStoreClient{receipt: activeReceipt()}, "play_store")

	if _, err := svc.VerifyPurchase(context.Background(), verifyUserID, usecase.VerifyPurchaseInput{
		Provider:      "play_store",
		ProductID:     entity.PlayProductMonthly,
		PurchaseToken: "token-001",
	}); err != nil {
		t.Fatalf("VerifyPurchase: %v", err)
	}

	event, ok := repo.events["purchase:txn-001"]
	if !ok {
		t.Fatalf("purchase event not written; events = %v", keys(repo.events))
	}
	if event.EventType != "purchase" {
		t.Errorf("event type = %q, want purchase", event.EventType)
	}
	if event.UserID != verifyUserID {
		t.Errorf("event user = %q, want %q", event.UserID, verifyUserID)
	}
	if event.Provider != entity.ProviderPlayStore {
		t.Errorf("event provider = %q", event.Provider)
	}
	if event.ProductID != entity.PlayProductMonthly {
		t.Errorf("event product = %q", event.ProductID)
	}
	if event.Status != entity.StatusActive {
		t.Errorf("event status = %q, want active", event.Status)
	}
	if event.ExpiresAt == nil {
		t.Error("subscription purchase event must carry the expiry")
	}
}

func TestVerifyPurchase_RepeatVerifyKeepsOnePurchaseEvent(t *testing.T) {
	repo := newMemorySubRepo()
	svc := newVerifyService(repo, &fakeStoreClient{receipt: activeReceipt()}, "play_store")

	input := usecase.VerifyPurchaseInput{
		Provider:      "play_store",
		ProductID:     entity.PlayProductMonthly,
		PurchaseToken: "token-001",
	}
	for i := 0; i < 2; i++ {
		if _, err := svc.VerifyPurchase(context.Background(), verifyUserID, input); err != nil {
			t.Fatalf("VerifyPurchase %d: %v", i+1, err)
		}
	}

	if got := countPurchaseEvents(repo); got != 1 {
		t.Errorf("purchase events = %d, want 1 after a repeated verify", got)
	}
}

func TestVerifyPurchase_LifetimeWritesPurchaseEvent(t *testing.T) {
	repo := newMemorySubRepo()
	svc := newVerifyService(repo, &fakeStoreClient{receipt: iap.Receipt{
		Provider:      "play_store",
		ProductID:     entity.PlayProductLifetime,
		TransactionID: "GPA.1",
		PurchaseToken: "token-life",
		PurchasedAt:   time.Now(),
		Environment:   "production",
		State:         iap.StateActive,
		OneTime:       true,
	}}, "play_store")

	if _, err := svc.VerifyPurchase(context.Background(), verifyUserID, usecase.VerifyPurchaseInput{
		Provider:      "play_store",
		ProductID:     entity.PlayProductLifetime,
		PurchaseToken: "token-life",
	}); err != nil {
		t.Fatalf("VerifyPurchase: %v", err)
	}

	event, ok := repo.events["purchase:GPA.1"]
	if !ok {
		t.Fatalf("lifetime purchase event not written; events = %v", keys(repo.events))
	}
	if event.ProductID != entity.PlayProductLifetime {
		t.Errorf("event product = %q, want lifetime", event.ProductID)
	}
	if event.ExpiresAt != nil {
		t.Errorf("lifetime event expiry = %v, want none", event.ExpiresAt)
	}
	if !strings.Contains(string(event.Payload), `"productType":2`) {
		t.Errorf("lifetime payload must mark the one-time product: %s", event.Payload)
	}
}

func TestSubscriptionHistory_IncludesPurchaseFromVerify(t *testing.T) {
	repo := newMemorySubRepo()
	svc := newVerifyService(repo, &fakeStoreClient{receipt: activeReceipt()}, "play_store")
	ctx := context.Background()

	input := usecase.VerifyPurchaseInput{
		Provider:      "play_store",
		ProductID:     entity.PlayProductMonthly,
		PurchaseToken: "token-001",
	}
	if _, err := svc.VerifyPurchase(ctx, verifyUserID, input); err != nil {
		t.Fatalf("VerifyPurchase: %v", err)
	}

	history, err := svc.SubscriptionHistory(ctx, verifyUserID, 0)
	if err != nil {
		t.Fatalf("SubscriptionHistory: %v", err)
	}
	if len(history.Entries) != 2 {
		t.Fatalf("entries = %+v, want current + purchase", history.Entries)
	}
	if history.Entries[0].Type != "current" || history.Entries[1].Type != "purchase" {
		t.Errorf("entry types = %q, %q; want current, purchase", history.Entries[0].Type, history.Entries[1].Type)
	}
	if history.Entries[1].ProductID != entity.PlayProductMonthly {
		t.Errorf("purchase product = %q", history.Entries[1].ProductID)
	}

	if _, err := svc.VerifyPurchase(ctx, verifyUserID, input); err != nil {
		t.Fatalf("repeated VerifyPurchase: %v", err)
	}
	history, err = svc.SubscriptionHistory(ctx, verifyUserID, 0)
	if err != nil {
		t.Fatalf("SubscriptionHistory after replay: %v", err)
	}
	if len(history.Entries) != 2 {
		t.Errorf("entries after replay = %+v, want the purchase not duplicated", history.Entries)
	}
}

func countPurchaseEvents(repo *memorySubRepo) int {
	count := 0
	for _, event := range repo.events {
		if event.EventType == "purchase" {
			count++
		}
	}
	return count
}

func keys(events map[string]entity.SubscriptionEvent) []string {
	names := make([]string, 0, len(events))
	for name := range events {
		names = append(names, name)
	}
	return names
}

// Re-verifying a refunded token must not revive Pro.
func TestVerifyPurchase_DoesNotReviveRefundedSubscription(t *testing.T) {
	repo := newMemorySubRepo()
	repo.latestSubs[verifyUserID] = entity.Subscription{
		UserID:        verifyUserID,
		Tier:          entity.TierPro,
		Status:        entity.StatusRefunded,
		Provider:      entity.ProviderPlayStore,
		ProviderSubID: stringPtr("txn-001"),
		StartedAt:     time.Now().Add(-48 * time.Hour),
	}
	awarder := &fakeAwarder{inserted: true}
	svc := newVerifyService(repo, &fakeStoreClient{receipt: activeReceipt()}, "play_store").
		WithTrophyAwarder(awarder)

	view, err := svc.VerifyPurchase(context.Background(), verifyUserID, usecase.VerifyPurchaseInput{
		Provider:      "play_store",
		ProductID:     entity.PlayProductMonthly,
		PurchaseToken: "token-001",
	})
	if err != nil {
		t.Fatalf("VerifyPurchase: %v", err)
	}

	if view.Tier != entity.TierFree {
		t.Errorf("tier = %q, want free after a refund", view.Tier)
	}
	if stored := repo.latestSubs[verifyUserID]; stored.Status != entity.StatusRefunded {
		t.Errorf("stored status = %q, want refunded kept", stored.Status)
	}
	if awarder.calls != 0 {
		t.Errorf("badge awarded for a refunded token: calls = %d", awarder.calls)
	}
	if _, ok := repo.verifications["play_store|txn-001|production"]; ok {
		t.Error("a refunded token must not write a fresh verification row")
	}
}

// A genuinely new store identity is a new purchase, refunded history or not.
func TestVerifyPurchase_NewTokenAfterRefundStillActivates(t *testing.T) {
	repo := newMemorySubRepo()
	repo.latestSubs[verifyUserID] = entity.Subscription{
		UserID:        verifyUserID,
		Tier:          entity.TierPro,
		Status:        entity.StatusRefunded,
		Provider:      entity.ProviderPlayStore,
		ProviderSubID: stringPtr("txn-old"),
		StartedAt:     time.Now().Add(-48 * time.Hour),
	}

	receipt := activeReceipt()
	receipt.TransactionID = "txn-new"
	receipt.PurchaseToken = "token-new"
	svc := newVerifyService(repo, &fakeStoreClient{receipt: receipt}, "play_store")

	view, err := svc.VerifyPurchase(context.Background(), verifyUserID, usecase.VerifyPurchaseInput{
		Provider:      "play_store",
		ProductID:     entity.PlayProductMonthly,
		PurchaseToken: "token-new",
	})
	if err != nil {
		t.Fatalf("VerifyPurchase: %v", err)
	}

	if view.Tier != entity.TierPro {
		t.Errorf("tier = %q, want pro for a new purchase", view.Tier)
	}
	if stored := repo.latestSubs[verifyUserID]; stored.Status != entity.StatusActive {
		t.Errorf("stored status = %q, want active", stored.Status)
	}
}

// A store purchase belongs to the account that bought it. Replaying it from
// another account must not move the entitlement.
func TestVerifyPurchase_RefusesTokenOwnedByAnotherUser(t *testing.T) {
	repo := newMemorySubRepo()
	owned := entity.Subscription{
		UserID:        "user-a",
		Tier:          entity.TierPro,
		Status:        entity.StatusActive,
		Provider:      entity.ProviderPlayStore,
		ProviderSubID: stringPtr("txn-001"),
		StartedAt:     time.Now().Add(-time.Hour),
	}
	repo.latestSubs["user-a"] = owned
	repo.activeSubs["user-a"] = owned

	awarder := &fakeAwarder{inserted: true}
	svc := newVerifyService(repo, &fakeStoreClient{receipt: activeReceipt()}, "play_store").
		WithTrophyAwarder(awarder)

	_, err := svc.VerifyPurchase(context.Background(), "user-b", usecase.VerifyPurchaseInput{
		Provider:      "play_store",
		ProductID:     entity.PlayProductMonthly,
		PurchaseToken: "token-001",
	})

	if got := errorCode(err); got != "PURCHASE_ALREADY_LINKED" {
		t.Fatalf("error code = %q, want PURCHASE_ALREADY_LINKED", got)
	}
	var appErr *apperror.Error
	if !errors.As(err, &appErr) || appErr.HTTPStatus != http.StatusConflict {
		t.Errorf("error = %v, want HTTP 409", err)
	}

	stored := repo.latestSubs["user-a"]
	if stored.UserID != "user-a" || stored.Status != entity.StatusActive {
		t.Errorf("owner row changed: %+v", stored)
	}
	if _, moved := repo.latestSubs["user-b"]; moved {
		t.Error("the purchase was moved to the other user")
	}
	if len(repo.verifications) != 0 {
		t.Error("a rejected verification must not leave a verification row")
	}
	if got := countPurchaseEvents(repo); got != 0 {
		t.Errorf("purchase events = %d, want none", got)
	}
	if awarder.calls != 0 {
		t.Errorf("badge awarded on a rejected verify: calls = %d", awarder.calls)
	}
}

func TestVerifyPurchase_RefusesLifetimeOwnedByAnotherUser(t *testing.T) {
	repo := newMemorySubRepo()
	owned := entity.Subscription{
		UserID:        "user-a",
		Tier:          entity.TierPro,
		Status:        entity.StatusActive,
		Provider:      entity.ProviderPlayStore,
		ProviderSubID: stringPtr("GPA.9"),
		StartedAt:     time.Now().Add(-time.Hour),
		ProductID:     entity.PlayProductLifetime,
	}
	repo.latestSubs["user-a"] = owned
	repo.activeSubs["user-a"] = owned

	receipt := iap.Receipt{
		Provider:      "play_store",
		ProductID:     entity.PlayProductLifetime,
		TransactionID: "GPA.9",
		PurchaseToken: "token-life",
		PurchasedAt:   time.Now(),
		Environment:   "production",
		State:         iap.StateActive,
		OneTime:       true,
	}
	svc := newVerifyService(repo, &fakeStoreClient{receipt: receipt}, "play_store")

	_, err := svc.VerifyPurchase(context.Background(), "user-b", usecase.VerifyPurchaseInput{
		Provider:      "play_store",
		ProductID:     entity.PlayProductLifetime,
		PurchaseToken: "token-life",
	})
	if got := errorCode(err); got != "PURCHASE_ALREADY_LINKED" {
		t.Fatalf("error code = %q, want PURCHASE_ALREADY_LINKED", got)
	}
	if stored := repo.latestSubs["user-a"]; stored.Status != entity.StatusActive || stored.UserID != "user-a" {
		t.Errorf("owner row changed: %+v", stored)
	}
}

// The original buyer can verify again: the guard only blocks a different user.
func TestVerifyPurchase_OwnerCanVerifyAgain(t *testing.T) {
	repo := newMemorySubRepo()
	owned := entity.Subscription{
		UserID:        verifyUserID,
		Tier:          entity.TierPro,
		Status:        entity.StatusActive,
		Provider:      entity.ProviderPlayStore,
		ProviderSubID: stringPtr("txn-001"),
		StartedAt:     time.Now().Add(-time.Hour),
	}
	repo.latestSubs[verifyUserID] = owned
	repo.activeSubs[verifyUserID] = owned

	svc := newVerifyService(repo, &fakeStoreClient{receipt: activeReceipt()}, "play_store")
	view, err := svc.VerifyPurchase(context.Background(), verifyUserID, usecase.VerifyPurchaseInput{
		Provider:      "play_store",
		ProductID:     entity.PlayProductMonthly,
		PurchaseToken: "token-001",
	})
	if err != nil {
		t.Fatalf("VerifyPurchase by the owner: %v", err)
	}
	if view.Tier != entity.TierPro {
		t.Errorf("tier = %q, want pro", view.Tier)
	}
}

func (f *pendingAwarder) RevokeSpecial(_ context.Context, userID, code string) (bool, error) {
	return false, nil
}

func TestVerifyPurchase_StoreAccountBinding(t *testing.T) {
	hash := sha256.Sum256([]byte(verifyUserID))
	matching := hex.EncodeToString(hash[:])[:32]
	uuidForm := matching[0:8] + "-" + matching[8:12] + "-" + matching[12:16] + "-" + matching[16:20] + "-" + matching[20:32]

	cases := []struct {
		name      string
		accountID string
		wantCode  string
	}{
		{name: "missing binding is allowed for old purchases", accountID: "", wantCode: ""},
		{name: "matching play hash passes", accountID: matching, wantCode: ""},
		{name: "matching apple uuid passes", accountID: uuidForm, wantCode: ""},
		{name: "mismatched account is rejected", accountID: "someone-else-hash", wantCode: "PURCHASE_ACCOUNT_MISMATCH"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			repo := newMemorySubRepo()
			receipt := activeReceipt()
			receipt.AccountID = tc.accountID
			client := &fakeStoreClient{receipt: receipt}
			svc := newVerifyService(repo, client, "play_store")

			_, err := svc.VerifyPurchase(context.Background(), verifyUserID, usecase.VerifyPurchaseInput{
				Provider: "play_store", ProductID: entity.PlayProductMonthly, PurchaseToken: "token-001",
			})
			if tc.wantCode == "" && err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if tc.wantCode != "" && errorCode(err) != tc.wantCode {
				t.Fatalf("code = %q, want %q", errorCode(err), tc.wantCode)
			}
			if tc.wantCode != "" && len(repo.Upserted()) != 0 {
				t.Fatal("mismatched account must not write a subscription")
			}
		})
	}
}
