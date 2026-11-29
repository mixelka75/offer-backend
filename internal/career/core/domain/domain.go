// Package domain — модели «карьерного» состояния пользователя: профиль, версии резюме,
// вакансии, отклики, тренировки и отчёты. Всё состояние хранится одним JSONB-документом.
package domain

import shareddomain "offer-backend/internal/shared/core/domain"

var (
	ErrRevisionConflict = shareddomain.NewError(
		shareddomain.ErrConflict,
		"Данные обновились. Обновите экран; ваш черновик сохранён.",
	)
	ErrAIPending      = shareddomain.NewError(shareddomain.ErrConflict, "Дождитесь текущего ответа ИИ")
	ErrResumeNotFound = shareddomain.NewError(shareddomain.ErrNotFound, "Версия резюме не найдена")
	ErrJobNotFound    = shareddomain.NewError(shareddomain.ErrNotFound, "Вакансия не найдена")
	ErrUnknownCommand = shareddomain.NewError(shareddomain.ErrNotFound, "Действие не найдено")
	ErrUnknownStage   = shareddomain.NewError(shareddomain.ErrValidation, "Неизвестный этап")
	ErrStateTooLarge  = shareddomain.NewError(shareddomain.ErrTooLarge, "Слишком много сохранённых данных")

	ErrNoProfile       = shareddomain.NewError(shareddomain.ErrValidation, "Нет профиля")
	ErrProfileTooLarge = shareddomain.NewError(shareddomain.ErrValidation, "Профиль слишком большой")
	ErrNoResumeTitle   = shareddomain.NewError(shareddomain.ErrValidation, "Назовите резюме")
	ErrResumeTooLarge  = shareddomain.NewError(shareddomain.ErrValidation, "Резюме слишком большое")
	ErrJobIncomplete   = shareddomain.NewError(
		shareddomain.ErrValidation,
		"Добавьте название и описание вакансии",
	)
	ErrJobTooLarge    = shareddomain.NewError(shareddomain.ErrValidation, "Вакансия слишком большая")
	ErrJobURL         = shareddomain.NewError(shareddomain.ErrValidation, "Проверьте ссылку")
	ErrNoApplication  = shareddomain.NewError(shareddomain.ErrValidation, "Нет отклика")
	ErrNoStep         = shareddomain.NewError(shareddomain.ErrValidation, "Нет шага")
	ErrLegacyImported = shareddomain.NewError(
		shareddomain.ErrConflict,
		"Перенос уже выполнен или данные отсутствуют",
	)
)

// Пределы размеров в JSON-байтах.
const (
	MaxStateBytes   = 4 * 1024 * 1024
	MaxProfileBytes = 40_000
	MaxResumeBytes  = 100_000
	MaxJobBytes     = 60_000
)

var ApplicationStages = []string{"Сохранено", "Отклик", "Собеседование", "Тестовое", "Предложение", "Отказ"}

type Profile struct {
	Name       string `json:"name"`
	Direction  string `json:"direction"`
	Skills     string `json:"skills"`
	Experience string `json:"experience"`
	Interests  string `json:"interests"`
	City       string `json:"city"`
	Schedule   string `json:"schedule"`
	Salary     string `json:"salary"`
	Learning   string `json:"learning"`
}

type Resume struct {
	ID         string `json:"id"`
	Version    int    `json:"version"`
	Title      string `json:"title"`
	Name       string `json:"name"`
	Direction  string `json:"direction"`
	Summary    string `json:"summary"`
	Skills     string `json:"skills"`
	Experience string `json:"experience"`
	Education  string `json:"education"`
	Contacts   string `json:"contacts"`
	Confirmed  bool   `json:"confirmed"`
}

type Job struct {
	ID           string   `json:"id"`
	Direction    string   `json:"direction"`
	Title        string   `json:"title"`
	Company      string   `json:"company"`
	Description  string   `json:"description"`
	Requirements []string `json:"requirements"`
	Experience   string   `json:"experience"`
	Format       string   `json:"format"`
	Salary       string   `json:"salary"`
	URL          string   `json:"url"`
	Educational  bool     `json:"educational"`
}

type Application struct {
	ID            string `json:"id"`
	JobID         string `json:"jobId"`
	ResumeID      string `json:"resumeId"`
	ResumeVersion int    `json:"resumeVersion"`
	Stage         string `json:"stage"`
	Letter        string `json:"letter"`
	Response      string `json:"response"`
	Note          string `json:"note"`
}

