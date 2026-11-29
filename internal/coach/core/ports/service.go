package ports

import (
	"context"
	"time"

	"offer-backend/internal/coach/core/domain"
)

type Service interface {
	Generate(ctx context.Context, req domain.GenerateReq) (domain.GenerateResult, error)
	Usage(ctx context.Context) (domain.Usage, error)
	// RecoverStale помечает оборванные запросы неудачными. Его раз в минуту вызывает фоновый воркер.
	RecoverStale(ctx context.Context) error
}

// PGRepository — журнал ai_requests и бюджет.
// TODO: дополнить методами резервирования и завершения запроса, когда будешь переносить
// legacy/offer/ai.go:345-515 (idempotency, advisory-lock 762832, reserve → call → finish).
type PGRepository interface {
	MonthlySpend(ctx context.Context, userID string) (domain.Spend, error)
	MarkStaleFailed(ctx context.Context, olderThan time.Duration) (int64, error)
}

// LLMClient — выходной порт к модели (сейчас OpenRouter).
type LLMClient interface {
	Configured() bool
	Model() string
	Complete(ctx context.Context, prompt domain.Prompt) (domain.Completion, error)
}
