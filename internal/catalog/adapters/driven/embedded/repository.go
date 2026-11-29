// Package embedded отдаёт каталог из catalog.json, встроенного в бинарник.
// Тот же файл копируется в Android-приложение скриптом scripts/sync-catalog.sh.
package embedded

import (
	"context"
	_ "embed"
	"encoding/json"
	"fmt"

	"offer-backend/internal/catalog/core/domain"
	"offer-backend/internal/catalog/core/ports"
)

//go:embed catalog.json
var catalogJSON []byte

type repository struct {
	catalog domain.Catalog
}

// NewRepository разбирает JSON один раз при старте. Битый каталог — ошибка запуска, а не запроса.
func NewRepository() (ports.Repository, error) {
	var catalog domain.Catalog
	if err := json.Unmarshal(catalogJSON, &catalog); err != nil {
		return nil, fmt.Errorf("embedded.NewRepository.Unmarshal: %w", err)
	}

	return &repository{catalog: catalog}, nil
}

// GetCatalog возвращает копию: вызывающий код не должен портить общий каталог.
func (r *repository) GetCatalog(_ context.Context) (domain.Catalog, error) {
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
