package offer

import (
	_ "embed"
	"encoding/json"
)

//go:embed catalog.json
var catalogJSON []byte

func LoadCatalog() Catalog {
	var c Catalog
	if e := json.Unmarshal(catalogJSON, &c); e != nil {
		panic(e)
	}
	return c
}
func findJob(s State, id string) (Job, error) {
	for _, j := range append(s.Jobs, LoadCatalog().Jobs...) {
		if j.ID == id {
			return j, nil
		}
	}
	return Job{}, apiError(404, "Вакансия не найдена")
}
func findResume(s State, id string, version int) (Resume, error) {
	for _, r := range s.Resumes {
		if r.ID == id && r.Version == version {
			return r, nil
		}
	}
	return Resume{}, apiError(404, "Версия резюме не найдена")
}
