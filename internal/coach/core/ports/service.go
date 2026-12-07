package ports

import (
	"context"
	"time"

	careerdomain "offer-backend/internal/career/core/domain"
	"offer-backend/internal/coach/core/domain"
)

type Service interface {
	Generate(ctx context.Context, req domain.GenerateReq) (domain.GenerateResult, error)
	Usage(ctx context.Context) (domain.Usage, error)
	RecoverStale(ctx context.Context) error
}

type PlanFunc func(state careerdomain.State, spend domain.Spend) (reserveUSD float64, err error)

type PGRepository interface {
	Reserve(ctx context.Context, cmd domain.ReserveCmd, plan PlanFunc) (domain.ReserveResult, error)
	Complete(ctx context.Context, cmd domain.CompleteCmd) error
	Fail(ctx context.Context, key string, cost float64) error
	MonthlySpend(ctx context.Context, userID string) (domain.Spend, error)
	MarkStaleFailed(ctx context.Context, olderThan time.Duration) (int64, error)
}

type LLMClient interface {
	Configured() bool
	Model() string
	RequestSize(prompt domain.Prompt) (int, error)
	Complete(ctx context.Context, prompt domain.Prompt) (domain.Completion, error)
}
