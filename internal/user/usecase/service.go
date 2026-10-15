package usecase

import (
	"qurafy-services/internal/user/repository"
)

type Service struct {
	repo repository.TimezoneRepository
}

func New(repo repository.TimezoneRepository) *Service {
	return &Service{repo: repo}
}
