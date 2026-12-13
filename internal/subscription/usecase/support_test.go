package usecase_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"qurafy-services/internal/subscription/entity"
	"qurafy-services/internal/subscription/iap"
	"qurafy-services/internal/subscription/usecase"
)

func supportReceipt(productID, transactionID, token string) iap.Receipt {
	return iap.Receipt{
		Provider:      "play_store",
		ProductID:     productID,
		TransactionID: transactionID,
		PurchaseToken: token,
		PurchasedAt:   time.Now(),
		Environment:   "production",
		State:         iap.StateActive,
		OneTime:       true,
	}
}

func verifySupportInput(productID, token string) usecase.VerifyPurchaseInput {
	return usecase.VerifyPurchaseInput{
		Provider:      "play_store",
		ProductID:     productID,
		PurchaseToken: token,
	}
}

func TestVerifySupport_FirstPurchaseRecordsContributionAndBadge(t *testing.T) {
	repo := newMemorySubRepo()
	client := &fakeStoreClient{receipt: supportReceipt(entity.SupportProduct19K, "GPA.SUPPORT", "token-support")}
	awarder := &fakeAwarder{inserted: true}
	svc := newVerifyService(repo, client, "play_store").WithTrophyAwarder(awarder)

	view, err := svc.VerifyPurchase(context.Background(), verifyUserID, verifySupportInput(entity.SupportProduct19K, "token-support"))
	if err != nil {
		t.Fatalf("VerifyPurchase: %v", err)
	}

	contribution, ok := repo.support[supportKey(entity.ProviderPlayStore, "token-support")]
	if !ok {
		t.Fatalf("contribution not recorded; support = %v", repo.support)
	}
	if contribution.UserID != verifyUserID || contribution.ProductID != entity.SupportProduct19K {
		t.Errorf("contribution = %+v", contribution)
	}
	if contribution.State != entity.SupportConsumed {
		t.Errorf("state = %q, want consumed", contribution.State)
	}

	if client.consumeCalls != 1 {
		t.Errorf("consume calls = %d, want 1", client.consumeCalls)
	}
	if client.lastConsume.ProductID != entity.SupportProduct19K {
		t.Errorf("consumed product = %q", client.lastConsume.ProductID)
	}

	if len(repo.latestSubs) != 0 || len(repo.upsertCalled) != 0 {
		t.Errorf("support must not write a subscription: %+v %+v", repo.latestSubs, repo.upsertCalled)
	}
	if view.Tier != entity.TierFree {
		t.Errorf("tier = %q, want free", view.Tier)
	}
	if len(view.NewlyUnlocked) != 1 || view.NewlyUnlocked[0] != "supporter_qurafy" {
		t.Errorf("newlyUnlocked = %v, want [supporter_qurafy]", view.NewlyUnlocked)
	}
}

func TestVerifySupport_SameTokenTwiceIsIdempotent(t *testing.T) {
	repo := newMemorySubRepo()
	client := &fakeStoreClient{receipt: supportReceipt(entity.SupportProduct19K, "GPA.SUPPORT", "token-support")}
	awarder := &fakeAwarder{inserted: true}
	svc := newVerifyService(repo, client, "play_store").WithTrophyAwarder(awarder)

	for i := 0; i < 2; i++ {
		if _, err := svc.VerifyPurchase(context.Background(), verifyUserID, verifySupportInput(entity.SupportProduct19K, "token-support")); err != nil {
			t.Fatalf("VerifyPurchase %d: %v", i+1, err)
		}
	}

	if len(repo.support) != 1 {
		t.Errorf("contributions = %d, want 1", len(repo.support))
	}
	if client.consumeCalls != 1 {
		t.Errorf("consume calls = %d, want 1 (a consumed purchase is not consumed again)", client.consumeCalls)
	}
	if len(awarder.pending[verifyUserID]) != 1 {
		t.Errorf("stored badges = %v, want one supporter_qurafy", awarder.pending[verifyUserID])
	}
}

