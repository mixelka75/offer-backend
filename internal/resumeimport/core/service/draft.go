package service

import (
	"strings"

	careerdomain "offer-backend/internal/career/core/domain"
)

type section int

const (
	sectionExperience section = iota
	sectionSkills
	sectionSummary
	sectionEducation
	sectionContacts
)

// headings — распространённые русские заголовки разделов резюме.
var headings = map[string]section{
	"навыки":                sectionSkills,
	"ключевые навыки":       sectionSkills,
	"о себе":                sectionSummary,
	"обо мне":               sectionSummary,
	"опыт":                  sectionExperience,
	"опыт работы":           sectionExperience,
	"проекты":               sectionExperience,
	"образование":           sectionEducation,
	"образование и курсы":   sectionEducation,
	"контакты":              sectionContacts,
	"контактная информация": sectionContacts,
}

// DraftFromText раскладывает текст по разделам по заголовкам. Весь текст сохраняется:
// то, что до первого заголовка, попадает в опыт. Черновик не подтверждён.
func DraftFromText(title, text string) careerdomain.Resume {
	var parts [sectionContacts + 1]strings.Builder

	current := sectionExperience

	for _, line := range strings.Split(text, "\n") {
		label := strings.ToLower(strings.TrimSpace(strings.TrimSuffix(line, ":")))
		if next, ok := headings[label]; ok {
			current = next

			continue
		}

		if value := strings.TrimSpace(line); value != "" {
			parts[current].WriteString(value + "\n")
		}
	}

	field := func(s section) string { return strings.TrimSpace(parts[s].String()) }

	return careerdomain.Resume{
		Title:      title,
		Experience: field(sectionExperience),
		Skills:     field(sectionSkills),
		Summary:    field(sectionSummary),
		Education:  field(sectionEducation),
		Contacts:   field(sectionContacts),
	}
}
