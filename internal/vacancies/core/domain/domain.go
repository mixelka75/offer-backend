// Package domain — реальные вакансии из внешних источников. Учебные вакансии живут в catalog;
// эти приходят по синхронизации, хранятся в БД и отдаются без обращения к источнику.
package domain

import (
	"time"

	shareddomain "offer-backend/internal/shared/core/domain"
)

const (
	DefaultPerPage = 20
	MaxPerPage     = 50
	MaxPage        = 1000

	DefaultSourcePerPage = 100
)

var (
	ErrNotFound         = shareddomain.NewError(shareddomain.ErrNotFound, "Вакансия не найдена или уже снята")
	ErrBadFilter        = shareddomain.NewError(shareddomain.ErrValidation, "Некорректные параметры поиска вакансий")
	ErrUnknownDirection = shareddomain.NewError(shareddomain.ErrValidation, "Неизвестное направление")
)

// Vacancy — нормализованная вакансия. Поля, общие с career.Job, названы так же, чтобы клиент мог
// сохранить вакансию себе командой job без перекладывания.
type Vacancy struct {
	ID              string    `json:"id"`
	Source          string    `json:"source"`
	ExternalID      string    `json:"-"`
	Direction       string    `json:"direction"`
	Title           string    `json:"title"`
	Company         string    `json:"company"`
	Description     string    `json:"description"`
	Requirements    []string  `json:"requirements"`
	Education       string    `json:"education"`
	Experience      string    `json:"experience"`
	ExperienceYears int       `json:"experienceYears"`
	Format          string    `json:"format"`
	Salary          string    `json:"salary"`
	SalaryMin       int       `json:"salaryMin"`
	SalaryMax       int       `json:"salaryMax"`
	RegionCode      string    `json:"regionCode"`
	RegionName      string    `json:"regionName"`
	Location        string    `json:"location"`
	URL             string    `json:"url"`
	PublishedAt     time.Time `json:"publishedAt"`
	ModifiedAt      time.Time `json:"modifiedAt"`
}

// ListFilter — фильтр выдачи. Page считается с нуля.
type ListFilter struct {
	Direction    string `query:"direction" validate:"omitempty,max=32"`
	Region       string `query:"region" validate:"omitempty,numeric,max=13"`
	Query        string `query:"q" validate:"omitempty,max=100"`
	NoExperience bool   `query:"noExperience"`
	Page         int    `query:"page" validate:"gte=0"`
	PerPage      int    `query:"perPage" validate:"gte=0"`
}

type Page struct {
	Items   []Vacancy `json:"items"`
	Total   int       `json:"total"`
	Page    int       `json:"page"`
	PerPage int       `json:"perPage"`
}

type Region struct {
	Code  string `json:"code" db:"region_code"`
	Name  string `json:"name" db:"region_name"`
	Count int    `json:"count" db:"count"`
}

// SourceQuery — один запрос к источнику.
type SourceQuery struct {
	Text         string
	ModifiedFrom time.Time
	Page         int
	PerPage      int
}

// SyncConfig — как часто и насколько глубоко ходить в источник.
type SyncConfig struct {
	Interval time.Duration
	// PagesPerQuery — сколько страниц брать на каждый поисковый запрос направления.
	PagesPerQuery int
	PerPage       int
	// MaxAge — берём только вакансии, обновлённые за этот срок.
	MaxAge time.Duration
	// Retention — вакансия, которую синхронизация не видела дольше этого срока, удаляется.
	Retention    time.Duration
	RequestDelay time.Duration
}

type SyncReport struct {
	Requests int   `json:"requests"`
	Fetched  int   `json:"fetched"`
	Saved    int   `json:"saved"`
	Skipped  int   `json:"skipped"`
	Failed   int   `json:"failed"`
	Deleted  int64 `json:"deleted"`
}
