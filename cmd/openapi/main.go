// Generate the public contract: go run ./cmd/openapi > openapi.json
package main

import (
	"encoding/json"
	"offer-backend/internal/offer"
	"os"
	"reflect"
	"strings"
)

var schemas = map[string]any{}

func schema(t reflect.Type) any {
	if t.Kind() == reflect.Pointer {
		return map[string]any{"allOf": []any{schema(t.Elem())}, "nullable": true}
	}
	switch t.Kind() {
	case reflect.Struct:
		name := t.Name()
		if _, ok := schemas[name]; !ok {
			schemas[name] = nil
			props := map[string]any{}
			required := []string{}
			for i := 0; i < t.NumField(); i++ {
				f := t.Field(i)
				tag := strings.Split(f.Tag.Get("json"), ",")
				if tag[0] == "" || tag[0] == "-" {
					continue
				}
				props[tag[0]] = schema(f.Type)
				if !strings.Contains(f.Tag.Get("json"), "omitempty") {
					required = append(required, tag[0])
				}
			}
			schemas[name] = map[string]any{"type": "object", "properties": props, "required": required, "additionalProperties": false}
		}
		return map[string]string{"$ref": "#/components/schemas/" + name}
	case reflect.Map:
		return map[string]any{"type": "object", "additionalProperties": schema(t.Elem())}
	case reflect.Slice:
		return map[string]any{"type": "array", "items": schema(t.Elem())}
	case reflect.Bool:
		return map[string]string{"type": "boolean"}
	case reflect.Int, reflect.Int64:
		return map[string]string{"type": "integer"}
	default:
		return map[string]string{"type": "string"}
	}
}
func main() {
	for _, v := range []any{offer.State{}, offer.Catalog{}, offer.Command{}, offer.AIInput{}, offer.Report{}} {
		schema(reflect.TypeOf(v))
	}
	paths := map[string]any{}
	response := func(s any) any {
		return map[string]any{"description": "Успешный ответ", "content": map[string]any{"application/json": map[string]any{"schema": s}}}
	}
	add := func(path, method, summary string, body any, result any, public bool) {
		op := map[string]any{"summary": summary, "responses": map[string]any{"200": response(result), "400": map[string]string{"description": "Ошибка данных"}, "401": map[string]string{"description": "Требуется вход"}, "409": map[string]string{"description": "Конфликт revision, активный ИИ-запрос или Idempotency-Key"}, "429": map[string]string{"description": "Лимит запросов или бюджет"}, "503": map[string]string{"description": "ИИ не подключён, недоступен или предыдущий запрос завершился ошибкой"}}}
		if public {
			op["security"] = []any{}
		}
		if body != nil {
			op["requestBody"] = map[string]any{"required": true, "content": map[string]any{"application/json": map[string]any{"schema": body}}}
		}
		if strings.Contains(path, "/ai/") {
			op["parameters"] = []any{map[string]any{"in": "header", "name": "Idempotency-Key", "required": true, "schema": map[string]any{"type": "string", "minLength": 16, "maxLength": 128}, "description": "Один ключ на логический запрос; повтор с тем же телом не вызывает модель повторно."}}
		}
		if paths[path] == nil {
			paths[path] = map[string]any{}
		}
		paths[path].(map[string]any)[method] = op
	}
	ref := func(n string) any { return map[string]string{"$ref": "#/components/schemas/" + n} }
	obj := map[string]any{"type": "object"}
	add("/health", "get", "Готовность БД и наличие ключа модели", nil, obj, true)
	add("/v1/catalog", "get", "12 направлений, 36 учебных вакансий, 24 примера резюме", nil, ref("Catalog"), true)
	authBody := map[string]any{"type": "object", "required": []string{"login", "password"}, "properties": map[string]any{"login": map[string]any{"type": "string", "pattern": "^[a-z0-9_]{3,32}$"}, "password": map[string]any{"type": "string", "minLength": 10, "maxLength": 128, "format": "password"}}}
	for _, a := range []string{"login", "register"} {
		add("/v1/auth/"+a, "post", a, authBody, map[string]any{"type": "object", "required": []string{"token", "userId", "login"}, "properties": map[string]any{"token": map[string]string{"type": "string"}, "userId": map[string]string{"type": "string"}, "login": map[string]string{"type": "string"}}}, true)
	}
	add("/v1/state", "get", "Полный прогресс текущего пользователя и revision", nil, ref("State"), false)
	for _, kind := range []string{"profile", "resume", "job", "application", "step", "legacy"} {
		add("/v1/commands/"+kind, "post", "Изменить "+kind+" с проверкой revision; resume создаёт новую неизменяемую версию", ref("Command"), ref("State"), false)
	}
	for _, kind := range []string{"discovery", "compare", "resume", "start", "message", "hint", "rejection"} {
		add("/v1/ai/"+kind, "post", "ИИ: "+kind, ref("AIInput"), map[string]any{"type": "object", "required": []string{"state", "result"}, "properties": map[string]any{"state": ref("State"), "result": ref("Report")}}, false)
	}
	add("/v1/resumes/import", "post", "Извлечь текст PDF/DOCX/TXT; не сохраняет резюме", nil, obj, false)
	paths["/v1/resumes/import"].(map[string]any)["post"].(map[string]any)["requestBody"] = map[string]any{"required": true, "content": map[string]any{"multipart/form-data": map[string]any{"schema": map[string]any{"type": "object", "required": []string{"file"}, "properties": map[string]any{"file": map[string]string{"type": "string", "format": "binary"}}}}}}
	add("/v1/usage", "get", "Фактический расход плюс незавершённые резервы; месяцы и дни UTC", nil, obj, false)
	add("/v1/session", "delete", "Отозвать текущую сессию", nil, obj, false)
	add("/v1/account", "delete", "Удалить пользователя и данные; обезличенный расход остаётся в общем бюджете", nil, obj, false)
	out := map[string]any{"openapi": "3.0.3", "info": map[string]string{"title": "Оффер API", "version": "0.2.0", "description": "REST API Go-бэкенда. Авторизация Bearer. Данные пользователя доступны только владельцу. Команды принимают revision; при 409 обновить state, не теряя локальный черновик. Отсутствие API-ключа не включает фиктивный ИИ."}, "servers": []any{map[string]string{"url": "http://127.0.0.1:8080"}}, "security": []any{map[string]any{"session": []string{}}}, "paths": paths, "components": map[string]any{"schemas": schemas, "securitySchemes": map[string]any{"session": map[string]string{"type": "http", "scheme": "bearer"}}}}
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	enc.Encode(out)
}
