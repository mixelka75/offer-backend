package domain

import (
	"time"

	careerdomain "offer-backend/internal/career/core/domain"
	shareddomain "offer-backend/internal/shared/core/domain"
)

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

func (k Kind) Interactive() bool {
	return k == KindStart || k == KindMessage || k == KindHint
}

const (
	MinIdempotencyKeyLen = 16
	MaxIdempotencyKeyLen = 128

	MaxTokensInteractive = 2048
	MaxTokensReport      = 4096

	MaxRequestBytes = 100_000

	MaxPromptPricePerM     = 0.15
	MaxCompletionPricePerM = 0.40
	reservePromptOverhead  = 2048
	perMillion             = 1e6

	MinInterviewAnswers = 5
	MaxInterviewAnswers = 10

	MaxSourceTextRunes = 2000

	MaxQuestions       = 5
	MaxRecommendations = 5
	MinRecommendations = 3
	MaxFindings        = 12
	MaxSteps           = 8
)

func ReserveUSD(requestBytes, maxTokens int) float64 {
	return float64(requestBytes+reservePromptOverhead)*MaxPromptPricePerM/perMillion +
		float64(maxTokens)*MaxCompletionPricePerM/perMillion
}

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

const (
	OutcomeNone       = ""
	OutcomeInvitation = "invitation"
	OutcomeRejection  = "rejection"
)

const (
	ReadinessNow     = "now"
	ReadinessPrepare = "prepare"
)

const (
	RoleHR   = "hr"
	RoleUser = "user"
)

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

type Usage struct {
	GlobalSpent   float64 `json:"globalSpent"`
	UserSpent     float64 `json:"userSpent"`
	DailyRequests int     `json:"dailyRequests"`
	GlobalLimit   float64 `json:"globalLimit"`
	UserLimit     float64 `json:"userLimit"`
	DailyLimit    int     `json:"dailyLimit"`
	Configured    bool    `json:"configured"`
}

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

const StaleAfter = 3 * time.Minute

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

type Prompt struct {
	System    string
	Context   map[string]any
	Schema    any
	MaxTokens int
}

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
