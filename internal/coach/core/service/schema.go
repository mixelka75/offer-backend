package service

import (
	"strings"

	"offer-backend/internal/coach/core/domain"
)

type jsonSchema = map[string]any

func object(props jsonSchema) jsonSchema {
	keys := make([]string, 0, len(props))
	for k := range props {
		keys = append(keys, k)
	}

	return jsonSchema{"type": "object", "properties": props, "required": keys, "additionalProperties": false}
}

func arr(item any) jsonSchema { return jsonSchema{"type": "array", "items": item} }

func str() jsonSchema { return jsonSchema{"type": "string"} }

func enum(values ...string) jsonSchema { return jsonSchema{"type": "string", "enum": values} }

func responseSchema(src map[string]any, directionIDs []string) jsonSchema {
	finding := object(jsonSchema{
		"title":   jsonSchema{"type": "string", "minLength": 1},
		"detail":  jsonSchema{"type": "string", "minLength": 1},
		"kind":    enum(domain.FindingKinds...),
		"sources": arr(str()),
	})

	if len(src) > 0 {
		refs := make([]string, 0, len(src))
		for ref := range src {
			refs = append(refs, ref)
		}

		finding["properties"].(jsonSchema)["sources"] = jsonSchema{
			"type": "array", "minItems": 1, "items": enum(refs...),
		}
	}

	recommendation := object(jsonSchema{
		"direction": str(), "reason": str(), "readiness": str(), "tasks": str(), "gaps": str(),
	})

	props := jsonSchema{
		"summary":         str(),
		"findings":        jsonSchema{"type": "array", "items": finding, "maxItems": domain.MaxFindings},
		"steps":           arr(str()),
		"questions":       jsonSchema{"type": "array", "items": str(), "maxItems": domain.MaxQuestions},
		"recommendations": arr(recommendation),
		"message":         str(),
		"outcome":         enum(domain.OutcomeNone, domain.OutcomeInvitation, domain.OutcomeRejection),
	}

	if _, discovery := src["availableDirections"]; discovery {
		applyDiscoverySchema(props, recommendation, src, directionIDs)
	}

	return object(props)
}

func applyDiscoverySchema(props, recommendation jsonSchema, src map[string]any, directionIDs []string) {
	props["outcome"] = enum(domain.OutcomeNone)

	fields := recommendation["properties"].(jsonSchema)
	fields["direction"] = enum(directionIDs...)
	fields["readiness"] = enum(domain.ReadinessNow, domain.ReadinessPrepare)

	shortlist := jsonSchema{
		"type": "array", "items": recommendation,
		"minItems": domain.MinRecommendations, "maxItems": domain.MaxRecommendations,
	}

	if text, _ := src["clarifications"].(string); strings.TrimSpace(text) != "" {
		props["recommendations"] = shortlist
		props["questions"] = jsonSchema{"type": "array", "items": str(), "maxItems": 0}

		return
	}

	props["recommendations"] = jsonSchema{"anyOf": []any{
		jsonSchema{"type": "array", "items": recommendation, "maxItems": 0},
		shortlist,
	}}
}
