package usecase

import (
	"context"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"qurafy-services/pkg/database"
)

type noopTx struct{}

func (noopTx) PgxTx() pgx.Tx                  { return nil }
func (noopTx) Commit(context.Context) error   { return nil }
func (noopTx) Rollback(context.Context) error { return nil }

type noopBeginner struct{}

func (noopBeginner) BeginTx(context.Context) (database.Tx, error) { return noopTx{}, nil }

func TestAwardSpecialStoresOnce(t *testing.T) {
	repo := &fakeRepository{trophies: map[string]time.Time{}}
	svc := New(repo, noopBeginner{})

	inserted, err := svc.AwardSpecial(context.Background(), "user-1", "first_pro_member")
	if err != nil {
		t.Fatalf("AwardSpecial: %v", err)
	}
	if !inserted {
		t.Fatal("first award must report inserted")
	}

	inserted, err = svc.AwardSpecial(context.Background(), "user-1", "first_pro_member")
	if err != nil {
		t.Fatalf("AwardSpecial second call: %v", err)
	}
	if inserted {
		t.Fatal("second award must not report inserted")
	}
}

func TestPendingSpecialUntilAcknowledged(t *testing.T) {
	repo := &fakeRepository{trophies: map[string]time.Time{}}
	svc := New(repo, noopBeginner{})
	ctx := context.Background()

	if _, err := svc.AwardSpecial(ctx, "user-1", "first_pro_member"); err != nil {
		t.Fatalf("AwardSpecial: %v", err)
	}

	pending, err := svc.PendingSpecial(ctx, "user-1")
	if err != nil {
		t.Fatalf("PendingSpecial: %v", err)
	}
	if len(pending) != 1 || pending[0] != "first_pro_member" {
		t.Fatalf("pending = %v, want [first_pro_member]", pending)
	}

	// Unknown and duplicate codes are ignored, and acknowledging must not fail.
	if err := svc.AcknowledgeSpecial(ctx, "user-1", []string{"unknown", "first_pro_member", "first_pro_member"}); err != nil {
		t.Fatalf("AcknowledgeSpecial: %v", err)
	}

	pending, err = svc.PendingSpecial(ctx, "user-1")
	if err != nil {
		t.Fatalf("PendingSpecial after ack: %v", err)
	}
	if len(pending) != 0 {
		t.Fatalf("pending after ack = %v, want empty", pending)
	}

	// Idempotent: a second acknowledgement of the same code is a no-op.
	if err := svc.AcknowledgeSpecial(ctx, "user-1", []string{"first_pro_member"}); err != nil {
		t.Fatalf("second AcknowledgeSpecial: %v", err)
	}
}

func TestRevokeSpecialRemovesAndCanBeAwardedAgain(t *testing.T) {
	repo := &fakeRepository{trophies: map[string]time.Time{}}
	svc := New(repo, noopBeginner{})
	ctx := context.Background()

	if inserted, err := svc.AwardSpecial(ctx, "user-1", "supporter_qurafy"); err != nil || !inserted {
		t.Fatalf("AwardSpecial: inserted=%v err=%v", inserted, err)
	}

	removed, err := svc.RevokeSpecial(ctx, "user-1", "supporter_qurafy")
	if err != nil {
		t.Fatalf("RevokeSpecial: %v", err)
	}
	if !removed {
		t.Fatal("an existing badge must report removed")
	}
	if _, exists := repo.trophies["supporter_qurafy"]; exists {
		t.Error("badge row survived the revoke")
	}

	// A revoked badge is gone for good: revoking again is a no-op, and a later
	// award inserts a fresh row.
	if removed, err := svc.RevokeSpecial(ctx, "user-1", "supporter_qurafy"); err != nil || removed {
		t.Errorf("second revoke: removed=%v err=%v", removed, err)
	}
	if inserted, err := svc.AwardSpecial(ctx, "user-1", "supporter_qurafy"); err != nil || !inserted {
		t.Errorf("re-award: inserted=%v err=%v", inserted, err)
	}
}
