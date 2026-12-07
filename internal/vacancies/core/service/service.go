package service

import (
	"context"
	"errors"
	"fmt"
	"time"

	"offer-backend/internal/vacancies/core/domain"
	"offer-backend/internal/vacancies/core/ports"
)

type Service struct {
	repo   ports.PGRepository
	source ports.Source
	cfg    domain.SyncConfig
	now    func() time.Time
}

func New(repo ports.PGRepository, source ports.Source, cfg domain.SyncConfig) ports.Service {
	if cfg.PerPage <= 0 {
		cfg.PerPage = domain.DefaultSourcePerPage
	}

	return &Service{repo: repo, source: source, cfg: cfg, now: time.Now}
}

func (s *Service) List(ctx context.Context, filter domain.ListFilter) (result domain.Page, err error) {
	if filter.Direction != "" && !domain.KnownDirection(filter.Direction) {
		return result, domain.ErrUnknownDirection
	}

	if filter.Page < 0 || filter.Page > domain.MaxPage || filter.PerPage < 0 || filter.PerPage > domain.MaxPerPage {
		return result, domain.ErrBadFilter
	}

	if filter.PerPage == 0 {
		filter.PerPage = domain.DefaultPerPage
	}

	items, total, err := s.repo.List(ctx, filter)
	if err != nil {
		return result, fmt.Errorf("vacanciesService.List: %w", err)
	}

	return domain.Page{Items: items, Total: total, Page: filter.Page, PerPage: filter.PerPage}, nil
}

func (s *Service) Get(ctx context.Context, id string) (domain.Vacancy, error) {
	return s.repo.Get(ctx, id)
}

func (s *Service) Regions(ctx context.Context) ([]domain.Region, error) {
	return s.repo.Regions(ctx)
}

func (s *Service) UntilNextSync(ctx context.Context) (time.Duration, error) {
	last, err := s.repo.LastSyncedAt(ctx)
	if err != nil {
		return 0, fmt.Errorf("vacanciesService.UntilNextSync: %w", err)
	}

	if last.IsZero() {
		return 0, nil
	}

	return max(last.Add(s.cfg.Interval).Sub(s.now()), 0), nil
}

// Sync проходит по правилам направлений, собирает вакансии и сохраняет одним пакетом.
// Устаревшие удаляются, только если все запросы прошли: при сбое источника выдача не пустеет.
func (s *Service) Sync(ctx context.Context) (report domain.SyncReport, err error) {
	startedAt := s.now()
	modifiedFrom := startedAt.Add(-s.cfg.MaxAge)
	seen := map[string]bool{}
	batch := make([]domain.Vacancy, 0, 1024)

	var errs []error

	for _, rule := range domain.DirectionRules {
		for _, text := range rule.Queries {
			for page := range max(s.cfg.PagesPerQuery, 1) {
				if report.Requests > 0 && !sleep(ctx, s.cfg.RequestDelay) {
					return report, ctx.Err()
				}

				report.Requests++

				items, searchErr := s.source.Search(ctx, domain.SourceQuery{
					Text: text, ModifiedFrom: modifiedFrom, Page: page, PerPage: s.cfg.PerPage,
				})
				if searchErr != nil {
					if ctx.Err() != nil {
						return report, ctx.Err()
					}

					report.Failed++
					errs = append(errs, searchErr)

					break
				}

				report.Fetched += len(items)
				batch = s.accept(rule, items, seen, batch, &report)

				if len(items) < s.cfg.PerPage {
					break
				}
			}
		}
	}

	if err = s.repo.Upsert(ctx, batch, startedAt); err != nil {
		return report, fmt.Errorf("vacanciesService.Sync.Upsert: %w", err)
	}

	report.Saved = len(batch)

	if len(errs) > 0 {
		return report, fmt.Errorf("vacanciesService.Sync: %d of %d requests failed: %w",
			report.Failed, report.Requests, errors.Join(errs...))
	}

	if report.Deleted, err = s.repo.DeleteSyncedBefore(ctx, startedAt.Add(-s.cfg.Retention)); err != nil {
		return report, fmt.Errorf("vacanciesService.Sync.DeleteSyncedBefore: %w", err)
	}

	return report, nil
}

// accept чистит вакансии страницы и оставляет подходящие под направление. Вакансия, уже взятая
// предыдущим правилом, повторно не добавляется.
func (s *Service) accept(
	rule domain.DirectionRule,
	items []domain.Vacancy,
	seen map[string]bool,
	batch []domain.Vacancy,
	report *domain.SyncReport,
) []domain.Vacancy {
	for _, v := range items {
		v.Normalize()

		if !v.Valid() || seen[v.ID] || !rule.Matches(v.Title) {
			report.Skipped++

			continue
		}

		seen[v.ID] = true
		v.Direction = rule.Direction
		batch = append(batch, v)
	}

	return batch
}

// sleep ждёт d или отмены контекста; false — контекст отменён.
func sleep(ctx context.Context, d time.Duration) bool {
	if d <= 0 {
		return ctx.Err() == nil
	}

	timer := time.NewTimer(d)
	defer timer.Stop()

	select {
	case <-ctx.Done():
		return false
	case <-timer.C:
		return true
	}
}
