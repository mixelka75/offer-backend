package initx

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gofiber/fiber/v3"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/stdlib"
	"github.com/jmoiron/sqlx"

	"offer-backend/config"
)

func TestRequestLogs(t *testing.T) {
	t.Parallel()

	var logs bytes.Buffer
	logger := slog.New(slog.NewJSONHandler(&logs, &slog.HandlerOptions{Level: slog.LevelDebug}))
	server := NewServer(&config.Config{}, nil, logger)
	if _, err := server.MapHandlers(); err != nil {
		t.Fatal(err)
	}

	server.fiber.Get("/test/:id", func(c fiber.Ctx) error {
		return fmt.Errorf("lookup %s: %w", c.Params("id"), &pgconn.PgError{
			Code: "23505", Detail: "private-db-value",
		})
	})

	for _, tc := range []struct {
		path   string
		status int
	}{
		{"/v1/catalog", http.StatusOK},
		{"/test/private-id?q=private-query", http.StatusInternalServerError},
		{"/private-unmatched-path", http.StatusNotFound},
	} {
		req := httptest.NewRequest(http.MethodGet, tc.path, nil)
		req.Header.Set("Authorization", "Bearer private-token")
		resp, err := server.fiber.Test(req)
		if err != nil {
			t.Fatal(err)
		}
		_ = resp.Body.Close()
		if resp.StatusCode != tc.status {
			t.Fatalf("status for %s: got %d, want %d", tc.path, resp.StatusCode, tc.status)
		}
	}

	if strings.Contains(logs.String(), "private-") {
		t.Fatalf("logs include request data or a raw database error: %s", logs.String())
	}

	var catalogID string
	completed := map[string]string{}
	statuses := map[int]string{}
	dec := json.NewDecoder(&logs)
	for {
		var record struct {
			Message   string `json:"msg"`
			Operation string `json:"operation"`
			Parent    string `json:"parent_operation"`
			RequestID string `json:"request_id"`
			SQLState  string `json:"sqlstate"`
			Route     string `json:"route"`
			Status    int    `json:"status"`
		}
		if err := dec.Decode(&record); err == io.EOF {
			break
		} else if err != nil {
			t.Fatal(err)
		}
		if record.RequestID == "" {
			t.Fatalf("missing request ID: %+v", record)
		}
		if record.Message == "operation completed" {
			if catalogID == "" {
				catalogID = record.RequestID
			}
			if record.RequestID != catalogID {
				t.Fatalf("catalog operations have different request IDs: %+v", record)
			}
			completed[record.Operation] = record.Parent
		}
		if record.Status != 0 {
			statuses[record.Status] = record.RequestID
		}
		if record.Status == http.StatusInternalServerError && (record.Route != "/test/:id" || record.SQLState != "23505") {
			t.Fatalf("wrong route or SQLSTATE: %+v", record)
		}
	}

	if len(completed) != 3 || completed["catalogRepo.GetCatalog"] != "catalogService.GetCatalog" ||
		completed["catalogService.GetCatalog"] != "catalogHandler.GetCatalog" {
		t.Fatalf("wrong operation hierarchy: %v", completed)
	}
	if len(statuses) != 3 || statuses[http.StatusOK] != catalogID ||
		statuses[http.StatusInternalServerError] == catalogID || statuses[http.StatusNotFound] == catalogID {
		t.Fatalf("wrong HTTP request IDs: %v", statuses)
	}
}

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
