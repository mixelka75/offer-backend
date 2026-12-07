// Package domain — импорт резюме из файла в неподтверждённый черновик.
package domain

import (
	"time"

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
	ErrNoText          = shareddomain.NewError(
		shareddomain.ErrValidation,
		"В документе нет текста. Для скана вставьте текст вручную — распознавание изображений пока недоступно.",
	)
	ErrTooMuchText = shareddomain.NewError(
		shareddomain.ErrValidation,
		"В резюме слишком много текста. Оставьте релевантную часть.",
	)
)

// ImportsPer15Min — сколько импортов пользователь может сделать за окно лимитера iam.
const ImportsPer15Min = 30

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
	Timeout      time.Duration
}
