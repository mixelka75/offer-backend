// Package domain — ИИ-тренер: сценарии генерации, бюджет и журнал запросов к модели.
package domain

import (
	"time"

	careerdomain "offer-backend/internal/career/core/domain"
	shareddomain "offer-backend/internal/shared/core/domain"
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

// Interactive — сценарии учебного собеседования: короткие ответы и меньший лимит токенов.
func (k Kind) Interactive() bool {
	return k == KindStart || k == KindMessage || k == KindHint
}

const (
	MinIdempotencyKeyLen = 16
	MaxIdempotencyKeyLen = 128

	// Ответ модели в токенах: тренировка — короткие реплики, разборы — подробные.
	MaxTokensInteractive = 2048
	MaxTokensReport      = 4096

	// MaxRequestBytes — предел полного запроса к провайдеру.
	MaxRequestBytes = 100_000

	// Ценовые ограничения провайдера в USD за миллион токенов. Ими же считается верхняя оценка резерва.
	MaxPromptPricePerM     = 0.15
	MaxCompletionPricePerM = 0.40
	// reservePromptOverhead — запас входных токенов сверх длины запроса в байтах.
	reservePromptOverhead = 2048
	perMillion            = 1e6

	// Интервью: до MinInterviewAnswers итог запрещён, на MaxInterviewAnswers обязателен.
	MinInterviewAnswers = 5
	MaxInterviewAnswers = 10

	// MaxSourceTextRunes — сколько текста источника сохраняется рядом с выводом.
	MaxSourceTextRunes = 2000

	// Ограничения размера ответа (проверяются и схемой, и сервером).
	MaxQuestions       = 5
	MaxRecommendations = 5
	MinRecommendations = 3
	MaxFindings        = 12
	MaxSteps           = 8
)

// ReserveUSD — верхняя оценка стоимости запроса: вход по байтам запроса, выход по максимуму токенов.
func ReserveUSD(requestBytes, maxTokens int) float64 {
	return float64(requestBytes+reservePromptOverhead)*MaxPromptPricePerM/perMillion +
		float64(maxTokens)*MaxCompletionPricePerM/perMillion
}

// Виды выводов (findings.kind).
const (
	FindingEvidence        = "evidence"
	FindingWeakDescription = "weak_description"
	FindingUnknown         = "unknown"
	FindingGap             = "gap"
	FindingObservation     = "observation"
	FindingHypothesis      = "hypothesis"
	FindingResolved        = "resolved"
	FindingRemaining       = "remaining"
)

var FindingKinds = []string{
	FindingEvidence, FindingWeakDescription, FindingUnknown, FindingGap,
	FindingObservation, FindingHypothesis, FindingResolved, FindingRemaining,
}

// Итог тренировки (report.outcome).
const (
	OutcomeNone       = ""
	OutcomeInvitation = "invitation"
	OutcomeRejection  = "rejection"
)

// Готовность к направлению (recommendations.readiness).
const (
	ReadinessNow     = "now"
	ReadinessPrepare = "prepare"
)

// Роли сообщений тренировки.
const (
	RoleHR   = "hr"
	RoleUser = "user"
)

// GenerateReq — тело POST /v1/ai/{kind}. Kind и IdempotencyKey заполняет HTTP-адаптер.
// Порядок JSON-полей важен: из них считается отпечаток запроса для идемпотентности.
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

// Spend — потрачено за текущий месяц (UTC) и число запросов пользователя за сегодня.
// Включает резервы незавершённых и неудачных оплачиваемых попыток.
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

// Allows — помещается ли резерв в общий и личный месячный бюджет и в дневной лимит.
func (b Budget) Allows(spend Spend, reserve float64) bool {
	return spend.Total+reserve <= b.GlobalMonthUSD &&
		spend.User+reserve <= b.UserMonthUSD &&
		spend.DailyRequests < b.UserDailyRequests
}

type RequestStatus string

const (
	StatusPending RequestStatus = "pending"
	StatusDone    RequestStatus = "done"
	StatusFailed  RequestStatus = "failed"
)

// StaleAfter — через это время pending-запрос считается оборванным: резерв сохраняется, повтора нет.
const StaleAfter = 3 * time.Minute

// StoredRequest — уже существующая запись ai_requests с тем же Idempotency-Key.
type StoredRequest struct {
	Fingerprint string        `db:"request_hash"`
	Status      RequestStatus `db:"status"`
	Result      []byte        `db:"result"`
}

type ReserveCmd struct {
	UserID      string
	Key         string
	Fingerprint string
	Kind        Kind
	Revision    int
}

// ReserveResult: либо Existing (запрос с этим ключом уже был), либо State — заблокированное
// под резерв состояние пользователя.
type ReserveResult struct {
	Existing *StoredRequest
	State    careerdomain.State
}

type CompleteCmd struct {
	UserID string
	Key    string
	State  careerdomain.State
	Result careerdomain.Report
	Cost   float64
}

// Prompt — всё, что уходит в модель. Context — карта источников: на её ключи модель ссылается
// в findings.sources, и сервер это проверяет.
type Prompt struct {
	System    string
	Context   map[string]any
	Schema    any
	MaxTokens int
}

// Completion — разобранный ответ модели. CostKnown=false: стоимость не пришла, списывается весь резерв.
// Стоимость может быть известна и при ошибке (например, ответ оборван по длине).
type Completion struct {
	Report    careerdomain.Report
	CostUSD   float64
	CostKnown bool
}

func newErr(kind error, message string) error { return shareddomain.NewError(kind, message) }

var (
	ErrNotConfigured = newErr(
		shareddomain.ErrUnavailable,
		"ИИ пока не подключён. Добавьте ключ OpenRouter на сервере; резюме и каталог уже доступны.",
	)
	ErrBudgetExhausted = newErr(
		shareddomain.ErrTooManyRequests,
		"Лимит ИИ исчерпан. Сохранённые материалы остаются доступны.",
	)
	ErrBadIdempotencyKey = newErr(shareddomain.ErrValidation, "Нужен Idempotency-Key (16–128 символов)")
	ErrKeyReused         = newErr(shareddomain.ErrConflict, "Ключ уже использован для другого запроса")
	ErrRequestPending    = newErr(
		shareddomain.ErrConflict,
		"Этот запрос ещё выполняется. Обновите данные чуть позже.",
	)
	ErrRequestFailed = newErr(
		shareddomain.ErrUnavailable,
		"Предыдущая попытка не завершилась. Для нового запроса нажмите повторить.",
	)
	ErrRequestTooLarge = newErr(shareddomain.ErrTooLarge, "Для разбора оставьте только релевантные сведения")
	ErrUnknownKind     = newErr(shareddomain.ErrNotFound, "Неизвестный сценарий ИИ")

	ErrSimulationNotFound = newErr(shareddomain.ErrNotFound, "Тренировка не найдена")
	ErrSimulationFinished = newErr(shareddomain.ErrConflict, "Тренировка уже завершена")
	ErrEmptyAnswer        = newErr(shareddomain.ErrValidation, "Напишите ответ")
	ErrResumeUnconfirmed  = newErr(
		shareddomain.ErrValidation,
		"Проверьте и подтвердите факты резюме перед обращением к ИИ",
	)
	ErrPreviousNotFound = newErr(
		shareddomain.ErrValidation,
		"Не найдена завершённая предыдущая попытка для этой вакансии",
	)

	// Ошибки проверки ответа модели (502).
	ErrReportTooLarge     = newErr(shareddomain.ErrUpstream, "Ответ ИИ не прошёл проверку размера")
	ErrFindingUnexplained = newErr(shareddomain.ErrUpstream, "ИИ не объяснил свой вывод")
	ErrFindingKind        = newErr(shareddomain.ErrUpstream, "Неизвестный тип вывода ИИ")
	ErrFindingNoSources   = newErr(shareddomain.ErrUpstream, "ИИ не указал источники вывода")
	ErrFindingBadSource   = newErr(shareddomain.ErrUpstream, "ИИ сослался на неизвестный источник")
	ErrNoDiscovery        = newErr(shareddomain.ErrUpstream, "ИИ не предложил направления или вопросы")
	ErrTooFewDirections   = newErr(shareddomain.ErrUpstream, "ИИ предложил слишком мало направлений")
	ErrUnknownDirection   = newErr(shareddomain.ErrUpstream, "ИИ предложил неизвестное направление")
	ErrNoMessage          = newErr(shareddomain.ErrUpstream, "ИИ не вернул сообщение")
	ErrPrematureOutcome   = newErr(shareddomain.ErrUpstream, "ИИ преждевременно завершил тренировку")
	ErrOutcomeNoReview    = newErr(shareddomain.ErrUpstream, "ИИ завершил тренировку без разбора")
	ErrUnknownOutcome     = newErr(shareddomain.ErrUpstream, "Неизвестный результат тренировки")
	ErrInterviewLength    = newErr(
		shareddomain.ErrUpstream,
		"ИИ нарушил длительность тренировки; ответ не применён",
	)

	// Ошибки провайдера.
	ErrProviderTimeout = newErr(
		shareddomain.ErrUnavailable,
		"ИИ не ответил вовремя. Запрос автоматически не повторяется.",
	)
	ErrProviderRejected = newErr(
		shareddomain.ErrUnavailable,
		"Модель временно недоступна или ключ не принят. Попробуйте позже.",
	)
	ErrProviderUnreadable = newErr(shareddomain.ErrUpstream, "Не удалось прочитать ответ провайдера")
	ErrProviderIncomplete = newErr(shareddomain.ErrUpstream, "Модель вернула неполный ответ. Черновик сохранён.")
	ErrModelJSON          = newErr(shareddomain.ErrUpstream, "Некорректный JSON модели")
	ErrModelMissingField  = newErr(shareddomain.ErrUpstream, "В ответе ИИ отсутствует обязательное поле")
	ErrModelFormat        = newErr(shareddomain.ErrUpstream, "Не удалось проверить формат ответа ИИ")
)
