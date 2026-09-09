package database

import (
	"context"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type TxBeginner interface {
	BeginTx(ctx context.Context) (Tx, error)
}

type Tx interface {
	PgxTx() pgx.Tx
	Commit(ctx context.Context) error
	Rollback(ctx context.Context) error
}

func NewTxBeginner(pool *pgxpool.Pool) TxBeginner {
	return &poolTxBeginner{pool: pool}
}

type poolTxBeginner struct {
	pool *pgxpool.Pool
}

func (b *poolTxBeginner) BeginTx(ctx context.Context) (Tx, error) {
	tx, err := b.pool.Begin(ctx)
	if err != nil {
		return nil, err
	}

	return &poolTx{tx: tx}, nil
}

type poolTx struct {
	tx   pgx.Tx
	done bool
}

func (t *poolTx) PgxTx() pgx.Tx { return t.tx }

func (t *poolTx) Commit(ctx context.Context) error {
	t.done = true
	return t.tx.Commit(ctx)
}

func (t *poolTx) Rollback(ctx context.Context) error {
	if t.done {
		return nil
	}

	t.done = true
	return t.tx.Rollback(ctx)
}
