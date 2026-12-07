// Package openrouter — адаптер LLMClient для OpenRouter (chat/completions со строгой JSON-схемой).
package openrouter

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	careerdomain "offer-backend/internal/career/core/domain"
	"offer-backend/internal/coach/core/domain"
	"offer-backend/internal/coach/core/ports"
)

const (
	maxResponseBytes = 512 * 1024
	finishStop       = "stop"
	appTitle         = "Offer"
)

// requiredFields — поля, которые модель обязана вернуть (даже пустыми).
var requiredFields = []string{"summary", "findings", "steps", "questions", "recommendations", "message", "outcome"}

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

func (c *client) RequestSize(prompt domain.Prompt) (int, error) {
	payload, err := c.payload(prompt)

	return len(payload), err
}

// payload: reasoning выключен, провайдер обязан поддерживать все параметры, не хранить данные
// и укладываться в предельные цены. Нет такого провайдера — ошибка, фильтры не ослабляются.
func (c *client) payload(prompt domain.Prompt) ([]byte, error) {
	contextJSON, err := json.Marshal(prompt.Context)
	if err != nil {
		return nil, fmt.Errorf("openrouter.payload.MarshalContext: %w", err)
	}

	body := map[string]any{
		"model": c.cfg.Model,
		"messages": []any{
			map[string]string{"role": "system", "content": prompt.System},
			map[string]string{"role": "user", "content": string(contextJSON)},
		},
		"max_tokens": prompt.MaxTokens,
		"reasoning":  map[string]bool{"enabled": false},
		"provider": map[string]any{
			"require_parameters": true,
			"data_collection":    "deny",
			"max_price": map[string]float64{
				"prompt":     domain.MaxPromptPricePerM,
				"completion": domain.MaxCompletionPricePerM,
				"request":    0,
			},
		},
		"response_format": map[string]any{
			"type": "json_schema",
			"json_schema": map[string]any{
				"name": "career_result", "strict": true, "schema": prompt.Schema,
			},
		},
	}

	payload, err := json.Marshal(body)
	if err != nil {
		return nil, fmt.Errorf("openrouter.payload.Marshal: %w", err)
	}

	return payload, nil
}

type chatResponse struct {
	Choices []struct {
		Message struct {
			Content string `json:"content"`
		} `json:"message"`
		Finish string `json:"finish_reason"`
	} `json:"choices"`
	Usage struct {
		Cost *float64 `json:"cost"`
	} `json:"usage"`
}

func (c *client) Complete(ctx context.Context, prompt domain.Prompt) (result domain.Completion, err error) {
	payload, err := c.payload(prompt)
	if err != nil {
		return result, err
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.cfg.BaseURL, bytes.NewReader(payload))
	if err != nil {
		return result, fmt.Errorf("openrouter.Complete.NewRequest: %w", err)
	}

	req.Header.Set("Authorization", "Bearer "+c.cfg.APIKey)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Title", appTitle)

	resp, err := c.http.Do(req)
	if err != nil {
		return result, domain.ErrProviderTimeout
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode != http.StatusOK {
		return result, domain.ErrProviderRejected
	}

	var out chatResponse
	if err = json.NewDecoder(io.LimitReader(resp.Body, maxResponseBytes)).Decode(&out); err != nil {
		return result, domain.ErrProviderUnreadable
	}

	if out.Usage.Cost != nil && *out.Usage.Cost >= 0 {
		result.CostUSD = *out.Usage.Cost
		result.CostKnown = true
	}

	if len(out.Choices) != 1 || out.Choices[0].Finish != finishStop {
		return result, domain.ErrProviderIncomplete
	}

	if result.Report, err = decodeReport(out.Choices[0].Message.Content); err != nil {
		return result, err
	}

	return result, nil
}

// decodeReport строго разбирает ответ: все обязательные поля на месте, лишних полей нет.
func decodeReport(content string) (report careerdomain.Report, err error) {
	var raw map[string]json.RawMessage
	if json.Unmarshal([]byte(content), &raw) != nil {
		return report, domain.ErrModelJSON
	}

	for _, field := range requiredFields {
		if v, ok := raw[field]; !ok || string(v) == "null" {
			return report, domain.ErrModelMissingField
		}
	}

	dec := json.NewDecoder(strings.NewReader(content))
	dec.DisallowUnknownFields()

	if err = dec.Decode(&report); err != nil {
		return report, domain.ErrModelFormat
	}

	return report, nil
}
