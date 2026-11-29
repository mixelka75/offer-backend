package service

import (
	"errors"
	"testing"

	"offer-backend/internal/career/core/domain"
	shareddomain "offer-backend/internal/shared/core/domain"
)

func emptyState() domain.State {
	st := domain.State{}
	st.Normalize()

	return st
}

func TestResumeVersionsAreAppendOnly(t *testing.T) {
	t.Parallel()

	st := emptyState()

	apply, err := applyResume(&domain.Resume{Title: "Первое"})
	if err != nil || apply(&st) != nil {
		t.Fatalf("first version: %v", err)
	}

	first := st.Resumes[0]
	if first.ID == "" || first.Version != 1 {
		t.Fatalf("first version: %+v", first)
	}

	edited := first
	edited.Summary = "Новая версия"
	apply, _ = applyResume(&edited)

	if err = apply(&st); err != nil {
		t.Fatal(err)
	}

	if len(st.Resumes) != 2 || st.Resumes[1].Version != 2 || st.Resumes[0].Summary != "" {
		t.Fatalf("history: %+v", st.Resumes)
	}

	// Повторное сохранение от устаревшей версии — конфликт, а не перезапись.
	apply, _ = applyResume(&edited)
	if err = apply(&st); !errors.Is(err, shareddomain.ErrConflict) {
		t.Fatalf("stale version: want conflict, got %v", err)
	}

	if _, err = applyResume(&domain.Resume{Title: "  "}); !errors.Is(err, shareddomain.ErrValidation) {
		t.Fatalf("empty title: want validation, got %v", err)
	}
}

func TestStepToggleAndLegacyOnce(t *testing.T) {
	t.Parallel()

	st := emptyState()
	apply, _ := applyStep("resume")

	_ = apply(&st)
	if len(st.CompletedSteps) != 1 {
		t.Fatal("step not added")
	}

	_ = apply(&st)
	if len(st.CompletedSteps) != 0 {
		t.Fatal("step not toggled off")
	}

	legacy := &domain.State{
		Profile: domain.Profile{Skills: "Касса"},
		Resumes: []domain.Resume{{ID: "old", Version: 7, Title: "Старое"}},
		Jobs:    []domain.Job{{ID: "x", Title: "Своя"}, {ID: "food-1", Educational: true}},
	}

	if err := applyLegacy(legacy)(&st); err != nil {
		t.Fatal(err)
	}

	if st.Profile.Skills != "Касса" || len(st.Resumes) != 1 || st.Resumes[0].Version != 1 ||
		st.Resumes[0].ID == "old" || len(st.Jobs) != 1 {
		t.Fatalf("legacy import: %+v", st)
	}

	if err := applyLegacy(legacy)(&st); !errors.Is(err, shareddomain.ErrConflict) {
		t.Fatalf("second legacy import: want conflict, got %v", err)
	}
}

func TestJobValidation(t *testing.T) {
	t.Parallel()

	for _, job := range []*domain.Job{
		nil,
		{Title: "Без описания"},
		{Title: "Т", Description: "О", URL: "javascript:alert(1)"},
	} {
		if _, err := applyJob(job); !errors.Is(err, shareddomain.ErrValidation) {
			t.Errorf("applyJob(%+v): want validation, got %v", job, err)
		}
	}

	st := emptyState()
	apply, err := applyJob(&domain.Job{ID: "client-id", Title: "Т", Description: "О", Educational: true})

	if err != nil || apply(&st) != nil {
		t.Fatal(err)
	}

	if st.Jobs[0].ID == "client-id" || st.Jobs[0].Educational {
		t.Fatalf("server must own job id and educational flag: %+v", st.Jobs[0])
	}
}
