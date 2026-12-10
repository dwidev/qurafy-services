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
