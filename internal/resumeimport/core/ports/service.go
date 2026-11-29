package ports

import (
	"context"

	"offer-backend/internal/resumeimport/core/domain"
)

type Service interface {
	Import(ctx context.Context, req domain.ImportReq) (domain.ImportResult, error)
}

// TextExtractor — выходной порт: достать текст из документа.
// Реализация зовёт внешние программы (Poppler, LibreOffice), поэтому она в адаптере, а не в ядре.
type TextExtractor interface {
	Extract(ctx context.Context, fileName string, content []byte) (string, error)
}
