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
)

const (
	maxImportTextBytes   = 100_000
	staleRecoverInterval = time.Minute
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

	auth := iamHTTPAPI.NewMiddleware(iamSvc).Auth()

	catalogHTTPAPI.NewHandler(catalogSvc).RegisterRoutes(s.fiber)
	iamHTTPAPI.NewHandler(iamSvc).RegisterRoutes(s.fiber, auth)
	careerHTTPAPI.NewHandler(careerSvc).RegisterRoutes(s.fiber, auth)
	coachHTTPAPI.NewHandler(coachSvc).RegisterRoutes(s.fiber, auth)
	importHTTPAPI.NewHandler(importSvc, s.cfg.Import.MaxFileBytes).RegisterRoutes(s.fiber, auth)

	return workers{coach: coachSvc}, nil
}

// workers — фоновые задачи, которые живут, пока жив сервер.
type workers struct {
	coach coachPorts.Service
}

func (w workers) start(ctx context.Context, logger *slog.Logger) {
	go runStaleRecovery(ctx, w.coach, logger)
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
