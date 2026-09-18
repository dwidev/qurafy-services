package usecase

import (
	"qurafy-services/internal/analytics/repository"
	redispkg "qurafy-services/pkg/redis"
)

type Service struct {
	repo  repository.AnalyticsRepository
	cache redispkg.Store
}

func New(repo repository.AnalyticsRepository, cache redispkg.Store) *Service {
	return &Service{
		repo:  repo,
		cache: cache,
	}
}
