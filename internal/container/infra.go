package container

import (
	"context"
	"fmt"

	appconfig "qurafy-services/internal/config"
	appfirebase "qurafy-services/internal/firebase"
	"qurafy-services/pkg/database"
	redispkg "qurafy-services/pkg/redis"

	firebase "firebase.google.com/go/v4"
	"github.com/jackc/pgx/v5/pgxpool"
)

type infrastructure struct {
	dbPool      *pgxpool.Pool
	redis       *redispkg.Client
	firebaseApp *firebase.App
}

func openInfra(ctx context.Context, cfg appconfig.Config) (*infrastructure, error) {
	dbPool, err := database.NewPool(ctx, cfg.DatabaseURL)
	if err != nil {
		return nil, fmt.Errorf("database pool: %w", err)
	}

	if err := database.Ping(ctx, dbPool); err != nil {
		dbPool.Close()
		return nil, fmt.Errorf("database ping: %w", err)
	}

	redis, err := redispkg.NewClient(cfg.RedisURL)
	if err != nil {
		dbPool.Close()
		return nil, fmt.Errorf("redis client: %w", err)
	}

	if err := redis.Ping(ctx); err != nil {
		_ = redis.Close()
		dbPool.Close()
		return nil, fmt.Errorf("redis ping: %w", err)
	}

	firebaseApp, err := appfirebase.NewApp(ctx, cfg.FirebaseProjectID)
	if err != nil {
		_ = redis.Close()
		dbPool.Close()
		return nil, fmt.Errorf("firebase app: %w", err)
	}

	return &infrastructure{
		dbPool:      dbPool,
		redis:       redis,
		firebaseApp: firebaseApp,
	}, nil
}

func (i *infrastructure) close() {
	if i.redis != nil {
		_ = i.redis.Close()
	}

	if i.dbPool != nil {
		i.dbPool.Close()
	}
}
