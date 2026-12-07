package service_test

import (
	"context"
	"errors"
	"testing"

	"offer-backend/internal/catalog/adapters/driven/embedded"
	"offer-backend/internal/catalog/core/service"
	shareddomain "offer-backend/internal/shared/core/domain"
)

func TestCatalogCoversCareers(t *testing.T) {
	t.Parallel()

	repo, err := embedded.NewRepository()
	if err != nil {
		t.Fatal(err)
	}

	ctx := context.Background()
	svc := service.New(repo)

	catalog, err := svc.GetCatalog(ctx)
	if err != nil {
		t.Fatal(err)
	}

	const directions, jobsPerDirection, resumesPerDirection = 12, 3, 2

	if len(catalog.Directions) != directions || len(catalog.Jobs) != directions*jobsPerDirection ||
		len(catalog.Resumes) != directions*resumesPerDirection {
		t.Fatalf("unexpected catalog size: %d directions, %d jobs, %d resumes",
			len(catalog.Directions), len(catalog.Jobs), len(catalog.Resumes))
	}

	known := map[string]bool{}
	for _, d := range catalog.Directions {
		known[d.ID] = true
	}

	for _, j := range catalog.Jobs {
		if !known[j.Direction] || !j.Educational || len(j.Requirements) == 0 {
			t.Errorf("job %s is not a valid educational job", j.ID)
		}
	}

	job, err := svc.GetJob(ctx, catalog.Jobs[0].ID)
	if err != nil || job.ID != catalog.Jobs[0].ID {
		t.Fatalf("GetJob: %+v, %v", job, err)
	}

	if _, err = svc.GetJob(ctx, "missing"); !errors.Is(err, shareddomain.ErrNotFound) {
		t.Fatalf("GetJob(missing): want not found, got %v", err)
	}
}
