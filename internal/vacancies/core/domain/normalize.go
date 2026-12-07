package domain

import (
	"fmt"
	"html"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"
)

// Лимиты держат вакансию заметно меньше career.MaxJobBytes, чтобы её можно было сохранить себе целиком.
const (
	maxTitleRunes       = 200
	maxCompanyRunes     = 300
	maxDescriptionRunes = 8000
	maxRequirementRunes = 200
	maxRequirements     = 12
	maxShortRunes       = 300
)

var (
	tagPattern       = regexp.MustCompile(`(?i)<br\s*/?>|</p>|</li>|<[^>]*>`)
	spacePattern     = regexp.MustCompile(`[ \t\f\v\x{00a0}]+`)
	blankLinePattern = regexp.MustCompile(`\n{3,}`)
	listSplitPattern = regexp.MustCompile(`[;\n]+`)
)

// Normalize чистит текст от HTML, лишних пробелов и дублей, режет по лимитам и собирает
// человекочитаемые зарплату и опыт.
func (v *Vacancy) Normalize() {
	v.Title = CleanText(v.Title, maxTitleRunes)
	v.Company = CleanText(v.Company, maxCompanyRunes)
	v.Description = CleanText(v.Description, maxDescriptionRunes)
	v.Education = CleanText(v.Education, maxShortRunes)
	v.Format = CleanText(v.Format, maxShortRunes)
	v.RegionName = CleanText(v.RegionName, maxShortRunes)
	v.Location = CleanText(v.Location, maxShortRunes)
	v.Requirements = cleanList(v.Requirements)
	v.ExperienceYears = max(v.ExperienceYears, 0)
	v.Experience = ExperienceText(v.ExperienceYears)
	v.SalaryMin, v.SalaryMax = max(v.SalaryMin, 0), max(v.SalaryMax, 0)
	v.Salary = SalaryText(v.SalaryMin, v.SalaryMax)

	if v.ModifiedAt.IsZero() {
		v.ModifiedAt = v.PublishedAt
	}

	if !strings.HasPrefix(v.URL, "https://") && !strings.HasPrefix(v.URL, "http://") {
		v.URL = ""
	}
}

// Valid — минимум, без которого вакансию нельзя показать.
func (v *Vacancy) Valid() bool {
	return v.ExternalID != "" && v.Title != "" && v.Description != ""
}

// CleanText убирает теги и HTML-сущности, схлопывает пробелы и обрезает до maxRunes.
func CleanText(s string, maxRunes int) string {
	s = tagPattern.ReplaceAllStringFunc(s, func(tag string) string {
		if tag[1] == '/' || strings.HasPrefix(strings.ToLower(tag), "<br") {
			return "\n"
		}

		return " "
	})
	s = html.UnescapeString(s)
	s = strings.ReplaceAll(s, "\r", "")
	s = spacePattern.ReplaceAllString(s, " ")

	lines := strings.Split(s, "\n")
	for i, line := range lines {
		lines[i] = strings.TrimSpace(line)
	}

	s = strings.TrimSpace(blankLinePattern.ReplaceAllString(strings.Join(lines, "\n"), "\n\n"))

	return truncate(s, maxRunes)
}

// SplitList режет текст требований на пункты по «;» и переводам строк.
func SplitList(s string) []string {
	return listSplitPattern.Split(s, -1)
}

func cleanList(items []string) []string {
	result := make([]string, 0, min(len(items), maxRequirements))
	seen := make(map[string]bool, len(items))

	for _, item := range items {
		item = strings.Trim(CleanText(item, maxRequirementRunes), " .,-–—•")
		key := strings.ToLower(item)

		if item == "" || seen[key] {
			continue
		}

		seen[key] = true
		result = append(result, item)

		if len(result) == maxRequirements {
			break
		}
	}

	return result
}

func truncate(s string, maxRunes int) string {
	if utf8.RuneCountInString(s) <= maxRunes {
		return s
	}

	runes := []rune(s)

	return strings.TrimSpace(string(runes[:maxRunes-1])) + "…"
}

// ExperienceText: 0 → «Без опыта», 1 → «От 1 года», 3 → «От 3 лет».
func ExperienceText(years int) string {
	if years <= 0 {
		return "Без опыта"
	}

	if years%10 == 1 && years%100 != 11 {
		return fmt.Sprintf("От %d года", years)
	}

	return fmt.Sprintf("От %d лет", years)
}

// SalaryText собирает вилку в рублях. Нули означают, что граница не указана.
func SalaryText(minSalary, maxSalary int) string {
	switch {
	case minSalary == 0 && maxSalary == 0:
		return "Не указана"
	case maxSalary == 0 || minSalary == maxSalary:
		return "от " + money(minSalary) + " ₽"
	case minSalary == 0:
		return "до " + money(maxSalary) + " ₽"
	default:
		return money(minSalary) + " – " + money(maxSalary) + " ₽"
	}
}

// money: 35000 → «35 000» с неразрывным пробелом между разрядами.
func money(n int) string {
	digits := strconv.Itoa(n)

	var b strings.Builder

	for i, d := range digits {
		if i > 0 && (len(digits)-i)%3 == 0 {
			b.WriteRune(' ')
		}

		b.WriteRune(d)
	}

	return b.String()
}
