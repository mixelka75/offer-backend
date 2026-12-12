package httpx

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"time"

	"github.com/go-playground/validator/v10"
	"github.com/gofiber/fiber/v3"

	shareddomain "offer-backend/internal/shared/core/domain"
	"offer-backend/internal/shared/logging"
)

const defaultErrorMessage = "Не удалось выполнить запрос"

var validate = validator.New(validator.WithRequiredStructEnabled())

type ErrorBody struct {
	Error string `json:"error"`
}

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

func JSON(c fiber.Ctx, status int, v any) error {
	c.Set(fiber.HeaderCacheControl, "no-store")

	return c.Status(status).JSON(v)
}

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

type requestStartKey struct{}

func RequestLog(logger *slog.Logger) fiber.Handler {
	return func(c fiber.Ctx) error {
		requestLogger := logger.With(slog.String("request_id", shareddomain.NewID()))
		c.SetContext(logging.WithLogger(c.Context(), requestLogger))
		started := time.Now()
		c.Locals(requestStartKey{}, started)

		if err := c.Next(); err != nil {
			return err
		}

		level := slog.LevelInfo
		route := requestRoute(c)
		if route == "/health" {
			level = slog.LevelDebug
		}
		requestLogger.LogAttrs(c.Context(), level, "request completed",
			slog.String("method", c.Method()),
			slog.String("route", route),
			slog.Int("status", c.Response().StatusCode()),
			slog.Duration("duration", time.Since(started)),
		)

		return nil
	}
}

func ErrorHandler(logger *slog.Logger) fiber.ErrorHandler {
	return func(c fiber.Ctx, err error) error {
		status := StatusOf(err)
		message, expected := shareddomain.UserMessage(err)
		if !expected {
			message = defaultErrorMessage
		}

		var fiberErr *fiber.Error
		if errors.As(err, &fiberErr) {
			status, message = fiberErr.Code, fiberErr.Message
		}

		level := slog.LevelInfo
		if status >= http.StatusInternalServerError {
			level = slog.LevelError
			if expected {
				level = slog.LevelWarn
			}
		}

		requestLogger := logger
		attrs := []slog.Attr{
			slog.String("method", c.Method()),
			slog.String("route", requestRoute(c)),
			slog.Int("status", status),
			logging.Error(err),
		}
		if started, ok := c.Locals(requestStartKey{}).(time.Time); ok {
			requestLogger = logging.Logger(c.Context())
			attrs = append(attrs, slog.Duration("duration", time.Since(started)))
		}
		requestLogger.LogAttrs(c.Context(), level, "request failed", attrs...)

		return JSON(c, status, ErrorBody{Error: message})
	}
}

func requestRoute(c fiber.Ctx) string {
	route := c.Route()
	if route.Method == c.Method() && len(route.Handlers) > 0 {
		return route.Path
	}

	return ""
}
