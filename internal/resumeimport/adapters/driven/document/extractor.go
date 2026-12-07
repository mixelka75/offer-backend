// Package document извлекает текст из TXT, DOCX (ZIP/XML и проверка страниц рендером LibreOffice)
// и PDF (Poppler: pdfinfo, pdftotext).
package document

import (
	"context"
	"fmt"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"offer-backend/internal/resumeimport/core/domain"
	"offer-backend/internal/resumeimport/core/ports"
	shareddomain "offer-backend/internal/shared/core/domain"
)

const bytesPerMiB = 1024 * 1024

var pagesRE = regexp.MustCompile(`(?m)^Pages:\s+(\d+)`)

type Config struct {
	Limits domain.Limits
	// LibreOfficeBin — команда LibreOffice: "libreoffice" в Linux-образе,
	// "/Applications/LibreOffice.app/Contents/MacOS/soffice" на macOS.
	LibreOfficeBin string
}

type extractor struct {
	cfg Config
}

func NewExtractor(cfg Config) ports.TextExtractor {
	return &extractor{cfg: cfg}
}

// Extract выбирает разбор по расширению. Пустой и слишком длинный текст проверяет сервис.
func (e *extractor) Extract(ctx context.Context, fileName string, content []byte) (string, error) {
	if len(content) == 0 || int64(len(content)) > e.cfg.Limits.MaxFileBytes {
		return "", e.errFileSize()
	}

	switch strings.ToLower(filepath.Ext(fileName)) {
	case ".txt":
		return extractTXT(content)
	case ".docx":
		return e.extractDOCX(ctx, content)
	case ".pdf":
		return e.extractPDF(ctx, content)
	default:
		return "", domain.ErrUnsupportedType
	}
}

func (e *extractor) errFileSize() error {
	return invalid(fmt.Sprintf("Файл должен быть не больше %d МБ", e.cfg.Limits.MaxFileBytes/bytesPerMiB))
}

func (e *extractor) errPages(kind string) error {
	return invalid(fmt.Sprintf("%s должен быть не более %d страниц", kind, e.cfg.Limits.MaxPages))
}

func invalid(message string) error {
	return shareddomain.NewError(shareddomain.ErrValidation, message)
}

// countPages читает число страниц PDF через pdfinfo.
func countPages(ctx context.Context, pdfPath string) (pages int, err error) {
	info, err := exec.CommandContext(ctx, "pdfinfo", pdfPath).Output()
	if err != nil {
		return 0, fmt.Errorf("document.countPages.pdfinfo: %w", err)
	}

	match := pagesRE.FindSubmatch(info)
	if len(match) != 2 {
		return 0, fmt.Errorf("document.countPages: no Pages line")
	}

	return strconv.Atoi(string(match[1]))
}
