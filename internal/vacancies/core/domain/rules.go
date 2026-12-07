package domain

import "strings"

// DirectionRule связывает направление каталога с поисковыми запросами к источнику.
// Полнотекстовый поиск источника шумный («кассир» находит «бухгалтера-кассира»), поэтому
// вакансия принимается, только если её название содержит одну из основ Stems и ни одной из Exclude.
type DirectionRule struct {
	Direction string
	Queries   []string
	Stems     []string
	Exclude   []string
}

// DirectionRules — порядок важен: вакансия, подходящая под несколько направлений, остаётся в первом.
// Поэтому разработка идёт раньше инженерии («инженер-программист»), а бухгалтерия раньше розницы.
var DirectionRules = []DirectionRule{
	{
		Direction: "development",
		Queries:   []string{"программист", "разработчик", "тестировщик"},
		Stems:     []string{"программист", "разработчик", "тестировщик", "developer"},
	},
	{
		Direction: "accounting",
		Queries:   []string{"бухгалтер", "экономист"},
		Stems:     []string{"бухгалтер", "экономист"},
	},
	{
		Direction: "food",
		Queries:   []string{"повар", "официант", "бариста"},
		Stems:     []string{"повар", "официант", "бариста", "пекар", "кондитер"},
	},
	{
		Direction: "retail",
		Queries:   []string{"продавец", "кассир", "мерчандайзер"},
		Stems:     []string{"продав", "кассир", "мерчандайзер", "мерчендайзер"},
		Exclude:   []string{"билет", "операционист"},
	},
	{
		Direction: "warehouse",
		Queries:   []string{"кладовщик", "комплектовщик", "грузчик"},
		Stems:     []string{"кладовщ", "комплектовщ", "грузчик", "сборщик заказов"},
	},
	{
		Direction: "delivery",
		Queries:   []string{"курьер", "экспедитор"},
		Stems:     []string{"курьер", "экспедитор"},
	},
	{
		Direction: "support",
		Queries:   []string{"оператор колл-центра", "специалист поддержки"},
		Stems:     []string{"колл-центр", "call-центр", "кол-центр", "контакт-центр", "поддержк", "клиентского сервиса"},
	},
	{
		Direction: "sales",
		Queries:   []string{"менеджер по продажам", "торговый представитель"},
		Stems:     []string{"продаж", "торговый представитель"},
	},
	{
		Direction: "admin",
		Queries:   []string{"администратор", "секретарь", "офис-менеджер"},
		Stems:     []string{"администратор", "секретар", "офис-менеджер", "делопроизвод"},
		Exclude:   []string{"систем", "баз данных", "сетей", "сетев", "1с"},
	},
	{
		Direction: "marketing",
		Queries:   []string{"маркетолог", "smm"},
		Stems:     []string{"маркетолог", "маркетинг", "smm"},
	},
	{
		Direction: "design",
		Queries:   []string{"дизайнер"},
		Stems:     []string{"дизайнер"},
	},
	{
		Direction: "engineering",
		Queries:   []string{"инженер", "техник"},
		Stems:     []string{"инженер", "техник"},
	},
}

// Matches — подходит ли название вакансии под направление.
func (r DirectionRule) Matches(title string) bool {
	title = strings.ToLower(title)

	for _, stem := range r.Exclude {
		if strings.Contains(title, stem) {
			return false
		}
	}

	for _, stem := range r.Stems {
		if strings.Contains(title, stem) {
			return true
		}
	}

	return false
}

// KnownDirection — есть ли правило для направления.
func KnownDirection(id string) bool {
	for _, r := range DirectionRules {
		if r.Direction == id {
			return true
		}
	}

	return false
}