func TestVerifySupport_SecondSupportDoesNotCelebrateAgain(t *testing.T) {
	ctx := context.Background()
	repo := newMemorySubRepo()
	client := &fakeStoreClient{receipt: supportReceipt(entity.SupportProduct19K, "GPA.SUPPORT1", "token-1")}
	awarder := &fakeAwarder{inserted: true}
	svc := newVerifyService(repo, client, "play_store").WithTrophyAwarder(awarder)

	if _, err := svc.VerifyPurchase(ctx, verifyUserID, verifySupportInput(entity.SupportProduct19K, "token-1")); err != nil {
		t.Fatalf("first VerifyPurchase: %v", err)
	}
	if err := svc.AcknowledgeEntitlements(ctx, verifyUserID, []string{"supporter_qurafy"}); err != nil {
		t.Fatalf("acknowledge: %v", err)
	}

	client.receipt = supportReceipt(entity.SupportProduct39K, "GPA.SUPPORT2", "token-2")
	view, err := svc.VerifyPurchase(ctx, verifyUserID, verifySupportInput(entity.SupportProduct39K, "token-2"))
	if err != nil {
		t.Fatalf("second VerifyPurchase: %v", err)
	}

	if len(repo.support) != 2 {
		t.Errorf("contributions = %d, want 2", len(repo.support))
	}
	if len(view.NewlyUnlocked) != 0 {
		t.Errorf("newlyUnlocked = %v, want empty for a repeat supporter", view.NewlyUnlocked)
	}
}

func TestVerifySupport_ConsumeFailureDoesNotFailVerifyAndRetries(t *testing.T) {
	ctx := context.Background()
	repo := newMemorySubRepo()
	client := &fakeStoreClient{
		receipt:    supportReceipt(entity.SupportProduct79K, "GPA.SUPPORT", "token-support"),
		consumeErr: errors.New("play is down"),
	}
	svc := newVerifyService(repo, client, "play_store")

	if _, err := svc.VerifyPurchase(ctx, verifyUserID, verifySupportInput(entity.SupportProduct79K, "token-support")); err != nil {
		t.Fatalf("verify must succeed even when consume fails: %v", err)
	}

	contribution := repo.support[supportKey(entity.ProviderPlayStore, "token-support")]
	if contribution.State != entity.SupportVerified {
		t.Errorf("state = %q, want verified", contribution.State)
	}
	if contribution.ConsumeAttempts != 1 {
		t.Errorf("consume attempts = %d, want 1", contribution.ConsumeAttempts)
	}

	// The next verify retries the consume.
	client.consumeErr = nil
	if _, err := svc.VerifyPurchase(ctx, verifyUserID, verifySupportInput(entity.SupportProduct79K, "token-support")); err != nil {
		t.Fatalf("retry verify: %v", err)
	}

	contribution = repo.support[supportKey(entity.ProviderPlayStore, "token-support")]
	if contribution.State != entity.SupportConsumed {
		t.Errorf("state after retry = %q, want consumed", contribution.State)
	}
	// One failed attempt plus the successful one.
	if contribution.ConsumeAttempts != 2 {
		t.Errorf("consume attempts after success = %d, want 2", contribution.ConsumeAttempts)
	}
}

func TestVerifySupport_RefusesPurchaseOwnedByAnotherUser(t *testing.T) {
	repo := newMemorySubRepo()
	repo.support[supportKey(entity.ProviderPlayStore, "token-support")] = entity.SupportContribution{
		UserID:        "user-a",
		Provider:      entity.ProviderPlayStore,
		ProviderSubID: "token-support",
		ProductID:     entity.SupportProduct19K,
		State:         entity.SupportConsumed,
	}
	awarder := &fakeAwarder{inserted: true}
	svc := newVerifyService(repo, &fakeStoreClient{
		receipt: supportReceipt(entity.SupportProduct19K, "GPA.SUPPORT", "token-support"),
	}, "play_store").WithTrophyAwarder(awarder)

	_, err := svc.VerifyPurchase(context.Background(), verifyUserID, verifySupportInput(entity.SupportProduct19K, "token-support"))
	if got := errorCode(err); got != "PURCHASE_ALREADY_LINKED" {
		t.Fatalf("error code = %q, want PURCHASE_ALREADY_LINKED", got)
	}
	if stored := repo.support[supportKey(entity.ProviderPlayStore, "token-support")]; stored.UserID != "user-a" {
		t.Errorf("contribution moved to %q", stored.UserID)
	}
	if awarder.calls != 0 {
		t.Errorf("badge awarded on a rejected support verify: calls = %d", awarder.calls)
	}
}