// ValidateStage — пример доменной проверки, которая живёт рядом с моделью, а не в handler.
func (a Application) ValidateStage() error {
	for _, stage := range ApplicationStages {
		if a.Stage == stage {
			return nil
		}
	}

	return ErrUnknownStage
}

type Finding struct {
	Title   string   `json:"title"`
	Detail  string   `json:"detail"`
	Kind    string   `json:"kind"`
	Sources []string `json:"sources"`
}

type Recommendation struct {
	Direction string `json:"direction"`
	Reason    string `json:"reason"`
	Readiness string `json:"readiness"`
	Tasks     string `json:"tasks"`
	Gaps      string `json:"gaps"`
}

// Report — сохранённый результат ИИ (разбор, рекомендации, итог тренировки).
type Report struct {
	SourceTexts     map[string]string `json:"sourceTexts"`
	ID              string            `json:"id"`
	Kind            string            `json:"kind"`
	JobID           string            `json:"jobId"`
	ResumeID        string            `json:"resumeId"`
	ResumeVersion   int               `json:"resumeVersion"`
	Summary         string            `json:"summary"`
	Findings        []Finding         `json:"findings"`
	Steps           []string          `json:"steps"`
	Questions       []string          `json:"questions"`
	Recommendations []Recommendation  `json:"recommendations"`
	Message         string            `json:"message"`
	Outcome         string            `json:"outcome"`
}

type Message struct {
	Role string `json:"role"`
	Text string `json:"text"`
}

// Simulation — учебное собеседование. Job и Resume — снимки на момент старта.
type Simulation struct {
	ID          string    `json:"id"`
	Job         Job       `json:"job"`
	Resume      Resume    `json:"resume"`
	CoverLetter string    `json:"coverLetter"`
	Messages    []Message `json:"messages"`
	Finished    bool      `json:"finished"`
	Report      *Report   `json:"report"`
	PreviousID  string    `json:"previousId"`
}

type State struct {
	Revision       int           `json:"revision"`
	Profile        Profile       `json:"profile"`
	Resumes        []Resume      `json:"resumes"`
	Jobs           []Job         `json:"jobs"`
	Reports        []Report      `json:"reports"`
	Simulations    []Simulation  `json:"simulations"`
	Applications   []Application `json:"applications"`
	CompletedSteps []string      `json:"completedSteps"`
	LegacyImported bool          `json:"legacyImported"`
}

// Normalize заменяет nil-срезы пустыми, чтобы клиент всегда получал [] вместо null.
// Новый пользователь создаётся модулем iam с состоянием '{}'.
func (s *State) Normalize() {
	if s.Resumes == nil {
		s.Resumes = []Resume{}
	}

	if s.Jobs == nil {
		s.Jobs = []Job{}
	}

	if s.Reports == nil {
		s.Reports = []Report{}
	}

	if s.Simulations == nil {
		s.Simulations = []Simulation{}
	}

	if s.Applications == nil {
		s.Applications = []Application{}
	}

	if s.CompletedSteps == nil {
		s.CompletedSteps = []string{}
	}
}

// FindResume ищет конкретную версию резюме пользователя.
func (s *State) FindResume(id string, version int) (Resume, error) {
	for _, r := range s.Resumes {
		if r.ID == id && r.Version == version {
			return r, nil
		}
	}

	return Resume{}, ErrResumeNotFound
}

type CommandKind string

const (
	CommandProfile     CommandKind = "profile"
	CommandResume      CommandKind = "resume"
	CommandJob         CommandKind = "job"
	CommandApplication CommandKind = "application"
	CommandStep        CommandKind = "step"
	CommandLegacy      CommandKind = "legacy"
)

// Command — тело POST /v1/commands/{kind}. Заполнено ровно одно поле под kind.
type Command struct {
	Revision    int          `json:"revision" validate:"gte=0"`
	Profile     *Profile     `json:"profile,omitempty"`
	Resume      *Resume      `json:"resume,omitempty"`
	Job         *Job         `json:"job,omitempty"`
	Application *Application `json:"application,omitempty"`
	Step        string       `json:"step,omitempty"`
	Legacy      *State       `json:"legacy,omitempty"`
}
