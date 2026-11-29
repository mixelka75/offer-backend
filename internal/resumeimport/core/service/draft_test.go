package service

import "testing"

func TestImportSectionRecognition(t *testing.T) {
	t.Parallel()

	r := DraftFromText("Моё резюме", "Вступление\nО себе\nЛюблю помогать\nКлючевые навыки:\nКасса\n"+
		"Опыт работы\nМагазин\nОбразование\nКолледж\nКонтакты\nexample@example.test")

	if r.Confirmed || r.Title != "Моё резюме" || r.Summary != "Люблю помогать" || r.Skills != "Касса" ||
		r.Experience != "Вступление\nМагазин" || r.Education != "Колледж" || r.Contacts != "example@example.test" {
		t.Fatalf("bad sections: %+v", r)
	}
}
