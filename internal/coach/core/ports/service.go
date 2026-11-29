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
	// RecoverStale помечает оборванные запросы неудачными. Его раз в минуту вызывает фоновый воркер.
	RecoverStale(ctx context.Context) error
}

// PlanFunc вызывается внутри транзакции резервирования с заблокированным состоянием и текущими
// расходами. Возвращает сумму резерва; ошибка отменяет резервирование.
type PlanFunc func(state careerdomain.State, spend domain.Spend) (reserveUSD float64, err error)

// PGRepository — журнал ai_requests и бюджет.
type PGRepository interface {
	// Reserve под глобальной advisory-блокировкой: если запрос с cmd.Key уже есть — возвращает его
	// в Existing. Иначе блокирует состояние пользователя, сверяет revision, проверяет отсутствие
	// других pending-запросов, вызывает plan и записывает pending-запрос с резервом.
	Reserve(ctx context.Context, cmd domain.ReserveCmd, plan PlanFunc) (domain.ReserveResult, error)
	// Complete в одной транзакции сохраняет новое состояние и помечает запрос выполненным.
	Complete(ctx context.Context, cmd domain.CompleteCmd) error
	// Fail помечает запрос неудачным. Резерв или известная стоимость остаются в бюджете.
	Fail(ctx context.Context, key string, cost float64) error
	MonthlySpend(ctx context.Context, userID string) (domain.Spend, error)
	MarkStaleFailed(ctx context.Context, olderThan time.Duration) (int64, error)
}

// LLMClient — выходной порт к модели (сейчас OpenRouter).
type LLMClient interface {
	Configured() bool
	Model() string
	// RequestSize — размер полного запроса в байтах: по нему считаются резерв и предел размера.
	RequestSize(prompt domain.Prompt) (int, error)
	Complete(ctx context.Context, prompt domain.Prompt) (domain.Completion, error)
}
