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
	// Sync забирает свежие вакансии из источника. Ошибки отдельных запросов не прерывают синхронизацию.
	Sync(ctx context.Context) (domain.SyncReport, error)
	// UntilNextSync — сколько ждать до следующей синхронизации с учётом прошлого запуска.
	UntilNextSync(ctx context.Context) (time.Duration, error)
}

// Source — внешний источник вакансий. Адаптер отдаёт сырые поля; чистка и направление — забота сервиса.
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
