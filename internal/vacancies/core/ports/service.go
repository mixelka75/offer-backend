package ports

import (
	"context"
	"time"

	"offer-backend/internal/vacancies/core/domain"
)

type Service interface {
	List(ctx context.Context, filter domain.ListFilter) (domain.Page, error)
	Get(ctx context.Context, id string) (domain.Vacancy, error)
	Regions(ctx context.Context) ([]domain.Region, error)
	Sync(ctx context.Context) (domain.SyncReport, error)
	UntilNextSync(ctx context.Context) (time.Duration, error)
}

type Source interface {
	Search(ctx context.Context, q domain.SourceQuery) ([]domain.Vacancy, error)
}

type PGRepository interface {
	Upsert(ctx context.Context, vacancies []domain.Vacancy, syncedAt time.Time) error
	DeleteSyncedBefore(ctx context.Context, before time.Time) (int64, error)
	LastSyncedAt(ctx context.Context) (time.Time, error)
	List(ctx context.Context, filter domain.ListFilter) ([]domain.Vacancy, int, error)
	Get(ctx context.Context, id string) (domain.Vacancy, error)
	Regions(ctx context.Context) ([]domain.Region, error)
}
