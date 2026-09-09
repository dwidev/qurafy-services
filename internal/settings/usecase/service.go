package usecase

import (
	"qurafy-services/internal/settings/repository"
)

type Service struct {
	repo repository.SettingsRepository
}

func New(repo repository.SettingsRepository) *Service {
	return &Service{repo: repo}
}