func TestProcessWebhookEvent_SupportPurchaseRetriesConsumeWithoutEntitlementChange(t *testing.T) {
	ctx := context.Background()
	repo := newMemorySubRepo()
	repo.support[supportKey(entity.ProviderPlayStore, "token-support")] = entity.SupportContribution{
		UserID:        verifyUserID,
		Provider:      entity.ProviderPlayStore,
		ProviderSubID: "token-support",
		ProductID:     entity.SupportProduct19K,
		State:         entity.SupportVerified,
	}
	client := &fakeStoreClient{}
	svc := newWebhookService(repo, nil, false).WithStoreClients(map[string]iap.StoreClient{
		iap.ProviderPlayStore: client,
	})

	raw := json.RawMessage(`{"providerSubId":"token-support","productId":"qurafy_support_19k","productType":2}`)
	if err := svc.ProcessWebhookEvent(ctx, "play_store", "evt-support", "purchase", raw); err != nil {
		t.Fatalf("ProcessWebhookEvent: %v", err)
	}

	if client.consumeCalls != 1 {
		t.Errorf("consume calls = %d, want the RTDN retry", client.consumeCalls)
	}
	if contribution := repo.support[supportKey(entity.ProviderPlayStore, "token-support")]; contribution.State != entity.SupportConsumed {
		t.Errorf("state = %q, want consumed", contribution.State)
	}
	if len(repo.latestSubs) != 0 {
		t.Errorf("support RTDN must not write a subscription: %+v", repo.latestSubs)
	}
}

// The badge belongs to readers who still have a support purchase that was not
// refunded: refunding the only one takes it back.
func TestProcessWebhookEvent_SupportRefundRevokesBadgeWhenNoActiveContribution(t *testing.T) {
	ctx := context.Background()
	repo := newMemorySubRepo()
	key := supportKey(entity.ProviderPlayStore, "token-support")
	repo.support[key] = entity.SupportContribution{
		UserID:        verifyUserID,
		Provider:      entity.ProviderPlayStore,
		ProviderSubID: "token-support",
		ProductID:     entity.SupportProduct19K,
		State:         entity.SupportConsumed,
	}
	awarder := &fakeAwarder{
		inserted: true,
		pending:  map[string][]string{verifyUserID: {"supporter_qurafy"}},
		awarded:  map[string]map[string]bool{verifyUserID: {"supporter_qurafy": true}},
	}
	svc := newWebhookService(repo, nil, false).WithTrophyAwarder(awarder)

	raw := json.RawMessage(`{"providerSubId":"token-support","productType":2}`)
	if err := svc.ProcessWebhookEvent(ctx, "play_store", "evt-support-refund", "refunded", raw); err != nil {
		t.Fatalf("ProcessWebhookEvent: %v", err)
	}

	if contribution := repo.support[key]; contribution.State != entity.SupportRefunded {
		t.Errorf("state = %q, want refunded", contribution.State)
	}
	if len(awarder.pending[verifyUserID]) != 0 {
		t.Errorf("badge was kept without an active contribution: %v", awarder.pending[verifyUserID])
	}
	if awarder.awarded[verifyUserID]["supporter_qurafy"] {
		t.Error("badge row still exists after the last contribution was refunded")
	}
	if _, exists := repo.support[key]; !exists {
		t.Error("refunding must not delete the contribution row")
	}
	if len(repo.latestSubs) != 0 {
		t.Errorf("support refund must not touch subscriptions: %+v", repo.latestSubs)
	}
}

func TestProcessWebhookEvent_SupportRefundKeepsBadgeWhenAnotherContributionRemains(t *testing.T) {
	ctx := context.Background()
	repo := newMemorySubRepo()
	refundedKey := supportKey(entity.ProviderPlayStore, "token-a")
	keptKey := supportKey(entity.ProviderPlayStore, "token-b")
	for _, key := range []string{refundedKey, keptKey} {
		repo.support[key] = entity.SupportContribution{
			UserID:        verifyUserID,
			Provider:      entity.ProviderPlayStore,
			ProviderSubID: strings.TrimPrefix(key, "play_store|"),
			ProductID:     entity.SupportProduct19K,
			State:         entity.SupportConsumed,
		}
	}
	awarder := &fakeAwarder{
		inserted: true,
		pending:  map[string][]string{verifyUserID: {"supporter_qurafy"}},
		awarded:  map[string]map[string]bool{verifyUserID: {"supporter_qurafy": true}},
	}
	svc := newWebhookService(repo, nil, false).WithTrophyAwarder(awarder)

	raw := json.RawMessage(`{"providerSubId":"token-a","productType":2}`)
	if err := svc.ProcessWebhookEvent(ctx, "play_store", "evt-support-refund", "refunded", raw); err != nil {
		t.Fatalf("ProcessWebhookEvent: %v", err)
	}

	if contribution := repo.support[refundedKey]; contribution.State != entity.SupportRefunded {
		t.Errorf("refunded state = %q", contribution.State)
	}
	if contribution := repo.support[keptKey]; contribution.State != entity.SupportConsumed {
		t.Errorf("other contribution changed: %q", contribution.State)
	}
	if len(awarder.pending[verifyUserID]) != 1 {
		t.Errorf("badge must stay while another contribution is active: %v", awarder.pending[verifyUserID])
	}
}

