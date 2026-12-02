package initx

import (
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/stdlib"
	"github.com/jmoiron/sqlx"

	"offer-backend/config"
)

// TestRouteWiring проверяет сборку маршрутов без БД: sql.DB подключается лениво,
// а проверяемые ответы отдаются до обращения к базе.
func TestRouteWiring(t *testing.T) {
	t.Parallel()

	connConfig, err := pgx.ParseConfig("postgres://nobody@127.0.0.1:1/none?sslmode=disable")
	if err != nil {
		t.Fatal(err)
	}

	db := sqlx.NewDb(stdlib.OpenDB(*connConfig), "pgx")
	t.Cleanup(func() { _ = db.Close() })

	cfg := &config.Config{}
	cfg.Server.BodyLimitBytes = 1 << 20
	cfg.Import.MaxFileBytes = 1 << 20

	server := NewServer(cfg, db, slog.New(slog.NewTextHandler(io.Discard, nil)))
	if _, err = server.MapHandlers(); err != nil {
		t.Fatal(err)
	}

	cases := []struct {
		method, path, body string
		want               int
	}{
		{http.MethodGet, "/v1/catalog", "", http.StatusOK},
		// Регистрация публичная: битое тело даёт 400, а не 401 от auth.
		{http.MethodPost, "/v1/auth/register", "{", http.StatusBadRequest},
		{http.MethodPost, "/v1/auth/login", `{"login":"a","password":"b","extra":1}`, http.StatusBadRequest},
		{http.MethodGet, "/v1/state", "", http.StatusUnauthorized},
		{http.MethodPost, "/v1/commands/profile", "{}", http.StatusUnauthorized},
		{http.MethodPost, "/v1/ai/discovery", "{}", http.StatusUnauthorized},
		{http.MethodGet, "/v1/usage", "", http.StatusUnauthorized},
		{http.MethodPost, "/v1/resumes/import", "", http.StatusUnauthorized},
		{http.MethodDelete, "/v1/session", "", http.StatusUnauthorized},
		{http.MethodDelete, "/v1/account", "", http.StatusUnauthorized},
		// Вакансии публичные: неверный фильтр — 400 до обращения к БД, а не 401.
		{http.MethodGet, "/v1/vacancies?perPage=500", "", http.StatusBadRequest},
		{http.MethodGet, "/v1/vacancies?direction=space", "", http.StatusBadRequest},
		{http.MethodGet, "/v1/vacancies?page=abc", "", http.StatusBadRequest},
		{http.MethodGet, "/v1/vacancies?region=moscow", "", http.StatusBadRequest},
	}

	for _, tc := range cases {
		req := httptest.NewRequest(tc.method, tc.path, strings.NewReader(tc.body))
		req.Header.Set("Content-Type", "application/json")

		resp, err := server.fiber.Test(req)
		if err != nil {
			t.Fatalf("%s %s: %v", tc.method, tc.path, err)
		}

		_ = resp.Body.Close()

		if resp.StatusCode != tc.want {
			t.Errorf("%s %s: status %d, want %d", tc.method, tc.path, resp.StatusCode, tc.want)
		}
	}
}
