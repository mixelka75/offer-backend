// Package httpx — общие помощники для fiber-обработчиков: разбор тела, валидация и ответы с ошибками.
package httpx

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"

	"github.com/go-playground/validator/v10"
	"github.com/gofiber/fiber/v3"

	shareddomain "offer-backend/internal/shared/core/domain"
)

const defaultErrorMessage = "Не удалось выполнить запрос"

var validate = validator.New(validator.WithRequiredStructEnabled())

// ErrorBody — единый формат ошибки API.
type ErrorBody struct {
	Error string `json:"error"`
}

// ValidateBody строго разбирает JSON: неизвестные поля и лишние объекты отклоняются,
// затем проверяются теги validate.
func ValidateBody(c fiber.Ctx, out any) error {
	dec := json.NewDecoder(bytes.NewReader(c.Body()))
	dec.DisallowUnknownFields()

	if err := dec.Decode(out); err != nil {
		return shareddomain.NewError(shareddomain.ErrValidation, "Некорректные данные запроса")
	}

	if err := dec.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
		return shareddomain.NewError(shareddomain.ErrValidation, "Ожидается один JSON-объект")
	}

	return ValidateStruct(out)
}

func ValidateStruct(v any) error {
	if err := validate.Struct(v); err != nil {
		return shareddomain.NewError(shareddomain.ErrValidation, "Некорректные данные запроса")
	}

	return nil
}

// JSON отправляет ответ без кэширования: в API лежат персональные данные.
func JSON(c fiber.Ctx, status int, v any) error {
	c.Set(fiber.HeaderCacheControl, "no-store")

	return c.Status(status).JSON(v)
}

// StatusOf переводит вид доменной ошибки в HTTP-статус.
func StatusOf(err error) int {
	kinds := []struct {
		kind   error
		status int
	}{
		{shareddomain.ErrValidation, http.StatusBadRequest},
		{shareddomain.ErrUnauthorized, http.StatusUnauthorized},
		{shareddomain.ErrForbidden, http.StatusForbidden},
		{shareddomain.ErrNotFound, http.StatusNotFound},
		{shareddomain.ErrConflict, http.StatusConflict},
		{shareddomain.ErrTooLarge, http.StatusRequestEntityTooLarge},
		{shareddomain.ErrTooManyRequests, http.StatusTooManyRequests},
		{shareddomain.ErrUnavailable, http.StatusServiceUnavailable},
		{shareddomain.ErrUpstream, http.StatusBadGateway},
		{shareddomain.ErrNotImplemented, http.StatusNotImplemented},
	}
	for _, k := range kinds {
		if errors.Is(err, k.kind) {
			return k.status
		}
	}

	return http.StatusInternalServerError
}

// ErrorHandler — глобальный обработчик ошибок fiber. Внутренние детали наружу не уходят,
// а неизвестные ошибки пишутся в лог.
func ErrorHandler(logger *slog.Logger) fiber.ErrorHandler {
	return func(c fiber.Ctx, err error) error {
		var fiberErr *fiber.Error
		if errors.As(err, &fiberErr) {
			return JSON(c, fiberErr.Code, ErrorBody{Error: fiberErr.Message})
		}

		status := StatusOf(err)
		message, ok := shareddomain.UserMessage(err)

		if !ok {
			message = defaultErrorMessage
		}

		// Известные доменные 5xx (модель недоступна, ИИ не настроен) — предупреждение,
		// неизвестные ошибки — ERROR: это баг или сбой инфраструктуры.
		if status >= http.StatusInternalServerError {
			level := slog.LevelError
			if ok {
				level = slog.LevelWarn
			}

			logger.Log(c.Context(), level, "request failed",
				slog.String("method", c.Method()),
				slog.String("path", c.Path()),
				slog.Any("error", err),
			)
		}

		return JSON(c, status, ErrorBody{Error: message})
	}
}
