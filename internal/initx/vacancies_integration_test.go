package initx

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	careerdomain "offer-backend/internal/career/core/domain"
	vacanciesPg "offer-backend/internal/vacancies/adapters/driven/postgres"
	vacanciesSource "offer-backend/internal/vacancies/adapters/driven/trudvsem"
	vacanciesDomain "offer-backend/internal/vacancies/core/domain"
	vacanciesService "offer-backend/internal/vacancies/core/service"
	"offer-backend/pkg/trudvsem"
)

const (
	irkutsk = "3800000000000"
	moscow  = "7700000000000"
)

// fakeTrudvsem отдаёт по одной странице на запрос; withCourier=false имитирует снятую вакансию.
func fakeTrudvsem(withCourier *atomic.Bool) *httptest.Server {
	item := func(id, title, region, duty string, experience int) string {
		return fmt.Sprintf(`{"vacancy":{"id":%q,"job-name":%q,"region":{"region_code":%q,"name":"Регион %s"},
"company":{"name":"ООО Ромашка","email":"private@example.com"},"date_modify":"2026-11-20T10:00:00+0300",
"creation-date":"2026-11-01","salary_min":40000,"salary_max":"55000","duty":%q,
"requirement":{"education":"Среднее","experience":%d},"skills":["Нарезка","Нарезка"],
"vac_url":"https://trudvsem.ru/vacancy/card/1/%s","employment":"Полная занятость","schedule":"Сменная работа",
"contact_person":"PRIVATE_PERSON","contact_list":[{"contact_type":"Телефон","contact_value":"PRIVATE_PHONE"}]}}`,
			id, title, region, region, duty, experience, id)
	}

	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var items []string

		switch r.URL.Query().Get("text") {
		case "повар":
			items = []string{
				item("cook-1", "Повар", irkutsk, "<p>Готовить&nbsp;обеды</p>", 0),
				item("cook-2", "Повар-кондитер", moscow, "Выпечка", 2),
				item("noise", "Бухгалтер", moscow, "Отчёты", 1),
			}
		case "курьер":
			if withCourier.Load() {
				items = []string{item("courier-1", "Курьер", moscow, "Доставка", 0)}
			}
		}

		_, _ = fmt.Fprintf(w, `{"status":"200","meta":{"total":%d},"results":{"vacancies":[%s]}}`,
			len(items), strings.Join(items, ","))
	}))
}

func TestVacanciesSyncAndAPI(t *testing.T) {
	f := setup(t)
	ctx := context.Background()

	var withCourier atomic.Bool
	withCourier.Store(true)

	source := fakeTrudvsem(&withCourier)
	t.Cleanup(source.Close)

	svc := vacanciesService.New(
		vacanciesPg.NewPGRepository(f.db),
		vacanciesSource.NewSource(trudvsem.New(trudvsem.Config{BaseURL: source.URL})),
		vacanciesDomain.SyncConfig{Interval: time.Hour, PagesPerQuery: 2, MaxAge: 720 * time.Hour, Retention: time.Hour},
	)

	report, err := svc.Sync(ctx)
	if err != nil || report.Saved != 3 || report.Skipped != 1 {
		t.Fatalf("first sync: %+v, %v", report, err)
	}

	list := func(query string) vacanciesDomain.Page {
		t.Helper()

		code, raw := f.do(call{method: http.MethodGet, path: "/v1/vacancies" + query})
		if code != http.StatusOK {
			t.Fatalf("list %s: %d %s", query, code, raw)
		}

		if strings.Contains(string(raw), "PRIVATE_") {
			t.Fatal("contacts leaked into the API")
		}

		var page vacanciesDomain.Page
		if err = json.Unmarshal(raw, &page); err != nil {
			t.Fatal(err)
		}

		return page
	}

	for query, want := range map[string]int{
		"":                                 3,
		"?direction=food":                  2,
		"?direction=delivery":              1,
		"?region=" + irkutsk:               1,
		"?noExperience=true":               2,
		"?q=" + "%D0%BA%D0%BE%D0%BD%D0%B4": 1, // «конд»
		"?q=%25":                           0, // «%» ищется буквально, а не как шаблон
		"?perPage=1&page=2":                3,
	} {
		if page := list(query); page.Total != want {
			t.Errorf("list %q: total %d, want %d", query, page.Total, want)
		}
	}

	if page := list("?perPage=1&page=2"); len(page.Items) != 1 || page.Page != 2 {
		t.Fatalf("paging: %+v", page)
	}

	code, raw := f.do(call{method: http.MethodGet, path: "/v1/vacancies/trudvsem-cook-1"})
	if code != http.StatusOK {
		t.Fatalf("get: %d %s", code, raw)
	}

	var cook vacanciesDomain.Vacancy
	_ = json.Unmarshal(raw, &cook)

	if cook.Direction != "food" || cook.Description != "Готовить обеды" || len(cook.Requirements) != 1 ||
		cook.Experience != "Без опыта" || cook.Salary != "40 000 – 55 000 ₽" ||
		cook.Format != "Полная занятость · Сменная работа" || cook.ModifiedAt.IsZero() {
		t.Fatalf("vacancy: %+v", cook)
	}

	if code, _ = f.do(call{method: http.MethodGet, path: "/v1/vacancies/trudvsem-missing"}); code != http.StatusNotFound {
		t.Fatalf("missing vacancy: %d", code)
	}

	code, raw = f.do(call{method: http.MethodGet, path: "/v1/vacancies/regions"})

	var regions []vacanciesDomain.Region
	if err = json.Unmarshal(raw, &regions); code != http.StatusOK || err != nil || len(regions) != 2 ||
		regions[0].Code != moscow || regions[0].Count != 2 {
		t.Fatalf("regions: %d %s", code, raw)
	}

	// Вакансию можно сохранить себе обычной командой job: поля совпадают с career.Job.
	token := f.register("vacancy_saver")

	code, raw = f.command(token, "job", careerdomain.Command{Job: &careerdomain.Job{
		Direction: cook.Direction, Title: cook.Title, Company: cook.Company, Description: cook.Description,
		Requirements: cook.Requirements, Experience: cook.Experience, Format: cook.Format,
		Salary: cook.Salary, URL: cook.URL,
	}})
	if code != http.StatusOK {
		t.Fatalf("save vacancy as job: %d %s", code, raw)
	}

	// Курьера сняли: после следующей синхронизации и истечения Retention он пропадает.
	withCourier.Store(false)

	if _, err = f.db.ExecContext(ctx, "update vacancies set synced_at = now() - interval '2 hours'"); err != nil {
		t.Fatal(err)
	}

	if report, err = svc.Sync(ctx); err != nil || report.Deleted != 1 {
		t.Fatalf("second sync: %+v, %v", report, err)
	}

	if page := list("?direction=delivery"); page.Total != 0 {
		t.Fatalf("removed vacancy still listed: %+v", page)
	}

	if wait, _ := svc.UntilNextSync(ctx); wait <= 0 || wait > time.Hour {
		t.Fatalf("next sync in %v", wait)
	}
}
