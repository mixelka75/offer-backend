package service

import (
	"slices"
	"strings"

	careerdomain "offer-backend/internal/career/core/domain"
	"offer-backend/internal/coach/core/domain"
)

// validateReport — серверная проверка ответа модели поверх схемы: схема не гарантирует,
// что провайдер её соблюдёт.
func validateReport(kind domain.Kind, r careerdomain.Report, src map[string]any, directionIDs []string) error {
	if len(r.Questions) > domain.MaxQuestions || len(r.Recommendations) > domain.MaxRecommendations ||
		len(r.Findings) > domain.MaxFindings || len(r.Steps) > domain.MaxSteps {
		return domain.ErrReportTooLarge
	}

	if err := validateFindings(r.Findings, src); err != nil {
		return err
	}

	if kind == domain.KindDiscovery {
		if err := validateDiscovery(r, directionIDs); err != nil {
			return err
		}
	}

	return validateInterview(kind, r)
}

func validateFindings(findings []careerdomain.Finding, src map[string]any) error {
	for _, f := range findings {
		if strings.TrimSpace(f.Title) == "" || strings.TrimSpace(f.Detail) == "" {
			return domain.ErrFindingUnexplained
		}

		if !slices.Contains(domain.FindingKinds, f.Kind) {
			return domain.ErrFindingKind
		}

		if len(f.Sources) == 0 {
			return domain.ErrFindingNoSources
		}

		for _, ref := range f.Sources {
			if _, ok := src[ref]; !ok {
				return domain.ErrFindingBadSource
			}
		}
	}

	return nil
}

func validateDiscovery(r careerdomain.Report, directionIDs []string) error {
	if len(r.Recommendations) == 0 && len(r.Questions) == 0 {
		return domain.ErrNoDiscovery
	}

	if len(r.Recommendations) > 0 && len(r.Recommendations) < domain.MinRecommendations {
		return domain.ErrTooFewDirections
	}

	for _, rec := range r.Recommendations {
		readiness := rec.Readiness == domain.ReadinessNow || rec.Readiness == domain.ReadinessPrepare
		if !slices.Contains(directionIDs, rec.Direction) || !readiness {
			return domain.ErrUnknownDirection
		}
	}

	return nil
}

func validateInterview(kind domain.Kind, r careerdomain.Report) error {
	if kind.Interactive() && strings.TrimSpace(r.Message) == "" {
		return domain.ErrNoMessage
	}

	if (kind == domain.KindStart || kind == domain.KindHint) && r.Outcome != domain.OutcomeNone {
		return domain.ErrPrematureOutcome
	}

	if kind == domain.KindMessage && r.Outcome != domain.OutcomeNone &&
		(r.Summary == "" || len(r.Findings) == 0 || len(r.Steps) == 0) {
		return domain.ErrOutcomeNoReview
	}

	if r.Outcome != domain.OutcomeNone && r.Outcome != domain.OutcomeInvitation &&
		r.Outcome != domain.OutcomeRejection {
		return domain.ErrUnknownOutcome
	}

	return nil
}

// attachSourceTexts сохраняет рядом с отчётом тексты источников, на которые ссылаются выводы,
// чтобы клиент показал их, даже если состояние потом изменится.
func attachSourceTexts(r *careerdomain.Report, src map[string]any) {
	r.SourceTexts = map[string]string{}

	for _, finding := range r.Findings {
		for _, ref := range finding.Sources {
			text, ok := src[ref].(string)
			if !ok {
				text = string(mustJSON(src[ref]))
			}

			if runes := []rune(text); len(runes) > domain.MaxSourceTextRunes {
				text = string(runes[:domain.MaxSourceTextRunes]) + "…"
			}

			r.SourceTexts[ref] = text
		}
	}
}
