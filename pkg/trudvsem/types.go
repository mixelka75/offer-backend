package trudvsem

import (
	"encoding/json"
	"regexp"
	"strconv"
	"strings"
	"time"
)

type searchResponse struct {
	Status Int `json:"status"`
	Meta   struct {
		Total Int    `json:"total"`
		Error string `json:"error"`
	} `json:"meta"`
	Results struct {
		Vacancies []struct {
			Vacancy Vacancy `json:"vacancy"`
		} `json:"vacancies"`
	} `json:"results"`
}

// Vacancy — вакансия в формате API. Контакты (contact_list, contact_person, email) не объявлены
// намеренно: это персональные данные, и клиент их не разбирает.
type Vacancy struct {
	ID              string      `json:"id"`
	Source          string      `json:"source"`
	Region          Region      `json:"region"`
	Company         Company     `json:"company"`
	CreatedAt       Time        `json:"creation-date"`
	ModifiedAt      Time        `json:"date_modify"`
	Salary          string      `json:"salary"`
	SalaryMin       Int         `json:"salary_min"`
	SalaryMax       Int         `json:"salary_max"`
	Currency        string      `json:"currency"`
	JobName         string      `json:"job-name"`
	TypicalPosition string      `json:"typicalPosition"`
	CodeProfession  string      `json:"code_profession"`
	URL             string      `json:"vac_url"`
	Employment      string      `json:"employment"`
	Schedule        string      `json:"schedule"`
	Duty            string      `json:"duty"`
	Requirements    string      `json:"requirements"`
	Qualification   string      `json:"qualification"`
	Benefit         string      `json:"benefit"`
	Requirement     Requirement `json:"requirement"`
	Category        Category    `json:"category"`
	Skills          []string    `json:"skills"`
	Addresses       Addresses   `json:"addresses"`
}

type Region struct {
	Code string `json:"region_code"`
	Name string `json:"name"`
}

type Company struct {
	Name string `json:"name"`
	URL  string `json:"url"`
}

type Requirement struct {
	Education string `json:"education"`
	// Experience — требуемый опыт в годах; 0 — без опыта.
	Experience Int `json:"experience"`
}

type Category struct {
	Specialisation string `json:"specialisation"`
}

type Addresses struct {
	Address []struct {
		Location string `json:"location"`
	} `json:"address"`
}

// Location — первый адрес работы или пустая строка.
func (a Addresses) Location() string {
	if len(a.Address) == 0 {
		return ""
	}

	return a.Address[0].Location
}

// Int принимает число, число в кавычках, пустую строку и null. В строке берётся первое число:
// API иногда кладёт в числовые поля текст вроде "от 0" или "35 000". Нечисловое значение даёт 0,
// а не ошибку: из-за одного кривого поля не должна теряться вся страница.
type Int int64

var numberPattern = regexp.MustCompile(`-?\d[\d \x{00a0}]*(?:[.,]\d+)?`)

func (n *Int) UnmarshalJSON(b []byte) error {
	*n = 0

	s := string(b)
	if strings.HasPrefix(s, `"`) {
		if err := json.Unmarshal(b, &s); err != nil {
			return nil
		}
	}

	if s = strings.TrimSpace(s); s == "" || s == "null" {
		return nil
	}

	if f, err := strconv.ParseFloat(s, 64); err == nil {
		*n = Int(f)

		return nil
	}

	match := numberPattern.FindString(s)
	match = strings.NewReplacer(" ", "", "\u00a0", "", ",", ".").Replace(match)

	if f, err := strconv.ParseFloat(match, 64); err == nil {
		*n = Int(f)
	}

	return nil
}

// Time понимает форматы API ("2026-11-06T09:02:17+0300", "2024-11-28"). Нераспознанная дата
// остаётся нулевой: из-за одной кривой даты не должна теряться вся страница.
type Time struct {
	time.Time
}

var timeLayouts = []string{"2006-01-02T15:04:05-0700", time.RFC3339, "2006-01-02T15:04:05", "2006-01-02"}

func (t *Time) UnmarshalJSON(b []byte) error {
	s := strings.Trim(string(b), `"`)
	t.Time = time.Time{}

	for _, layout := range timeLayouts {
		if parsed, err := time.Parse(layout, s); err == nil {
			t.Time = parsed.UTC()

			return nil
		}
	}

	return nil
}
