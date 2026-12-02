// Package trudvsem — driven-адаптер источника вакансий поверх клиента pkg/trudvsem.
package trudvsem

import (
	"context"
	"fmt"
	"strings"

	"offer-backend/internal/vacancies/core/domain"
	"offer-backend/internal/vacancies/core/ports"
	"offer-backend/pkg/trudvsem"
)

const sourceName = "trudvsem"

type source struct {
	client *trudvsem.Client
}

func NewSource(client *trudvsem.Client) ports.Source {
	return &source{client: client}
}

func (s *source) Search(ctx context.Context, q domain.SourceQuery) (result []domain.Vacancy, err error) {
	page, err := s.client.Search(ctx, trudvsem.SearchParams{
		Text: q.Text, ModifiedFrom: q.ModifiedFrom, Page: q.Page, PerPage: q.PerPage,
	})
	if err != nil {
		return nil, fmt.Errorf("trudvsemSource.Search: %w", err)
	}

	result = make([]domain.Vacancy, 0, len(page.Vacancies))
	for _, v := range page.Vacancies {
		result = append(result, toDomain(v))
	}

	return result, nil
}

// toDomain переносит только нужные поля; контакты в DTO клиента даже не разбираются.
func toDomain(v trudvsem.Vacancy) domain.Vacancy {
	title := v.JobName
	if title == "" {
		title = v.TypicalPosition
	}

	description := v.Duty
	if description == "" {
		description = v.Qualification
	}

	if v.Requirements != "" {
		description += "\n\nТребования: " + v.Requirements
	}

	if v.Benefit != "" {
		description += "\n\nУсловия: " + v.Benefit
	}

	requirements := v.Skills
	if len(requirements) == 0 {
		requirements = domain.SplitList(v.Requirements)
	}

	return domain.Vacancy{
		ID:              sourceName + "-" + v.ID,
		Source:          sourceName,
		ExternalID:      v.ID,
		Title:           title,
		Company:         v.Company.Name,
		Description:     description,
		Requirements:    requirements,
		Education:       v.Requirement.Education,
		ExperienceYears: int(v.Requirement.Experience),
		Format:          joinNonEmpty(" · ", v.Employment, v.Schedule),
		SalaryMin:       int(v.SalaryMin),
		SalaryMax:       int(v.SalaryMax),
		RegionCode:      v.Region.Code,
		RegionName:      v.Region.Name,
		Location:        v.Addresses.Location(),
		URL:             v.URL,
		PublishedAt:     v.CreatedAt.Time,
		ModifiedAt:      v.ModifiedAt.Time,
	}
}

func joinNonEmpty(sep string, parts ...string) string {
	kept := parts[:0]

	for _, p := range parts {
		if p = strings.TrimSpace(p); p != "" {
			kept = append(kept, p)
		}
	}

	return strings.Join(kept, sep)
}
