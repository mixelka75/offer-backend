// Package domain — ИИ-тренер: сценарии генерации, бюджет и журнал запросов к модели.
package domain

import (
	"time"

	careerdomain "offer-backend/internal/career/core/domain"
	shareddomain "offer-backend/internal/shared/core/domain"
)

var (
	ErrNotConfigured = shareddomain.NewError(
		shareddomain.ErrUnavailable,
		"ИИ пока не подключён. Добавьте ключ OpenRouter на сервере; резюме и каталог уже доступны.",
	)
	ErrBudgetExhausted = shareddomain.NewError(
		shareddomain.ErrTooManyRequests,
		"Лимит ИИ исчерпан. Сохранённые материалы остаются доступны.",
	)
	ErrBadIdempotencyKey = shareddomain.NewError(
		shareddomain.ErrValidation,
		"Нужен Idempotency-Key (16–128 символов)",
	)
	ErrUnknownKind  = shareddomain.NewError(shareddomain.ErrNotFound, "Неизвестный сценарий ИИ")
	ErrNotPortedYet = shareddomain.NewError(shareddomain.ErrNotImplemented, "Ещё не перенесено в новую архитектуру")
)

// Kind — сценарий ИИ из пути POST /v1/ai/{kind}.
type Kind string

const (
	KindDiscovery Kind = "discovery"
	KindCompare   Kind = "compare"
	KindResume    Kind = "resume"
	KindStart     Kind = "start"
	KindMessage   Kind = "message"
	KindHint      Kind = "hint"
	KindRejection Kind = "rejection"
)

func (k Kind) Valid() bool {
	switch k {
	case KindDiscovery, KindCompare, KindResume, KindStart, KindMessage, KindHint, KindRejection:
		return true
	default:
		return false
	}
}

const (
	MinIdempotencyKeyLen = 16
	MaxIdempotencyKeyLen = 128
)

// GenerateReq — тело POST /v1/ai/{kind}. Kind и IdempotencyKey заполняет HTTP-адаптер.
type GenerateReq struct {
	Kind           Kind   `json:"-"`
	IdempotencyKey string `json:"-"`
	Revision       int    `json:"revision" validate:"gte=0"`
	JobID          string `json:"jobId,omitempty"`
	ResumeID       string `json:"resumeId,omitempty"`
	ResumeVersion  int    `json:"resumeVersion,omitempty"`
	SessionID      string `json:"sessionId,omitempty"`
	PreviousID     string `json:"previousId,omitempty"`
	Text           string `json:"text,omitempty"`
	Letter         string `json:"letter,omitempty"`
	Response       string `json:"response,omitempty"`
}

type GenerateResult struct {
	State  careerdomain.State  `json:"state"`
	Result careerdomain.Report `json:"result"`
}

// Usage — ответ GET /v1/usage.
type Usage struct {
	GlobalSpent   float64 `json:"globalSpent"`
	UserSpent     float64 `json:"userSpent"`
	DailyRequests int     `json:"dailyRequests"`
	GlobalLimit   float64 `json:"globalLimit"`
	UserLimit     float64 `json:"userLimit"`
	DailyLimit    int     `json:"dailyLimit"`
	Configured    bool    `json:"configured"`
}

// Spend — потраченное за текущий месяц (UTC) и число запросов пользователя за сегодня.
type Spend struct {
	Total         float64 `db:"total"`
	User          float64 `db:"user_spent"`
	DailyRequests int     `db:"daily"`
}

type Budget struct {
	GlobalMonthUSD    float64
	UserMonthUSD      float64
	UserDailyRequests int
}

type RequestStatus string

const (
	StatusPending RequestStatus = "pending"
	StatusDone    RequestStatus = "done"
	StatusFailed  RequestStatus = "failed"
)

// StaleAfter — через это время pending-запрос считается оборванным: резерв сохраняется, повтора нет.
const StaleAfter = 3 * time.Minute

// Prompt — всё, что уходит в модель. Context — карта источников: ключи потом проверяются в findings.sources.
type Prompt struct {
	Instruction string
	Context     map[string]any
	Schema      any
	MaxTokens   int
}

// Completion — разобранный ответ модели. CostKnown=false: стоимость не пришла, списываем весь резерв.
type Completion struct {
	Report    careerdomain.Report
	CostUSD   float64
	CostKnown bool
}
