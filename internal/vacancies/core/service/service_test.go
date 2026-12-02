package service

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"offer-backend/internal/catalog/adapters/driven/embedded"
	catalogservice "offer-backend/internal/catalog/core/service"
	shareddomain "offer-backend/internal/shared/core/domain"
	"offer-backend/internal/vacancies/core/domain"
)

type fakeSource struct {
	pages map[string][][]domain.Vacancy
	fail  map[string]bool
	calls []domain.SourceQuery
}

func (f *fakeSource) Search(_ context.Context, q domain.SourceQuery) ([]domain.Vacancy, error) {
	f.calls = append(f.calls, q)

	if f.fail[q.Text] {
		return nil, errors.New("source down")
	}

	pages := f.pages[q.Text]
	if q.Page >= len(pages) {
		return nil, nil
	}

	return pages[q.Page], nil
}

type fakeRepo struct {
	saved         []domain.Vacancy
	syncedAt      time.Time
	deletedBefore time.Time
	last          time.Time
	filter        domain.ListFilter
}

func (r *fakeRepo) Upsert(_ context.Context, v []domain.Vacancy, at time.Time) error {
	r.saved, r.syncedAt = v, at

	return nil
}

func (r *fakeRepo) DeleteSyncedBefore(_ context.Context, before time.Time) (int64, error) {
	r.deletedBefore = before

	return 3, nil
}

func (r *fakeRepo) LastSyncedAt(context.Context) (time.Time, error) { return r.last, nil }

func (r *fakeRepo) List(_ context.Context, f domain.ListFilter) ([]domain.Vacancy, int, error) {
	r.filter = f

	return []domain.Vacancy{}, 0, nil
}

func (r *fakeRepo) Get(context.Context, string) (domain.Vacancy, error) {
	return domain.Vacancy{}, domain.ErrNotFound
}

func (r *fakeRepo) Regions(context.Context) ([]domain.Region, error) { return nil, nil }

func vacancy(id, title string) domain.Vacancy {
	return domain.Vacancy{ID: "src-" + id, ExternalID: id, Title: title, Description: "Описание"}
}

func newTestService(source *fakeSource, repo *fakeRepo, now time.Time) *Service {
	svc := New(repo, source, domain.SyncConfig{
		Interval: 6 * time.Hour, PagesPerQuery: 3, PerPage: 2, MaxAge: 24 * time.Hour, Retention: 48 * time.Hour,
	}).(*Service)
	svc.now = func() time.Time { return now }

	return svc
}

func TestSyncClassifiesDedupesAndPages(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 11, 30, 12, 0, 0, 0, time.UTC)
	source := &fakeSource{pages: map[string][][]domain.Vacancy{
		// Полная страница — сервис идёт за следующей; неполная — останавливается.
		"повар": {
			{vacancy("1", "Повар"), vacancy("2", "Бухгалтер-калькулятор")},
			{vacancy("3", "Повар-кондитер")},
		},
		"программист": {{vacancy("4", "Инженер-программист")}},
		"инженер":     {{vacancy("4", "Инженер-программист"), vacancy("5", "Инженер-конструктор")}},
		"официант":    {{vacancy("6", "Официант"), {ID: "src-7", ExternalID: "7", Title: "Официант"}}},
	}}
	repo := &fakeRepo{}

	report, err := newTestService(source, repo, now).Sync(context.Background())
	if err != nil {
		t.Fatal(err)
	}

	got := map[string]string{}
	for _, v := range repo.saved {
		got[v.ExternalID] = v.Direction
	}

	want := map[string]string{"1": "food", "3": "food", "4": "development", "5": "engineering", "6": "food"}
	if len(got) != len(want) {
		t.Fatalf("saved %v, want %v", got, want)
	}

	for id, direction := range want {
		if got[id] != direction {
			t.Errorf("vacancy %s: direction %q, want %q", id, got[id], direction)
		}
	}

	if !repo.syncedAt.Equal(now) || !repo.deletedBefore.Equal(now.Add(-48*time.Hour)) || report.Deleted != 3 {
		t.Fatalf("synced %v, deleted before %v, report %+v", repo.syncedAt, repo.deletedBefore, report)
	}

	pages := 0

	for _, q := range source.calls {
		if q.Text == "повар" {
			pages++
		}

		if !q.ModifiedFrom.Equal(now.Add(-24*time.Hour)) || q.PerPage != 2 {
			t.Fatalf("query %+v", q)
		}
	}

	if pages != 2 {
		t.Fatalf("повар: %d pages requested, want 2", pages)
	}
}

func TestSyncKeepsOldVacanciesWhenSourceFails(t *testing.T) {
	t.Parallel()

	source := &fakeSource{
		pages: map[string][][]domain.Vacancy{"повар": {{vacancy("1", "Повар")}}},
		fail:  map[string]bool{"курьер": true},
	}
	repo := &fakeRepo{}

	report, err := newTestService(source, repo, time.Now()).Sync(context.Background())
	if err == nil || report.Failed != 1 {
		t.Fatalf("want partial failure, got %+v, %v", report, err)
	}

	if len(repo.saved) != 1 || !repo.deletedBefore.IsZero() {
		t.Fatalf("saved %d, deleted before %v", len(repo.saved), repo.deletedBefore)
	}
}

func TestUntilNextSyncAndListValidation(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 11, 30, 12, 0, 0, 0, time.UTC)
	repo := &fakeRepo{}
	svc := newTestService(&fakeSource{}, repo, now)
	ctx := context.Background()

	for last, want := range map[time.Time]time.Duration{
		{}:                       0,
		now.Add(-time.Hour):      5 * time.Hour,
		now.Add(-10 * time.Hour): 0,
	} {
		repo.last = last
		if got, _ := svc.UntilNextSync(ctx); got != want {
			t.Errorf("last %v: wait %v, want %v", last, got, want)
		}
	}

	page, err := svc.List(ctx, domain.ListFilter{Direction: "food"})
	if err != nil || page.PerPage != domain.DefaultPerPage || repo.filter.PerPage != domain.DefaultPerPage {
		t.Fatalf("default page size: %+v, %v", page, err)
	}

	for _, f := range []domain.ListFilter{{Direction: "space"}, {PerPage: 500}, {Page: -1}} {
		if _, err = svc.List(ctx, f); !errors.Is(err, shareddomain.ErrValidation) {
			t.Errorf("filter %+v: want validation error, got %v", f, err)
		}
	}
}

// Направления правил должны существовать в каталоге, иначе вакансии окажутся вне фильтров приложения.
func TestRulesCoverCatalogDirections(t *testing.T) {
	t.Parallel()

	repo, err := embedded.NewRepository()
	if err != nil {
		t.Fatal(err)
	}

	ids, err := catalogservice.New(repo).DirectionIDs(context.Background())
	if err != nil {
		t.Fatal(err)
	}

	ruled := make([]string, 0, len(domain.DirectionRules))
	for _, r := range domain.DirectionRules {
		ruled = append(ruled, r.Direction)
	}

	slices.Sort(ids)
	slices.Sort(ruled)

	if !slices.Equal(ids, ruled) {
		t.Fatalf("catalog directions %v, rules %v", ids, ruled)
	}
}
