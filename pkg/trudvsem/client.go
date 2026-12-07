// Package trudvsem — клиент открытого API вакансий портала «Работа России» (opendata.trudvsem.ru).
// Ключ не нужен. Пакет ничего не знает о домене приложения: он только ходит в API и разбирает ответ.
package trudvsem

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/go-resty/resty/v2"
)

const (
	DefaultBaseURL = "https://opendata.trudvsem.ru/api/v1"
	// MaxPerPage — больше API не отдаёт: limit=101 молча режется до 100.
	MaxPerPage = 100

	defaultTimeout   = 30 * time.Second
	defaultUserAgent = "offer-backend"
	// Ответ страницы на 100 вакансий занимает ~300 КБ; лимит защищает от неожиданно огромного тела.
	maxResponseBytes = 16 << 20
	modifiedLayout   = "2006-01-02T15:04:05Z"
)

// ErrAPI — API ответил ошибкой: HTTP-статус не 2xx или status внутри тела не "200".
var ErrAPI = errors.New("trudvsem: api error")

type Config struct {
	BaseURL    string
	Timeout    time.Duration
	UserAgent  string
	RetryCount int
}

type Client struct {
	http *resty.Client
}

func New(cfg Config) *Client {
	if cfg.BaseURL == "" {
		cfg.BaseURL = DefaultBaseURL
	}

	if cfg.Timeout <= 0 {
		cfg.Timeout = defaultTimeout
	}

	if cfg.UserAgent == "" {
		cfg.UserAgent = defaultUserAgent
	}

	client := resty.New().
		SetBaseURL(strings.TrimRight(cfg.BaseURL, "/")).
		SetTimeout(cfg.Timeout).
		SetHeader("User-Agent", cfg.UserAgent).
		SetHeader("Accept", "application/json").
		SetResponseBodyLimit(maxResponseBytes).
		SetRetryCount(cfg.RetryCount).
		SetRetryWaitTime(time.Second).
		SetRetryMaxWaitTime(10 * time.Second).
		// Условие заменяет встроенную проверку resty, поэтому сетевые ошибки перечислены явно.
		AddRetryCondition(func(r *resty.Response, err error) bool {
			if err != nil {
				return true
			}

			return r != nil &&
				(r.StatusCode() == http.StatusTooManyRequests || r.StatusCode() >= http.StatusInternalServerError)
		})

	return &Client{http: client}
}

// SearchParams — параметры поиска. Page — номер страницы с нуля (в API это offset).
type SearchParams struct {
	Text         string
	RegionCode   string
	ModifiedFrom time.Time
	Page         int
	PerPage      int
}

type SearchResult struct {
	Total     int
	Vacancies []Vacancy
}

// Search ищет вакансии по всей стране или в одном регионе (RegionCode — 13-значный код КЛАДР).
func (c *Client) Search(ctx context.Context, p SearchParams) (result SearchResult, err error) {
	if p.PerPage <= 0 || p.PerPage > MaxPerPage {
		p.PerPage = MaxPerPage
	}

	req := c.http.R().
		SetContext(ctx).
		SetQueryParam("offset", strconv.Itoa(max(p.Page, 0))).
		SetQueryParam("limit", strconv.Itoa(p.PerPage))

	if p.Text != "" {
		req.SetQueryParam("text", p.Text)
	}

	if !p.ModifiedFrom.IsZero() {
		req.SetQueryParam("modifiedFrom", p.ModifiedFrom.UTC().Format(modifiedLayout))
	}

	path := "/vacancies"
	if p.RegionCode != "" {
		path = "/vacancies/region/{code}"
		req.SetPathParam("code", p.RegionCode)
	}

	resp, err := req.Get(path)
	if err != nil {
		return result, fmt.Errorf("trudvsem.Search(text: %s, page: %d): %w", p.Text, p.Page, err)
	}

	if resp.IsError() {
		return result, fmt.Errorf("trudvsem.Search(text: %s, page: %d): http %d: %w",
			p.Text, p.Page, resp.StatusCode(), ErrAPI)
	}

	var body searchResponse
	if err = json.Unmarshal(resp.Body(), &body); err != nil {
		return result, fmt.Errorf("trudvsem.Search(text: %s, page: %d).Decode: %w", p.Text, p.Page, err)
	}

	// API отвечает HTTP 200 даже на ошибку, а настоящий статус кладёт в тело.
	if body.Status != http.StatusOK {
		return result, fmt.Errorf("trudvsem.Search(text: %s, page: %d): status %d %q: %w",
			p.Text, p.Page, body.Status, body.Meta.Error, ErrAPI)
	}

	result.Total = int(body.Meta.Total)
	result.Vacancies = make([]Vacancy, 0, len(body.Results.Vacancies))

	for _, item := range body.Results.Vacancies {
		result.Vacancies = append(result.Vacancies, item.Vacancy)
	}

	return result, nil
}
