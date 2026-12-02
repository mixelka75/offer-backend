package initx

import (
	"context"
	"log/slog"
	"time"

	careerPgRepository "offer-backend/internal/career/adapters/driven/postgres"
	careerHTTPAPI "offer-backend/internal/career/adapters/driving/http"
	careerService "offer-backend/internal/career/core/service"
	catalogEmbedded "offer-backend/internal/catalog/adapters/driven/embedded"
	catalogHTTPAPI "offer-backend/internal/catalog/adapters/driving/http"
	catalogService "offer-backend/internal/catalog/core/service"
	coachOpenRouter "offer-backend/internal/coach/adapters/driven/openrouter"
	coachPgRepository "offer-backend/internal/coach/adapters/driven/postgres"
	coachHTTPAPI "offer-backend/internal/coach/adapters/driving/http"
	coachDomain "offer-backend/internal/coach/core/domain"
	coachPorts "offer-backend/internal/coach/core/ports"
	coachService "offer-backend/internal/coach/core/service"
	iamPgRepository "offer-backend/internal/iam/adapters/driven/postgres"
	iamHTTPAPI "offer-backend/internal/iam/adapters/driving/http"
	iamService "offer-backend/internal/iam/core/service"
	importDocument "offer-backend/internal/resumeimport/adapters/driven/document"
	importHTTPAPI "offer-backend/internal/resumeimport/adapters/driving/http"
	importDomain "offer-backend/internal/resumeimport/core/domain"
	importService "offer-backend/internal/resumeimport/core/service"
	vacanciesPgRepository "offer-backend/internal/vacancies/adapters/driven/postgres"
	vacanciesSource "offer-backend/internal/vacancies/adapters/driven/trudvsem"
	vacanciesHTTPAPI "offer-backend/internal/vacancies/adapters/driving/http"
	vacanciesDomain "offer-backend/internal/vacancies/core/domain"
	vacanciesPorts "offer-backend/internal/vacancies/core/ports"
	vacanciesService "offer-backend/internal/vacancies/core/service"
	"offer-backend/pkg/trudvsem"
)

const (
	maxImportTextBytes   = 100_000
	staleRecoverInterval = time.Minute
	vacanciesUserAgent   = "offer-backend (vacancies sync)"
	vacanciesRetryCount  = 2
)

