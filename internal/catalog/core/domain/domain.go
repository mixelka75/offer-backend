package domain

import shareddomain "offer-backend/internal/shared/core/domain"

var ErrJobNotFound = shareddomain.NewError(shareddomain.ErrNotFound, "Вакансия не найдена")

// Direction — профессиональное направление (food, retail, development…).
type Direction struct {
	ID          string `json:"id"`
	Title       string `json:"title"`
	Description string `json:"description"`
}

// Job — учебная вакансия каталога.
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

// SampleResume — вымышленное резюме-пример. Это не данные пользователя.
type SampleResume struct {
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

type Catalog struct {
	Directions []Direction    `json:"directions"`
	Jobs       []Job          `json:"jobs"`
	Resumes    []SampleResume `json:"resumes"`
}
