package service

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	careerdomain "offer-backend/internal/career/core/domain"
	careerservice "offer-backend/internal/career/core/service"
	"offer-backend/internal/catalog/adapters/driven/embedded"
	catalogservice "offer-backend/internal/catalog/core/service"
	"offer-backend/internal/coach/core/domain"
	shareddomain "offer-backend/internal/shared/core/domain"
)

// newTestService — сервис без БД и модели: buildPrompt, validate и apply от них не зависят.
func newTestService(t *testing.T) *Service {
	t.Helper()

	repo, err := embedded.NewRepository()
	if err != nil {
		t.Fatal(err)
	}

	catalog := catalogservice.New(repo)

	return &Service{career: careerservice.New(nil, catalog), catalog: catalog}
}

func stateWithResume() careerdomain.State {
	st := careerdomain.State{}
	st.Normalize()
	st.Profile.Name = "PRIVATE_NAME"
	st.Resumes = []careerdomain.Resume{{
		ID: "r", Version: 1, Confirmed: true, Name: "PRIVATE_NAME",
		Contacts: "PRIVATE_PHONE", Experience: "Мой реальный опыт",
	}}

	return st
}

func TestPromptPrivacyAndOwnership(t *testing.T) {
	t.Parallel()

	s := newTestService(t)
	ctx := context.Background()
	st := stateWithResume()

	src, _, err := s.buildPrompt(ctx, st, domain.GenerateReq{
		Kind: domain.KindCompare, JobID: "food-1", ResumeID: "r", ResumeVersion: 1,
	})
	if err != nil {
		t.Fatal(err)
	}

	if strings.Contains(string(mustJSON(src)), "PRIVATE_") {
		t.Fatal("name or contacts leaked into the prompt")
	}

	if src["resume.experience"] != "Мой реальный опыт" || src["job.title"] == "" {
		t.Fatalf("expected resume and job sources, got %v", src)
	}

	// Чужая тренировка не находится: поиск идёт только по состоянию владельца.
	_, _, err = s.buildPrompt(ctx, st, domain.GenerateReq{Kind: domain.KindMessage, SessionID: "another-user"})
	if !errors.Is(err, shareddomain.ErrNotFound) {
		t.Fatalf("foreign session: want not found, got %v", err)
	}

	st.Resumes[0].Confirmed = false

	_, _, err = s.buildPrompt(ctx, st, domain.GenerateReq{
		Kind: domain.KindCompare, JobID: "food-1", ResumeID: "r", ResumeVersion: 1,
	})
	if !errors.Is(err, shareddomain.ErrValidation) {
		t.Fatalf("unconfirmed resume: want validation error, got %v", err)
	}
}

func TestReportSourcesAndPrematureEnd(t *testing.T) {
	t.Parallel()

	invented := careerdomain.Report{Findings: []careerdomain.Finding{
		{Title: "Опыт", Detail: "Нет", Kind: domain.FindingGap, Sources: []string{"invented"}},
	}}
	if err := validateReport(domain.KindCompare, invented, map[string]any{"resume.skills": "касса"}, nil); err == nil {
		t.Fatal("invented source accepted")
	}

	s := newTestService(t)
	st := careerdomain.State{Simulations: []careerdomain.Simulation{
		{ID: "s", Messages: []careerdomain.Message{{Role: domain.RoleHR, Text: "Вопрос"}}},
	}}
	r := careerdomain.Report{Message: "Отказ", Outcome: domain.OutcomeRejection}

	err := s.applyResult(context.Background(), &st, domain.GenerateReq{
		Kind: domain.KindMessage, SessionID: "s", Text: "Мой ответ",
	}, &r)
	if !errors.Is(err, shareddomain.ErrUpstream) {
		t.Fatalf("premature end: want upstream error, got %v", err)
	}
}

func TestDiscoverySchemaRequiresShortlistAfterClarifications(t *testing.T) {
	t.Parallel()

	ids := []string{"food", "retail", "warehouse"}
	schema := responseSchema(map[string]any{"availableDirections": ids, "clarifications": "Люблю людей"}, ids)

	var decoded struct {
		Properties struct {
			Recommendations struct {
				MinItems int `json:"minItems"`
				MaxItems int `json:"maxItems"`
			} `json:"recommendations"`
			Questions struct {
				MaxItems int `json:"maxItems"`
			} `json:"questions"`
		} `json:"properties"`
	}

	if err := json.Unmarshal(mustJSON(schema), &decoded); err != nil {
		t.Fatal(err)
	}

	recs := decoded.Properties.Recommendations
	if recs.MinItems != domain.MinRecommendations || recs.MaxItems != domain.MaxRecommendations ||
		decoded.Properties.Questions.MaxItems != 0 {
		t.Fatalf("discovery schema: %+v", decoded.Properties)
	}

	tooFew := careerdomain.Report{Recommendations: []careerdomain.Recommendation{
		{Direction: "food", Readiness: domain.ReadinessNow},
	}}
	if err := validateReport(domain.KindDiscovery, tooFew, nil, ids); err == nil {
		t.Fatal("single recommendation accepted")
	}
}

func TestBudgetAllows(t *testing.T) {
	t.Parallel()

	b := domain.Budget{GlobalMonthUSD: 1, UserMonthUSD: 0.5, UserDailyRequests: 2}

	cases := []struct {
		spend domain.Spend
		want  bool
	}{
		{domain.Spend{}, true},
		{domain.Spend{Total: 0.95}, false},
		{domain.Spend{User: 0.45}, false},
		{domain.Spend{DailyRequests: 2}, false},
	}

	for _, tc := range cases {
		if got := b.Allows(tc.spend, 0.1); got != tc.want {
			t.Errorf("Allows(%+v) = %v, want %v", tc.spend, got, tc.want)
		}
	}
}
