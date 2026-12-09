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