// After the badge is revoked, a new valid support awards it again, which is what
// makes the overlay show once more.
func TestSupportRefundThenNewSupportAwardsBadgeAgain(t *testing.T) {
	ctx := context.Background()
	repo := newMemorySubRepo()
	oldKey := supportKey(entity.ProviderPlayStore, "token-old")
	repo.support[oldKey] = entity.SupportContribution{
		UserID:        verifyUserID,
		Provider:      entity.ProviderPlayStore,
		ProviderSubID: "token-old",
		ProductID:     entity.SupportProduct19K,
		State:         entity.SupportConsumed,
	}
	awarder := &fakeAwarder{
		inserted: true,
		pending:  map[string][]string{verifyUserID: {"supporter_qurafy"}},
		awarded:  map[string]map[string]bool{verifyUserID: {"supporter_qurafy": true}},
	}
	webhookSvc := newWebhookService(repo, nil, false).WithTrophyAwarder(awarder)

	raw := json.RawMessage(`{"providerSubId":"token-old","productType":2}`)
	if err := webhookSvc.ProcessWebhookEvent(ctx, "play_store", "evt-support-refund", "refunded", raw); err != nil {
		t.Fatalf("refund: %v", err)
	}
	if len(awarder.pending[verifyUserID]) != 0 {
		t.Fatalf("badge was not revoked before the new support: %v", awarder.pending[verifyUserID])
	}

	verifySvc := newVerifyService(repo, &fakeStoreClient{
		receipt: supportReceipt(entity.SupportProduct39K, "", "token-new"),
	}, "play_store").WithTrophyAwarder(awarder)

	view, err := verifySvc.VerifyPurchase(ctx, verifyUserID, verifySupportInput(entity.SupportProduct39K, "token-new"))
	if err != nil {
		t.Fatalf("new support verify: %v", err)
	}
	if len(view.NewlyUnlocked) != 1 || view.NewlyUnlocked[0] != "supporter_qurafy" {
		t.Errorf("newlyUnlocked = %v, want the badge awarded again", view.NewlyUnlocked)
	}
	if len(awarder.pending[verifyUserID]) != 1 {
		t.Errorf("badge not stored again: %v", awarder.pending[verifyUserID])
	}
}

// A trophy-store failure must not fail the webhook or undo the refund.
func TestProcessWebhookEvent_SupportRefundSurvivesRevokeFailure(t *testing.T) {
	ctx := context.Background()
	repo := newMemorySubRepo()
	key := supportKey(entity.ProviderPlayStore, "token-support")
	repo.support[key] = entity.SupportContribution{
		UserID:        verifyUserID,
		Provider:      entity.ProviderPlayStore,
		ProviderSubID: "token-support",
		ProductID:     entity.SupportProduct19K,
		State:         entity.SupportConsumed,
	}
	awarder := &fakeAwarder{
		inserted:  true,
		revokeErr: errors.New("trophy store is down"),
		pending:   map[string][]string{verifyUserID: {"supporter_qurafy"}},
	}
	svc := newWebhookService(repo, nil, false).WithTrophyAwarder(awarder)

	raw := json.RawMessage(`{"providerSubId":"token-support","productType":2}`)
	if err := svc.ProcessWebhookEvent(ctx, "play_store", "evt-support-refund", "refunded", raw); err != nil {
		t.Fatalf("a revoke failure must not fail the webhook: %v", err)
	}

	if contribution := repo.support[key]; contribution.State != entity.SupportRefunded {
		t.Errorf("state = %q, want refunded recorded", contribution.State)
	}
	if _, exists := repo.support[key]; !exists {
		t.Error("the contribution row must stay")
	}
}

// A purchase the client SDK already consumed must be recorded as consumed, not
// retried forever.
func TestVerifySupport_AlreadyConsumedCountsAsSuccess(t *testing.T) {
	ctx := context.Background()
	repo := newMemorySubRepo()
	client := &fakeStoreClient{
		receipt:    supportReceipt(entity.SupportProduct19K, "GPA.SUPPORT", "token-support"),
		consumeErr: iap.ErrAlreadyConsumed,
	}
	svc := newVerifyService(repo, client, "play_store")

	if _, err := svc.VerifyPurchase(ctx, verifyUserID, verifySupportInput(entity.SupportProduct19K, "token-support")); err != nil {
		t.Fatalf("VerifyPurchase: %v", err)
	}

	contribution := repo.support[supportKey(entity.ProviderPlayStore, "token-support")]
	if contribution.State != entity.SupportConsumed {
		t.Errorf("state = %q, want consumed for an already consumed purchase", contribution.State)
	}
	if contribution.ConsumeAttempts != 1 {
		t.Errorf("consume attempts = %d, want 1", contribution.ConsumeAttempts)
	}
}

