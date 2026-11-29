// Package document извлекает текст из TXT, DOCX (ZIP/XML + проверка страниц через LibreOffice)
// и PDF (Poppler: pdfinfo, pdftotext).
package document

import (
	"context"

	"offer-backend/internal/resumeimport/core/domain"
	"offer-backend/internal/resumeimport/core/ports"
)

type extractor struct {
	limits domain.Limits
}

func NewExtractor(limits domain.Limits) ports.TextExtractor {
	return &extractor{limits: limits}
}

// Extract
// TODO: перенести legacy/offer/import.go:20-186. Удобно разнести по файлам txt.go, docx.go, pdf.go
// и выбирать по расширению. Временные файлы — os.MkdirTemp + defer os.RemoveAll.
func (e *extractor) Extract(_ context.Context, _ string, _ []byte) (string, error) {
	return "", domain.ErrNotPortedYet
}
