package usecase

import (
	"context"
	"fmt"
	"time"

	"qurafy-services/internal/savedverse/repository"
	redispkg "qurafy-services/pkg/redis"
)

const (
	statusCacheTTL = 1 * time.Hour
)

type Service struct {
	repo  repository.SavedVerseRepository
	redis redispkg.Store
}

func New(repo repository.SavedVerseRepository, redis redispkg.Store) *Service {
	return &Service{
		repo:  repo,
		redis: redis,
	}
}

func (s *Service) invalidateStatusCache(ctx context.Context, userID string, surahNumber int) {
	if s.redis == nil {
		return
	}
	cacheKey := fmt.Sprintf("user:%s:verses_status:%d", userID, surahNumber)
	_ = s.redis.Del(ctx, cacheKey)
}
