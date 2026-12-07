package trudvsem

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"
)

const samplePage = `{"status":"200","request":{"api":"v1"},"meta":{"total":14664,"limit":1},"results":{"vacancies":[
{"vacancy":{"id":"0df4a328","source":"Вакансия работодателя",
"region":{"region_code":"3800000000000","name":"Иркутская область"},
"company":{"name":"ОГБУЗ \"ИГКБ № 1\"","email":"private@mail.ru","inn":"3811031492"},
"creation-date":"2024-11-28","date_modify":"2026-11-06T09:02:17+0300",
"salary":"от 35000","salary_min":35000,"salary_max":"50000","job-name":"Повар",
"vac_url":"https://trudvsem.ru/vacancy/card/1/0df4a328","employment":"Полная занятость","schedule":"Сменная работа",
"duty":"Приготовление еды","requirement":{"education":"Среднее профессиональное","experience":1},
"skills":["Нарезка"],"addresses":{"address":[{"location":"г Иркутск, Байкальская, 118"}]},
"contact_list":[{"contact_type":"Телефон","contact_value":"+7(891) 487-71-33"}],"contact_person":"Иванов"}}]}}`

func TestSearchParsesPageAndParams(t *testing.T) {
	t.Parallel()

	var got *http.Request

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = r.Clone(context.Background())
		_, _ = w.Write([]byte(samplePage))
	}))
	t.Cleanup(srv.Close)

	c := New(Config{BaseURL: srv.URL})

	res, err := c.Search(context.Background(), SearchParams{
		Text: "повар", RegionCode: "3800000000000", Page: 2, PerPage: 500,
		ModifiedFrom: time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC),
	})
	if err != nil {
		t.Fatal(err)
	}

	q := got.URL.Query()
	if got.URL.Path != "/vacancies/region/3800000000000" || q.Get("text") != "повар" || q.Get("offset") != "2" ||
		q.Get("limit") != "100" || q.Get("modifiedFrom") != "2026-11-01T00:00:00Z" {
		t.Fatalf("request: %s", got.URL)
	}

	if got.Header.Get("User-Agent") != defaultUserAgent {
		t.Fatalf("user agent: %q", got.Header.Get("User-Agent"))
	}

	if res.Total != 14664 || len(res.Vacancies) != 1 {
		t.Fatalf("result: %+v", res)
	}

	v := res.Vacancies[0]
	modified := time.Date(2026, 11, 6, 6, 2, 17, 0, time.UTC)

	if v.JobName != "Повар" || v.SalaryMin != 35000 || v.SalaryMax != 50000 || v.Requirement.Experience != 1 ||
		!v.ModifiedAt.Equal(modified) || v.CreatedAt.Format(time.DateOnly) != "2024-11-28" ||
		v.Addresses.Location() == "" || v.Region.Code != "3800000000000" {
		t.Fatalf("vacancy: %+v", v)
	}
}

func TestSearchEmptyAndErrors(t *testing.T) {
	t.Parallel()

	var attempts atomic.Int32

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Query().Get("text") {
		case "empty":
			_, _ = w.Write([]byte(`{"status":"200","meta":{"total":0,"limit":1},"results":{}}`))
		case "body-error":
			_, _ = w.Write([]byte(`{"status":"500","meta":{"error":"Проверьте синтаксис"}}`))
		case "flaky":
			if attempts.Add(1) == 1 {
				w.WriteHeader(http.StatusServiceUnavailable)

				return
			}

			_, _ = w.Write([]byte(samplePage))
		default:
			w.WriteHeader(http.StatusBadRequest)
		}
	}))
	t.Cleanup(srv.Close)

	c := New(Config{BaseURL: srv.URL, RetryCount: 1})
	ctx := context.Background()

	res, err := c.Search(ctx, SearchParams{Text: "empty"})
	if err != nil || res.Total != 0 || len(res.Vacancies) != 0 {
		t.Fatalf("empty: %+v, %v", res, err)
	}

	if _, err = c.Search(ctx, SearchParams{Text: "body-error"}); !errors.Is(err, ErrAPI) {
		t.Fatalf("status in body: want ErrAPI, got %v", err)
	}

	if _, err = c.Search(ctx, SearchParams{Text: "bad"}); !errors.Is(err, ErrAPI) {
		t.Fatalf("http 400: want ErrAPI, got %v", err)
	}

	if res, err = c.Search(ctx, SearchParams{Text: "flaky"}); err != nil || len(res.Vacancies) != 1 {
		t.Fatalf("retry after 503: %+v, %v", res, err)
	}
}

func TestIntTolerant(t *testing.T) {
	t.Parallel()

	for raw, want := range map[string]Int{
		`35000`: 35000, `"50000"`: 50000, `""`: 0, `null`: 0, `"от 0"`: 0, `"от 35 000"`: 35000,
		`"до 45\u00a0500 руб."`: 45500, `"договорная"`: 0, `1.5`: 1, `"2,5"`: 2,
	} {
		var n Int
		if err := n.UnmarshalJSON([]byte(raw)); err != nil || n != want {
			t.Errorf("Int(%s) = %d, %v; want %d", raw, n, err, want)
		}
	}
}
