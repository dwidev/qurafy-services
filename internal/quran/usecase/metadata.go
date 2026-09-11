package usecase

import (
	"context"

	"qurafy-services/pkg/quran"
)

func (s *Service) Metadata(ctx context.Context) (quran.MetadataResponse, error) {
	return quran.GetMetadata(), nil
}
