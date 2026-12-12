package embedded

import (
	"context"
	_ "embed"
	"encoding/json"
	"fmt"

	"offer-backend/internal/catalog/core/domain"
	"offer-backend/internal/catalog/core/ports"
	"offer-backend/internal/shared/logging"
)

//go:embed catalog.json
var catalogJSON []byte

type repository struct {
	catalog domain.Catalog
}

func NewRepository() (ports.Repository, error) {
	var catalog domain.Catalog
	if err := json.Unmarshal(catalogJSON, &catalog); err != nil {
		return nil, fmt.Errorf("embedded.NewRepository.Unmarshal: %w", err)
	}

	return &repository{catalog: catalog}, nil
}

func (r *repository) GetCatalog(ctx context.Context) (catalog domain.Catalog, err error) {
	_, op := logging.Start(ctx, "catalogRepo.GetCatalog")
	defer op.End(&err)

	result := domain.Catalog{
		Directions: append([]domain.Direction(nil), r.catalog.Directions...),
		Jobs:       make([]domain.Job, len(r.catalog.Jobs)),
		Resumes:    append([]domain.SampleResume(nil), r.catalog.Resumes...),
	}

	for i, job := range r.catalog.Jobs {
		job.Requirements = append([]string(nil), job.Requirements...)
		result.Jobs[i] = job
	}

	return result, nil
}
