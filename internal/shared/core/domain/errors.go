package domain

import (
	"errors"
	"fmt"
)

// Базовые виды ошибок. Модули оборачивают их через NewError, а HTTP-слой
// превращает вид в статус. Сервисы никогда не знают про HTTP-коды.
var (
	ErrValidation      = errors.New("validation error")
	ErrUnauthorized    = errors.New("unauthorized")
	ErrForbidden       = errors.New("forbidden")
	ErrNotFound        = errors.New("not found")
	ErrConflict        = errors.New("conflict")
	ErrTooLarge        = errors.New("payload too large")
	ErrTooManyRequests = errors.New("too many requests")
	ErrUnavailable     = errors.New("service unavailable")
	ErrUpstream        = errors.New("upstream failure")
	ErrNotImplemented  = errors.New("not implemented")
)

// Error — ошибка с текстом для пользователя. Kind — одна из базовых ошибок выше.
type Error struct {
	Kind    error
	Message string
}

func (e *Error) Error() string { return fmt.Sprintf("%v: %s", e.Kind, e.Message) }

func (e *Error) Unwrap() error { return e.Kind }

// NewError создаёт ошибку вида kind с понятным пользователю текстом.
func NewError(kind error, message string) error {
	return &Error{Kind: kind, Message: message}
}

// UserMessage достаёт текст для пользователя из цепочки ошибок.
func UserMessage(err error) (message string, ok bool) {
	var e *Error
	if errors.As(err, &e) {
		return e.Message, true
	}

	return "", false
}
