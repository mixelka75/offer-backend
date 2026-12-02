// Генерирует публичный контракт: go run ./cmd/openapi > openapi.json
// Схемы строятся отражением по доменным типам, поэтому контракт не расходится с кодом.
package main

import (
	"encoding/json"
	"fmt"
	"os"
	"reflect"
	"strings"
	"time"

	careerdomain "offer-backend/internal/career/core/domain"
	catalogdomain "offer-backend/internal/catalog/core/domain"
	coachdomain "offer-backend/internal/coach/core/domain"
	vacanciesdomain "offer-backend/internal/vacancies/core/domain"
)

type object = map[string]any

// schemaNames сохраняет имена схем контракта, которые старше нынешних Go-типов.
var schemaNames = map[string]string{
	"GenerateReq": "AIInput", "SampleResume": "Resume", "Page": "VacancyPage", "Region": "VacancyRegion",
}

type generator struct {
	schemas object
	paths   object
}

func main() {
	g := &generator{schemas: object{}, paths: object{}}

	for _, v := range []any{
		careerdomain.State{}, catalogdomain.Catalog{}, careerdomain.Command{},
		coachdomain.GenerateReq{}, careerdomain.Report{},
		vacanciesdomain.Page{}, vacanciesdomain.Region{},
	} {
		g.schema(reflect.TypeOf(v))
	}

	g.addPaths()

	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")

	if err := enc.Encode(g.document()); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func ref(name string) any { return map[string]string{"$ref": "#/components/schemas/" + name} }

func typed(t string) map[string]string { return map[string]string{"type": t} }

func description(text string) map[string]string { return map[string]string{"description": text} }

var timeType = reflect.TypeFor[time.Time]()

func (g *generator) schema(t reflect.Type) any {
	if t == timeType {
		return map[string]string{"type": "string", "format": "date-time"}
	}

	switch t.Kind() {
	case reflect.Pointer:
		return object{"allOf": []any{g.schema(t.Elem())}, "nullable": true}
	case reflect.Struct:
		return g.structSchema(t)
	case reflect.Map:
		return object{"type": "object", "additionalProperties": g.schema(t.Elem())}
	case reflect.Slice:
		return object{"type": "array", "items": g.schema(t.Elem())}
	case reflect.Bool:
		return typed("boolean")
	case reflect.Int, reflect.Int64:
		return typed("integer")
	default:
		return typed("string")
	}
}

// structSchema регистрирует схему в components и возвращает ссылку. Поля без omitempty обязательны.
func (g *generator) structSchema(t reflect.Type) any {
	name := t.Name()
	if alias, ok := schemaNames[name]; ok {
		name = alias
	}

	if _, ok := g.schemas[name]; ok {
		return ref(name)
	}

	g.schemas[name] = nil
	props := object{}
	required := []string{}

	for i := range t.NumField() {
		f := t.Field(i)
		tag := f.Tag.Get("json")
		jsonName, _, _ := strings.Cut(tag, ",")

		if jsonName == "" || jsonName == "-" {
			continue
		}

		props[jsonName] = g.schema(f.Type)

		if !strings.Contains(tag, "omitempty") {
			required = append(required, jsonName)
		}
	}

	g.schemas[name] = object{"type": "object", "properties": props, "required": required, "additionalProperties": false}

	return ref(name)
}

func jsonContent(schema any) object {
	return object{"application/json": object{"schema": schema}}
}

type operation struct {
	path, method, summary string
	body, result          any
	public                bool
	parameters            []any
}

func (g *generator) add(op operation) {
	spec := object{
		"summary": op.summary,
		"responses": object{
			"200": object{"description": "Успешный ответ", "content": jsonContent(op.result)},
			"400": description("Ошибка данных"),
			"401": description("Требуется вход"),
			"409": description("Конфликт revision, активный ИИ-запрос или Idempotency-Key"),
			"429": description("Лимит запросов или бюджет"),
			"503": description("ИИ не подключён, недоступен или предыдущий запрос завершился ошибкой"),
		},
	}

	if op.public {
		spec["security"] = []any{}
	}

	if op.body != nil {
		spec["requestBody"] = object{"required": true, "content": jsonContent(op.body)}
	}

	if strings.Contains(op.path, "/ai/") {
		spec["parameters"] = []any{object{
			"in": "header", "name": "Idempotency-Key", "required": true,
			"schema": object{
				"type": "string", "minLength": coachdomain.MinIdempotencyKeyLen, "maxLength": coachdomain.MaxIdempotencyKeyLen,
			},
			"description": "Один ключ на логический запрос; повтор с тем же телом не вызывает модель повторно.",
		}}
	}

	if op.parameters != nil {
		spec["parameters"] = op.parameters
	}

	if g.paths[op.path] == nil {
		g.paths[op.path] = object{}
	}

	g.paths[op.path].(object)[op.method] = spec
}

func (g *generator) addPaths() {
	obj := object{"type": "object"}

	g.add(operation{path: "/health", method: "get", summary: "Готовность БД и наличие ключа модели",
		result: obj, public: true})
	g.add(operation{path: "/v1/catalog", method: "get", summary: "12 направлений, 36 учебных вакансий, 24 примера резюме",
		result: ref("Catalog"), public: true})

	authBody := object{
		"type": "object", "required": []string{"login", "password"},
		"properties": object{
			"login":    object{"type": "string", "pattern": "^[a-z0-9_]{3,32}$"},
			"password": object{"type": "string", "minLength": 10, "maxLength": 128, "format": "password"},
		},
	}
	authResult := object{
		"type": "object", "required": []string{"token", "userId", "login"},
		"properties": object{"token": typed("string"), "userId": typed("string"), "login": typed("string")},
	}

	for _, action := range []string{"login", "register"} {
		g.add(operation{path: "/v1/auth/" + action, method: "post", summary: action,
			body: authBody, result: authResult, public: true})
	}

	g.add(operation{path: "/v1/state", method: "get", summary: "Полный прогресс текущего пользователя и revision",
		result: ref("State")})

	for _, kind := range []careerdomain.CommandKind{
		careerdomain.CommandProfile, careerdomain.CommandResume, careerdomain.CommandJob,
		careerdomain.CommandApplication, careerdomain.CommandStep, careerdomain.CommandLegacy,
	} {
		g.add(operation{path: "/v1/commands/" + string(kind), method: "post",
			summary: "Изменить " + string(kind) + " с проверкой revision; resume создаёт новую неизменяемую версию",
			body:    ref("Command"), result: ref("State")})
	}

	aiResult := object{
		"type": "object", "required": []string{"state", "result"},
		"properties": object{"state": ref("State"), "result": ref("Report")},
	}

	for _, kind := range []coachdomain.Kind{
		coachdomain.KindDiscovery, coachdomain.KindCompare, coachdomain.KindResume, coachdomain.KindStart,
		coachdomain.KindMessage, coachdomain.KindHint, coachdomain.KindRejection,
	} {
		g.add(operation{path: "/v1/ai/" + string(kind), method: "post", summary: "ИИ: " + string(kind),
			body: ref("AIInput"), result: aiResult})
	}

	g.add(operation{path: "/v1/resumes/import", method: "post", summary: "Извлечь текст PDF/DOCX/TXT; не сохраняет резюме",
		result: obj})
	g.paths["/v1/resumes/import"].(object)["post"].(object)["requestBody"] = object{
		"required": true,
		"content": object{"multipart/form-data": object{"schema": object{
			"type": "object", "required": []string{"file"},
			"properties": object{"file": map[string]string{"type": "string", "format": "binary"}},
		}}},
	}

	g.addVacancyPaths()

	g.add(operation{path: "/v1/usage", method: "get",
		summary: "Фактический расход плюс незавершённые резервы; месяцы и дни UTC", result: obj})
	g.add(operation{path: "/v1/session", method: "delete", summary: "Отозвать текущую сессию", result: obj})
	g.add(operation{path: "/v1/account", method: "delete",
		summary: "Удалить пользователя и данные; обезличенный расход остаётся в общем бюджете", result: obj})
}

func queryParam(name, description string, schema any) object {
	return object{"in": "query", "name": name, "required": false, "description": description, "schema": schema}
}

func (g *generator) addVacancyPaths() {
	directions := make([]string, 0, len(vacanciesdomain.DirectionRules))
	for _, r := range vacanciesdomain.DirectionRules {
		directions = append(directions, r.Direction)
	}

	g.add(operation{
		path: "/v1/vacancies", method: "get", public: true, result: ref("VacancyPage"),
		summary: "Реальные вакансии «Работы России» из локальной копии; свежие сверху",
		parameters: []any{
			queryParam("direction", "Направление каталога", object{"type": "string", "enum": directions}),
			queryParam("region", "Код региона КЛАДР из /v1/vacancies/regions",
				object{"type": "string", "pattern": "^[0-9]{1,13}$"}),
			queryParam("q", "Подстрока названия", object{"type": "string", "maxLength": 100}),
			queryParam("noExperience", "Только без опыта", typed("boolean")),
			queryParam("page", "Страница с нуля", object{"type": "integer", "minimum": 0, "maximum": vacanciesdomain.MaxPage}),
			queryParam("perPage", "Размер страницы", object{
				"type": "integer", "minimum": 1, "maximum": vacanciesdomain.MaxPerPage,
				"default": vacanciesdomain.DefaultPerPage,
			}),
		},
	})
	g.add(operation{path: "/v1/vacancies/regions", method: "get", public: true,
		summary: "Регионы, в которых есть вакансии, с количеством",
		result:  object{"type": "array", "items": ref("VacancyRegion")}})
	g.add(operation{path: "/v1/vacancies/{id}", method: "get", public: true,
		summary: "Одна вакансия; 404, если снята с публикации",
		result:  ref("Vacancy"),
		parameters: []any{
			object{"in": "path", "name": "id", "required": true, "schema": typed("string")},
		}})
}

func (g *generator) document() object {
	return object{
		"openapi": "3.0.3",
		"info": map[string]string{
			"title":   "Оффер API",
			"version": "0.2.0",
			"description": "REST API Go-бэкенда. Авторизация Bearer. Данные пользователя доступны только владельцу. " +
				"Команды принимают revision; при 409 обновить state, не теряя локальный черновик. " +
				"Отсутствие API-ключа не включает фиктивный ИИ.",
		},
		"servers":  []any{map[string]string{"url": "http://127.0.0.1:8080"}},
		"security": []any{object{"session": []string{}}},
		"paths":    g.paths,
		"components": object{
			"schemas":         g.schemas,
			"securitySchemes": object{"session": map[string]string{"type": "http", "scheme": "bearer"}},
		},
	}
}
