package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"time"

	careerdomain "offer-backend/internal/career/core/domain"
	careerports "offer-backend/internal/career/core/ports"
	catalogports "offer-backend/internal/catalog/core/ports"
	"offer-backend/internal/coach/core/domain"
	"offer-backend/internal/coach/core/ports"
	shareddomain "offer-backend/internal/shared/core/domain"
)

const (
	// generateTimeout — запрос переживает обрыв соединения клиента: при переподключении
	// с тем же Idempotency-Key клиент получит сохранённый результат.
	generateTimeout = 90 * time.Second
	finishTimeout   = 10 * time.Second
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

// call — подготовленный запрос к модели: собирается внутри транзакции резервирования.
type call struct {
	prompt       domain.Prompt
	src          map[string]any
	directionIDs []string
	reserve      float64
}

// Generate: резерв бюджета → вызов модели вне транзакции → проверка → сохранение состояния
// и результата. Неудачный оплачиваемый запрос не повторяется автоматически, резерв остаётся.
func (s *Service) Generate(ctx context.Context, req domain.GenerateReq) (result domain.GenerateResult, err error) {
	principal, err := shareddomain.RequirePrincipal(ctx)
	if err != nil {
		return result, err
	}

	if !req.Kind.Valid() {
		return result, domain.ErrUnknownKind
	}

	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), generateTimeout)
	defer cancel()

	cmd := domain.ReserveCmd{
		UserID:      principal.UserID,
		Key:         shareddomain.Hash(principal.UserID + ":" + req.IdempotencyKey),
		Fingerprint: shareddomain.Hash(string(req.Kind) + string(mustJSON(req))),
		Kind:        req.Kind,
		Revision:    req.Revision,
	}

	var prepared call

	reserved, err := s.pgRepo.Reserve(ctx, cmd, func(state careerdomain.State, spend domain.Spend) (float64, error) {
		var planErr error
		prepared, planErr = s.plan(ctx, state, spend, req)

		return prepared.reserve, planErr
	})
	if err != nil {
		return result, fmt.Errorf("coachService.Generate.Reserve(userID: %s, kind: %s): %w", cmd.UserID, req.Kind, err)
	}

	if reserved.Existing != nil {
		return s.replay(ctx, *reserved.Existing, cmd.Fingerprint)
	}

	state := reserved.State

	report, cost, err := s.complete(ctx, &state, req, prepared)

	finishCtx, finishCancel := context.WithTimeout(context.WithoutCancel(ctx), finishTimeout)
	defer finishCancel()

	if err != nil {
		if failErr := s.pgRepo.Fail(finishCtx, cmd.Key, cost); failErr != nil {
			slog.ErrorContext(ctx, "coachService.Generate.Fail", slog.Any("error", failErr))
		}

		return result, err
	}

	err = s.pgRepo.Complete(finishCtx, domain.CompleteCmd{
		UserID: cmd.UserID, Key: cmd.Key, State: state, Result: report, Cost: cost,
	})
	if err != nil {
		return result, fmt.Errorf("coachService.Generate.Complete(userID: %s, kind: %s): %w", cmd.UserID, req.Kind, err)
	}

	state.Revision++

	return domain.GenerateResult{State: state, Result: report}, nil
}

