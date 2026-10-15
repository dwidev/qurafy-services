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
