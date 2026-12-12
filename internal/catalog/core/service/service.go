package service

import (
	"context"
	"fmt"

	"offer-backend/internal/catalog/core/domain"
	"offer-backend/internal/catalog/core/ports"
	"offer-backend/internal/shared/logging"
)

type Service struct {
	repo ports.Repository
}

func New(repo ports.Repository) ports.Service {
	return &Service{repo: repo}
}

func (s *Service) GetCatalog(ctx context.Context) (catalog domain.Catalog, err error) {
	ctx, op := logging.Start(ctx, "catalogService.GetCatalog")
	defer op.End(&err)

	return s.repo.GetCatalog(ctx)
}

func (s *Service) GetJob(ctx context.Context, id string) (result domain.Job, err error) {
	ctx, op := logging.Start(ctx, "catalogService.GetJob")
	defer op.End(&err)

	catalog, err := s.repo.GetCatalog(ctx)
	if err != nil {
		return result, fmt.Errorf("catalogService.GetJob.GetCatalog(id: %s): %w", id, err)
	}

	for _, job := range catalog.Jobs {
		if job.ID == id {
			return job, nil
		}
	}

	return result, domain.ErrJobNotFound
}

func (s *Service) DirectionIDs(ctx context.Context) (ids []string, err error) {
	ctx, op := logging.Start(ctx, "catalogService.DirectionIDs")
	defer op.End(&err)

	catalog, err := s.repo.GetCatalog(ctx)
	if err != nil {
		return nil, fmt.Errorf("catalogService.DirectionIDs.GetCatalog: %w", err)
	}

	ids = make([]string, 0, len(catalog.Directions))
	for _, d := range catalog.Directions {
		ids = append(ids, d.ID)
	}

	return ids, nil
}
