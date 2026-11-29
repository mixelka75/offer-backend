package service

import (
	"context"
	"fmt"

	careerports "offer-backend/internal/career/core/ports"
	catalogports "offer-backend/internal/catalog/core/ports"
	"offer-backend/internal/coach/core/domain"
	"offer-backend/internal/coach/core/ports"
)

type Service struct {
	pgRepo  ports.PGRepository
	llm     ports.LLMClient
	career  careerports.Service
	catalog catalogports.Service
	budget  domain.Budget
}

func New(
	pgRepo ports.PGRepository,
	llm ports.LLMClient,
	career careerports.Service,
	catalog catalogports.Service,
	budget domain.Budget,
) ports.Service {
	return &Service{pgRepo: pgRepo, llm: llm, career: career, catalog: catalog, budget: budget}
}

// Generate
// TODO: перенести legacy/offer/ai.go:345-515. Предлагаемое разбиение по файлам пакета:
//   - prompt.go   — buildPrompt и basePrompt (legacy/offer/ai.go:114-228);
//   - schema.go   — responseSchema (legacy/offer/ai.go:54-112);
//   - validate.go — validateReport (legacy/offer/ai.go:287-344);
//   - apply.go    — applyResult (legacy/offer/ai.go:516-588).
//
// Атомарность «резерв + состояние» — решение за тобой: либо coach-репозиторий сам пишет
// users.state в одной транзакции с ai_requests, либо career получает метод с внешней транзакцией.
func (s *Service) Generate(_ context.Context, req domain.GenerateReq) (domain.GenerateResult, error) {
	if !req.Kind.Valid() {
		return domain.GenerateResult{}, domain.ErrUnknownKind
	}

	if !s.llm.Configured() {
		return domain.GenerateResult{}, domain.ErrNotConfigured
	}

	return domain.GenerateResult{}, domain.ErrNotPortedYet
}

// Usage
// TODO: RequirePrincipal → s.pgRepo.MonthlySpend → заполнить domain.Usage лимитами из s.budget.
func (s *Service) Usage(_ context.Context) (domain.Usage, error) {
	return domain.Usage{}, domain.ErrNotPortedYet
}

func (s *Service) RecoverStale(ctx context.Context) error {
	if _, err := s.pgRepo.MarkStaleFailed(ctx, domain.StaleAfter); err != nil {
		return fmt.Errorf("coachService.RecoverStale.MarkStaleFailed: %w", err)
	}

	return nil
}
