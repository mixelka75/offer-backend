package ports

import (
	"context"

	"offer-backend/internal/catalog/core/domain"
)

type Service interface {
	GetCatalog(ctx context.Context) (domain.Catalog, error)
	GetJob(ctx context.Context, id string) (domain.Job, error)
	DirectionIDs(ctx context.Context) ([]string, error)
}

type Repository interface {
	GetCatalog(ctx context.Context) (domain.Catalog, error)
}
