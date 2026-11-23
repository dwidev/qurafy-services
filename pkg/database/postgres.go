package database

import (
	"context"
	"fmt"
	"net/url"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

// Plafon pool default pgxpool adalah max(4, NumCPU) - di UAT (2 vCPU) itu 4
// koneksi, sementara job latar reminder dan notification masing-masing jalan
// dengan concurrency 8. Dengan plafon 4, request user mengantre di pool.Acquire
// tanpa timeout di belakang pekerjaan job; angkanya sendiri sudah terlihat di
// pg_stat_activity saat idle (3-4 koneksi terpakai).
//
// Nilai di bawah hanya dipakai kalau connection string tidak menyebut
// pool_max_conns / pool_min_conns, supaya operator tetap bisa menimpanya per
// environment tanpa mengubah kode.
const (
	defaultMaxConns = 20
	defaultMinConns = 2
)

func NewPool(ctx context.Context, databaseURL string) (*pgxpool.Pool, error) {
	poolConfig, err := pgxpool.ParseConfig(databaseURL)
	if err != nil {
		return nil, fmt.Errorf("parse database config: %w", err)
	}

	poolConfig.MaxConnLifetime = 30 * time.Minute
	poolConfig.MaxConnIdleTime = 5 * time.Minute

	if !hasPoolParam(databaseURL, "pool_max_conns") {
		poolConfig.MaxConns = defaultMaxConns
	}

	if !hasPoolParam(databaseURL, "pool_min_conns") {
		poolConfig.MinConns = defaultMinConns
	}

	pool, err := pgxpool.NewWithConfig(ctx, poolConfig)
	if err != nil {
		return nil, fmt.Errorf("create database pool: %w", err)
	}
	return pool, nil
}

// hasPoolParam reports whether databaseURL carries a pgxpool tuning param, so the
// defaults above never silently override an explicit setting. A URL that fails to
// parse is not reported here: ParseConfig already rejected it.
func hasPoolParam(databaseURL string, key string) bool {
	parsed, err := url.Parse(databaseURL)
	if err != nil {
		return false
	}
	return parsed.Query().Has(key)
}

func Ping(ctx context.Context, pool interface{ Ping(context.Context) error }) error {
	if err := pool.Ping(ctx); err != nil {
		return fmt.Errorf("ping database: %w", err)
	}
	return nil
}
