package document

import (
	"context"
	"io"
	"os"
	"os/exec"
	"path/filepath"

	"offer-backend/internal/shared/logging"
)

func (e *extractor) extractPDF(ctx context.Context, content []byte) (text string, err error) {
	ctx, op := logging.Start(ctx, "documentExtractor.extractPDF")
	defer op.End(&err)

	dir, err := os.MkdirTemp("", "offer-import-")
	if err != nil {
		return "", err
	}
	defer func() { _ = os.RemoveAll(dir) }()

	path := filepath.Join(dir, "resume.pdf")
	if err = os.WriteFile(path, content, 0o600); err != nil {
		return "", err
	}

	pages, err := countPages(ctx, path)
	if err != nil {
		return "", invalid("Не удалось открыть PDF: проверьте формат и защиту паролем")
	}

	if pages > e.cfg.Limits.MaxPages {
		return "", e.errPages("PDF")
	}

	outPath := filepath.Join(dir, "resume.txt")
	if err = exec.CommandContext(ctx, "pdftotext", "-enc", "UTF-8", "-layout", path, outPath).Run(); err != nil {
		return "", invalid("Не удалось извлечь текст PDF")
	}

	f, err := os.Open(outPath)
	if err != nil {
		return "", err
	}
	defer func() { _ = f.Close() }()

	data, err := io.ReadAll(io.LimitReader(f, int64(e.cfg.Limits.MaxTextBytes)+1))
	if err != nil {
		return "", err
	}

	return string(data), nil
}