// plan строит промпт и проверяет бюджет. Вызывается под блокировкой резервирования.
func (s *Service) plan(
	ctx context.Context,
	state careerdomain.State,
	spend domain.Spend,
	req domain.GenerateReq,
) (prepared call, err error) {
	if !s.llm.Configured() {
		return prepared, domain.ErrNotConfigured
	}

	src, instruction, err := s.buildPrompt(ctx, state, req)
	if err != nil {
		return prepared, err
	}

	if prepared.directionIDs, err = s.catalog.DirectionIDs(ctx); err != nil {
		return prepared, fmt.Errorf("coachService.plan.DirectionIDs: %w", err)
	}

	maxTokens := domain.MaxTokensReport
	if req.Kind.Interactive() {
		maxTokens = domain.MaxTokensInteractive
	}

	prepared.src = src
	prepared.prompt = domain.Prompt{
		System:    basePrompt + "\n" + instruction,
		Context:   src,
		Schema:    responseSchema(src, prepared.directionIDs),
		MaxTokens: maxTokens,
	}

	size, err := s.llm.RequestSize(prepared.prompt)
	if err != nil {
		return prepared, fmt.Errorf("coachService.plan.RequestSize(kind: %s): %w", req.Kind, err)
	}

	if size > domain.MaxRequestBytes {
		return prepared, domain.ErrRequestTooLarge
	}

	prepared.reserve = domain.ReserveUSD(size, maxTokens)

	if !s.budget.Allows(spend, prepared.reserve) {
		return prepared, domain.ErrBudgetExhausted
	}

	return prepared, nil
}

// complete вызывает модель, проверяет ответ и применяет его к state. Возвращает стоимость,
// которую нужно записать в журнал: фактическую, если провайдер её сообщил, иначе весь резерв.
func (s *Service) complete(
	ctx context.Context,
	state *careerdomain.State,
	req domain.GenerateReq,
	prepared call,
) (report careerdomain.Report, cost float64, err error) {
	completion, err := s.llm.Complete(ctx, prepared.prompt)

	cost = prepared.reserve
	if completion.CostKnown {
		cost = completion.CostUSD
	}

	if err != nil {
		return report, cost, err
	}

	report = completion.Report

	if err = validateReport(req.Kind, report, prepared.src, prepared.directionIDs); err != nil {
		return report, cost, err
	}

	attachSourceTexts(&report, prepared.src)

	if err = s.applyResult(ctx, state, req, &report); err != nil {
		return report, cost, err
	}

	return report, cost, nil
}

// replay отвечает на повтор запроса с тем же Idempotency-Key без вызова модели.
func (s *Service) replay(
	ctx context.Context,
	existing domain.StoredRequest,
	fingerprint string,
) (result domain.GenerateResult, err error) {
	if existing.Fingerprint != fingerprint {
		return result, domain.ErrKeyReused
	}

	switch existing.Status {
	case domain.StatusDone:
	case domain.StatusPending:
		return result, domain.ErrRequestPending
	case domain.StatusFailed:
		return result, domain.ErrRequestFailed
	default:
		return result, domain.ErrRequestFailed
	}

	if err = json.Unmarshal(existing.Result, &result.Result); err != nil {
		return result, fmt.Errorf("coachService.replay.Unmarshal: %w", err)
	}

	if result.State, err = s.career.GetState(ctx); err != nil {
		return result, fmt.Errorf("coachService.replay.GetState: %w", err)
	}

	return result, nil
}

func (s *Service) Usage(ctx context.Context) (result domain.Usage, err error) {
	principal, err := shareddomain.RequirePrincipal(ctx)
	if err != nil {
		return result, err
	}

	spend, err := s.pgRepo.MonthlySpend(ctx, principal.UserID)
	if err != nil {
		return result, fmt.Errorf("coachService.Usage.MonthlySpend(userID: %s): %w", principal.UserID, err)
	}

	return domain.Usage{
		GlobalSpent:   spend.Total,
		UserSpent:     spend.User,
		DailyRequests: spend.DailyRequests,
		GlobalLimit:   s.budget.GlobalMonthUSD,
		UserLimit:     s.budget.UserMonthUSD,
		DailyLimit:    s.budget.UserDailyRequests,
		Configured:    s.llm.Configured(),
	}, nil
}

func (s *Service) RecoverStale(ctx context.Context) error {
	if _, err := s.pgRepo.MarkStaleFailed(ctx, domain.StaleAfter); err != nil {
		return fmt.Errorf("coachService.RecoverStale.MarkStaleFailed: %w", err)
	}

	return nil
}

func mustJSON(v any) []byte {
	b, err := json.Marshal(v)
	if err != nil {
		panic(errors.Join(errors.New("coachService.mustJSON"), err))
	}

	return b
}
