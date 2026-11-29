// Package openrouter — адаптер LLMClient для OpenRouter (chat/completions со строгой JSON-схемой).
package openrouter

import (
	"context"
	"net/http"
	"time"

	"offer-backend/internal/coach/core/domain"
	"offer-backend/internal/coach/core/ports"
)

// Ценовые ограничения провайдера в USD за миллион токенов. Фильтры не ослабляются:
// нет подходящего провайдера — ошибка.
const (
	MaxPromptPricePerM     = 0.15
	MaxCompletionPricePerM = 0.40
)

type Config struct {
	APIKey  string
	Model   string
	BaseURL string
	Timeout time.Duration
}

type client struct {
	cfg  Config
	http *http.Client
}

func NewClient(cfg Config) ports.LLMClient {
	return &client{cfg: cfg, http: &http.Client{Timeout: cfg.Timeout}}
}

func (c *client) Configured() bool { return c.cfg.APIKey != "" }

func (c *client) Model() string { return c.cfg.Model }

// Complete
// TODO: перенести payload и call из legacy/offer/ai.go:229-286: provider.max_price,
// require_parameters, data_collection=deny, reasoning выключен, response_format json_schema strict,
// проверка finish_reason == "stop", чтение usage.cost.
func (c *client) Complete(_ context.Context, _ domain.Prompt) (domain.Completion, error) {
	return domain.Completion{}, domain.ErrNotPortedYet
}
