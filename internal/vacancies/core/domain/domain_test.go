package domain

import (
	"strings"
	"testing"
	"time"
)

func TestCleanText(t *testing.T) {
	t.Parallel()

	got := CleanText("<p>Готовить&nbsp;блюда</p><ul><li>Нарезка</li><li>Выкладка</li></ul>\r\n\n\n\n  Смены 2/2  ", 1000)

	want := "Готовить блюда\nНарезка\nВыкладка\n\nСмены 2/2"
	if got != want {
		t.Fatalf("CleanText = %q, want %q", got, want)
	}

	if got = CleanText(strings.Repeat("я", 20), 10); got != strings.Repeat("я", 9)+"…" {
		t.Fatalf("truncate = %q", got)
	}
}

func TestSalaryAndExperienceText(t *testing.T) {
	t.Parallel()

	nbsp := " "
	cases := []struct{ got, want string }{
		{SalaryText(0, 0), "Не указана"},
		{SalaryText(35000, 0), "от 35" + nbsp + "000 ₽"},
		{SalaryText(35000, 35000), "от 35" + nbsp + "000 ₽"},
		{SalaryText(0, 120000), "до 120" + nbsp + "000 ₽"},
		{SalaryText(35000, 50000), "35" + nbsp + "000 – 50" + nbsp + "000 ₽"},
		{SalaryText(1500000, 0), "от 1" + nbsp + "500" + nbsp + "000 ₽"},
		{SalaryText(999, 0), "от 999 ₽"},
		{ExperienceText(0), "Без опыта"},
		{ExperienceText(-1), "Без опыта"},
		{ExperienceText(1), "От 1 года"},
		{ExperienceText(3), "От 3 лет"},
		{ExperienceText(11), "От 11 лет"},
		{ExperienceText(21), "От 21 года"},
	}

	for _, tc := range cases {
		if tc.got != tc.want {
			t.Errorf("got %q, want %q", tc.got, tc.want)
		}
	}
}

func TestNormalizeAndValid(t *testing.T) {
	t.Parallel()

	published := time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC)
	v := Vacancy{
		ExternalID: "x", Title: " <b>Повар</b> ", Description: "Готовить",
		Requirements:    []string{"Нарезка", "нарезка", " ", "• Санкнижка."},
		ExperienceYears: -2, SalaryMin: 35000, URL: "javascript:alert(1)", PublishedAt: published,
	}
	v.Normalize()

	if v.Title != "Повар" || len(v.Requirements) != 2 || v.Requirements[1] != "Санкнижка" ||
		v.Experience != "Без опыта" || v.URL != "" || !v.ModifiedAt.Equal(published) || !v.Valid() {
		t.Fatalf("normalized: %+v", v)
	}

	v.Description = ""
	if v.Valid() {
		t.Fatal("vacancy without description accepted")
	}
}

func TestDirectionRules(t *testing.T) {
	t.Parallel()

	rule := func(direction string) DirectionRule {
		for _, r := range DirectionRules {
			if r.Direction == direction {
				return r
			}
		}

		t.Fatalf("no rule for %s", direction)

		return DirectionRule{}
	}

	cases := []struct {
		direction, title string
		want             bool
	}{
		{"retail", "Продавец-кассир", true},
		{"retail", "Кассир билетный", false},
		{"retail", "Бухгалтер", false},
		{"admin", "Администратор по работе с посетителями", true},
		{"admin", "Системный администратор", false},
		{"admin", "Администратор 1С", false},
		{"food", "ПОВАР", true},
		{"development", "Инженер-программист", true},
		{"support", "Оператор колл-центра", true},
	}

	for _, tc := range cases {
		if got := rule(tc.direction).Matches(tc.title); got != tc.want {
			t.Errorf("%s matches %q = %v, want %v", tc.direction, tc.title, got, tc.want)
		}
	}

	if !KnownDirection("food") || KnownDirection("unknown") {
		t.Fatal("KnownDirection")
	}
}
