package domain

import (
	"regexp"
	"strings"
	"unicode/utf8"

	shareddomain "offer-backend/internal/shared/core/domain"
)

const (
	MinPasswordRunes = 10
	MaxPasswordRunes = 128
	MaxPasswordBytes = 512
)

var loginRE = regexp.MustCompile(`^[a-z0-9_]{3,32}$`)

var (
	ErrInvalidCredentials = shareddomain.NewError(
		shareddomain.ErrValidation,
		"Логин: 3–32 латинских буквы, цифры или _. Пароль: 10–128 символов.",
	)
	ErrWrongPassword = shareddomain.NewError(shareddomain.ErrUnauthorized, "Неверный логин или пароль")
	ErrUnauthorized  = shareddomain.NewError(shareddomain.ErrUnauthorized, "Войдите в аккаунт")
	ErrLoginTaken    = shareddomain.NewError(shareddomain.ErrConflict, "Не удалось зарегистрировать этот логин")
	ErrTooManyAuth   = shareddomain.NewError(
		shareddomain.ErrTooManyRequests,
		"Слишком много попыток. Повторите через 15 минут.",
	)
	ErrTooManyLogin   = shareddomain.NewError(shareddomain.ErrTooManyRequests, "Слишком много попыток входа")
	ErrTooManySignUps = shareddomain.NewError(shareddomain.ErrTooManyRequests, "Лимит регистрации. Повторите позже.")
	ErrBusy           = shareddomain.NewError(shareddomain.ErrTooManyRequests, "Сервис занят, повторите позже")
)

type Credentials struct {
	Login    string `json:"login"`
	Password string `json:"password"`
	ClientIP string `json:"-"`
}

func (c Credentials) Normalize() (Credentials, error) {
	c.Login = strings.ToLower(strings.TrimSpace(c.Login))
	runes := utf8.RuneCountInString(c.Password)

	if !loginRE.MatchString(c.Login) || runes < MinPasswordRunes || runes > MaxPasswordRunes ||
		len(c.Password) > MaxPasswordBytes {
		return c, ErrInvalidCredentials
	}

	return c, nil
}

type AuthResult struct {
	Token  string `json:"token"`
	UserID string `json:"userId"`
	Login  string `json:"login"`
}

type UserCredentials struct {
	UserID       string `db:"id"`
	PasswordHash string `db:"password"`
}

type CreateUserCmd struct {
	UserID       string
	Login        string
	PasswordHash string
}

type CreateSessionCmd struct {
	TokenHash string
	UserID    string
}