// A failed consume must leave a log a human can act on: store status and body,
// the retry count, and never the purchase token.
func TestVerifySupport_ConsumeFailureLogsPlayReason(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet {
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"purchaseState":0,"acknowledgementState":1,"orderId":"GPA.LOG","purchaseTimeMillis":"1700000000000"}`))
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = w.Write([]byte(`{"error":{"code":500,"message":"Backend Error","errors":[{"reason":"backendError"}]}}`))
	}))
	defer server.Close()

	client, err := iap.NewPlayClient(context.Background(), iap.PlayConfig{
		PackageName: "com.qurafy.app",
		HTTPClient:  server.Client(),
		BaseURL:     server.URL,
	})
	if err != nil {
		t.Fatalf("NewPlayClient: %v", err)
	}

	var logs bytes.Buffer
	repo := newMemorySubRepo()
	svc := newVerifyService(repo, client, "play_store").
		WithLogger(slog.New(slog.NewTextHandler(&logs, &slog.HandlerOptions{Level: slog.LevelDebug})))

	// The 500 is a store failure, not a consume completion: verify must still
	// succeed and the row must stay verified for a later retry.
	view, err := svc.VerifyPurchase(context.Background(), verifyUserID, verifySupportInput(entity.SupportProduct19K, "token-log"))
	if err != nil {
		t.Fatalf("verify must not fail on a consume error: %v", err)
	}
	if view.Tier != entity.TierFree {
		t.Errorf("support must not change the tier, got %q", view.Tier)
	}

	contribution := repo.support[supportKey(entity.ProviderPlayStore, "token-log")]
	if contribution.State != entity.SupportVerified {
		t.Errorf("state = %q, want verified for a later retry", contribution.State)
	}
	if contribution.ConsumeAttempts != 1 {
		t.Errorf("consume attempts = %d, want 1", contribution.ConsumeAttempts)
	}

	out := logs.String()
	for _, want := range []string{
		"support consume failed; will retry",
		"http_status=500",
		"consume_attempts=1",
		"Backend Error",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("consume log missing %q:\n%s", want, out)
		}
	}
	if strings.Contains(out, "token-log") {
		t.Errorf("the purchase token leaked into logs:\n%s", out)
	}
}

// A purchase can arrive once without the optional order id and once with it.
// Identity must stay the Play purchase token, or the same purchase becomes two
// contribution rows (one stuck verified, one consumed).
func TestVerifySupport_IdentityUsesPurchaseTokenNotOrderID(t *testing.T) {
	ctx := context.Background()
	repo := newMemorySubRepo()
	client := &fakeStoreClient{receipt: supportReceipt(entity.SupportProduct299K, "", "token-299")}
	awarder := &fakeAwarder{inserted: true}
	svc := newVerifyService(repo, client, "play_store").WithTrophyAwarder(awarder)

	if _, err := svc.VerifyPurchase(ctx, verifyUserID, verifySupportInput(entity.SupportProduct299K, "token-299")); err != nil {
		t.Fatalf("first verify (no order id): %v", err)
	}

	// The same purchase verifies again, this time carrying the Play order id.
	client.receipt = supportReceipt(entity.SupportProduct299K, "GPA.3304-5947-2884-61593", "token-299")
	if _, err := svc.VerifyPurchase(ctx, verifyUserID, verifySupportInput(entity.SupportProduct299K, "token-299")); err != nil {
		t.Fatalf("second verify (with order id): %v", err)
	}

	if len(repo.support) != 1 {
		t.Fatalf("contributions = %d, want 1; support = %v", len(repo.support), repo.support)
	}

	contribution, ok := repo.support[supportKey(entity.ProviderPlayStore, "token-299")]
	if !ok {
		t.Fatalf("contribution is not keyed by the purchase token: %v", repo.support)
	}
	if contribution.ProviderSubID != "token-299" {
		t.Errorf("provider_sub_id = %q, want the purchase token", contribution.ProviderSubID)
	}
	if contribution.State != entity.SupportConsumed {
		t.Errorf("state = %q, want consumed", contribution.State)
	}
}
