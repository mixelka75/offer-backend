// Package domain — импорт резюме из файла в неподтверждённый черновик.
package domain

import (
	careerdomain "offer-backend/internal/career/core/domain"
	shareddomain "offer-backend/internal/shared/core/domain"
)

var (
	ErrNoFile         = shareddomain.NewError(shareddomain.ErrValidation, "Выберите файл")
	ErrTooManyImports = shareddomain.NewError(
		shareddomain.ErrTooManyRequests,
		"Слишком много импортов. Повторите позже.",
	)
	ErrImportBusy      = shareddomain.NewError(shareddomain.ErrTooManyRequests, "Импорт занят. Повторите чуть позже.")
	ErrUnsupportedType = shareddomain.NewError(shareddomain.ErrValidation, "Поддерживаются PDF, DOCX и TXT")
	ErrNotPortedYet    = shareddomain.NewError(shareddomain.ErrNotImplemented, "Ещё не перенесено в новую архитектуру")
)

type ImportReq struct {
	FileName string
	Content  []byte
}

// ImportResult — извлечённый текст и черновик. Пользователь сам распределяет текст по полям
// и подтверждает факты, поэтому NeedsConfirmation всегда true.
type ImportResult struct {
	Text              string              `json:"text"`
	Resume            careerdomain.Resume `json:"resume"`
	NeedsConfirmation bool                `json:"needsConfirmation"`
}

type Limits struct {
	MaxFileBytes int64
	MaxPages     int
	MaxTextBytes int
}