// MapHandlers собирает граф зависимостей: driven-адаптеры → сервисы → driving-адаптеры.
func (s *Server) MapHandlers() (w workers, err error) {
	catalogRepo, err := catalogEmbedded.NewRepository()
	if err != nil {
		return w, err
	}

	iamSvc := iamService.New(iamPgRepository.NewPGRepository(s.db), s.cfg.IAM.SessionTTL)
	catalogSvc := catalogService.New(catalogRepo)
	careerSvc := careerService.New(careerPgRepository.NewPGRepository(s.db), catalogSvc)

	llm := coachOpenRouter.NewClient(coachOpenRouter.Config{
		APIKey:  s.cfg.AI.APIKey,
		Model:   s.cfg.AI.Model,
		BaseURL: s.cfg.AI.BaseURL,
		Timeout: s.cfg.AI.Timeout,
	})
	budget := coachDomain.Budget{
		GlobalMonthUSD:    s.cfg.AI.GlobalMonthUSD,
		UserMonthUSD:      s.cfg.AI.UserMonthUSD,
		UserDailyRequests: s.cfg.AI.UserDailyRequests,
	}
	coachSvc := coachService.New(coachPgRepository.NewPGRepository(s.db), llm, careerSvc, catalogSvc, budget)

	importLimits := importDomain.Limits{
		MaxFileBytes: s.cfg.Import.MaxFileBytes,
		MaxPages:     s.cfg.Import.MaxPages,
		MaxTextBytes: maxImportTextBytes,
		Timeout:      s.cfg.Import.Timeout,
	}
	extractor := importDocument.NewExtractor(importDocument.Config{
		Limits:         importLimits,
		LibreOfficeBin: s.cfg.Import.LibreOfficeBin,
	})
	importSvc := importService.New(extractor, iamSvc, importLimits)

	vacanciesSvc := vacanciesService.New(
		vacanciesPgRepository.NewPGRepository(s.db),
		vacanciesSource.NewSource(trudvsem.New(trudvsem.Config{
			BaseURL:    s.cfg.Vacancies.SourceURL,
			Timeout:    s.cfg.Vacancies.RequestTimeout,
			UserAgent:  vacanciesUserAgent,
			RetryCount: vacanciesRetryCount,
		})),
		vacanciesDomain.SyncConfig{
			Interval:      s.cfg.Vacancies.SyncInterval,
			PagesPerQuery: s.cfg.Vacancies.PagesPerQuery,
			MaxAge:        s.cfg.Vacancies.MaxAge,
			Retention:     s.cfg.Vacancies.Retention,
			RequestDelay:  s.cfg.Vacancies.RequestDelay,
		},
	)

	auth := iamHTTPAPI.NewMiddleware(iamSvc).Auth()

	catalogHTTPAPI.NewHandler(catalogSvc).RegisterRoutes(s.fiber)
	iamHTTPAPI.NewHandler(iamSvc).RegisterRoutes(s.fiber, auth)
	careerHTTPAPI.NewHandler(careerSvc).RegisterRoutes(s.fiber, auth)
	coachHTTPAPI.NewHandler(coachSvc).RegisterRoutes(s.fiber, auth)
	importHTTPAPI.NewHandler(importSvc, s.cfg.Import.MaxFileBytes).RegisterRoutes(s.fiber, auth)
	vacanciesHTTPAPI.NewHandler(vacanciesSvc).RegisterRoutes(s.fiber)

	w = workers{coach: coachSvc}
	if s.cfg.Vacancies.SyncEnabled {
		w.vacancies = vacanciesSvc
		w.vacanciesInterval = s.cfg.Vacancies.SyncInterval
	}

	return w, nil
}

// workers — фоновые задачи, которые живут, пока жив сервер.
type workers struct {
	coach coachPorts.Service
	// vacancies nil — синхронизация выключена (VACANCIES_SYNC_ENABLED=false и в тестах).
	vacancies         vacanciesPorts.Service
	vacanciesInterval time.Duration
}

func (w workers) start(ctx context.Context, logger *slog.Logger) {
	go runStaleRecovery(ctx, w.coach, logger)

	if w.vacancies != nil {
		go runVacancySync(ctx, w.vacancies, w.vacanciesInterval, logger)
	}
}

// runStaleRecovery помечает оборванные ИИ-запросы неудачными: сразу при старте, затем раз в минуту.
func runStaleRecovery(ctx context.Context, svc coachPorts.Service, logger *slog.Logger) {
	ticker := time.NewTicker(staleRecoverInterval)
	defer ticker.Stop()

	for {
		if err := svc.RecoverStale(ctx); err != nil && ctx.Err() == nil {
			logger.ErrorContext(ctx, "initx.runStaleRecovery", slog.Any("error", err))
		}

		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

// runVacancySync синхронизирует вакансии раз в interval. После рестарта отсчёт идёт от прошлой
// синхронизации в БД, поэтому частые перезапуски не долбят источник.
func runVacancySync(ctx context.Context, svc vacanciesPorts.Service, interval time.Duration, logger *slog.Logger) {
	wait, err := svc.UntilNextSync(ctx)
	if err != nil && ctx.Err() == nil {
		logger.ErrorContext(ctx, "initx.runVacancySync.UntilNextSync", slog.Any("error", err))
	}

	timer := time.NewTimer(wait)
	defer timer.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-timer.C:
		}

		started := time.Now()
		report, syncErr := svc.Sync(ctx)

		if ctx.Err() != nil {
			return
		}

		attrs := []any{slog.Any("report", report), slog.Duration("took", time.Since(started))}
		if syncErr != nil {
			logger.WarnContext(ctx, "vacancies sync finished with errors", append(attrs, slog.Any("error", syncErr))...)
		} else {
			logger.InfoContext(ctx, "vacancies synced", attrs...)
		}

		timer.Reset(interval)
	}
}
