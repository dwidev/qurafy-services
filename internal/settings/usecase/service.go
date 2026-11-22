package usecase

import (
	"qurafy-services/internal/settings/repository"
	"qurafy-services/pkg/entitlement"
)

type Service struct {
	repo  repository.SettingsRepository
	tiers entitlement.Resolver
}

func New(repo repository.SettingsRepository) *Service {
	return &Service{repo: repo, tiers: entitlement.NewResolver(nil)}
}

// WithTierProvider wires the entitlement source that gates Pro mushaf themes.
func (s *Service) WithTierProvider(provider entitlement.Provider) *Service {
	s.tiers = entitlement.NewResolver(provider)

	return s
}
